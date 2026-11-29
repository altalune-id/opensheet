package templates

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func mintedView() APIKeysView {
	return APIKeysView{Base: "/orgs/acme/projects/alpha/apikeys", CanManage: true, Minted: &APIKeyMinted{Name: "ci", Plaintext: "osk_secret123"}}
}

func TestAPIKeysPage_MintedBannerSitsAboveTheMintForm(t *testing.T) {
	html := render(t, APIKeysPage(uiData(), mintedView()))
	slot := strings.Index(html, `id="apikey-minted"`)
	key := strings.Index(html, "osk_secret123")
	form := strings.Index(html, `hx-post="/orgs/acme/projects/alpha/apikeys"`)
	require.NotEqual(t, -1, slot)
	require.Less(t, slot, key, "the key renders inside the minted slot")
	require.Less(t, key, form, "the one-time key is above the mint form, not under the fold")
	require.Equal(t, 1, strings.Count(html, "osk_secret123")-strings.Count(html, `data-copy="osk_secret123"`), "the key shows once as text")
}

func TestAPIKeysMintedBanner_StacksOnPhonesAndOffersCopy(t *testing.T) {
	html := render(t, APIKeysPage(uiData(), mintedView()))
	require.Regexp(t, `class="alert [^"]*\balert-vertical\b[^"]*\bsm:alert-horizontal\b`, html)
	require.Contains(t, html, `data-copy="osk_secret123"`)
	require.Regexp(t, `<div class="join w-full[^"]*">`, html)
}

func TestAPIKeyList_FragmentSwapsTheMintedSlot(t *testing.T) {
	html := render(t, APIKeyList(uiData(), mintedView()))
	require.Regexp(t, `<hx-partial hx-target="#apikey-minted" hx-swap="innerHTML" hx-nonce="[^"]*">`, html)
	require.Contains(t, html, "osk_secret123")

	v := mintedView()
	v.Minted = nil
	empty := render(t, APIKeyList(uiData(), v))
	require.Regexp(t, `<hx-partial hx-target="#apikey-minted" hx-swap="innerHTML" hx-nonce="[^"]*"></hx-partial>`, empty, "a later swap clears a stale key")
}

func TestAPIKeysMintedBanner_ScrollsIntoViewAndTakesFocusQuietly(t *testing.T) {
	html := render(t, APIKeysPage(uiData(), mintedView()))
	require.Regexp(t, `hx-swap="outerHTML show:#apikey-minted:top"`, html, "the mint swap scrolls the banner into view")
	require.Regexp(t, `<p tabindex="-1" data-focus-after-swap class="[^"]*">apikey\.minted_heading</p>`, html, "the heading takes focus after the swap")
	banner := html[strings.Index(html, `id="apikey-minted"`):strings.Index(html, "osk_secret123")]
	require.NotContains(t, banner, `role="status"`, "the one-time key is not announced as a live region")
}
