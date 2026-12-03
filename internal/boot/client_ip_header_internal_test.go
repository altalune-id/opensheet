package boot

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/platform"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/ratelimit"
	"altalune.id/opensheet/internal/platform/ratelimit/memory"
)

// SECURITY: behind an edge that rewrites X-Forwarded-For, the configured header is the only per-client key; without it every client shares one bucket.
func TestCredentialGate_KeysOnTheConfiguredClientIPHeader(t *testing.T) {
	cfg := config.Defaults()
	cfg.RateLimit.Enabled = true
	cfg.HTTP.ClientIPHeader = "X-Real-Ip"
	cfg.HTTP.TrustedProxyHops = 1
	h := credentialGate(cfg, &platform.Kernel{AuthFailures: memory.New(0)}, "rate_limited", nil, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ratelimit.NoteFailedCredential(r.Context())
		w.WriteHeader(http.StatusUnauthorized)
	}))
	send := func(realIP string) int {
		req := httptest.NewRequest(http.MethodGet, "/api/x", nil)
		req.RemoteAddr = "10.0.0.1:443"
		req.Header.Set("Authorization", "Bearer forged")
		req.Header.Set("X-Forwarded-For", "104.16.0.1, 10.0.0.2")
		req.Header.Set("X-Real-Ip", realIP)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	burst := authFailRule().Burst
	for i := range burst {
		require.Equal(t, http.StatusUnauthorized, send("198.51.100.1"), "failure %d within the burst", i+1)
	}
	assert.Equal(t, http.StatusTooManyRequests, send("198.51.100.1"), "the same client is refused")
	assert.Equal(t, http.StatusUnauthorized, send("198.51.100.2"), "another client behind the same edge has its own bucket")
}

func TestPublicReadLimit_KeysOnTheConfiguredClientIPHeader(t *testing.T) {
	limit := publicReadLimit("X-Real-Ip", 0, ratelimit.NewThrottle(memory.New(0), nil))
	get := func(realIP string) error {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/orgs/o/projects/p/sheets/s", nil)
		req.RemoteAddr = "10.0.0.1:1234"
		req.Header.Set("X-Real-Ip", realIP)
		return limit(req)
	}
	for i := range publicReadRule().Burst {
		require.NoError(t, get("198.51.100.1"), "read %d within the burst", i+1)
	}
	assert.True(t, ratelimit.IsLimitedError(get("198.51.100.1")))
	assert.NoError(t, get("198.51.100.2"), "another client behind the same edge has its own budget")
}
