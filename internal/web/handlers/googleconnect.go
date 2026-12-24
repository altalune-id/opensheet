package handlers

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/google/uuid"

	"altalune.id/opensheet/gworkspace"
	"altalune.id/opensheet/internal/credential"
	"altalune.id/opensheet/internal/i18n"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/project"
	"altalune.id/opensheet/internal/web"
	"altalune.id/opensheet/internal/web/templates"
)

// NOTE: cannot sit under a project because Google requires an exact-match redirect URI, so the tenant travels in a signed state.
const googlePickerPath = "/credentials/google/picker"

// https://developers.google.com/workspace/sheets/api/scopes
const driveFileScope = "https://www.googleapis.com/auth/drive.file"

// PickerStateError reports a Picker state that is missing, tampered with or malformed.
type PickerStateError struct{}

func (*PickerStateError) Error() string { return "web: picker state invalid" }

// IsPickerStateError reports whether err is a PickerStateError.
func IsPickerStateError(err error) bool {
	var target *PickerStateError
	return errors.As(err, &target)
}

// DriveFileNotGrantedError reports a Google consent that dropped the drive.file scope.
type DriveFileNotGrantedError struct{}

func (*DriveFileNotGrantedError) Error() string {
	return "web: google grant is missing the drive.file scope"
}

// IsDriveFileNotGrantedError reports whether err is a DriveFileNotGrantedError.
func IsDriveFileNotGrantedError(err error) bool {
	var target *DriveFileNotGrantedError
	return errors.As(err, &target)
}

// GoogleConnectHandler owns the fixed Google callback and the Picker page.
type GoogleConnectHandler struct {
	Deps
	Credentials *credential.Service
	Connect     *credential.ConnectWorkflow
}

// NewGoogleConnectHandler wires the handler.
func NewGoogleConnectHandler(d Deps, projects *project.Service, credentials *credential.Service, connect *credential.ConnectWorkflow) *GoogleConnectHandler {
	d.Projects = projects
	return &GoogleConnectHandler{Deps: d, Credentials: credentials, Connect: connect}
}

type pickerState struct {
	Org          string `json:"org"`
	Project      string `json:"project"`
	CredentialID string `json:"credential_id"`
}

// PickerStateFor signs the org, project and credential the Picker page will act on. SECURITY: the state names a tenant, it does not grant one — the page re-checks membership through RequireProject.
func PickerStateFor(secret []byte, orgSlug, projectSlug string, credentialID uuid.UUID) string {
	raw, err := json.Marshal(pickerState{Org: orgSlug, Project: projectSlug, CredentialID: credentialID.String()})
	if err != nil {
		return ""
	}
	return web.SignCookie(secret, base64.RawURLEncoding.EncodeToString(raw))
}

func decodePickerState(secret []byte, signed string) (pickerState, error) {
	value, err := web.VerifyCookie(secret, signed)
	if err != nil {
		return pickerState{}, &PickerStateError{}
	}
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return pickerState{}, &PickerStateError{}
	}
	var st pickerState
	if err := json.Unmarshal(raw, &st); err != nil {
		return pickerState{}, &PickerStateError{}
	}
	if st.Org == "" || st.Project == "" {
		return pickerState{}, &PickerStateError{}
	}
	return st, nil
}

// GetCallback completes a Google consent and returns the browser to where the connect started.
func (h *GoogleConnectHandler) GetCallback(w http.ResponseWriter, r *http.Request) {
	if !h.Caps.GoogleConnect {
		h.googleError(w, r, "", http.StatusNotFound, "google.error.failed_title", "google.error.not_configured")
		return
	}
	p, _, ok := h.RequireSignedIn(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	state := q.Get("state")
	target, err := h.Connect.Target(state)
	if err != nil {
		h.LogErr("web google connect: state", err)
		h.googleError(w, r, "", http.StatusBadRequest, "google.error.state_expired_title", "google.error.state_expired_body", err)
		return
	}
	if target.UserID != p.UserID {
		h.LogErr("web google connect: state", errors.New("connect state was issued to another user"))
		h.googleError(w, r, "", http.StatusBadRequest, "google.error.state_expired_title", "google.error.state_expired_body")
		return
	}
	back, ok := h.stillMember(w, r, p, target)
	if !ok {
		return
	}
	if err := checkDriveFileGranted(q.Get("scope")); err != nil {
		h.googleError(w, r, back, http.StatusBadRequest, "google.error.scope_title", "google.error.scope_body")
		return
	}
	c, err := h.Connect.Complete(r.Context(), q.Get("code"), state, p.UserID)
	if err != nil {
		if msg, ok := h.limitMessage(r.Context(), err); ok {
			h.googleErrorText(w, r, back, http.StatusUnprocessableEntity, "google.error.failed_title", msg, err)
			return
		}
		h.LogErr("web google connect: complete", err)
		h.googleError(w, r, back, connectStatus(err), "google.error.failed_title", connectMessageKey(err), err)
		return
	}
	http.Redirect(w, r, withConnected(ResolveReturnTo(h.Cfg.HTTP.BasePath, target.ReturnTo), c.ID), http.StatusSeeOther) //nolint:gosec // G710: destination sanitized via ResolveReturnTo → SanitizeReturnTo
}

func withConnected(dest string, credID uuid.UUID) string {
	u, err := url.Parse(dest)
	if err != nil {
		return dest
	}
	q := u.Query()
	q.Set("connected", credID.String())
	u.RawQuery = q.Encode()
	return u.String()
}

// SECURITY: a connect may only land in a project of an org the signed-in user still belongs to, the same gate RequireProject applies when the connect starts. The returned back path comes only from that verified project.
func (h *GoogleConnectHandler) stillMember(w http.ResponseWriter, r *http.Request, p session.Principal, target credential.ConnectTarget) (string, bool) {
	ctx, err := h.Authz.Bind(r.Context(), p, tenant.Context{OrgID: target.OrgID, UserID: target.UserID})
	if err != nil {
		h.bindFailed(w, r, err)
		return "", false
	}
	proj, err := h.Projects.ByID(ctx, target.ProjectID)
	if err != nil || proj.OrgID != target.OrgID || !session.PrincipalFrom(ctx).ReachesProject(target.OrgID, target.ProjectID) {
		h.googleError(w, r, "", http.StatusNotFound, "google.error.project_missing_title", "google.error.project_missing_body", err)
		return "", false
	}
	o, err := h.Orgs.ByID(ctx, target.OrgID)
	if err != nil {
		return "", true
	}
	return projectPath(o.Slug, proj.Slug, "/credentials"), true
}

// GetPicker renders the Google Picker for a connected account.
func (h *GoogleConnectHandler) GetPicker(w http.ResponseWriter, r *http.Request) {
	if !h.Caps.GooglePicker {
		h.googleError(w, r, "", http.StatusNotFound, "google.error.picker_unavailable_title", "google.error.picker_not_configured")
		return
	}
	st, err := decodePickerState(h.Key(web.PurposeGooglePicker), r.URL.Query().Get("state"))
	if err != nil {
		h.googleError(w, r, "", http.StatusBadRequest, "google.error.bad_picker_link_title", "google.error.bad_picker_link")
		return
	}
	sc, ok := h.requireProjectSlugs(w, r, st.Org, st.Project)
	if !ok {
		return
	}
	if authz.SupportVisit(sc.req.Context()) {
		h.googleError(w, sc.req, sc.credentialsPath(), http.StatusForbidden, "errors.not_allowed.title", "authz.support_hidden", &authz.SupportHiddenError{})
		return
	}
	credID, err := uuid.Parse(st.CredentialID)
	if err != nil {
		h.googleError(w, sc.req, sc.credentialsPath(), http.StatusBadRequest, "google.error.bad_picker_link_title", "google.error.bad_picker_link")
		return
	}
	c, token, ok := h.browserToken(w, sc, credID)
	if !ok {
		return
	}
	widenCSP(w.Header(), googlePickerCSP())
	w.Header().Set("Cache-Control", "no-store")
	Render(w, sc.req, templates.GooglePickerLayout(
		h.LayoutForProject(sc.req, "Pick a spreadsheet", sc.org.Slug, sc.project, "spreadsheets"),
		templates.GooglePickerView{
			ProjectSlug:  sc.project.Slug,
			APIKey:       h.Cfg.Google.Picker.APIKey,
			AppID:        gworkspace.ProjectNumber(h.Cfg.Google.OAuth.ClientID),
			AccessToken:  token,
			Email:        c.GoogleAccountEmail,
			CredentialID: c.ID.String(),
		},
	))
}

// Register wires the two fixed Google routes onto mux.
func (h *GoogleConnectHandler) Register(mux web.Mux) {
	mux.HandleFunc("GET /credentials/google/callback", h.GetCallback)
	mux.HandleFunc("GET /credentials/google/picker", h.GetPicker)
}

// SECURITY: only a google_oauth grant is eligible — a service-account token would let the browser act as the service account.
func (h *GoogleConnectHandler) browserToken(w http.ResponseWriter, sc ProjectScope, credID uuid.UUID) (*credential.Credential, string, bool) {
	c, err := h.Credentials.ByID(sc.req.Context(), credID)
	if err != nil {
		h.googleError(w, sc.req, sc.credentialsPath(), http.StatusNotFound, "google.error.credential_missing_title", "google.error.credential_missing_body", err)
		return nil, "", false
	}
	if c.Kind != credential.KindGoogleOAuth {
		h.googleError(w, sc.req, sc.credentialsPath(), http.StatusConflict, "google.error.not_google_account_title", "google.error.not_google_account")
		return nil, "", false
	}
	if !h.refuseNonConnector(w, sc, c) {
		return nil, "", false
	}
	ts, err := h.Credentials.TokenSourceFor(sc.req.Context(), credID, driveFileScope)
	if credential.IsReauthNeededError(err) {
		h.googleError(w, sc.req, sc.credentialsPath(), http.StatusConflict, "credentials.status_reauth", "google.error.reauth", err)
		return nil, "", false
	}
	if err != nil {
		h.LogErr("web google picker: token source", err)
		h.googleError(w, sc.req, sc.credentialsPath(), http.StatusBadGateway, "google.error.unreachable_title", connectMessageKey(err), err)
		return nil, "", false
	}
	token, err := ts.Token()
	if err != nil {
		h.LogErr("web google picker: token", err)
		if gworkspace.IsAuthExpiredError(gworkspace.Translate(err, "")) {
			if _, mErr := h.Credentials.MarkReauthNeeded(sc.req.Context(), credID); mErr != nil {
				h.LogErr("web google picker: mark reauth needed", mErr)
			}
			h.googleError(w, sc.req, sc.credentialsPath(), http.StatusConflict, "credentials.status_reauth", "google.error.reauth")
			return nil, "", false
		}
		h.googleError(w, sc.req, sc.credentialsPath(), http.StatusBadGateway, "google.error.unreachable_title", "google.error.unreachable")
		return nil, "", false
	}
	return c, token.AccessToken, true
}

//i18n:use picker.not_connector

func (d Deps) refuseNonConnector(w http.ResponseWriter, sc ProjectScope, c *credential.Credential) bool {
	if credential.UsableBy(sc.req.Context(), c) == nil {
		return true
	}
	d.googleError(w, sc.req, sc.credentialsPath(), http.StatusForbidden, "google.error.not_connector_title", "picker.not_connector")
	return false
}

// NOTE: an absent granted-scopes parameter is not a refusal, so a change in Google's response shape cannot become a total connect outage.
func checkDriveFileGranted(raw string) error {
	granted := strings.Fields(raw)
	if len(granted) == 0 || slices.Contains(granted, driveFileScope) {
		return nil
	}
	return &DriveFileNotGrantedError{}
}

func connectStatus(err error) int {
	switch {
	case credential.IsStateInvalidError(err), credential.IsNoRefreshTokenError(err):
		return http.StatusBadRequest
	case credential.IsNotConfiguredError(err):
		return http.StatusNotFound
	}
	return http.StatusBadGateway
}

func connectMessageKey(err error) string {
	switch {
	case credential.IsStateInvalidError(err):
		return "google.error.state_expired_body"
	case credential.IsNoRefreshTokenError(err):
		return "google.error.no_refresh"
	case credential.IsNotConfiguredError(err):
		return "google.error.not_configured"
	case credential.IsReauthNeededError(err):
		return "google.error.reauth"
	}
	return "google.error.rejected"
}

//i18n:use google.error.*

func (d Deps) googleError(w http.ResponseWriter, r *http.Request, back string, status int, titleKey, bodyKey string, cause ...error) {
	d.googleErrorText(w, r, back, status, titleKey, i18n.TranslatorFrom(r.Context()).T(bodyKey), cause...)
}

func (d Deps) googleErrorText(w http.ResponseWriter, r *http.Request, back string, status int, titleKey, message string, cause ...error) {
	tr := i18n.TranslatorFrom(r.Context())
	view := templates.ErrorView{Status: status, Title: tr.T(titleKey), Message: message, Code: ErrorRef(cause...)}
	if back != "" {
		view.BackLabel, view.BackHref = tr.T("google.error.back"), web.Path(d.Cfg.HTTP.BasePath, back)
	}
	d.renderError(w, r, view)
}

func (sc ProjectScope) credentialsPath() string {
	return projectPath(sc.org.Slug, sc.project.Slug, "/credentials")
}
