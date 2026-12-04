// Package audit records who did what in an org, in the same transaction as the change it describes.
package audit

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/db"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/reqid"
)

// ActorKind names who acted.
type ActorKind string

const (
	// ActorUser is a person acting in their own org.
	ActorUser ActorKind = "user"
	// ActorStaff is platform staff acting in a support session.
	ActorStaff ActorKind = "staff"
	// ActorAPIKey is an API key.
	ActorAPIKey ActorKind = "api_key"
	// ActorSystem is the platform itself: a job, a scheduler or an operator command.
	ActorSystem ActorKind = "system"
)

// Event is what a caller reports; the org, actor and request come from ctx.
type Event struct {
	Action     string
	TargetKind string
	TargetID   string
	Reason     string
	ProjectID  uuid.UUID
	Detail     map[string]string
}

// Entry is one recorded event.
type Entry struct {
	ID         uuid.UUID
	OrgID      uuid.UUID
	ProjectID  uuid.UUID
	ActorKind  ActorKind
	ActorID    uuid.UUID
	ActorEmail string
	Action     string
	TargetKind string
	TargetID   string
	Reason     string
	RequestID  string
	Detail     map[string]string
	OccurredAt time.Time
}

// Filter pages an org's entries, newest first; Before is the cursor from the last entry of the previous page.
type Filter struct {
	Limit  int
	Before Cursor
}

// Cursor names an entry by its time and id, so entries recorded in the same instant page without gaps or repeats.
type Cursor struct {
	At time.Time
	ID uuid.UUID
}

// IsZero reports whether c names no entry.
func (c Cursor) IsZero() bool { return c.At.IsZero() }

// String encodes c for a query string.
func (c Cursor) String() string {
	return c.At.UTC().Format(time.RFC3339Nano) + "_" + c.ID.String()
}

// ParseCursor decodes a Cursor written by String.
func ParseCursor(raw string) (Cursor, error) {
	at, id, ok := strings.Cut(raw, "_")
	if !ok {
		return Cursor{}, fmt.Errorf("audit: cursor %q: missing id", raw)
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return Cursor{}, fmt.Errorf("audit: cursor time: %w", err)
	}
	u, err := uuid.Parse(id)
	if err != nil {
		return Cursor{}, fmt.Errorf("audit: cursor id: %w", err)
	}
	return Cursor{At: t.UTC(), ID: u}, nil
}

// DefaultLimit is the page size when Filter.Limit is zero.
const DefaultLimit = 50

//nolint:gochecknoglobals // Immutable allowlist; not runtime state.
var detailKeys = map[string]bool{
	"role": true, "from_role": true, "to_role": true,
	"name": true, "from_name": true, "to_name": true,
	"invitee_email": true, "user_email": true, "key": true, "value": true, "plan": true,
	"subject_kind": true, "subject_id": true, "kind": true, "scopes": true,
	"host": true, "events": true, "projects": true, "writable": true,
	"credential_id": true, "owner_id": true, "actor": true,
}

type store interface {
	insert(ctx context.Context, e Entry) error
	list(ctx context.Context, orgID uuid.UUID, f Filter) ([]Entry, error)
	countSince(ctx context.Context, orgID uuid.UUID, action string, since time.Time) (int, time.Time, error)
}

// Recorder writes and reads audit entries.
type Recorder struct {
	store store
	now   func() time.Time
}

// Record appends e for the org on ctx, inside the unit of work on ctx. SECURITY: Detail keys off the allowlist are dropped, so a caller cannot log a secret by accident.
func (r *Recorder) Record(ctx context.Context, e Event) error {
	tc, err := tenant.From(ctx)
	if err != nil {
		return err
	}
	if _, ok := db.CurrentTx(ctx); !ok {
		return &NoUnitOfWorkError{Action: e.Action}
	}
	p := session.PrincipalFrom(ctx)
	kind, actorID, email := actorOf(p, tc)
	detail := Redact(e.Detail)
	if kind == ActorSystem && p.Source == session.SourceSystem {
		detail["actor"] = "stdio"
	}
	entry := Entry{
		ID:         uuid.New(),
		OrgID:      tc.OrgID,
		ProjectID:  e.ProjectID,
		ActorKind:  kind,
		ActorID:    actorID,
		ActorEmail: email,
		Action:     e.Action,
		TargetKind: e.TargetKind,
		TargetID:   e.TargetID,
		Reason:     e.Reason,
		RequestID:  reqid.FromContext(ctx),
		Detail:     detail,
		OccurredAt: r.now().UTC(),
	}
	if err := r.store.insert(ctx, entry); err != nil {
		return fmt.Errorf("audit: record %s: %w", e.Action, err)
	}
	return nil
}

// List returns the org on ctx's entries, newest first. SECURITY: the one owner of who reads the log: members:write over every project, or a staff support visit.
func (r *Recorder) List(ctx context.Context, f Filter) ([]Entry, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	if !authz.SupportVisit(ctx) {
		if err := authz.CanOrgWide(ctx, authz.MembersWrite); err != nil {
			return nil, err
		}
	}
	if f.Limit <= 0 {
		f.Limit = DefaultLimit
	}
	out, err := r.store.list(ctx, tc.OrgID, f)
	if err != nil {
		return nil, fmt.Errorf("audit: list: %w", err)
	}
	return out, nil
}

// CountSince counts the org on ctx's entries of action at or after since, with the oldest one's time.
func (r *Recorder) CountSince(ctx context.Context, action string, since time.Time) (int, time.Time, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return 0, time.Time{}, err
	}
	n, oldest, err := r.store.countSince(ctx, tc.OrgID, action, since.UTC())
	if err != nil {
		return 0, time.Time{}, fmt.Errorf("audit: count: %w", err)
	}
	return n, oldest, nil
}

// Redact keeps only the allowlisted keys of detail.
func Redact(detail map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range maps.All(detail) {
		if detailKeys[k] {
			out[k] = v
		}
	}
	return out
}

// NOTE: with no principal, the scope's user acts, as when a person joins through an invite link or at sign-in.
func actorOf(p session.Principal, tc tenant.Context) (ActorKind, uuid.UUID, string) {
	switch {
	case p.KeyID != uuid.Nil:
		return ActorAPIKey, p.KeyID, ""
	case p.UserID != uuid.Nil && p.Support != nil && p.Support.OrgID == tc.OrgID:
		return ActorStaff, p.UserID, p.Email
	case p.UserID != uuid.Nil:
		return ActorUser, p.UserID, p.Email
	case tc.UserID != uuid.Nil:
		return ActorUser, tc.UserID, ""
	default:
		return ActorSystem, uuid.Nil, ""
	}
}
