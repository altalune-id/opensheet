package templates

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/i18n"
	"altalune.id/opensheet/internal/web"
)

func enData() web.LayoutData {
	return web.LayoutData{Nonce: "n0nce", Translator: i18n.NewEmbeddedBundle(i18n.EnUS).For(i18n.EnUS)}
}

func between(t *testing.T, body, marker, end string) string {
	t.Helper()
	start := strings.Index(body, marker)
	require.GreaterOrEqual(t, start, 0, "no %s in body", marker)
	stop := strings.Index(body[start:], end)
	require.GreaterOrEqual(t, stop, 0, "no %s after %s", end, marker)
	return body[start : start+stop]
}

func TestLogin_ConsentLineLinksTermsAndPrivacy(t *testing.T) {
	d := enData()
	body := render(t, LoginPage(d, LoginView{LocalAuth: true, TermsURL: "/terms", PrivacyURL: "/privacy"}))
	p := between(t, body, "data-legal-consent", "</p>")
	assert.Contains(t, p, `By signing in, you agree to the <a href="/terms" class="link">Terms of Service</a>.`)
	assert.Contains(t, p, `See how we handle your data in the <a href="/privacy" class="link">Privacy Policy</a>.`)

	termsOnly := between(t, render(t, LoginPage(d, LoginView{LocalAuth: true, TermsURL: "/terms"})), "data-legal-consent", "</p>")
	assert.Contains(t, termsOnly, "Terms of Service")
	assert.NotContains(t, termsOnly, "Privacy Policy")

	assert.NotContains(t, render(t, LoginPage(d, LoginView{LocalAuth: true})), "data-legal-consent", "no URLs, no consent line")
}

func TestWelcome_CheckboxAgreesToTermsOnly(t *testing.T) {
	d := enData()
	pages := map[string]string{
		"welcome": render(t, WelcomePage(d, WelcomeView{AskAccept: true, TermsURL: "/terms", PrivacyURL: "/privacy"})),
		"signup":  render(t, SignupCompletePage(d, SignupCompleteView{AskAccept: true, TermsURL: "/terms", PrivacyURL: "/privacy"})),
	}
	for name, body := range pages {
		t.Run(name, func(t *testing.T) {
			label := between(t, body, `<label for="`+name+`-accept"`, "</label>")
			assert.Contains(t, label, `I agree to the <a href="/terms" target="_blank" rel="noopener" class="link font-medium">Terms of Service</a>.`)
			assert.NotContains(t, label, "/privacy", "the checkbox agrees to the Terms only")

			notice := between(t, body, "data-privacy-notice", "</p>")
			assert.Contains(t, notice, `Read how we handle your data in the <a href="/privacy" target="_blank" rel="noopener" class="link font-medium">Privacy Policy</a>.`)
			assert.Contains(t, body, `required class="checkbox`)
		})
	}
}
