package authz_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/testutil/fakes"
)

type staffSet map[uuid.UUID]bool

func (s staffSet) IsStaff(_ context.Context, id uuid.UUID) (bool, error) { return s[id], nil }

// SECURITY: a non-member on a live visit holds the read permissions, over every project, only while still staff and only in the visited org.
func TestBind_SupportVisitReadsOnly(t *testing.T) {
	staff, acme, other := uuid.New(), uuid.New(), uuid.New()
	live := &session.Support{OrgID: acme, Reason: "ticket 42", Until: time.Now().Add(time.Hour)}
	p := session.Principal{UserID: staff, Source: session.SourceOIDC, Support: live}
	bindRO := func(s staffSet, p session.Principal, orgID uuid.UUID, readOnly bool) (context.Context, error) {
		return authz.NewResolver(fakes.NewRoles(), authz.WithStaff(s)).Bind(context.Background(), p, tenant.Context{OrgID: orgID, UserID: p.UserID, ReadOnly: readOnly})
	}
	bind := func(s staffSet, p session.Principal, orgID uuid.UUID) (context.Context, error) {
		return bindRO(s, p, orgID, true)
	}
	_, err := bindRO(staffSet{staff: true}, p, acme, false)
	require.True(t, authn.IsUnauthorizedError(err), "a visit holds nothing outside a read-only scope: %v", err)

	ctx, err := bind(staffSet{staff: true}, p, acme)
	require.NoError(t, err)
	held := authz.Held(ctx)
	require.NotEmpty(t, held)
	require.True(t, slices.ContainsFunc(held, func(h authz.Permission) bool { return h == authz.SheetsRead }))
	for _, h := range held {
		require.True(t, strings.HasSuffix(string(h), ":read"), "a visit holds %s", h)
	}
	require.Error(t, authz.Can(ctx, authz.CachePurge), "never cache:purge")
	require.True(t, session.PrincipalFrom(ctx).Member.All, "a visit reaches every project of the org")

	_, err = bind(staffSet{}, p, acme)
	require.True(t, authn.IsUnauthorizedError(err), "no longer staff: %v", err)
	_, err = bind(staffSet{staff: true}, p, other)
	require.True(t, authn.IsUnauthorizedError(err), "another org: %v", err)
	expired := p
	expired.Support = &session.Support{OrgID: acme, Until: time.Now().Add(-time.Minute)}
	_, err = bind(staffSet{staff: true}, expired, acme)
	require.True(t, authn.IsUnauthorizedError(err), "an expired visit: %v", err)
	token := p
	token.Source = session.SourceToken
	_, err = bind(staffSet{staff: true}, token, acme)
	require.True(t, authn.IsUnauthorizedError(err), "a visit never applies to a token: %v", err)
}
