package templates

import (
	"strings"
	"testing"

	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/web"
)

func tipFixture(anchored bool) web.Tip {
	tip := web.Tip{ID: "fixture-tip", Flow: "fixture", TextKey: "tips.fixture"}
	if anchored {
		tip.Target = "fixture-target"
	}
	return tip
}

func tipData(seen ...string) web.LayoutData {
	return web.LayoutData{Nonce: "n0nce", CurrentPath: "/p/x?y=1", Principal: &session.Principal{Email: "a@example.com", TipsSeen: seen}}
}

func TestTip_TextComesFromItsTranslationKey(t *testing.T) {
	for _, tip := range []web.Tip{tipFixture(false), tipFixture(true)} {
		out := render(t, tipFor(tipData(), tip))
		if !strings.Contains(out, ">"+tip.TextKey+"<") {
			t.Errorf("tip %q does not render d.Tr(%q): %s", tip.ID, tip.TextKey, out)
		}
	}
}

func TestTip_RendersNothingForUnknownOrSeenOrSignedOut(t *testing.T) {
	tip := tipFixture(false)
	for name, out := range map[string]string{
		"unknown":    render(t, Tip(tipData(), "nope")),
		"seen":       render(t, tipFor(tipData(tip.ID), tip)),
		"signed out": render(t, tipFor(web.LayoutData{Nonce: "n0nce"}, tip)),
	} {
		if strings.TrimSpace(out) != "" {
			t.Errorf("%s: want no markup, got %s", name, out)
		}
	}
}

func TestTip_DismissPostsWithAndWithoutJS(t *testing.T) {
	tip := tipFixture(true)
	out := render(t, tipFor(tipData(), tip))
	for _, want := range []string{
		`data-tip="` + tip.ID + `"`,
		`data-tip-flow="` + tip.Flow + `"`,
		`role="note"`,
		`tabindex="-1"`,
		`method="post"`,
		`action="/tips/` + tip.ID + `/seen"`,
		`hx-post="/tips/` + tip.ID + `/seen"`,
		`hx-nonce="n0nce"`,
		`hx-swap="none"`,
		`name="redirect" value="/p/x?y=1"`,
		`name="all" value="1"`,
		`>tips.skip_all<`,
		`>tips.got_it<`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("tip lacks %s\n%s", want, out)
		}
	}
}

func TestTip_AnchoredTipWaitsForItsTarget(t *testing.T) {
	tip := tipFixture(true)
	out := render(t, tipFor(tipData(), tip))
	open := out[:strings.Index(out, ">")]
	for _, want := range []string{`data-tip-for="` + tip.Target + `"`, ` hidden`, `class="card `, ` z-20 `, ` outline-none `} {
		if !strings.Contains(open, want) {
			t.Errorf("anchored tip lacks %s\n%s", want, out)
		}
	}
}
