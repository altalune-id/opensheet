package invite

import (
	"context"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/platform/audit"
)

// WithSendAudit records each sent invite through r, in the invite's transaction.
func WithSendAudit(r audit.Recording) SendOption {
	return func(w *SendWorkflow) { w.audit = r }
}

// WithAcceptAudit records each accepted invite through r, in the membership's transaction.
func WithAcceptAudit(r audit.Recording) AcceptOption {
	return func(w *AcceptWorkflow) { w.audit = r }
}

// WithAudit records each revoked invite through r, in the delete's transaction.
func WithAudit(r audit.Recording) ServiceOption {
	return func(s *Service) { s.audit = r }
}

func inviteEvent(action string, inv *Invite) audit.Event {
	return audit.Event{Action: action, TargetKind: "invite", TargetID: inv.ID.String(), Detail: map[string]string{"invitee_email": inv.Email, "role": roleLabel(inv.Role, inv.RoleID)}}
}

func roleLabel(r Role, roleID uuid.UUID) string {
	if r == RoleCustom {
		return string(r) + ":" + roleID.String()
	}
	return string(r)
}

func record(ctx context.Context, r audit.Recording, e audit.Event) error {
	return r.Do(ctx, func(context.Context) (audit.Event, error) { return e, nil })
}
