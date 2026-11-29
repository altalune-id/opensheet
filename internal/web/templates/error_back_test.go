package templates

import (
	"strings"
	"testing"
)

func TestErrorPage_BackLinkRendersBeforeReturnHome(t *testing.T) {
	d := enData()
	body := render(t, ErrorPage(d, ErrorView{Status: 400, Title: "t", BackLabel: "Back to Google accounts", BackHref: "/orgs/acme/projects/alpha/credentials"}))
	back := strings.Index(body, `href="/orgs/acme/projects/alpha/credentials"`)
	home := strings.Index(body, d.Tr("error.return_home"))
	if back < 0 || !strings.Contains(body, "Back to Google accounts") {
		t.Fatalf("error page has no back link: %s", body)
	}
	if back > home {
		t.Error("the back link must come before Return home")
	}
	if plain := render(t, ErrorPage(d, ErrorView{Status: 400, Title: "t"})); strings.Contains(plain, "Back to") {
		t.Error("no back link without BackHref")
	}
}
