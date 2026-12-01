package user_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/testutil/fakes"
	"altalune.id/opensheet/internal/user"
)

type joinCounter struct {
	members int64
	joined  int64
	staff   bool
}

func (c joinCounter) CountMembers(context.Context, uuid.UUID) (int64, error)    { return c.members, nil }
func (c joinCounter) CountOrgsJoined(context.Context, uuid.UUID) (int64, error) { return c.joined, nil }
func (joinCounter) OrgName(context.Context, uuid.UUID) (string, error)          { return "Acme", nil }
func (c joinCounter) IsStaff(context.Context, uuid.UUID) (bool, error)          { return c.staff, nil }

func seedCloudInvite(t *testing.T, invites *fakeInvites, orgs *fakeOrgs, email string) uuid.UUID {
	t.Helper()
	orgID, inviteID := uuid.New(), uuid.New()
	if err := orgs.Save(context.Background(), &user.OrgRef{ID: orgID, Slug: orgID.String()[:8], Name: "Acme", OwnerID: uuid.New(), CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	if err := invites.Save(context.Background(), &user.InviteRef{
		ID: inviteID, OrgID: orgID, Email: email, Role: "member", ExpiresAt: time.Now().UTC().Add(time.Hour), AllProjects: true,
	}); err != nil {
		t.Fatal(err)
	}
	return inviteID
}

func (f *fakeInvites) pending(id uuid.UUID) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	inv, ok := f.byID[id]
	return ok && inv.AcceptedAt == nil
}

func limitedOnboard(orgs *fakeOrgs, invites *fakeInvites, c joinCounter) *user.OnboardWorkflow {
	return user.NewOnboardWorkflow(fakes.NewUser(), orgs, newFakeProjects(), invites, user.Policy{Mode: user.PolicyModeCloud},
		newTestLogger(), noopUnexpected(), user.WithOnboardUnitOfWork(fakes.UnitOfWork),
		user.WithOnboardLimits(limits.NewService(fakes.NewLimits(), config.ModeCloud), c))
}

func TestOnboard_AutoAcceptAtJoinedLimitRefused(t *testing.T) {
	t.Parallel()
	orgs, invites := newFakeOrgs(), newFakeInvites()
	inviteID := seedCloudInvite(t, invites, orgs, "alice@example.com")

	_, err := limitedOnboard(orgs, invites, joinCounter{joined: 5}).Onboard(context.Background(), uuid.New(), "alice@example.com")
	sr, ok := errors.AsType[*user.SignupRequiredError](err)
	if !ok {
		t.Fatalf("a limit refusal must not fail sign-in; want *SignupRequiredError, got %T: %v", err, err)
	}
	re, ok := errors.AsType[*limits.ReachedError](sr.JoinRefused)
	if !ok || re.Key != limits.UserOrgsJoined || re.Name != "Acme" {
		t.Fatalf("JoinRefused must carry the user.orgs_joined refusal naming Acme, got %v", sr.JoinRefused)
	}
	if !invites.pending(inviteID) {
		t.Fatal("the invite stays pending, acceptable later by link")
	}
}

func TestOnboard_AutoAcceptFullOrgRefused(t *testing.T) {
	t.Parallel()
	orgs, invites := newFakeOrgs(), newFakeInvites()
	seedCloudInvite(t, invites, orgs, "alice@example.com")

	_, err := limitedOnboard(orgs, invites, joinCounter{members: 5}).Onboard(context.Background(), uuid.New(), "alice@example.com")
	sr, ok := errors.AsType[*user.SignupRequiredError](err)
	if !ok {
		t.Fatalf("want *SignupRequiredError, got %T: %v", err, err)
	}
	if re, ok := errors.AsType[*limits.ReachedError](sr.JoinRefused); !ok || re.Key != limits.OrgMembers {
		t.Fatalf("want org.members, got %v", sr.JoinRefused)
	}
}

func TestOnboard_AutoAcceptStaffExempt(t *testing.T) {
	t.Parallel()
	orgs, invites := newFakeOrgs(), newFakeInvites()
	inviteID := seedCloudInvite(t, invites, orgs, "staff@example.com")
	if _, err := limitedOnboard(orgs, invites, joinCounter{joined: 5, staff: true}).Onboard(context.Background(), uuid.New(), "staff@example.com"); err != nil {
		t.Fatalf("staff skip user.orgs_joined: %v", err)
	}
	if invites.pending(inviteID) {
		t.Fatal("the invite is accepted")
	}
}
