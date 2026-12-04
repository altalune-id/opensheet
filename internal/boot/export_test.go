package boot

import (
	"context"
	"log/slog"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/session"
	rootmcp "altalune.id/opensheet/mcp"
)

// ResolveStateSecret exposes resolveStateSecret to the external tests.
func ResolveStateSecret(cfg *config.Config, log *slog.Logger) ([]byte, error) {
	return resolveStateSecret(cfg, log)
}

// RunMCPOn exposes runMCP to the external tests.
func RunMCPOn(ctx context.Context, srv *rootmcp.Server, t sdkmcp.Transport, p session.Principal) error {
	return runMCP(ctx, srv, t, p)
}

// StdioPrincipal exposes stdioPrincipal to the external tests.
func (s *Server) StdioPrincipal(ctx context.Context, orgSlug, projectSlug string) (session.Principal, error) {
	return s.stdioPrincipal(ctx, orgSlug, projectSlug)
}

// StdioServer exposes stdioServer to the external tests.
func (s *Server) StdioServer() (*rootmcp.Server, error) { return s.stdioServer() }
