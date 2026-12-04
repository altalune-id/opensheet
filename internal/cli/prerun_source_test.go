package cli

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/boot"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/session"
)

// SECURITY: the profile file is editable by hand, so its source must never name a machine principal.
func TestBindLocal_RefusesMachineSources(t *testing.T) {
	setSelfhostedEnv(t)
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	srv, err := boot.BootServer(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	for _, src := range []session.Source{session.SourceSystem, session.SourceAPIKey, session.SourceToken, ""} {
		t.Run(string(src), func(t *testing.T) {
			ctx, err := bindLocal(context.Background(), srv, Principal{UserID: uuid.New(), OrgID: uuid.New(), Source: string(src)})
			if !IsProfileSourceError(err) {
				t.Fatalf("source %q: err = %v, want a ProfileSourceError", src, err)
			}
			if ctx != nil && len(session.PrincipalFrom(ctx).Held) > 0 {
				t.Fatalf("source %q: a refused profile holds %v", src, session.PrincipalFrom(ctx).Held)
			}
		})
	}
}
