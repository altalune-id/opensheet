package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/credential"
	"altalune.id/opensheet/internal/sheet"
	"altalune.id/opensheet/internal/web/middleware"
)

func TestSpreadsheetPage_BulkSelectAllLoadsFromThePageNotTheFragment(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	cred := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, cred.ID)
	_, err := f.Sheets.Create(f.ctx(), sheet.CreateRequest{SpreadsheetID: sp.ID, Tab: "First", Slug: "first", Visibility: sheet.VisibilityKey})
	require.NoError(t, err)

	frag := f.do(t, http.MethodGet, f.path("/spreadsheets/"+sp.ID.String()+"/publish"), "")
	require.Equal(t, http.StatusOK, frag.Code)
	assert.Contains(t, frag.Body.String(), "data-bulk-select-all", "the fragment must render the select-all control")
	assert.NotContains(t, frag.Body.String(), "<script", "a script in an hx-get fragment carries the fragment's nonce, which the page's CSP refuses")
	assert.NotRegexp(t, `<input type="checkbox"[^>]*name="tab"[^>]*value="0"`, frag.Body.String(), "an already-published tab must not be tickable")

	rec := httptest.NewRecorder()
	csp := middleware.CSP(middleware.CSPOptions{Enabled: true})(f.mux(t))
	csp.ServeHTTP(rec, f.authedRequest(t, http.MethodGet, f.path("/spreadsheets/"+sp.ID.String()), "", f.Principal))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	nonce := regexp.MustCompile(`'nonce-([^']+)'`).FindStringSubmatch(rec.Header().Get("Content-Security-Policy"))
	require.Len(t, nonce, 2)
	assert.Regexp(t, `<script src="[^"]*/static/bulkselect\.js[^"]*" nonce="`+regexp.QuoteMeta(nonce[1])+`"`, rec.Body.String(), "the full page loads the select-all handler with the page nonce")
}
