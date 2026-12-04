package boot_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	mcpinternal "altalune.id/opensheet/internal/mcp"
	"altalune.id/opensheet/internal/platform/authn"
	rootmcp "altalune.id/opensheet/mcp"
)

func TestMCPNoIssuer_KeyCallsTool(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true, noIssuer: true})

	rec := f.call(t, f.readKey, callToolBody(mcpinternal.ToolProjectList, map[string]any{}))
	require.Equal(t, http.StatusOK, rec.Code, "body=%s", rec.Body.String())
	require.Contains(t, rec.Body.String(), `\"slug\":\"mcp-project\"`, "body=%s", rec.Body.String())
}

func TestMCPNoIssuer_ScopeStillChecked(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true, noIssuer: true})

	rec := f.call(t, f.noneKey, callToolBody(mcpinternal.ToolProjectList, map[string]any{}))
	require.True(t, scopeDeniedFor(t, rec, authn.ScopeSheetsRead), "body=%s", rec.Body.String())
}

func TestMCPNoIssuer_JWTRefusedSame401(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true, noIssuer: true})
	jwt := f.issuer.mint(t, mcpAudience, []string{authn.ScopeSheetsRead})

	tests := []struct {
		name, credential, challenge string
	}{
		{"jwt", jwt, `Bearer error="invalid_token"`},
		{"garbage", "not-a-credential", `Bearer error="invalid_token"`},
		{"none", "", `Bearer`},
	}
	var bodies []string
	for _, tt := range tests {
		rec := f.call(t, tt.credential, listToolsBody())
		require.Equal(t, http.StatusUnauthorized, rec.Code, "%s: body=%s", tt.name, rec.Body.String())
		require.Equal(t, tt.challenge, rec.Header().Get("WWW-Authenticate"), tt.name)
		bodies = append(bodies, unauthorizedBody(t, rec))
	}
	require.Equal(t, bodies[0], bodies[1])
	require.Equal(t, bodies[0], bodies[2])
}

func TestMCPNoIssuer_NoMetadataDocument(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true, noIssuer: true})

	for _, path := range []string{mcpMetadataPath, "/.well-known/oauth-protected-resource"} {
		rec := f.get(t, path, "", "")
		require.Equal(t, http.StatusNotFound, rec.Code, "%s: body=%s", path, rec.Body.String())
	}
}

func unauthorizedBody(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var payload rootmcp.ErrorPayload
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload), "body=%s", rec.Body.String())
	payload.RequestID = ""
	payload.TraceID = ""
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	return string(raw)
}
