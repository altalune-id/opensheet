package org_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/org"
	sqliteent "altalune.id/opensheet/internal/platform/db/entity/sqlite"
)

func seedStaffOrgs(t *testing.T) (org.Store, uuid.UUID, uuid.UUID, uuid.UUID) {
	t.Helper()
	store, sqlDB, prefix := newSQLiteStoreForTest(t)
	ctx := context.Background()
	owner, custom := seedUser(t, sqlDB, prefix), seedUser(t, sqlDB, prefix)
	sys, err := org.NewOrg("system", "System", owner)
	require.NoError(t, err)
	sys.System = true
	require.NoError(t, store.Save(ctx, sys))
	require.NoError(t, store.SaveMembership(ctx, &org.Membership{OrgID: sys.ID, UserID: owner, Role: org.RoleOwner, AllProjects: true, CreatedAt: time.Now()}))
	roleID := uuid.New()
	now := sqliteent.SQLiteTime(time.Now())
	_, err = sqlDB.Exec("INSERT INTO "+prefix+"roles (id, org_id, name, permissions, created_at, updated_at) VALUES (?, ?, 'Ops', '[\"members:write\"]', ?, ?)",
		roleID.String(), sys.ID.String(), now, now)
	require.NoError(t, err)
	require.NoError(t, store.SaveMembership(ctx, &org.Membership{OrgID: sys.ID, UserID: custom, Role: org.RoleCustom, RoleID: roleID, CreatedAt: time.Now()}))

	tenantOwner := seedUser(t, sqlDB, prefix)
	acme, err := org.NewOrg("acme", "Acme", tenantOwner)
	require.NoError(t, err)
	require.NoError(t, store.Save(ctx, acme))
	require.NoError(t, store.SaveMembership(ctx, &org.Membership{OrgID: acme.ID, UserID: tenantOwner, Role: org.RoleOwner, AllProjects: true, CreatedAt: time.Now()}))
	return store, owner, custom, tenantOwner
}

// SECURITY: only the built-in owner or admin role in the system org makes staff; a custom role there, whatever it holds, never does.
func TestIsStaff_CustomRoleNotStaff(t *testing.T) {
	store, owner, custom, tenantOwner := seedStaffOrgs(t)
	dir := org.NewStaffDirectory(store, true)
	ctx := context.Background()

	staff, err := dir.IsStaff(ctx, owner)
	require.NoError(t, err)
	assert.True(t, staff, "the system org's owner is staff")
	staff, err = dir.IsStaff(ctx, custom)
	require.NoError(t, err)
	assert.False(t, staff, "a custom role in the system org is not staff")
	staff, err = dir.IsStaff(ctx, tenantOwner)
	require.NoError(t, err)
	assert.False(t, staff, "an owner of another org is not staff")
}

func TestIsStaff_SelfHostedFalse(t *testing.T) {
	store, owner, _, _ := seedStaffOrgs(t)
	staff, err := org.NewStaffDirectory(store, false).IsStaff(context.Background(), owner)
	require.NoError(t, err)
	assert.False(t, staff, "a self-hosted deployment has no staff")
}
