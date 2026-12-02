//go:build integration

package org_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/tenant"
)

// SECURITY: runs as a NOBYPASSRLS app role inside another org's scope, where only the definer can see the system org; a custom role there is never staff.
func TestIsStaffPostgres_CustomRoleNotStaff(t *testing.T) {
	f := newDefinerFixture(t)
	custom, roleID := uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO public." + f.prefix + "users (id, email, name, avatar_url, is_admin, created_at, updated_at) VALUES ($1,$2,'','',false,$3,$3)", []any{custom, custom.String() + "@x.co", f.now}},
		{"INSERT INTO public." + f.prefix + "roles (id, org_id, name, permissions, created_at, updated_at) VALUES ($1,$2,'Ops',ARRAY['members:write'],$3,$3)", []any{roleID, f.orgID, f.now}},
		{"INSERT INTO public." + f.prefix + "memberships (id, org_id, user_id, role, role_id, system, created_at) VALUES ($1,$2,$3,'custom',$4,false,$5)", []any{uuid.New(), f.orgID, custom, roleID, f.now}},
	} {
		_, err := f.migDB.ExecContext(t.Context(), q.sql, q.args...)
		require.NoError(t, err)
	}
	dir := org.NewStaffDirectory(f.store, true)
	other := tenant.Context{OrgID: uuid.New(), UserID: f.userID}
	require.NoError(t, tenant.RunInTx(t.Context(), tenant.NewPgConn(f.appConn), other, func(ctx context.Context) error {
		staff, err := dir.IsStaff(ctx, f.userID)
		require.NoError(t, err)
		require.True(t, staff, "the system org's built-in owner is staff from any scope")
		staff, err = dir.IsStaff(ctx, custom)
		require.NoError(t, err)
		require.False(t, staff, "a custom role in the system org is not staff")
		return nil
	}))
}
