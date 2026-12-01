package spreadsheet_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/db"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/spreadsheet"
	"altalune.id/opensheet/schema"
)

func TestSQLiteStore_EnrollsInTheUnitOfWork(t *testing.T) {
	ctx := context.Background()
	cfg := config.Defaults()
	dbCfg := db.DBConfig{Driver: db.DriverSQLite, DSN: filepath.Join(t.TempDir(), "spreadsheet.db"), TablePrefix: cfg.DB.TablePrefix}
	pool, err := db.OpenPool(ctx, dbCfg, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	require.NoError(t, schema.MigrateUp(ctx, pool.W, cfg))
	tc := tenant.Context{OrgID: uuid.New(), ProjectID: uuid.New(), UserID: uuid.New()}
	seedSQLiteTenant(t, pool.W, cfg.DB.TablePrefix, tc)
	credentialID := seedSQLiteCredential(t, pool.W, cfg.DB.TablePrefix, tc, "primary")
	store := spreadsheet.NewStore(dbCfg, pool, nil)
	uow := tenant.NewUnitOfWork(dbCfg, pool, nil)

	sp, err := spreadsheet.New(tc.OrgID, tc.ProjectID, credentialID, "FILE", "Prices")
	require.NoError(t, err)
	start := time.Now()
	err = uow(tenant.Into(ctx, tc), func(ctx context.Context) error {
		if err := store.Save(ctx, sp); err != nil {
			return err
		}
		if _, err := store.ByID(ctx, sp.ID); err != nil {
			return err
		}
		if _, err := store.ByGoogleFileID(ctx, tc.OrgID, tc.ProjectID, "FILE"); err != nil {
			return err
		}
		got, err := store.List(ctx, tc.OrgID, tc.ProjectID)
		if err != nil {
			return err
		}
		require.Len(t, got, 1, "a read inside the unit of work must see its own write")
		return store.Delete(ctx, sp.ID)
	})
	require.NoError(t, err)
	require.Less(t, time.Since(start), 2*time.Second, "a store call outside the transaction waits out busy_timeout")
}
