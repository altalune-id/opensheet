package handlers

import (
	"net/http"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/project"
	"altalune.id/opensheet/internal/web"
	"altalune.id/opensheet/internal/web/templates"
)

// HomeHandler serves the root redirect and each org's dashboard.
type HomeHandler struct{ Deps }

// NewHomeHandler wires the handler.
func NewHomeHandler(d Deps, orgs *org.Service, projects *project.Service) *HomeHandler {
	d.Orgs = orgs
	d.Projects = projects
	return &HomeHandler{Deps: d}
}

// Register wires the root redirect and the per-org overview onto mux.
func (h *HomeHandler) Register(mux web.Mux) {
	mux.HandleFunc("GET /{$}", h.GetRoot)
	mux.HandleFunc("GET /orgs/{org}", h.GetOverview)
}

// GetRoot sends the bare root to the last project the caller can still reach, else the session's last-used org.
func (h *HomeHandler) GetRoot(w http.ResponseWriter, r *http.Request) {
	p, _, ok := h.LoadSession(r)
	if !ok || p.UserID == uuid.Nil {
		http.Redirect(w, r, web.Path(h.Cfg.HTTP.BasePath, "/login"), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, web.Path(h.Cfg.HTTP.BasePath, h.landingPath(r, p)), http.StatusSeeOther) //nolint:gosec // G710: the slug comes from the store and passed org.validateSlug on creation
}

func (h *HomeHandler) landingPath(r *http.Request, p session.Principal) string {
	if h.Orgs == nil {
		return "/orgs"
	}
	orgs, err := h.Orgs.List(r.Context(), p.UserID)
	if err != nil {
		h.LogErr("home: list orgs", err)
		return "/orgs"
	}
	if len(orgs) == 0 {
		return "/orgs/new"
	}
	if o, pr := h.lastProject(r.Context(), p, orgs); pr != nil {
		return projectPath(o.Slug, pr.Slug, "/overview")
	}
	for _, o := range orgs {
		if o.ID == p.ActiveOrgID {
			return "/orgs/" + o.Slug
		}
	}
	return "/orgs/" + orgs[0].Slug
}

// GetOverview renders /orgs/{org} — that org's dashboard.
func (h *HomeHandler) GetOverview(w http.ResponseWriter, r *http.Request) {
	sc, ok := h.RequireOrg(w, r)
	if !ok {
		return
	}
	p, sid, o, r := sc.principal, sc.sid, sc.org, sc.req
	h.remember(r, sid, p, o.ID)

	view := h.dashboardView(r, p, o)
	l := h.LayoutForOrg(r, "Overview", o.Slug, "overview")
	if r.URL.Query().Get("saved") == "name" {
		l.Flash = &web.FlashMessage{Kind: web.FlashOK, Message: l.Tr("org.name_saved")}
	}
	Render(w, r, templates.DashboardLayout(l, view))
}

//i18n:use org.name_saved

func (d Deps) dashboardView(r *http.Request, p session.Principal, o *org.Org) templates.DashboardView {
	view := templates.DashboardView{
		OrgSlug:      o.Slug,
		OrgName:      o.Name,
		ActiveProjID: p.ActiveProjectID.String(),
	}
	if orgs, err := d.Orgs.List(r.Context(), p.UserID); err == nil {
		for _, x := range orgs {
			view.Orgs = append(view.Orgs, templates.OrgSummary{ID: x.ID.String(), Slug: x.Slug, Name: x.Name, System: x.System})
		}
	}
	if d.Projects != nil {
		projects, err := d.Projects.List(r.Context(), o.ID)
		if err != nil {
			d.LogErr("home: list projects", err)
		}
		for _, pr := range projects {
			view.Projects = append(view.Projects, templates.ProjectSummary{ID: pr.ID.String(), Slug: pr.Slug, Name: pr.Name, System: pr.System})
		}
	}
	return view
}

func (h *HomeHandler) remember(r *http.Request, sid string, p session.Principal, orgID uuid.UUID) {
	if p.ActiveOrgID == orgID {
		return
	}
	updated := p
	updated.ActiveOrgID = orgID
	updated.ActiveProjectID = uuid.Nil
	if err := h.UpdateSession(r, sid, updated); err != nil {
		h.LogErr("home: update session", err)
	}
}
