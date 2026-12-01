package webhook

import (
	"context"
	"net/url"
	"strings"

	"altalune.id/opensheet/internal/platform/audit"
)

// WithAudit records endpoint creates, updates, secret rotations and deletes through r, in the change's transaction.
func WithAudit(r audit.Recording) Option {
	return func(s *Service) { s.audit = r }
}

func (s *Service) audited(ctx context.Context, e audit.Event) error {
	return s.audit.Do(ctx, func(context.Context) (audit.Event, error) { return e, nil })
}

// SECURITY: carries the URL's host only, since a path or query may hold a receiver's secret.
func endpointEvent(action string, e *Endpoint) audit.Event {
	host := ""
	if u, err := url.Parse(e.URL); err == nil {
		host = u.Hostname()
	}
	types := make([]string, 0, len(e.EventTypes))
	for _, t := range e.EventTypes {
		types = append(types, string(t))
	}
	return audit.Event{Action: action, TargetKind: "webhook_endpoint", TargetID: e.ID.String(), ProjectID: e.ProjectID,
		Detail: map[string]string{"host": host, "events": strings.Join(types, " ")}}
}
