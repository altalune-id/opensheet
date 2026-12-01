package boot_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/cli"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/sheet"
	"altalune.id/opensheet/internal/user"
)

// TestLimitReached_RefusedOnEverySurface pins one refusal across surfaces: the procedure relays LIM001 with limits.Message, and the CLI prints the same text after its code.
func TestLimitReached_RefusedOnEverySurface(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	projectID := uuid.MustParse(f.projectID)
	require.NoError(t, f.srv.Limits.SetOverride(t.Context(), limits.Subject{Kind: limits.SubjectProject, ID: projectID}, limits.ProjectSheets, 0, uuid.Nil))
	re := &limits.ReachedError{Key: limits.ProjectSheets, Max: 0, Reason: limits.ReasonLimit}
	want := limits.Message("en-US", config.ModeCloud, re, f.srv.Cfg.Compliance.ContactEmail)

	token := f.issuer.mint(t, controlAudience, []string{authn.ScopeSheetsAdmin})
	rec := f.connectRPC(t, token, "/api/sheet.v1.SheetService/Create", map[string]any{
		"projectId": f.projectID, "spreadsheetId": uuid.NewString(), "tab": "T", "slug": "refused", "visibility": "key",
	})
	var rpc struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Details []struct {
			Debug struct {
				Code string            `json:"code"`
				Meta map[string]string `json:"meta"`
			} `json:"debug"`
		} `json:"details"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &rpc), "body=%s", rec.Body.String())
	require.Equal(t, "failed_precondition", rpc.Code, "body=%s", rec.Body.String())
	require.Equal(t, want, rpc.Message, "procedure")
	require.Contains(t, rec.Body.String(), "LIM001", "the detail carries the code")

	owner, err := f.srv.Users.EnsureFromOIDC(t.Context(), user.Claims{Issuer: f.issuer.url, Subject: tokenSubject, Email: tokenEmail, EmailVerified: true, Name: "MCP Agent"})
	require.NoError(t, err)
	orgs, err := f.srv.Orgs.List(t.Context(), owner.ID)
	require.NoError(t, err)
	require.Len(t, orgs, 1)
	ctx := tenant.WithProject(bindAs(t, f.srv, tenant.Context{OrgID: orgs[0].ID, UserID: owner.ID}), projectID)
	_, err = f.srv.Sheets.Create(ctx, sheet.CreateRequest{SpreadsheetID: uuid.New(), Tab: "T", Slug: "refused-cli", Visibility: sheet.VisibilityKey})
	require.Equal(t, "LIM001: "+want, cli.ErrorLine(err), "CLI")
}
