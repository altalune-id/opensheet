package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/gworkspace"
	"altalune.id/opensheet/internal/credential"
	"altalune.id/opensheet/internal/sheet"
	"altalune.id/opensheet/internal/web/handlers"
)

// SECURITY: Back after a reveal must not restore the key from the browser cache.
func TestAPIKeys_ListPagesAreNoStore(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	mux := http.NewServeMux()
	handlers.NewAPIKeyHandler(f.Deps, f.Projects, f.Keys).WithResources(handlers.SheetResources(f.Sheets)).Register(mux)
	for _, target := range []string{f.path("/apikeys"), "/orgs/" + f.Org.Slug + "/apikeys", "/settings/tokens"} {
		t.Run(target, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, f.authedRequest(t, http.MethodGet, target, "", f.Principal))
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		})
	}
}

func TestDevelopers_MCPBlockOnlyWhenEnabled(t *testing.T) {
	t.Parallel()
	mcp := func(enabled bool) string {
		f := newSheetsFixture(t)
		f.Cfg.MCP.Enabled = enabled
		return f.getDevelopers(t, f.path("/developers"), false).Body.String()
	}
	assert.NotContains(t, mcp(false), "http://localhost/mcp", "no MCP endpoint is offered when MCP is off")
	assert.Contains(t, mcp(true), "http://localhost/mcp")
}

func TestSheetDisplayName_TabElseSlug(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "Menu", handlers.SheetDisplayName(&sheet.Sheet{Slug: "menu", Tab: "Menu"}))
	assert.Equal(t, "menu", handlers.SheetDisplayName(&sheet.Sheet{Slug: "menu"}))
}

func TestAPIKeys_DialogNamesSheetsByTab(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	sp := f.seedSpreadsheet(t, f.seedCredential(t, credential.KindServiceAccount, "reader").ID)
	_, err := f.Sheets.Create(f.ctx(), sheet.CreateRequest{SpreadsheetID: sp.ID, Tab: "Price list", Slug: "prices", Visibility: sheet.VisibilityKey})
	require.NoError(t, err)

	assert.Contains(t, f.keysPage(t, http.MethodGet, nil).Body.String(), "Price list")
}

func (f *sheetsFixture) callbackWith(t *testing.T, scope string) *httptest.ResponseRecorder {
	t.Helper()
	state := f.startState(t)
	return f.do(t, http.MethodGet, "/credentials/google/callback?code=abc&scope="+url.QueryEscape(scope)+"&state="+url.QueryEscape(state), "")
}

func TestGoogleCallback_VerifiedStateLinksBackToGoogleAccounts(t *testing.T) {
	t.Parallel()
	back := `href="/orgs/acme/projects/default/credentials"`

	f := newSheetsFixture(t)
	rec := f.callbackWith(t, "email")
	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), back, "a missing scope links back to the project's Google accounts")

	f = newSheetsFixture(t)
	f.Google.dropRefreshToken()
	rec = f.callbackWith(t, strings.Join(gworkspace.Scopes(), " "))
	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), back, "a failed exchange links back too")
}

// SECURITY: an unverified state never decides where the error page links.
func TestGoogleCallback_UnverifiedStateHasNoBackLink(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	rec := f.do(t, http.MethodGet, "/credentials/google/callback?code=abc&state=tampered", "")
	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.NotContains(t, rec.Body.String(), "google.error.back")
}
