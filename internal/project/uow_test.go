package project_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	apperrorv1 "altalune.id/opensheet/gen/go/apperror/v1"
	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/db"
	sqliteent "altalune.id/opensheet/internal/platform/db/entity/sqlite"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/project"
	"altalune.id/opensheet/schema"
)

var errAfterInsert = errors.New("failure after the insert")

type failAfterSaveStore struct{ project.Store }

func (s failAfterSaveStore) Save(ctx context.Context, p *project.Project) error {
	if err := s.Store.Save(ctx, p); err != nil {
		return err
	}
	return errAfterInsert
}

func TestProjectCreate_FailureRollsBack(t *testing.T) {
	ctx := context.Background()
	cfg := config.Defaults()
	dbCfg := db.DBConfig{Driver: db.DriverSQLite, DSN: filepath.Join(t.TempDir(), "project.db"), TablePrefix: cfg.DB.TablePrefix}
	pool, err := db.OpenPool(ctx, dbCfg, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	require.NoError(t, schema.MigrateUp(ctx, pool.W, cfg))
	userID, orgID := uuid.New(), uuid.New()
	now := sqliteent.SQLiteTime(time.Now())
	_, err = pool.W.ExecContext(ctx, "INSERT INTO "+cfg.DB.TablePrefix+"users (id, email, name, avatar_url, is_admin, created_at, updated_at) VALUES (?, ?, '', '', 0, ?, ?)",
		userID.String(), userID.String()+"@example.com", now, now)
	require.NoError(t, err)
	_, err = pool.W.ExecContext(ctx, "INSERT INTO "+cfg.DB.TablePrefix+"orgs (id, slug, name, created_by, created_at, updated_at) VALUES (?, 'acme', 'Acme', ?, ?, ?)",
		orgID.String(), userID.String(), now, now)
	require.NoError(t, err)

	svc := project.NewService(failAfterSaveStore{project.NewStore(dbCfg, pool, nil)}, discardLog(),
		func(_ context.Context, msg string, cause error, _ ...any) *apperror.AppError {
			return apperror.New("opensheet.unexpected", msg, codes.Internal, &apperrorv1.ErrorDetail{Code: "opensheet.unexpected"}).WithCause(cause)
		},
		tenant.NewUnitOfWork(dbCfg, pool, nil))

	start := time.Now()
	_, err = svc.Create(tenantCtx(orgID, userID), orgID, "home", "Home")
	require.ErrorIs(t, err, errAfterInsert, "the insert must run inside the unit of work and succeed before the injected failure")
	require.Less(t, time.Since(start), 2*time.Second, "a store call outside the transaction waits out busy_timeout")

	var n int
	require.NoError(t, pool.W.QueryRowContext(ctx, "SELECT count(*) FROM "+cfg.DB.TablePrefix+"projects WHERE slug = 'home'").Scan(&n))
	require.Zero(t, n, "a failed create must leave no project row")
}
