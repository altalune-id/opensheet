package templates

import (
	"strings"
	"testing"

	"altalune.id/opensheet/internal/i18n"
	"altalune.id/opensheet/internal/platform/capabilities"
	"altalune.id/opensheet/internal/web"
)

func TestLogin_SSOButton(t *testing.T) {
	d := web.LayoutData{
		Translator: i18n.NewEmbeddedBundle(i18n.EnUS).For(i18n.EnUS),
		Caps:       capabilities.Capabilities{ExternalIdentity: true},
	}

	body := render(t, LoginPage(d, LoginView{}))
	if !strings.Contains(body, "Sign in or create an account") {
		t.Error("first visit: want the neutral sign-in label")
	}
	if !strings.Contains(body, `src="/static/othra-mark-tile.svg?v=`) {
		t.Error("first visit: want the bundled fingerprint tile as the default logo")
	}

	body = render(t, LoginPage(d, LoginView{LastEmail: "siti@example.co.id"}))
	if !strings.Contains(body, "Continue as <bdi>siti@example.co.id</bdi>") {
		t.Error("returning visit: want the email isolated in <bdi>")
	}
	if !strings.Contains(body, "focus-visible:outline-primary") {
		t.Error("want the primary focus ring on the sign-in button")
	}

	d.Caps.OIDCButtonLogoURL = "/brand/idp.svg"
	d.Caps.OIDCButtonLabel = "Sign in with Acme"
	body = render(t, LoginPage(d, LoginView{}))
	if !strings.Contains(body, `src="/brand/idp.svg"`) || !strings.Contains(body, "Sign in with Acme") {
		t.Error("oidc.buttonLogoURL and oidc.buttonLabel must still override the defaults")
	}
}
