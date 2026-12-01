package handlers

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/capabilities"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/project"
	"altalune.id/opensheet/internal/testutil/fakes"
)

func TestShell_LastProjectOutsideReachIgnored(t *testing.T) {
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	unexpected := func(_ context.Context, msg string, cause error, _ ...any) *apperror.AppError {
		return apperror.New("x", msg, 0).WithCause(cause)
	}
	root := httptest.NewRequest(http.MethodGet, "/", nil)
	orgStore, projStore := fakes.NewOrg(), fakes.NewProject()
	orgs := org.NewService(orgStore, capabilities.Capabilities{}, log, unexpected, fakes.UnitOfWork)
	projects := project.NewService(projStore, log, unexpected, fakes.UnitOfWork)

	owner, member := uuid.New(), uuid.New()
	acme, err := org.NewOrg("acme", "Acme", owner)
	require.NoError(t, err)
	require.NoError(t, orgStore.Save(ctx, acme))
	other, err := org.NewOrg("other", "Other", owner)
	require.NoError(t, err)
	require.NoError(t, orgStore.Save(ctx, other))
	m, err := org.NewMembership(acme.ID, member, org.RoleMember)
	require.NoError(t, err)
	require.NoError(t, orgStore.SaveMembership(ctx, m))

	newProject := func(o *org.Org, slug string) *project.Project {
		pr, err := project.New(o.ID, slug, slug)
		require.NoError(t, err)
		require.NoError(t, projStore.Save(ctx, pr))
		return pr
	}
	granted := newProject(acme, "granted")
	outside := newProject(acme, "outside")
	foreign := newProject(other, "foreign")
	require.NoError(t, orgStore.SetProjectGrant(tenant.WithOrg(ctx, acme.ID), acme.ID, member, org.ProjectGrant{ProjectIDs: []uuid.UUID{granted.ID}}))

	d := Deps{Authz: authz.NewResolver(fakes.OrgRoles{Orgs: orgs}), Orgs: orgs, Projects: projects}
	h := &AuthHandler{Deps: d, Orgs: orgs, Projects: projects}
	home := &HomeHandler{Deps: d}
	list, err := orgs.List(ctx, member)
	require.NoError(t, err)

	for name, last := range map[string]uuid.UUID{"another org": foreign.ID, "outside the grant": outside.ID, "deleted": uuid.New()} {
		p := session.Principal{UserID: member, Source: session.SourceOIDC, LastProjectID: last}
		_, pr := d.lastProject(ctx, p, list)
		require.Nil(t, pr, name)
		got := h.resolveActiveTenant(ctx, p)
		require.Equal(t, granted.ID, got.ActiveProjectID, "%s: sign-in falls back to the first reachable project", name)
		require.Equal(t, "/orgs/acme", home.landingPath(root, p), name)
	}

	p := session.Principal{UserID: member, Source: session.SourceOIDC, LastProjectID: granted.ID}
	o, pr := d.lastProject(ctx, p, list)
	require.NotNil(t, pr)
	require.Equal(t, acme.ID, o.ID)
	require.Equal(t, granted.ID, h.resolveActiveTenant(ctx, p).ActiveProjectID)
	require.Equal(t, "/orgs/acme/projects/granted/overview", home.landingPath(root, p))
}
