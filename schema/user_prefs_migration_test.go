package schema

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigration_UserPrefsAdditive(t *testing.T) {
	db, cfg := rolesSQLiteDB(t)
	ctx := context.Background()
	require.NoError(t, MigrateUp(ctx, db, cfg))
	require.NoError(t, MigrateDownTo(ctx, db, cfg, 19))

	exec := func(q string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, q, args...)
		require.NoError(t, err, q)
	}
	const ts = "2026-01-01T00:00:00Z"
	exec(`INSERT INTO opensheet_users (id, email, name, avatar_url, is_admin, created_at, updated_at) VALUES ('u1', 'u1@x.co', 'U', '', 0, ?, ?)`, ts, ts)
	exec(`INSERT INTO opensheet_orgs (id, slug, name, created_by, created_at, updated_at) VALUES ('o1', 'o1', 'O', 'u1', ?, ?)`, ts, ts)
	exec(`INSERT INTO opensheet_projects (id, org_id, slug, name, created_by, created_at, updated_at) VALUES ('p1', 'o1', 'p', 'P', 'u1', ?, ?)`, ts, ts)

	require.NoError(t, MigrateUp(ctx, db, cfg))

	var theme, mode, tips string
	var last sql.NullString
	require.NoError(t, db.QueryRowContext(ctx, `SELECT theme, color_mode, tips_seen, last_project_id FROM opensheet_users WHERE id = 'u1'`).Scan(&theme, &mode, &tips, &last))
	require.Empty(t, theme)
	require.Empty(t, mode)
	require.Equal(t, "[]", tips)
	require.False(t, last.Valid, "an existing user has no last project")

	exec(`UPDATE opensheet_users SET last_project_id = 'p1' WHERE id = 'u1'`)
	exec(`DELETE FROM opensheet_projects WHERE id = 'p1'`)
	require.NoError(t, db.QueryRowContext(ctx, `SELECT last_project_id FROM opensheet_users WHERE id = 'u1'`).Scan(&last))
	require.False(t, last.Valid, "deleting the project clears the hint")

	require.NoError(t, MigrateDownTo(ctx, db, cfg, 19))
	var name string
	require.NoError(t, db.QueryRowContext(ctx, `SELECT name FROM opensheet_users WHERE id = 'u1'`).Scan(&name))
	require.Equal(t, "U", name, "down keeps the user")
	_, err := db.ExecContext(ctx, `SELECT theme FROM opensheet_users`)
	require.Error(t, err, "down drops the columns")
}
