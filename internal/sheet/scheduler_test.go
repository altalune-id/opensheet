package sheet_test

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/sheet"
	"altalune.id/opensheet/internal/testutil/fakes"
	"altalune.id/opensheet/scheduler"
)

func TestScheduler_JobMetadata(t *testing.T) {
	t.Parallel()
	svc, _ := newSvc(t, fakes.NewSheet(), false)

	jobs := sheet.NewScheduler(svc, slog.New(slog.NewTextHandler(io.Discard, nil))).SchedulerJobs()

	j := jobNamed(t, jobs, "sheet-write-attempt-sweep")
	assert.Equal(t, scheduler.ScopeTenant, j.Scope, "the sweep runs per tenant, so RLS scopes the DELETE")
	assert.True(t, j.Singleton)
	assert.Positive(t, j.Timeout, "an unbounded sweep can wedge the runner")
	require.NotNil(t, j.Schedule)
	require.NotNil(t, j.Run)
}

func TestScheduler_RunSweepsThroughTheService(t *testing.T) {
	t.Parallel()
	attempts := sheet.NewMemoryIdempotencyStore()
	svc, _ := newSvcAttempts(t, fakes.NewSheet(), fakes.NewSheetSnapshots(), attempts, false)
	ctx, _ := tenantCtx(t)

	k := sheet.IdempotencyKey{SheetID: uuid.Must(uuid.NewV7()), Tab: "Rates", Key: "idem-1"}
	_, _, err := attempts.Reserve(ctx, k, "hash-a", -time.Second)
	require.NoError(t, err)

	job := jobNamed(t, sheet.NewScheduler(svc, slog.New(slog.NewTextHandler(io.Discard, nil))).SchedulerJobs(), "sheet-write-attempt-sweep")
	require.NoError(t, job.Run(ctx))

	claimed, _, err := attempts.Reserve(ctx, k, "hash-a", sheet.IdempotencyTTL)
	require.NoError(t, err)
	assert.True(t, claimed, "the job must have swept the expired attempt through Service.SweepWriteAttempts")
}

func TestScheduler_RunWithoutTenantScopeFails(t *testing.T) {
	t.Parallel()
	svc, _ := newSvc(t, fakes.NewSheet(), false)

	for _, job := range sheet.NewScheduler(svc, slog.New(slog.NewTextHandler(io.Discard, nil))).SchedulerJobs() {
		require.Error(t, job.Run(t.Context()), "ScopeTenant job %q must refuse an unscoped context", job.Name)
	}
}

func TestScheduler_SnapshotSweepRegistered(t *testing.T) {
	t.Parallel()
	snaps := fakes.NewSheetSnapshots()
	svc, _ := newSvcSnaps(t, fakes.NewSheet(), snaps, false)
	ctx, _ := tenantCtx(t)

	jobs := sheet.NewScheduler(svc, slog.New(slog.NewTextHandler(io.Discard, nil))).SchedulerJobs()
	require.Len(t, jobs, 2)
	j := jobNamed(t, jobs, "sheet-snapshot-sweep")
	assert.Equal(t, scheduler.ScopeTenant, j.Scope, "the sweep runs per tenant, so RLS scopes the DELETE")
	assert.True(t, j.Singleton)
	assert.Positive(t, j.Timeout, "an unbounded sweep can wedge the runner")
	require.NotNil(t, j.Schedule)
	require.NotNil(t, j.Run)

	k := seedExpiredAt(t, snaps, time.Now().Add(-48*time.Hour))
	require.NoError(t, j.Run(ctx))
	_, ok, err := snaps.Get(ctx, k)
	require.NoError(t, err)
	assert.False(t, ok, "the job must sweep through Service.SweepSnapshots")
}

func jobNamed(t *testing.T, jobs []scheduler.Job, name string) scheduler.Job {
	t.Helper()
	for _, j := range jobs {
		if j.Name == name {
			return j
		}
	}
	t.Fatalf("job %q not registered", name)
	return scheduler.Job{}
}
