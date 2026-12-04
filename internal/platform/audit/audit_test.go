package audit_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"

	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/db"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/schema"
)

func newSQLiteRecorder(t *testing.T) (*audit.Recorder, db.Pool, string) {
	t.Helper()
	conn, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "audit.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	cfg := config.Defaults()
	require.NoError(t, schema.MigrateUp(context.Background(), conn, cfg))
	pool := db.Pool{W: conn, R: conn}
	return audit.NewRecorder(db.DBConfig{Driver: db.DriverSQLite, TablePrefix: cfg.DB.TablePrefix}, pool, nil), pool, cfg.DB.TablePrefix
}

func scoped(orgID uuid.UUID) context.Context {
	ctx := authz.AsSystem(tenant.Into(context.Background(), tenant.Context{OrgID: orgID}))
	return session.PrincipalInto(ctx, session.Principal{UserID: uuid.New(), Email: "owner@example.com"})
}

func record(ctx context.Context, t *testing.T, rec *audit.Recorder, pool db.Pool, action string) {
	t.Helper()
	require.NoError(t, db.RunInTx(ctx, pool, func(ctx context.Context) error {
		return rec.Record(ctx, audit.Event{Action: action})
	}))
}

func TestRecord_RefusesOutsideUnitOfWork(t *testing.T) {
	rec, _, _ := newSQLiteRecorder(t)
	err := rec.Record(scoped(uuid.New()), audit.Event{Action: "invite.sent"})
	assert.True(t, audit.IsNoUnitOfWorkError(err), "got %T: %v", err, err)
}

func TestRecord_RedactsDetail(t *testing.T) {
	rec, pool, _ := newSQLiteRecorder(t)
	ctx := scoped(uuid.New())
	require.NoError(t, db.RunInTx(ctx, pool, func(ctx context.Context) error {
		return rec.Record(ctx, audit.Event{Action: "apikey.created", TargetKind: "api_key", TargetID: "k1",
			Detail: map[string]string{"name": "ci", "secret": "osk_live_123", "token": "abc", "title": "Payroll"}})
	}))
	entries, err := rec.List(ctx, audit.Filter{})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, map[string]string{"name": "ci"}, entries[0].Detail, "keys off the allowlist never reach the row")
	assert.Equal(t, audit.ActorUser, entries[0].ActorKind)
	assert.Equal(t, "owner@example.com", entries[0].ActorEmail)
}

func TestRecord_KeyActor(t *testing.T) {
	rec, pool, _ := newSQLiteRecorder(t)
	keyID := uuid.New()
	ctx := session.PrincipalInto(tenant.Into(context.Background(), tenant.Context{OrgID: uuid.New()}), session.Principal{KeyID: keyID, KeyOwnerID: uuid.New()})
	record(ctx, t, rec, pool, "apikey.revoked")
	entries, err := rec.List(authz.AsSystem(ctx), audit.Filter{})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, audit.ActorAPIKey, entries[0].ActorKind)
	assert.Equal(t, keyID, entries[0].ActorID)
}

func TestAudit_StdioActor(t *testing.T) {
	rec, pool, _ := newSQLiteRecorder(t)
	orgID := uuid.New()
	base := tenant.Into(context.Background(), tenant.Context{OrgID: orgID})
	record(session.PrincipalInto(base, session.System(orgID, uuid.Nil, nil)), t, rec, pool, "sheet.created")
	record(session.PrincipalInto(base, session.Principal{}), t, rec, pool, "sheet.refreshed")
	withUser := session.System(orgID, uuid.Nil, nil)
	withUser.UserID = uuid.New()
	record(session.PrincipalInto(base, withUser), t, rec, pool, "sheet.renamed")

	entries, err := rec.List(authz.AsSystem(base), audit.Filter{})
	require.NoError(t, err)
	require.Len(t, entries, 3)
	got := map[string]audit.Entry{}
	for _, e := range entries {
		got[e.Action] = e
	}
	assert.Equal(t, audit.ActorSystem, got["sheet.created"].ActorKind)
	assert.Equal(t, map[string]string{"actor": "stdio"}, got["sheet.created"].Detail)
	assert.Equal(t, audit.ActorSystem, got["sheet.refreshed"].ActorKind)
	assert.Empty(t, got["sheet.refreshed"].Detail, "a background job names no actor")
	assert.Equal(t, audit.ActorUser, got["sheet.renamed"].ActorKind)
	assert.Empty(t, got["sheet.renamed"].Detail, "stdio is named only on a system actor")
}

func TestAudit_CallerCannotSupplyActor(t *testing.T) {
	rec, pool, _ := newSQLiteRecorder(t)
	ctx := scoped(uuid.New())
	require.NoError(t, db.RunInTx(ctx, pool, func(ctx context.Context) error {
		return rec.Record(ctx, audit.Event{Action: "sheet.created", Detail: map[string]string{"actor": "x", "name": "n"}})
	}))
	entries, err := rec.List(ctx, audit.Filter{})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, map[string]string{"name": "n"}, entries[0].Detail, "only Record names the stdio actor")
}

// SECURITY: SQLite has no row level security, so the triggers alone keep the log append-only.
func TestAudit_UpdateDeleteRefused(t *testing.T) {
	rec, pool, prefix := newSQLiteRecorder(t)
	ctx := scoped(uuid.New())
	record(ctx, t, rec, pool, "org.renamed")
	_, err := pool.W.ExecContext(ctx, "UPDATE "+prefix+"audit_events SET action = 'tampered'")
	require.ErrorContains(t, err, "append-only")
	_, err = pool.W.ExecContext(ctx, "DELETE FROM "+prefix+"audit_events")
	require.ErrorContains(t, err, "append-only")
	entries, err := rec.List(ctx, audit.Filter{})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "org.renamed", entries[0].Action)
}

func TestAudit_RollbackDropsEvent(t *testing.T) {
	rec, pool, _ := newSQLiteRecorder(t)
	uow := tenant.NewUnitOfWork(db.DBConfig{Driver: db.DriverSQLite}, pool, nil)
	r := audit.Recording{UoW: uow, Rec: rec}
	ctx := scoped(uuid.New())
	boom := errors.New("boom")

	err := r.Do(ctx, func(context.Context) (audit.Event, error) { return audit.Event{Action: "never"}, boom })
	require.ErrorIs(t, err, boom)

	err = uow(ctx, func(ctx context.Context) error {
		if err := r.Do(ctx, func(context.Context) (audit.Event, error) { return audit.Event{Action: "rolled.back"}, nil }); err != nil {
			return err
		}
		return boom
	})
	require.ErrorIs(t, err, boom)

	entries, err := rec.List(ctx, audit.Filter{})
	require.NoError(t, err)
	assert.Empty(t, entries, "a failed write or a rolled-back unit of work leaves no event")
}

func TestAudit_FailedRecordFailsTheChange(t *testing.T) {
	rec, pool, prefix := newSQLiteRecorder(t)
	uow := tenant.NewUnitOfWork(db.DBConfig{Driver: db.DriverSQLite}, pool, nil)
	r := audit.Recording{UoW: uow, Rec: rec}
	_, err := pool.W.Exec("CREATE TABLE probe (n INTEGER)")
	require.NoError(t, err)
	_, err = pool.W.Exec("DROP TABLE " + prefix + "audit_events")
	require.NoError(t, err)

	err = r.Do(scoped(uuid.New()), func(ctx context.Context) (audit.Event, error) {
		tx, _ := db.CurrentTx(ctx)
		_, err := tx.ExecContext(ctx, "INSERT INTO probe VALUES (1)")
		return audit.Event{Action: "probe.added"}, err
	})
	require.Error(t, err)
	var n int
	require.NoError(t, pool.W.QueryRow("SELECT count(*) FROM probe").Scan(&n))
	assert.Zero(t, n, "the change rolls back when its event cannot be written")
}

// SECURITY: SQLite has no row level security, so the store's org predicate is the only guard.
func TestAudit_TenantCannotReadOtherOrg(t *testing.T) {
	rec, pool, _ := newSQLiteRecorder(t)
	own, other := uuid.New(), uuid.New()
	record(scoped(own), t, rec, pool, "first")
	record(scoped(own), t, rec, pool, "second")
	record(scoped(other), t, rec, pool, "foreign")
	entries, err := rec.List(scoped(own), audit.Filter{})
	require.NoError(t, err)
	require.Len(t, entries, 2)
	for _, e := range entries {
		assert.Equal(t, own, e.OrgID)
	}
}

func TestList_CursorPagesTiedTimes(t *testing.T) {
	rec, pool, _ := newSQLiteRecorder(t)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	audit.SetClock(rec, func() time.Time { return at })
	ctx := scoped(uuid.New())
	for range 5 {
		record(ctx, t, rec, pool, "tied")
	}
	seen := map[uuid.UUID]bool{}
	f := audit.Filter{Limit: 2}
	for page := 0; page < 5; page++ {
		entries, err := rec.List(ctx, f)
		require.NoError(t, err)
		for _, e := range entries {
			require.False(t, seen[e.ID], "entry %s repeated across pages", e.ID)
			seen[e.ID] = true
		}
		if len(entries) < f.Limit {
			break
		}
		last := entries[len(entries)-1]
		f.Before = audit.Cursor{At: last.OccurredAt, ID: last.ID}
	}
	assert.Len(t, seen, 5, "the (time, id) cursor reaches every entry once")
}

func TestCursor_RoundTrip(t *testing.T) {
	c := audit.Cursor{At: time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC), ID: uuid.New()}
	got, err := audit.ParseCursor(c.String())
	require.NoError(t, err)
	assert.Equal(t, c, got)
	_, err = audit.ParseCursor("nope")
	require.Error(t, err)
}

// SECURITY: the log is readable with members:write over every project, or on a staff support visit; a restricted grant reads nothing.
func TestList_RequiresOrgWideMembersWrite(t *testing.T) {
	rec, pool, _ := newSQLiteRecorder(t)
	orgID := uuid.New()
	record(scoped(orgID), t, rec, pool, "org.renamed")
	bound := func(perms []string, all bool, readOnly bool) context.Context {
		ctx := tenant.Into(context.Background(), tenant.Context{OrgID: orgID, ReadOnly: readOnly})
		return session.PrincipalInto(ctx, session.Principal{UserID: uuid.New(), Source: session.SourceOIDC, Held: perms, HeldOrgID: orgID,
			Member: session.Grant{OrgID: orgID, All: all}})
	}
	_, err := rec.List(bound([]string{"members:write"}, false, false), audit.Filter{})
	assert.True(t, authz.IsDeniedError(err), "a restricted grant: %v", err)
	_, err = rec.List(bound([]string{"members:read"}, true, false), audit.Filter{})
	assert.True(t, authz.IsDeniedError(err), "members:read alone: %v", err)
	_, err = rec.List(tenant.Into(context.Background(), tenant.Context{OrgID: orgID}), audit.Filter{})
	assert.True(t, authz.IsDeniedError(err), "no principal: %v", err)
	entries, err := rec.List(bound([]string{"members:write"}, true, false), audit.Filter{})
	require.NoError(t, err)
	assert.Len(t, entries, 1)
	_, err = rec.List(bound([]string{"members:read"}, true, true), audit.Filter{})
	require.NoError(t, err, "a support visit reads the log")
}
