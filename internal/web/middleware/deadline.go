package middleware

import (
	"context"
	"net/http"
	"time"
)

// Deadline bounds each request's context by the budget it returns for that request.
func Deadline(budget func(*http.Request) time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), budget(r))
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
