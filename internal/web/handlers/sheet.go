package handlers

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"altalune.id/opensheet/gworkspace"
	"altalune.id/opensheet/internal/apikey"
	"altalune.id/opensheet/internal/credential"
	"altalune.id/opensheet/internal/i18n"
	"altalune.id/opensheet/internal/project"
	"altalune.id/opensheet/internal/sheet"
	"altalune.id/opensheet/internal/spreadsheet"
	"altalune.id/opensheet/internal/web"
	"altalune.id/opensheet/internal/web/templates"
)

const maxPreviewRows = 50

const noIDColumnCopy = "This tab has no id column. Add a column headed id in row 1, with a unique value in every row. " +
	"To have opensheet add it for you instead, re-authorize this spreadsheet's credential with write scope."

const manualIDColumnCopy = "Google refused to write to this spreadsheet, so opensheet could not add the id column. " +
	"Add a column headed id in row 1 yourself, with a unique value in every row, or re-authorize this spreadsheet's credential with write scope."

// SheetHandler owns the project-scoped published-sheet pages.
type SheetHandler struct {
	Deps
	Sheets       *sheet.Service
	Spreadsheets *spreadsheet.Service
	Credentials  *credential.Service
	Read         *sheet.ReadWorkflow
	Fix          *sheet.FixWorkflow
	APIKeys      *apikey.Service
}

// NewSheetHandler wires the handler.
func NewSheetHandler(d Deps, projects *project.Service, sheets *sheet.Service, spreadsheets *spreadsheet.Service, credentials *credential.Service, read *sheet.ReadWorkflow, fix *sheet.FixWorkflow, keys *apikey.Service) *SheetHandler {
	d.Projects = projects
	return &SheetHandler{Deps: d, Sheets: sheets, Spreadsheets: spreadsheets, Credentials: credentials, Read: read, Fix: fix, APIKeys: keys}
}

// GetList renders the published sheets.
func (h *SheetHandler) GetList(w http.ResponseWriter, r *http.Request) {
	sc, ok := h.RequireProject(w, r)
	if !ok {
		return
	}
	h.remember(sc)
	view, ok := h.fill(w, sc, templates.SheetsView{})
	if !ok {
		return
	}
	Render(w, sc.req, templates.SheetsLayout(
		h.LayoutForProject(sc.req, "Sheets", sc.org.Slug, sc.project, "sheets"),
		view,
	))
}

// PostCreate publishes a tab under a slug and returns the refreshed section.
func (h *SheetHandler) PostCreate(w http.ResponseWriter, r *http.Request) {
	sc, ok := h.RequireProject(w, r)
	if !ok {
		return
	}
	if err := sc.req.ParseForm(); err != nil {
		h.ErrorPage(w, sc.req, http.StatusBadRequest, "Bad request", "Could not parse form body.")
		return
	}
	form := sc.req.PostForm
	in := templates.SheetsView{
		SpreadsheetID: strings.TrimSpace(form.Get("spreadsheet_id")),
		Slug:          strings.TrimSpace(form.Get("slug")),
		Tab:           strings.TrimSpace(form.Get("tab")),
		CacheTTL:      strings.TrimSpace(form.Get("cache_ttl")),
		Public:        form.Get("visibility") == string(sheet.VisibilityPublic),
		Writable:      form.Get("writable") == "1",
	}
	sprdID, err := uuid.Parse(in.SpreadsheetID)
	if err != nil {
		in.Error = "Choose the spreadsheet this tab belongs to."
		h.writeSection(w, sc, in)
		return
	}
	if msg := h.publicRefusal(in.Public, form.Get("public_ack")); msg != "" {
		in.Error = msg
		h.writeSection(w, sc, in)
		return
	}
	ttl, msg := parseTTL(in.CacheTTL)
	if msg != "" {
		in.Error = msg
		h.writeSection(w, sc, in)
		return
	}
	create := sheet.CreateRequest{
		SpreadsheetID: sprdID,
		Tab:           in.Tab,
		Slug:          in.Slug,
		Visibility:    visibilityOf(in.Public),
		CacheTTL:      ttl,
		Writable:      in.Writable,
	}
	if _, err := h.Sheets.Create(sc.req.Context(), create); err != nil {
		h.LogErr("web sheet: create", err)
		in.Error, in.ErrorCode = h.limitOr(sc.req.Context(), err, publishMessage(i18n.TranslatorFrom(sc.req.Context()), err)), ErrorRef(err)
		in.FixIDColumnPath = h.fixIDColumnPath(err, sprdID, in.Tab)
		h.writeSection(w, sc, in)
		return
	}
	h.writeSection(w, sc, templates.SheetsView{})
}

// PostFixIDColumn adds an id column to one tab of one registered spreadsheet. NOTE: it writes to the user's spreadsheet, so it runs only from this button and never publishes afterwards.
func (h *SheetHandler) PostFixIDColumn(w http.ResponseWriter, r *http.Request) {
	sc, sp, ok := h.requireRegisteredSpreadsheet(w, r)
	if !ok {
		return
	}
	tab := strings.TrimSpace(sc.req.URL.Query().Get("tab"))
	in := templates.SheetsView{SpreadsheetID: sp.ID.String(), Tab: tab}
	tr := i18n.TranslatorFrom(sc.req.Context())

	out, err := h.Fix.AddIDColumn(sc.req.Context(), sp.ID, tab)
	if err != nil {
		h.LogErr("web sheet: fix id column", err)
		in.Error, in.ErrorCode = fixMessage(tr, err), ErrorRef(err)
		h.writeSection(w, sc, in)
		return
	}
	in.Tab = out.Tab
	//i18n:use sheets.fix_id_column_done
	in.Notice = trOr(tr, "sheets.fix_id_column_done",
		fmt.Sprintf("opensheet wrote an id column into %s of this spreadsheet and filled %d rows. Check it, then publish again.",
			tabLabel(out.Tab), out.RowsFilled),
		"Tab", tabLabel(out.Tab), "Rows", out.RowsFilled)
	h.writeSection(w, sc, in)
}

//i18n:use sheets.redacted_title

// GetShow renders one published sheet.
func (h *SheetHandler) GetShow(w http.ResponseWriter, r *http.Request) {
	sc, sh, ok := h.requireSheet(w, r)
	if !ok {
		return
	}
	Render(w, sc.req, templates.SheetLayout(
		h.LayoutForProject(sc.req, templates.SheetTitle(i18n.TranslatorFrom(sc.req.Context()), sh.Slug, sh.ID.String()), sc.org.Slug, sc.project, "sheets"),
		h.detail(sc, sh, ""),
	))
}

// PostUpdate applies the edit form to the sheet.
func (h *SheetHandler) PostUpdate(w http.ResponseWriter, r *http.Request) {
	sc, sh, ok := h.requireSheet(w, r)
	if !ok {
		return
	}
	if err := sc.req.ParseForm(); err != nil {
		h.ErrorPage(w, sc.req, http.StatusBadRequest, "Bad request", "Could not parse form body.")
		return
	}
	form := sc.req.PostForm
	public := form.Get("visibility") == string(sheet.VisibilityPublic)
	if msg := h.publicRefusal(public && sh.Visibility != sheet.VisibilityPublic, form.Get("public_ack")); msg != "" {
		h.renderDetail(w, sc, sh, msg, nil)
		return
	}
	ttl, msg := parseTTL(strings.TrimSpace(form.Get("cache_ttl")))
	if msg != "" {
		h.renderDetail(w, sc, sh, msg, nil)
		return
	}
	tab := strings.TrimSpace(form.Get("tab"))
	vis := visibilityOf(public)
	writable := form.Get("writable") == "1"
	if _, err := h.Sheets.Update(sc.req.Context(), sh.ID, sheet.UpdateInput{Tab: &tab, Visibility: &vis, CacheTTL: &ttl, Writable: &writable}); err != nil {
		h.LogErr("web sheet: update", err)
		h.renderDetail(w, sc, sh, publishMessage(i18n.TranslatorFrom(sc.req.Context()), err), err)
		return
	}
	h.redirect(w, sc, "/sheets/"+sh.ID.String())
}

// PostDelete unpublishes the sheet.
func (h *SheetHandler) PostDelete(w http.ResponseWriter, r *http.Request) {
	sc, sh, ok := h.requireSheet(w, r)
	if !ok {
		return
	}
	if err := h.Sheets.Delete(sc.req.Context(), sh.ID); err != nil && !sheet.IsNotFoundError(err) {
		h.LogErr("web sheet: delete", err)
		h.renderDetail(w, sc, sh, "Could not unpublish that sheet.", err)
		return
	}
	h.redirect(w, sc, "/sheets")
}

// PostPurge drops every cached tab of the sheet. NOTE: it purges through the service, not the data plane's DELETE, which would have no CSRF protection here.
func (h *SheetHandler) PostPurge(w http.ResponseWriter, r *http.Request) {
	sc, sh, ok := h.requireSheet(w, r)
	if !ok {
		return
	}
	if err := h.Sheets.PurgeCache(sc.req.Context(), sh.ID); err != nil {
		h.LogErr("web sheet: purge", err)
		Render(w, sc.req, templates.SheetPurged(h.ProjectFragmentBase(sc), "Could not purge the cache.", ErrorRef(err)))
		return
	}
	Render(w, sc.req, templates.SheetPurged(h.ProjectFragmentBase(sc), "", ""))
}

// GetPreview renders one read of the sheet, which may cost a Google round-trip.
func (h *SheetHandler) GetPreview(w http.ResponseWriter, r *http.Request) {
	sc, sh, ok := h.requireSheet(w, r)
	if !ok {
		return
	}
	rows, err := h.Read.Rows(sc.req.Context(), sh)
	if err != nil {
		h.LogErr("web sheet: preview", err)
		Render(w, sc.req, templates.SheetPreviewFragment(h.ProjectFragmentBase(sc), templates.SheetPreview{Failure: previewMessage(err), FailureCode: ErrorRef(err)}))
		return
	}
	Render(w, sc.req, templates.SheetPreviewFragment(h.ProjectFragmentBase(sc), previewOf(rows)))
}

// Register wires the sheet routes onto mux.
func (h *SheetHandler) Register(mux web.Mux) {
	mux.HandleFunc("GET /orgs/{org}/projects/{project}/sheets", h.GetList)
	mux.HandleFunc("POST /orgs/{org}/projects/{project}/sheets", h.PostCreate)
	mux.HandleFunc("GET /orgs/{org}/projects/{project}/sheets/{id}", h.GetShow)
	mux.HandleFunc("POST /orgs/{org}/projects/{project}/sheets/{id}", h.PostUpdate)
	mux.HandleFunc("GET /orgs/{org}/projects/{project}/sheets/{id}/preview", h.GetPreview)
	mux.HandleFunc("POST /orgs/{org}/projects/{project}/sheets/{id}/purge", h.PostPurge)
	mux.HandleFunc("POST /orgs/{org}/projects/{project}/sheets/{id}/delete", h.PostDelete)
	mux.HandleFunc("GET /orgs/{org}/projects/{project}/spreadsheets/{id}/publish", h.GetBulkPanel)
	mux.HandleFunc("POST /orgs/{org}/projects/{project}/spreadsheets/{id}/publish", h.PostBulkPublish)
	mux.HandleFunc("POST /orgs/{org}/projects/{project}/spreadsheets/{id}/fix-id-column", h.PostFixIDColumn)
}

// GetBulkPanel renders the tab-picker panel for one document, which costs one Google round-trip.
func (h *SheetHandler) GetBulkPanel(w http.ResponseWriter, r *http.Request) {
	sc, sp, ok := h.requireRegisteredSpreadsheet(w, r)
	if !ok {
		return
	}
	Render(w, sc.req, templates.SpreadsheetBulkPublish(h.ProjectFragmentBase(sc), h.bulkPanel(sc, sp)))
}

// PostBulkPublish publishes every ticked tab of one document and re-renders the panel with per-row outcomes.
func (h *SheetHandler) PostBulkPublish(w http.ResponseWriter, r *http.Request) {
	sc, sp, ok := h.requireRegisteredSpreadsheet(w, r)
	if !ok {
		return
	}
	if err := sc.req.ParseForm(); err != nil {
		h.ErrorPage(w, sc.req, http.StatusBadRequest, "Bad request", "Could not parse form body.")
		return
	}
	view := h.bulkPanel(sc, sp)
	h.publishTicked(sc, sp, &view)
	Render(w, sc.req, templates.SpreadsheetBulkPublish(h.ProjectFragmentBase(sc), view))
}

func (h *SheetHandler) requireRegisteredSpreadsheet(w http.ResponseWriter, r *http.Request) (ProjectScope, *spreadsheet.Spreadsheet, bool) {
	sc, ok := h.RequireProject(w, r)
	if !ok {
		return ProjectScope{}, nil, false
	}
	id, ok := h.pathID(w, sc.req, "spreadsheet")
	if !ok {
		return ProjectScope{}, nil, false
	}
	sp, err := h.Spreadsheets.ByID(sc.req.Context(), id)
	if err != nil {
		if spreadsheet.IsNotFoundError(err) {
			h.ErrorPage(w, sc.req, http.StatusNotFound, "Not found", "That spreadsheet is not registered in this project.")
			return ProjectScope{}, nil, false
		}
		h.LogErr("web sheet: bulk byID", err)
		h.ErrorPage(w, sc.req, http.StatusInternalServerError, "Lookup failed", "Could not load that spreadsheet.", err)
		return ProjectScope{}, nil, false
	}
	return sc, sp, true
}

func (h *SheetHandler) bulkPanel(sc ProjectScope, sp *spreadsheet.Spreadsheet) templates.BulkPublishView {
	view := templates.BulkPublishView{
		HasUsableKey:  h.bulkHasUsableKey(sc),
		ProjectSlug:   sc.project.Slug,
		SpreadsheetID: sp.ID.String(),
		CacheTTL:      strconv.FormatInt(int64(sheet.DefaultCacheTTL/time.Second), 10),
	}
	tabs, err := h.Spreadsheets.ListTabs(sc.req.Context(), sp.ID)
	if err != nil {
		h.LogErr("web sheet: bulk list tabs", err)
		view.Unavailable, view.UnavailableCode = tabsMessage(err), ErrorRef(err)
		view.NoAccess = noAccessFor(sc, h.Credentials, h.Cfg.HTTP.BasePath, sp.CredentialID, err)
		return view
	}
	published := h.publishedTabs(sc, sp.ID)
	view.Rows = make([]templates.BulkTabRow, 0, len(tabs))
	for i, tab := range tabs {
		row := templates.BulkTabRow{
			Tab:       tab,
			TabValue:  strconv.Itoa(i),
			SlugField: bulkSlugField(i),
			Slug:      slugifyTab(tab),
		}
		if sh, ok := published[tab]; ok {
			row.Published, row.SheetID, row.SheetURL = true, sh.ID.String(), h.dataURL(sc, sh)
		}
		view.Rows = append(view.Rows, row)
	}
	return view
}

// NOTE: every ticked row is published on its own — a row that fails leaves the earlier successes in place, deliberately.
func (h *SheetHandler) publishTicked(sc ProjectScope, sp *spreadsheet.Spreadsheet, view *templates.BulkPublishView) {
	form := sc.req.PostForm
	view.Public = form.Get("visibility") == string(sheet.VisibilityPublic)
	if msg := h.publicRefusal(view.Public, form.Get("public_ack")); msg != "" {
		view.Notice = msg
		return
	}
	ttl, msg := parseTTL(strings.TrimSpace(form.Get("cache_ttl")))
	if msg != "" {
		view.Notice = msg
		return
	}
	vis := visibilityOf(view.Public)
	ticked := form["tab"]
	attempted := 0
	for i := range view.Rows {
		row := &view.Rows[i]
		if row.Published || !slices.Contains(ticked, row.TabValue) {
			continue
		}
		attempted++
		row.Slug = strings.TrimSpace(form.Get(row.SlugField))
		h.publishRow(sc, sp, row, vis, ttl)
	}
	if tab := strings.TrimSpace(form.Get("tab_name")); tab != "" {
		attempted++
		view.Manual.Tab = tab
		view.Manual.Slug = cmp.Or(strings.TrimSpace(form.Get("slug")), slugifyTab(tab))
		h.publishRow(sc, sp, &view.Manual, vis, ttl)
	}
	view.NoneSelected = attempted == 0
}

// NOTE: the bulk panel carries no writable control, so every bulk-published sheet starts unwritable.
func (h *SheetHandler) publishRow(sc ProjectScope, sp *spreadsheet.Spreadsheet, row *templates.BulkTabRow, vis sheet.Visibility, ttl time.Duration) {
	if row.Slug == "" {
		row.SlugEmpty = true
		return
	}
	sh, err := h.Sheets.Create(sc.req.Context(), sheet.CreateRequest{
		SpreadsheetID: sp.ID,
		Tab:           row.Tab,
		Slug:          row.Slug,
		Visibility:    vis,
		CacheTTL:      ttl,
		Writable:      false,
	})
	if err != nil {
		h.LogErr("web sheet: bulk create", err)
		row.Failure, row.FailureCode = h.limitOr(sc.req.Context(), err, publishMessage(i18n.TranslatorFrom(sc.req.Context()), err)), ErrorRef(err)
		return
	}
	row.Published, row.Created, row.SheetID, row.SheetURL = true, true, sh.ID.String(), h.dataURL(sc, sh)
}

func (h *SheetHandler) publishedTabs(sc ProjectScope, sprdID uuid.UUID) map[string]*sheet.Sheet {
	items, err := h.Sheets.List(sc.req.Context())
	if err != nil {
		h.LogErr("web sheet: bulk list sheets", err)
		return nil
	}
	out := make(map[string]*sheet.Sheet, len(items))
	for _, sh := range items {
		if sh.SpreadsheetID == sprdID && sh.Tab != "" {
			out[sh.Tab] = sh
		}
	}
	return out
}

// NOTE: the index pairs a checkbox with its slug input; repeated unindexed keys would shift a neighbour's slug onto a row an operator never ticked.
func bulkSlugField(i int) string { return "slug." + strconv.Itoa(i) }

func (h *SheetHandler) requireSheet(w http.ResponseWriter, r *http.Request) (ProjectScope, *sheet.Sheet, bool) {
	sc, ok := h.RequireProject(w, r)
	if !ok {
		return ProjectScope{}, nil, false
	}
	id, ok := h.pathID(w, sc.req, "sheet")
	if !ok {
		return ProjectScope{}, nil, false
	}
	sh, err := h.Sheets.ByID(sc.req.Context(), id)
	if err != nil {
		if sheet.IsNotFoundError(err) {
			h.ErrorPage(w, sc.req, http.StatusNotFound, "Not found", "That sheet is not published in this project.")
			return ProjectScope{}, nil, false
		}
		h.LogErr("web sheet: byID", err)
		h.ErrorPage(w, sc.req, http.StatusInternalServerError, "Lookup failed", "Could not load that sheet.", err)
		return ProjectScope{}, nil, false
	}
	return sc, sh, true
}

// SECURITY: enforced on the server, so hiding the radio in the template is a courtesy rather than the control.
func (h *SheetHandler) publicRefusal(public bool, ack string) string {
	if !public {
		return ""
	}
	if !h.Caps.PublicSheets {
		return "Public sheets are disabled in this deployment."
	}
	if ack != "1" {
		return "Tick the confirmation: anyone with the URL can read a public sheet's rows."
	}
	return ""
}

func (h *SheetHandler) redirect(w http.ResponseWriter, sc ProjectScope, suffix string) {
	http.Redirect(w, sc.req, web.Path(h.Cfg.HTTP.BasePath, projectPath(sc.org.Slug, sc.project.Slug, suffix)), http.StatusSeeOther) //nolint:gosec // G710: both slugs are validated by their own slug patterns
}

func (h *SheetHandler) writeSection(w http.ResponseWriter, sc ProjectScope, view templates.SheetsView) {
	filled, ok := h.fill(w, sc, view)
	if !ok {
		return
	}
	Render(w, sc.req, templates.SheetSection(h.ProjectFragmentBase(sc), filled))
}

func (h *SheetHandler) fill(w http.ResponseWriter, sc ProjectScope, view templates.SheetsView) (templates.SheetsView, bool) {
	sprds, err := h.Spreadsheets.List(sc.req.Context())
	if err != nil {
		h.LogErr("web sheet: list spreadsheets", err)
		h.ErrorPage(w, sc.req, http.StatusInternalServerError, "List failed", "Could not load spreadsheets.", err)
		return templates.SheetsView{}, false
	}
	items, err := h.Sheets.List(sc.req.Context())
	if err != nil {
		h.LogErr("web sheet: list", err)
		h.ErrorPage(w, sc.req, http.StatusInternalServerError, "List failed", "Could not load sheets.", err)
		return templates.SheetsView{}, false
	}
	titles := make(map[uuid.UUID]string, len(sprds))
	options := make([]templates.OptionRow, 0, len(sprds))
	for _, sp := range sprds {
		titles[sp.ID] = spreadsheetTitle(sp)
		options = append(options, templates.OptionRow{Value: sp.ID.String(), Label: spreadsheetTitle(sp)})
	}
	view.ProjectSlug = sc.project.Slug
	view.Spreadsheets = options
	view.Rows = make([]templates.SheetRow, 0, len(items))
	for _, sh := range items {
		view.Rows = append(view.Rows, templates.SheetRow{
			ID:               sh.ID.String(),
			Slug:             sh.Slug,
			Tab:              tabLabel(sh.Tab),
			TTL:              ttlLabel(sh.CacheTTL),
			SpreadsheetTitle: titles[sh.SpreadsheetID],
			Public:           sh.Visibility == sheet.VisibilityPublic,
			Writable:         sh.Writable,
		})
	}
	return view, true
}

func (h *SheetHandler) detail(sc ProjectScope, sh *sheet.Sheet, failure string) templates.SheetView {
	title := ""
	if sp, err := h.Spreadsheets.ByID(sc.req.Context(), sh.SpreadsheetID); err == nil {
		title = spreadsheetTitle(sp)
	}
	return templates.SheetView{
		ProjectSlug:      sc.project.Slug,
		DataURL:          h.dataURL(sc, sh),
		ID:               sh.ID.String(),
		Slug:             sh.Slug,
		Tab:              sh.Tab,
		CacheTTL:         strconv.FormatInt(int64(sh.CacheTTL/time.Second), 10),
		SpreadsheetTitle: title,
		Public:           sh.Visibility == sheet.VisibilityPublic,
		Writable:         sh.Writable,
		Error:            failure,
		Curl:             endpointCurl(sh.Visibility == sheet.VisibilityPublic),
	}
}

func (h *SheetHandler) dataURL(sc ProjectScope, sh *sheet.Sheet) string {
	return h.sheetURL(sc.org.Slug, sc.project.Slug, sh.Slug)
}

func (h *SheetHandler) renderDetail(w http.ResponseWriter, sc ProjectScope, sh *sheet.Sheet, failure string, cause error) {
	view := h.detail(sc, sh, failure)
	view.ErrorCode = ErrorRef(cause)
	Render(w, sc.req, templates.SheetLayout(
		h.LayoutForProject(sc.req, templates.SheetTitle(i18n.TranslatorFrom(sc.req.Context()), sh.Slug, sh.ID.String()), sc.org.Slug, sc.project, "sheets"),
		view,
	))
}

// NOTE: a row is a JSON object with no key order, so columns are sorted by name rather than tab position.
func previewOf(rows sheet.Rows) templates.SheetPreview {
	columns := map[string]struct{}{}
	for _, row := range rows.Values {
		for key := range row {
			columns[key] = struct{}{}
		}
	}
	cols := slices.Sorted(maps.Keys(columns))
	out := templates.SheetPreview{
		Columns:   cols,
		Warnings:  rows.Warnings,
		ETag:      rows.ETag,
		FetchedAt: rows.FetchedAt.Format(time.RFC3339),
		Cached:    rows.Cached,
		Stale:     rows.Stale,
		Truncated: len(rows.Values) > maxPreviewRows,
	}
	shown := rows.Values
	if out.Truncated {
		shown = shown[:maxPreviewRows]
	}
	out.Rows = make([][]string, 0, len(shown))
	for _, row := range shown {
		cells := make([]string, 0, len(cols))
		for _, col := range cols {
			cells = append(cells, row[col])
		}
		out.Rows = append(out.Rows, cells)
	}
	return out
}

func visibilityOf(public bool) sheet.Visibility {
	if public {
		return sheet.VisibilityPublic
	}
	return sheet.VisibilityKey
}

func tabLabel(tab string) string {
	if tab == "" {
		return "first tab"
	}
	return tab
}

func ttlLabel(ttl time.Duration) string {
	if ttl == sheet.DefaultCacheTTL {
		return "default TTL"
	}
	return ttl.String()
}

func parseTTL(raw string) (ttl time.Duration, failure string) {
	if raw == "" {
		return sheet.DefaultCacheTTL, ""
	}
	secs, err := strconv.Atoi(raw)
	if err != nil || secs < 0 {
		return 0, "Cache TTL must be a whole number of seconds."
	}
	return time.Duration(secs) * time.Second, ""
}

func publishMessage(tr *i18n.Translator, err error) string {
	switch {
	case deniedWrites(err):
		return tr.T("writes.managers_only")
	case sheet.IsInvalidSlugError(err),
		sheet.IsInvalidVisibilityError(err),
		sheet.IsInvalidTTLError(err),
		sheet.IsAlreadyExistsError(err),
		sheet.IsPublicDisabledError(err):
		return err.Error()
	case spreadsheet.IsNotFoundError(err):
		return "That spreadsheet is not registered in this project."
	}
	if msg, ok := contractMessage(tr, err); ok {
		return msg
	}
	return "Could not publish that sheet."
}

// NOTE: the table-contract errors' Error() text is written for logs, so the form states the remedy instead of passing it through.
//
//i18n:use sheets.publish_error.*
func contractMessage(tr *i18n.Translator, err error) (string, bool) {
	if _, ok := errors.AsType[*sheet.NoIDColumnError](err); ok {
		return trOr(tr, "sheets.publish_error.no_id_column", noIDColumnCopy), true
	}
	if e, ok := errors.AsType[*sheet.AmbiguousIDColumnError](err); ok {
		return trOr(tr, "sheets.publish_error.ambiguous_id_column",
			fmt.Sprintf("This tab has %d columns headed id. Rename or remove all but one, then publish again.", len(e.Columns)),
			"Columns", len(e.Columns)), true
	}
	if e, ok := errors.AsType[*sheet.DuplicateColumnError](err); ok {
		return trOr(tr, "sheets.publish_error.duplicate_column",
			fmt.Sprintf("This tab has %d columns headed %s. Rename or remove all but one, then publish again.", len(e.Columns), e.Column),
			"Columns", len(e.Columns), "Column", e.Column), true
	}
	if e, ok := errors.AsType[*sheet.EmptyIDError](err); ok {
		row := spreadsheetRow(e.RowIndex)
		return trOr(tr, "sheets.publish_error.empty_id",
			fmt.Sprintf("Row %d of this tab has content but no id. Fill in its id, or clear the row, then publish again.", row),
			"Row", row), true
	}
	if e, ok := errors.AsType[*sheet.DuplicateIDError](err); ok {
		return trOr(tr, "sheets.publish_error.duplicate_id",
			fmt.Sprintf("%d rows of this tab share the id %s. Give every row a unique id, then publish again.", e.Count, e.ID),
			"Count", e.Count, "ID", e.ID), true
	}
	return "", false
}

func (h *SheetHandler) fixIDColumnPath(err error, sprdID uuid.UUID, tab string) string {
	if _, ok := errors.AsType[*sheet.NoIDColumnError](err); !ok {
		return ""
	}
	return "/spreadsheets/" + sprdID.String() + "/fix-id-column?tab=" + url.QueryEscape(tab)
}

// NOTE: a read-only credential is discovered from Google's refusal, never pre-checked, so the 403 is where the manual remedy is named.
//
//i18n:use sheets.fix_error.*
func fixMessage(tr *i18n.Translator, err error) string {
	if gworkspace.IsPermissionDeniedError(err) || credential.IsReauthNeededError(err) {
		return trOr(tr, "sheets.fix_error.denied", manualIDColumnCopy)
	}
	if _, ok := errors.AsType[*sheet.NothingToFixError](err); ok {
		return trOr(tr, "sheets.fix_error.nothing_to_fix",
			"This tab already has an id column with a value in every row that has content. Publish again.")
	}
	if e, ok := errors.AsType[*sheet.ColumnNotEmptyError](err); ok {
		return trOr(tr, "sheets.fix_error.column_not_empty",
			fmt.Sprintf("Column %s of this tab already holds data in row %d, so opensheet will not overwrite it. "+
				"Add a column headed id in row 1 yourself, with a unique value in every row.", e.Column, e.Row),
			"Column", e.Column, "Row", e.Row)
	}
	if msg, ok := contractMessage(tr, err); ok {
		return msg
	}
	if spreadsheet.IsNotFoundError(err) {
		return "That spreadsheet is not registered in this project."
	}
	return trOr(tr, "sheets.fix_error.failed", "Could not add an id column to this tab.")
}

func spreadsheetRow(rowIndex int) int { return rowIndex + 2 }

func trOr(tr *i18n.Translator, key, fallback string, args ...any) string {
	if tr == nil {
		return fallback
	}
	if out := tr.T(key, args...); out != key {
		return out
	}
	return fallback
}

func previewMessage(err error) string {
	switch {
	case sheet.IsPayloadTooLargeError(err), sheet.IsPublicDisabledError(err):
		return err.Error()
	case credential.IsReauthNeededError(err):
		return "The credential behind this sheet needs reconnecting."
	case spreadsheet.IsNotFoundError(err):
		return "The spreadsheet behind this sheet is no longer registered."
	}
	return "Could not read the rows from Google."
}

func (h *SheetHandler) bulkHasUsableKey(sc ProjectScope) bool {
	ok, err := hasUsableKey(sc.req.Context(), h.APIKeys, sc.project.ID)
	if err != nil {
		h.LogErr("web sheet: bulk list keys", err)
	}
	return ok
}
