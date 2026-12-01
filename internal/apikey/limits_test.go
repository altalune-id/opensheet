package apikey_test

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/apikey"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/testutil/fakes"
)

func limitedPersonalFixture(t *testing.T, lim *fakes.Limits) *personalFixture {
	t.Helper()
	f := newPersonalFixture(t)
	members := fakes.NewMembers()
	members.SeatMember(f.orgID, f.alice)
	members.SeatMember(f.orgID, f.bob)
	members.SeatManager(f.orgID, f.admin)
	projects := fakes.NewOrgProjects()
	projects.Add(f.orgID, f.a)
	projects.Add(f.orgID, f.b)
	f.svc = apikey.NewService(f.store, apikey.Scheme{}, members, projects, slog.New(slog.NewTextHandler(io.Discard, nil)), failingUnexpected(t),
		apikey.WithLimits(limits.NewService(lim, config.ModeCloud), fakes.UnitOfWork))
	return f
}

func TestMint_OrgAPIKeysCountOrgAndPersonalKeys(t *testing.T) {
	lim := fakes.NewLimits()
	f := limitedPersonalFixture(t, lim)
	orgSub := limits.Subject{Kind: limits.SubjectOrg, ID: f.orgID}
	require.NoError(t, lim.SetOverride(t.Context(), orgSub, limits.OrgAPIKeys, 2, uuid.Nil))
	grant := apikey.ProjectGrant{All: true}
	scopes := []string{authn.ScopeSheetsRead}

	alices, _, err := f.svc.MintPersonal(f.ctx(t, f.alice), "laptop", scopes, grant, in(time.Hour))
	require.NoError(t, err)
	_, _, err = f.svc.MintOrg(f.ctx(t, f.admin), "ci", scopes, grant, in(time.Hour))
	require.NoError(t, err)

	_, _, err = f.svc.MintPersonal(f.ctx(t, f.bob), "laptop", scopes, grant, in(time.Hour))
	assert.True(t, limits.IsReachedError(err), "a personal key counts against org.api_keys, got %v", err)
	_, _, err = f.svc.MintOrg(f.ctx(t, f.admin), "ci-2", scopes, grant, in(time.Hour))
	assert.True(t, limits.IsReachedError(err), "an org key counts against org.api_keys, got %v", err)
	assert.Equal(t, []limits.Subject{orgSub}, lim.Locked[len(lim.Locked)-1])

	require.NoError(t, f.svc.Revoke(f.ctx(t, f.alice), alices.ID))
	_, _, err = f.svc.MintPersonal(f.ctx(t, f.bob), "laptop", scopes, grant, in(time.Hour))
	require.NoError(t, err, "a revoked key frees its place")
}

func TestMint_ProjectAPIKeysLimit(t *testing.T) {
	lim := fakes.NewLimits()
	f := limitedPersonalFixture(t, lim)
	projSub := limits.Subject{Kind: limits.SubjectProject, ID: f.a}
	require.NoError(t, lim.SetOverride(t.Context(), projSub, limits.ProjectAPIKeys, 1, uuid.Nil))
	ctx := fakes.BindRole(t.Context(), tenant.Context{OrgID: f.orgID, ProjectID: f.a, UserID: f.admin}, "admin")

	_, _, err := f.svc.Mint(ctx, "one", []string{authn.ScopeSheetsRead}, nil, in(time.Hour))
	require.NoError(t, err)
	_, _, err = f.svc.Mint(ctx, "two", []string{authn.ScopeSheetsRead}, nil, in(time.Hour))
	assert.True(t, limits.IsReachedError(err), "got %v", err)
	assert.Equal(t, []limits.Subject{projSub}, lim.Locked[len(lim.Locked)-1])

	other := fakes.BindRole(t.Context(), tenant.Context{OrgID: f.orgID, ProjectID: f.b, UserID: f.admin}, "admin")
	_, _, err = f.svc.Mint(other, "one", []string{authn.ScopeSheetsRead}, nil, in(time.Hour))
	require.NoError(t, err, "the limit is per project")
}
