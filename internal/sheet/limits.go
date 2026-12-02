package sheet

import (
	"context"

	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/tenant"
)

// WithLimits holds Create and PublishTab to the project's sheet limit, saving each new sheet in uow under the project's lock.
func WithLimits(l limits.Checker, uow tenant.UnitOfWork) Option {
	return func(o *options) { o.limits, o.uow = l, uow }
}

// PublishAllowed returns the *limits.ReachedError publishing n more sheets in the caller's project would meet, read without a lock.
func (s *Service) PublishAllowed(ctx context.Context, n int64) error {
	tc, err := tenant.From(ctx)
	if err != nil {
		return err
	}
	if s.limits == nil {
		return nil
	}
	used, err := s.countSheets(ctx, tc)
	if err != nil {
		return err
	}
	return s.limitErr(ctx, tc, s.limits.Check(ctx, limits.ProjectSheets, projectSubject(tc), used+n-1))
}

func (s *Service) saveNew(ctx context.Context, tc tenant.Context, sh *Sheet) error {
	return s.uow(ctx, func(ctx context.Context) error {
		count := func(ctx context.Context) (int64, error) { return s.countSheets(ctx, tc) }
		if err := limits.Guard(ctx, s.limits, limits.ProjectSheets, projectSubject(tc), 1, count); err != nil {
			return s.limitErr(ctx, tc, err)
		}
		if err := s.store.Save(ctx, sh); err != nil {
			if IsAlreadyExistsError(err) {
				return err
			}
			return s.unexpected(ctx, "sheet.Create: save", err,
				"org_id", tc.OrgID, "project_id", tc.ProjectID, "slug", sh.Slug)
		}
		if !sh.Writable {
			return nil
		}
		return s.audit.Do(ctx, func(context.Context) (audit.Event, error) { return writesEvent(sh), nil })
	})
}

func projectSubject(tc tenant.Context) limits.Subject {
	return limits.Subject{Kind: limits.SubjectProject, ID: tc.ProjectID}
}

func (s *Service) countSheets(ctx context.Context, tc tenant.Context) (int64, error) {
	list, err := s.store.List(ctx, tc.OrgID, tc.ProjectID)
	if err != nil {
		return 0, s.unexpected(ctx, "sheet: count", err, "org_id", tc.OrgID, "project_id", tc.ProjectID)
	}
	return int64(len(list)), nil
}

func (s *Service) limitErr(ctx context.Context, tc tenant.Context, err error) error {
	if _, ok := apperror.AsAppError(err); ok || err == nil {
		return err
	}
	return s.unexpected(ctx, "sheet: limit", err, "org_id", tc.OrgID, "project_id", tc.ProjectID)
}
