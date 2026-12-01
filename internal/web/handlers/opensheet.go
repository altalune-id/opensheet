package handlers

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/project"
)

const brandName = "OpenSheet"

func (d Deps) remember(sc ProjectScope) {
	if authz.SupportVisit(sc.req.Context()) {
		return
	}
	p := sc.principal
	if p.ActiveOrgID == sc.org.ID && p.ActiveProjectID == sc.project.ID && p.LastProjectID == sc.project.ID {
		return
	}
	updated := p
	updated.ActiveOrgID, updated.ActiveProjectID, updated.LastProjectID = sc.org.ID, sc.project.ID, sc.project.ID
	if d.Users != nil && p.LastProjectID != sc.project.ID {
		if err := d.Users.SetLastProject(sc.req.Context(), p.UserID, sc.project.ID); err != nil {
			d.LogErr("web: remember last project", err)
		}
	}
	if err := d.UpdateSession(sc.req, sc.sid, updated); err != nil {
		d.LogErr("web: update session", err)
	}
}

// SECURITY: the remembered project counts only when the principal, bound to one of orgs, reaches it; a stale id, another org's id or a project outside the grant never names a target.
func (d Deps) lastProject(ctx context.Context, p session.Principal, orgs []*org.Org) (*org.Org, *project.Project) {
	if p.LastProjectID == uuid.Nil || d.Projects == nil || d.Authz == nil {
		return nil, nil
	}
	for _, o := range orgs {
		tctx, err := d.Authz.Bind(ctx, p, tenant.Context{OrgID: o.ID, UserID: p.UserID})
		if err != nil || !authz.ReachesProject(tctx, o.ID, p.LastProjectID) {
			continue
		}
		pr, err := d.Projects.ByID(tctx, p.LastProjectID)
		if err != nil {
			if !project.IsNotFoundError(err) {
				d.LogErr("web: last project", err)
			}
			continue
		}
		if pr.OrgID == o.ID {
			return o, pr
		}
	}
	return nil, nil
}

func (d Deps) pathID(w http.ResponseWriter, r *http.Request, what string) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		d.ErrorPage(w, r, http.StatusBadRequest, "Bad id", "Malformed "+what+" id.")
		return uuid.Nil, false
	}
	return id, true
}

func (d Deps) requireProjectSlugs(w http.ResponseWriter, r *http.Request, orgSlug, projectSlug string) (ProjectScope, bool) {
	r = r.Clone(r.Context())
	r.SetPathValue("org", orgSlug)
	r.SetPathValue("project", projectSlug)
	return d.RequireProject(w, r)
}
