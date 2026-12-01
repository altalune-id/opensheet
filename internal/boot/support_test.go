package boot_test

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/boot"
	"altalune.id/opensheet/internal/legal"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/user"
)

const (
	sentinelTitle = "SENTINEL-TITLE-Payroll"
	sentinelTab   = "SENTINEL-TAB-Salaries"
	sentinelCell  = "SENTINEL-CELL-90210"
	sentinelEmail = "sentinel-google@example.com"
	sentinelHead  = "SENTINEL-HEADER-ssn"
	sentinelSlug  = "sentinel-slug-salaries"
)

type supportFixture struct {
	srv       *boot.Server
	staff     session.Principal
	owner     uuid.UUID
	org       *org.Org
	projectID uuid.UUID
	sheetID   uuid.UUID
	ssID      uuid.UUID
	credID    uuid.UUID
}

func newSupportFixture(t *testing.T) *supportFixture {
	t.Helper()
	srv, _ := newScopeProbeServer(t, config.ModeCloud)
	return supportFixtureOn(t, srv)
}

func supportFixtureOn(t *testing.T, srv *boot.Server) *supportFixture {
	t.Helper()
	ctx := context.Background()
	staff, err := srv.Users.Create(ctx, user.CreateRequest{Email: "probe-staff@example.com", Name: "Staff", Source: user.SourceOIDC})
	require.NoError(t, err)
	_, err = srv.Orgs.BootstrapSingleton(ctx, "ops", "Ops", staff.ID)
	require.NoError(t, err)
	owner, err := srv.Users.Create(ctx, user.CreateRequest{Email: "probe-owner@example.com", Name: "Owner", Source: user.SourceOIDC})
	require.NoError(t, err)
	o, err := srv.Orgs.Create(ctx, org.CreateRequest{Slug: "probe-org", Name: "Probe Org", OwnerID: owner.ID})
	require.NoError(t, err)
	p, err := srv.Projects.Create(authz.AsSystem(bindAs(t, srv, tenantOf(o.ID, owner.ID))), o.ID, "probe-project", "Probe Project")
	require.NoError(t, err)
	f := &supportFixture{srv: srv, owner: owner.ID, org: o, projectID: p.ID,
		staff: session.Principal{UserID: staff.ID, Email: staff.Email, Source: session.SourceOIDC,
			Support: &session.Support{OrgID: o.ID, Reason: "ticket 42", Until: time.Now().Add(time.Hour), EventID: uuid.New()}}}
	f.seedGoogleData(t)
	return f
}

func (f *supportFixture) seedGoogleData(t *testing.T) {
	t.Helper()
	w, pfx := f.srv.Platform.Pool.W, f.srv.Cfg.DB.TablePrefix
	now := time.Now().UTC().Format(time.RFC3339Nano)
	f.credID, f.ssID, f.sheetID = uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO " + pfx + "credentials (id, org_id, project_id, name, kind, google_account_email, authorized_by_user_id, sealed, created_at, updated_at) VALUES (?, ?, ?, ?, 'google_oauth', ?, ?, x'00', ?, ?)",
			[]any{f.credID.String(), f.org.ID.String(), f.projectID.String(), sentinelEmail, sentinelEmail, f.owner.String(), now, now}},
		{"INSERT INTO " + pfx + "spreadsheets (id, org_id, project_id, credential_id, google_file_id, title, created_at, updated_at) VALUES (?, ?, ?, ?, 'file-probe', ?, ?, ?)",
			[]any{f.ssID.String(), f.org.ID.String(), f.projectID.String(), f.credID.String(), sentinelTitle, now, now}},
		{"INSERT INTO " + pfx + "sheets (id, org_id, project_id, spreadsheet_id, tab, slug, header_columns, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
			[]any{f.sheetID.String(), f.org.ID.String(), f.projectID.String(), f.ssID.String(), sentinelTab, sentinelSlug, `["` + sentinelHead + `"]`, now, now}},
		{"INSERT INTO " + pfx + "sheet_snapshots (sheet_id, tab, etag, payload, fetched_at, expires_at, org_id, project_id) VALUES (?, ?, 'etag', ?, ?, ?, ?, ?)",
			[]any{f.sheetID.String(), sentinelTab, []byte(`[{"amount":"` + sentinelCell + `"}]`), now, time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano), f.org.ID.String(), f.projectID.String()}},
	} {
		_, err := w.ExecContext(t.Context(), q.sql, q.args...)
		require.NoError(t, err)
	}
}

func (f *supportFixture) get(t *testing.T, p session.Principal, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(probeCookie(t, f.srv, p))
	rec := httptest.NewRecorder()
	f.srv.Web.ServeHTTP(rec, req)
	return rec
}

func (f *supportFixture) post(t *testing.T, p session.Principal, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://example.com")
	req.AddCookie(probeCookie(t, f.srv, p))
	rec := httptest.NewRecorder()
	f.srv.Web.ServeHTTP(rec, req)
	return rec
}

func (f *supportFixture) visitPaths() []string {
	var out []string
	for _, rt := range probeRoutes() {
		if rt.method != http.MethodGet {
			continue
		}
		path := rt.path
		switch {
		case strings.Contains(path, "/spreadsheets/"):
			path = reUUID.ReplaceAllString(path, f.ssID.String())
		case strings.Contains(path, "/sheets/"):
			path = reUUID.ReplaceAllString(path, f.sheetID.String())
		}
		out = append(out, path)
	}
	return append(out, "/credentials/google/picker?state=any")
}

func tenantOf(orgID, userID uuid.UUID) tenant.Context {
	return tenant.Context{OrgID: orgID, UserID: userID}
}

func mustSystemOrg(t *testing.T, srv *boot.Server) *org.Org {
	t.Helper()
	o, err := srv.Orgs.SystemOrg(t.Context())
	require.NoError(t, err)
	return o
}

func dbDigest(t *testing.T, conn *sql.DB, prefix string) map[string][32]byte {
	t.Helper()
	ctx := context.Background()
	rows, err := conn.QueryContext(ctx, "SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
	require.NoError(t, err)
	var tables []string
	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))
		if name != prefix+"sessions" {
			tables = append(tables, name)
		}
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	out := make(map[string][32]byte, len(tables))
	for _, table := range tables {
		rs, err := conn.QueryContext(ctx, "SELECT * FROM "+table+" ORDER BY 1")
		require.NoError(t, err)
		cols, err := rs.Columns()
		require.NoError(t, err)
		h := sha256.New()
		for rs.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			require.NoError(t, rs.Scan(ptrs...))
			_, _ = fmt.Fprintf(h, "%v\n", vals)
		}
		require.NoError(t, rs.Err())
		require.NoError(t, rs.Close())
		out[table] = [32]byte(h.Sum(nil))
	}
	return out
}

// TestReadOnlyGET_NoLazyWrites walks every console GET in the visited org as staff on a live visit. SECURITY: a GET that writes lazily would let a read-only visit change the org.
func TestReadOnlyGET_NoLazyWrites(t *testing.T) {
	f := newSupportFixture(t)
	conn, pfx := f.srv.Platform.Pool.W, f.srv.Cfg.DB.TablePrefix
	walked := 0
	for _, path := range f.visitPaths() {
		walked++
		t.Run(path, func(t *testing.T) {
			before := dbDigest(t, conn, pfx)
			rec := f.get(t, f.staff, path)
			require.Less(t, rec.Code, 500, "body=%s", rec.Body.String())
			require.NotEqual(t, "/admin", rec.Header().Get("Location"), "a live visit is not bounced")
			for name, sum := range dbDigest(t, conn, pfx) {
				require.Equal(t, before[name], sum, "a support GET wrote to %s", name)
			}
			if rec.Code == http.StatusOK && strings.Contains(rec.Body.String(), "<html") && (strings.HasPrefix(path, "/orgs/") || strings.HasPrefix(path, "/admin")) {
				require.Contains(t, rec.Body.String(), "data-support-banner", "every full page shows the support banner")
			}
		})
	}
	require.Greater(t, walked, 15, "the walk covers the org and project pages")
}

// TestSupport_PagesHideGoogleData walks every console page as the owner, then as staff on a visit. SECURITY: Google's Limited Use policy forbids staff reading Google user data, so no sentinel may reach a visit.
func TestSupport_PagesHideGoogleData(t *testing.T) {
	f := newSupportFixture(t)
	owner := session.Principal{UserID: f.owner, Source: session.SourceOIDC}
	sentinels := []string{sentinelTitle, sentinelTab, sentinelCell, sentinelEmail, sentinelHead, sentinelSlug}
	seen := map[string]bool{}
	for _, path := range f.visitPaths() {
		body := f.get(t, owner, path).Body.String()
		for _, s := range sentinels {
			if strings.Contains(body, s) {
				seen[s] = true
			}
		}
	}
	for _, s := range []string{sentinelTitle, sentinelTab, sentinelEmail, sentinelSlug} {
		require.True(t, seen[s], "the owner sees %s somewhere, or the walk proves nothing", s)
	}
	for _, path := range f.visitPaths() {
		rec := f.get(t, f.staff, path)
		for _, s := range sentinels {
			assert.NotContains(t, rec.Body.String(), s, "%s shows %s during a visit", path, s)
		}
	}
}

func TestSupport_PreviewRefusedNoGoogleCall(t *testing.T) {
	f := newSupportFixture(t)
	rec := f.get(t, f.staff, "/orgs/probe-org/projects/probe-project/sheets/"+f.sheetID.String()+"/preview")
	assert.Contains(t, rec.Body.String(), apperror.CodeSupportHidden, "preview: %d %s", rec.Code, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), sentinelCell)
}

func TestSupport_ReachesEveryProjectDespiteNoGrant(t *testing.T) {
	f := newSupportFixture(t)
	rec := f.get(t, f.staff, "/orgs/probe-org/projects/probe-project/overview")
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

func TestSupport_OnlyTheVisitedOrg(t *testing.T) {
	f := newSupportFixture(t)
	stranger, err := f.srv.Users.Create(t.Context(), user.CreateRequest{Email: "stranger@example.com", Name: "Stranger", Source: user.SourceOIDC})
	require.NoError(t, err)
	other, err := f.srv.Orgs.Create(t.Context(), org.CreateRequest{Slug: "other-org", Name: "Other Org", OwnerID: stranger.ID})
	require.NoError(t, err)
	require.NotEqual(t, other.ID, f.org.ID)
	assert.Equal(t, http.StatusNotFound, f.get(t, f.staff, "/orgs/other-org").Code)
}

func TestSupport_ExpiredVisitEnds(t *testing.T) {
	f := newSupportFixture(t)
	p := f.staff
	p.Support = &session.Support{OrgID: f.org.ID, Reason: "old", Until: time.Now().Add(-time.Minute)}
	rec := f.get(t, p, "/orgs/probe-org")
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/admin", rec.Header().Get("Location"))
}

func TestSupport_NoLongerStaffRefused(t *testing.T) {
	f := newSupportFixture(t)
	_, err := f.srv.Platform.Pool.W.ExecContext(t.Context(), "UPDATE "+f.srv.Cfg.DB.TablePrefix+"memberships SET role = 'member' WHERE user_id = ? AND org_id = ?",
		f.staff.UserID.String(), mustSystemOrg(t, f.srv).ID.String())
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, f.get(t, f.staff, "/orgs/probe-org").Code)
}

// SECURITY: SQLite has no read-only transaction, so the console gate is the only guard here.
func TestSupport_NonGETRefused(t *testing.T) {
	f := newSupportFixture(t)
	for _, path := range []string{"/orgs/probe-org/projects", "/orgs/probe-org/projects/probe-project/sheets/" + f.sheetID.String() + "/delete", "/orgs/ops/projects"} {
		rec := f.post(t, f.staff, path, url.Values{"name": {"Hacked"}, "slug": {"hacked"}})
		assert.Equal(t, http.StatusForbidden, rec.Code, "%s: %s", path, rec.Body.String())
		assert.Contains(t, rec.Body.String(), apperror.CodeSupportReadOnly, path)
	}
	rec := f.post(t, f.staff, "/orgs", url.Values{"name": {"Hacked"}, "slug": {"hacked-org"}})
	assert.GreaterOrEqual(t, rec.Code, 300, "a session-only write is signed out during a visit")
	_, err := f.srv.Orgs.BySlug(t.Context(), "hacked-org")
	assert.Error(t, err, "no org was created")
	_, err = f.srv.Projects.BySlug(bindAs(t, f.srv, tenantOf(f.org.ID, f.owner)), f.org.ID, "hacked")
	assert.Error(t, err, "no project was created")
	tips := f.post(t, f.staff, "/tips/welcome/seen", url.Values{})
	assert.Contains(t, []int{http.StatusNoContent, http.StatusNotFound}, tips.Code, "a tip dismissal writes nothing")
}

func TestSupport_LogoutAllowed(t *testing.T) {
	f := newSupportFixture(t)
	rec := f.post(t, f.staff, "/logout", url.Values{})
	assert.Less(t, rec.Code, 400, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), apperror.CodeSupportReadOnly)
}

func TestSupport_ReasonRequired(t *testing.T) {
	f := newSupportFixture(t)
	p := f.staff
	p.Support = nil
	rec := f.post(t, p, "/admin/orgs/probe-org/assume", url.Values{"reason": {"  "}})
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), apperror.CodeSupportReasonRequired)
}

func TestAdmin_NonStaff404(t *testing.T) {
	f := newSupportFixture(t)
	owner := session.Principal{UserID: f.owner, Source: session.SourceOIDC}
	for _, path := range []string{"/admin", "/admin/users", "/admin/limits", "/admin/activity", "/admin/orgs/probe-org"} {
		assert.Equal(t, http.StatusNotFound, f.get(t, owner, path).Code, path)
		p := f.staff
		p.Support = nil
		assert.Equal(t, http.StatusOK, f.get(t, p, path).Code, "staff: %s", path)
	}
}

func TestAdmin_SelfHosted404(t *testing.T) {
	srv, _ := newScopeProbeServer(t, config.ModeSelfhosted)
	sys, err := srv.Orgs.SystemOrg(t.Context())
	var admin uuid.UUID
	if err == nil {
		admin = sys.OwnerID
	} else {
		u, cErr := srv.Users.Create(t.Context(), user.CreateRequest{Email: "sh-admin@example.com", Name: "Admin", Source: user.SourceOIDC})
		require.NoError(t, cErr)
		_, err = srv.Orgs.BootstrapSingleton(t.Context(), "ops", "Ops", u.ID)
		require.NoError(t, err)
		admin = u.ID
	}
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.AddCookie(probeCookie(t, srv, session.Principal{UserID: admin, Source: session.SourceOIDC}))
	rec := httptest.NewRecorder()
	srv.Web.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

// SECURITY: entering, renewing and leaving a visit each land in the visited org's log as staff, with the reason.
func TestSupport_EnterRenewExitAudited(t *testing.T) {
	f := newSupportFixture(t)
	p := f.staff
	p.Support = nil
	rec := f.post(t, p, "/admin/orgs/probe-org/assume", url.Values{"reason": {"ticket 7"}})
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())
	require.Equal(t, "/orgs/probe-org", rec.Header().Get("Location"))
	entries, err := f.srv.Audit.List(bindAs(t, f.srv, tenantOf(f.org.ID, f.owner)), audit.Filter{})
	require.NoError(t, err)
	require.NotEmpty(t, entries)
	assert.Equal(t, "support.entered", entries[0].Action)
	assert.Equal(t, audit.ActorStaff, entries[0].ActorKind)
	assert.Equal(t, "ticket 7", entries[0].Reason)

	require.Equal(t, http.StatusSeeOther, f.post(t, f.staff, "/admin/support/renew", url.Values{}).Code)
	require.Equal(t, http.StatusSeeOther, f.post(t, f.staff, "/admin/support/exit", url.Values{}).Code)
	entries, err = f.srv.Audit.List(bindAs(t, f.srv, tenantOf(f.org.ID, f.owner)), audit.Filter{})
	require.NoError(t, err)
	var actions []string
	for _, e := range entries {
		actions = append(actions, e.Action)
	}
	assert.Equal(t, []string{"support.exited", "support.renewed", "support.entered"}, actions)
}

// SECURITY: Activity needs members:write over every project; an admin restricted to some projects, and a member, get the same 404 as a missing page.
func TestActivity_RestrictedGrantGets404(t *testing.T) {
	f := newSupportFixture(t)
	ctx := bindAs(t, f.srv, tenantOf(f.org.ID, f.owner))
	admin, err := f.srv.Users.Create(t.Context(), user.CreateRequest{Email: "restricted-admin@example.com", Name: "Admin", Source: user.SourceOIDC})
	require.NoError(t, err)
	member, err := f.srv.Users.Create(t.Context(), user.CreateRequest{Email: "plain-member@example.com", Name: "Member", Source: user.SourceOIDC})
	require.NoError(t, err)
	_, err = f.srv.Orgs.AddMember(ctx, f.org.ID, admin.ID, org.RoleAdmin)
	require.NoError(t, err)
	_, err = f.srv.Orgs.AddMember(ctx, f.org.ID, member.ID, org.RoleMember)
	require.NoError(t, err)
	require.NoError(t, f.srv.Orgs.SetProjectGrant(ctx, f.org.ID, admin.ID, org.ProjectGrant{ProjectIDs: []uuid.UUID{f.projectID}}))

	as := func(id uuid.UUID) session.Principal { return session.Principal{UserID: id, Source: session.SourceOIDC} }
	assert.Equal(t, http.StatusNotFound, f.get(t, as(admin.ID), "/orgs/probe-org/activity").Code, "restricted admin")
	assert.Equal(t, http.StatusNotFound, f.get(t, as(member.ID), "/orgs/probe-org/activity").Code, "member")
	assert.Equal(t, http.StatusOK, f.get(t, as(f.owner), "/orgs/probe-org/activity").Code, "owner")
	assert.Equal(t, http.StatusOK, f.get(t, f.staff, "/orgs/probe-org/activity").Code, "staff on a visit")
}

// TestReaccept_BootedGateAsksAgainAfterATermsBump drives the mounted gate: an acceptance older than the served terms is asked again, a newer one passes.
func TestReaccept_BootedGateAsksAgainAfterATermsBump(t *testing.T) {
	srv, _ := newScopeProbeServer(t, config.ModeCloud, func(c *config.Config) {
		c.Compliance.RequireAcceptance = true
		c.Compliance.TermsURL = ""
	})
	u, err := srv.Users.Create(t.Context(), user.CreateRequest{Email: "reaccept@example.com", Name: "Reaccept", Source: user.SourceOIDC})
	require.NoError(t, err)
	doc, err := legal.Terms()
	require.NoError(t, err)
	get := func(accepted time.Time) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/orgs", nil)
		req.AddCookie(probeCookie(t, srv, session.Principal{UserID: u.ID, Name: u.Name, Source: session.SourceOIDC, TermsAcceptedAt: accepted}))
		rec := httptest.NewRecorder()
		srv.Web.ServeHTTP(rec, req)
		return rec
	}
	old := get(doc.UpdatedAt.Add(-time.Hour))
	assert.Equal(t, http.StatusSeeOther, old.Code)
	assert.Contains(t, old.Header().Get("Location"), "/welcome")
	assert.NotContains(t, get(doc.UpdatedAt.Add(time.Hour)).Header().Get("Location"), "/welcome")
}
