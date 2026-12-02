package dataplane

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	apperrorv1 "altalune.id/opensheet/gen/go/apperror/v1"
	"altalune.id/opensheet/gworkspace/gsheet"
	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/i18n"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/ratelimit"
	"altalune.id/opensheet/internal/sheet"
)

// SheetReader reads the rows of one published sheet.
type SheetReader interface {
	Rows(ctx context.Context, sh *sheet.Sheet) (sheet.Rows, error)
	RowByID(ctx context.Context, sh *sheet.Sheet, id string) (sheet.Row, error)
	QueryRows(ctx context.Context, sh *sheet.Sheet, f sheet.RowFilter) (sheet.FilteredRows, error)
}

// SheetInspector reports what one published sheet's projection and contract state say about its table.
type SheetInspector interface {
	TableInfo(ctx context.Context, sh *sheet.Sheet) (sheet.TableInfo, error)
}

// SheetPurger drops every cached tab of one sheet.
type SheetPurger interface {
	PurgeCache(ctx context.Context, sheetID uuid.UUID) error
}

// SheetWriter mutates the rows of one published sheet.
type SheetWriter interface {
	Append(ctx context.Context, sh *sheet.Sheet, cells []any, idemKey, bodyHash string) (int, error)
	PatchRow(ctx context.Context, sh *sheet.Sheet, id string, patch map[string]any, ifMatch string) (gsheet.Row, error)
	CreateRow(ctx context.Context, sh *sheet.Sheet, fields map[string]any, idemKey, bodyHash string) (sheet.WrittenRow, error)
	CreateRows(ctx context.Context, sh *sheet.Sheet, rows []map[string]any, idemKey, bodyHash string) ([]string, error)
	ReplaceRow(ctx context.Context, sh *sheet.Sheet, id string, fields map[string]any, ifMatch string) (sheet.WrittenRow, error)
	SoftDeleteRow(ctx context.Context, sh *sheet.Sheet, id, ifMatch string) error
}

// SpreadsheetTabber lists and creates the tabs of one registered spreadsheet.
type SpreadsheetTabber interface {
	ListTabs(ctx context.Context, spreadsheetID uuid.UUID) ([]string, error)
	AddTab(ctx context.Context, spreadsheetID uuid.UUID, title string) error
}

// StaleHeader marks a response served from an expired snapshot because the upstream was unreachable. NOTE: Warning: 110 is not sent — RFC 9111 obsoleted the Warning header and most clients ignore it.
const StaleHeader = "X-Opensheet-Stale"

// NOTE: sheet.Rows.Warnings is dropped — the body is upstream opensheet's bare array, with nowhere to carry it.

const mountSuffix = "/api/v1"

const (
	whereParam  = "where"
	sortParam   = "sort"
	limitParam  = "limit"
	cursorParam = "cursor"
)

type sheetHandler struct {
	resolver   sheetResolver
	reader     SheetReader
	inspector  SheetInspector
	purger     SheetPurger
	writer     SheetWriter
	tabs       SpreadsheetTabber
	authz      Authorizer
	caps       Capabilities
	defaultTTL time.Duration
	challenge  string
	public     func(*http.Request) error
	log        *slog.Logger
}

// SheetHandlerParams collects the sheet data plane's dependencies.
type SheetHandlerParams struct {
	BasePath   string
	Orgs       Orgs
	Projects   Projects
	Sheets     Sheets
	Reader     SheetReader
	Inspector  SheetInspector
	Purger     SheetPurger
	Writer     SheetWriter
	Tabs       SpreadsheetTabber
	Authz      Authorizer
	Caps       Capabilities
	DefaultTTL time.Duration
	Challenge  string
	// PublicLimit, when set, spends a caller's per-IP budget: an anonymous one before any lookup, a credentialed one before a public sheet is read.
	PublicLimit func(*http.Request) error
	Log         *slog.Logger
}

// NewSheetHandler returns the data plane mounted under p.BasePath+"/api/v1".
func NewSheetHandler(p SheetHandlerParams) http.Handler {
	h := &sheetHandler{
		resolver:   sheetResolver{orgs: p.Orgs, projects: p.Projects, sheets: p.Sheets},
		reader:     p.Reader,
		inspector:  p.Inspector,
		purger:     p.Purger,
		writer:     p.Writer,
		tabs:       p.Tabs,
		authz:      p.Authz,
		caps:       p.Caps,
		defaultTTL: p.DefaultTTL,
		challenge:  p.Challenge,
		public:     p.PublicLimit,
		log:        p.Log.With("surface", "data"),
	}
	inner := http.NewServeMux()
	inner.HandleFunc("GET /orgs/{org}/projects/{project}/sheets/{slug}", h.rows)
	inner.HandleFunc("POST /orgs/{org}/projects/{project}/sheets/{slug}", h.appendRow)
	inner.HandleFunc("GET /orgs/{org}/projects/{project}/sheets/{slug}/rows/{id}", h.rowByID)
	inner.HandleFunc("POST /orgs/{org}/projects/{project}/sheets/{slug}/rows", h.createRow)
	inner.HandleFunc("POST /orgs/{org}/projects/{project}/sheets/{slug}/rows/batch", h.createRows)
	inner.HandleFunc("PUT /orgs/{org}/projects/{project}/sheets/{slug}/rows/{id}", h.replaceRow)
	inner.HandleFunc("PATCH /orgs/{org}/projects/{project}/sheets/{slug}/rows/{id}", h.patchRow)
	inner.HandleFunc("DELETE /orgs/{org}/projects/{project}/sheets/{slug}/rows/{id}", h.deleteRow)
	inner.HandleFunc("GET /orgs/{org}/projects/{project}/sheets/{slug}/capabilities", h.capabilities)
	inner.HandleFunc("DELETE /orgs/{org}/projects/{project}/sheets/{slug}/cache", h.purge)
	inner.HandleFunc("GET /orgs/{org}/projects/{project}/spreadsheets/{id}/tabs", h.listTabs)
	inner.HandleFunc("POST /orgs/{org}/projects/{project}/spreadsheets/{id}/tabs", h.createTab)
	inner.HandleFunc("/", h.unknown)
	return http.StripPrefix(strings.TrimRight(p.BasePath, "/")+mountSuffix, h.limitAnonymous(h.verifyBearer(inner)))
}

// SECURITY: an anonymous caller spends its per-IP budget before any org, project or sheet lookup, so a flood of unknown slugs costs no query.
func (h *sheetHandler) limitAnonymous(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.public != nil && credentialOf(r) == "" {
			if err := h.public(r); err != nil {
				h.fail(w, r, err)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (h *sheetHandler) rows(w http.ResponseWriter, r *http.Request) {
	// SECURITY: the path is resolved before the caller is authorized — the grant names a sheet id that
	// does not exist until the slugs have been resolved.
	r, sc, err := h.resolve(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	r, aErr := h.allowRead(r, sc)
	if aErr != nil {
		h.fail(w, r, aErr)
		return
	}
	filter, filtered, err := rowFilterOf(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if filtered {
		h.queryRows(w, r, sc.sheet, filter)
		return
	}
	rows, err := h.reader.Rows(r.Context(), sc.sheet)
	if err != nil {
		h.fail(w, r, maskPublicDisabled(err))
		return
	}
	h.writeRows(w, r, sc.sheet, rows)
}

func (h *sheetHandler) queryRows(w http.ResponseWriter, r *http.Request, sh *sheet.Sheet, filter sheet.RowFilter) {
	page, err := h.reader.QueryRows(r.Context(), sh, filter)
	if err != nil {
		h.fail(w, r, maskPublicDisabled(err))
		return
	}
	// NOTE: set before writeCached, so the link rides the 304 as RFC 8288 asks.
	if page.NextCursor != "" {
		w.Header().Set("Link", nextPageLink(r.URL, page.NextCursor))
	}
	h.writeCached(w, r, sh, page.Payload, cacheMeta{
		etag: page.ETag, fetchedAt: page.FetchedAt, cached: page.Cached, stale: page.Stale,
	})
}

// SECURITY: an unrecognised parameter is refused rather than ignored, so a typo cannot silently serve every row of the tab the caller meant to filter.
func rowFilterOf(r *http.Request) (filter sheet.RowFilter, filtered bool, err error) {
	query := r.URL.Query()
	for name := range query {
		if !recognisedQueryParam(name) {
			return sheet.RowFilter{}, false, &UnknownQueryParamError{Param: name}
		}
	}
	filter = sheet.RowFilter{
		Where:       query[whereParam],
		Sort:        query[sortParam],
		Limit:       query.Get(limitParam),
		Cursor:      query.Get(cursorParam),
		IfNoneMatch: r.Header.Get("If-None-Match"),
	}
	// SECURITY: ?sort= joins this disjunction, not only the allow-list — recognising it without it would
	// serve the whole unsorted blob under the unfiltered ETag, a 200 that looks right.
	filtered = len(filter.Where) > 0 || query.Has(sortParam) ||
		query.Has(limitParam) || query.Has(cursorParam)
	return filter, filtered, nil
}

// NOTE: i18n.QueryParam is consumed by the middleware in front of the mount, so it reaches here and is not the caller's mistake.
func recognisedQueryParam(name string) bool {
	switch name {
	case whereParam, sortParam, limitParam, cursorParam, i18n.QueryParam:
		return true
	default:
		return false
	}
}

// NOTE: a relative URI-reference, which RFC 8288 allows: StripPrefix has already taken the mount prefix off r.URL.Path, and an absolute URL would need a forwarded host this handler has no reason to trust.
func nextPageLink(u *url.URL, cursor string) string {
	query := u.Query()
	query.Set(cursorParam, cursor)
	return "<?" + query.Encode() + `>; rel="next"`
}

func (h *sheetHandler) rowByID(w http.ResponseWriter, r *http.Request) {
	// SECURITY: resolve then authorize, as rows does.
	r, sc, err := h.resolve(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	r, aErr := h.allowRead(r, sc)
	if aErr != nil {
		h.fail(w, r, aErr)
		return
	}
	row, err := h.reader.RowByID(r.Context(), sc.sheet, r.PathValue("id"))
	if err != nil {
		h.fail(w, r, maskPublicDisabled(err))
		return
	}
	h.writeCached(w, r, sc.sheet, row.Payload, cacheMeta{
		etag: row.ETag, fetchedAt: row.FetchedAt, cached: row.Cached, stale: row.Stale,
	})
}

// NOTE: answered from the projection and the sheets row, so polling it costs no Google read.
func (h *sheetHandler) capabilities(w http.ResponseWriter, r *http.Request) {
	// SECURITY: resolve then authorize, as rows does.
	r, sc, err := h.resolve(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	r, aErr := h.allowRead(r, sc)
	if aErr != nil {
		h.fail(w, r, aErr)
		return
	}
	info, err := h.inspector.TableInfo(r.Context(), sc.sheet)
	if err != nil {
		h.fail(w, r, maskPublicDisabled(err))
		return
	}
	h.writeJSON(w, r, http.StatusOK, info)
}

func (h *sheetHandler) purge(w http.ResponseWriter, r *http.Request) {
	// SECURITY: resolve then authorize, for the same reason as rows.
	r, sc, err := h.resolve(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	r, aErr := h.authorize(r, sc, authn.ScopeCachePurge)
	if aErr != nil {
		h.fail(w, r, aErr)
		return
	}
	if pErr := h.purger.PurgeCache(r.Context(), sc.sheet.ID); pErr != nil {
		h.fail(w, r, pErr)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *sheetHandler) unknown(w http.ResponseWriter, r *http.Request) {
	h.fail(w, r, &SheetNotFoundError{})
}

// NOTE: the scoped request replaces the unscoped one, so a later r.Context() cannot be the wrong scope.
func (h *sheetHandler) resolve(r *http.Request) (*http.Request, sheetScope, error) {
	ctx, sc, err := h.resolver.resolve(r.Context(), r.PathValue("org"), r.PathValue("project"), r.PathValue("slug"))
	if err != nil {
		h.judgeOnMiss(r, err)
		return r, sheetScope{}, err
	}
	return r.WithContext(ctx), sc, nil
}

func (h *sheetHandler) resolveProject(r *http.Request) (*http.Request, sheetProjectScope, error) {
	ctx, sc, err := h.resolver.resolveProject(r.Context(), r.PathValue("org"), r.PathValue("project"))
	if err != nil {
		h.judgeOnMiss(r, err)
		return r, sheetProjectScope{}, err
	}
	return r.WithContext(ctx), sc, nil
}

// SECURITY: a credential that skipped the anonymous charge is still judged on a missed path, so a junk one spends the failed-credential budget; the answer stays the same not-found.
func (h *sheetHandler) judgeOnMiss(r *http.Request, err error) {
	raw := credentialOf(r)
	if raw == "" || !IsSheetNotFoundError(err) {
		return
	}
	if v, ok := r.Context().Value(verifiedKey{}).(verifiedToken); ok && v.raw == raw {
		return
	}
	_, _ = h.authz.Authenticate(r.Context(), raw)
}

func (h *sheetHandler) allowRead(r *http.Request, sc sheetScope) (*http.Request, error) {
	if sc.sheet.Visibility != sheet.VisibilityPublic {
		return h.authorize(r, sc, authn.ScopeSheetsRead)
	}
	// SECURITY: the capability gates the read, not only the create, so a sheet published while it was on stops serving once it is off.
	if !h.caps.PublicSheets {
		return r, &SheetNotFoundError{cause: publicDisabled()}
	}
	if h.public == nil || credentialOf(r) == "" {
		return r, nil
	}
	return r, h.public(r)
}

// SECURITY: every refusal becomes the shared SheetNotFoundError, so a key for another project, a key missing the scope, a key not granted this sheet and a slug that does not exist are one indistinguishable answer.
func (h *sheetHandler) authorize(r *http.Request, sc sheetScope, scopeName string) (*http.Request, error) {
	ctx, _, err := h.authz.Authorize(r.Context(), credentialOf(r), scopeName, sc.orgID, sc.projectID, sc.sheet.ID)
	if err != nil {
		return r, refusal(err)
	}
	return r.WithContext(ctx), nil
}

// SECURITY: X-API-Key carries keys alone; a JWT sent there is refused as if no credential came.
func credentialOf(r *http.Request) string {
	raw := authn.CredentialFrom(r)
	if r.Header.Get("Authorization") == "" && (authn.Scheme{}).Looks(raw) == authn.ShapeJWT {
		return ""
	}
	return raw
}

// SECURITY: an outage, a rate limit and a valid credential whose holder is refused, such as a suspended person, are the only answers that are not the masked not-found.
func refusal(err error) error {
	if ae, ok := apperror.AsAppError(err); ok && authn.IsRefusedError(err) {
		return ae
	}
	if ratelimit.IsLimitedError(err) {
		return err
	}
	if authn.IsUnavailableError(err) {
		return apperror.New(
			apperror.CodeTokenUnavailable,
			authn.UnavailableMessage,
			codes.Unavailable,
			&apperrorv1.ErrorDetail{Code: apperror.CodeTokenUnavailable},
		).WithCause(err)
	}
	return &SheetNotFoundError{cause: err}
}

// SECURITY: a route naming no sheet authorizes project-wide, and the authorizer refuses a resource-restricted key there — a key granted specific sheets cannot use the tabs routes at all.
func (h *sheetHandler) authorizeProject(r *http.Request, sc sheetProjectScope, scopeName string) (*http.Request, error) {
	ctx, _, err := h.authz.AuthorizeProject(r.Context(), credentialOf(r), scopeName, sc.orgID, sc.projectID)
	if err != nil {
		return r, refusal(err)
	}
	return r.WithContext(ctx), nil
}

func (h *sheetHandler) writeRows(w http.ResponseWriter, r *http.Request, sh *sheet.Sheet, rows sheet.Rows) {
	// The snapshot's stored bytes are what ETag hashes, so serving them verbatim keeps the two in step.
	body := rows.Payload
	if body == nil {
		body = []byte("[]")
		if rows.Values != nil {
			marshaled, err := json.Marshal(rows.Values)
			if err != nil {
				h.fail(w, r, err)
				return
			}
			body = marshaled
		}
	}
	h.writeCached(w, r, sh, body, cacheMeta{
		etag: rows.ETag, fetchedAt: rows.FetchedAt, cached: rows.Cached, stale: rows.Stale,
	})
}

type cacheMeta struct {
	etag      string
	fetchedAt time.Time
	cached    bool
	stale     bool
}

func (h *sheetHandler) writeCached(
	w http.ResponseWriter, r *http.Request, sh *sheet.Sheet, body []byte, meta cacheMeta,
) {
	head := w.Header()
	head.Set("Content-Type", "application/json; charset=utf-8")
	head.Set("Cache-Control", cacheControl(sh, h.defaultTTL))
	if meta.etag != "" {
		head.Set("ETag", strconv.Quote(meta.etag))
	}
	if meta.cached && !meta.fetchedAt.IsZero() {
		head.Set("Age", strconv.Itoa(ageSeconds(meta.fetchedAt)))
	}
	if meta.stale {
		head.Set(StaleHeader, "true")
	}

	if meta.etag != "" && sheetMatchesETag(r.Header.Get("If-None-Match"), meta.etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

type sheetErrorEnvelope struct {
	Error sheetErrorBody `json:"error"`
}

type sheetErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (h *sheetHandler) fail(w http.ResponseWriter, r *http.Request, err error) {
	ae, ok := apperror.AsAppError(err)
	if !ok {
		ae, ok = apperror.Deadline(err)
	}
	if !ok {
		ae = apperror.New(apperror.CodeUnexpectedError, "An unexpected error occurred", codes.Internal)
	}
	status := ae.HTTPStatus()
	level, msg := slog.LevelInfo, "dataplane: request refused"
	if status >= http.StatusInternalServerError {
		level, msg = slog.LevelError, "dataplane: request failed"
	}
	// NOTE: a masked 404 names its reason here and nowhere else.
	h.log.Log(r.Context(), level, msg,
		"method", r.Method, "path", r.URL.Path, "code", ae.Code(), "err", err)
	body, _ := json.Marshal(sheetErrorEnvelope{Error: sheetErrorBody{Code: ae.Code(), Message: ae.Message()}})
	head := w.Header()
	if le, ok := ratelimit.AsLimitedError(err); ok {
		head.Set("Retry-After", strconv.Itoa(le.RetryAfterSeconds()))
	}
	head.Set("Content-Type", "application/json; charset=utf-8")
	head.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func cacheControl(sh *sheet.Sheet, defaultTTL time.Duration) string {
	directive := "private"
	if sh.Visibility == sheet.VisibilityPublic {
		directive = "public"
	}
	ttl := sh.CacheTTL
	if ttl <= 0 {
		ttl = defaultTTL
	}
	secs := int64(0)
	if ttl > 0 {
		secs = int64(ttl.Seconds())
	}
	return directive + ", max-age=" + strconv.FormatInt(secs, 10)
}

func ageSeconds(fetchedAt time.Time) int {
	age := int(time.Since(fetchedAt).Seconds())
	if age < 0 {
		return 0
	}
	return age
}

// NOTE: the sheet package owns the comparison, so If-None-Match here and If-Match inside the write lock cannot read one tag differently.
func sheetMatchesETag(header, etag string) bool {
	return sheet.MatchesETag(header, etag)
}
