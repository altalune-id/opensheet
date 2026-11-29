package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/web/handlers"
)

func TestRemember_StoresTheLastProjectOnce(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)

	r := f.authedRequest(t, http.MethodGet, f.path("/overview"), "", f.Principal)
	rec := httptest.NewRecorder()
	f.overviewMux().ServeHTTP(rec, r)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 1, f.UserStore.SetLastProjectCalls(), "opening a project stores it as the last project")
	sp, _, ok := f.Deps.LoadSession(r)
	require.True(t, ok)
	assert.Equal(t, f.Project.ID, sp.LastProjectID, "the session carries the hint at once")

	again := f.Principal
	again.ActiveOrgID, again.ActiveProjectID, again.LastProjectID = f.Project.OrgID, f.Project.ID, f.Project.ID
	rec = httptest.NewRecorder()
	f.overviewMux().ServeHTTP(rec, f.authedRequest(t, http.MethodGet, f.path("/overview"), "", again))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 1, f.UserStore.SetLastProjectCalls(), "reopening the same project writes nothing")
}

func TestRoot_StaleLastProjectLandsOnTheOrg(t *testing.T) {
	t.Parallel()
	x := newRoleFixture(t)
	mux := http.NewServeMux()
	handlers.NewHomeHandler(x.Deps, x.Orgs, x.Projects).Register(mux)
	for name, last := range map[string]uuid.UUID{"deleted project": uuid.New(), "no hint": uuid.Nil} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, x.authedRequest(t, http.MethodGet, "/", "", session.Principal{UserID: x.member, ActiveOrgID: x.org.ID, LastProjectID: last}))
		require.Equal(t, http.StatusSeeOther, rec.Code, name)
		assert.Equal(t, "/orgs/acme", rec.Header().Get("Location"), name)
	}
}
