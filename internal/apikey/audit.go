package apikey

import (
	"strings"

	"altalune.id/opensheet/internal/platform/audit"
)

// WithAudit records key mints, grant changes and revokes through r, in the change's transaction.
func WithAudit(r audit.Recording) Option {
	return func(s *Service) { s.audit = r }
}

func keyEvent(action string, k *APIKey) audit.Event {
	projects := "all"
	switch {
	case k.Kind == KindProject:
		projects = k.ProjectID.String()
	case !k.AllProjects:
		ids := make([]string, 0, len(k.ProjectIDs))
		for _, id := range k.ProjectIDs {
			ids = append(ids, id.String())
		}
		projects = strings.Join(ids, ",")
	}
	return audit.Event{Action: action, TargetKind: "api_key", TargetID: k.ID.String(), ProjectID: k.ProjectID,
		Detail: map[string]string{"name": k.Name, "kind": string(k.Kind), "scopes": strings.Join(k.Scopes, " "), "projects": projects}}
}
