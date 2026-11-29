package templates

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/i18n"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/web"
)

func gatePage(path string) web.LayoutData {
	return web.LayoutData{
		Nonce: "n0nce", BrandName: "OpenSheet", CurrentPath: path,
		Principal:     &session.Principal{Email: "a@b.co"},
		SupportedLocs: []i18n.Locale{i18n.EnUS, i18n.ArSA},
		Theme:         web.ParseThemePref("", ""),
	}
}

func signedOut(path string) web.LayoutData {
	d := gatePage(path)
	d.Principal = nil
	return d
}

func requireRedirectForm(t *testing.T, html, action, path string) {
	t.Helper()
	re := regexp.MustCompile(`<form[^>]*action="` + action + `"[^>]*>\s*<input type="hidden" name="redirect" value="` + regexp.QuoteMeta(path) + `"`)
	require.Regexp(t, re, html, "no %s form redirecting back to %s", action, path)
}

func TestGatePages_OfferLanguageAndAppearanceBeforeAcceptance(t *testing.T) {
	for name, html := range map[string]string{
		"welcome":         renderShell(t, web.WithContent(gatePage("/welcome"), WelcomePage(gatePage("/welcome"), WelcomeView{AskAccept: true}))),
		"signup_complete": renderShell(t, web.WithContent(gatePage("/signup/complete"), SignupCompletePage(gatePage("/signup/complete"), SignupCompleteView{}))),
		"onboard":         renderShell(t, web.WithContent(signedOut("/onboard"), OnboardPage(signedOut("/onboard"), OnboardView{}))),
	} {
		path := map[string]string{"welcome": "/welcome", "signup_complete": "/signup/complete", "onboard": "/onboard"}[name]
		requireRedirectForm(t, html, "/locale", path)
		requireRedirectForm(t, html, "/theme", path)
	}
}
