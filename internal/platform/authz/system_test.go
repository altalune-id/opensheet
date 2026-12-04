package authz_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/testutil/fakes"
)

func TestSystem_HeldIsNonConsole(t *testing.T) {
	orgID, otherOrg := uuid.New(), uuid.New()
	src := fakes.NewRoles()
	p := session.System(orgID, uuid.Nil, authn.MintableScopes())

	ctx := bindIn(t, src, orgID, p)
	bound := session.PrincipalFrom(ctx)
	assert.Equal(t, session.Grant{OrgID: orgID, All: true}, bound.Member)
	assert.Equal(t, orgID, bound.ActiveOrgID)
	for _, d := range authz.Catalogue() {
		err := authz.Can(ctx, d.Permission)
		if d.Holder == authz.HolderConsole {
			require.Error(t, err, "the system principal must not hold console permission %s", d.Permission)
			continue
		}
		if authn.Mintable(d.Scope) {
			require.NoError(t, err, d.Permission)
		}
	}
	require.Error(t, authz.Can(ctx, authz.ProjectsWrite), "projects:write is a console permission")
	require.NoError(t, authz.CanOrgWide(ctx, authz.SheetsRead))

	_, err := authz.NewResolver(src).Bind(context.Background(), p, tenant.Context{OrgID: otherOrg})
	assert.True(t, authn.IsUnauthorizedError(err), "want *authn.UnauthorizedError, got %T: %v", err, err)
	assert.Zero(t, src.Calls(), "the system principal resolves no role")
}

func TestMachine_IncludesSystem(t *testing.T) {
	orgID := uuid.New()
	ctx := bindIn(t, fakes.NewRoles(), orgID, session.System(orgID, uuid.Nil, []string{authn.ScopeSheetsRead}))

	d, ok := errors.AsType[*authz.DeniedError](authz.Can(ctx, authz.SheetsWrite))
	require.True(t, ok)
	assert.Equal(t, authz.SideScope, d.Side)
}
