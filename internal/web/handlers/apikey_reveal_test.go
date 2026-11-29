package handlers_test

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/credential"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/sheet"
	"altalune.id/opensheet/internal/web/handlers"
)

var mintedKey = regexp.MustCompile(`id="apikey-minted-key"[^>]*value="([^"]+)"`)

func (f *sheetsFixture) keysPage(t *testing.T, method string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	handlers.NewAPIKeyHandler(f.Deps, f.Projects, f.Keys).WithResources(handlers.SheetResources(f.Sheets)).Register(mux)
	r := f.authedRequest(t, method, f.path("/apikeys"), form.Encode(), f.Principal)
	r.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	return rec
}

func mintForm(extra url.Values) url.Values {
	form := url.Values{"name": {"ci"}, "expires_in": {"30"}}
	for k, v := range extra {
		form[k] = v
	}
	return form
}

func revealed(t *testing.T, body string) string {
	t.Helper()
	m := mintedKey.FindStringSubmatch(body)
	require.NotNil(t, m, "the mint response reveals the key once")
	return html.UnescapeString(m[1])
}

func TestAPIKeys_PresetMapsToScopes(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		form url.Values
		want []string
	}{
		"read only":          {url.Values{"preset": {"read"}}, []string{authn.ScopeSheetsRead}},
		"read and write":     {url.Values{"preset": {"read-write"}}, []string{authn.ScopeSheetsRead, authn.ScopeSheetsWrite}},
		"checked scopes win": {url.Values{"preset": {"read-write"}, "scopes": {authn.ScopeCachePurge}}, []string{authn.ScopeCachePurge}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newSheetsFixture(t)
			rec := f.keysPage(t, http.MethodPost, mintForm(tc.form))
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			keys, err := f.Keys.List(f.ctx(), f.Project.ID)
			require.NoError(t, err)
			require.Len(t, keys, 1)
			got := slices.Sorted(slices.Values(keys[0].Scopes))
			assert.Equal(t, slices.Sorted(slices.Values(tc.want)), got)
		})
	}
}

func TestAPIKeys_MintedShowsCurlForFirstSheet(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	sp := f.seedSpreadsheet(t, f.seedCredential(t, credential.KindServiceAccount, "reader").ID)
	f.seedSheet(t, sp.ID, "alpha", sheet.VisibilityKey)
	beta := f.seedSheet(t, sp.ID, "beta", sheet.VisibilityKey)

	body := f.keysPage(t, http.MethodPost, mintForm(url.Values{"preset": {"read"}})).Body.String()
	assert.Contains(t, body, html.EscapeString(handlers.KeyedReadCurl(f.dataURL("alpha"), revealed(t, body))))
	assert.Regexp(t, `data-minted-developers[^>]*href="`+regexp.QuoteMeta(f.path("/developers"))+`"|href="`+regexp.QuoteMeta(f.path("/developers"))+`"[^>]*data-minted-developers`, body)
	assert.NotContains(t, body, "data-minted-publish")

	pinned := f.keysPage(t, http.MethodPost, mintForm(url.Values{"preset": {"read"}, "resource_ids": {beta.ID.String()}})).Body.String()
	assert.Contains(t, pinned, html.EscapeString(handlers.KeyedReadCurl(f.dataURL("beta"), revealed(t, pinned))), "a key pinned to beta gets beta's curl")
	assert.NotContains(t, pinned, html.EscapeString(f.dataURL("alpha")), "a key pinned to beta never gets alpha's curl")
}

func TestAPIKeys_MintedNoSheetLinksPublish(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)

	body := f.keysPage(t, http.MethodPost, mintForm(url.Values{"preset": {"read"}})).Body.String()
	revealed(t, body)
	assert.Regexp(t, `data-minted-publish[^>]*href="`+regexp.QuoteMeta(f.path("/spreadsheets"))+`"|href="`+regexp.QuoteMeta(f.path("/spreadsheets"))+`"[^>]*data-minted-publish`, body)
	assert.NotContains(t, body, "curl -sS", "no sheet, no curl")
}

// SECURITY: the plaintext lives only in the mint response, which no cache may keep.
func TestAPIKeys_MintedPageNoStore(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)

	rec := f.keysPage(t, http.MethodPost, mintForm(url.Values{"preset": {"read"}}))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	key := revealed(t, rec.Body.String())

	list := f.keysPage(t, http.MethodGet, nil)
	assert.NotContains(t, list.Body.String(), key, "a later GET never shows the plaintext")

	failed := f.keysPage(t, http.MethodPost, url.Values{"name": {"ci"}, "preset": {"read"}, "expires_in": {"bogus"}})
	assert.NotEqual(t, "no-store", failed.Header().Get("Cache-Control"), "a failed mint reveals nothing")
}

func TestAPIKeys_UnknownPresetRefused(t *testing.T) {
	t.Parallel()
	for name, preset := range map[string]string{"unknown": "admin", "blank": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newSheetsFixture(t)
			rec := f.keysPage(t, http.MethodPost, mintForm(url.Values{"preset": {preset}}))
			assert.NotRegexp(t, mintedKey, rec.Body.String(), "nothing is revealed")
			assert.Empty(t, f.KeyStore.All(), "a preset outside the table mints no key")
		})
	}
}

func TestAPIKeys_MintedWithoutSheetsReadShowsNoCurl(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	sp := f.seedSpreadsheet(t, f.seedCredential(t, credential.KindServiceAccount, "reader").ID)
	f.seedSheet(t, sp.ID, "alpha", sheet.VisibilityKey)

	body := f.keysPage(t, http.MethodPost, mintForm(url.Values{"preset": {"read"}, "scopes": {authn.ScopeCachePurge}})).Body.String()
	revealed(t, body)
	assert.NotContains(t, body, "curl -sS", "a key that cannot read sheets gets no read curl")
	assert.Contains(t, body, "data-minted-developers")
	assert.NotContains(t, body, "data-minted-publish")
}

var copyOrValueAttr = regexp.MustCompile(`(data-copy|value)="[^"]*"`)

// SECURITY: the reveal shows the key masked; only the copy controls and the masked field carry it whole.
func TestAPIKeys_MintedCurlShowsTheKeyMasked(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	sp := f.seedSpreadsheet(t, f.seedCredential(t, credential.KindServiceAccount, "reader").ID)
	f.seedSheet(t, sp.ID, "alpha", sheet.VisibilityKey)

	body := f.keysPage(t, http.MethodPost, mintForm(url.Values{"preset": {"read"}})).Body.String()
	key := revealed(t, body)
	assert.Contains(t, body, `data-copy="`+html.EscapeString(handlers.KeyedReadCurl(f.dataURL("alpha"), key))+`"`, "copy takes the real key")
	visible := copyOrValueAttr.ReplaceAllString(body, "")
	assert.NotContains(t, visible, key, "no visible text shows the whole key")
	assert.Contains(t, visible, html.EscapeString(handlers.MaskKey(key)), "the code block shows the masked key")
}
