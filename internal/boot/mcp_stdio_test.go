package boot_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/boot"
	mcpinternal "altalune.id/opensheet/internal/mcp"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/project"
	"altalune.id/opensheet/internal/user"
	"altalune.id/opensheet/mailer"
	rootmcp "altalune.id/opensheet/mcp"
)

func connectStdio(t *testing.T, srv *rootmcp.Server, p session.Principal) *sdkmcp.ClientSession {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	clientT, serverT := sdkmcp.NewInMemoryTransports()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = boot.RunMCPOn(ctx, srv, serverT, p)
	}()
	cs, err := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "t", Version: "v0"}, nil).Connect(ctx, clientT, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = cs.Close()
		cancel()
		<-done
	})
	return cs
}

func TestRunMCP_ActsAsPinnedSystem(t *testing.T) {
	seen := make(chan session.Principal, 1)
	reg := rootmcp.NewRegistry()
	reg.Register(rootmcp.ToolSpec{Name: "probe", Scope: authn.ScopeSheetsRead, Handler: func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		seen <- session.PrincipalFrom(ctx)
		return json.RawMessage(`{}`), nil
	}}, nil)
	srv := rootmcp.NewServer(rootmcp.WithRegistry(reg), rootmcp.WithScopes(mcpinternal.ScopesFromContext))
	orgID := uuid.New()

	cs := connectStdio(t, srv, session.System(orgID, uuid.Nil, authn.MintableScopes()))
	res, err := cs.CallTool(t.Context(), &sdkmcp.CallToolParams{Name: "probe"})
	require.NoError(t, err)
	require.False(t, res.IsError, "%+v", res.Content)
	got := <-seen
	assert.Equal(t, session.SourceSystem, got.Source)
	assert.Equal(t, orgID, got.ActiveOrgID)
	assert.Equal(t, uuid.Nil, got.UserID)
}

type stdioOrg struct {
	slug     string
	projects []string
}

func bootStdio(t *testing.T, mode config.Mode, orgs ...stdioOrg) (*boot.Server, map[string]uuid.UUID) {
	t.Helper()
	cfg := newSmokeCfg(t)
	cfg.Mode = mode
	srv, err := boot.BootServer(t.Context(), cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = srv.Close() })

	ids := map[string]uuid.UUID{}
	for _, o := range orgs {
		owner, err := srv.Users.Create(t.Context(), user.CreateRequest{Email: o.slug + "@example.com", Name: o.slug, Source: user.SourceGenesis})
		require.NoError(t, err)
		var created *org.Org
		if mode == config.ModeSelfhosted {
			created, err = srv.Orgs.BootstrapSingleton(t.Context(), o.slug, o.slug, owner.ID)
		} else {
			created, err = srv.Orgs.Create(t.Context(), org.CreateRequest{Slug: o.slug, Name: o.slug, OwnerID: owner.ID})
		}
		require.NoError(t, err)
		ids[o.slug] = created.ID
		orgCtx := bindAs(t, srv, tenant.Context{OrgID: created.ID, UserID: owner.ID})
		existing, err := srv.Projects.List(orgCtx, created.ID)
		require.NoError(t, err)
		for _, p := range existing {
			ids[p.Slug] = p.ID
		}
		for _, slug := range o.projects {
			p, err := srv.Projects.Create(orgCtx, created.ID, slug, slug)
			require.NoError(t, err)
			ids[slug] = p.ID
		}
	}
	return srv, ids
}

func TestStdioPrincipal_Resolution(t *testing.T) {
	empty, _ := bootStdio(t, config.ModeSelfhosted)
	_, err := empty.StdioPrincipal(t.Context(), "", "")
	assert.True(t, boot.IsStdioNoOrgError(err), "no org: got %T: %v", err, err)

	one, oneIDs := bootStdio(t, config.ModeSelfhosted, stdioOrg{slug: "solo"})
	two, twoIDs := bootStdio(t, config.ModeCloud, stdioOrg{slug: "beta", projects: []string{"only"}}, stdioOrg{slug: "alpha", projects: []string{"p1", "p2"}})

	t.Run("one org is picked without --org", func(t *testing.T) {
		p, err := one.StdioPrincipal(t.Context(), "", "")
		require.NoError(t, err)
		assert.Equal(t, oneIDs["solo"], p.ActiveOrgID)
		assert.Equal(t, session.SourceSystem, p.Source)
		assert.ElementsMatch(t, authn.MintableScopes(), p.Scopes)
	})
	t.Run("several orgs need --org", func(t *testing.T) {
		_, err := two.StdioPrincipal(t.Context(), "", "")
		choice, ok := errors.AsType[*boot.StdioOrgChoiceError](err)
		require.True(t, ok, "got %T: %v", err, err)
		assert.True(t, boot.IsStdioOrgChoiceError(err))
		assert.Equal(t, []string{"alpha", "beta"}, choice.Slugs)
	})
	t.Run("known --org", func(t *testing.T) {
		p, err := two.StdioPrincipal(t.Context(), "beta", "")
		require.NoError(t, err)
		assert.Equal(t, twoIDs["beta"], p.ActiveOrgID)
	})
	t.Run("unknown --org", func(t *testing.T) {
		_, err := two.StdioPrincipal(t.Context(), "nope", "")
		assert.True(t, org.IsNotFoundError(err), "got %T: %v", err, err)
	})
	t.Run("known --project", func(t *testing.T) {
		p, err := two.StdioPrincipal(t.Context(), "alpha", "p2")
		require.NoError(t, err)
		assert.Equal(t, twoIDs["p2"], p.ActiveProjectID)
	})
	t.Run("unknown --project", func(t *testing.T) {
		_, err := two.StdioPrincipal(t.Context(), "alpha", "nope")
		assert.True(t, project.IsNotFoundError(err), "got %T: %v", err, err)
	})
	t.Run("a project of another org is unknown", func(t *testing.T) {
		_, err := two.StdioPrincipal(t.Context(), "alpha", "only")
		assert.True(t, project.IsNotFoundError(err), "got %T: %v", err, err)
	})
	t.Run("empty --project pins the only project", func(t *testing.T) {
		p, err := two.StdioPrincipal(t.Context(), "beta", "")
		require.NoError(t, err)
		assert.Equal(t, twoIDs["only"], p.ActiveProjectID)
	})
	t.Run("empty --project with several projects pins none", func(t *testing.T) {
		p, err := two.StdioPrincipal(t.Context(), "alpha", "")
		require.NoError(t, err)
		assert.Equal(t, uuid.Nil, p.ActiveProjectID)
	})
}

func TestStdioRegistry_Allowlist(t *testing.T) {
	srv, _ := bootStdio(t, config.ModeSelfhosted)
	stdio, err := srv.StdioServer()
	require.NoError(t, err)
	assert.Equal(t, []string{"member_list", "project_list"}, stdio.Registry().Names())
}

func TestStdio_ProjectListWorks(t *testing.T) {
	srv, ids := bootStdio(t, config.ModeSelfhosted, stdioOrg{slug: "solo", projects: []string{"pinned"}})
	p, err := srv.StdioPrincipal(t.Context(), "solo", "pinned")
	require.NoError(t, err)
	stdio, err := srv.StdioServer()
	require.NoError(t, err)

	cs := connectStdio(t, stdio, p)
	res, err := cs.CallTool(t.Context(), &sdkmcp.CallToolParams{Name: mcpinternal.ToolProjectList, Arguments: map[string]any{}})
	require.NoError(t, err)
	require.False(t, res.IsError, "%+v", res.Content)
	raw, err := json.Marshal(res.StructuredContent)
	require.NoError(t, err)
	assert.Contains(t, string(raw), ids["pinned"].String(), "stdio project_list must return the pinned project; got %s", raw)
}

func TestStdioMailGoesToStderr(t *testing.T) {
	var buf bytes.Buffer
	srv, err := boot.BootServer(t.Context(), newSmokeCfg(t), boot.WithMailOutput(&buf))
	require.NoError(t, err)
	t.Cleanup(func() { _ = srv.Close() })

	require.NoError(t, srv.Platform.Mail.Send(t.Context(), mailer.Message{To: "a@example.com", Subject: "stdio-probe", TextBody: "x"}))
	assert.Contains(t, buf.String(), "stdio-probe")
}
