package project_test

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/db"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/project"
	"altalune.id/opensheet/internal/testutil/fakes"
	"altalune.id/opensheet/schema"
)

type slowList struct{ project.Store }

func (s slowList) List(ctx context.Context, orgID uuid.UUID) ([]*project.Project, error) {
	out, err := s.Store.List(ctx, orgID)
	time.Sleep(50 * time.Millisecond)
	return out, err
}

func raceUnexpected(_ context.Context, msg string, cause error, _ ...any) *apperror.AppError {
	return apperror.New(apperror.CodeUnexpectedError, msg, 0).WithCause(cause)
}

func raceProjectCreates(ctx context.Context, t *testing.T, svc *project.Service, orgID uuid.UUID, n int) {
	t.Helper()
	for i := range 2 {
		_, err := svc.Create(ctx, orgID, fmt.Sprintf("seed-%d", i), "Seed")
		require.NoError(t, err)
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() {
			<-start
			_, errs[i] = svc.Create(ctx, orgID, fmt.Sprintf("race-%d", i), "Race")
		})
	}
	close(start)
	wg.Wait()

	won := 0
	for _, err := range errs {
		if err == nil {
			won++
			continue
		}
		require.True(t, limits.IsReachedError(err), "a loser must see the limit, got %T: %v", err, err)
	}
	require.Equal(t, 1, won, "exactly one create fits under org.projects=3")
	all, err := svc.List(ctx, orgID)
	require.NoError(t, err)
	require.Len(t, all, 3)
}

func TestLimits_ConcurrentCreatesStopAtLimit_SQLite(t *testing.T) {
	cfg := config.Defaults()
	cfg.DB.Driver = db.DriverSQLite
	cfg.DB.DSN = filepath.Join(t.TempDir(), "race.db")
	pool, err := db.OpenPool(t.Context(), cfg.DB, discardLog())
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() })
	require.NoError(t, schema.MigrateUp(t.Context(), pool.W, cfg))
	userID, orgID := uuid.New(), uuid.New()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = pool.W.ExecContext(t.Context(), "INSERT INTO "+cfg.DB.TablePrefix+"users (id, email, name, avatar_url, is_admin, created_at, updated_at) VALUES (?, ?, '', '', 0, ?, ?)",
		userID.String(), userID.String()+"@example.com", now, now)
	require.NoError(t, err)
	_, err = pool.W.ExecContext(t.Context(), "INSERT INTO "+cfg.DB.TablePrefix+"orgs (id, slug, name, created_by, created_at, updated_at) VALUES (?, ?, 'Org', ?, ?, ?)",
		orgID.String(), orgID.String()[:8], userID.String(), now, now)
	require.NoError(t, err)

	svc := project.NewService(slowList{project.NewStore(cfg.DB, pool, nil)}, discardLog(), raceUnexpected, tenant.NewUnitOfWork(cfg.DB, pool, nil),
		project.WithLimits(limits.NewService(limits.NewStore(cfg.DB, pool), config.ModeCloud)))
	raceProjectCreates(fakes.BindRole(t.Context(), tenant.Context{OrgID: orgID, UserID: userID}, "owner"), t, svc, orgID, 8)
}
