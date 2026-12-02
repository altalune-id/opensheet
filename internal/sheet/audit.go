package sheet

import (
	"strconv"

	"altalune.id/opensheet/internal/platform/audit"
)

// WithAudit records each change to a sheet's write switch through r, in the save's transaction.
func WithAudit(r audit.Recording) Option {
	return func(o *options) { o.audit = r }
}

// SECURITY: ids only; the slug and tab name can carry Google user data that staff must not read in Activity.
func writesEvent(sh *Sheet) audit.Event {
	return audit.Event{Action: "sheet.writes_changed", TargetKind: "sheet", TargetID: sh.ID.String(), ProjectID: sh.ProjectID,
		Detail: map[string]string{"writable": strconv.FormatBool(sh.Writable)}}
}
