//go:build integration

package project_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	apperrorv1 "altalune.id/opensheet/gen/go/apperror/v1"
	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/db"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/project"
	"altalune.id/opensheet/internal/testutil/pgtest"
	"altalune.id/opensheet/schema"
)

func TestProjectCreate_FailureRollsBackPostgres(t *testing.T) {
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
	svc := project.NewService(failAfterSaveStore{project.NewStore(dbCfg, pool, pc)}, discardLog(),
		func(_ context.Context, msg string, cause error, _ ...any) *apperror.AppError {
			return apperror.New("opensheet.unexpected", msg, codes.Internal, &apperrorv1.ErrorDetail{Code: "opensheet.unexpected"}).WithCause(cause)
		},
		tenant.NewUnitOfWork(dbCfg, pool, pc))

	_, err := svc.Create(tenantCtx(orgID, userID), orgID, "home", "Home")
	require.ErrorIs(t, err, errAfterInsert)

	var n int
	require.NoError(t, sqlDB.QueryRowContext(t.Context(), "SELECT count(*) FROM "+cfg.DB.TablePrefix+"projects WHERE slug = 'home'").Scan(&n))
	require.Zero(t, n, "a failed create must leave no project row")
}
