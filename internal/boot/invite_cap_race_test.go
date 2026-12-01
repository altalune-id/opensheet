package boot_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/invite"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/ratelimit"
	"altalune.id/opensheet/internal/platform/tenant"
)

func raceSends(t *testing.T, n int, send func(i int) error) []error {
	t.Helper()
	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() {
			<-start
			errs[i] = send(i)
		})
	}
	close(start)
	wg.Wait()
	return errs
}

func assertInviteCapHoldsUnderRace(t *testing.T, f *mcpFixture) {
	t.Helper()
	owner := f.owner(t)
	orgs, err := f.srv.Orgs.List(t.Context(), owner.ID)
	require.NoError(t, err)
	orgID := orgs[0].ID
	ctx := bindAs(t, f.srv, tenant.Context{OrgID: orgID, UserID: owner.ID})
	sub := limits.Subject{Kind: limits.SubjectOrg, ID: orgID}
	require.NoError(t, f.srv.Limits.SetOverride(ctx, sub, limits.OrgMembers, limits.Unlimited, owner.ID))
	require.NoError(t, f.srv.Limits.SetOverride(ctx, sub, limits.OrgInvitesDaily, 3, owner.ID))
	send := func(email string) error {
		_, err := f.srv.Invites.Send(ctx, invite.SendRequest{Email: email, Role: invite.RoleMember})
		return err
	}
	for i := range 2 {
		require.NoError(t, send(fmt.Sprintf("seed-%d@example.com", i)))
	}

	errs := raceSends(t, 6, func(i int) error { return send(fmt.Sprintf("race-%d@example.com", i)) })
	won := 0
	for _, err := range errs {
		if err == nil {
			won++
			continue
		}
		require.True(t, ratelimit.IsLimitedError(err), "a loser must see the daily cap, got %T: %v", err, err)
	}
	require.Equal(t, 1, won, "exactly one send fits under org.invites_daily=3: %v", errs)

	require.NoError(t, f.srv.Limits.SetOverride(ctx, sub, limits.OrgInvitesDaily, limits.Unlimited, owner.ID))
	for _, err := range raceSends(t, invite.RecipientRule().Burst, func(int) error { return send("same@example.com") }) {
		require.NoError(t, err, "concurrent resends to one address replace each other")
	}
	pending, err := f.srv.Invites.ListPending(ctx)
	require.NoError(t, err)
	same := 0
	for _, p := range pending {
		if p.Email == "same@example.com" {
			same++
		}
	}
	require.Equal(t, 1, same, "one pending invite per address")
}

func TestInviteCap_ConcurrentSendsStopAtCap_SQLite(t *testing.T) {
	assertInviteCapHoldsUnderRace(t, newMCPFixture(t, mcpOpts{}))
}
