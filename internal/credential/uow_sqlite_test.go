package credential_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/credential"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/db"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/schema"
)

func TestSQLiteStore_EnrollsInTheUnitOfWork(t *testing.T) {
	ctx := context.Background()
	cfg := config.Defaults()
	dbCfg := db.DBConfig{Driver: db.DriverSQLite, DSN: filepath.Join(t.TempDir(), "credential.db"), TablePrefix: cfg.DB.TablePrefix}
	pool, err := db.OpenPool(ctx, dbCfg, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	require.NoError(t, schema.MigrateUp(ctx, pool.W, cfg))
	userID, orgID, projID := seedProject(t, pool.W, cfg.DB.TablePrefix)
	tc := tenant.Context{OrgID: orgID, ProjectID: projID, UserID: userID}
	f := &sqliteFixture{tc: tc}
	c := f.newCredential(t, "primary")
	store := credential.NewStore(dbCfg, pool, nil)
	uow := tenant.NewUnitOfWork(dbCfg, pool, nil)

	start := time.Now()
	err = uow(tenant.Into(ctx, tc), func(ctx context.Context) error {
		if err := store.Save(ctx, c); err != nil {
			return err
		}
		if _, err := store.ByID(ctx, c.ID); err != nil {
			return err
		}
		got, err := store.List(ctx, orgID, projID)
		if err != nil {
			return err
		}
		require.Len(t, got, 1, "a read inside the unit of work must see its own write")
		return store.Delete(ctx, c.ID)
	})
	require.NoError(t, err)
	require.Less(t, time.Since(start), 2*time.Second, "a store call outside the transaction waits out busy_timeout")
}
