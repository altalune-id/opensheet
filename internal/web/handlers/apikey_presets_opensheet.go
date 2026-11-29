package handlers

import (
	"net/http"
	"slices"
	"strings"

	"altalune.id/opensheet/internal/apikey"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/web/templates"
)

const (
	keyPresetRead      = "read"
	keyPresetReadWrite = "read-write"
)

//i18n:use apikey.preset_*
func keyPresets() []templates.APIKeyPreset {
	out := make([]templates.APIKeyPreset, 0, 2)
	for _, p := range []string{keyPresetRead, keyPresetReadWrite} {
		out = append(out, templates.APIKeyPreset{
			Value:    p,
			LabelKey: "apikey.preset_" + strings.ReplaceAll(p, "-", "_"),
			HelpKey:  "apikey.preset_" + strings.ReplaceAll(p, "-", "_") + "_help",
			Checked:  p == keyPresetRead,
		})
	}
	return out
}

func presetScopes(preset string) ([]string, bool) {
	switch preset {
	case keyPresetRead:
		return []string{authn.ScopeSheetsRead}, true
	case keyPresetReadWrite:
		return []string{authn.ScopeSheetsRead, authn.ScopeSheetsWrite}, true
	}
	return nil, false
}

// SECURITY: a form that carries a preset field mints only a preset from the table; checked scopes win.
func formScopes(r *http.Request) ([]string, bool) {
	if scopes := selectedScopes(r.PostForm["scopes"]); len(scopes) > 0 || !r.PostForm.Has("preset") {
		return scopes, true
	}
	return presetScopes(r.PostForm.Get("preset"))
}

// SECURITY: the curl is built from the minted row's own pins, so a key pinned to one sheet never shows another's URL.
func (h *APIKeyHandler) mintedNextStep(sc ProjectScope, minted *templates.APIKeyMinted, items []*apikey.APIKey, resources []APIKeyResource) {
	i := slices.IndexFunc(items, func(k *apikey.APIKey) bool { return k.ID.String() == minted.ID })
	if i < 0 {
		return
	}
	target := slices.IndexFunc(resources, func(res APIKeyResource) bool {
		return len(items[i].ResourceIDs) == 0 || slices.Contains(items[i].ResourceIDs, res.ID)
	})
	if target < 0 {
		minted.PublishPath = h.ProjectURL(sc, "/spreadsheets")
		return
	}
	minted.DevelopersPath = h.ProjectURL(sc, "/developers")
	if !slices.Contains(items[i].Scopes, authn.ScopeSheetsRead) {
		return
	}
	url := h.sheetURL(sc.org.Slug, sc.project.Slug, resources[target].Slug)
	minted.Sheet = resources[target].Name
	minted.Curl = maskedSnippetsFor(snippetInput{URL: url, Method: http.MethodGet, Key: minted.Plaintext})
}
