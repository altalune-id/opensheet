package role

import (
	"context"

	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/limits"
)

// Option configures a Service.
type Option func(*Service)

// WithLimits holds Create to the org's custom-role limit.
func WithLimits(l limits.Checker) Option {
	return func(s *Service) { s.limits = l }
}

// CreateAllowed returns the *limits.ReachedError Create would refuse the org on ctx with, read without a lock, so the console can disable "New role" with its reason.
func (s *Service) CreateAllowed(ctx context.Context) error {
	if s.limits == nil {
		return nil
	}
	tc, err := s.writable(ctx)
	if err != nil {
		return err
	}
	n, err := s.countRoles(ctx)
	if err != nil {
		return err
	}
	return s.limits.Check(ctx, limits.OrgCustomRoles, limits.Subject{Kind: limits.SubjectOrg, ID: tc.OrgID}, n)
}

func (s *Service) countRoles(ctx context.Context) (int64, error) {
	list, err := s.store.List(ctx)
	if err != nil {
		return 0, s.unexpected(ctx, "role.Create: count", err)
	}
	return int64(len(list)), nil
}

func (s *Service) limitErr(ctx context.Context, op string, err error) error {
	if _, ok := apperror.AsAppError(err); ok {
		return err
	}
	return s.unexpected(ctx, op+": limit", err)
}
