package web

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"regexp"
	"strings"
	"testing"
)

var fontURL = regexp.MustCompile(`url\("\./([a-z0-9-]+\.woff2)"\)`)

// TestVendorMatchesPinnedDigest fails on any embedded vendored byte scripts/ui-vendor.sh did not verify.
func TestVendorMatchesPinnedDigest(t *testing.T) {
	pinned := map[string]string{
		"static/easymde.min.css":                        "6eee36340432776d682e7372ec4a7eb29be4fdb3ffada32c0bfa5e31a5ef34a2",
		"static/easymde.min.js":                         "2c06bddfd0c89176db08ccf9d42e2beaa9b4f1a4ff8fb2ec0bf1bed25ce08e05",
		"static/htmx.min.js":                            "e484d9171a9db30a39c8f16e3d709d4137f3211c659f8e6125816635033d593f",
		"static/hx-csp.min.js":                          "279f659b9ec8658e3d47230cc545b0bb4e3efa4c2d780454d54db104a5257b7d",
		"static/geist-latin-wght-normal.woff2":          "19f9c92546aa300c312235e3125af1b81394d8db9a4bc4a425cd5b641d2d54e1",
		"static/geist-latin-ext-wght-normal.woff2":      "824f485b5d26e2f2da3c2b236132ece1bc8e4e43373452950bb0e40548b4313f",
		"static/geist-mono-latin-wght-normal.woff2":     "684ad5b531f81d43c1e8c7038262d5db7cdc1f68006e04d6c7769efa8d33c8cc",
		"static/geist-mono-latin-ext-wght-normal.woff2": "1a189eb997c3e2ece68373e387afaec9e8617424186c4b1ab3cff7c54ba6223b",
	}
	for name, want := range pinned {
		b, err := staticFS.ReadFile(name)
		if err != nil {
			t.Errorf("read %s: %v — run `make ui-vendor`", name, err)
			continue
		}
		sum := sha256.Sum256(b)
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Errorf("vendored %s sha256 = %s, want %s — re-run scripts/ui-vendor.sh and bump both pins together", name, got, want)
		}
	}
}

// TestCompiledCSSIsEmbedded fails when the committed Tailwind output is missing from the binary.
func TestCompiledCSSIsEmbedded(t *testing.T) {
	const minBytes = 5000
	b, err := staticFS.ReadFile("static/app.css")
	if err != nil {
		t.Fatalf("read static/app.css: %v — run `make ui-vendor` and commit the result", err)
	}
	if len(b) < minBytes {
		t.Errorf("static/app.css is %d bytes, want >= %d — the Tailwind compile produced an empty sheet", len(b), minBytes)
	}
}

// TestVendor_NoBasecoat fails when a Tailwind 3 or Basecoat file comes back.
func TestVendor_NoBasecoat(t *testing.T) {
	for _, name := range []string{"basecoat.css", "app.tailwind.css", "themes.css", "daisyui.mjs", "daisyui-theme.mjs"} {
		if _, err := staticFS.ReadFile("static/" + name); err == nil {
			t.Errorf("static/%s is embedded; build-only files live in internal/web/ui/", name)
		}
	}
	if _, err := os.Stat("tailwind.config.js"); err == nil {
		t.Error("internal/web/tailwind.config.js is back; Tailwind 4 reads ui/app.tailwind.css")
	}
	css, err := staticFS.ReadFile("static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(css), "basecoat") {
		t.Error("static/app.css still carries Basecoat")
	}
}

// TestVendor_DaisyPinMatchesDigest fails when a build-only daisyUI file drifts from the pin in scripts/ui-vendor.sh.
func TestVendor_DaisyPinMatchesDigest(t *testing.T) {
	pinned := map[string]string{
		"ui/daisyui.mjs":       "fe2365a53ac9e27b61fb47da216353adedd07b48f409d833f405f0be22ff4ee5",
		"ui/daisyui-theme.mjs": "675978cf3ebed8110559f9997b14f26dbb52be1fb7c5854e99e01a70dd45468b",
	}
	for name, want := range pinned {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Errorf("read %s: %v — run `make ui-vendor`", name, err)
			continue
		}
		sum := sha256.Sum256(b)
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Errorf("%s sha256 = %s, want %s — re-run scripts/ui-vendor.sh and bump both pins together", name, got, want)
		}
	}
	script, err := os.ReadFile("../../scripts/ui-vendor.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range pinned {
		if !strings.Contains(string(script), want) {
			t.Errorf("scripts/ui-vendor.sh does not pin %s", want)
		}
	}
}

// TestCompiledCSSHasDaisyUIComponents fails when the daisyUI plugin is not part of the Tailwind build.
func TestCompiledCSSHasDaisyUIComponents(t *testing.T) {
	css, err := staticFS.ReadFile("static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	if !selectorDefined(string(css), ".btn") {
		t.Error("static/app.css lacks .btn — the daisyUI plugin did not run")
	}
}

// TestCompiledCSSUsesVendoredFonts fails when a font-face points at a file the binary does not embed or the stacks drop the brand fonts.
func TestCompiledCSSUsesVendoredFonts(t *testing.T) {
	css, err := staticFS.ReadFile("static/app.css")
	if err != nil {
		t.Fatal(err)
	}
	sheet := string(css)
	if !strings.Contains(sheet, `--font-sans: "Geist"`) || !strings.Contains(sheet, `--font-mono: "Geist Mono"`) {
		t.Error("app.css font tokens must lead with Geist and Geist Mono")
	}
	urls := fontURL.FindAllStringSubmatch(sheet, -1)
	if len(urls) < 4 {
		t.Fatalf("app.css has %d font-face urls, want 4", len(urls))
	}
	for _, m := range urls {
		if _, err := staticFS.ReadFile("static/" + m[1]); err != nil {
			t.Errorf("font-face url %s is not embedded: %v", m[1], err)
		}
	}
}
