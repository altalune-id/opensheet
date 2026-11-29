package templates

import (
	"regexp"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/web"
)

func settingsData(held ...authz.Permission) web.LayoutData {
	d := enData()
	p := &session.Principal{Email: "a@b.co"}
	for _, h := range held {
		p.Held = append(p.Held, string(h))
	}
	d.Principal = p
	d.ActiveOrg = &web.ActiveOrg{ID: "o", Slug: "acme", Name: "Acme"}
	d.ActiveProject = &web.ActiveProject{ID: "11111111-2222-3333-4444-555555555555", Slug: "alpha", Name: "Alpha"}
	return d
}

var projectRenameForm = regexp.MustCompile(`<form method="post" action="/orgs/acme/projects/alpha/rename"`)

func TestProjectSettings_RenameFormPostsToRename(t *testing.T) {
	body := render(t, ProjectSettingsPage(settingsData(authz.ProjectsWrite), ProjectSettingsView{}))
	assert.Regexp(t, projectRenameForm, body)
	assert.Contains(t, body, `name="name"`)
	assert.Contains(t, body, `value="Alpha"`)
	for _, id := range []string{"acme", "alpha", "11111111-2222-3333-4444-555555555555"} {
		assert.Contains(t, body, `data-copy="`+id+`"`, "identifier %s needs a copy control", id)
	}
}

func TestProjectSettings_MemberSeesReadOnly(t *testing.T) {
	body := render(t, ProjectSettingsPage(settingsData(), ProjectSettingsView{}))
	assert.NotRegexp(t, projectRenameForm, body)
	assert.Contains(t, body, "Only organization owners and admins can rename this project.")
	assert.Contains(t, body, `data-copy="alpha"`, "members still see the identifiers")

	system := render(t, ProjectSettingsPage(settingsData(authz.ProjectsWrite), ProjectSettingsView{System: true}))
	assert.NotRegexp(t, projectRenameForm, system, "a system project cannot be renamed")
}

var orgRenameForm = regexp.MustCompile(`<form method="post" action="/orgs/acme/rename"`)

func TestOrgPage_RenameFormForManagersOnly(t *testing.T) {
	manager := render(t, DashboardPage(settingsData(authz.MembersWrite), DashboardView{OrgSlug: "acme", OrgName: "Acme"}))
	assert.Regexp(t, orgRenameForm, manager)
	assert.Contains(t, manager, `value="Acme"`)

	member := render(t, DashboardPage(settingsData(authz.ProjectsWrite), DashboardView{OrgSlug: "acme", OrgName: "Acme"}))
	assert.NotRegexp(t, orgRenameForm, member)
}

func TestNav_ProjectSettingsEntry(t *testing.T) {
	groups := projectNav()
	last := groups[len(groups)-1]
	keys := make([]string, 0, len(last.Items))
	for _, it := range last.Items {
		keys = append(keys, it.Key)
	}
	assert.True(t, slices.Contains(keys, "project_settings"), "last project nav group = %v, want project_settings", keys)
	for _, it := range last.Items {
		if it.Key == "project_settings" {
			assert.Equal(t, "/settings", it.Path)
			assert.False(t, last.Collapsed, "settings must not hide in a collapsed group")
		}
	}
}

func TestProjectSettings_InvalidNameKeepsInputAndShowsError(t *testing.T) {
	body := render(t, ProjectSettingsPage(settingsData(authz.ProjectsWrite), ProjectSettingsView{Name: "x", NameInvalid: true}))
	assert.Regexp(t, projectRenameForm, body)
	assert.Contains(t, body, `value="x"`, "the submitted value stays in the field")
	assert.Contains(t, body, `aria-invalid="true"`)
	assert.Contains(t, body, `role="alert"`)
}

func TestOrgPage_InvalidNameKeepsInputAndShowsError(t *testing.T) {
	body := render(t, DashboardPage(settingsData(authz.MembersWrite), DashboardView{OrgSlug: "acme", OrgName: "Acme", RenameValue: "x", RenameInvalid: true}))
	assert.Regexp(t, orgRenameForm, body)
	assert.Contains(t, body, `value="x"`, "the submitted value stays in the field")
	assert.Contains(t, body, `aria-invalid="true"`)
	assert.Contains(t, body, "Enter a name of 1 to 200 characters.")
}
