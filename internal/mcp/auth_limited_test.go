package mcp_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"altalune.id/opensheet/internal/apperror"
	mcpinternal "altalune.id/opensheet/internal/mcp"
	"altalune.id/opensheet/internal/platform/ratelimit"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tokens"
)

type limitedAuth struct{ err error }

func (a limitedAuth) Authenticate(context.Context, string) (session.Principal, error) {
	return session.Principal{}, a.err
}

func TestAuthenticate_LimitedPrincipalGets429(t *testing.T) {
	guard := mcpinternal.Authenticate(limitedAuth{err: &ratelimit.LimitedError{Rule: "api-principal", RetryAfter: 3 * time.Second}}, tokens.Resource{MetadataURL: "https://x/meta"}, nil)
	h := guard(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Authorization", "Bearer tok")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", rec.Code)
	}
	if got := rec.Header().Get("Retry-After"); got != "3" {
		t.Fatalf("Retry-After = %q, want 3", got)
	}
	if !strings.Contains(rec.Body.String(), apperror.CodeRateLimited) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}
