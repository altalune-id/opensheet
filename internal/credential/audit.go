package credential

import "altalune.id/opensheet/internal/platform/audit"

// WithAudit records service account uploads and credential deletes through r, in the change's transaction.
func WithAudit(r audit.Recording) ServiceOption {
	return func(s *Service) { s.audit = r }
}

// WithConnectAudit records each connected or reconnected Google account through r, in the save's transaction.
func WithConnectAudit(r audit.Recording) ConnectOption {
	return func(w *ConnectWorkflow) { w.audit = r }
}

// SECURITY: id and kind only; the name and account email are Google user data that staff must not read in Activity.
func credentialEvent(action string, c *Credential) audit.Event {
	return audit.Event{Action: action, TargetKind: "credential", TargetID: c.ID.String(), ProjectID: c.ProjectID, Detail: map[string]string{"kind": string(c.Kind)}}
}
