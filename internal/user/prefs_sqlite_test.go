package user_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	pdb "altalune.id/opensheet/internal/platform/db"
	"altalune.id/opensheet/internal/user"
)

func TestSQLiteStore_Prefs(t *testing.T) {
	db, dbcfg := openMemSQLite(t)
	store := user.NewStore(dbcfg, pdb.Pool{W: db, R: db})
	tbl := func(name string) string { return dbcfg.TablePrefix + name }
	t.Run("UpdateThemePrefs", func(t *testing.T) { assertThemePrefs(t, store) })
	t.Run("MarkTipsSeen", func(t *testing.T) { assertTipsSeen(t, store) })
	t.Run("MarkTipsSeenConcurrent", func(t *testing.T) { assertTipsSeenConcurrent(t, store) })
	t.Run("LastProject", func(t *testing.T) {
		assertLastProject(t, store, func(owner uuid.UUID) uuid.UUID {
			now := time.Now().UTC().Format(time.RFC3339Nano)
			orgID, projectID := uuid.New(), uuid.New()
			_, err := db.ExecContext(t.Context(), "INSERT INTO "+tbl("orgs")+" (id, slug, name, created_by, created_at, updated_at) VALUES (?, ?, 'Acme', ?, ?, ?)", orgID.String(), "acme-"+orgID.String()[:8], owner.String(), now, now)
			require.NoError(t, err)
			_, err = db.ExecContext(t.Context(), "INSERT INTO "+tbl("projects")+" (id, org_id, slug, name, created_by, created_at, updated_at) VALUES (?, ?, 'alpha', 'Alpha', ?, ?, ?)", projectID.String(), orgID.String(), owner.String(), now, now)
			require.NoError(t, err)
			return projectID
		}, func(id uuid.UUID) {
			_, err := db.ExecContext(t.Context(), "DELETE FROM "+tbl("projects")+" WHERE id = ?", id.String())
			require.NoError(t, err)
		})
	})
}
