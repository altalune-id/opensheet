package credential

import (
	"context"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/tenant"
)

// WithLimits holds UploadServiceAccount to the project's credential limit, saving in uow under the project's lock.
func WithLimits(l limits.Checker, uow tenant.UnitOfWork) ServiceOption {
	return func(s *Service) { s.limit = limiter{checker: l, uow: uow, store: s.store} }
}

// ConnectOption configures a ConnectWorkflow.
type ConnectOption func(*ConnectWorkflow)

// WithConnectLimits holds a newly connected Google account to the project's credential limit; reconnecting an existing one is not a create.
func WithConnectLimits(l limits.Checker, uow tenant.UnitOfWork) ConnectOption {
	return func(w *ConnectWorkflow) { w.limit = limiter{checker: l, uow: uow, store: w.store} }
}

// CreateAllowed returns the *limits.ReachedError a new credential in the caller's project would meet, read without a lock, so the console can disable the upload form with its reason.
func (s *Service) CreateAllowed(ctx context.Context) error {
	tc, err := tenant.From(ctx)
	if err != nil {
		return err
	}
	return s.limit.allowed(ctx, tc.OrgID, tc.ProjectID)
}

type limiter struct {
	checker limits.Checker
	uow     tenant.UnitOfWork
	store   Store
}

func (l limiter) allowed(ctx context.Context, orgID, projectID uuid.UUID) error {
	if l.checker == nil {
		return nil
	}
	n, err := l.count(ctx, orgID, projectID)
	if err != nil {
		return err
	}
	return l.checker.Check(ctx, limits.ProjectCredentials, limits.Subject{Kind: limits.SubjectProject, ID: projectID}, n)
}

func (l limiter) count(ctx context.Context, orgID, projectID uuid.UUID) (int64, error) {
	all, err := l.store.List(ctx, orgID, projectID)
	return int64(len(all)), err
}

func (l limiter) saveNew(ctx context.Context, c *Credential, rec audit.Recording, action string) error {
	save := func(ctx context.Context) (audit.Event, error) {
		return credentialEvent(action, c), l.store.Save(ctx, c)
	}
	if l.checker == nil {
		return rec.Do(ctx, save)
	}
	return l.uow(ctx, func(ctx context.Context) error {
		count := func(ctx context.Context) (int64, error) { return l.count(ctx, c.OrgID, c.ProjectID) }
		if err := limits.Guard(ctx, l.checker, limits.ProjectCredentials, limits.Subject{Kind: limits.SubjectProject, ID: c.ProjectID}, 1, count); err != nil {
			return err
		}
		return rec.Do(ctx, save)
	})
}
