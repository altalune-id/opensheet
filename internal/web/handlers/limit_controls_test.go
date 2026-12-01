package handlers_test

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/gworkspace"
	"altalune.id/opensheet/internal/apikey"
	"altalune.id/opensheet/internal/credential"
	"altalune.id/opensheet/internal/invite"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/project"
	"altalune.id/opensheet/internal/role"
	"altalune.id/opensheet/internal/spreadsheet"
	"altalune.id/opensheet/internal/testutil/fakes"
	"altalune.id/opensheet/internal/web"
	"altalune.id/opensheet/internal/web/handlers"
)

const limitBlocked = "data-limit-blocked"

func getOK(t *testing.T, mux *http.ServeMux, f *handlerFixture, path string, p session.Principal) string {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodGet, path, "", p))
	require.Equal(t, http.StatusOK, rec.Code, path)
	return rec.Body.String()
}

func cloudLimits(t *testing.T, sub limits.Subject, key limits.Key, value int64) *limits.Service {
	t.Helper()
	store := fakes.NewLimits()
	if key != "" {
		require.NoError(t, store.SetOverride(context.Background(), sub, key, value, uuid.Nil))
	}
	if sub.Kind == limits.SubjectOrg {
		store.SetOrgName(sub.ID, "ACME")
	}
	return limits.NewService(store, config.ModeCloud)
}

func limitedOrgs(f *handlerFixture, l *limits.Service) *org.Service {
	return org.NewService(f.OrgStore, f.Deps.Caps, discardLogger(), passthroughUnexpected(), fakes.UnitOfWork, org.WithLimits(l))
}

func TestOrgs_NewHiddenAtLimitOne(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Cfg.Mode = config.ModeCloud
	uid := uuid.New()
	o := f.seedOrg(t, "acme", uid)
	orgs := limitedOrgs(f, cloudLimits(t, limits.Subject{}, "", 0))
	mux := http.NewServeMux()
	handlers.NewOrgHandler(f.Deps, orgs).Register(mux)

	for _, p := range []session.Principal{{UserID: uid}, {UserID: uid, ActiveOrgID: o.ID}} {
		body := getOK(t, mux, f, "/orgs", p)
		assert.NotContains(t, body, `href="/orgs/new"`)
		assert.NotContains(t, body, limitBlocked, "a limit of one hides the control instead of disabling it")
		assert.NotContains(t, body, "You can create one organization")
	}

	body := getOK(t, mux, f, "/orgs/new", session.Principal{UserID: uid})
	assert.Contains(t, body, "You can create one organization", "the form names the refusal")
	assert.Contains(t, body, limitBlocked, "the form's submit is disabled")
}

func TestOrgs_NewShownBelowLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Cfg.Mode = config.ModeCloud
	orgs := limitedOrgs(f, cloudLimits(t, limits.Subject{}, "", 0))
	mux := http.NewServeMux()
	handlers.NewOrgHandler(f.Deps, orgs).Register(mux)

	for _, path := range []string{"/orgs", "/orgs/new"} {
		body := getOK(t, mux, f, path, session.Principal{UserID: uuid.New()})
		assert.NotContains(t, body, limitBlocked, path)
		assert.NotContains(t, body, "You can create", path)
	}
	assert.Contains(t, getOK(t, mux, f, "/orgs", session.Principal{UserID: uuid.New()}), `href="/orgs/new"`)
}

func TestCreateControls_DisabledAtLimit(t *testing.T) {
	t.Parallel()
	t.Run("org", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.Cfg.Mode = config.ModeCloud
		uid := uuid.New()
		f.seedOrg(t, "acme", uid)
		o := f.seedOrg(t, "beta", uid)
		orgs := limitedOrgs(f, cloudLimits(t, limits.Subject{Kind: limits.SubjectUser, ID: uid}, limits.UserOrgsCreated, 2))
		mux := http.NewServeMux()
		handlers.NewOrgHandler(f.Deps, orgs).Register(mux)
		for _, path := range []string{"/orgs", "/orgs/new"} {
			body := getOK(t, mux, f, path, session.Principal{UserID: uid, ActiveOrgID: o.ID})
			assert.Contains(t, body, limitBlocked, path)
			assert.Contains(t, body, "You can create", path)
			assert.NotContains(t, body, `href="/orgs/new"`, path)
		}
	})
	t.Run("project", func(t *testing.T) {
		t.Parallel()
		const reason = "ACME can have 0 projects on the Free plan."
		for name, maxProjects := range map[string]int64{"at the limit": 0, "below": 5} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				f := newFixture(t)
				f.Cfg.Mode = config.ModeCloud
				uid := uuid.New()
				o := f.seedOrg(t, "acme", uid)
				l := cloudLimits(t, limits.Subject{Kind: limits.SubjectOrg, ID: o.ID}, limits.OrgProjects, maxProjects)
				projects := project.NewService(f.ProjStore, discardLogger(), passthroughUnexpected(), fakes.UnitOfWork, project.WithLimits(l))
				f.Deps.Projects = projects
				mux := http.NewServeMux()
				handlers.NewProjectHandler(f.Deps, projects).Register(mux)
				for _, path := range []string{"/orgs/acme/projects", "/orgs/acme/projects/new"} {
					body := getOK(t, mux, f, path, session.Principal{UserID: uid, ActiveOrgID: o.ID})
					if maxProjects == 0 {
						assert.Contains(t, body, limitBlocked, path)
						assert.Contains(t, body, "can have 0 projects", path)
						assert.NotContains(t, body, `href="/orgs/acme/projects/new"`, path)
						continue
					}
					assert.NotContains(t, body, limitBlocked, path)
					assert.NotContains(t, body, reason, path)
					assert.Contains(t, body, `href="/orgs/acme/projects/new"`, path)
				}
			})
		}
	})
	t.Run("role", func(t *testing.T) {
		t.Parallel()
		for name, maxRoles := range map[string]int64{"at the limit": 0, "below": 5} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				x := newRoleFixture(t)
				l := cloudLimits(t, limits.Subject{Kind: limits.SubjectOrg, ID: x.org.ID}, limits.OrgCustomRoles, maxRoles)
				roles := role.NewService(fakes.NewRole(), noStaffOrgs{}, discardLogger(), passthroughUnexpected(), fakes.UnitOfWork, role.WithLimits(l))
				handlers.NewRoleHandler(x.Deps, roles).Register(x.mux)
				for _, path := range []string{"/orgs/acme/roles", "/orgs/acme/roles/new"} {
					rec := x.do(t, x.owner, http.MethodGet, path, nil)
					require.Equal(t, http.StatusOK, rec.Code, path)
					body := rec.Body.String()
					if maxRoles == 0 {
						assert.Contains(t, body, limitBlocked, path)
						assert.Contains(t, body, "can have 0 custom roles", path)
						continue
					}
					assert.NotContains(t, body, limitBlocked, path)
				}
			})
		}
	})
	t.Run("invite", func(t *testing.T) {
		t.Parallel()
		for name, maxSeats := range map[string]int64{"at the limit": 1, "below": 5} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				f := newFixture(t)
				f.Deps.Caps.InvitesEnabled = true
				f.Cfg.Mode = config.ModeCloud
				uid := uuid.New()
				o := f.seedOrg(t, "acme", uid)
				mux := http.NewServeMux()
				handlers.NewInviteHandler(f.Deps, f.Orgs, invitesWithSeats(t, f, o.ID, maxSeats)).Register(mux)
				body := getOK(t, mux, f, "/orgs/acme/invites", session.Principal{UserID: uid, ActiveOrgID: o.ID})
				if maxSeats == 1 {
					assert.Contains(t, body, limitBlocked)
					assert.Contains(t, body, "ACME has 1 seat, and it is taken (0 pending).")
					return
				}
				assert.NotContains(t, body, limitBlocked)
				assert.NotContains(t, body, "seats, all taken")
			})
		}
	})
}

type noStaffOrgs struct{}

func (noStaffOrgs) IsStaff(context.Context, uuid.UUID) (bool, error) { return false, nil }

func invitesWithSeats(t *testing.T, f *handlerFixture, orgID uuid.UUID, maxSeats int64) *invite.Service {
	t.Helper()
	l := cloudLimits(t, limits.Subject{Kind: limits.SubjectOrg, ID: orgID}, limits.OrgMembers, maxSeats)
	send := invite.NewSendWorkflow(f.InvStore, nopMailer{}, "http://localhost", discardLogger(), passthroughUnexpected(),
		invite.WithSendUnitOfWork(fakes.UnitOfWork), invite.WithSendLimits(l, f.Orgs.Counter()))
	return invite.NewService(f.InvStore, send, nil, true, discardLogger(), passthroughUnexpected(), invite.WithMembers(fakes.UnrestrictedMembers{}))
}

func TestInvites_SeatCounter(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Deps.Caps.InvitesEnabled = true
	uid := uuid.New()
	o := f.seedOrg(t, "acme", uid)
	mux := http.NewServeMux()
	handlers.NewInviteHandler(f.Deps, f.Orgs, invitesWithSeats(t, f, o.ID, 5)).Register(mux)
	p := session.Principal{UserID: uid, ActiveOrgID: o.ID}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodPost, "/orgs/acme/invites", "email=b@c.co&role=member", p))
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())

	body := getOK(t, mux, f, "/orgs/acme/invites", p)
	assert.Contains(t, body, `data-seats="2/5/1"`)
	assert.Contains(t, body, "limits.seats")
}

func TestInvites_NoSeatCounterWhenUnlimited(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Deps.Caps.InvitesEnabled = true
	uid := uuid.New()
	o := f.seedOrg(t, "acme", uid)
	send := invite.NewSendWorkflow(f.InvStore, nopMailer{}, "http://localhost", discardLogger(), passthroughUnexpected(),
		invite.WithSendUnitOfWork(fakes.UnitOfWork), invite.WithSendLimits(limits.NewService(fakes.NewLimits(), config.ModeSelfhosted), f.Orgs.Counter()))
	invites := invite.NewService(f.InvStore, send, nil, true, discardLogger(), passthroughUnexpected())
	mux := http.NewServeMux()
	handlers.NewInviteHandler(f.Deps, f.Orgs, invites).Register(mux)
	body := getOK(t, mux, f, "/orgs/acme/invites", session.Principal{UserID: uid, ActiveOrgID: o.ID})
	assert.NotContains(t, body, "data-seats")
}

func postForm(t *testing.T, mux *http.ServeMux, f *handlerFixture, path string, form url.Values, p session.Principal) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodPost, path, form.Encode(), p))
	return rec
}

func assertLimitRefusal(t *testing.T, rec *httptest.ResponseRecorder, status int, want string) {
	t.Helper()
	assert.Equal(t, status, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, want)
	assert.Contains(t, body, "LIM001")
	assert.NotContains(t, body, "limits: ", "the raw error text never reaches the page")
}

func TestConsoleRefusal_OrgCreate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Cfg.Mode = config.ModeCloud
	uid := uuid.New()
	f.seedOrg(t, "acme", uid)
	mux := http.NewServeMux()
	handlers.NewOrgHandler(f.Deps, limitedOrgs(f, cloudLimits(t, limits.Subject{}, "", 0))).Register(mux)
	rec := postForm(t, mux, f, "/orgs", url.Values{"name": {"Beta"}, "slug": {"beta"}}, session.Principal{UserID: uid})
	assertLimitRefusal(t, rec, http.StatusUnprocessableEntity, "You can create one organization on the Free plan.")
}

func TestConsoleRefusal_ProjectCreate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Cfg.Mode = config.ModeCloud
	uid := uuid.New()
	o := f.seedOrg(t, "acme", uid)
	l := cloudLimits(t, limits.Subject{Kind: limits.SubjectOrg, ID: o.ID}, limits.OrgProjects, 0)
	projects := project.NewService(f.ProjStore, discardLogger(), passthroughUnexpected(), fakes.UnitOfWork, project.WithLimits(l))
	mux := http.NewServeMux()
	handlers.NewProjectHandler(f.Deps, projects).Register(mux)
	rec := postForm(t, mux, f, "/orgs/acme/projects", url.Values{"name": {"Home"}, "slug": {"home"}}, session.Principal{UserID: uid, ActiveOrgID: o.ID})
	assertLimitRefusal(t, rec, http.StatusUnprocessableEntity, "ACME can have 0 projects on the Free plan.")
}

func TestConsoleRefusal_InviteSend(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Deps.Caps.InvitesEnabled = true
	f.Cfg.Mode = config.ModeCloud
	uid := uuid.New()
	o := f.seedOrg(t, "acme", uid)
	mux := http.NewServeMux()
	handlers.NewInviteHandler(f.Deps, f.Orgs, invitesWithSeats(t, f, o.ID, 1)).Register(mux)
	rec := postForm(t, mux, f, "/orgs/acme/invites", url.Values{"email": {"b@c.co"}, "role": {"member"}}, session.Principal{UserID: uid, ActiveOrgID: o.ID})
	assertLimitRefusal(t, rec, http.StatusUnprocessableEntity, "ACME has 1 seat, and it is taken (0 pending).")
	assert.Contains(t, rec.Body.String(), `value="b@c.co"`, "the form keeps what was typed")
}

func TestConsoleRefusal_RoleCreate(t *testing.T) {
	t.Parallel()
	x := newRoleFixture(t)
	l := cloudLimits(t, limits.Subject{Kind: limits.SubjectOrg, ID: x.org.ID}, limits.OrgCustomRoles, 0)
	roles := role.NewService(fakes.NewRole(), noStaffOrgs{}, discardLogger(), passthroughUnexpected(), fakes.UnitOfWork, role.WithLimits(l))
	handlers.NewRoleHandler(x.Deps, roles).Register(x.mux)
	rec := x.do(t, x.owner, http.MethodPost, "/orgs/acme/roles", url.Values{"name": {"Analyst"}, "perm": {"sheets:read"}})
	assertLimitRefusal(t, rec, http.StatusUnprocessableEntity, "ACME can have 0 custom roles.")
}

func TestConsoleRefusal_APIKeyMint(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, path string
		key        limits.Key
		form       url.Values
		want       string
	}{
		{"project", "/orgs/acme/projects/alpha/apikeys", limits.ProjectAPIKeys,
			url.Values{"name": {"ci"}, "scopes": {authn.ScopeSheetsRead}, "expires_in": {"30"}}, "This project can have 0 API keys."},
		{"org", "/orgs/acme/apikeys", limits.OrgAPIKeys,
			url.Values{"name": {"ci"}, "scopes": {authn.ScopeSheetsRead}, "grant": {"all"}, "expires_in": {"30"}}, "can have 0 organization and personal API keys."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			x := newAPIKeyWebFixture(t)
			x.Cfg.Mode = config.ModeCloud
			sub := limits.Subject{Kind: limits.SubjectOrg, ID: x.org}
			if tc.key == limits.ProjectAPIKeys {
				sub = limits.Subject{Kind: limits.SubjectProject, ID: x.alpha.ID}
			}
			keys := apikey.NewService(x.Store, apikey.Scheme{}, x.Orgs, projectCatalog{svc: x.Projects}, discardLogger(), passthroughUnexpected(),
				apikey.WithLimits(cloudLimits(t, sub, tc.key, 0), fakes.UnitOfWork))
			x.Mux = http.NewServeMux()
			handlers.NewAPIKeyHandler(x.Deps, x.Projects, keys).Register(x.Mux)
			rec := x.as(t, x.owner, http.MethodPost, tc.path, tc.form)
			body := rec.Body.String()
			assert.Contains(t, body, tc.want)
			assert.Contains(t, body, "LIM001")
			assert.NotContains(t, body, "apikey.error_failed")
			assert.Empty(t, x.orgKeys(t))
		})
	}
}

func TestConsoleRefusal_SpreadsheetRegister(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	f.Cfg.Mode = config.ModeCloud
	c := f.seedCredential(t, credential.KindServiceAccount, "Prod")
	l := cloudLimits(t, limits.Subject{Kind: limits.SubjectProject, ID: f.Project.ID}, limits.ProjectSpreadsheets, 0)
	f.Sprds = spreadsheet.NewService(f.SprdStore, discardLogger(), passthroughUnexpected(), readScopedTokens{svc: f.Creds}, nil,
		writeScopedTokens{svc: f.Creds}, nil, spreadsheet.WithBindGuard(f.Creds), spreadsheet.WithUnitOfWork(fakes.UnitOfWork), spreadsheet.WithLimits(l))
	form := url.Values{"credential_id": {c.ID.String()}, "google_file_id": {testFileID}, "title": {"Q1"}}
	rec := f.do(t, http.MethodPost, f.path("/spreadsheets"), form.Encode())
	assertLimitRefusal(t, rec, http.StatusOK, "This project can have 0 spreadsheets.")
}

func TestConsoleRefusal_CredentialUpload(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	f.Cfg.Mode = config.ModeCloud
	l := cloudLimits(t, limits.Subject{Kind: limits.SubjectProject, ID: f.Project.ID}, limits.ProjectCredentials, 0)
	f.Creds = credential.NewService(f.CredStore, discardLogger(), passthroughUnexpected(), f.Sealer,
		credential.WithGoogleOAuth(testOAuthConfig(f.Google.tokenURL)), credential.WithLimits(l, fakes.UnitOfWork))
	rec := f.upload(t, "Prod", serviceAccount)
	body := rec.Body.String()
	assert.Contains(t, body, "This project can have 0 Google credentials.")
	assert.Contains(t, body, "LIM001")
}

func TestGoogleConnectCallback_LimitRefusalIsNotLoggedAsAnError(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	var logs bytes.Buffer
	f.Deps.Logger = log.New(&logs, "", 0)
	connector, err := gworkspace.NewConnector(testOAuthConfig(f.Google.tokenURL), nil)
	require.NoError(t, err)
	l := cloudLimits(t, limits.Subject{Kind: limits.SubjectProject, ID: f.Project.ID}, limits.ProjectCredentials, 0)
	f.Connect = credential.NewConnectWorkflow(f.CredStore, f.Sealer, connector, f.Deps.Key(web.PurposeGoogleConnect), nil,
		discardLogger(), passthroughUnexpected(), credential.WithConnectLimits(l, fakes.UnitOfWork))
	state := f.startState(t)

	rec := f.do(t, http.MethodGet, "/credentials/google/callback?code=abc&scope="+
		url.QueryEscape(strings.Join(gworkspace.Scopes(), " "))+"&state="+url.QueryEscape(state), "")
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.Empty(t, logs.String(), "a limit refusal is a normal outcome, not an error to log")
}
