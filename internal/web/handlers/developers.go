package handlers

import (
	"net/http"
	"slices"
	"strings"

	"altalune.id/opensheet/internal/apikey"
	"altalune.id/opensheet/internal/i18n"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/project"
	"altalune.id/opensheet/internal/sheet"
	"altalune.id/opensheet/internal/web"
	"altalune.id/opensheet/internal/web/templates"
)

const snippetQuerySuffix = "?where=id:eq:1&limit=10"

// DevelopersHandler owns the project Developers page.
type DevelopersHandler struct {
	Deps
	Sheets  *sheet.Service
	APIKeys *apikey.Service
}

// NewDevelopersHandler wires the handler.
func NewDevelopersHandler(d Deps, projects *project.Service, sheets *sheet.Service, keys *apikey.Service) *DevelopersHandler {
	d.Projects = projects
	return &DevelopersHandler{Deps: d, Sheets: sheets, APIKeys: keys}
}

// Register wires the Developers route onto mux.
func (h *DevelopersHandler) Register(mux web.Mux) {
	mux.HandleFunc("GET /orgs/{org}/projects/{project}/developers", h.GetDevelopers)
}

//i18n:use developers.title
//i18n:use developers.error_title
//i18n:use developers.error_body

// GetDevelopers renders the Developers page, or only its snippets when htmx switches the sheet.
func (h *DevelopersHandler) GetDevelopers(w http.ResponseWriter, r *http.Request) {
	sc, ok := h.RequireProject(w, r)
	if !ok {
		return
	}
	w.Header().Add("Vary", "HX-Request")
	tr := i18n.TranslatorFrom(sc.req.Context())
	v, err := h.view(sc, strings.TrimSpace(r.URL.Query().Get("sheet")))
	if err != nil {
		h.LogErr("web developers: view", err)
		h.ErrorPage(w, sc.req, http.StatusInternalServerError, tr.T("developers.error_title"), tr.T("developers.error_body"), err)
		return
	}
	if web.IsHTMXRequest(r) && r.URL.Query().Has("sheet") {
		Render(w, sc.req, templates.DevelopersSnippets(h.ProjectFragmentBase(sc), v))
		return
	}
	Render(w, sc.req, templates.DevelopersLayout(h.LayoutForProject(sc.req, tr.T("developers.title"), sc.org.Slug, sc.project, "developers"), v))
}

func (h *DevelopersHandler) view(sc ProjectScope, selected string) (templates.DevelopersView, error) {
	ctx := sc.req.Context()
	usable, err := hasUsableKey(ctx, h.APIKeys, sc.project.ID)
	if err != nil {
		return templates.DevelopersView{}, err
	}
	sheets, err := h.Sheets.List(ctx)
	if err != nil && !authz.IsDeniedError(err) {
		return templates.DevelopersView{}, err
	}
	v := templates.DevelopersView{
		ProjectSlug:   sc.project.Slug,
		HasUsableKey:  usable,
		CanCreateKeys: authz.Can(ctx, authz.APIKeysRead) == nil && authz.Can(ctx, authz.APIKeysWrite) == nil,
	}
	if h.Cfg.MCP.Enabled {
		v.MCPURL = strings.TrimRight(h.Cfg.HTTP.BaseURL, "/") + web.Path(h.Cfg.HTTP.BasePath, "/mcp")
	}
	// SECURITY: only a slug listed for this project is ever echoed back into the snippets.
	i := slices.IndexFunc(sheets, func(s *sheet.Sheet) bool { return s.Slug == selected })
	if i < 0 && len(sheets) > 0 {
		i = 0
	}
	for j, s := range sheets {
		v.Sheets = append(v.Sheets, templates.DevSheetOption{
			Slug: s.Slug, Name: sheetName(s), Public: s.Visibility == sheet.VisibilityPublic, Selected: j == i,
		})
	}
	if i < 0 {
		return v, nil
	}
	sh := sheets[i]
	v.Selected, v.SelectedName = sh.Slug, sheetName(sh)
	v.URL = h.sheetURL(sc.org.Slug, sc.project.Slug, sh.Slug)
	v.Public = sh.Visibility == sheet.VisibilityPublic
	v.Writable = sh.Writable
	v.Read = snippetsFor(snippetInput{URL: v.URL, Method: http.MethodGet, Public: v.Public})
	v.Query = snippetsFor(snippetInput{URL: v.URL + snippetQuerySuffix, Method: http.MethodGet, Public: v.Public})
	if v.Writable {
		v.Write = snippetsFor(snippetInput{URL: v.URL + "/rows", Method: http.MethodPost, Body: snippetWriteBody})
	}
	return v, nil
}
