//go:build integration

package schema_test

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/schema"
)

func TestMigration_UserPrefsAdditivePostgres(t *testing.T) {
	migDB, prefix, exec := rolesPostgresDB(t, "userprefs")
	cfg := migrationConfig(prefix)
	require.NoError(t, schema.MigrateUp(t.Context(), migDB, cfg))
	require.NoError(t, schema.MigrateDownTo(t.Context(), migDB, cfg, 22))

	p := "public." + prefix
	t0 := "2026-01-01T00:00:00Z"
	const project = "00000000-0000-0000-0000-0000000000d1"
	require.NoError(t, exec(`INSERT INTO `+p+`users (id, email, name, avatar_url, is_admin, created_at, updated_at) VALUES ($1, 'u1@x.co', 'U', '', false, $2, $2)`, rolesUser, t0))
	require.NoError(t, exec(`INSERT INTO `+p+`orgs (id, slug, name, created_by, created_at, updated_at) VALUES ($1, 'o', 'O', $2, $3, $3)`, rolesOrg, rolesUser, t0))
	require.NoError(t, exec(`INSERT INTO `+p+`projects (id, org_id, slug, name, created_by, created_at, updated_at) VALUES ($1, $2, 'p', 'P', $3, $4, $4)`, project, rolesOrg, rolesUser, t0))

	require.NoError(t, schema.MigrateUp(t.Context(), migDB, cfg))

	var theme, mode, tips string
	var last sql.NullString
	require.NoError(t, migDB.QueryRowContext(t.Context(), `SELECT theme, color_mode, tips_seen, last_project_id FROM `+p+`users WHERE id = $1`, rolesUser).Scan(&theme, &mode, &tips, &last))
	require.Empty(t, theme)
	require.Empty(t, mode)
	require.Equal(t, "[]", tips)
	require.False(t, last.Valid, "an existing user has no last project")

	require.NoError(t, exec(`UPDATE `+p+`users SET last_project_id = $1 WHERE id = $2`, project, rolesUser))
	require.NoError(t, exec(`DELETE FROM `+p+`projects WHERE id = $1`, project))
	require.NoError(t, migDB.QueryRowContext(t.Context(), `SELECT last_project_id FROM `+p+`users WHERE id = $1`, rolesUser).Scan(&last))
	require.False(t, last.Valid, "deleting the project clears the hint")

	require.NoError(t, schema.MigrateDownTo(t.Context(), migDB, cfg, 22))
	var name string
	require.NoError(t, migDB.QueryRowContext(t.Context(), `SELECT name FROM `+p+`users WHERE id = $1`, rolesUser).Scan(&name))
	require.Equal(t, "U", name, "down keeps the user")
	require.Error(t, exec(`SELECT theme FROM `+p+`users`), "down drops the columns")
}
