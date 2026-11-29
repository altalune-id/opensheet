package web

import (
	"strings"
	"testing"
)

func TestOIDCButtonLogoURL_FallsBackToTheBrandIcon(t *testing.T) {
	d := LayoutData{BasePath: "/app"}
	got := d.OIDCButtonLogoURL()
	if !strings.HasPrefix(got, "/app/static/favicon-32x32.png?v=") {
		t.Errorf("fallback = %q, want the embedded brand icon", got)
	}
	if _, err := staticFS.ReadFile("static/favicon-32x32.png"); err != nil {
		t.Errorf("fallback icon is not embedded: %v", err)
	}
	d.Caps.OIDCButtonLogoURL = " https://idp.example/logo.png "
	if got := d.OIDCButtonLogoURL(); got != "https://idp.example/logo.png" {
		t.Errorf("configured logo = %q", got)
	}
}
