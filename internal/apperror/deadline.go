package apperror

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"

	apperrorv1 "altalune.id/opensheet/gen/go/apperror/v1"
)

// Deadline reports err as a request timeout when a request deadline cut it, whatever layer wrapped it first.
func Deadline(err error) (*AppError, bool) {
	if !errors.Is(err, context.DeadlineExceeded) {
		return nil, false
	}
	return New(CodeRequestTimeout, "The request took too long; try again", codes.DeadlineExceeded,
		&apperrorv1.ErrorDetail{Code: CodeRequestTimeout}).WithCause(err), true
}
