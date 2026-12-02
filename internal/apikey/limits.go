package apikey

import (
	"context"

	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/tenant"
)

// Option configures a Service.
type Option func(*Service)

// WithLimits holds every mint to its key limit: project keys to project.api_keys, org and personal keys to org.api_keys; each save runs in uow under the subject's lock.
func WithLimits(l limits.Checker, uow tenant.UnitOfWork) Option {
	return func(s *Service) { s.limits, s.uow = l, uow }
}

func (s *Service) mintLimit(tc tenant.Context, k *APIKey) (limits.Key, limits.Subject, func(context.Context) (int64, error)) {
	if k.Kind == KindProject {
		return limits.ProjectAPIKeys, limits.Subject{Kind: limits.SubjectProject, ID: tc.ProjectID},
			func(ctx context.Context) (int64, error) { return s.countLive(s.store.List(ctx, tc.ProjectID)) }
	}
	return limits.OrgAPIKeys, limits.Subject{Kind: limits.SubjectOrg, ID: tc.OrgID},
		func(ctx context.Context) (int64, error) { return s.countLive(s.store.ListOrgWide(ctx)) }
}

func (s *Service) countLive(keys []*APIKey, err error) (int64, error) {
	if err != nil {
		return 0, err
	}
	now := s.now()
	var n int64
	for _, k := range keys {
		if k.RevokedAt == nil && (k.ExpiresAt == nil || k.ExpiresAt.After(now)) {
			n++
		}
	}
	return n, nil
}

func (s *Service) saveUnderLimit(ctx context.Context, tc tenant.Context, k *APIKey) error {
	return s.uow(ctx, func(ctx context.Context) error {
		key, sub, count := s.mintLimit(tc, k)
		err := limits.Guard(ctx, s.limits, key, sub, 1, count)
		if _, ok := apperror.AsAppError(err); ok {
			return err
		}
		if err != nil {
			return s.unexpected(ctx, "apikey.Mint: limit", err, "org_id", tc.OrgID, "project_id", tc.ProjectID)
		}
		if err := s.store.Save(ctx, k); err != nil {
			return s.unexpected(ctx, "apikey.Mint: save", err, "org_id", tc.OrgID, "project_id", tc.ProjectID)
		}
		return s.audit.Do(ctx, func(context.Context) (audit.Event, error) { return keyEvent("apikey.created", k), nil })
	})
}
