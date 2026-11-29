package boot_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/user"
)

func TestShell_LastProjectOutOfReachOnSQLiteFallsBack(t *testing.T) {
	srv, _ := newScopeProbeServer(t, config.ModeCloud)
	ctx := context.Background()
	newUser := func(email string) *user.User {
		u, err := srv.Users.Create(ctx, user.CreateRequest{Email: email, Name: "N", Source: user.SourceOIDC})
		require.NoError(t, err)
		return u
	}
	me, stranger := newUser("me@example.com"), newUser("stranger@example.com")
	mine, err := srv.Orgs.Create(ctx, org.CreateRequest{Slug: "mine", Name: "Mine", OwnerID: me.ID})
	require.NoError(t, err)
	theirs, err := srv.Orgs.Create(ctx, org.CreateRequest{Slug: "theirs", Name: "Theirs", OwnerID: stranger.ID})
	require.NoError(t, err)
	live, err := srv.Projects.Create(authz.AsSystem(tenant.Into(ctx, tenant.Context{OrgID: mine.ID, UserID: me.ID})), mine.ID, "live", "Live")
	require.NoError(t, err)
	foreign, err := srv.Projects.Create(authz.AsSystem(tenant.Into(ctx, tenant.Context{OrgID: theirs.ID, UserID: stranger.ID})), theirs.ID, "foreign", "Foreign")
	require.NoError(t, err)
	require.NoError(t, srv.Users.SetLastProject(ctx, me.ID, foreign.ID))
	stored, err := srv.Users.ByID(ctx, me.ID)
	require.NoError(t, err)
	require.Equal(t, foreign.ID, stored.LastProjectID)

	root := func(p session.Principal) string {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(probeCookie(t, srv, p))
		rec := httptest.NewRecorder()
		srv.Web.ServeHTTP(rec, req)
		require.Equal(t, http.StatusSeeOther, rec.Code)
		return rec.Header().Get("Location")
	}
	require.Equal(t, "/orgs/"+mine.Slug, root(session.Principal{UserID: me.ID, ActiveOrgID: mine.ID, LastProjectID: stored.LastProjectID}), "a project in an org the caller is not in never names the landing")
	require.Equal(t, "/orgs/"+mine.Slug+"/projects/"+live.Slug+"/overview", root(session.Principal{UserID: me.ID, ActiveOrgID: mine.ID, LastProjectID: live.ID}))
}
