package handlers_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/web/handlers"
)

const (
	settingsPath  = "/orgs/acme/projects/alpha/settings"
	projectRename = `action="/orgs/acme/projects/alpha/rename"`
	orgRename     = `action="/orgs/acme/rename"`
)

func alphaID(t *testing.T, x *roleFixture) string {
	t.Helper()
	ids, err := x.known.ProjectIDs(context.Background(), x.org.ID)
	require.NoError(t, err)
	require.Len(t, ids, 1)
	return ids[0].String()
}

func TestProjectSettings_MemberSeesReadOnly(t *testing.T) {
	t.Parallel()
	x := newRoleFixture(t)
	rec := x.do(t, x.member, http.MethodGet, settingsPath, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Alpha")
	assert.Contains(t, body, alphaID(t, x), "the project UUID is shown")
	assert.NotContains(t, body, projectRename, "a member gets no rename form")
}

func TestProjectSettings_ManagerSeesRenameForm(t *testing.T) {
	t.Parallel()
	x := newRoleFixture(t)
	rec := x.do(t, x.admin, http.MethodGet, settingsPath, nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), projectRename)
}

func TestProjectSettings_OutsiderGetsNotFound(t *testing.T) {
	t.Parallel()
	x := newRoleFixture(t)
	rec := x.do(t, uuid.New(), http.MethodGet, settingsPath, nil)
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestProjectRename_RedirectsToSettingsWithSavedToast(t *testing.T) {
	t.Parallel()
	x := newRoleFixture(t)
	rec := x.do(t, x.admin, http.MethodPost, "/orgs/acme/projects/alpha/rename", url.Values{"name": {"Renamed"}})
	require.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, settingsPath+"?saved=name", rec.Header().Get("Location"))

	rec = x.do(t, x.admin, http.MethodGet, settingsPath+"?saved=name", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "project_settings.name_saved")
	assert.Contains(t, rec.Body.String(), "Renamed")
	assert.NotContains(t, x.do(t, x.admin, http.MethodGet, settingsPath, nil).Body.String(), "project_settings.name_saved")
}

func TestProjectRename_InvalidNameRerendersSettings(t *testing.T) {
	t.Parallel()
	x := newRoleFixture(t)
	rec := x.do(t, x.admin, http.MethodPost, "/orgs/acme/projects/alpha/rename", url.Values{"name": {"  "}})
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "project_settings.name_error")
	assert.Contains(t, rec.Body.String(), `aria-invalid="true"`)
	assert.Contains(t, rec.Body.String(), projectRename)
}

func TestOrgRename_RedirectsToOrgPageWithSavedToast(t *testing.T) {
	t.Parallel()
	x := newRoleFixture(t)
	handlers.NewHomeHandler(x.Deps, x.Orgs, x.Projects).Register(x.mux)
	rec := x.do(t, x.admin, http.MethodPost, "/orgs/acme/rename", url.Values{"name": {"Acme Two"}})
	require.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/orgs/acme?saved=name", rec.Header().Get("Location"))

	rec = x.do(t, x.admin, http.MethodGet, "/orgs/acme?saved=name", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "org.name_saved")
	assert.Contains(t, rec.Body.String(), "Acme Two")
}

func TestOrgPage_RenameFormForManagersOnly(t *testing.T) {
	t.Parallel()
	x := newRoleFixture(t)
	handlers.NewHomeHandler(x.Deps, x.Orgs, x.Projects).Register(x.mux)
	admin := x.do(t, x.admin, http.MethodGet, "/orgs/acme", nil)
	require.Equal(t, http.StatusOK, admin.Code)
	assert.Contains(t, admin.Body.String(), orgRename)
	member := x.do(t, x.member, http.MethodGet, "/orgs/acme", nil)
	require.Equal(t, http.StatusOK, member.Code)
	assert.NotContains(t, member.Body.String(), orgRename)
}

func TestOrgRemoveMember_ReturnsToMembersWithoutRenameToast(t *testing.T) {
	t.Parallel()
	x := newRoleFixture(t)
	rec := x.do(t, x.owner, http.MethodPost, "/orgs/acme/members/"+x.member.String()+"/remove", url.Values{})
	require.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/orgs/acme/members", rec.Header().Get("Location"))
}

func TestOrgRename_InvalidNameRerendersDashboard(t *testing.T) {
	t.Parallel()
	x := newRoleFixture(t)
	long := strings.Repeat("x", 201)
	rec := x.do(t, x.admin, http.MethodPost, "/orgs/acme/rename", url.Values{"name": {long}})
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, orgRename)
	assert.Contains(t, body, `value="`+long+`"`)
	assert.Contains(t, body, `aria-invalid="true"`)
	assert.Contains(t, body, "project_settings.name_error")
}
