package role

import (
	"context"
	"strings"

	"altalune.id/opensheet/internal/platform/audit"
)

// WithAudit records role creates, updates and deletes through r, in the change's transaction.
func WithAudit(r audit.Recording) Option {
	return func(s *Service) { s.audit = r }
}

func (s *Service) record(ctx context.Context, e audit.Event) error {
	return s.audit.Do(ctx, func(context.Context) (audit.Event, error) { return e, nil })
}

func roleEvent(action string, r *Role) audit.Event {
	perms := make([]string, 0, len(r.Permissions))
	for _, p := range r.Permissions {
		perms = append(perms, string(p))
	}
	return audit.Event{Action: action, TargetKind: "role", TargetID: r.ID.String(), Detail: map[string]string{"name": r.Name, "scopes": strings.Join(perms, " ")}}
}
