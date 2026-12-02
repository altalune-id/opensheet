package spreadsheet_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	apperrorv1 "altalune.id/opensheet/gen/go/apperror/v1"
	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/credential"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/spreadsheet"
	"altalune.id/opensheet/internal/testutil/fakes"
)

type bindRig struct {
	creds       *fakes.Credential
	store       *fakes.Spreadsheet
	tokens      *fakeTokenSources
	writeTokens *fakeTokenSources
	google      *googleRecorder
	reads       *atomic.Int64
	svc         *spreadsheet.Service
	flow        *spreadsheet.ProvisionWorkflow
	tc          tenant.Context
	other       uuid.UUID
}

func newBindRig(t *testing.T, opts ...spreadsheet.Option) *bindRig {
	t.Helper()
	r := &bindRig{
		creds:       fakes.NewCredential(),
		store:       fakes.NewSpreadsheet(),
		tokens:      &fakeTokenSources{},
		writeTokens: &fakeTokenSources{},
		google:      &googleRecorder{},
		reads:       &atomic.Int64{},
		tc:          tenant.Context{OrgID: uuid.New(), ProjectID: uuid.New(), UserID: uuid.New()},
		other:       uuid.New(),
	}
	readSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		r.reads.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(readableTabsBody))
	}))
	t.Cleanup(readSrv.Close)
	writeSrv := r.google.server(t)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	unexpected := func(_ context.Context, _ string, err error, _ ...any) *apperror.AppError {
		return apperror.New(apperror.CodeUnexpectedError, err.Error(), codes.Internal,
			&apperrorv1.ErrorDetail{Code: apperror.CodeUnexpectedError}).WithCause(err)
	}
	guard := credential.NewService(r.creds, log, unexpected, nil)
	r.svc = spreadsheet.NewService(r.store, log, unexpected, r.tokens, factoryFor(t, readSrv.URL),
		r.writeTokens, writerFactoryFor(t, writeSrv.URL), append([]spreadsheet.Option{spreadsheet.WithBindGuard(guard)}, opts...)...)
	r.flow = spreadsheet.NewProvisionWorkflow(r.svc, writerFactoryFor(t, writeSrv.URL), r.writeTokens, &fakePublisher{
		published: map[string]spreadsheet.PublishedSheet{}, failOnce: map[string]bool{},
	}, log, unexpected)
	return r
}

func (r *bindRig) credential(t *testing.T, kind credential.Kind, connector uuid.UUID) uuid.UUID {
	t.Helper()
	c, err := credential.New(uuid.Nil, r.tc.OrgID, r.tc.ProjectID, connector, "Google "+string(kind), kind, "a@example.com", []byte("sealed"))
	require.NoError(t, err)
	r.creds.Seed(c)
	return c.ID
}

func (r *bindRig) as(role string) context.Context {
	return fakes.BindRole(context.Background(), r.tc, role)
}

func (r *bindRig) requireNoGoogleCall(t *testing.T) {
	t.Helper()
	require.Empty(t, r.tokens.calls, "no read token may be minted for a refused bind")
	require.Empty(t, r.writeTokens.calls, "no write token may be minted for a refused bind")
	require.Zero(t, r.reads.Load(), "Google must not be read for a refused bind")
	require.Zero(t, r.google.createCount(), "Google must not create a file for a refused bind")
}

func (r *bindRig) seedSpreadsheet(t *testing.T, credentialID uuid.UUID) *spreadsheet.Spreadsheet {
	t.Helper()
	sp, err := spreadsheet.New(r.tc.OrgID, r.tc.ProjectID, credentialID, goodFileID, "Prices")
	require.NoError(t, err)
	require.NoError(t, r.store.Save(context.Background(), sp))
	return sp
}

func TestRegister_OthersOAuthCredentialRefused(t *testing.T) {
	r := newBindRig(t)
	_, err := r.svc.Register(r.as("member"), r.credential(t, credential.KindGoogleOAuth, r.other), goodFileID, "Prices")
	require.True(t, credential.IsNotConnectorError(err), "got %T: %v", err, err)
	r.requireNoGoogleCall(t)
}

func TestRegister_OthersServiceAccountNeedsCredentialsManage(t *testing.T) {
	r := newBindRig(t)
	_, err := r.svc.Register(r.as("member"), r.credential(t, credential.KindServiceAccount, r.other), goodFileID, "Prices")
	require.True(t, authz.IsDeniedError(err), "got %T: %v", err, err)
	r.requireNoGoogleCall(t)
}

func TestRegister_OthersCredentialRefusedBeforeGoogleCall(t *testing.T) {
	r := newBindRig(t)
	_, err := r.svc.Register(r.as("member"), r.credential(t, credential.KindGoogleOAuth, r.other), goodFileID, "Prices")
	require.Error(t, err)
	r.requireNoGoogleCall(t)
	list, err := r.store.List(context.Background(), r.tc.OrgID, r.tc.ProjectID)
	require.NoError(t, err)
	require.Empty(t, list, "a refused bind saves nothing")
}

func TestRegister_OwnCredentialMemberAllowed(t *testing.T) {
	r := newBindRig(t)
	sp, err := r.svc.Register(r.as("member"), r.credential(t, credential.KindGoogleOAuth, r.tc.UserID), goodFileID, "Prices")
	require.NoError(t, err)
	require.Equal(t, goodFileID, sp.GoogleFileID)
}

func TestRegister_AdminOthersCredentialAllowed(t *testing.T) {
	r := newBindRig(t)
	_, err := r.svc.Register(r.as("admin"), r.credential(t, credential.KindServiceAccount, r.other), goodFileID, "Prices")
	require.NoError(t, err)
}

func TestRegister_CredentialOutsideProjectNotFound(t *testing.T) {
	r := newBindRig(t)
	c, err := credential.New(uuid.Nil, r.tc.OrgID, uuid.New(), r.tc.UserID, "Elsewhere", credential.KindGoogleOAuth, "a@example.com", []byte("sealed"))
	require.NoError(t, err)
	r.creds.Seed(c)
	_, err = r.svc.Register(r.as("admin"), c.ID, goodFileID, "Prices")
	require.True(t, credential.IsNotFoundError(err), "got %T: %v", err, err)
	r.requireNoGoogleCall(t)
}

func TestRebind_OthersOAuthCredentialRefused(t *testing.T) {
	r := newBindRig(t)
	sp := r.seedSpreadsheet(t, r.credential(t, credential.KindGoogleOAuth, r.tc.UserID))
	_, err := r.svc.Rebind(r.as("member"), sp.ID, r.credential(t, credential.KindGoogleOAuth, r.other))
	require.True(t, credential.IsNotConnectorError(err), "got %T: %v", err, err)
	got, err := r.store.ByID(context.Background(), sp.ID)
	require.NoError(t, err)
	require.Equal(t, sp.CredentialID, got.CredentialID, "a refused rebind keeps the old credential")
}

func TestRebind_OthersServiceAccountNeedsCredentialsManage(t *testing.T) {
	r := newBindRig(t)
	sp := r.seedSpreadsheet(t, r.credential(t, credential.KindGoogleOAuth, r.tc.UserID))
	_, err := r.svc.Rebind(r.as("member"), sp.ID, r.credential(t, credential.KindServiceAccount, r.other))
	require.True(t, authz.IsDeniedError(err), "got %T: %v", err, err)
}

func TestRebind_AdminOthersCredentialAllowed(t *testing.T) {
	r := newBindRig(t)
	sp := r.seedSpreadsheet(t, r.credential(t, credential.KindGoogleOAuth, r.tc.UserID))
	target := r.credential(t, credential.KindServiceAccount, r.other)
	got, err := r.svc.Rebind(r.as("admin"), sp.ID, target)
	require.NoError(t, err)
	require.Equal(t, target, got.CredentialID)
}

func TestProvision_OthersOAuthCredentialRefused(t *testing.T) {
	r := newBindRig(t)
	_, _, err := r.flow.Run(r.as("member"), validProvision(r.credential(t, credential.KindGoogleOAuth, r.other)))
	require.True(t, credential.IsNotConnectorError(err), "got %T: %v", err, err)
	r.requireNoGoogleCall(t)
}

func TestProvision_OwnCredentialMemberAllowed(t *testing.T) {
	r := newBindRig(t)
	_, sheets, err := r.flow.Run(r.as("member"), validProvision(r.credential(t, credential.KindGoogleOAuth, r.tc.UserID)))
	require.NoError(t, err)
	require.Len(t, sheets, 2)
}

func TestBind_ManagerOthersOAuthCredentialRefused(t *testing.T) {
	for _, role := range []string{"admin", "owner"} {
		t.Run(role, func(t *testing.T) {
			r := newBindRig(t)
			theirs := r.credential(t, credential.KindGoogleOAuth, r.other)

			_, err := r.svc.Register(r.as(role), theirs, goodFileID, "Prices")
			require.True(t, credential.IsNotConnectorError(err), "Register: got %T: %v", err, err)

			sp := r.seedSpreadsheet(t, r.credential(t, credential.KindServiceAccount, r.tc.UserID))
			_, err = r.svc.Rebind(r.as(role), sp.ID, theirs)
			require.True(t, credential.IsNotConnectorError(err), "Rebind: got %T: %v", err, err)

			_, _, err = r.flow.Run(r.as(role), validProvision(theirs))
			require.True(t, credential.IsNotConnectorError(err), "Provision: got %T: %v", err, err)
			r.requireNoGoogleCall(t)
		})
	}
}

func TestRegister_KeyWithoutCredentialsScopeCannotBindCreatorsOAuth(t *testing.T) {
	r := newBindRig(t)
	ctx := r.as("member")
	p := session.PrincipalFrom(ctx)
	p.UserID, p.KeyID, p.KeyOwnerID, p.Source = uuid.Nil, uuid.New(), r.tc.UserID, session.SourceAPIKey
	p.Scopes = []string{"spreadsheets:write"}
	p.Held = []string{string(authz.SpreadsheetsRead), string(authz.SpreadsheetsWrite)}
	ctx = session.PrincipalInto(ctx, p)

	_, err := r.svc.Register(ctx, r.credential(t, credential.KindGoogleOAuth, r.tc.UserID), goodFileID, "Prices")
	require.True(t, credential.IsNotConnectorError(err), "got %T: %v", err, err)
	r.requireNoGoogleCall(t)
}

func TestRegister_KeyWithCredentialsScopeBindsCreatorsOAuth(t *testing.T) {
	r := newBindRig(t)
	ctx := r.as("member")
	p := session.PrincipalFrom(ctx)
	p.UserID, p.KeyID, p.KeyOwnerID, p.Source = uuid.Nil, uuid.New(), r.tc.UserID, session.SourceAPIKey
	p.Scopes = []string{"spreadsheets:write", "credentials:write"}
	p.Held = []string{string(authz.SpreadsheetsRead), string(authz.SpreadsheetsWrite), string(authz.CredentialsWrite)}
	ctx = session.PrincipalInto(ctx, p)

	_, err := r.svc.Register(ctx, r.credential(t, credential.KindGoogleOAuth, r.tc.UserID), goodFileID, "Prices")
	require.NoError(t, err)
}

func TestRebind_UnchangedCredentialSkipsBindCheck(t *testing.T) {
	r := newBindRig(t)
	theirs := r.credential(t, credential.KindGoogleOAuth, r.other)
	sp := r.seedSpreadsheet(t, theirs)

	got, err := r.svc.Rebind(r.as("member"), sp.ID, theirs)
	require.NoError(t, err)
	require.Equal(t, theirs, got.CredentialID)
}
