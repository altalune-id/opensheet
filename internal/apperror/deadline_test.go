package apperror_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"google.golang.org/grpc/codes"

	"altalune.id/opensheet/internal/apperror"
)

func TestDeadline_AFiredDeadlineIsA503TimeoutNotUnexpected(t *testing.T) {
	cut := apperror.New(apperror.CodeUnexpectedError, "boom", codes.Internal).WithCause(fmt.Errorf("query: %w", context.DeadlineExceeded))
	for name, err := range map[string]error{"bare": fmt.Errorf("read: %w", context.DeadlineExceeded), "already unexpected": cut} {
		ae, ok := apperror.Deadline(err)
		if !ok {
			t.Fatalf("%s: not recognized as a deadline", name)
		}
		if ae.Code() != apperror.CodeRequestTimeout || ae.GRPCCode() != codes.DeadlineExceeded || ae.HTTPStatus() != http.StatusServiceUnavailable {
			t.Errorf("%s: got %s %v %d, want %s DeadlineExceeded 503", name, ae.Code(), ae.GRPCCode(), ae.HTTPStatus(), apperror.CodeRequestTimeout)
		}
		if !errors.Is(ae, context.DeadlineExceeded) {
			t.Errorf("%s: cause dropped", name)
		}
	}
	for _, err := range []error{nil, errors.New("boom"), context.Canceled} {
		if _, ok := apperror.Deadline(err); ok {
			t.Errorf("%v: recognized as a deadline", err)
		}
	}
}
