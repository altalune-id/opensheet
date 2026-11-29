package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/credential"
	"altalune.id/opensheet/internal/i18n"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/capabilities"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/user"
	"altalune.id/opensheet/internal/web/handlers"
)

func inLocale(r *http.Request, loc i18n.Locale) *http.Request {
	tr := i18n.NewEmbeddedBundle(i18n.EnUS).For(loc)
	return r.WithContext(i18n.TranslatorInto(i18n.LocaleInto(r.Context(), loc), tr))
}

func TestOpensheetHandlers_DashboardCopyIsOpensheet(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := context.Background()
	u, err := f.Users.Create(ctx, user.CreateRequest{Email: "a@b.co", Name: "A", Source: user.SourceLocal})
	require.NoError(t, err)
	o, err := f.Orgs.Create(ctx, org.CreateRequest{Slug: "acme", Name: "Acme", OwnerID: u.ID})
	require.NoError(t, err)
	mux := http.NewServeMux()
	handlers.NewHomeHandler(f.Deps, f.Orgs, f.Projects).Register(mux)

	p := session.Principal{UserID: u.ID, ActiveOrgID: o.ID, IssuedAt: time.Now().UTC()}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, inLocale(f.authedRequest(t, http.MethodGet, "/orgs/acme", "", p), i18n.EnUS))

	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Pick a project to manage its sheets.")
	assert.Contains(t, body, "Create your first project")
	assert.NotContains(t, strings.ToLower(body), "todos")
}

func TestGoogleConnectHandler_ErrorPagesAreLocalized(t *testing.T) {
	t.Parallel()
	ja := i18n.NewEmbeddedBundle(i18n.EnUS).For(i18n.JaJP)
	en := i18n.NewEmbeddedBundle(i18n.EnUS).For(i18n.EnUS)
	cases := []struct {
		name, titleKey string
		back           bool
		target         func(t *testing.T, f *sheetsFixture) string
		tweak          func(*capabilities.Capabilities)
	}{
		{name: "expired state", titleKey: "google.error.state_expired_title",
			target: func(*testing.T, *sheetsFixture) string { return "/credentials/google/callback?state=bogus" }},
		{name: "connect not configured", titleKey: "google.error.failed_title",
			target: func(*testing.T, *sheetsFixture) string { return "/credentials/google/callback?state=bogus" },
			tweak:  func(c *capabilities.Capabilities) { c.GoogleConnect = false }},
		{name: "service account in the picker", titleKey: "google.error.not_google_account_title", back: true,
			target: func(t *testing.T, f *sheetsFixture) string {
				return f.pickerPath(t, f.seedCredential(t, credential.KindServiceAccount, "Robot").ID)
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var tweaks []func(*capabilities.Capabilities)
			if tc.tweak != nil {
				tweaks = append(tweaks, tc.tweak)
			}
			f := newSheetsFixture(t, tweaks...)
			rec := httptest.NewRecorder()
			f.mux(t).ServeHTTP(rec, inLocale(f.authedRequest(t, http.MethodGet, tc.target(t, f), "", f.Principal), i18n.JaJP))

			body := rec.Body.String()
			want := ja.T(tc.titleKey)
			require.NotEqual(t, en.T(tc.titleKey), want, "ja-JP must translate %s", tc.titleKey)
			assert.Contains(t, body, want)
			assert.NotContains(t, body, en.T(tc.titleKey))
			if tc.back {
				assert.Contains(t, body, ja.T("google.error.back"))
				assert.Contains(t, body, `href="`+f.path("/credentials")+`"`)
			}
		})
	}
}
