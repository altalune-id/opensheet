package cli

import (
	"fmt"
	"testing"
	"time"

	"altalune.id/opensheet/internal/platform/ratelimit"
)

func TestExitCodeFor_RateLimited(t *testing.T) {
	err := fmt.Errorf("read: %w", &ratelimit.LimitedError{Rule: "api-principal", RetryAfter: time.Second})
	if got := ExitCodeFor(err); got != ExitRateLimited {
		t.Fatalf("exit = %d, want %d", got, ExitRateLimited)
	}
}
