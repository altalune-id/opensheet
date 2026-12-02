package handlers

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"altalune.id/opensheet/internal/i18n"
	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/web"
	"altalune.id/opensheet/internal/web/templates"
)

const activityPageSize = 50

// ActivityLister reads the audit log of the org on ctx, newest first.
type ActivityLister interface {
	List(ctx context.Context, f audit.Filter) ([]audit.Entry, error)
}

// ActivityHandler owns /orgs/{org}/activity.
type ActivityHandler struct {
	Deps
	audit ActivityLister
}

// NewActivityHandler wires the handler.
func NewActivityHandler(d Deps, log ActivityLister) *ActivityHandler {
	return &ActivityHandler{Deps: d, audit: log}
}

// Register wires the activity route onto the mux.
func (h *ActivityHandler) Register(mux web.Mux) {
	mux.HandleFunc("GET /orgs/{org}/activity", h.GetList)
}

//i18n:use activity.title
//i18n:use activity.not_found

// GetList renders the org's audit entries, newest first. SECURITY: the recorder decides who reads; a refused caller gets the same 404 as a missing page.
func (h *ActivityHandler) GetList(w http.ResponseWriter, r *http.Request) {
	sc, ok := h.RequireOrg(w, r)
	if !ok {
		return
	}
	r = sc.req
	tr := i18n.TranslatorFrom(r.Context())
	var before audit.Cursor
	if raw := r.URL.Query().Get("before"); raw != "" {
		c, err := audit.ParseCursor(raw)
		if err != nil {
			h.ErrorPage(w, r, http.StatusBadRequest, tr.T("activity.bad_cursor"), "", err)
			return
		}
		before = c
	}
	entries, err := h.audit.List(r.Context(), audit.Filter{Limit: activityPageSize, Before: before})
	if authz.IsDeniedError(err) {
		h.ErrorPage(w, r, http.StatusNotFound, tr.T("activity.not_found"), "")
		return
	}
	if err != nil {
		h.LogErr("web activity: list", err)
		h.ErrorPage(w, r, http.StatusInternalServerError, tr.T("activity.load_failed"), "", err)
		return
	}
	v := templates.ActivityView{Rows: activityRows(entries)}
	if len(entries) == activityPageSize {
		last := entries[len(entries)-1]
		cursor := audit.Cursor{At: last.OccurredAt, ID: last.ID}.String()
		v.NextHref = web.Path(h.Cfg.HTTP.BasePath, "/orgs/"+sc.org.Slug+"/activity") + "?before=" + url.QueryEscape(cursor)
	}
	Render(w, r, templates.ActivityLayout(h.LayoutForOrg(r, tr.T("activity.title"), sc.org.Slug, "activity"), v))
}

//i18n:use activity.bad_cursor
//i18n:use activity.load_failed
//i18n:use activity.action.*
//i18n:use activity.target.*
//i18n:use activity.limit.*
//i18n:use activity.limit_unlimited

func activityRows(entries []audit.Entry) []templates.ActivityRow {
	out := make([]templates.ActivityRow, 0, len(entries))
	for _, e := range entries {
		row := templates.ActivityRow{
			Actor:      e.ActorEmail,
			ActorKind:  string(e.ActorKind),
			ActionKey:  "activity.action." + e.Action,
			Target:     activityTarget(e),
			TargetKey:  activityTargetKey(e),
			Reason:     e.Reason,
			OccurredAt: e.OccurredAt,
		}
		if k := e.Detail["key"]; k != "" {
			row.LimitKey, row.LimitValue = activityLimitKey(k), e.Detail["value"]
		}
		out = append(out, row)
	}
	return out
}

// SECURITY: shows only allowlisted detail values, never TargetID, so a raw id never reaches the page.
func activityTarget(e audit.Entry) string {
	if e.Detail["key"] != "" {
		return ""
	}
	for _, k := range []string{"invitee_email", "user_email", "name", "to_name", "host", "to_role", "writable"} {
		if v := e.Detail[k]; v != "" {
			return v
		}
	}
	return ""
}

func activityTargetKey(e audit.Entry) string {
	switch {
	case e.TargetKind == "":
		return ""
	case e.TargetKind == "user" && strings.HasPrefix(e.Action, "limit."):
		return "activity.target.limit_user"
	default:
		return "activity.target." + e.TargetKind
	}
}

func activityLimitKey(key string) string {
	return "activity.limit." + strings.ReplaceAll(key, ".", "_")
}
