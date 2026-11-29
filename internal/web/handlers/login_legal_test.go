package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loginBody(t *testing.T, f *handlerFixture, method, target, form string) string {
	t.Helper()
	mux := http.NewServeMux()
	newAuthHandlerWithGenesis(t, f, "root@example.com", "correct-horse-1").Register(mux)
	r := httptest.NewRequest(method, target, strings.NewReader(form))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	require.Equal(t, http.StatusOK, rec.Code, target)
	return rec.Body.String()
}

func TestLoginPages_LinkTermsAndPrivacy(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ method, target, form string }{
		"sign-in":        {http.MethodGet, "/login", ""},
		"admin sign-in":  {http.MethodGet, "/admin-login", ""},
		"failed sign-in": {http.MethodPost, "/login", "email=root%40example.com&password=wrong"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			body := loginBody(t, newFixture(t), tc.method, tc.target, tc.form)
			assert.Contains(t, body, `href="/terms"`)
			assert.Contains(t, body, `href="/privacy"`)
		})
	}
}

func TestLoginPage_UsesConfiguredLegalURLs(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Cfg.Compliance.TermsURL = "https://example.com/terms"
	f.Cfg.Compliance.PrivacyURL = "https://example.com/privacy"
	body := loginBody(t, f, http.MethodGet, "/login", "")
	assert.Contains(t, body, `href="https://example.com/terms"`)
	assert.Contains(t, body, `href="https://example.com/privacy"`)
}
