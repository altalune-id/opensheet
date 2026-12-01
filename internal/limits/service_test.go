package limits_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/testutil/fakes"
)

func TestLimits_ResolveOverridePlanDefault(t *testing.T) {
	org := limits.Subject{Kind: limits.SubjectOrg, ID: uuid.New()}
	project := limits.Subject{Kind: limits.SubjectProject, ID: uuid.New()}
	ctx := context.Background()

	tests := []struct {
		name    string
		mode    config.Mode
		setup   func(*fakes.Limits)
		key     limits.Key
		sub     limits.Subject
		used    int64
		reached bool
		max     int64
		hidden  bool
	}{
		{name: "cloud default", mode: config.ModeCloud, key: limits.OrgProjects, sub: org, used: 3, reached: true, max: 3},
		{name: "under the default", mode: config.ModeCloud, key: limits.OrgProjects, sub: org, used: 2},
		{name: "plan row wins over default", mode: config.ModeCloud, key: limits.OrgProjects, sub: org, used: 3,
			setup: func(f *fakes.Limits) {
				require.NoError(t, f.SetPlan(ctx, limits.DefaultPlan, limits.OrgProjects, 5, uuid.Nil))
			}},
		{name: "plan of the org", mode: config.ModeCloud, key: limits.OrgProjects, sub: org, used: 1, reached: true, max: 1,
			setup: func(f *fakes.Limits) {
				f.SetOrgPlan(org.ID, "pro")
				require.NoError(t, f.SetPlan(ctx, "pro", limits.OrgProjects, 1, uuid.Nil))
			}},
		{name: "override wins over plan", mode: config.ModeCloud, key: limits.OrgProjects, sub: org, used: 4, reached: true, max: 4,
			setup: func(f *fakes.Limits) {
				require.NoError(t, f.SetPlan(ctx, limits.DefaultPlan, limits.OrgProjects, 10, uuid.Nil))
				require.NoError(t, f.SetOverride(ctx, org, limits.OrgProjects, 4, uuid.Nil))
			}},
		{name: "null override is unlimited", mode: config.ModeCloud, key: limits.OrgProjects, sub: org, used: 1000,
			setup: func(f *fakes.Limits) {
				require.NoError(t, f.SetOverride(ctx, org, limits.OrgProjects, limits.Unlimited, uuid.Nil))
			}},
		{name: "deleted override reverts", mode: config.ModeCloud, key: limits.OrgProjects, sub: org, used: 3, reached: true, max: 3,
			setup: func(f *fakes.Limits) {
				require.NoError(t, f.SetOverride(ctx, org, limits.OrgProjects, 50, uuid.Nil))
				require.NoError(t, f.DeleteOverride(ctx, org, limits.OrgProjects))
			}},
		{name: "self-hosted unlimited", mode: config.ModeSelfhosted, key: limits.OrgProjects, sub: org, used: 1000},
		{name: "hidden key", mode: config.ModeCloud, key: limits.ProjectSpreadsheets, sub: project, used: 10, reached: true, max: 10, hidden: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := fakes.NewLimits()
			if tt.setup != nil {
				tt.setup(store)
			}
			svc := limits.NewService(store, tt.mode)
			err := svc.Check(ctx, tt.key, tt.sub, tt.used)
			if !tt.reached {
				require.NoError(t, err)
				return
			}
			re, ok := errors.AsType[*limits.ReachedError](err)
			require.True(t, ok, "want *ReachedError, got %T: %v", err, err)
			assert.Equal(t, tt.key, re.Key)
			assert.Equal(t, tt.max, re.Max)
			assert.Equal(t, limits.ReasonLimit, re.Reason)
			assert.Equal(t, tt.hidden, re.Hidden)
		})
	}
}

func TestService_CheckUnknownKey(t *testing.T) {
	svc := limits.NewService(fakes.NewLimits(), config.ModeCloud)
	err := svc.Check(context.Background(), "nope.never", limits.Subject{Kind: limits.SubjectOrg, ID: uuid.New()}, 0)
	assert.True(t, limits.IsUnknownKeyError(err), "got %T: %v", err, err)
}

func TestLock_RefusesOutsideUnitOfWork(t *testing.T) {
	store := fakes.NewLimits()
	svc := limits.NewService(store, config.ModeCloud)
	err := svc.Lock(context.Background(), limits.Subject{Kind: limits.SubjectOrg, ID: uuid.New()})
	assert.True(t, limits.IsNoUnitOfWorkError(err), "got %T: %v", err, err)
	assert.Empty(t, store.Locked, "no row may be locked outside a transaction")
}

func TestLock_SortsSubjects(t *testing.T) {
	store := fakes.NewLimits()
	svc := limits.NewService(store, config.ModeCloud)
	user := limits.Subject{Kind: limits.SubjectUser, ID: uuid.New()}
	org := limits.Subject{Kind: limits.SubjectOrg, ID: uuid.New()}
	project := limits.Subject{Kind: limits.SubjectProject, ID: uuid.New()}

	require.NoError(t, fakes.UnitOfWork(context.Background(), func(ctx context.Context) error {
		return svc.Lock(ctx, project, org, user)
	}))
	require.Len(t, store.Locked, 1)
	assert.Equal(t, []limits.Subject{user, org, project}, store.Locked[0])
}

func TestCheck_NamesTheOrg(t *testing.T) {
	store := fakes.NewLimits()
	org := limits.Subject{Kind: limits.SubjectOrg, ID: uuid.New()}
	store.SetOrgName(org.ID, "Acme")
	err := limits.NewService(store, config.ModeCloud).Check(context.Background(), limits.OrgProjects, org, 3)
	re, ok := errors.AsType[*limits.ReachedError](err)
	require.True(t, ok, "got %T: %v", err, err)
	assert.Equal(t, "Acme", re.Name)
}

func TestLimits_NullMeansUnlimited(t *testing.T) {
	ctx := context.Background()
	store := fakes.NewLimits()
	sub := limits.Subject{Kind: limits.SubjectProject, ID: uuid.New()}
	require.NoError(t, store.SetPlan(ctx, limits.DefaultPlan, limits.ProjectSheets, limits.Unlimited, uuid.Nil))
	require.NoError(t, limits.NewService(store, config.ModeCloud).Check(ctx, limits.ProjectSheets, sub, 1_000_000))
}

func TestLimits_SelfHostedUnlimited(t *testing.T) {
	svc := limits.NewService(fakes.NewLimits(), config.ModeSelfhosted)
	for _, def := range limits.Catalogue() {
		assert.Equal(t, limits.Unlimited, def.SelfHosted, def.Key)
		sub := limits.Subject{Kind: def.Subject, ID: uuid.New()}
		require.NoError(t, svc.Check(context.Background(), def.Key, sub, 1_000_000), def.Key)
	}
}

func TestCatalogue_OpensheetDefaults(t *testing.T) {
	want := map[limits.Key]struct {
		cloud  int64
		hidden bool
	}{
		limits.UserOrgsCreated: {1, false}, limits.UserOrgsJoined: {5, false}, limits.OrgMembers: {5, false},
		limits.OrgProjects: {3, false}, limits.OrgCustomRoles: {10, false},
		limits.ProjectSpreadsheets: {10, true}, limits.ProjectSheets: {25, true}, limits.ProjectAPIKeys: {20, true},
		limits.OrgAPIKeys: {20, true}, limits.ProjectCredentials: {10, true}, limits.ProjectWebhooks: {5, true},
		limits.OrgInvitesDaily: {20, true},
	}
	cat := limits.Catalogue()
	require.Len(t, cat, len(want))
	for _, def := range cat {
		w, ok := want[def.Key]
		require.True(t, ok, def.Key)
		assert.Equal(t, w.cloud, def.Cloud, def.Key)
		assert.Equal(t, w.hidden, def.Hidden, def.Key)
		wantKind := limits.Count
		if def.Key == limits.OrgInvitesDaily {
			wantKind = limits.Metered
		}
		assert.Equal(t, wantKind, def.Kind, def.Key)
		assert.Equal(t, limits.UnitCount, def.Unit, def.Key)
		assert.Equal(t, limits.PeriodNone, def.Period, def.Key)
	}
}

func TestGuard_LocksCountsAndChecksBatch(t *testing.T) {
	store := fakes.NewLimits()
	svc := limits.NewService(store, config.ModeCloud)
	sub := limits.Subject{Kind: limits.SubjectProject, ID: uuid.New()}
	count := func(context.Context) (int64, error) { return 8, nil }

	require.NoError(t, fakes.UnitOfWork(context.Background(), func(ctx context.Context) error {
		return limits.Guard(ctx, svc, limits.ProjectSpreadsheets, sub, 2, count)
	}), "8 plus 2 fits 10")
	require.Equal(t, [][]limits.Subject{{sub}}, store.Locked)

	err := fakes.UnitOfWork(context.Background(), func(ctx context.Context) error {
		return limits.Guard(ctx, svc, limits.ProjectSpreadsheets, sub, 3, count)
	})
	re, ok := errors.AsType[*limits.ReachedError](err)
	require.True(t, ok, "8 plus 3 passes 10, got %T: %v", err, err)
	assert.Equal(t, int64(10), re.Max)

	require.NoError(t, limits.Guard(context.Background(), nil, limits.ProjectSpreadsheets, sub, 1, count), "no limiter allows")
}
