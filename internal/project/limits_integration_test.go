//go:build integration

package project_test

import (
	"database/sql"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/db"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/project"
	"altalune.id/opensheet/internal/testutil/fakes"
	"altalune.id/opensheet/internal/testutil/pgtest"
	"altalune.id/opensheet/schema"
)

func TestLimits_ConcurrentCreatesStopAtLimit_Postgres(t *testing.T) {
	h := pgtest.New(t)
	sqlDB := h.OpenDB(t)
	cfg := config.Defaults()
	cfg.DB.Driver = "postgres"
	cfg.DB.DSN = h.DSN
	cfg.DB.Schema = h.Schema
	cfg.DB.AllowBypassRLS = true
	require.NoError(t, schema.MigrateUp(t.Context(), sqlDB, cfg))
	userID, orgID := seedUserAndOrg(t, sqlDB, cfg.DB.TablePrefix)

	dbCfg := db.DBConfig{Driver: db.DriverPostgres, Schema: h.Schema, TablePrefix: cfg.DB.TablePrefix}
	pool := db.Pool{W: sqlDB, R: sqlDB}
	pc := tenant.NewPgConn(sqlDB)
	svc := project.NewService(slowList{project.NewStore(dbCfg, pool, pc)}, discardLog(), raceUnexpected, tenant.NewUnitOfWork(dbCfg, pool, pc),
		project.WithLimits(limits.NewService(limits.NewStore(dbCfg, pool), config.ModeCloud)))
	const racers = 16
	warmPool(t, sqlDB, racers)
	raceProjectCreates(fakes.BindRole(t.Context(), tenant.Context{OrgID: orgID, UserID: userID}, "owner"), t, svc, orgID, racers)
}

func warmPool(t *testing.T, sqlDB *sql.DB, n int) {
	t.Helper()
	sqlDB.SetMaxIdleConns(n)
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() { _, _ = sqlDB.ExecContext(t.Context(), "SELECT pg_sleep(0.2)") })
	}
	wg.Wait()
}
