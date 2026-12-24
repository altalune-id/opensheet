package handlers_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"altalune.id/opensheet/gworkspace"
	"altalune.id/opensheet/gworkspace/gsheet"
	"altalune.id/opensheet/internal/apikey"
	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/credential"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/capabilities"
	"altalune.id/opensheet/internal/platform/sealer"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/project"
	"altalune.id/opensheet/internal/sheet"
	"altalune.id/opensheet/internal/spreadsheet"
	"altalune.id/opensheet/internal/testutil/fakes"
	"altalune.id/opensheet/internal/web"
	"altalune.id/opensheet/internal/web/handlers"
	"altalune.id/opensheet/internal/web/middleware"
)

const (
	testFileID      = "1AbCdEfGhIjKlMnOpQrStUvWxYz0123456789"
	testAccessToken = "picker-access-token"
	testPickerKey   = "picker-api-key"
	testProjectNum  = "160924975100"
	testClientID    = testProjectNum + "-38kk88psfv2g410jmjve6nkvp5neg732.apps.googleusercontent.com"
	serviceAccount  = `{"type":"service_account","project_id":"p","private_key_id":"k",` +
		`"private_key":"-----BEGIN PRIVATE KEY-----\nnot-a-real-key\n-----END PRIVATE KEY-----\n",` +
		`"client_email":"sa@p.iam.gserviceaccount.com","client_id":"1","token_uri":"https://oauth2.googleapis.com/token"}`
)

//nolint:gochecknoglobals // one RSA key per test binary; generating one per fixture would cost ~100ms each.
var testSAKey = sync.OnceValues(func() (string, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", err
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), nil
})

// NOTE: the serviceAccount const's key does not parse, so a credential sealed with it cannot mint a token — publish reads the tab and needs one that can.
func testServiceAccount(t *testing.T, tokenURL string) string {
	t.Helper()
	key, err := testSAKey()
	require.NoError(t, err)
	raw, err := json.Marshal(map[string]string{
		"type":           "service_account",
		"project_id":     "p",
		"private_key_id": "k",
		"private_key":    key,
		"client_email":   "sa@p.iam.gserviceaccount.com",
		"client_id":      "1",
		"token_uri":      tokenURL,
	})
	require.NoError(t, err)
	return string(raw)
}

type sheetsFixture struct {
	*handlerFixture
	Caps       capabilities.Capabilities
	Sealer     sealer.Sealer
	CredStore  *fakes.Credential
	Creds      *credential.Service
	SprdStore  *fakes.Spreadsheet
	Sprds      *spreadsheet.Service
	SheetStore *fakes.Sheet
	Sheets     *sheet.Service
	Snaps      *fakes.SheetSnapshots
	Sources    *fakes.SheetSources
	Read       *sheet.ReadWorkflow
	Fix        *sheet.FixWorkflow
	Connect    *credential.ConnectWorkflow
	KeyStore   *fakes.APIKey
	Keys       *apikey.Service
	Google     *fakeSheetsAPI
	Org        *org.Org
	Project    *project.Project
	Principal  session.Principal
}

type publicCaps bool

func (c publicCaps) PublicSheetsEnabled() bool { return bool(c) }

type readScopedTokens struct{ svc *credential.Service }

func (t readScopedTokens) TokenSourceFor(ctx context.Context, id uuid.UUID) (oauth2.TokenSource, error) {
	return t.svc.TokenSourceFor(ctx, id, gsheet.ScopeReadOnly)
}

type writeScopedTokens struct{ svc *credential.Service }

func (t writeScopedTokens) TokenSourceFor(ctx context.Context, id uuid.UUID) (oauth2.TokenSource, error) {
	return t.svc.TokenSourceFor(ctx, id, gsheet.ScopeReadWrite)
}

func newSheetsFixture(t *testing.T, tweak ...func(*capabilities.Capabilities)) *sheetsFixture {
	t.Helper()
	base := newFixture(t)
	caps := capabilities.Capabilities{
		LocalIdentity: true,
		GoogleConnect: true,
		GooglePicker:  true,
		PublicSheets:  true,
	}
	for _, fn := range tweak {
		fn(&caps)
	}
	base.Cfg.Google.Picker.APIKey = testPickerKey
	base.Cfg.Google.OAuth.ClientID = testClientID

	google := newFakeSheetsAPI(t)
	clients := func(ctx context.Context, ts oauth2.TokenSource) (*gsheet.Client, error) {
		return gsheet.New(ctx, ts, gworkspace.WithBaseURL(google.url))
	}
	writers := func(ctx context.Context, ts oauth2.TokenSource) (*gsheet.Writer, error) {
		return gsheet.NewWriter(ctx, ts, gworkspace.WithBaseURL(google.url))
	}

	sl := testSealer(t)
	credStore := fakes.NewCredential()
	creds := credential.NewService(credStore, discardLogger(), passthroughUnexpected(), sl,
		credential.WithGoogleOAuth(testOAuthConfig(google.tokenURL)))

	sprdStore := fakes.NewSpreadsheet()
	sprds := spreadsheet.NewService(sprdStore, discardLogger(), passthroughUnexpected(),
		readScopedTokens{svc: creds}, clients,
		writeScopedTokens{svc: creds}, writers, spreadsheet.WithBindGuard(creds))

	snaps := fakes.NewSheetSnapshots()
	sheetStore := fakes.NewSheet()
	sources := fakes.NewSheetSources()
	publish := sheet.NewPublishWorkflow(sources, readScopedTokens{svc: creds}, fakes.NewSheetReauthers(), clients,
		discardLogger(), passthroughUnexpected())
	sheets := sheet.NewService(sheetStore, discardLogger(), passthroughUnexpected(),
		publicCaps(caps.PublicSheets), snaps, sheet.NewMemoryIdempotencyStore(), publish)

	read := sheet.NewReadWorkflow(snaps, fakes.NewSheetRows(), sources, readScopedTokens{svc: creds}, fakes.NewSheetReauthers(), clients,
		publicCaps(caps.PublicSheets), 30*time.Second, 1<<20, 0, 0, discardLogger(), passthroughUnexpected())
	fix := sheet.NewFixWorkflow(sources, writeScopedTokens{svc: creds}, fakes.NewSheetReauthers(), writers,
		discardLogger(), passthroughUnexpected())

	connector, err := gworkspace.NewConnector(testOAuthConfig(google.tokenURL), nil)
	require.NoError(t, err)
	connect := credential.NewConnectWorkflow(credStore, sl, connector,
		base.Deps.Key(web.PurposeGoogleConnect), nil, discardLogger(), passthroughUnexpected())

	keyStore := fakes.NewAPIKey()
	keys := apikey.NewService(keyStore, apikey.Scheme{}, base.Orgs, projectCatalog{svc: base.Projects}, discardLogger(), passthroughUnexpected())

	base.Deps.Caps = caps
	uid := uuid.New()
	o := base.seedOrg(t, "acme", uid)
	proj, err := base.Projects.Create(setTenant(context.Background(), o.ID, uid), o.ID, "default", "Default")
	require.NoError(t, err)

	return &sheetsFixture{
		handlerFixture: base,
		Caps:           caps,
		Sealer:         sl,
		CredStore:      credStore,
		Creds:          creds,
		SprdStore:      sprdStore,
		Sprds:          sprds,
		SheetStore:     sheetStore,
		Sheets:         sheets,
		Snaps:          snaps,
		Sources:        sources,
		Read:           read,
		Fix:            fix,
		Connect:        connect,
		KeyStore:       keyStore,
		Keys:           keys,
		Google:         google,
		Org:            o,
		Project:        proj,
		Principal:      session.Principal{UserID: uid, ActiveOrgID: o.ID, ActiveProjectID: proj.ID},
	}
}

func testSealer(t *testing.T) sealer.Sealer {
	t.Helper()
	key, err := sealer.ParseKey(strings.Repeat("ab", 32))
	require.NoError(t, err)
	sl, err := sealer.New(key)
	require.NoError(t, err)
	return sl
}

func testOAuthConfig(tokenURL string) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     "client-id.apps.googleusercontent.com",
		ClientSecret: "client-secret",
		RedirectURL:  "http://localhost/credentials/google/callback",
		Scopes:       gworkspace.Scopes(),
		Endpoint: oauth2.Endpoint{
			AuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
			TokenURL: tokenURL,
		},
	}
}

func (f *sheetsFixture) ctx() context.Context {
	return setTenantProject(context.Background(), f.Org.ID, f.Project.ID, f.Principal.UserID)
}

func (f *sheetsFixture) path(suffix string) string {
	return "/orgs/" + f.Org.Slug + "/projects/" + f.Project.Slug + suffix
}

func (f *sheetsFixture) dataURL(slug string) string {
	return strings.TrimRight(f.Cfg.HTTP.BaseURL, "/") +
		web.DataPath(f.Cfg.HTTP.BasePath, f.Org.Slug, f.Project.Slug, slug)
}

func (f *sheetsFixture) mux(t *testing.T) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	handlers.NewCredentialHandler(f.Deps, f.Projects, f.Creds, f.Connect).Register(mux)
	handlers.NewSpreadsheetHandler(f.Deps, f.Projects, f.Sprds, f.Creds).Register(mux)
	handlers.NewSheetHandler(f.Deps, f.Projects, f.Sheets, f.Sprds, f.Creds, f.Read, f.Fix, f.Keys).Register(mux)
	handlers.NewGoogleConnectHandler(f.Deps, f.Projects, f.Creds, f.Connect).Register(mux)
	return mux
}

func (f *sheetsFixture) do(t *testing.T, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	f.mux(t).ServeHTTP(rec, f.authedRequest(t, method, target, body, f.Principal))
	return rec
}

func (f *sheetsFixture) seedCredential(t *testing.T, kind credential.Kind, name string) *credential.Credential {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	secret := []byte(testServiceAccount(t, f.Google.tokenURL))
	if kind == credential.KindGoogleOAuth {
		secret = []byte("1//refresh-token")
	}
	box, err := f.Sealer.Seal(secret, credential.SealAAD(f.Org.ID, f.Project.ID, id))
	require.NoError(t, err)
	c, err := credential.New(id, f.Org.ID, f.Project.ID, f.Principal.UserID, name, kind, "sa@example.com", box)
	require.NoError(t, err)
	f.CredStore.Seed(c)
	return c
}

func (f *sheetsFixture) seedSpreadsheet(t *testing.T, credID uuid.UUID) *spreadsheet.Spreadsheet {
	t.Helper()
	sp, err := spreadsheet.New(f.Org.ID, f.Project.ID, credID, testFileID, "Q1 Report")
	require.NoError(t, err)
	require.NoError(t, f.SprdStore.Save(context.Background(), sp))
	f.Sources.Set(sp.ID, sheet.Source{GoogleFileID: sp.GoogleFileID, CredentialID: credID})
	return sp
}

func (f *sheetsFixture) seedSheet(t *testing.T, sprdID uuid.UUID, slug string, vis sheet.Visibility) *sheet.Sheet {
	t.Helper()
	sh, err := f.Sheets.Create(f.ctx(), sheet.CreateRequest{SpreadsheetID: sprdID, Slug: slug, Visibility: vis})
	require.NoError(t, err)
	return sh
}

func (f *sheetsFixture) seedWritableSheet(t *testing.T, sprdID uuid.UUID, slug string) *sheet.Sheet {
	t.Helper()
	sh, err := f.Sheets.Create(f.ctx(), sheet.CreateRequest{
		SpreadsheetID: sprdID, Slug: slug, Visibility: sheet.VisibilityKey, Writable: true,
	})
	require.NoError(t, err)
	return sh
}

type fakeSheetsAPI struct {
	mu           sync.Mutex
	rowsBody     string
	rowsStatus   int
	updateBody   string
	updateStatus int
	metaStatus   int
	tabs         []string
	noRefresh    bool
	tokenError   string
	tokenHits    int
	writes       []sheetWrite

	url      string
	tokenURL string
}

type sheetWrite struct {
	url  string
	body string
}

func newFakeSheetsAPI(t *testing.T) *fakeSheetsAPI {
	t.Helper()
	f := &fakeSheetsAPI{
		rowsBody:     `{"values":[["id","name","qty"],["r1","apple","3"]]}`,
		rowsStatus:   http.StatusOK,
		updateBody:   `{}`,
		updateStatus: http.StatusOK,
		metaStatus:   http.StatusOK,
		tabs:         []string{"First", "Second"},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v4/spreadsheets/{file}/values/", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		body, status := f.rowsBody, f.rowsStatus
		if r.Method == http.MethodPut {
			raw, _ := io.ReadAll(r.Body)
			f.writes = append(f.writes, sheetWrite{url: r.URL.String(), body: string(raw)})
			body, status = f.updateBody, f.updateStatus
		}
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	})
	mux.HandleFunc("/v4/spreadsheets/{file}", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		status, tabs := f.metaStatus, slices.Clone(f.tabs)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		grids := make([]map[string]any, 0, len(tabs))
		for _, tab := range tabs {
			grids = append(grids, map[string]any{"properties": map[string]any{"title": tab}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"properties": map[string]any{"title": "Doc"},
			"sheets":     grids,
		})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		f.tokenHits++
		noRefresh, tokenError := f.noRefresh, f.tokenError
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if tokenError != "" {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": tokenError})
			return
		}
		payload := map[string]any{
			"access_token": testAccessToken,
			"token_type":   "Bearer",
			"expires_in":   3600,
			"scope":        strings.Join(gworkspace.Scopes(), " "),
			"id_token":     testIDToken(t, "connected@example.com"),
		}
		if !noRefresh {
			payload["refresh_token"] = "1//refresh-token"
		}
		_ = json.NewEncoder(w).Encode(payload)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	f.url = srv.URL
	f.tokenURL = srv.URL + "/token"
	return f
}

func (f *fakeSheetsAPI) setRows(body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rowsBody = body
}

func (f *fakeSheetsAPI) refuseTokens(code string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokenError = code
}

func (f *fakeSheetsAPI) refuseWrites() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updateStatus = http.StatusForbidden
	f.updateBody = `{"error":{"code":403,"message":"Request had insufficient authentication scopes."}}`
}

func (f *fakeSheetsAPI) writesReceived() []sheetWrite {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sheetWrite(nil), f.writes...)
}

func (f *fakeSheetsAPI) setTabs(tabs ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tabs = tabs
}

func (f *fakeSheetsAPI) breakGoogle() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rowsStatus, f.metaStatus = http.StatusInternalServerError, http.StatusInternalServerError
}

// NOTE: Google answers 404, not 403, for a document the drive.file grant never covered.
func (f *fakeSheetsAPI) hideDocument() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rowsStatus, f.metaStatus = http.StatusNotFound, http.StatusNotFound
}

func (f *fakeSheetsAPI) tokenCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tokenHits
}

func (f *fakeSheetsAPI) dropRefreshToken() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.noRefresh = true
}

func testIDToken(t *testing.T, email string) string {
	t.Helper()
	enc := func(v any) string {
		raw, err := json.Marshal(v)
		require.NoError(t, err)
		return base64.RawURLEncoding.EncodeToString(raw)
	}
	return enc(map[string]string{"alg": "RS256"}) + "." +
		enc(map[string]string{"email": email}) + ".not-a-signature"
}

func multipartServiceAccount(t *testing.T, name, payload string) (string, string) {
	t.Helper()
	var buf strings.Builder
	mw := multipart.NewWriter(&buf)
	require.NoError(t, mw.WriteField("name", name))
	part, err := mw.CreateFormFile("key", "sa.json")
	require.NoError(t, err)
	_, err = io.WriteString(part, payload)
	require.NoError(t, err)
	require.NoError(t, mw.Close())
	return buf.String(), mw.FormDataContentType()
}

func (f *sheetsFixture) upload(t *testing.T, name, payload string) *httptest.ResponseRecorder {
	t.Helper()
	body, contentType := multipartServiceAccount(t, name, payload)
	req := httptest.NewRequest(http.MethodPost, f.path("/credentials"), strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	req.AddCookie(&http.Cookie{Name: web.SessionCookieName, Value: f.seedSession(t, f.Principal)})
	req = req.WithContext(session.PrincipalInto(req.Context(), f.Principal))
	rec := httptest.NewRecorder()
	f.mux(t).ServeHTTP(rec, req)
	return rec
}

func TestOpensheetHandlers_UnauthRedirectToLogin(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	for _, target := range []string{"/credentials", "/spreadsheets", "/sheets"} {
		t.Run(target, func(t *testing.T) {
			rec := httptest.NewRecorder()
			f.mux(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, f.path(target), nil))
			assert.Equal(t, http.StatusSeeOther, rec.Code)
		})
	}
}

func TestOpensheetHandlers_UnknownProjectIs404(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	for _, target := range []string{"/credentials", "/spreadsheets", "/sheets"} {
		t.Run(target, func(t *testing.T) {
			rec := f.do(t, http.MethodGet, "/orgs/acme/projects/ghost"+target, "")
			assert.Equal(t, http.StatusNotFound, rec.Code)
		})
	}
}

func TestOpensheetHandlers_EmptyStates(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	cases := []struct{ target, marker string }{
		{"/credentials", `data-empty="credentials"`},
		{"/spreadsheets", `data-empty="spreadsheets"`},
		{"/sheets", `data-empty="sheets"`},
	}
	for _, tc := range cases {
		t.Run(tc.target, func(t *testing.T) {
			rec := f.do(t, http.MethodGet, f.path(tc.target), "")
			require.Equal(t, http.StatusOK, rec.Code)
			assert.Contains(t, rec.Body.String(), tc.marker)
			assert.NotRegexp(t, `<ul class="list[^"]*"[^>]*>\s*</ul>`, rec.Body.String(), "an empty list must not draw a bordered box")
		})
	}
}

func TestOpensheetHandlers_ProjectSidebarOmitsTodos(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	rec := f.do(t, http.MethodGet, f.path("/sheets"), "")
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	for _, want := range []string{"/credentials", "/spreadsheets", "/sheets", "/apikeys"} {
		assert.Contains(t, body, f.path(want), "the project sidebar must link every opensheet section")
	}
	for _, unmounted := range []string{"/todos", "/posts", "/categories", "/tags", "/webhooks"} {
		assert.NotContains(t, body, f.path(unmounted), "opensheet does not mount the template's %s module", unmounted)
	}
}

func TestCredentialHandler_UploadStoresAndReportsUnverified(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)

	rec := f.upload(t, "Prod service account", serviceAccount)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.Contains(t, body, `data-notice="credential-stored-unverified"`,
		"a stored key is unverified until the first read; the page must say so")
	assert.Contains(t, body, "Prod service account")

	items, err := f.Creds.List(f.ctx())
	require.NoError(t, err)
	require.Len(t, items, 1)
}

func TestCredentialHandler_UploadRejectsAPayloadThatIsNotAServiceAccountKey(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	rec := f.upload(t, "Broken", `{"type":"external_account"}`)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `data-error="credentials"`)

	items, err := f.Creds.List(f.ctx())
	require.NoError(t, err)
	assert.Empty(t, items)
}

func TestCredentialHandler_ListNeverRendersSealedMaterial(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	f.seedCredential(t, credential.KindServiceAccount, "Prod")

	rec := f.do(t, http.MethodGet, f.path("/credentials"), "")
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.NotContains(t, body, "BEGIN PRIVATE KEY")
	assert.NotContains(t, body, "private_key")
}

func TestCredentialHandler_Delete(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")

	rec := f.do(t, http.MethodPost, f.path("/credentials/"+c.ID.String()+"/delete"), "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	items, err := f.Creds.List(f.ctx())
	require.NoError(t, err)
	assert.Empty(t, items)
}

func TestCredentialHandler_DeleteRefusedWhileInUse(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	f.CredStore.DeleteFn = func(_ context.Context, id uuid.UUID) error {
		return &credential.InUseError{ID: id.String()}
	}

	rec := f.do(t, http.MethodPost, f.path("/credentials/"+c.ID.String()+"/delete"), "")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `data-error="credentials"`)
	assert.Contains(t, rec.Body.String(), "still uses this credential")
}

func TestCredentialHandler_ConnectGoogleIsGatedOnTheCapability(t *testing.T) {
	t.Parallel()
	on := newSheetsFixture(t)
	rec := on.do(t, http.MethodPost, on.path("/credentials/google/start"), "")
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Header().Get("Location"), "accounts.google.com")

	off := newSheetsFixture(t, func(c *capabilities.Capabilities) { c.GoogleConnect = false })
	rec = off.do(t, http.MethodPost, off.path("/credentials/google/start"), "")
	assert.Equal(t, http.StatusNotFound, rec.Code, "the server must refuse, not merely hide the button")

	page := off.do(t, http.MethodGet, off.path("/credentials"), "")
	require.Equal(t, http.StatusOK, page.Code)
	assert.NotContains(t, page.Body.String(), "/credentials/google/start")
	assert.Contains(t, page.Body.String(), `data-upload="service-account"`,
		"a deployment with no Google client must still be able to upload a service account")
}

func TestSpreadsheetHandler_RegisterAndEdit(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")

	form := url.Values{
		"credential_id":  {c.ID.String()},
		"google_file_id": {"https://docs.google.com/spreadsheets/d/" + testFileID + "/edit#gid=0"},
		"title":          {"Q1 Report"},
	}
	rec := f.doHTMX(t, http.MethodPost, f.path("/spreadsheets"), form.Encode())
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "Q1 Report", "a pasted Drive URL must register as its file id")

	items, err := f.Sprds.List(f.ctx())
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, testFileID, items[0].GoogleFileID)

	rec = f.do(t, http.MethodGet, f.path("/spreadsheets/"+items[0].ID.String()), "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), testFileID)

	rec = f.do(t, http.MethodPost, f.path("/spreadsheets/"+items[0].ID.String()),
		url.Values{"title": {"Q2 Report"}, "credential_id": {c.ID.String()}}.Encode())
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())

	updated, err := f.Sprds.ByID(f.ctx(), items[0].ID)
	require.NoError(t, err)
	assert.Equal(t, "Q2 Report", updated.Title)
}

func TestSpreadsheetHandler_WritableCheckboxRoundTrips(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	sp := f.seedSpreadsheet(t, c.ID)
	require.False(t, sp.Writable, "registration must not imply write permission")

	page := f.do(t, http.MethodGet, f.path("/spreadsheets/"+sp.ID.String()), "")
	require.Equal(t, http.StatusOK, page.Code, page.Body.String())
	assert.Contains(t, page.Body.String(), `data-spreadsheet-writable`)
	assert.NotRegexp(t, `<input data-spreadsheet-writable[^>]* checked`, page.Body.String())

	rec := f.do(t, http.MethodPost, f.path("/spreadsheets/"+sp.ID.String()),
		url.Values{"title": {sp.Title}, "credential_id": {c.ID.String()}, "writable": {"1"}}.Encode())
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())

	updated, err := f.Sprds.ByID(f.ctx(), sp.ID)
	require.NoError(t, err)
	require.True(t, updated.Writable, "the ticked checkbox must reach the aggregate")

	page = f.do(t, http.MethodGet, f.path("/spreadsheets/"+sp.ID.String()), "")
	require.Equal(t, http.StatusOK, page.Code)
	assert.Regexp(t, `<input data-spreadsheet-writable[^>]* checked`, page.Body.String(),
		"the detail page must render the checkbox ticked")

	list := f.do(t, http.MethodGet, f.path("/spreadsheets"), "")
	require.Equal(t, http.StatusOK, list.Code)
	assert.Contains(t, list.Body.String(), `data-spreadsheet-writable-badge`,
		"the registry must mark a writable document")

	rec = f.do(t, http.MethodPost, f.path("/spreadsheets/"+sp.ID.String()),
		url.Values{"title": {sp.Title}, "credential_id": {c.ID.String()}}.Encode())
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())

	cleared, err := f.Sprds.ByID(f.ctx(), sp.ID)
	require.NoError(t, err)
	assert.False(t, cleared.Writable, "an unticked checkbox must clear the flag")

	list = f.do(t, http.MethodGet, f.path("/spreadsheets"), "")
	require.Equal(t, http.StatusOK, list.Code)
	assert.NotContains(t, list.Body.String(), `data-spreadsheet-writable-badge`)
}

// NOTE: LayoutData.ProjectPath collapses to "/orgs" when no org is pinned, so a fragment without its own scope links nowhere.
func TestOpensheetHandlers_FragmentLinksStayProjectScoped(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	sp := f.seedSpreadsheet(t, c.ID)
	f.seedSheet(t, sp.ID, "q1", sheet.VisibilityKey)

	cases := []struct{ name, method, target, body string }{
		{"credentials", http.MethodPost, "/credentials", ""},
		{"spreadsheets", http.MethodPost, "/spreadsheets", url.Values{"credential_id": {c.ID.String()}}.Encode()},
		{"sheets", http.MethodPost, "/sheets", url.Values{"spreadsheet_id": {sp.ID.String()}}.Encode()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := f.doHTMX(t, tc.method, f.path(tc.target), tc.body)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.Contains(t, rec.Body.String(), f.path(tc.target),
				"the swapped fragment must keep links under the project")
		})
	}
}

// Under an enforcing CSP the hx-csp extension strips htmx attributes that carry no nonce, and the browser refuses an unnonced script.
func TestOpensheetHandlers_HtmxAndScriptsCarryTheRequestNonce(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindGoogleOAuth, "Prod")
	sp := f.seedSpreadsheet(t, c.ID)
	sh := f.seedSheet(t, sp.ID, "q1", sheet.VisibilityKey)

	cases := []struct{ name, method, target, body string }{
		{"credentials page", http.MethodGet, f.path("/credentials"), ""},
		{"credentials fragment", http.MethodPost, f.path("/credentials"), ""},
		{"spreadsheets page", http.MethodGet, f.path("/spreadsheets"), ""},
		{"spreadsheets fragment", http.MethodPost, f.path("/spreadsheets"), url.Values{"credential_id": {c.ID.String()}}.Encode()},
		{"spreadsheet page", http.MethodGet, f.path("/spreadsheets/" + sp.ID.String()), ""},
		{"bulk publish fragment", http.MethodGet, f.path("/spreadsheets/" + sp.ID.String() + "/publish"), ""},
		{"sheets page", http.MethodGet, f.path("/sheets"), ""},
		{"sheets fragment", http.MethodPost, f.path("/sheets"), url.Values{"spreadsheet_id": {sp.ID.String()}}.Encode()},
		{"sheet page", http.MethodGet, f.path("/sheets/" + sh.ID.String()), ""},
		{"picker page", http.MethodGet, "/credentials/google/picker?state=" + url.QueryEscape(handlers.PickerStateFor(f.Deps.Key(web.PurposeGooglePicker), f.Org.Slug, f.Project.Slug, c.ID)), ""},
	}
	reHx := regexp.MustCompile(`<[a-z]+[^>]*\shx-(?:get|post)="[^"]*"[^>]*>`)
	reScript := regexp.MustCompile(`(?s)(<script[^>]*>).*?</script>`)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			csp := middleware.CSP(middleware.CSPOptions{Enabled: true})(f.mux(t))
			req := f.authedRequest(t, tc.method, tc.target, tc.body, f.Principal)
			if strings.Contains(tc.name, "fragment") {
				req.Header.Set("HX-Request", "true")
			}
			csp.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			nonce := regexp.MustCompile(`'nonce-([^']+)'`).FindStringSubmatch(rec.Header().Get("Content-Security-Policy"))
			require.Len(t, nonce, 2)
			body := rec.Body.String()
			tags := reHx.FindAllString(body, -1)
			if !strings.Contains(tc.name, "picker") {
				require.NotEmpty(t, tags, "the case must exercise at least one htmx element")
			}
			for _, tag := range tags {
				assert.Contains(t, tag, `hx-nonce="`+nonce[1]+`"`, tag)
			}
			for _, m := range reScript.FindAllStringSubmatch(body, -1) {
				assert.Contains(t, m[1], `nonce="`+nonce[1]+`"`, m[1])
			}
			assert.NotContains(t, body, " onload=")
			assert.NotContains(t, body, "hx-on")
		})
	}
}

func TestSpreadsheetHandler_RegisterWithABadFileIDRendersInline(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	form := url.Values{"credential_id": {c.ID.String()}, "google_file_id": {"not a file id!"}}

	rec := f.doHTMX(t, http.MethodPost, f.path("/spreadsheets"), form.Encode())
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `data-error="spreadsheets"`)
}

func TestSpreadsheetHandler_TabsPartialListsTheDocumentsTabs(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, c.ID)

	rec := f.do(t, http.MethodGet, f.path("/spreadsheets/"+sp.ID.String()+"/tabs"), "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "Second")
}

func TestSpreadsheetHandler_Delete(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	sp := f.seedSpreadsheet(t, c.ID)

	rec := f.do(t, http.MethodPost, f.path("/spreadsheets/"+sp.ID.String()+"/delete"), "")
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())

	items, err := f.Sprds.List(f.ctx())
	require.NoError(t, err)
	assert.Empty(t, items)
}

func TestSpreadsheetHandler_PickerLinkFollowsTheCapability(t *testing.T) {
	t.Parallel()
	on := newSheetsFixture(t)
	active := on.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	stale := on.seedCredential(t, credential.KindGoogleOAuth, "Stale")
	_, err := on.Creds.MarkReauthNeeded(on.ctx(), stale.ID)
	require.NoError(t, err)
	sa := on.seedCredential(t, credential.KindServiceAccount, "Prod")
	rec := on.do(t, http.MethodGet, on.path("/spreadsheets"), "")
	require.Equal(t, http.StatusOK, rec.Code)
	form := regexp.MustCompile(`(?s)<form[^>]*data-pick-form[^>]*>.*?</form>`).FindString(rec.Body.String())
	require.NotEmpty(t, form, "the pick form must render beside the register form")
	assert.Contains(t, form, `method="get"`)
	assert.Contains(t, form, `action="`+on.path("/spreadsheets/pick")+`"`)
	assert.Contains(t, form, `value="`+active.ID.String()+`"`)
	assert.NotContains(t, form, stale.ID.String(), "a credential that needs reconnecting cannot open the Picker")
	assert.NotContains(t, form, sa.ID.String(), "a service account cannot open the Picker")

	off := newSheetsFixture(t, func(c *capabilities.Capabilities) { c.GooglePicker = false })
	off.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	rec = off.do(t, http.MethodGet, off.path("/spreadsheets"), "")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, rec.Body.String(), "data-pick-form")
	assert.NotContains(t, rec.Body.String(), "/spreadsheets/pick")
}

func TestSheetHandler_CreateKeyVisibility(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	sp := f.seedSpreadsheet(t, c.ID)

	form := url.Values{
		"spreadsheet_id": {sp.ID.String()},
		"slug":           {"q1"},
		"tab":            {"First"},
		"visibility":     {"key"},
		"cache_ttl":      {"60"},
	}
	rec := f.do(t, http.MethodPost, f.path("/sheets"), form.Encode())
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "q1")

	items, err := f.Sheets.List(f.ctx())
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, sheet.VisibilityKey, items[0].Visibility)
	assert.Equal(t, time.Minute, items[0].CacheTTL)
}

func TestSheetHandler_PublicNeedsAnExplicitConfirmation(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	sp := f.seedSpreadsheet(t, c.ID)
	form := url.Values{
		"spreadsheet_id": {sp.ID.String()},
		"slug":           {"open"},
		"visibility":     {"public"},
	}

	rec := f.do(t, http.MethodPost, f.path("/sheets"), form.Encode())
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `data-error="sheets"`)
	items, err := f.Sheets.List(f.ctx())
	require.NoError(t, err)
	require.Empty(t, items, "a public sheet must not be created without the acknowledgement")

	form.Set("public_ack", "1")
	rec = f.do(t, http.MethodPost, f.path("/sheets"), form.Encode())
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	items, err = f.Sheets.List(f.ctx())
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, sheet.VisibilityPublic, items[0].Visibility)
}

func TestSheetHandler_PublicIsHiddenAndRefusedWhenTheCapabilityIsOff(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t, func(c *capabilities.Capabilities) { c.PublicSheets = false })
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	sp := f.seedSpreadsheet(t, c.ID)

	page := f.do(t, http.MethodGet, f.path("/sheets"), "")
	require.Equal(t, http.StatusOK, page.Code)
	assert.NotContains(t, page.Body.String(), `value="public"`,
		"the public option must be hidden entirely when the capability is off")

	form := url.Values{
		"spreadsheet_id": {sp.ID.String()},
		"slug":           {"open"},
		"visibility":     {"public"},
		"public_ack":     {"1"},
	}
	rec := f.do(t, http.MethodPost, f.path("/sheets"), form.Encode())
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `data-error="sheets"`)
	items, err := f.Sheets.List(f.ctx())
	require.NoError(t, err)
	assert.Empty(t, items)
}

func TestSheetHandler_ShowRendersTheDataPlaneURLAndUpdate(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	sp := f.seedSpreadsheet(t, c.ID)
	sh := f.seedSheet(t, sp.ID, "q1", sheet.VisibilityKey)

	rec := f.do(t, http.MethodGet, f.path("/sheets/"+sh.ID.String()), "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "/api/v1/orgs/acme/projects/default/sheets/q1")

	rec = f.do(t, http.MethodPost, f.path("/sheets/"+sh.ID.String()),
		url.Values{"tab": {"Second"}, "visibility": {"key"}, "cache_ttl": {"120"}}.Encode())
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())

	updated, err := f.Sheets.ByID(f.ctx(), sh.ID)
	require.NoError(t, err)
	assert.Equal(t, "Second", updated.Tab)
	assert.Equal(t, 2*time.Minute, updated.CacheTTL)
}

func TestSheetHandler_WritableCheckboxRoundTrips(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	sp := f.seedSpreadsheet(t, c.ID)

	rec := f.do(t, http.MethodPost, f.path("/sheets"), url.Values{
		"spreadsheet_id": {sp.ID.String()},
		"slug":           {"q1"},
		"visibility":     {"key"},
		"writable":       {"1"},
	}.Encode())
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	items, err := f.Sheets.List(f.ctx())
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.True(t, items[0].Writable, "the publish form's writable checkbox must reach the aggregate")

	list := f.do(t, http.MethodGet, f.path("/sheets"), "")
	require.Equal(t, http.StatusOK, list.Code)
	assert.Contains(t, list.Body.String(), `data-writable-badge`, "the list must mark a writable sheet")

	page := f.do(t, http.MethodGet, f.path("/sheets/"+items[0].ID.String()), "")
	require.Equal(t, http.StatusOK, page.Code, page.Body.String())
	assert.Contains(t, page.Body.String(), `data-writable`)
	assert.Regexp(t, `<input data-writable[^>]* checked`, page.Body.String(),
		"the detail page must render the checkbox ticked")

	rec = f.do(t, http.MethodPost, f.path("/sheets/"+items[0].ID.String()),
		url.Values{"tab": {""}, "visibility": {"key"}, "cache_ttl": {"0"}}.Encode())
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())

	updated, err := f.Sheets.ByID(f.ctx(), items[0].ID)
	require.NoError(t, err)
	assert.False(t, updated.Writable, "an unticked checkbox must clear the flag")
}

func TestSheetHandler_PublishDefaultsToNotWritable(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	sp := f.seedSpreadsheet(t, c.ID)

	rec := f.do(t, http.MethodPost, f.path("/sheets"), url.Values{
		"spreadsheet_id": {sp.ID.String()},
		"slug":           {"q1"},
		"visibility":     {"key"},
	}.Encode())
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	items, err := f.Sheets.List(f.ctx())
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.False(t, items[0].Writable, "an absent checkbox must not publish a writable sheet")

	list := f.do(t, http.MethodGet, f.path("/sheets"), "")
	require.Equal(t, http.StatusOK, list.Code)
	assert.NotContains(t, list.Body.String(), `data-writable-badge`)

	page := f.do(t, http.MethodGet, f.path("/sheets/"+items[0].ID.String()), "")
	require.Equal(t, http.StatusOK, page.Code)
	assert.NotRegexp(t, `<input data-writable[^>]* checked`, page.Body.String())
}

func TestSheetHandler_PreviewRendersRowsAndHeaderWarnings(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, c.ID)
	sh := f.seedSheet(t, sp.ID, "q1", sheet.VisibilityKey)
	// NOTE: the drifted header row lands after the publish, which validates the table contract and would reject it.
	f.Google.setRows(`{"values":[["name","","name"],["apple","3","pear"]]}`)

	rec := f.do(t, http.MethodGet, f.path("/sheets/"+sh.ID.String()+"/preview"), "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.Contains(t, body, "apple")
	assert.Contains(t, body, `data-warnings`, "blank and duplicate headers change the JSON keys; the page must show them")
	assert.Contains(t, body, "col_2")
}

func TestSheetHandler_PurgeDropsTheSnapshot(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, c.ID)
	sh := f.seedSheet(t, sp.ID, "q1", sheet.VisibilityKey)

	_, err := f.Read.Rows(f.ctx(), sh)
	require.NoError(t, err)
	_, found, err := f.Snaps.Get(f.ctx(), sheet.SnapshotKey{SheetID: sh.ID, Tab: "First"})
	require.NoError(t, err)
	require.True(t, found, "the read must have cached a snapshot for the purge to mean anything")

	rec := f.do(t, http.MethodPost, f.path("/sheets/"+sh.ID.String()+"/purge"), "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `data-purged`)

	_, found, err = f.Snaps.Get(f.ctx(), sheet.SnapshotKey{SheetID: sh.ID, Tab: "First"})
	require.NoError(t, err)
	assert.False(t, found, "the purge button must drop the cached snapshot")
}

func TestSheetHandler_Delete(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	sp := f.seedSpreadsheet(t, c.ID)
	sh := f.seedSheet(t, sp.ID, "q1", sheet.VisibilityKey)

	rec := f.do(t, http.MethodPost, f.path("/sheets/"+sh.ID.String()+"/delete"), "")
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())

	items, err := f.Sheets.List(f.ctx())
	require.NoError(t, err)
	assert.Empty(t, items)
}

func TestSheetHandler_BadIDIs400(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	rec := f.do(t, http.MethodGet, f.path("/sheets/not-a-uuid"), "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestGoogleConnectHandler_CallbackRefusesAGrantThatDroppedDriveFile(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	state := f.startState(t)

	rec := f.do(t, http.MethodGet, "/credentials/google/callback?code=abc&scope=email&state="+url.QueryEscape(state), "")
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "google.error.scope_title")

	items, err := f.Creds.List(f.ctx())
	require.NoError(t, err)
	assert.Empty(t, items, "a grant without drive.file must not be stored")
}

func TestGoogleConnectHandler_CallbackStoresTheGrantAndReturnsWhereItStarted(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	state := f.startState(t)

	target := "/credentials/google/callback?code=abc&scope=" +
		url.QueryEscape(strings.Join(gworkspace.Scopes(), " ")) + "&state=" + url.QueryEscape(state)
	rec := f.do(t, http.MethodGet, target, "")
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())

	items, err := f.Creds.List(f.ctx())
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, credential.KindGoogleOAuth, items[0].Kind)
	assert.Equal(t, f.path("/credentials")+"?connected="+items[0].ID.String(), rec.Header().Get("Location"))
}

func TestGoogleConnectHandler_CallbackRejectsATamperedState(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	rec := f.do(t, http.MethodGet, "/credentials/google/callback?code=abc&state=tampered", "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestGoogleConnectHandler_RoutesAreGatedOnTheirCapabilities(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t, func(c *capabilities.Capabilities) {
		c.GoogleConnect = false
		c.GooglePicker = false
	})
	for _, target := range []string{"/credentials/google/callback?code=a&state=b", "/credentials/google/picker?state=b"} {
		t.Run(target, func(t *testing.T) {
			rec := f.do(t, http.MethodGet, target, "")
			assert.Equal(t, http.StatusNotFound, rec.Code)
		})
	}
}

func TestGoogleConnectHandler_PickerRendersTheAPIKeyForAConnectedCredential(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")

	rec := f.do(t, http.MethodGet, f.pickerPath(t, c.ID), "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.Contains(t, body, testPickerKey)
	assert.Contains(t, body, testAccessToken)
	assert.Contains(t, body, "apis.google.com")
}

func TestGoogleConnectHandler_PickerSetsTheDriveAppIDForTheDriveFileGrant(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")

	rec := f.do(t, http.MethodGet, f.pickerPath(t, c.ID), "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.Contains(t, body, "setAppId",
		"without setAppId the Picker records no drive.file grant and every later read 404s")
	assert.Contains(t, body, testProjectNum)
}

func TestGoogleConnectHandler_PickerMarksOnlyARejectedGrantForReauth(t *testing.T) {
	t.Parallel()
	tests := []struct {
		code       string
		wantStatus int
		wantCred   credential.Status
	}{
		{"invalid_grant", http.StatusConflict, credential.StatusReauthNeeded},
		{"invalid_client", http.StatusBadGateway, credential.StatusActive},
	}
	for _, tc := range tests {
		t.Run(tc.code, func(t *testing.T) {
			t.Parallel()
			f := newSheetsFixture(t)
			c := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
			f.Google.refuseTokens(tc.code)

			rec := f.do(t, http.MethodGet, f.pickerPath(t, c.ID), "")
			assert.Equal(t, tc.wantStatus, rec.Code, rec.Body.String())
			got, err := f.Creds.ByID(f.ctx(), c.ID)
			require.NoError(t, err)
			assert.Equal(t, tc.wantCred, got.Status)

			again := f.do(t, http.MethodGet, f.pickerPath(t, c.ID), "")
			assert.Equal(t, tc.wantStatus, again.Code, "reopening the Picker must give the same answer")
		})
	}
}

func TestGoogleConnectHandler_PickerRefusesAServiceAccountCredential(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")

	rec := f.do(t, http.MethodGet, f.pickerPath(t, c.ID), "")
	assert.Equal(t, http.StatusConflict, rec.Code,
		"a service account token must never be handed to a browser")
}

func TestGoogleConnectHandler_PickerRefusesAStateSignedElsewhere(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	forged := handlers.PickerStateFor([]byte("another-deployment-secret"), f.Org.Slug, f.Project.Slug, c.ID)

	rec := f.do(t, http.MethodGet, "/credentials/google/picker?state="+url.QueryEscape(forged), "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestSheetHandler_PreviewReportsAGoogleFailure(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, c.ID)
	sh := f.seedSheet(t, sp.ID, "q1", sheet.VisibilityKey)
	f.Google.breakGoogle()

	rec := f.do(t, http.MethodGet, f.path("/sheets/"+sh.ID.String()+"/preview"), "")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `data-error="preview"`)
}

func TestSpreadsheetHandler_TabsReportsAGoogleFailure(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, c.ID)
	f.Google.breakGoogle()

	rec := f.do(t, http.MethodGet, f.path("/spreadsheets/"+sp.ID.String()+"/tabs"), "")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `data-error="tabs"`)
}

func TestSpreadsheetHandler_TabsFailureCarriesTheErrorCode(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, c.ID)
	f.Google.hideDocument()

	rec := f.doEN(t, http.MethodGet, f.path("/spreadsheets/"+sp.ID.String()+"/tabs"), "", false)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `data-error="tabs"`)
	assert.Contains(t, body, apperror.CodeGoogleNotFound,
		"a user reporting this banner must be able to quote a code that maps to the log line")
	assert.Contains(t, body, `data-no-access="google_oauth"`)
	assert.Contains(t, text(rec), "OpenSheet lost access to this file")
	assert.Contains(t, text(rec), `href="`+f.pickRoute(c.ID)+`"`)
}

func TestSheetHandler_BulkTabsUnavailableCarriesTheErrorCode(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, c.ID)
	f.Google.hideDocument()

	rec := f.doEN(t, http.MethodGet, f.path("/spreadsheets/"+sp.ID.String()+"/publish"), "", false)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `data-notice="bulk-tabs-unavailable"`)
	assert.Contains(t, body, apperror.CodeGoogleNotFound)
	assert.Contains(t, body, `data-no-access="google_oauth"`)
	assert.Contains(t, text(rec), "Pick it again in Google Drive")
	assert.Contains(t, text(rec), `href="`+f.pickRoute(c.ID)+`"`)
}

func TestSheetHandler_PreviewFailureCarriesTheErrorCode(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, c.ID)
	sh := f.seedSheet(t, sp.ID, "q1", sheet.VisibilityKey)
	f.Google.hideDocument()

	rec := f.do(t, http.MethodGet, f.path("/sheets/"+sh.ID.String()+"/preview"), "")
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `data-error="preview"`)
	assert.Contains(t, body, apperror.CodeGoogleNotFound)
}

func TestSheetHandler_DetailListsEveryDataPlaneEndpoint(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, c.ID)
	sh := f.seedWritableSheet(t, sp.ID, "tx")

	rec := f.do(t, http.MethodGet, f.path("/sheets/"+sh.ID.String()), "")
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	// Every route internal/data registers for a sheet slug must be discoverable here.
	for _, want := range []string{
		`data-method="GET" data-path="` + f.dataURL("tx") + `"`,
		`data-method="POST" data-path="` + f.dataURL("tx") + `"`,
		`data-method="GET" data-path="` + f.dataURL("tx") + `/rows/$ROW_ID"`,
		`data-method="POST" data-path="` + f.dataURL("tx") + `/rows"`,
		`data-method="POST" data-path="` + f.dataURL("tx") + `/rows/batch"`,
		`data-method="PUT" data-path="` + f.dataURL("tx") + `/rows/$ROW_ID"`,
		`data-method="PATCH" data-path="` + f.dataURL("tx") + `/rows/$ROW_ID"`,
		`data-method="DELETE" data-path="` + f.dataURL("tx") + `/rows/$ROW_ID"`,
		`data-method="GET" data-path="` + f.dataURL("tx") + `/capabilities"`,
		`data-method="DELETE" data-path="` + f.dataURL("tx") + `/cache"`,
	} {
		assert.Contains(t, body, want)
	}
}

func TestSheetHandler_DetailMarksWriteEndpointsOnANonWritableSheet(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, c.ID)
	sh := f.seedSheet(t, sp.ID, "ro", sheet.VisibilityKey)

	rec := f.do(t, http.MethodGet, f.path("/sheets/"+sh.ID.String()), "")
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `data-endpoint-disabled`,
		"write routes must be visibly unavailable until the sheet is made writable")
	assert.Contains(t, body, `>PATCH</span>`,
		"they stay listed so the writable toggle is discoverable")
	assert.NotContains(t, body, `data-method="PATCH"`,
		"but offer no curl to copy, since the call would be refused")
}

func TestSheetHandler_DetailShowsTheScopeEachEndpointNeeds(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, c.ID)
	sh := f.seedWritableSheet(t, sp.ID, "tx")

	rec := f.do(t, http.MethodGet, f.path("/sheets/"+sh.ID.String()), "")
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	for _, scope := range []string{authn.ScopeSheetsRead, authn.ScopeSheetsWrite, authn.ScopeCachePurge} {
		assert.Contains(t, body, scope)
	}
}

func TestSheetHandler_UpdateWithABadTTLRendersTheDetailPage(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	sp := f.seedSpreadsheet(t, c.ID)
	sh := f.seedSheet(t, sp.ID, "q1", sheet.VisibilityKey)

	rec := f.do(t, http.MethodPost, f.path("/sheets/"+sh.ID.String()),
		url.Values{"tab": {"First"}, "visibility": {"key"}, "cache_ttl": {"soon"}}.Encode())
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `data-error="sheet"`)
}

func TestSpreadsheetHandler_UpdateWithARejectedTitleRendersTheDetailPage(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	sp := f.seedSpreadsheet(t, c.ID)

	rec := f.do(t, http.MethodPost, f.path("/spreadsheets/"+sp.ID.String()),
		url.Values{"title": {strings.Repeat("x", 300)}}.Encode())
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `data-error="spreadsheet"`)
}

func TestGoogleConnectHandler_CallbackWithoutARefreshTokenIs400(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	f.Google.dropRefreshToken()
	state := f.startState(t)

	target := "/credentials/google/callback?code=abc&scope=" +
		url.QueryEscape(strings.Join(gworkspace.Scopes(), " ")) + "&state=" + url.QueryEscape(state)
	rec := f.do(t, http.MethodGet, target, "")
	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "google.error.no_refresh")

	items, err := f.Creds.List(f.ctx())
	require.NoError(t, err)
	assert.Empty(t, items)
}

func (f *sheetsFixture) startState(t *testing.T) string {
	t.Helper()
	raw, err := f.Connect.Start(fakes.BindRole(context.Background(), tenant.Context{OrgID: f.Org.ID, ProjectID: f.Project.ID, UserID: f.Principal.UserID}, "owner"), f.Org.ID, f.Project.ID, f.Principal.UserID, f.path("/credentials"))
	require.NoError(t, err)
	u, err := url.Parse(raw)
	require.NoError(t, err)
	state := u.Query().Get("state")
	require.NotEmpty(t, state)
	return state
}

func (f *sheetsFixture) pickerPath(t *testing.T, credID uuid.UUID) string {
	t.Helper()
	state := handlers.PickerStateFor(f.Deps.Key(web.PurposeGooglePicker), f.Org.Slug, f.Project.Slug, credID)
	return "/credentials/google/picker?state=" + url.QueryEscape(state)
}

func TestSheetHandler_BulkPublishCreatesEveryTickedTab(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	cred := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, cred.ID)

	body := "tab=0&slug.0=rates&tab=1&slug.1=payroll&visibility=key&cache_ttl=300"
	rec := f.do(t, http.MethodPost, f.path("/spreadsheets/"+sp.ID.String()+"/publish"), body)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	got, err := f.Sheets.List(f.ctx())
	require.NoError(t, err)
	slugs := make([]string, 0, len(got))
	tabs := make([]string, 0, len(got))
	for _, sh := range got {
		slugs = append(slugs, sh.Slug)
		tabs = append(tabs, sh.Tab)
	}
	assert.ElementsMatch(t, []string{"rates", "payroll"}, slugs)
	assert.ElementsMatch(t, []string{"First", "Second"}, tabs,
		"each row must take its tab name from the listing, not from the posted form")
}

func TestSheetHandler_BulkPublishKeepsSuccessesWhenOneSlugCollides(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	cred := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, cred.ID)
	f.Google.setTabs("First", "Second", "Third")
	f.seedSheet(t, sp.ID, "payroll", sheet.VisibilityKey)

	body := "tab=0&slug.0=rates&tab=1&slug.1=payroll&tab=2&slug.2=notes&visibility=key&cache_ttl=300"
	rec := f.do(t, http.MethodPost, f.path("/spreadsheets/"+sp.ID.String()+"/publish"), body)
	require.Equal(t, http.StatusOK, rec.Code)

	got, err := f.Sheets.List(f.ctx())
	require.NoError(t, err)
	assert.Len(t, got, 3, "the two good rows must survive the collision, not be rolled back")
	assert.Contains(t, rec.Body.String(), "payroll", "the failing row must be named in the response")
}

func TestSheetHandler_BulkPublishWithNothingTickedPublishesNothing(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	cred := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, cred.ID)

	rec := f.do(t, http.MethodPost, f.path("/spreadsheets/"+sp.ID.String()+"/publish"), "visibility=key&cache_ttl=300")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `data-notice="bulk-none-selected"`)

	got, err := f.Sheets.List(f.ctx())
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestSheetHandler_BulkPublishReportsTwoTabsSlugifyingAlike(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	cred := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, cred.ID)
	f.Google.setTabs("Rates", "rates")

	body := "tab=0&slug.0=rates&tab=1&slug.1=rates&visibility=key&cache_ttl=300"
	rec := f.do(t, http.MethodPost, f.path("/spreadsheets/"+sp.ID.String()+"/publish"), body)
	require.Equal(t, http.StatusOK, rec.Code)

	got, err := f.Sheets.List(f.ctx())
	require.NoError(t, err)
	assert.Len(t, got, 1, "one created, one reported")
	assert.Contains(t, rec.Body.String(), `data-outcome="failed"`)
}

func TestSheetHandler_BulkPublishSkipsATabThatIsAlreadyPublished(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	cred := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, cred.ID)
	_, err := f.Sheets.Create(f.ctx(), sheet.CreateRequest{SpreadsheetID: sp.ID, Tab: "First", Slug: "first", Visibility: sheet.VisibilityKey})
	require.NoError(t, err)

	body := "tab=0&slug.0=first-again&tab=1&slug.1=second&visibility=key&cache_ttl=300"
	rec := f.do(t, http.MethodPost, f.path("/spreadsheets/"+sp.ID.String()+"/publish"), body)
	require.Equal(t, http.StatusOK, rec.Code)

	got, err := f.Sheets.List(f.ctx())
	require.NoError(t, err)
	slugs := make([]string, 0, len(got))
	for _, sh := range got {
		slugs = append(slugs, sh.Slug)
	}
	assert.ElementsMatch(t, []string{"first", "second"}, slugs,
		"a disabled row must not be republishable by hand-posting its index")
}

func TestSheetHandler_BulkPanelDisablesAnAlreadyPublishedTab(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	cred := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, cred.ID)
	sh, err := f.Sheets.Create(f.ctx(), sheet.CreateRequest{SpreadsheetID: sp.ID, Tab: "First", Slug: "first", Visibility: sheet.VisibilityKey})
	require.NoError(t, err)

	rec := f.do(t, http.MethodGet, f.path("/spreadsheets/"+sp.ID.String()+"/publish"), "")
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.NotRegexp(t, `<input type="checkbox"[^>]*name="tab"[^>]*value="0"`, body, "an already-published tab must not be tickable")
	assert.Contains(t, body, `<span class="sr-only">spreadsheets.bulk_published</span>`, "an already-published tab carries the done mark")
	assert.Contains(t, body, "/sheets/"+sh.ID.String(), "the disabled row must link to its sheet")
	assert.Contains(t, body, `value="second"`, "an unpublished tab must arrive with its slug pre-filled")
}

func TestSheetHandler_BulkPanelDegradesWhenTabsCannotBeListed(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	cred := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, cred.ID)
	f.Google.breakGoogle()

	rec := f.do(t, http.MethodGet, f.path("/spreadsheets/"+sp.ID.String()+"/publish"), "")
	require.Equal(t, http.StatusOK, rec.Code, "a Google failure must not fail the page")
	body := rec.Body.String()
	assert.Contains(t, body, "bulk-tabs-unavailable")
	assert.Contains(t, body, "/publish", "the single publish form must still be usable")
}

func TestSheetHandler_BulkPublishFragmentLinksStayProjectScoped(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	cred := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, cred.ID)

	rec := f.do(t, http.MethodPost, f.path("/spreadsheets/"+sp.ID.String()+"/publish"),
		"tab=0&slug.0=rates&visibility=key&cache_ttl=300")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, rec.Body.String(), `"/orgs"`,
		"a fragment rendered without ActiveOrg collapses ProjectPath to /orgs")
}

func TestSheetHandler_PublishWithoutAnIDColumnNamesTheRemedy(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	sp := f.seedSpreadsheet(t, c.ID)
	f.Google.setRows(`{"values":[["name","qty"],["apple","3"]]}`)

	form := url.Values{
		"spreadsheet_id": {sp.ID.String()},
		"slug":           {"q1"},
		"tab":            {"First"},
		"visibility":     {"key"},
	}
	rec := f.do(t, http.MethodPost, f.path("/sheets"), form.Encode())
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := rec.Body.String()
	assert.NotContains(t, body, "Could not publish that sheet.")
	assert.Contains(t, body, "no id column")
	assert.Contains(t, body, "Add a column headed id in row 1")
	assert.Contains(t, body, "write scope")

	items, err := f.Sheets.List(f.ctx())
	require.NoError(t, err)
	assert.Empty(t, items, "a tab that fails the contract must publish nothing")
}

func TestSheetHandler_PublishWithADuplicateIDNamesTheValue(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	sp := f.seedSpreadsheet(t, c.ID)
	f.Google.setRows(`{"values":[["id","name"],["r1","apple"],["r1","pear"]]}`)

	form := url.Values{
		"spreadsheet_id": {sp.ID.String()},
		"slug":           {"q1"},
		"tab":            {"First"},
		"visibility":     {"key"},
	}
	rec := f.do(t, http.MethodPost, f.path("/sheets"), form.Encode())
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "share the id r1")
}

func TestSheetHandler_PublishWithAnEmptyIDNamesTheSpreadsheetRow(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	sp := f.seedSpreadsheet(t, c.ID)
	f.Google.setRows(`{"values":[["id","name"],["r1","apple"],["","pear"]]}`)

	form := url.Values{
		"spreadsheet_id": {sp.ID.String()},
		"slug":           {"q1"},
		"tab":            {"First"},
		"visibility":     {"key"},
	}
	rec := f.do(t, http.MethodPost, f.path("/sheets"), form.Encode())
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "Row 3 of this tab has content but no id",
		"row_index 1 is the third spreadsheet row, counting the header")
}

func TestSheetHandler_BulkPublishNamesTheRemedyPerRow(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	cred := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, cred.ID)
	f.Google.setRows(`{"values":[["name","qty"],["apple","3"]]}`)

	body := "tab=0&slug.0=rates&tab=1&slug.1=payroll&visibility=key&cache_ttl=300"
	rec := f.do(t, http.MethodPost, f.path("/spreadsheets/"+sp.ID.String()+"/publish"), body)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got := rec.Body.String()
	assert.NotContains(t, got, "Could not publish that sheet.")
	assert.Equal(t, 2, strings.Count(got, "Add a column headed id in row 1"),
		"each ticked row fails on its own and must carry its own remedy")

	items, err := f.Sheets.List(f.ctx())
	require.NoError(t, err)
	assert.Empty(t, items)
}

func (f *sheetsFixture) callbackFor(state string) string {
	return "/credentials/google/callback?code=abc&scope=" +
		url.QueryEscape(strings.Join(gworkspace.Scopes(), " ")) + "&state=" + url.QueryEscape(state)
}

func (f *sheetsFixture) callbackAs(t *testing.T, p session.Principal, state string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	f.mux(t).ServeHTTP(rec, f.authedRequest(t, http.MethodGet, f.callbackFor(state), "", p))
	return rec
}

func (f *sheetsFixture) assertNoCredentialIn(t *testing.T, orgID, projectID uuid.UUID) {
	t.Helper()
	items, err := f.Creds.List(setTenantProject(context.Background(), orgID, projectID, uuid.New()))
	require.NoError(t, err)
	assert.Empty(t, items, "a refused callback must not store a grant")
}

func TestGoogleConnectHandler_CallbackWithoutASessionGoesToLogin(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	state := f.startState(t)

	rec := httptest.NewRecorder()
	f.mux(t).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, f.callbackFor(state), nil))
	require.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/login", rec.Header().Get("Location"))
	f.assertNoCredentialIn(t, f.Org.ID, f.Project.ID)
}

func TestGoogleConnectHandler_CallbackRefusesAStateStartedByAnotherUser(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	other := uuid.New()
	_, err := f.Orgs.AddMember(setTenant(context.Background(), f.Org.ID, f.Principal.UserID), f.Org.ID, other, org.RoleMember)
	require.NoError(t, err)
	raw, err := f.Connect.Start(fakes.BindRole(context.Background(), tenant.Context{OrgID: f.Org.ID, ProjectID: f.Project.ID, UserID: other}, "owner"), f.Org.ID, f.Project.ID, other, f.path("/credentials"))
	require.NoError(t, err)
	u, err := url.Parse(raw)
	require.NoError(t, err)

	rec := f.callbackAs(t, f.Principal, u.Query().Get("state"))
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "google.error.state_expired_title", "the handler must refuse before the workflow runs")
	assert.Zero(t, f.Google.tokenCalls(), "the code must never reach Google")
	f.assertNoCredentialIn(t, f.Org.ID, f.Project.ID)
}

func TestGoogleConnectHandler_CallbackRefusesAnExMember(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	leaver := session.Principal{UserID: uuid.New(), ActiveOrgID: f.Org.ID, ActiveProjectID: f.Project.ID}
	ownerCtx := setTenant(context.Background(), f.Org.ID, f.Principal.UserID)
	_, err := f.Orgs.AddMember(ownerCtx, f.Org.ID, leaver.UserID, org.RoleMember)
	require.NoError(t, err)
	raw, err := f.Connect.Start(fakes.BindRole(context.Background(), tenant.Context{OrgID: f.Org.ID, ProjectID: f.Project.ID, UserID: leaver.UserID}, "owner"), f.Org.ID, f.Project.ID, leaver.UserID, f.path("/credentials"))
	require.NoError(t, err)
	u, err := url.Parse(raw)
	require.NoError(t, err)
	require.NoError(t, f.Orgs.RemoveMember(ownerCtx, f.Org.ID, leaver.UserID))

	rec := f.callbackAs(t, leaver, u.Query().Get("state"))
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	f.assertNoCredentialIn(t, f.Org.ID, f.Project.ID)
}

func TestGoogleConnectHandler_CallbackRefusesAProjectOutsideTheStatesOrg(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	stranger := uuid.New()
	victim := f.seedOrg(t, "victim", stranger)
	victimProj, err := f.Projects.Create(setTenant(context.Background(), victim.ID, stranger), victim.ID, "secret", "Secret")
	require.NoError(t, err)

	for name, ids := range map[string][2]uuid.UUID{
		"another org's project":          {victim.ID, victimProj.ID},
		"own org, another org's project": {f.Org.ID, victimProj.ID},
	} {
		t.Run(name, func(t *testing.T) {
			raw, err := f.Connect.Start(fakes.BindRole(context.Background(), tenant.Context{OrgID: ids[0], ProjectID: ids[1], UserID: f.Principal.UserID}, "owner"), ids[0], ids[1], f.Principal.UserID, f.path("/credentials"))
			require.NoError(t, err)
			u, err := url.Parse(raw)
			require.NoError(t, err)

			rec := f.callbackAs(t, f.Principal, u.Query().Get("state"))
			require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
			assert.Zero(t, f.Google.tokenCalls(), "the code must never reach Google")
			f.assertNoCredentialIn(t, victim.ID, victimProj.ID)
			f.assertNoCredentialIn(t, f.Org.ID, victimProj.ID)
		})
	}
}
