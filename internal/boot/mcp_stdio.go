package boot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc/codes"

	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
	rootmcp "altalune.id/opensheet/mcp"
)

// StdioNoOrgError reports `opensheet mcp` on a database with no org yet.
type StdioNoOrgError struct{}

func (*StdioNoOrgError) Error() string {
	return "mcp: no org yet: run `opensheet init` first"
}

// ToAppError maps the missing org to FailedPrecondition, as onboarding not yet done.
func (e *StdioNoOrgError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeOnboardingRequired, e.Error(), codes.FailedPrecondition)
}

// IsStdioNoOrgError reports whether err is a *StdioNoOrgError.
func IsStdioNoOrgError(err error) bool {
	_, ok := errors.AsType[*StdioNoOrgError](err)
	return ok
}

// StdioOrgChoiceError reports `opensheet mcp` with no --org while several orgs exist.
type StdioOrgChoiceError struct {
	Slugs []string
}

func (e *StdioOrgChoiceError) Error() string {
	return "mcp: several orgs exist; pass --org with one of: " + strings.Join(e.Slugs, ", ")
}

// ToAppError maps the missing --org to InvalidArgument.
func (e *StdioOrgChoiceError) ToAppError() *apperror.AppError {
	return apperror.New(apperror.CodeValidation, e.Error(), codes.InvalidArgument)
}

// IsStdioOrgChoiceError reports whether err is a *StdioOrgChoiceError.
func IsStdioOrgChoiceError(err error) bool {
	_, ok := errors.AsType[*StdioOrgChoiceError](err)
	return ok
}

// RunMCP serves the published MCP tools over stdio as the system principal, until ctx ends or the client disconnects.
func (s *Server) RunMCP(ctx context.Context, orgSlug, projectSlug string) error {
	p, err := s.stdioPrincipal(ctx, orgSlug, projectSlug)
	if err != nil {
		return err
	}
	srv, err := s.stdioServer()
	if err != nil {
		return err
	}
	s.Platform.Log.Info("mcp: stdio serving as system",
		slog.String("org", p.ActiveOrgID.String()),
		slog.String("project", p.ActiveProjectID.String()),
		slog.Int("tools", len(srv.Registry().Names())))
	return runMCP(ctx, srv, &sdkmcp.StdioTransport{}, p)
}

func (s *Server) stdioServer() (*rootmcp.Server, error) {
	return newMCPServer(s.Cfg, s.Platform.Log, s.API, nil)
}

// SECURITY: stdio is trusted as far as the DB config is, so it acts as the explicit system principal of one org, never as "no principal" and never as authz.AsSystem.
func runMCP(ctx context.Context, srv *rootmcp.Server, t sdkmcp.Transport, p session.Principal) error {
	return srv.SDK().Run(session.PrincipalInto(ctx, p), t)
}

func (s *Server) stdioPrincipal(ctx context.Context, orgSlug, projectSlug string) (session.Principal, error) {
	o, err := s.stdioOrg(ctx, orgSlug)
	if err != nil {
		return session.Principal{}, err
	}
	scopes := authn.MintableScopes()
	bound, err := s.Authz.Bind(ctx, session.System(o.ID, uuid.Nil, scopes), tenant.Context{OrgID: o.ID})
	if err != nil {
		return session.Principal{}, fmt.Errorf("mcp: bind org %s: %w", o.Slug, err)
	}
	if projectSlug != "" {
		p, err := s.Projects.BySlug(bound, o.ID, projectSlug)
		if err != nil {
			return session.Principal{}, err
		}
		return session.System(o.ID, p.ID, scopes), nil
	}
	projects, err := s.Projects.List(bound, o.ID)
	if err != nil {
		return session.Principal{}, err
	}
	if len(projects) == 1 {
		return session.System(o.ID, projects[0].ID, scopes), nil
	}
	return session.System(o.ID, uuid.Nil, scopes), nil
}

func (s *Server) stdioOrg(ctx context.Context, slug string) (*org.Org, error) {
	if slug != "" {
		return s.Orgs.BySlug(ctx, slug)
	}
	ids, err := tenant.NewOrgReader(s.Platform.Pool, s.Cfg.DB.Driver, s.Cfg.DB.Schema, s.Cfg.DB.TablePrefix).OrgIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("mcp: list orgs: %w", err)
	}
	orgs := make([]*org.Org, 0, len(ids))
	for _, id := range ids {
		o, err := s.Orgs.ByID(tenant.Into(ctx, tenant.Context{OrgID: id}), id)
		if err != nil {
			return nil, err
		}
		orgs = append(orgs, o)
	}
	switch len(orgs) {
	case 0:
		return nil, &StdioNoOrgError{}
	case 1:
		return orgs[0], nil
	}
	slugs := make([]string, 0, len(orgs))
	for _, o := range orgs {
		slugs = append(slugs, o.Slug)
	}
	slices.Sort(slugs)
	return nil, &StdioOrgChoiceError{Slugs: slugs}
}
