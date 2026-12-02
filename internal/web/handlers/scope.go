package handlers

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/i18n"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/project"
	"altalune.id/opensheet/internal/user"
	"altalune.id/opensheet/internal/web"
	"altalune.id/opensheet/internal/web/templates"
)

// OrgScope is the org an org-scoped route acts on, with a request already carrying the tenant scope.
type OrgScope struct {
	principal session.Principal
	sid       string
	org       *org.Org
	req       *http.Request
}

// ProjectScope is the org and project a project-scoped route acts on, with a request already carrying both scopes.
type ProjectScope struct {
	principal session.Principal
	sid       string
	org       *org.Org
	project   *project.Project
	req       *http.Request
}

// RequireOrg resolves the org the path names, gating membership before anything reads its rows. SECURITY: the slug is attacker-supplied and RLS cannot gate it, so this membership check is the only thing separating one org's members from another's rows.
func (d Deps) RequireOrg(w http.ResponseWriter, r *http.Request) (OrgScope, bool) {
	return d.RequireOrgFrom(w, r, func(r *http.Request) string { return r.PathValue("org") })
}

// RequireOrgFrom is RequireOrg for a route that names its org elsewhere, such as a form field; slug is read only once the caller is signed in.
func (d Deps) RequireOrgFrom(w http.ResponseWriter, r *http.Request, slug func(*http.Request) string) (OrgScope, bool) {
	p, sid, ok := d.RequireSignedIn(w, r)
	if !ok {
		return OrgScope{}, false
	}
	o, r, ok := d.OrgScopeFor(w, r, p, slug(r))
	if !ok {
		return OrgScope{}, false
	}
	return OrgScope{principal: p, sid: sid, org: o, req: r}, true
}

// RequireSignedIn loads the caller's session, redirecting to login when there is none.
func (d Deps) RequireSignedIn(w http.ResponseWriter, r *http.Request) (session.Principal, string, bool) {
	p, sid, ok := d.loadSession(r)
	if !ok || p.UserID == uuid.Nil {
		http.Redirect(w, r, ResolveReturnTo(d.Cfg.HTTP.BasePath, "/login"), http.StatusSeeOther)
		return session.Principal{}, "", false
	}
	if d.Users != nil {
		if err := d.Users.RequireActive(r.Context(), p.UserID); err != nil && !user.IsNotFoundError(err) {
			d.refuseInactive(w, r, err)
			return session.Principal{}, "", false
		}
	}
	if InSupportVisit(p) && !readMethod(r) && !supportWriteAllowed(r) {
		d.refuseSupportWrite(w, r)
		return session.Principal{}, "", false
	}
	return p, sid, true
}

// InSupportVisit reports whether p is on a live support visit.
func InSupportVisit(p session.Principal) bool {
	return p.Support != nil && time.Now().Before(p.Support.Until)
}

func readMethod(r *http.Request) bool {
	return r.Method == http.MethodGet || r.Method == http.MethodHead
}

// SECURITY: the only writes a support visit allows end, renew or leave it, or change the staff member's own language or theme.
func supportWriteAllowed(r *http.Request) bool {
	switch r.Pattern {
	case "POST /admin/support/exit", "POST /admin/support/renew", "POST /logout", "POST /locale", "POST /theme":
		return true
	}
	return false
}

//i18n:use authz.support_read_only

func (d Deps) refuseSupportWrite(w http.ResponseWriter, r *http.Request) {
	tr := i18n.TranslatorFrom(r.Context())
	d.ErrorPage(w, r, http.StatusForbidden, tr.T("errors.not_allowed.title"), tr.T("authz.support_read_only"), &authz.SupportReadOnlyError{})
}

func (d Deps) isMember(r *http.Request, p session.Principal, o *org.Org) bool {
	_, err := d.Orgs.MembershipOf(tenant.Into(r.Context(), tenant.Context{OrgID: o.ID, UserID: p.UserID}), o.ID, p.UserID)
	return err == nil
}

// SECURITY: a non-member enters only the org a live visit names, and only to read; the resolver checks staff status again on bind.
func (d Deps) admitSupport(w http.ResponseWriter, r *http.Request, p session.Principal, o *org.Org) bool {
	if !p.Support.Live(o.ID, time.Now()) {
		d.endSupport(w, r)
		return false
	}
	if !readMethod(r) && !supportWriteAllowed(r) {
		d.refuseSupportWrite(w, r)
		return false
	}
	return true
}

func (d Deps) endSupport(w http.ResponseWriter, r *http.Request) {
	if p, sid, ok := d.LoadSession(r); ok {
		p.Support = nil
		if err := d.UpdateSession(r, sid, p); err != nil {
			d.LogErr("support: clear expired visit", err)
		}
	}
	http.Redirect(w, r, ResolveReturnTo(d.Cfg.HTTP.BasePath, "/admin"), http.StatusSeeOther)
}

// RequireStaff loads the caller's session and admits platform staff only. SECURITY: anyone else gets a 404, so /admin reveals nothing to non-staff.
func (d Deps) RequireStaff(w http.ResponseWriter, r *http.Request) (session.Principal, string, bool) {
	p, sid, ok := d.RequireSignedIn(w, r)
	if !ok {
		return session.Principal{}, "", false
	}
	staff, err := d.Orgs.IsStaff(r.Context(), p.UserID)
	if err != nil || !staff {
		d.ErrorPage(w, r, http.StatusNotFound, i18n.TranslatorFrom(r.Context()).T("admin.not_found"), "", err)
		return session.Principal{}, "", false
	}
	return p, sid, true
}

//i18n:use user.suspended_title
//i18n:use user.suspended_message

// SECURITY: a suspended user keeps the session, so an unsuspend restores it, but reaches no page that needs one.
func (d Deps) refuseInactive(w http.ResponseWriter, r *http.Request, err error) {
	if !user.IsSuspendedError(err) {
		d.LogErr("web: suspension check", err)
		d.ErrorPage(w, r, http.StatusServiceUnavailable, "Unavailable", "Could not check your account. Try again.", err)
		return
	}
	tr := i18n.TranslatorFrom(r.Context())
	title, msg := tr.T("user.suspended_title"), ""
	if contact := d.Cfg.Compliance.ContactEmail; contact != "" {
		msg = tr.T("user.suspended_message", "Contact", contact)
	}
	if web.IsHTMXRequest(r) {
		d.ErrorPage(w, r, http.StatusForbidden, title, msg, err)
		return
	}
	RenderStatus(w, r, http.StatusForbidden, templates.SuspendedLayout(d.Base(r, title), msg))
}

// MemberOrgScopes returns an OrgScope for every org the caller belongs to. SECURITY: org.Service.List joins the caller's memberships, so every org here is one the caller is a member of right now.
func (d Deps) MemberOrgScopes(r *http.Request, p session.Principal, sid string) ([]OrgScope, error) {
	orgs, err := d.Orgs.List(r.Context(), p.UserID)
	if err != nil {
		return nil, err
	}
	out := make([]OrgScope, 0, len(orgs))
	for _, o := range orgs {
		req, err := d.bind(r, p, tenant.Context{OrgID: o.ID, UserID: p.UserID})
		if authn.IsUnauthorizedError(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, OrgScope{principal: p, sid: sid, org: o, req: req})
	}
	return out, nil
}

func (d Deps) bind(r *http.Request, p session.Principal, tc tenant.Context) (*http.Request, error) {
	ctx, err := d.Authz.Bind(r.Context(), p, tc)
	if err != nil {
		return nil, err
	}
	return r.WithContext(ctx), nil
}

// SECURITY: a non-member gets the same 404 as a bad slug; only an outage is a 503.
func (d Deps) bindFailed(w http.ResponseWriter, r *http.Request, err error) {
	if !authn.IsUnavailableError(err) {
		d.ErrorPage(w, r, http.StatusNotFound, "Organization not found", "", err)
		return
	}
	d.LogErr("web: bind", err)
	d.ErrorPage(w, r, http.StatusServiceUnavailable, "Unavailable", "Could not check your access. Try again.", err)
}

// RequireProject resolves the org and project the path names, gating org membership before the project is looked up. SECURITY: membership is org-level by design, so this admits ANY project in an org the caller belongs to — see ../../../docs/multitenancy/request-scope.md.
func (d Deps) RequireProject(w http.ResponseWriter, r *http.Request) (ProjectScope, bool) {
	sc, ok := d.RequireOrg(w, r)
	if !ok {
		return ProjectScope{}, false
	}
	proj, req, ok := d.ProjectScopeFor(w, sc.req, sc.org.ID, sc.req.PathValue("project"))
	if !ok {
		return ProjectScope{}, false
	}
	return ProjectScope{principal: sc.principal, sid: sc.sid, org: sc.org, project: proj, req: req}, true
}
