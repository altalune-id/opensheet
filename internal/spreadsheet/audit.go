package spreadsheet

import (
	"context"
	"strconv"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/platform/audit"
)

// WithAudit records binds onto another person's credential and write switches through r, in the change's transaction.
func WithAudit(r audit.Recording) Option {
	return func(s *Service) { s.audit = r }
}

func (s *Service) recorded(ctx context.Context, write func(ctx context.Context) error, events ...audit.Event) error {
	if len(events) == 0 {
		return write(ctx)
	}
	return s.audit.Do(ctx, func(ctx context.Context) (audit.Event, error) {
		if err := write(ctx); err != nil {
			return audit.Event{}, err
		}
		last := len(events) - 1
		for _, e := range events[:last] {
			if err := s.audit.Do(ctx, func(context.Context) (audit.Event, error) { return e, nil }); err != nil {
				return audit.Event{}, err
			}
		}
		return events[last], nil
	})
}

// SECURITY: ids only; the spreadsheet's title is Google user data that staff must not read in Activity.
func bindEvents(sp *Spreadsheet, foreign bool) []audit.Event {
	if !foreign {
		return nil
	}
	return []audit.Event{{Action: "spreadsheet.credential_bound", TargetKind: "spreadsheet", TargetID: sp.ID.String(), ProjectID: sp.ProjectID,
		Detail: map[string]string{"credential_id": sp.CredentialID.String()}}}
}

func writesEvent(id, projectID uuid.UUID, writable bool) audit.Event {
	return audit.Event{Action: "spreadsheet.writes_changed", TargetKind: "spreadsheet", TargetID: id.String(), ProjectID: projectID,
		Detail: map[string]string{"writable": strconv.FormatBool(writable)}}
}
