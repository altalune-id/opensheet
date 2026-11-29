package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/web/handlers"
)

var titleTag = regexp.MustCompile(`<title>([^<]*)</title>`)

func pageTitle(t *testing.T, body string) string {
	t.Helper()
	m := titleTag.FindStringSubmatch(body)
	require.NotNil(t, m, "page has no <title>")
	return m[1]
}

func assertTitle(t *testing.T, rec *httptest.ResponseRecorder, path, page, scope string) {
	t.Helper()
	require.Equal(t, http.StatusOK, rec.Code, path)
	title := pageTitle(t, rec.Body.String())
	assert.Equal(t, 1, strings.Count(title, scope), "%s: scope once in %q", path, title)
	assert.True(t, strings.HasPrefix(title, page+" · "), "%s: page name %q first in %q", path, page, title)
	assert.Equal(t, 1, strings.Count(title, page), "%s: page name once in %q", path, title)
}

func TestPageTitle_EveryPageNamesItselfAndItsScopeOnce(t *testing.T) {
	t.Parallel()
	x := newRoleHandlerFixture(t)
	handlers.NewHomeHandler(x.Deps, x.Orgs, x.Projects).Register(x.mux)
	for path, page := range map[string]string{
		"/orgs/acme":         "Overview",
		"/orgs/acme/members": "Members",
		"/orgs/acme/invites": "Invites",
		"/orgs/acme/roles":   "roles.title",
	} {
		rec := x.do(t, x.owner, http.MethodGet, path, nil)
		assertTitle(t, rec, path, page, x.org.Name)
	}

	f := newSheetsFixture(t)
	for suffix, page := range map[string]string{
		"/credentials":  "nav.credentials",
		"/spreadsheets": "Spreadsheets",
		"/sheets":       "Sheets",
	} {
		assertTitle(t, f.do(t, http.MethodGet, f.path(suffix), ""), suffix, page, f.Project.Name)
	}
	assertTitle(t, f.getOverview(t, f.path("/overview")), "/overview", "Overview", f.Project.Name)
}

// TestPageTitle_HandlersPassOnlyThePageName keeps the scope out of handler titles; LayoutData.DocumentTitle adds it.
func TestPageTitle_HandlersPassOnlyThePageName(t *testing.T) {
	scoped := regexp.MustCompile(`· "\s*\+\s*(sc\.)?(project|org|o|proj)\.Name|Layout\w*\((sc\.req|r), (sc\.)?(project|org|o|proj)\.Name,`)
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		require.NoError(t, err)
		for _, hit := range scoped.FindAllString(string(b), -1) {
			t.Errorf("%s appends the scope name to a title (%q); DocumentTitle already adds it", f, hit)
		}
	}
}
