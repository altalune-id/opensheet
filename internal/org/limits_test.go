package org_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/testutil/fakes"
)

type staffSet map[uuid.UUID]bool

func (s staffSet) IsStaff(_ context.Context, userID uuid.UUID) (bool, error) { return s[userID], nil }

func newLimitedOrgs(t *testing.T, opts ...org.Option) (*org.Service, *fakes.Org, *fakes.Limits) {
	t.Helper()
	store := fakes.NewOrg()
	lim := fakes.NewLimits()
	opts = append([]org.Option{org.WithLimits(limits.NewService(lim, config.ModeCloud))}, opts...)
	return newServiceWithStore(t, store, opts...), store, lim
}

func TestOrgCreate_SecondOrgRefusedInCloud(t *testing.T) {
	svc, store, lim := newLimitedOrgs(t)
	owner := uuid.New()
	ctx := context.Background()

	_, err := svc.Create(ctx, org.CreateRequest{Slug: "first", Name: "First", OwnerID: owner})
	require.NoError(t, err)
	require.NoError(t, svc.CreateAllowed(ctx, uuid.New()), "a person with no org may create one")

	_, err = svc.Create(ctx, org.CreateRequest{Slug: "second", Name: "Second", OwnerID: owner})
	re, ok := errorsAsReached(err)
	require.True(t, ok, "want *limits.ReachedError, got %T: %v", err, err)
	assert.Equal(t, limits.UserOrgsCreated, re.Key)
	assert.Equal(t, int64(1), re.Max)
	_, err = store.BySlug(ctx, "second")
	assert.True(t, org.IsNotFoundError(err), "a refused create leaves no org behind")

	assert.True(t, limits.IsReachedError(svc.CreateAllowed(ctx, owner)), "the console reads the same refusal")
	require.NotEmpty(t, lim.Locked, "Create locks the creator before counting")
	assert.Equal(t, limits.SubjectUser, lim.Locked[0][0].Kind)
}

func TestOrgCreate_JoinedLimitRefused(t *testing.T) {
	svc, store, lim := newLimitedOrgs(t)
	ctx := context.Background()
	user := uuid.New()
	require.NoError(t, lim.SetOverride(ctx, limits.Subject{Kind: limits.SubjectUser, ID: user}, limits.UserOrgsCreated, limits.Unlimited, uuid.Nil))
	for i := range 5 {
		o, err := org.NewOrg("joined-"+string(rune('a'+i)), "Joined", uuid.New())
		require.NoError(t, err)
		require.NoError(t, store.Save(ctx, o))
		m, err := org.NewMembership(o.ID, user, org.RoleMember)
		require.NoError(t, err)
		require.NoError(t, store.SaveMembership(ctx, m))
	}

	_, err := svc.Create(ctx, org.CreateRequest{Slug: "sixth", Name: "Sixth", OwnerID: user})
	re, ok := errorsAsReached(err)
	require.True(t, ok, "want *limits.ReachedError, got %T: %v", err, err)
	assert.Equal(t, limits.UserOrgsJoined, re.Key)
	assert.Equal(t, "Sixth", re.Name)
}

func TestOrgCreate_StaffExempt(t *testing.T) {
	staff := uuid.New()
	svc, _, _ := newLimitedOrgs(t, org.WithStaff(staffSet{staff: true}))
	ctx := context.Background()
	for _, slug := range []string{"one", "two", "three"} {
		_, err := svc.Create(ctx, org.CreateRequest{Slug: slug, Name: slug, OwnerID: staff})
		require.NoError(t, err, slug)
	}
	require.NoError(t, svc.CreateAllowed(ctx, staff))
}

func TestOrgCreate_SystemOrgNotCounted(t *testing.T) {
	svc, store, _ := newLimitedOrgs(t)
	ctx := context.Background()
	owner := uuid.New()
	_, err := svc.BootstrapSingleton(ctx, "system", "System", owner)
	require.NoError(t, err)
	n, err := store.CountCreatedBy(ctx, owner)
	require.NoError(t, err)
	assert.Zero(t, n)
	_, err = svc.Create(ctx, org.CreateRequest{Slug: "mine", Name: "Mine", OwnerID: owner})
	require.NoError(t, err, "the system org counts toward neither limit")
}

func errorsAsReached(err error) (*limits.ReachedError, bool) {
	return errors.AsType[*limits.ReachedError](err)
}
