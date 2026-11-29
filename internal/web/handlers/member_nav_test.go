package handlers_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/web"
)

func TestLayout_CanManageMembersFromTheBoundPrincipal(t *testing.T) {
	t.Parallel()
	x := newRoleFixture(t)
	layout := func(p session.Principal) web.LayoutData {
		r := x.authedRequest(t, http.MethodGet, "/orgs/acme", "", p)
		return x.Deps.LayoutForOrg(r, "T", "acme", "overview")
	}

	assert.True(t, layout(session.Principal{UserID: x.owner, ActiveOrgID: x.org.ID}).CanManageMembers)
	assert.True(t, layout(session.Principal{UserID: x.admin, ActiveOrgID: x.org.ID}).CanManageMembers)
	assert.False(t, layout(session.Principal{UserID: x.member, ActiveOrgID: x.org.ID}).CanManageMembers, "a member gets no Invites or Roles entry")

	forged := session.Principal{UserID: x.member, ActiveOrgID: x.org.ID, Held: []string{"members:write"}, HeldOrgID: x.org.ID, HeldRole: "admin"}
	assert.False(t, layout(forged).CanManageMembers, "a stale session Held set never grants the entry")
}
