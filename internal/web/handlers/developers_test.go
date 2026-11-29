package handlers_test

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/credential"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/sheet"
	"altalune.id/opensheet/internal/web/handlers"
)

func (f *sheetsFixture) getDevelopers(t *testing.T, target string, htmx bool) *httptest.ResponseRecorder {
	t.Helper()
	return f.getDevelopersAs(t, f.Principal, target, htmx)
}

func (f *sheetsFixture) getDevelopersAs(t *testing.T, p session.Principal, target string, htmx bool) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	handlers.NewDevelopersHandler(f.Deps, f.Projects, f.Sheets, f.Keys).Register(mux)
	r := f.authedRequest(t, http.MethodGet, target, "", p)
	if htmx {
		r.Header.Set("HX-Request", "true")
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	return rec
}

func TestDevelopers_RequiresProject(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	other := f.seedOrg(t, "rival", uuid.New())
	_, err := f.Projects.Create(setTenant(context.Background(), other.ID, other.OwnerID), other.ID, "default", "Default")
	require.NoError(t, err)

	for _, target := range []string{
		"/orgs/acme/projects/ghost/developers",
		"/orgs/rival/projects/default/developers",
	} {
		t.Run(target, func(t *testing.T) {
			assert.Equal(t, http.StatusNotFound, f.getDevelopers(t, target, false).Code)
		})
	}
}

func TestDevelopers_NoKeyShowsEmptyState(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	f.seedReadySetup(t)

	rec := f.getDevelopers(t, f.path("/developers"), false)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.Contains(t, body, `data-ready="developers"`)
	assert.Contains(t, body, `data-empty="developers"`)
	assert.Contains(t, body, `href="`+f.path("/apikeys")+`"`)

	f.mintKey(t)
	assert.NotContains(t, f.getDevelopers(t, f.path("/developers"), false).Body.String(), `data-empty="developers"`)
}

func TestDevelopers_WriteOnlyForWritableSheet(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	sp := f.seedSpreadsheet(t, f.seedCredential(t, credential.KindServiceAccount, "reader").ID)
	f.seedSheet(t, sp.ID, "people", sheet.VisibilityKey)
	f.seedWritableSheet(t, sp.ID, "orders")
	f.mintKey(t)

	readOnly := f.getDevelopers(t, f.path("/developers?sheet=people"), true).Body.String()
	assert.Contains(t, readOnly, `data-snippets="read"`)
	assert.NotContains(t, readOnly, `data-snippets="write"`, "a read-only sheet offers no write call")

	writable := f.getDevelopers(t, f.path("/developers?sheet=orders"), true).Body.String()
	assert.Contains(t, writable, `data-snippets="write"`)
	assert.Contains(t, writable, html.EscapeString(handlers.EndpointCurl(false, http.MethodPost, f.dataURL("orders")+"/rows")))
}

func TestDevelopers_UnknownSheetFallsBackToTheFirst(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	sp := f.seedSpreadsheet(t, f.seedCredential(t, credential.KindServiceAccount, "reader").ID)
	f.seedSheet(t, sp.ID, "people", sheet.VisibilityKey)

	body := f.getDevelopers(t, f.path("/developers?sheet=evil%27%24%28id%29"), true).Body.String()
	assert.NotContains(t, body, "evil", "only a slug from the project's list is echoed")
	assert.Contains(t, body, html.EscapeString(handlers.EndpointCurl(false, http.MethodGet, f.dataURL("people"))))
}

func TestSheetsAndDevelopers_UseSameBuilder(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	sp := f.seedSpreadsheet(t, f.seedCredential(t, credential.KindServiceAccount, "reader").ID)
	sh := f.seedSheet(t, sp.ID, "people", sheet.VisibilityPublic)
	curl := html.EscapeString(handlers.EndpointCurl(true, http.MethodGet, f.dataURL("people")))

	sheetPage := f.do(t, http.MethodGet, f.path("/sheets/"+sh.ID.String()), "")
	require.Equal(t, http.StatusOK, sheetPage.Code)
	assert.Contains(t, sheetPage.Body.String(), curl, "the sheet page's copy curl comes from the builder")
	assert.NotContains(t, sheetPage.Body.String(), "function curlFor", "the browser no longer builds curl")

	dev := f.getDevelopers(t, f.path("/developers?sheet=people"), false)
	require.Equal(t, http.StatusOK, dev.Code)
	assert.Contains(t, dev.Body.String(), curl, "the Developers page shows the same curl")
}

func TestDevelopers_RoleWithoutSheetsReadSeesEmptyState(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	f.seedReadySetup(t)
	f.mintKey(t)
	viewer := f.customRoleViewer(t, authz.CredentialsRead)

	rec := f.getDevelopersAs(t, viewer, f.path("/developers"), false)
	require.Equal(t, http.StatusOK, rec.Code, "a role that cannot read sheets sees an empty page, not an error")
	body := rec.Body.String()
	assert.Contains(t, body, `data-empty="developers-sheet"`, "no readable sheet means the no-sheet state")
	assert.NotContains(t, body, `data-snippets="read"`)
}

func TestDevelopers_VaryOnHXRequest(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	rec := f.getDevelopers(t, f.path("/developers"), false)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Values("Vary"), "HX-Request", "one URL serves the page and the fragment, so caches must key on HX-Request")
}

func TestDevelopers_MemberGetsNoCreateKeyPrompt(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	f.seedReadySetup(t)

	owner := f.getDevelopers(t, f.path("/developers"), false).Body.String()
	assert.Contains(t, owner, "data-create-key", "a key manager is offered to create one")

	member := f.customRoleViewer(t, authz.CredentialsRead, authz.SpreadsheetsRead, authz.SheetsRead, authz.APIKeysRead)
	rec := f.getDevelopersAs(t, member, f.path("/developers"), false)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, rec.Body.String(), "data-create-key", "a member cannot create keys, so none is offered")
	assert.Contains(t, rec.Body.String(), "developers.key_note_member")
}
