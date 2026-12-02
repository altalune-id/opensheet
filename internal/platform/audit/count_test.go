package audit_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/platform/audit"
)

func TestCountSince_CountsOneOrgsActionInTheWindow(t *testing.T) {
	rec, pool, _ := newSQLiteRecorder(t)
	t0 := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	now := t0
	audit.SetClock(rec, func() time.Time { return now })
	org, other := uuid.New(), uuid.New()

	record(scoped(org), t, rec, pool, "invite.sent")
	now = t0.Add(time.Hour)
	record(scoped(org), t, rec, pool, "invite.sent")
	record(scoped(org), t, rec, pool, "invite.revoked")
	record(scoped(other), t, rec, pool, "invite.sent")

	n, oldest, err := rec.CountSince(scoped(org), "invite.sent", t0.Add(-time.Minute))
	require.NoError(t, err)
	assert.Equal(t, 2, n)
	assert.True(t, oldest.Equal(t0), "oldest = %v, want %v", oldest, t0)

	n, oldest, err = rec.CountSince(scoped(org), "invite.sent", t0.Add(time.Minute))
	require.NoError(t, err)
	assert.Equal(t, 1, n, "an event before since is outside the window")
	assert.True(t, oldest.Equal(t0.Add(time.Hour)))

	n, _, err = rec.CountSince(scoped(uuid.New()), "invite.sent", t0.Add(-time.Hour))
	require.NoError(t, err)
	assert.Zero(t, n)
}
