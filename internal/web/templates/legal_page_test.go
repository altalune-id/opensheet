package templates

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"altalune.id/opensheet/internal/i18n"
	"altalune.id/opensheet/internal/legal"
)

func TestLegal_PageShowsSummaryContentsAndFooter(t *testing.T) {
	doc := &legal.Document{
		Slug:      legal.TermsSlug,
		Title:     "Terms of Service",
		HTML:      `<h2 id="your-account">Your account</h2><p>Body.</p>`,
		UpdatedAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		Summary:   []string{"You own your <data>."},
		TOC:       []legal.Heading{{ID: "your-account", Text: "Your account"}},
	}
	body := render(t, LegalPage(enData(), LegalView{Doc: doc}))

	assert.Equal(t, 1, strings.Count(body, "<h1"), "the title renders once")
	assert.Contains(t, body, `Last updated <time datetime="2026-11-01" data-local="date" data-tz="UTC">2026-11-01</time>`)
	assert.Contains(t, between(t, body, "data-legal-summary", "</aside>"), "You own your &lt;data&gt;.")
	assert.Contains(t, between(t, body, "data-legal-toc", "</nav>"), `<a href="#your-account"`)
	footer := between(t, body, "data-legal-footer", "</footer>")
	assert.Contains(t, footer, `href="/privacy"`)
	assert.Contains(t, footer, "Privacy Policy")
	assert.Contains(t, footer, `href="/login"`)
	assert.NotRegexp(t, colourLiteral, body)
}

func TestLegal_PrivacyFooterLinksTerms(t *testing.T) {
	body := render(t, LegalPage(enData(), LegalView{Doc: &legal.Document{Slug: legal.PrivacySlug, Title: "Privacy Policy"}}))
	footer := between(t, body, "data-legal-footer", "</footer>")
	assert.Contains(t, footer, `href="/terms"`)
	assert.NotContains(t, body, "data-legal-summary", "no summary, no box")
	assert.NotContains(t, body, "data-legal-toc", "no headings, no contents")
}

func legalDoc() *legal.Document {
	return &legal.Document{
		Slug:    legal.TermsSlug,
		Title:   "Terms of Service",
		HTML:    `<h2 id="a">1. The service</h2>`,
		Summary: []string{"Short."},
		TOC:     []legal.Heading{{ID: "a", Text: "1. The service"}},
	}
}

func TestLegal_ContentsListIsUnnumbered(t *testing.T) {
	toc := between(t, render(t, LegalPage(enData(), LegalView{Doc: legalDoc()})), "data-legal-toc", "</nav>")
	assert.Contains(t, toc, "list-none")
	assert.NotContains(t, toc, "list-decimal", "the headings carry their own numbers")
}

func TestLegal_EnglishBodyIsMarkedLTRInOtherLocales(t *testing.T) {
	d := enData()
	d.Locale, d.Dir = i18n.ArSA, "rtl"
	d.Translator = i18n.NewEmbeddedBundle(i18n.EnUS).For(i18n.ArSA)
	body := render(t, LegalPage(d, LegalView{Doc: legalDoc()}))
	assert.Contains(t, body, `data-legal-summary lang="en" dir="ltr"`)
	assert.Contains(t, body, `<article lang="en" dir="ltr"`)
	assert.Contains(t, body, "data-legal-english-only")

	en := enData()
	en.Locale = i18n.EnUS
	assert.NotContains(t, render(t, LegalPage(en, LegalView{Doc: legalDoc()})), "data-legal-english-only")
}
