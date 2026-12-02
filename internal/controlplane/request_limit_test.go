package controlplane

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"

	sheetv1 "altalune.id/opensheet/gen/go/sheet/v1"
	sheetv1connect "altalune.id/opensheet/gen/go/sheet/v1/sheetv1connect"
	"altalune.id/opensheet/internal/apikey"
	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/platform"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/tokens"
	"altalune.id/opensheet/internal/testutil/fakes"
)

// TestServer_HandlerOptions_CapsDecompressedBody proves an anonymous gzip body that inflates past the limit is refused before auth runs.
func TestServer_HandlerOptions_CapsDecompressedBody(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := &Server{
		Kernel: &platform.Kernel{Log: log, Reporter: apperror.NewReporter(log, false)},
		Authn:  authn.Chain{apikey.NewAuthenticator(fakes.NewAPIKey(), nil, apikey.Scheme{}), tokens.NewAuthenticator(alwaysOKVerifier{}, authn.Scheme{Prefix: apikey.DefaultPrefix})},
	}

	const procedure = sheetv1connect.SheetServiceDeleteProcedure
	handler := connect.NewUnaryHandlerSimple(
		procedure,
		func(_ context.Context, _ *sheetv1.DeleteRequest) (*sheetv1.DeleteResponse, error) {
			return &sheetv1.DeleteResponse{}, nil
		},
		s.handlerOptions()...,
	)
	mux := http.NewServeMux()
	mux.Handle(procedure, handler)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	client := connect.NewClient[sheetv1.DeleteRequest, sheetv1.DeleteResponse](http.DefaultClient, ts.URL+procedure, connect.WithSendGzip())

	t.Run("over-limit gzip body is refused", func(t *testing.T) {
		_, err := client.CallUnary(t.Context(), connect.NewRequest(&sheetv1.DeleteRequest{SheetId: strings.Repeat("a", 8<<20)}))
		if connect.CodeOf(err) != connect.CodeResourceExhausted {
			t.Fatalf("code = %v, want %v (err: %v)", connect.CodeOf(err), connect.CodeResourceExhausted, err)
		}
	})

	t.Run("normal body reaches auth", func(t *testing.T) {
		_, err := client.CallUnary(t.Context(), connect.NewRequest(&sheetv1.DeleteRequest{SheetId: "x"}))
		if connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Fatalf("code = %v, want %v (err: %v)", connect.CodeOf(err), connect.CodeUnauthenticated, err)
		}
	})
}
