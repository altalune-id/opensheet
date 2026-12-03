package boot

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/platform/ratelimit"
	"altalune.id/opensheet/internal/platform/ratelimit/memory"
)

func publicGet(limit func(*http.Request) error, ip string) error {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/orgs/o/projects/p/sheets/s", nil)
	req.RemoteAddr = ip + ":1234"
	return limit(req)
}

// SECURITY: anonymous public reads spend a per-IP budget, so one client cannot drain a sheet owner's Google quota.
func TestPublicReadLimit_PerClientIP(t *testing.T) {
	limit := publicReadLimit("", 0, ratelimit.NewThrottle(memory.New(0), nil))
	for i := range publicReadRule().Burst {
		require.NoError(t, publicGet(limit, "192.0.2.1"), "read %d within the burst", i+1)
	}
	assert.True(t, ratelimit.IsLimitedError(publicGet(limit, "192.0.2.1")))
	assert.NoError(t, publicGet(limit, "192.0.2.2"), "another IP has its own budget")
}

func TestPublicReadLimit_NilThrottleIsUnlimited(t *testing.T) {
	assert.Nil(t, publicReadLimit("", 0, nil))
}
