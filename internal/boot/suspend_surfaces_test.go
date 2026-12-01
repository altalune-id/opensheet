package boot_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/auth"
	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/user"
)

func staffPrincipalCtx(t *testing.T, f *mcpFixture) context.Context {
	t.Helper()
	staff, err := f.srv.Users.Create(t.Context(), user.CreateRequest{Email: "staff-" + uuid.NewString()[:8] + "@example.com", Name: "Staff", Source: user.SourceOIDC})
	require.NoError(t, err)
	_, err = f.srv.Orgs.BootstrapSingleton(t.Context(), "system", "System", staff.ID)
	require.NoError(t, err)
	return session.PrincipalInto(t.Context(), session.Principal{UserID: staff.ID, Email: staff.Email, Source: session.SourceOIDC})
}

func consoleDo(t *testing.T, f *mcpFixture, p session.Principal, method, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if form != nil {
		req = httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	req.AddCookie(probeCookie(t, f.srv, p))
	rec := httptest.NewRecorder()
	f.srv.Web.ServeHTTP(rec, req)
	return rec
}

func (f *mcpFixture) owner(t *testing.T) *user.User {
	t.Helper()
	u, err := f.srv.Users.EnsureFromOIDC(t.Context(), user.Claims{Issuer: f.issuer.url, Subject: tokenSubject, Email: tokenEmail, EmailVerified: true, Name: "MCP Agent"})
	require.NoError(t, err)
	return u
}

func requireSuspended(t *testing.T, rec *httptest.ResponseRecorder, surface string) {
	t.Helper()
	assert.Equal(t, http.StatusForbidden, rec.Code, "%s: %s", surface, rec.Body.String())
	assert.Contains(t, rec.Body.String(), apperror.CodeUserSuspended, "%s names the suspension", surface)
}

// TestSuspend_RefusedOnEverySurface suspends the org owner and drives each surface through the booted router. SECURITY: one check per surface, so an unmounted gate fails here.
func TestSuspend_RefusedOnEverySurface(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true, dataPlane: true})
	owner := f.owner(t)
	p := session.Principal{UserID: owner.ID, Email: owner.Email, Source: session.SourceOIDC}
	controlToken := f.issuer.mint(t, controlAudience, []string{authn.ScopeSpreadsheetsRead})
	mcpToken := f.issuer.mint(t, mcpAudience, []string{authn.ScopeSpreadsheetsRead})
	require.Equal(t, http.StatusOK, consoleDo(t, f, p, http.MethodGet, "/orgs/mcp-org", nil).Code, "console works before the suspension")
	require.NotEqual(t, http.StatusForbidden, f.dataGet(t, controlToken).Code, "the token works before the suspension")
	orgs, err := f.srv.Orgs.List(t.Context(), owner.ID)
	require.NoError(t, err)
	projCtx := tenant.WithProject(bindAs(t, f.srv, tenant.Context{OrgID: orgs[0].ID, UserID: owner.ID}), uuid.MustParse(f.projectID))
	_, key, err := f.srv.APIKeys.Mint(projCtx, "reader", []string{authn.ScopeSpreadsheetsRead}, nil, soon())
	require.NoError(t, err)
	require.NotContains(t, f.dataGet(t, key).Body.String(), apperror.CodeSheetNotFound, "the key passes the authorizer before the suspension")

	require.NoError(t, f.srv.Users.Suspend(staffPrincipalCtx(t, f), owner.ID))

	_, err = f.srv.Auth.LoginOIDC(t.Context(), auth.OIDCClaims{Issuer: f.issuer.url, Subject: tokenSubject, Email: tokenEmail, EmailVerified: true})
	assert.True(t, user.IsSuspendedError(err), "sign-in: got %T: %v", err, err)

	rec := consoleDo(t, f, p, http.MethodGet, "/orgs/mcp-org", nil)
	assert.Equal(t, http.StatusForbidden, rec.Code, "console")
	assert.Contains(t, rec.Body.String(), "data-suspended", "console")
	for _, path := range []string{"/signup/complete", "/welcome", "/invites/accept?token=any"} {
		rec := consoleDo(t, f, p, http.MethodGet, path, nil)
		assert.Equal(t, http.StatusSeeOther, rec.Code, "%s: %s", path, rec.Body.String())
		assert.Contains(t, rec.Header().Get("Location"), "/login", "%s treats a suspended user as signed out", path)
	}

	requireSuspended(t, f.connectRPC(t, controlToken, projectListProcedure, map[string]any{}), "procedure")
	requireSuspended(t, f.call(t, mcpToken, listToolsBody()), "MCP")
	requireSuspended(t, f.dataGet(t, controlToken), "data-plane token")
	keyRec := f.dataGet(t, key)
	assert.Equal(t, http.StatusNotFound, keyRec.Code, "a key stops with its suspended creator")
	assert.JSONEq(t, missingSheetBody, keyRec.Body.String(), "the data plane's masked answer for any bad key, so its holder learns nothing")

	sys, err := f.srv.Orgs.SystemOrg(t.Context())
	require.NoError(t, err)
	entries, err := f.srv.Audit.List(authz.AsSystem(tenant.Into(t.Context(), tenant.Context{OrgID: sys.ID})), audit.Filter{})
	require.NoError(t, err)
	require.NotEmpty(t, entries)
	assert.Equal(t, "user.suspended", entries[0].Action, "the suspension lands in the system org's log")
	assert.Equal(t, owner.ID.String(), entries[0].TargetID)

	require.NoError(t, f.srv.Users.Unsuspend(staffPrincipalCtx(t, f), owner.ID))
	assert.Equal(t, http.StatusOK, consoleDo(t, f, p, http.MethodGet, "/orgs/mcp-org", nil).Code, "unsuspend restores access")
	assert.NotContains(t, f.dataGet(t, key).Body.String(), apperror.CodeSheetNotFound, "unsuspend restores the key")
}

// SECURITY: staff cannot suspend staff, themselves included, and a non-staff caller learns nothing.
func TestSuspend_StaffCannotSuspendStaff(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	ctx := staffPrincipalCtx(t, f)
	self := session.PrincipalFrom(ctx).UserID
	assert.True(t, user.IsStaffProtectedError(f.srv.Users.Suspend(ctx, self)), "self")

	other := staffPrincipalCtx(t, f)
	assert.True(t, user.IsStaffProtectedError(f.srv.Users.Suspend(ctx, session.PrincipalFrom(other).UserID)), "another staff member")

	owner := f.owner(t)
	err := f.srv.Users.Suspend(session.PrincipalInto(t.Context(), session.Principal{UserID: owner.ID}), self)
	assert.True(t, user.IsNotFoundError(err), "a non-staff caller gets not found: %T %v", err, err)
}
