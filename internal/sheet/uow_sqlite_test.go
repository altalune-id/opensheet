package sheet_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/db"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/sheet"
	"altalune.id/opensheet/schema"
)

func TestSQLiteStore_EnrollsInTheUnitOfWork(t *testing.T) {
	ctx := context.Background()
	cfg := config.Defaults()
	prefix := cfg.DB.TablePrefix
	dbCfg := db.DBConfig{Driver: db.DriverSQLite, DSN: filepath.Join(t.TempDir(), "sheet.db"), TablePrefix: prefix}
	pool, err := db.OpenPool(ctx, dbCfg, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	require.NoError(t, schema.MigrateUp(ctx, pool.W, cfg))
	userID, orgID := seedUserAndOrg(t, pool.W, prefix)
	projectID := seedProject(t, pool.W, prefix, orgID, userID, "web")
	credentialID := seedCredential(t, pool.W, prefix, orgID, projectID, userID, "primary")
	spreadsheetID := seedSpreadsheet(t, pool.W, prefix, orgID, projectID, credentialID, "gfile-1")
	store := sheet.NewStore(dbCfg, pool, nil)
	uow := tenant.NewUnitOfWork(dbCfg, pool, nil)

	sh, err := sheet.New(sheet.NewParams{OrgID: orgID, ProjectID: projectID, SpreadsheetID: spreadsheetID, Tab: "Kamar", Slug: "prices", Visibility: sheet.VisibilityPublic, CacheTTL: 90 * time.Second})
	require.NoError(t, err)
	start := time.Now()
	err = uow(tenant.Into(ctx, tenant.Context{OrgID: orgID, ProjectID: projectID, UserID: userID}), func(ctx context.Context) error {
		if err := store.Save(ctx, sh); err != nil {
			return err
		}
		if _, err := store.ByID(ctx, sh.ID); err != nil {
			return err
		}
		if _, err := store.BySlug(ctx, orgID, projectID, "prices"); err != nil {
			return err
		}
		got, err := store.List(ctx, orgID, projectID)
		if err != nil {
			return err
		}
		require.Len(t, got, 1, "a read inside the unit of work must see its own write")
		return store.Delete(ctx, sh.ID)
	})
	require.NoError(t, err)
	require.Less(t, time.Since(start), 2*time.Second, "a store call outside the transaction waits out busy_timeout")
}
