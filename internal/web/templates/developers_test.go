package templates

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func devView() DevelopersView {
	snip := []Snippet{{Lang: "curl", Label: "curl", Code: "curl -sS 'https://x.test/s'"}, {Lang: "js", Label: "JavaScript", Code: "fetch()"}}
	return DevelopersView{
		ProjectSlug: "alpha", HasUsableKey: true, CanCreateKeys: true,
		Sheets:   []DevSheetOption{{Slug: "people", Selected: true}, {Slug: "orders"}},
		Selected: "people", URL: "https://x.test/s",
		Read: snip, Query: snip, MCPURL: "https://x.test/mcp",
	}
}

func TestDevelopers_SnippetsAndSheetPicker(t *testing.T) {
	body := render(t, DevelopersPage(settingsData(), devView()))
	assert.Contains(t, body, `data-ready="developers"`)
	assert.Contains(t, body, `data-snippets="read"`)
	assert.Contains(t, body, `data-snippets="query"`)
	assert.NotContains(t, body, `data-snippets="write"`)
	assert.Contains(t, body, `data-write-off`)
	assert.Contains(t, body, `id="dv-read-tab-curl"`)
	assert.Contains(t, body, `hx-get="/orgs/acme/projects/alpha/developers"`)
	assert.Regexp(t, `<select[^>]*hx-nonce="n0nce"`, body)
	assert.Contains(t, body, `data-copy="curl -sS &#39;https://x.test/s&#39;"`)
	assert.Contains(t, body, "https://x.test/mcp")
	assert.NotContains(t, body, `data-empty="developers"`)
}

func TestDevelopers_EmptyStates(t *testing.T) {
	v := devView()
	v.HasUsableKey = false
	noKey := render(t, DevelopersPage(settingsData(), v))
	assert.Contains(t, noKey, `data-empty="developers"`)
	assert.Contains(t, noKey, `href="/orgs/acme/projects/alpha/apikeys"`)

	none := render(t, DevelopersPage(settingsData(), DevelopersView{ProjectSlug: "alpha", HasUsableKey: true}))
	assert.Contains(t, none, `data-empty="developers-sheet"`)
	assert.Contains(t, none, `href="/orgs/acme/projects/alpha/sheets"`)
	assert.NotContains(t, none, `data-ready="developers"`)
}

func TestDevelopers_PublicWritableSheetStillOffersWrite(t *testing.T) {
	v := devView()
	v.Public, v.Writable = true, true
	v.Write = []Snippet{{Lang: "curl", Label: "curl", Code: "curl -X POST"}}
	body := render(t, DevelopersSnippets(settingsData(), v))
	assert.Contains(t, body, `id="dv-snippets"`)
	assert.Contains(t, body, `data-snippets="write"`)
	assert.NotContains(t, body, "data-write-off")
	assert.Contains(t, body, "Anyone with the URL can read this sheet. No key needed.")
}

func TestDevelopers_PickerReviewFixes(t *testing.T) {
	v := devView()
	v.Sheets = []DevSheetOption{{Slug: "people", Name: "People tab", Public: true, Selected: true}}
	body := render(t, DevelopersPage(settingsData(), v))
	assert.Contains(t, body, ">People tab (public)</option>")
	assert.Regexp(t, `<select[^>]*hx-push-url="true"`, body)
	assert.Contains(t, body, "<noscript>")
	assert.Equal(t, 2, strings.Count(body, `<span class="sr-only">(opens in a new tab)</span>`))
}

func TestSnippetPanel_ShowsDisplayCopiesCode(t *testing.T) {
	body := render(t, snippetPanel(enData(), "Read", Snippet{Lang: "curl", Label: "curl", Code: "KEY osk_full", Display: "KEY osk_••••"}))
	assert.Contains(t, body, `data-copy="KEY osk_full"`)
	assert.Contains(t, body, "<code class=\"pe-4\">KEY osk_••••</code>")
	assert.NotContains(t, body, ">KEY osk_full<")
}

func TestDevelopers_KeyNoteOnlyWithAKeyAndNamesInCopy(t *testing.T) {
	v := devView()
	v.Sheets = []DevSheetOption{{Slug: "orders", Name: "Orders", Selected: true}}
	v.Selected, v.SelectedName = "orders", "Orders"
	body := render(t, DevelopersPage(settingsData(), v))
	assert.Contains(t, body, "Use the key you saved")
	assert.Contains(t, body, "Writes are off for Orders.")

	v.HasUsableKey = false
	assert.NotContains(t, render(t, DevelopersPage(settingsData(), v)), "Use the key you saved")
}

func TestNav_QuickstartLabel(t *testing.T) {
	assert.Equal(t, "Quickstart", enData().Tr("nav.developers"))
	assert.Equal(t, "Developers", enData().Tr("developers.title"))
}

func TestDevelopers_CreateKeyPromptOnlyForKeyManagers(t *testing.T) {
	v := devView()
	v.HasUsableKey, v.CanCreateKeys = false, true
	assert.Contains(t, render(t, DevelopersPage(settingsData(), v)), "data-create-key")

	v.CanCreateKeys = false
	member := render(t, DevelopersPage(settingsData(), v))
	assert.NotContains(t, member, "data-create-key")
	assert.Contains(t, member, "Use the key you saved, or ask an owner or admin for one.")

	v.HasUsableKey = true
	withKey := render(t, DevelopersPage(settingsData(), v))
	assert.Contains(t, withKey, "Use the key you saved, or ask an organization owner or admin for a new one.")
	assert.NotContains(t, withKey, "or create a new one")
}
