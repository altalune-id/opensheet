package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/i18n"
	"altalune.id/opensheet/internal/web/handlers"
)

func getLegal(t *testing.T, f *handlerFixture, path string, loc i18n.Locale) string {
	t.Helper()
	mux := http.NewServeMux()
	handlers.NewLegalHandler(f.Deps).Register(mux)
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r = r.WithContext(i18n.TranslatorInto(r.Context(), i18n.NewEmbeddedBundle(i18n.EnUS).For(loc)))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	require.Equal(t, http.StatusOK, rec.Code, path)
	return rec.Body.String()
}

func TestLegalPage_FillsConfiguredContact(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Cfg.Compliance.ContactEmail = "help@example.com"
	body := getLegal(t, f, "/privacy", i18n.EnUS)
	assert.Contains(t, body, `href="mailto:help@example.com"`)
	assert.NotContains(t, body, "%CONTACT%")
}

func TestLegalPage_BlankContactShowsNoToken(t *testing.T) {
	t.Parallel()
	body := getLegal(t, newFixture(t), "/terms", i18n.EnUS)
	assert.NotContains(t, body, "%CONTACT%")
	assert.NotContains(t, body, "mailto:")
}

func TestLegalPage_TitleIsLocalized(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	assert.Equal(t, "利用規約 · OpenSheet", pageTitle(t, getLegal(t, f, "/terms", i18n.JaJP)))
	assert.Equal(t, "プライバシーポリシー · OpenSheet", pageTitle(t, getLegal(t, f, "/privacy", i18n.JaJP)))
}
