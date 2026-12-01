package web

import (
	"strings"
	"testing"
)

func TestOIDCButtonLogoURL_FallsBackToTheSSOTile(t *testing.T) {
	d := LayoutData{BasePath: "/app"}
	got := d.OIDCButtonLogoURL()
	if !strings.HasPrefix(got, "/app/static/othra-mark-tile.svg?v=") {
		t.Errorf("fallback = %q, want the bundled SSO tile", got)
	}
	if _, err := staticFS.ReadFile("static/othra-mark-tile.svg"); err != nil {
		t.Errorf("fallback icon is not embedded: %v", err)
	}
	d.Caps.OIDCButtonLogoURL = " https://idp.example/logo.png "
	if got := d.OIDCButtonLogoURL(); got != "https://idp.example/logo.png" {
		t.Errorf("configured logo = %q", got)
	}
}
