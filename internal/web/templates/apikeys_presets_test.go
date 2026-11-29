package templates

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func projectKeysView() APIKeysView {
	return APIKeysView{
		Base: "/orgs/acme/projects/alpha/apikeys", CanManage: true,
		Scopes:   []APIKeyScopeOption{{Value: "cache:purge", LabelKey: "apikey.scope.cache_purge"}},
		Expiries: []APIKeyExpiryOption{{Days: "30", LabelKey: "apikey.expiry.30", Selected: true}},
		Presets: []APIKeyPreset{
			{Value: "read", LabelKey: "apikey.preset_read", HelpKey: "apikey.preset_read_help", Checked: true},
			{Value: "read-write", LabelKey: "apikey.preset_read_write", HelpKey: "apikey.preset_read_write_help"},
		},
	}
}

func TestAPIKeys_ProjectPresetFlow(t *testing.T) {
	body := render(t, APIKeysPage(settingsData(), projectKeysView()))
	assert.Equal(t, 2, strings.Count(body, `name="preset" form="apikey-mint-form"`))
	assert.Contains(t, body, "Read only")
	assert.Contains(t, body, "Read and write")
	assert.Contains(t, body, `name="scopes" value="cache:purge" form="apikey-mint-form"`)
	assert.Contains(t, body, "Advanced: choose scopes")
	assert.Regexp(t, regexp.MustCompile(`data-dialog-open="apikey-dialog"[^>]*>Continue</button>`), body)
	assert.Regexp(t, regexp.MustCompile(`<button type="submit"[^>]*>Create key</button>`), body)
	assert.Regexp(t, regexp.MustCompile(`<section[^>]*class="group[^"]*"[\s\S]*<dialog[^>]*id="apikey-dialog"[\s\S]*</section>[\s\S]*id="apikey-list"`), body)
	assert.Regexp(t, regexp.MustCompile(`<form[^>]*id="apikey-mint-form"[^>]*hx-post="/orgs/acme/projects/alpha/apikeys"[^>]*hx-nonce="n0nce"`), body)
	assert.Contains(t, body, "group-has-[input[name=preset][value=read-write]:checked]:block")
	assert.Contains(t, body, "group-has-[input[name=scopes]:checked]:block")
	assert.NotContains(t, body, "Mint")
}

func TestAPIKeys_OrgPageKeepsThePlainForm(t *testing.T) {
	v := projectKeysView()
	v.OrgLevel, v.Presets = true, nil
	body := render(t, APIKeysPage(settingsData(), v))
	assert.NotContains(t, body, `name="preset"`)
	assert.NotContains(t, body, `data-dialog-open="apikey-dialog"`)
}

func TestAPIKeys_MintedRevealMasksTheKeyAndLinksOn(t *testing.T) {
	v := projectKeysView()
	v.Minted = &APIKeyMinted{ID: "k1", Plaintext: "osk_secret", Sheet: "people", DevelopersPath: "/orgs/acme/projects/alpha/developers",
		Curl: []Snippet{{Lang: "curl", Label: "curl", Code: "curl -sS 'https://x.test/s' -H 'Authorization: Bearer osk_secret'"}}}
	body := render(t, APIKeyList(settingsData(), v))
	assert.Regexp(t, regexp.MustCompile(`<input[^>]*id="apikey-minted-key"[^>]*type="password"[^>]*value="osk_secret"`), body)
	assert.Contains(t, body, `id="mint-tab-curl"`)
	assert.Contains(t, body, "Try it: read the people sheet")
	assert.Regexp(t, regexp.MustCompile(`<a href="/orgs/acme/projects/alpha/developers"[^>]*data-minted-developers`), body)
	assert.NotContains(t, body, "data-minted-publish")
	assert.Contains(t, body, "Copy your new key now. You won&#39;t see it again.")

	v.Minted = &APIKeyMinted{ID: "k1", Plaintext: "osk_secret", PublishPath: "/orgs/acme/projects/alpha/spreadsheets"}
	none := render(t, APIKeyList(settingsData(), v))
	assert.Regexp(t, regexp.MustCompile(`<a href="/orgs/acme/projects/alpha/spreadsheets"[^>]*data-minted-publish`), none)
	assert.Regexp(t, regexp.MustCompile(`<p[^>]*>Publish a sheet to try your key.</p>\s*<div class="flex flex-wrap`), none)
	assert.NotContains(t, none, "mint-tab-curl")
}
