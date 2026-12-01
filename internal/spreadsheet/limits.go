package spreadsheet

import (
	"context"

	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/tenant"
)

// WithUnitOfWork saves each new spreadsheet in a unit of work, under its project's limit lock.
func WithUnitOfWork(uow tenant.UnitOfWork) Option {
	return func(s *Service) { s.uow = uow }
}

// WithLimits holds Register and Provision to the project's spreadsheet limit.
func WithLimits(l limits.Checker) Option {
	return func(s *Service) { s.limits = l }
}

func projectSubject(tc tenant.Context) limits.Subject {
	return limits.Subject{Kind: limits.SubjectProject, ID: tc.ProjectID}
}

// NOTE: read without a lock, so a refusal comes before any Google call; saveNew checks again under the lock.
func (s *Service) registerAllowed(ctx context.Context, tc tenant.Context) error {
	if s.limits == nil {
		return nil
	}
	n, err := s.countSpreadsheets(ctx, tc)
	if err != nil {
		return err
	}
	return s.limitErr(ctx, tc, s.limits.Check(ctx, limits.ProjectSpreadsheets, projectSubject(tc), n))
}

func (s *Service) saveNew(ctx context.Context, tc tenant.Context, sp *Spreadsheet, situation string, events ...audit.Event) error {
	return s.uow(ctx, func(ctx context.Context) error {
		count := func(ctx context.Context) (int64, error) { return s.countSpreadsheets(ctx, tc) }
		if err := limits.Guard(ctx, s.limits, limits.ProjectSpreadsheets, projectSubject(tc), 1, count); err != nil {
			return s.limitErr(ctx, tc, err)
		}
		return s.recorded(ctx, func(ctx context.Context) error { return s.save(ctx, tc, sp, situation) }, events...)
	})
}

func (s *Service) countSpreadsheets(ctx context.Context, tc tenant.Context) (int64, error) {
	list, err := s.store.List(ctx, tc.OrgID, tc.ProjectID)
	if err != nil {
		return 0, s.unexpected(ctx, "spreadsheet: count", err, "org_id", tc.OrgID, "project_id", tc.ProjectID)
	}
	return int64(len(list)), nil
}

func (s *Service) limitErr(ctx context.Context, tc tenant.Context, err error) error {
	if _, ok := apperror.AsAppError(err); ok || err == nil {
		return err
	}
	return s.unexpected(ctx, "spreadsheet: limit", err, "org_id", tc.OrgID, "project_id", tc.ProjectID)
}
