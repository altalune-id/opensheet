package legal_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/legal"
)

const fixture = `---
title: Privacy Policy
updated: 2026-11-29
summary:
  - We store your email.
  - Ask us at %CONTACT%.
---

Intro paragraph.

## 1. What we store

Your email address.

## 2. Deletion

To delete your account, email %CONTACT%.
We confirm a deletion within 72 hours.

## 3. Contact

Send questions to %CONTACT%.
`

const link = `<a class="link" href="mailto:help@example.com">help@example.com</a>`

func parseFixture(t *testing.T) *legal.Document {
	t.Helper()
	d, err := legal.Parse("privacy", []byte(fixture))
	require.NoError(t, err)
	return d
}

func TestTerms_ParsesAndRenders(t *testing.T) {
	t.Parallel()
	d, err := legal.Terms()
	require.NoError(t, err)
	assert.Equal(t, legal.TermsSlug, d.Slug)
	assert.NotEmpty(t, d.Title, "frontmatter title")
	assert.False(t, d.UpdatedAt.IsZero(), "frontmatter date")
	assert.Contains(t, d.HTML, "<h2 id=")
	assert.NotContains(t, d.HTML, "<h1", "the page header shows the one title")
}

func TestPrivacy_ParsesAndRenders(t *testing.T) {
	t.Parallel()
	d, err := legal.Privacy()
	require.NoError(t, err)
	assert.NotEmpty(t, d.Title)
	assert.Contains(t, d.HTML, "<h2 id=")
	assert.NotContains(t, d.HTML, "<h1", "the page header shows the one title")
}

func TestLegal_ShippedDocsHaveSummaryAndTOC(t *testing.T) {
	t.Parallel()
	for _, slug := range []string{legal.TermsSlug, legal.PrivacySlug} {
		d, err := legal.BySlug(slug)
		require.NoError(t, err)
		assert.NotEmpty(t, d.Summary, "%s: In short box", slug)
		assert.NotEmpty(t, d.TOC, "%s: table of contents", slug)
		for _, s := range d.WithContact("").Summary {
			assert.NotContains(t, s, "%CONTACT%", slug)
		}
	}
}

func TestBySlug(t *testing.T) {
	t.Parallel()
	tests := []struct {
		slug    string
		wantErr bool
	}{
		{legal.TermsSlug, false},
		{legal.PrivacySlug, false},
		{"unknown", true},
	}
	for _, tc := range tests {
		t.Run(tc.slug, func(t *testing.T) {
			t.Parallel()
			_, err := legal.BySlug(tc.slug)
			if (err != nil) != tc.wantErr {
				t.Errorf("err = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}

func TestLegal_SummaryAndTOCParsed(t *testing.T) {
	t.Parallel()
	d := parseFixture(t)
	assert.Equal(t, "Privacy Policy", d.Title)
	assert.Equal(t, []string{"We store your email.", "Ask us at %CONTACT%."}, d.Summary)
	require.Len(t, d.TOC, 3)
	assert.Equal(t, "1. What we store", d.TOC[0].Text)
	for _, h := range d.TOC {
		assert.NotEmpty(t, h.ID)
		assert.Contains(t, d.HTML, `<h2 id="`+h.ID+`">`+h.Text+`</h2>`)
	}
}

func TestLegal_SummaryBulletMayHoldAColon(t *testing.T) {
	t.Parallel()
	raw := "---\ntitle: Terms\nupdated: 2026-11-29\nsummary:\n  - Note: your sheets stay yours.\n  - Plain bullet.\n---\n\n## 1. One\n\nText.\n"
	d, err := legal.Parse("terms", []byte(raw))
	require.NoError(t, err)
	assert.Equal(t, []string{"Note: your sheets stay yours.", "Plain bullet."}, d.Summary)
}

func TestLegal_ContactTokenFilled(t *testing.T) {
	t.Parallel()
	d := parseFixture(t)
	with := d.WithContact(" help@example.com ")
	assert.Equal(t, 2, strings.Count(with.HTML, link), "deletion and contact lines")
	assert.NotContains(t, with.HTML, "%CONTACT%")
	assert.Equal(t, []string{"We store your email.", "Ask us at help@example.com."}, with.Summary)
	assert.Len(t, with.TOC, 3)
	assert.Contains(t, d.HTML, "%CONTACT%", "WithContact must not change the shared document")
	assert.Contains(t, d.Summary[1], "%CONTACT%", "WithContact must not change the shared summary")
	assert.NotContains(t, d.WithContact(`a"<b>@example.com`).HTML, "<b>", "contact must be escaped")
}

func TestLegal_BlankContactDropsContactLines(t *testing.T) {
	t.Parallel()
	d := parseFixture(t)
	without := d.WithContact("  ")
	assert.NotContains(t, without.HTML, "%CONTACT%")
	assert.NotContains(t, without.HTML, "mailto:")
	assert.NotContains(t, without.HTML, "To delete your account")
	assert.NotContains(t, without.HTML, "3. Contact", "a section left empty goes with its lines")
	assert.Contains(t, without.HTML, "We confirm a deletion within 72 hours.")
	assert.Equal(t, []string{"We store your email."}, without.Summary)
	require.Len(t, without.TOC, 2)
	assert.Equal(t, "2. Deletion", without.TOC[1].Text)
}
