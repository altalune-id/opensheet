package legal_test

import (
	"strings"
	"testing"
	"time"

	"altalune.id/opensheet/internal/invite"
	"altalune.id/opensheet/internal/legal"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/sheet"
	"altalune.id/opensheet/internal/web"
)

// TestLegal_NumbersMatchTheCode ties each duration the privacy notice states to the constant that enforces it, so a code change fails here first.
func TestLegal_NumbersMatchTheCode(t *testing.T) {
	text := docText(t, legal.Privacy)
	for _, c := range []struct {
		got, want time.Duration
		phrase    string
	}{
		{sheet.MaxCacheTTL, 24 * time.Hour, "up to 24 hours"},
		{sheet.IdempotencyTTL, 24 * time.Hour, "kept for 24 hours"},
		{session.SupportTTL, time.Hour, "ends after 60 minutes"},
		{web.SessionTTL, 12 * time.Hour, "up to 12 hours"},
		{invite.DefaultTTL, 7 * 24 * time.Hour, "which is 7 days"},
	} {
		if c.got != c.want {
			t.Errorf("the notice says %q but the code holds %s", c.phrase, c.got)
		}
		if !strings.Contains(text, c.phrase) {
			t.Errorf("privacy misses %q", c.phrase)
		}
	}
}
