//go:build integration

package user_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/db"
	"altalune.id/opensheet/internal/testutil/pgtest"
	"altalune.id/opensheet/internal/user"
	"altalune.id/opensheet/schema"
)

func TestPostgres_User_Prefs(t *testing.T) {
	store := newPostgresStoreForTest(t)
	t.Run("UpdateThemePrefs", func(t *testing.T) { assertThemePrefs(t, store) })
	t.Run("MarkTipsSeen", func(t *testing.T) { assertTipsSeen(t, store) })
	t.Run("MarkTipsSeenConcurrent", func(t *testing.T) { assertTipsSeenConcurrent(t, store) })
}

func TestPostgres_User_LastProject(t *testing.T) {
	h := pgtest.New(t)
	sqlDB := h.OpenDB(t)
	cfg := config.Defaults()
	cfg.DB.Driver = "postgres"
	cfg.DB.DSN = h.DSN
	cfg.DB.Schema = h.Schema
	cfg.DB.AllowBypassRLS = true
	require.NoError(t, schema.MigrateUp(t.Context(), sqlDB, cfg))
	store := user.NewStore(db.DBConfig{Driver: db.DriverPostgres, Schema: h.Schema, TablePrefix: cfg.DB.TablePrefix}, db.Pool{W: sqlDB, R: sqlDB})
	tbl := func(name string) string { return h.Schema + "." + cfg.DB.TablePrefix + name }

	assertLastProject(t, store, func(owner uuid.UUID) uuid.UUID {
		now := time.Now().UTC()
		orgID, projectID := uuid.New(), uuid.New()
		_, err := sqlDB.ExecContext(t.Context(), "INSERT INTO "+tbl("orgs")+" (id, slug, name, created_by, created_at, updated_at) VALUES ($1, $2, 'Acme', $3, $4, $4)", orgID, "acme-"+orgID.String()[:8], owner, now)
		require.NoError(t, err)
		_, err = sqlDB.ExecContext(t.Context(), "INSERT INTO "+tbl("projects")+" (id, org_id, slug, name, created_by, created_at, updated_at) VALUES ($1, $2, 'alpha', 'Alpha', $3, $4, $4)", projectID, orgID, owner, now)
		require.NoError(t, err)
		return projectID
	}, func(id uuid.UUID) {
		_, err := sqlDB.ExecContext(t.Context(), "DELETE FROM "+tbl("projects")+" WHERE id = $1", id)
		require.NoError(t, err)
	})

	var indexed bool
	require.NoError(t, sqlDB.QueryRowContext(t.Context(), "SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE schemaname = $1 AND indexname = $2)", h.Schema, cfg.DB.TablePrefix+"users_last_project_idx").Scan(&indexed))
	assert.True(t, indexed, "a project delete finds its pointing users through an index")
}
