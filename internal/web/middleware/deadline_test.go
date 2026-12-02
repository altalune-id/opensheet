package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"

	"altalune.id/opensheet/internal/web/middleware"
)

// SECURITY: a handler stuck on a saturated pool or a slow store is cut at the request's budget instead of waiting for the client to give up.
func TestDeadline_CutsASlowHandlerAtItsBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		budget := func(r *http.Request) time.Duration {
			if r.URL.Path == "/slow-but-allowed" {
				return 30 * time.Second
			}
			return 10 * time.Second
		}
		var cause error
		h := middleware.Deadline(budget)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
			cause = r.Context().Err()
		}))
		for path, want := range map[string]time.Duration{"/api/x": 10 * time.Second, "/slow-but-allowed": 30 * time.Second} {
			start := time.Now()
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil))
			assert.Equal(t, want, time.Since(start), path)
			assert.ErrorIs(t, cause, context.DeadlineExceeded, path)
		}
	})
}
