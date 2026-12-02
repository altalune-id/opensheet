package handlers

import (
	"net/http"
	"strings"

	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/project"
	"altalune.id/opensheet/internal/web"
	"altalune.id/opensheet/internal/web/templates"
	slugs "altalune.id/opensheet/slug"
)

// ProjectHandler owns the /projects routes.
type ProjectHandler struct{ Deps }

// NewProjectHandler wires the handler.
func NewProjectHandler(d Deps, projects *project.Service) *ProjectHandler {
	d.Projects = projects
	return &ProjectHandler{Deps: d}
}

// GetList renders /orgs/{org}/projects.
func (h *ProjectHandler) GetList(w http.ResponseWriter, r *http.Request) {
	sc, ok := h.RequireOrg(w, r)
	if !ok {
		return
	}
	o, r := sc.org, sc.req
	items, err := h.Projects.List(r.Context(), o.ID)
	if err != nil {
		h.LogErr("web project: list", err)
		h.ErrorPage(w, r, http.StatusInternalServerError, "List failed", "Could not load projects.", err)
		return
	}
	canCreate := holds(r, authz.ProjectsWrite)
	var blocked string
	if canCreate {
		blocked, _ = h.limitBlocked(r, h.Projects.CreateAllowed(r.Context(), o.ID), "web project: create allowed")
	}
	Render(w, r, templates.ProjectsLayout(
		h.LayoutForOrg(r, "Projects", o.Slug, "projects"),
		templates.ProjectsView{OrgSlug: o.Slug, Projects: projectSummaries(items), CanCreate: canCreate, CreateBlocked: blocked},
	))
}

// GetNew renders /orgs/{org}/projects/new.
func (h *ProjectHandler) GetNew(w http.ResponseWriter, r *http.Request) {
	sc, ok := h.RequireOrg(w, r)
	if !ok {
		return
	}
	o, r := sc.org, sc.req
	if !holds(r, authz.ProjectsWrite) {
		h.refuseRole(w, r, "projects.create_managers_only")
		return
	}
	v := templates.ProjectNewView{OrgSlug: o.Slug, Slug: slugs.Generate()}
	v.Error, v.ErrorCode = h.limitBlocked(r, h.Projects.CreateAllowed(r.Context(), o.ID), "web project: create allowed")
	v.Blocked = v.Error != ""
	Render(w, r, templates.ProjectNewLayout(h.LayoutForOrg(r, "Create project", o.Slug, "projects"), v))
}

// PostCreate handles POST /orgs/{org}/projects.
func (h *ProjectHandler) PostCreate(w http.ResponseWriter, r *http.Request) {
	sc, ok := h.RequireOrg(w, r)
	if !ok {
		return
	}
	p, sid, o, r := sc.principal, sc.sid, sc.org, sc.req
	if !holds(r, authz.ProjectsWrite) {
		h.refuseRole(w, r, "projects.create_managers_only")
		return
	}
	if err := r.ParseForm(); err != nil {
		h.ErrorPage(w, r, http.StatusBadRequest, "Bad request", "Could not parse form body.")
		return
	}
	slug := strings.TrimSpace(r.PostForm.Get("slug"))
	name := strings.TrimSpace(r.PostForm.Get("name"))
	created, err := h.Projects.Create(r.Context(), o.ID, slug, name)
	if err != nil {
		h.LogErr("web project: create", err)
		if authz.IsDeniedError(err) {
			h.refuseRole(w, r, "projects.create_managers_only", err)
			return
		}
		msg, status := err.Error(), http.StatusOK
		if project.IsAlreadyExistsError(err) {
			msg = "Slug is already taken."
		}
		if limitMsg, ok := h.limitMessage(r.Context(), err); ok {
			msg, status = limitMsg, http.StatusUnprocessableEntity
		}
		if slug == "" {
			slug = slugs.Generate()
		}
		RenderStatus(w, r, status, templates.ProjectNewLayout(
			h.LayoutForOrg(r, "Create project", o.Slug, "projects"),
			templates.ProjectNewView{OrgSlug: o.Slug, Slug: slug, Name: name, Error: msg, ErrorCode: ErrorRef(err), Blocked: status == http.StatusUnprocessableEntity},
		))
		return
	}
	updated := p
	updated.ActiveOrgID = o.ID
	updated.ActiveProjectID = created.ID
	if err := h.UpdateSession(r, sid, updated); err != nil {
		h.LogErr("web project: update session", err)
	}
	http.Redirect(w, r, web.Path(h.Cfg.HTTP.BasePath, projectPath(o.Slug, created.Slug, "/overview")), http.StatusSeeOther) //nolint:gosec // G710: both slugs are validated by their own slug patterns
}

// PostRename handles POST /orgs/{org}/projects/{project}/rename.
func (h *ProjectHandler) PostRename(w http.ResponseWriter, r *http.Request) {
	sc, ok := h.RequireProject(w, r)
	if !ok {
		return
	}
	o, proj, r := sc.org, sc.project, sc.req
	if !holds(r, authz.ProjectsWrite) {
		h.refuseRole(w, r, "projects.rename_managers_only")
		return
	}
	if err := r.ParseForm(); err != nil {
		h.ErrorPage(w, r, http.StatusBadRequest, "Bad request", "Could not parse form body.")
		return
	}
	name := strings.TrimSpace(r.PostForm.Get("name"))
	if _, err := h.Projects.Rename(r.Context(), proj.ID, name); err != nil {
		h.LogErr("web project: rename", err)
		if authz.IsDeniedError(err) {
			h.refuseRole(w, r, "projects.rename_managers_only", err)
			return
		}
		if project.IsSystemProtectedError(err) {
			h.ErrorPage(w, r, http.StatusConflict, "Rename not allowed", "This project is system-protected.", err)
			return
		}
		if project.IsInvalidNameError(err) {
			RenderStatus(w, r, http.StatusUnprocessableEntity, templates.ProjectSettingsLayout(h.settingsLayout(sc), templates.ProjectSettingsView{System: proj.System, Name: name, NameInvalid: true}))
			return
		}
		h.ErrorPage(w, r, http.StatusBadRequest, "Rename failed", err.Error())
		return
	}
	http.Redirect(w, r, web.Path(h.Cfg.HTTP.BasePath, projectPath(o.Slug, proj.Slug, "/settings?saved=name")), http.StatusSeeOther)
}

//i18n:use project_settings.name_saved

// GetSettings renders /orgs/{org}/projects/{project}/settings; members without projects:write see it read-only.
func (h *ProjectHandler) GetSettings(w http.ResponseWriter, r *http.Request) {
	sc, ok := h.RequireProject(w, r)
	if !ok {
		return
	}
	l := h.settingsLayout(sc)
	if sc.req.URL.Query().Get("saved") == "name" {
		l.Flash = &web.FlashMessage{Kind: web.FlashOK, Message: l.Tr("project_settings.name_saved")}
	}
	Render(w, sc.req, templates.ProjectSettingsLayout(l, templates.ProjectSettingsView{System: sc.project.System}))
}

func (h *ProjectHandler) settingsLayout(sc ProjectScope) web.LayoutData {
	return h.LayoutForProject(sc.req, "Settings", sc.org.Slug, sc.project, "project_settings")
}

func projectPath(orgSlug, projectSlug, suffix string) string {
	return "/orgs/" + orgSlug + "/projects/" + projectSlug + suffix
}

func projectSummaries(items []*project.Project) []templates.ProjectSummary {
	out := make([]templates.ProjectSummary, 0, len(items))
	for _, p := range items {
		out = append(out, templates.ProjectSummary{ID: p.ID.String(), Slug: p.Slug, Name: p.Name, System: p.System})
	}
	return out
}

// Register wires the project routes onto mux.
func (h *ProjectHandler) Register(mux web.Mux) {
	mux.HandleFunc("GET /orgs/{org}/projects", h.GetList)
	mux.HandleFunc("GET /orgs/{org}/projects/new", h.GetNew)
	mux.HandleFunc("POST /orgs/{org}/projects", h.PostCreate)
	mux.HandleFunc("GET /orgs/{org}/projects/{project}/settings", h.GetSettings)
	mux.HandleFunc("POST /orgs/{org}/projects/{project}/rename", h.PostRename)
}
