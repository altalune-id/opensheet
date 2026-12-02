package controlplane_test

import (
	"errors"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	apperrorv1 "altalune.id/opensheet/gen/go/apperror/v1"
	orgv1 "altalune.id/opensheet/gen/go/org/v1"
	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/session"
)

func (f *multiOrgFixture) listMembers(t *testing.T, orgQuery string) (*connect.Response[orgv1.ListMembersResponse], error) {
	t.Helper()
	req := connect.NewRequest(&orgv1.ListMembersRequest{Org: orgQuery})
	withBearer(req.Header())
	return f.h.memberClient().ListMembers(t.Context(), req)
}

func errorDetail(t *testing.T, err error) (connect.Code, *apperrorv1.ErrorDetail) {
	t.Helper()
	var cerr *connect.Error
	require.True(t, errors.As(err, &cerr), "err = %v", err)
	require.NotEmpty(t, cerr.Details(), "err = %v", err)
	msg, dErr := cerr.Details()[0].Value()
	require.NoError(t, dErr)
	ed, ok := msg.(*apperrorv1.ErrorDetail)
	require.True(t, ok)
	return cerr.Code(), ed
}

func TestListMembers_MultiOrgTokenNeedsOrg(t *testing.T) {
	userID := uuid.New()
	f := newMultiOrgFixture(t, userID, func(*multiOrgFixture) session.Principal { return multiOrgToken(userID) })

	_, err := f.listMembers(t, "")
	code, ed := errorDetail(t, err)
	require.Equal(t, connect.CodeFailedPrecondition, code)
	require.Equal(t, apperror.CodeOrgChoiceRequired, ed.GetCode())
	require.Equal(t, "first-org,second-org", ed.GetMeta()["orgs"], "the refusal names both orgs, and only the caller's")
}

func TestListMembers_MultiOrgTokenPicksNamedOrg(t *testing.T) {
	userID := uuid.New()
	f := newMultiOrgFixture(t, userID, func(*multiOrgFixture) session.Principal { return multiOrgToken(userID) })
	m, err := org.NewMembership(f.secondID, uuid.New(), org.RoleMember)
	require.NoError(t, err)
	require.NoError(t, f.h.orgs.SaveMembership(t.Context(), m))

	for _, q := range []string{"second-org", f.secondID.String()} {
		resp, err := f.listMembers(t, q)
		require.NoError(t, err, "org %q", q)
		require.Len(t, resp.Msg.GetMembers(), 2, "org %q lists second-org's two members", q)
	}
	resp, err := f.listMembers(t, "first-org")
	require.NoError(t, err)
	require.Len(t, resp.Msg.GetMembers(), 1)
}

func TestListMembers_NamedOrgNotAMemberNotFound(t *testing.T) {
	userID := uuid.New()
	for name, active := range map[string]func(*multiOrgFixture) uuid.UUID{
		"no active org":  func(*multiOrgFixture) uuid.UUID { return uuid.Nil },
		"active org set": func(f *multiOrgFixture) uuid.UUID { return f.firstID },
	} {
		t.Run(name, func(t *testing.T) {
			f := newMultiOrgFixture(t, userID, func(f *multiOrgFixture) session.Principal {
				p := multiOrgToken(userID)
				p.ActiveOrgID = active(f)
				return p
			})
			for _, q := range []string{"foreign-org", f.foreignID.String()} {
				_, err := f.listMembers(t, q)
				require.Equal(t, connect.CodeNotFound, connectCode(err), "org %q: a non-member org must read as not found: %v", q, err)
			}
		})
	}
}

func TestListMembers_KeyIgnoresOrgField(t *testing.T) {
	f := newMultiOrgFixture(t, uuid.New(), func(f *multiOrgFixture) session.Principal {
		p := keyPrincipal(f.firstID)
		p.Scopes = append(p.Scopes, "members:read")
		return p
	})
	m, err := org.NewMembership(f.secondID, uuid.New(), org.RoleMember)
	require.NoError(t, err)
	require.NoError(t, f.h.orgs.SaveMembership(t.Context(), m))

	for _, q := range []string{"", "second-org", "foreign-org", f.foreignID.String()} {
		resp, err := f.listMembers(t, q)
		require.NoError(t, err, "org %q", q)
		require.Len(t, resp.Msg.GetMembers(), 1, "a key lists its own org's members whatever org it names")
	}
}
