package interceptor_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"connectrpc.com/connect"

	"altalune.id/opensheet/internal/controlplane/interceptor"
	"altalune.id/opensheet/internal/platform/ratelimit"
)

func TestWrap_RateLimitIsResourceExhaustedWithRetryAfter(t *testing.T) {
	next := connect.UnaryFunc(func(context.Context, connect.AnyRequest) (connect.AnyResponse, error) {
		return nil, fmt.Errorf("read: %w", &ratelimit.LimitedError{Rule: "google-credential", RetryAfter: 1500 * time.Millisecond})
	})
	_, err := interceptor.Wrap(nil)(next)(context.Background(), newReq())
	var cerr *connect.Error
	if !errors.As(err, &cerr) {
		t.Fatalf("got %T", err)
	}
	if cerr.Code() != connect.CodeResourceExhausted {
		t.Fatalf("code = %v, want ResourceExhausted", cerr.Code())
	}
	if got := cerr.Meta().Get("Retry-After"); got != "2" {
		t.Fatalf("Retry-After = %q, want 2", got)
	}
}
