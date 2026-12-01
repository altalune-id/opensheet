package limits

import (
	"context"
	"strconv"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/tenant"
)

// WithAudit records plan and override changes through r under the org systemOrg names; uuid.Nil from systemOrg leaves a change unaudited, since no org exists to hold it.
func WithAudit(r audit.Recording, systemOrg func(context.Context) (uuid.UUID, error)) Option {
	return func(s *Service) { s.audit, s.systemOrg = r, systemOrg }
}

func (s *Service) audited(ctx context.Context, e audit.Event, write func(context.Context) error) error {
	if s.systemOrg == nil {
		return write(ctx)
	}
	orgID, err := s.systemOrg(ctx)
	if err != nil {
		return err
	}
	if orgID == uuid.Nil {
		return write(ctx)
	}
	ctx = tenant.Into(ctx, tenant.Context{OrgID: orgID})
	return s.audit.Do(ctx, func(ctx context.Context) (audit.Event, error) { return e, write(ctx) })
}

func valueLabel(v int64) string {
	if v == Unlimited {
		return "unlimited"
	}
	return strconv.FormatInt(v, 10)
}
