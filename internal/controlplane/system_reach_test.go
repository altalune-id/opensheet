package controlplane_test

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	orgv1 "altalune.id/opensheet/gen/go/org/v1"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/session"
)

// SECURITY: the fake stores filter by nothing, so only the pin sites keep the system principal in its org.
func TestSystem_CannotReachOtherOrg(t *testing.T) {
	member := uuid.New()
	f := newMultiOrgFixture(t, member, func(f *multiOrgFixture) session.Principal {
		return session.System(f.firstID, uuid.Nil, authn.MintableScopes())
	})

	require.NoError(t, f.listCredentials(f.firstProj.ID), "the system principal must reach its own org's project")
	require.Equal(t, map[string]string{"first-org-project": "first-org"}, f.listProjects(t),
		"the system principal lists its own org's projects only")

	members := connect.NewRequest(&orgv1.ListMembersRequest{Org: "foreign-org"})
	withBearer(members.Header())
	resp, err := f.h.memberClient().ListMembers(t.Context(), members)
	require.NoError(t, err, "a named org never moves the system principal out of its own")
	require.Len(t, resp.Msg.GetMembers(), 1)
	require.Equal(t, member.String(), resp.Msg.GetMembers()[0].GetUserId(), "members are listed from the pinned org")

	for name, proj := range map[string]uuid.UUID{"second org": f.secondProj.ID, "foreign org": f.foreignProj.ID} {
		err := f.listCredentials(proj)
		require.Error(t, err, name)
		require.Equal(t, connect.CodeNotFound, connectCode(err), "%s: a project of another org reads as absent", name)
	}
}
