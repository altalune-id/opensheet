package boot

import (
	"io"
	"log/slog"
	"testing"

	"altalune.id/opensheet/internal/legal"
	"altalune.id/opensheet/internal/platform/config"
)

func TestReaccept_ExternalTermsURLDisables(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Defaults()
	doc, err := legal.Terms()
	if err != nil {
		t.Fatal(err)
	}
	if got := termsUpdatedAt(cfg, log); !got.Equal(doc.UpdatedAt) {
		t.Errorf("served terms: got %s, want the document date %s", got, doc.UpdatedAt)
	}
	cfg.Compliance.TermsURL = "https://example.com/terms"
	if got := termsUpdatedAt(cfg, log); !got.IsZero() {
		t.Errorf("external terms: got %s, want zero so only first acceptance is asked", got)
	}
}
