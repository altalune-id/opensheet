package boot_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	spreadsheetv1 "altalune.id/opensheet/gen/go/spreadsheet/v1"
	"altalune.id/opensheet/gen/go/spreadsheet/v1/spreadsheetv1connect"
	"altalune.id/opensheet/internal/apikey"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/user"
)

func seedCredentialRow(t *testing.T, f *mcpFixture, orgID, projectID, connector uuid.UUID, kind string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := f.srv.Platform.Pool.W.ExecContext(t.Context(), "INSERT INTO "+f.srv.Cfg.DB.TablePrefix+"credentials (id, org_id, project_id, name, kind, authorized_by_user_id, sealed, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, x'00', ?, ?)",
		id.String(), orgID.String(), projectID.String(), "cred-"+id.String()[:8], kind, connector.String(), now, now)
	require.NoError(t, err)
	return id
}

func requirePermissionDenied(t *testing.T, err error) {
	t.Helper()
	cerr, ok := errors.AsType[*connect.Error](err)
	require.True(t, ok, "want a connect error, got %v", err)
	require.Equal(t, connect.CodePermissionDenied, cerr.Code(), "err = %v", err)
}

// TestRegister_RefusedOnEverySurface drives Create, Update and Provision on the real wiring with a member's key: none may bind a credential the owner connected. The console twin is TestConsole_RegisterOthersCredentialRefused; MCP exposes no spreadsheet tool.
func TestRegister_RefusedOnEverySurface(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	ctx := t.Context()
	o, err := f.srv.Orgs.BySlug(ctx, "mcp-org")
	require.NoError(t, err)
	projectID := uuid.MustParse(f.projectID)
	member, err := f.srv.Users.Create(ctx, user.CreateRequest{Email: "bind-member@example.com", Name: "Bind Member", Source: user.SourceOIDC})
	require.NoError(t, err)
	_, err = f.srv.Orgs.AddMember(tenant.WithOrg(ctx, o.ID), o.ID, member.ID, org.RoleMember)
	require.NoError(t, err)
	memberCtx := bindAs(t, f.srv, tenant.Context{OrgID: o.ID, UserID: member.ID})
	_, token, err := f.srv.APIKeys.MintPersonal(memberCtx, "bind", []string{authn.ScopeSpreadsheetsWrite, authn.ScopeSheetsAdmin, authn.ScopeCredentialsWrite}, apikey.ProjectGrant{All: true}, soon())
	require.NoError(t, err)

	web := httptest.NewServer(f.srv.Web)
	t.Cleanup(web.Close)
	client := spreadsheetv1connect.NewSpreadsheetServiceClient(http.DefaultClient, web.URL+"/api")
	bearer := func(h http.Header) { h.Set("Authorization", "Bearer "+token) }

	for _, kind := range []string{"google_oauth", "service_account"} {
		owners := seedCredentialRow(t, f, o.ID, projectID, o.OwnerID, kind).String()

		create := connect.NewRequest(&spreadsheetv1.CreateRequest{ProjectId: f.projectID, CredentialId: owners, GoogleFileId: "1AbC-_dEf", Title: "Q1"})
		bearer(create.Header())
		_, err = client.Create(ctx, create)
		requirePermissionDenied(t, err)

		sprdID := uuid.New()
		now := time.Now().UTC().Format(time.RFC3339Nano)
		mine := seedCredentialRow(t, f, o.ID, projectID, member.ID, "google_oauth")
		_, err = f.srv.Platform.Pool.W.ExecContext(ctx, "INSERT INTO "+f.srv.Cfg.DB.TablePrefix+"spreadsheets (id, org_id, project_id, credential_id, google_file_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
			sprdID.String(), o.ID.String(), f.projectID, mine.String(), "file-"+kind, now, now)
		require.NoError(t, err)
		update := connect.NewRequest(&spreadsheetv1.UpdateRequest{ProjectId: f.projectID, SpreadsheetId: sprdID.String(), CredentialId: &owners})
		bearer(update.Header())
		_, err = client.Update(ctx, update)
		requirePermissionDenied(t, err)

		other := seedCredentialRow(t, f, o.ID, projectID, member.ID, kind).String()
		own := connect.NewRequest(&spreadsheetv1.UpdateRequest{ProjectId: f.projectID, SpreadsheetId: sprdID.String(), CredentialId: &other})
		bearer(own.Header())
		_, err = client.Update(ctx, own)
		require.NoError(t, err, "a member rebinds to a credential they connected")

		provision := connect.NewRequest(&spreadsheetv1.ProvisionRequest{
			ProjectId: f.projectID, CredentialId: owners, Title: "Budget", IdempotencyKey: "bind-" + kind,
			Tabs: []*spreadsheetv1.ProvisionTab{{Title: "Q1", Slug: "q1-" + strings.ReplaceAll(kind, "_", "-"), Headers: []string{"id"}}},
		})
		bearer(provision.Header())
		_, err = client.Provision(ctx, provision)
		requirePermissionDenied(t, err)
	}
}
