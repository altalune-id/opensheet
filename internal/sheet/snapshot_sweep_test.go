package sheet_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/sheet"
	"altalune.id/opensheet/internal/testutil/fakes"
)

func seedExpiredAt(t *testing.T, snaps *fakes.SheetSnapshots, expiresAt time.Time) sheet.SnapshotKey {
	t.Helper()
	k := sheet.SnapshotKey{SheetID: uuid.Must(uuid.NewV7()), Tab: "Q1"}
	snaps.Seed(k, sheet.Snapshot{ETag: "e", FetchedAt: expiresAt.Add(-time.Minute), ExpiresAt: expiresAt, Payload: []byte("[]")})
	return k
}

func TestSnapshotSweep_DeletesExpiredPastGrace(t *testing.T) {
	t.Parallel()
	snaps := fakes.NewSheetSnapshots()
	svc, _ := newSvcSnaps(t, fakes.NewSheet(), snaps, false)
	ctx, _ := tenantCtx(t)
	k := seedExpiredAt(t, snaps, time.Now().Add(-24*time.Hour-time.Minute))

	n, err := svc.SweepSnapshots(ctx)
	require.NoError(t, err)

	assert.EqualValues(t, 1, n)
	_, ok, err := snaps.Get(ctx, k)
	require.NoError(t, err)
	assert.False(t, ok, "a snapshot expired more than 24 hours ago must be deleted")
}

func TestSnapshotSweep_KeepsWithinGrace(t *testing.T) {
	t.Parallel()
	snaps := fakes.NewSheetSnapshots()
	svc, _ := newSvcSnaps(t, fakes.NewSheet(), snaps, false)
	ctx, _ := tenantCtx(t)
	stale := seedExpiredAt(t, snaps, time.Now().Add(-24*time.Hour+time.Minute))
	fresh := seedExpiredAt(t, snaps, time.Now().Add(time.Hour))

	n, err := svc.SweepSnapshots(ctx)
	require.NoError(t, err)

	assert.Zero(t, n)
	for _, k := range []sheet.SnapshotKey{stale, fresh} {
		_, ok, err := snaps.Get(ctx, k)
		require.NoError(t, err)
		assert.True(t, ok, "a snapshot within the 24 hour grace stays for the stale-on-outage fallback")
	}
}

func TestSnapshotSweep_RequiresTenantScope(t *testing.T) {
	t.Parallel()
	svc, _ := newSvc(t, fakes.NewSheet(), false)

	_, err := svc.SweepSnapshots(t.Context())

	require.Error(t, err)
}
