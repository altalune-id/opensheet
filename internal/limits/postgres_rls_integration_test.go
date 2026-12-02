//go:build integration

package limits_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/db"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/testutil/pgtest"
	"altalune.id/opensheet/nanoid"
	"altalune.id/opensheet/schema"
)

func createRole(t *testing.T, admin *sql.DB, name, attrs string) {
	t.Helper()
	_, err := admin.ExecContext(t.Context(), fmt.Sprintf(`CREATE ROLE %q %s`, name, attrs))
	require.NoError(t, err)
	t.Cleanup(func() {
		_, dropErr := admin.ExecContext(context.Background(), fmt.Sprintf(`DROP OWNED BY %q`, name))
		require.NoError(t, dropErr, "leaked objects owned by %s", name)
		_, dropErr = admin.ExecContext(context.Background(), fmt.Sprintf(`DROP ROLE IF EXISTS %q`, name))
		require.NoError(t, dropErr, "leaked role %s", name)
	})
	_, err = admin.ExecContext(t.Context(), fmt.Sprintf(`GRANT %q TO CURRENT_USER`, name))
	require.NoError(t, err)
}

// SECURITY: runs as a NOBYPASSRLS app role, the only fixture where a read outside the tenant scope loses the org row.
func TestPostgresStore_ReadsOutsideAUnitOfWorkSeeTheOrg(t *testing.T) {
	h := pgtest.New(t)
	raw, err := nanoid.New(10)
	require.NoError(t, err)
	suffix := strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(raw))
	ownerRole, appRole, prefix := "opensheet_limowner_"+suffix, "opensheet_limapp_"+suffix, "t"+suffix+"_"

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
		_, err = admin.ExecContext(t.Context(), fmt.Sprintf(stmt, ownerRole, appRole))
		require.NoError(t, err)
	}
	ownerDB, err := db.Open(t.Context(), db.DBConfig{Driver: db.DriverPostgres, DSN: h.DSN, Role: ownerRole, MaxOpenConns: 1}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ownerDB.Close() })
	cfg := config.Defaults()
	cfg.DB.Driver = "postgres"
	cfg.DB.DSN = h.DSN
	cfg.DB.Schema = "public"
	cfg.DB.TablePrefix = prefix
	cfg.Tenant.RLSEnforce = true
	require.NoError(t, schema.MigrateUp(t.Context(), ownerDB, cfg))

	userID, orgID, projectID := uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO public." + prefix + "users (id, email, name, avatar_url, is_admin, created_at, updated_at) VALUES ($1, $2, '', '', false, now(), now())", []any{userID, userID.String() + "@x.co"}},
		{"INSERT INTO public." + prefix + "orgs (id, slug, name, created_by, created_at, updated_at, plan) VALUES ($1, 'acme', 'Acme', $2, now(), now(), 'pro')", []any{orgID, userID}},
		{"INSERT INTO public." + prefix + "projects (id, org_id, slug, name, created_by, created_at, updated_at) VALUES ($1, $2, 'web', 'Web', $3, now(), now())", []any{projectID, orgID, userID}},
		{"INSERT INTO public." + prefix + "plan_limits (plan, key, value, updated_at) VALUES ('pro', $1, 7, now()), ('pro', $2, 9, now())", []any{string(limits.OrgProjects), string(limits.ProjectSheets)}},
	} {
		_, err = ownerDB.ExecContext(t.Context(), q.sql, q.args...)
		require.NoError(t, err)
	}

	appDB, err := db.Open(t.Context(), db.DBConfig{Driver: db.DriverPostgres, DSN: pgtest.DSNWithUser(t, h.DSN, appRole, "pw"), MaxOpenConns: 2}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = appDB.Close() })
	store := limits.NewStore(db.DBConfig{Driver: db.DriverPostgres, Schema: "public", TablePrefix: prefix}, db.Pool{W: appDB, R: appDB})
	ctx := tenant.Into(t.Context(), tenant.Context{OrgID: orgID, ProjectID: projectID, UserID: userID})

	v, ok, err := store.Resolve(ctx, limits.OrgProjects, limits.Subject{Kind: limits.SubjectOrg, ID: orgID})
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, int64(7), v, "the org's own plan must resolve, not the default plan")

	v, ok, err = store.Resolve(ctx, limits.ProjectSheets, limits.Subject{Kind: limits.SubjectProject, ID: projectID})
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, int64(9), v, "a project resolves its org's plan")

	name, err := store.OrgName(ctx, orgID)
	require.NoError(t, err)
	require.Equal(t, "Acme", name)
}
