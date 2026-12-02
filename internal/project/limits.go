package project

import (
	"context"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/limits"
)

// Option configures a Service.
type Option func(*Service)

// WithLimits holds Create to the org's project limit.
func WithLimits(l limits.Checker) Option {
	return func(s *Service) { s.limits = l }
}

// CreateAllowed returns the *limits.ReachedError Create would refuse orgID with, read without a lock, so the console can disable "New project" with its reason.
func (s *Service) CreateAllowed(ctx context.Context, orgID uuid.UUID) error {
	if s.limits == nil {
		return nil
	}
	n, err := s.countProjects(orgID)(ctx)
	if err != nil {
		return err
	}
	return s.limits.Check(ctx, limits.OrgProjects, limits.Subject{Kind: limits.SubjectOrg, ID: orgID}, n)
}

func (s *Service) checkCreateLimit(ctx context.Context, orgID uuid.UUID) error {
	err := limits.Guard(ctx, s.limits, limits.OrgProjects, limits.Subject{Kind: limits.SubjectOrg, ID: orgID}, 1, s.countProjects(orgID))
	if _, ok := apperror.AsAppError(err); ok || err == nil {
		return err
	}
	return s.unexpected(ctx, "project.Create: limit", err, "org_id", orgID)
}

func (s *Service) countProjects(orgID uuid.UUID) func(context.Context) (int64, error) {
	return func(ctx context.Context) (int64, error) {
		existing, err := s.store.List(ctx, orgID)
		if err != nil {
			return 0, s.unexpected(ctx, "project.Create: count", err, "org_id", orgID)
		}
		return int64(len(existing)), nil
	}
}
