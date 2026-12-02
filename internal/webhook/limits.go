package webhook

import (
	"context"

	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/tenant"
)

// Option configures a Service.
type Option func(*Service)

// WithLimits holds Create to the project's webhook limit, saving in uow under the project's lock.
func WithLimits(l limits.Checker, uow tenant.UnitOfWork) Option {
	return func(s *Service) { s.limits, s.uow = l, uow }
}

func (s *Service) countEndpoints(tc tenant.Context) func(context.Context) (int64, error) {
	return func(ctx context.Context) (int64, error) {
		list, err := s.store.List(ctx, tc.OrgID, tc.ProjectID)
		if err != nil {
			return 0, s.unexpected(ctx, "webhook.Create: count", err, "org_id", tc.OrgID, "project_id", tc.ProjectID)
		}
		return int64(len(list)), nil
	}
}
