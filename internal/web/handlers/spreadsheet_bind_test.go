package handlers_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/credential"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/user"
)

func (f *sheetsFixture) asMember(t *testing.T) {
	t.Helper()
	u, err := f.Users.Create(context.Background(), user.CreateRequest{Email: "member@example.com", Name: "Member", Source: user.SourceOIDC})
	require.NoError(t, err)
	m, err := org.NewMembership(f.Org.ID, u.ID, org.RoleMember)
	require.NoError(t, err)
	require.NoError(t, f.OrgStore.SaveMembership(context.Background(), m))
	f.Principal = session.Principal{UserID: u.ID, ActiveOrgID: f.Org.ID, ActiveProjectID: f.Project.ID}
}

func TestConsole_RegisterOthersCredentialRefused(t *testing.T) {
	f := newSheetsFixture(t)
	owners := f.seedCredential(t, credential.KindGoogleOAuth, "Owner's Google")
	f.asMember(t)

	form := url.Values{"credential_id": {owners.ID.String()}, "google_file_id": {testFileID}, "title": {"Q1"}}
	rec := f.do(t, http.MethodPost, f.path("/spreadsheets"), form.Encode())

	require.NotEqual(t, http.StatusSeeOther, rec.Code, "body=%s", rec.Body.String())
	require.Zero(t, f.Google.tokenCalls(), "no Google token may be minted for a refused bind")
	list, err := f.SprdStore.List(context.Background(), f.Org.ID, f.Project.ID)
	require.NoError(t, err)
	require.Empty(t, list)
}

func TestConsole_RebindToOthersCredentialRefused(t *testing.T) {
	f := newSheetsFixture(t)
	owners := f.seedCredential(t, credential.KindServiceAccount, "Owner's robot")
	f.asMember(t)
	mine := f.seedCredential(t, credential.KindGoogleOAuth, "Member's Google")
	sp := f.seedSpreadsheet(t, mine.ID)

	form := url.Values{"title": {sp.Title}, "credential_id": {owners.ID.String()}}
	f.do(t, http.MethodPost, f.path("/spreadsheets/"+sp.ID.String()), form.Encode())

	got, err := f.SprdStore.ByID(context.Background(), sp.ID)
	require.NoError(t, err)
	require.Equal(t, mine.ID, got.CredentialID, "a member must not rebind to a credential another person connected")
}

func TestConsole_RegisterOwnCredentialMemberAllowed(t *testing.T) {
	f := newSheetsFixture(t)
	f.asMember(t)
	mine := f.seedCredential(t, credential.KindGoogleOAuth, "Member's Google")

	form := url.Values{"credential_id": {mine.ID.String()}, "google_file_id": {testFileID}, "title": {"Q1"}}
	rec := f.do(t, http.MethodPost, f.path("/spreadsheets"), form.Encode())

	require.Equal(t, http.StatusSeeOther, rec.Code, "body=%s", rec.Body.String())
}
