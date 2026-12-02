package boot_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/auth"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/user"
	"altalune.id/opensheet/internal/web"
	webhandlers "altalune.id/opensheet/internal/web/handlers"
)

// SECURITY: accepting an invite is a write, so a link opened during a visit is refused, not accepted for the staff member.
func TestSupport_InviteAcceptRefused(t *testing.T) {
	f := newSupportFixture(t)
	rec := f.get(t, f.staff, "/invites/accept?token=any")
	assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), apperror.CodeSupportReadOnly)
}

// SECURITY: the Picker hands the browser a Google access token, so a visit is refused before any token is minted.
func TestSupport_PickerRefusedNoTokenMinted(t *testing.T) {
	srv, _ := newScopeProbeServer(t, config.ModeCloud, func(c *config.Config) { c.Google.Picker.APIKey = "picker-key" })
	f := supportFixtureOn(t, srv)
	state := webhandlers.PickerStateFor(web.DeriveKey(srv.Platform.StateSecret, web.PurposeGooglePicker), "probe-org", "probe-project", f.credID)
	rec := f.get(t, f.staff, "/credentials/google/picker?state="+url.QueryEscape(state))
	assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), apperror.CodeSupportHidden)
	assert.NotContains(t, rec.Body.String(), "picker-key", "the Picker page never renders")
}

func TestSupport_ExitAfterLosingStaff(t *testing.T) {
	f := newSupportFixture(t)
	_, err := f.srv.Platform.Pool.W.ExecContext(t.Context(), "UPDATE "+f.srv.Cfg.DB.TablePrefix+"memberships SET role = 'member' WHERE user_id = ? AND org_id = ?",
		f.staff.UserID.String(), mustSystemOrg(t, f.srv).ID.String())
	require.NoError(t, err)
	rec := f.post(t, f.staff, "/admin/support/exit", url.Values{})
	assert.Equal(t, http.StatusSeeOther, rec.Code, "removed staff can still leave: %s", rec.Body.String())
}

// SECURITY: a token never carries a support visit, so staff reach the data plane only as members, and a visit gives them nothing there.
func TestDataPlane_SupportNeverOnTokens(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true, dataPlane: true})
	staff, err := f.srv.Users.EnsureFromOIDC(t.Context(), user.Claims{Issuer: f.issuer.url, Subject: "staff-subject", Email: "staff-dp@example.com", EmailVerified: true, Name: "Staff"})
	require.NoError(t, err)
	_, err = f.srv.Orgs.BootstrapSingleton(t.Context(), "system", "System", staff.ID)
	require.NoError(t, err)
	token := f.issuer.mintWith(t, controlAudience, []string{authn.ScopeSpreadsheetsRead}, map[string]any{"sub": "staff-subject"})
	rec := f.dataGet(t, token)
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.JSONEq(t, missingSheetBody, rec.Body.String(), "staff hold no data-plane access to an org they do not belong to")
}

// SECURITY: a suspended person's sign-in is refused before the profile upsert, so a suspended account changes nothing.
func TestSuspend_SignInDoesNotUpdateTheProfile(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	owner := f.owner(t)
	require.NoError(t, f.srv.Users.Suspend(staffPrincipalCtx(t, f), owner.ID))
	_, err := f.srv.Auth.LoginOIDC(t.Context(), auth.OIDCClaims{Issuer: f.issuer.url, Subject: tokenSubject, Email: tokenEmail, EmailVerified: true, Name: "Renamed While Suspended"})
	require.True(t, user.IsSuspendedError(err), "got %T: %v", err, err)
	got, err := f.srv.Users.ByID(t.Context(), owner.ID)
	require.NoError(t, err)
	assert.Equal(t, owner.Name, got.Name)
}

func TestSuspend_MCPAnswersWithoutChallenge(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	owner := f.owner(t)
	require.NoError(t, f.srv.Users.Suspend(staffPrincipalCtx(t, f), owner.ID))
	rec := f.call(t, f.issuer.mint(t, mcpAudience, []string{authn.ScopeSpreadsheetsRead}), listToolsBody())
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), apperror.CodeUserSuspended)
	assert.Empty(t, rec.Header().Get("WWW-Authenticate"), "a suspension is not a credential problem")
}
