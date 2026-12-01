package legal_test

import (
	"strings"
	"testing"

	"altalune.id/opensheet/internal/legal"
)

func docText(t *testing.T, get func() (*legal.Document, error)) string {
	t.Helper()
	d, err := get()
	if err != nil {
		t.Fatal(err)
	}
	return strings.ToLower(d.HTML)
}

// TestLegal_NoContinuedUseAcceptance pins that acceptance needs a tick, never continued use, which Indonesian consumer law treats as a prohibited standard clause.
func TestLegal_NoContinuedUseAcceptance(t *testing.T) {
	for name, get := range map[string]func() (*legal.Document, error){"terms": legal.Terms, "privacy": legal.Privacy} {
		text := docText(t, get)
		for _, phrase := range []string{"keep using", "continue to use", "continued use", "you accept the new terms"} {
			if strings.Contains(text, phrase) {
				t.Errorf("%s says %q", name, phrase)
			}
		}
	}
	if !strings.Contains(docText(t, legal.Terms), "tick the box on the welcome page") {
		t.Error("terms must say acceptance is the tick on the welcome page")
	}
}

func TestLegal_PrivacyNamesNeonForDatabase(t *testing.T) {
	text := docText(t, legal.Privacy)
	if !strings.Contains(text, "neon") {
		t.Error("privacy must name Neon, which runs the database")
	}
	if strings.Contains(text, "runs the servers and the database") {
		t.Error("privacy still says the hosting provider runs the database")
	}
}

// TestLegal_StatesTheLaunchDisclosures pins the disclosures the launch review asked for.
func TestLegal_StatesTheLaunchDisclosures(t *testing.T) {
	privacy, terms := docText(t, legal.Privacy), docText(t, legal.Terms)
	for _, want := range []string{"3 x 24 hours", "at least 1 year", "breach", "60 minutes", "read-only", "suspended"} {
		if !strings.Contains(privacy, want) {
			t.Errorf("privacy misses %q", want)
		}
	}
	for _, want := range []string{"3 x 24 hours", "limits", "suspended", "idr 1,000,000", "ask you to accept"} {
		if !strings.Contains(terms, want) {
			t.Errorf("terms misses %q", want)
		}
	}
	if strings.Contains(terms, "today that amount is zero") {
		t.Error("terms keeps the zero liability cap")
	}
}
