package invite_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/invite"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/ratelimit"
	"altalune.id/opensheet/internal/platform/ratelimit/memory"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/testutil/fakes"
)

type capHarness struct {
	store *fakes.Invite
	wf    *invite.SendWorkflow
	ctx   context.Context
	orgID uuid.UUID
}

func newCapHarness(t *testing.T, daily int64, members int64) *capHarness {
	t.Helper()
	tc := tenant.Context{OrgID: uuid.New(), UserID: uuid.New()}
	ctx := boundAs(t, tc, "owner")
	lstore := fakes.NewLimits()
	if daily != 0 {
		if err := lstore.SetOverride(ctx, limits.Subject{Kind: limits.SubjectOrg, ID: tc.OrgID}, limits.OrgInvitesDaily, daily, uuid.Nil); err != nil {
			t.Fatal(err)
		}
	}
	a := fakes.NewAudit(t)
	store := fakes.NewInvite()
	unex := 0
	wf := invite.NewSendWorkflow(store, &recordingMailer{}, "https://opensheet.example.test", newTestLogger(), noopUnexpected(&unex),
		invite.WithSendUnitOfWork(a.UoW), invite.WithSendAudit(a.Recording),
		invite.WithSendLimits(limits.NewService(lstore, config.ModeCloud), fakeCounter{members: members, name: "Acme"}),
		invite.WithSendCap(a.Recorder()))
	return &capHarness{store: store, wf: wf, ctx: ctx, orgID: tc.OrgID}
}

func (h *capHarness) send(email string) (*invite.Invite, error) {
	return h.wf.Execute(h.ctx, invite.SendRequest{Email: email, Role: invite.RoleMember})
}

func TestInviteSend_DailyCapRefused(t *testing.T) {
	h := newCapHarness(t, 3, 0)
	for i := range 3 {
		if _, err := h.send(fmt.Sprintf("p%d@example.com", i)); err != nil {
			t.Fatalf("send %d: %v", i, err)
		}
	}
	_, err := h.send("over@example.com")
	le, ok := ratelimit.AsLimitedError(err)
	if !ok {
		t.Fatalf("the fourth invite in a day: err = %T %v, want *LimitedError", err, err)
	}
	if le.RetryAfter <= 0 || le.RetryAfter > 24*time.Hour {
		t.Fatalf("RetryAfter = %s, want within a day", le.RetryAfter)
	}
	if h.store.Len() != 3 {
		t.Fatalf("the refused invite must not be saved, have %d", h.store.Len())
	}
}

func TestInviteSend_DailyCapDefaultIsTwentyInCloud(t *testing.T) {
	def, ok := limits.Lookup(limits.OrgInvitesDaily)
	if !ok || def.Cloud != 20 || def.SelfHosted != limits.Unlimited || !def.Hidden || def.Subject != limits.SubjectOrg {
		t.Fatalf("org.invites_daily = %+v, want hidden org limit 20 in cloud, unlimited self-hosted", def)
	}
}

// SECURITY: the cap counts invite.sent audit events, so a revoke, which deletes the row, refunds nothing.
func TestInviteSend_RevokeAndResendStillCapped(t *testing.T) {
	h := newCapHarness(t, 2, 0)
	inv, err := h.send("a@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.store.Delete(h.ctx, inv.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := h.send("a@example.com"); err != nil {
		t.Fatalf("second send: %v", err)
	}
	if _, err := h.send("b@example.com"); !ratelimit.IsLimitedError(err) {
		t.Fatalf("two sends spent the day's two, err = %v, want *LimitedError", err)
	}
}

func TestInviteSend_ResendReplacesPending(t *testing.T) {
	h := newCapHarness(t, 0, 4)
	if _, err := h.send("a@example.com"); err != nil {
		t.Fatal(err)
	}
	second, err := h.send("A@example.com")
	if err != nil {
		t.Fatalf("a resend at a full org reuses the address's seat: %v", err)
	}
	pending, err := h.store.ListPending(h.ctx, h.orgID)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 || pending[0].ID != second.ID {
		t.Fatalf("pending = %d invites, want only the resend", len(pending))
	}
}

// SECURITY: one org gets at most RecipientRule's burst of invites to one address a day, and spending it never blocks another org's invite to that address.
func TestInviteSend_RecipientCappedPerOrg(t *testing.T) {
	store := fakes.NewInvite()
	unex := 0
	wf := invite.NewSendWorkflow(store, &recordingMailer{}, "https://opensheet.example.test", newTestLogger(), noopUnexpected(&unex),
		invite.WithSendUnitOfWork(fakes.UnitOfWork),
		invite.WithRecipientThrottle(ratelimit.NewThrottle(memory.New(0), nil)))
	busy := boundAs(t, tenant.Context{OrgID: uuid.New(), UserID: uuid.New()}, "owner")
	for i := range invite.RecipientRule().Burst {
		if _, err := wf.Execute(busy, invite.SendRequest{Email: "target@example.com", Role: invite.RoleMember}); err != nil {
			t.Fatalf("send %d: %v", i+1, err)
		}
	}
	for _, email := range []string{" TARGET@example.com", "target+again@example.com"} {
		if _, err := wf.Execute(busy, invite.SendRequest{Email: email, Role: invite.RoleMember}); !ratelimit.IsLimitedError(err) {
			t.Fatalf("%q from the busy org: err = %v, want *LimitedError", email, err)
		}
	}
	other := boundAs(t, tenant.Context{OrgID: uuid.New(), UserID: uuid.New()}, "owner")
	if _, err := wf.Execute(other, invite.SendRequest{Email: "target@example.com", Role: invite.RoleMember}); err != nil {
		t.Fatalf("another org's invite to the same address: %v", err)
	}
}

// SECURITY: a send whose unit of work rolls back spends no recipient budget, so failed attempts cannot lock an address out.
func TestInviteSend_RolledBackSendSpendsNoRecipientBudget(t *testing.T) {
	store := fakes.NewInvite()
	unex := 0
	throttle := ratelimit.NewThrottle(memory.New(0), nil)
	rollback := errors.New("commit failed")
	failing := invite.NewSendWorkflow(store, &recordingMailer{}, "https://opensheet.example.test", newTestLogger(), noopUnexpected(&unex),
		invite.WithSendUnitOfWork(func(ctx context.Context, fn func(context.Context) error) error {
			if err := fn(ctx); err != nil {
				return err
			}
			return rollback
		}),
		invite.WithRecipientThrottle(throttle))
	ctx := boundAs(t, tenant.Context{OrgID: uuid.New(), UserID: uuid.New()}, "owner")
	for i := range invite.RecipientRule().Burst + 1 {
		if _, err := failing.Execute(ctx, invite.SendRequest{Email: "target@example.com", Role: invite.RoleMember}); !errors.Is(err, rollback) {
			t.Fatalf("send %d: err = %v, want the rollback", i+1, err)
		}
	}
	ok := invite.NewSendWorkflow(store, &recordingMailer{}, "https://opensheet.example.test", newTestLogger(), noopUnexpected(&unex),
		invite.WithSendUnitOfWork(fakes.UnitOfWork), invite.WithRecipientThrottle(throttle))
	if _, err := ok.Execute(ctx, invite.SendRequest{Email: "target@example.com", Role: invite.RoleMember}); err != nil {
		t.Fatalf("rolled-back sends spent the address's budget: %v", err)
	}
}

type overSent struct {
	n      int
	oldest time.Time
}

func (o overSent) CountSince(context.Context, string, time.Time) (int, time.Time, error) {
	return o.n, o.oldest, nil
}

// NOTE: past the cap, the oldest send expiring frees no slot, so Retry-After must not point at it.
func TestInviteSend_DailyCapOverMaxRetryAfterIsNotEarly(t *testing.T) {
	tc := tenant.Context{OrgID: uuid.New(), UserID: uuid.New()}
	ctx := boundAs(t, tc, "owner")
	lstore := fakes.NewLimits()
	if err := lstore.SetOverride(ctx, limits.Subject{Kind: limits.SubjectOrg, ID: tc.OrgID}, limits.OrgInvitesDaily, 3, uuid.Nil); err != nil {
		t.Fatal(err)
	}
	unex := 0
	wf := invite.NewSendWorkflow(fakes.NewInvite(), &recordingMailer{}, "https://opensheet.example.test", newTestLogger(), noopUnexpected(&unex),
		invite.WithSendUnitOfWork(fakes.UnitOfWork),
		invite.WithSendLimits(limits.NewService(lstore, config.ModeCloud), fakeCounter{name: "Acme"}),
		invite.WithSendCap(overSent{n: 5, oldest: time.Now().Add(-23 * time.Hour)}))
	_, err := wf.Execute(ctx, invite.SendRequest{Email: "a@example.com", Role: invite.RoleMember})
	le, ok := ratelimit.AsLimitedError(err)
	if !ok {
		t.Fatalf("err = %v, want *LimitedError", err)
	}
	if le.RetryAfter < 23*time.Hour {
		t.Fatalf("RetryAfter = %s, want no earlier than the window allows a send", le.RetryAfter)
	}
}
