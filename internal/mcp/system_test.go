package mcp_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/apikey"
	mcpinternal "altalune.id/opensheet/internal/mcp"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tokens"
	"altalune.id/opensheet/internal/testutil/fakes"
)

// SECURITY: a principal already on the request ctx never survives the MCP guard, so HTTP cannot act as the stdio system principal.
func TestMCPHTTP_NeverActsAsSystem(t *testing.T) {
	store := fakes.NewAPIKey()
	key := seedKey(t, store, authn.ScopeSheetsRead)
	var seen session.Principal
	probe := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = session.PrincipalFrom(r.Context()) })
	guard := mcpinternal.Authenticate(authn.Chain{apikey.NewAuthenticator(store, nil, apikey.Scheme{})}, tokens.Resource{}, nil)(probe)
	system := session.System(uuid.New(), uuid.Nil, authn.MintableScopes())

	for name, bearer := range map[string]string{"no bearer": "", "valid key": key} {
		t.Run(name, func(t *testing.T) {
			seen = session.Principal{}
			req := httptest.NewRequestWithContext(session.PrincipalInto(t.Context(), system), http.MethodPost, "/mcp", strings.NewReader(`{}`))
			if bearer != "" {
				req.Header.Set("Authorization", "Bearer "+bearer)
			}
			rec := httptest.NewRecorder()
			guard.ServeHTTP(rec, req)

			if bearer == "" {
				if rec.Code != http.StatusUnauthorized || seen.Source != "" {
					t.Fatalf("no bearer: code %d, handler saw %q; want 401 and no call", rec.Code, seen.Source)
				}
				return
			}
			if seen.Source != session.SourceAPIKey {
				t.Fatalf("valid key: handler saw %q, want %q", seen.Source, session.SourceAPIKey)
			}
		})
	}
}
