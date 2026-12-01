//go:build integration

package audit_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/db"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/testutil/pgtest"
	"altalune.id/opensheet/nanoid"
	"altalune.id/opensheet/schema"
)

func createRole(t *testing.T, admin *sql.DB, name, attrs string) {
	t.Helper()
	exec(t, admin, fmt.Sprintf(`CREATE ROLE %q %s`, name, attrs))
	t.Cleanup(func() {
		_, dropErr := admin.ExecContext(context.Background(), fmt.Sprintf(`DROP OWNED BY %q`, name))
		require.NoError(t, dropErr, "leaked objects owned by %s", name)
		_, dropErr = admin.ExecContext(context.Background(), fmt.Sprintf(`DROP ROLE IF EXISTS %q`, name))
		require.NoError(t, dropErr, "leaked role %s", name)
	})
	exec(t, admin, fmt.Sprintf(`GRANT %q TO CURRENT_USER`, name))
}

// TestAudit_UpdateDeleteRefusedPostgres runs as a NOBYPASSRLS app role. SECURITY: only SELECT and INSERT policies exist, so an UPDATE or DELETE touches no row, and a row for another org cannot be inserted.
func TestAudit_UpdateDeleteRefusedPostgres(t *testing.T) {
	h := pgtest.New(t)
	suffix := uniqueSuffix(t)
	ownerRole, appRole, pfx := "opensheet_auditowner_"+suffix, "opensheet_auditapp_"+suffix, "a"+suffix+"_"

	admin, err := db.Open(t.Context(), db.DBConfig{Driver: db.DriverPostgres, DSN: h.DSN}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })
	createRole(t, admin, ownerRole, "NOLOGIN BYPASSRLS")
	createRole(t, admin, appRole, "LOGIN PASSWORD 'pw' NOBYPASSRLS")
	for _, stmt := range []string{
		`GRANT USAGE, CREATE ON SCHEMA public TO %[1]q`,
		`GRANT USAGE ON SCHEMA public TO %[2]q`,
		`ALTER DEFAULT PRIVILEGES FOR ROLE %[1]q IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO %[2]q`,
		`ALTER DEFAULT PRIVILEGES FOR ROLE %[1]q IN SCHEMA public GRANT EXECUTE ON FUNCTIONS TO %[2]q`,
	} {
		exec(t, admin, fmt.Sprintf(stmt, ownerRole, appRole))
	}

	migDB, err := db.Open(t.Context(), db.DBConfig{Driver: db.DriverPostgres, DSN: h.DSN, Role: ownerRole, MaxOpenConns: 1}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = migDB.Close() })
	cfg := config.Defaults()
	cfg.DB.Driver = "postgres"
	cfg.DB.Schema = "public"
	cfg.DB.TablePrefix = pfx
	cfg.Tenant.RLSEnforce = true
	require.NoError(t, schema.MigrateUp(t.Context(), migDB, cfg))

	appConn, err := db.Open(t.Context(), db.DBConfig{Driver: db.DriverPostgres, DSN: pgtest.DSNWithUser(t, h.DSN, appRole, "pw"), MaxOpenConns: 2}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = appConn.Close() })
	var bypass bool
	require.NoError(t, appConn.QueryRowContext(t.Context(), `SELECT rolbypassrls FROM pg_roles WHERE rolname = current_user`).Scan(&bypass))
	require.False(t, bypass, "the app role must not hold BYPASSRLS or the checks below prove nothing")

	dbCfg := db.DBConfig{Driver: db.DriverPostgres, Schema: "public", TablePrefix: pfx}
	pool := db.Pool{W: appConn, R: appConn}
	pc := tenant.NewPgConn(appConn)
	rec := audit.NewRecorder(dbCfg, pool, pc)
	uow := tenant.NewUnitOfWork(dbCfg, pool, pc)

	orgID, otherID := uuid.New(), uuid.New()
	ctx := scoped(orgID)
	for _, c := range []context.Context{ctx, scoped(otherID)} {
		require.NoError(t, uow(c, func(ctx context.Context) error {
			return rec.Record(ctx, audit.Event{Action: "org.renamed", Detail: map[string]string{"to_name": "Acme"}})
		}))
	}
	entries, err := rec.List(ctx, audit.Filter{})
	require.NoError(t, err)
	require.Len(t, entries, 1, "row level security shows only the scoped org's entry")
	require.Equal(t, orgID, entries[0].OrgID)
	require.Equal(t, "Acme", entries[0].Detail["to_name"])

	require.NoError(t, tenant.RunInTx(t.Context(), pc, tenant.Context{OrgID: orgID}, func(ctx context.Context) error {
		tx, _ := db.CurrentTx(ctx)
		for _, stmt := range []string{"UPDATE " + pfx + "audit_events SET action = 'tampered'", "DELETE FROM " + pfx + "audit_events"} {
			res, err := tx.ExecContext(ctx, stmt)
			require.NoError(t, err)
			n, _ := res.RowsAffected()
			require.Zero(t, n, "%s must touch no row", stmt)
		}
		return nil
	}))
	entries, err = rec.List(ctx, audit.Filter{})
	require.NoError(t, err)
	require.Equal(t, "org.renamed", entries[0].Action, "the row survives untouched")

	err = uow(ctx, func(ctx context.Context) error {
		return rec.Record(tenant.Into(ctx, tenant.Context{OrgID: uuid.New()}), audit.Event{Action: "forged"})
	})
	require.Error(t, err, "a row for another org fails the INSERT policy")
}

func newBypassFixture(t *testing.T) (*audit.Recorder, tenant.UnitOfWork, *sql.DB, string) {
	t.Helper()
	h := pgtest.New(t)
	sqlDB := h.OpenDB(t)
	cfg := config.Defaults()
	cfg.DB.Driver = "postgres"
	cfg.DB.DSN = h.DSN
	cfg.DB.Schema = h.Schema
	cfg.DB.AllowBypassRLS = true
	cfg.Tenant.RLSEnforce = false
	require.NoError(t, schema.MigrateUp(t.Context(), sqlDB, cfg))
	dbCfg := db.DBConfig{Driver: db.DriverPostgres, Schema: h.Schema, TablePrefix: cfg.DB.TablePrefix}
	pool := db.Pool{W: sqlDB, R: sqlDB}
	pc := tenant.NewPgConn(sqlDB)
	return audit.NewRecorder(dbCfg, pool, pc), tenant.NewUnitOfWork(dbCfg, pool, pc), sqlDB, h.Schema + "." + cfg.DB.TablePrefix + "audit_events"
}

// SECURITY: with row level security off the policies are gone, so the trigger alone keeps the log append-only.
func TestAudit_AppendOnlyWithoutRLSPostgres(t *testing.T) {
	_, _, sqlDB, table := newBypassFixture(t)
	exec(t, sqlDB, "INSERT INTO "+table+" (id, org_id, actor_kind, action, occurred_at) VALUES (gen_random_uuid(), gen_random_uuid(), 'system', 'org.renamed', now())")
	for _, stmt := range []string{"UPDATE " + table + " SET action = 'tampered'", "DELETE FROM " + table} {
		_, err := sqlDB.ExecContext(t.Context(), stmt)
		require.Error(t, err, "%s must be refused", stmt)
	}
	var action string
	require.NoError(t, sqlDB.QueryRowContext(t.Context(), "SELECT action FROM "+table).Scan(&action))
	require.Equal(t, "org.renamed", action)
}

// SECURITY: row level security is off here, so the store's org predicate is the only guard.
func TestAudit_TenantCannotReadOtherOrgPostgres(t *testing.T) {
	rec, uow, _, _ := newBypassFixture(t)
	own, other := uuid.New(), uuid.New()
	for _, c := range []context.Context{scoped(own), scoped(other)} {
		require.NoError(t, uow(c, func(ctx context.Context) error {
			return rec.Record(ctx, audit.Event{Action: "member.removed"})
		}))
	}
	entries, err := rec.List(scoped(own), audit.Filter{})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, own, entries[0].OrgID)
}

func exec(t *testing.T, conn *sql.DB, stmt string) {
	t.Helper()
	_, err := conn.ExecContext(t.Context(), stmt)
	require.NoError(t, err)
}

func uniqueSuffix(t *testing.T) string {
	t.Helper()
	s, err := nanoid.New(10)
	require.NoError(t, err)
	return strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(s))
}

// SECURITY: row triggers never fire on TRUNCATE, so a statement trigger keeps the log append-only against it too.
func TestAudit_TruncateRefusedPostgres(t *testing.T) {
	_, _, sqlDB, table := newBypassFixture(t)
	exec(t, sqlDB, "INSERT INTO "+table+" (id, org_id, actor_kind, action, occurred_at) VALUES (gen_random_uuid(), gen_random_uuid(), 'system', 'org.renamed', now())")
	_, err := sqlDB.ExecContext(t.Context(), "TRUNCATE "+table)
	require.Error(t, err, "TRUNCATE must be refused")
	var n int
	require.NoError(t, sqlDB.QueryRowContext(t.Context(), "SELECT count(*) FROM "+table).Scan(&n))
	require.Equal(t, 1, n)
}

func TestAudit_CountSincePostgres(t *testing.T) {
	rec, uow, _, _ := newBypassFixture(t)
	org, other := uuid.New(), uuid.New()
	for _, c := range []context.Context{scoped(org), scoped(org), scoped(other)} {
		require.NoError(t, uow(c, func(ctx context.Context) error {
			return rec.Record(ctx, audit.Event{Action: "invite.sent"})
		}))
	}
	require.NoError(t, uow(scoped(org), func(ctx context.Context) error {
		return rec.Record(ctx, audit.Event{Action: "invite.revoked"})
	}))
	n, oldest, err := rec.CountSince(scoped(org), "invite.sent", time.Now().Add(-time.Hour))
	require.NoError(t, err)
	require.Equal(t, 2, n)
	require.WithinDuration(t, time.Now(), oldest, time.Minute)
	n, _, err = rec.CountSince(scoped(org), "invite.sent", time.Now().Add(time.Hour))
	require.NoError(t, err)
	require.Zero(t, n)
}
