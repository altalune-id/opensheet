package templates

import (
	"strings"
	"testing"
)

func TestErrorPage_NotFoundVariant(t *testing.T) {
	d := enData()
	body := render(t, ErrorPage(d, ErrorView{
		Status: 404, Title: "Page not found", BackLabel: "Sign in", BackHref: "/login",
		AboutLabel: "About OpenSheet", AboutHref: "https://example.com/opensheet/", NotFound: true,
	}))
	for _, want := range []string{`href="/login"`, `href="https://example.com/opensheet/"`, "<svg"} {
		if !strings.Contains(body, want) {
			t.Errorf("not-found page lacks %q: %s", want, body)
		}
	}
	if strings.Contains(body, d.Tr("error.return_home")) {
		t.Error("the state action replaces Return home on the not-found page")
	}

	plain := render(t, ErrorPage(d, ErrorView{Status: 404, Title: "Not found"}))
	if strings.Contains(plain, "<svg") || strings.Contains(plain, "About OpenSheet") {
		t.Error("an ordinary error page shows no brand mark and no About link")
	}
}
