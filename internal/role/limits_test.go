package role_test

import (
	"errors"
	"fmt"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/role"
	"altalune.id/opensheet/internal/testutil/fakes"
)

func TestRoleCreate_CustomRolesLimitRefused(t *testing.T) {
	f := newServiceFixture(t, false)
	lim := fakes.NewLimits()
	require.NoError(t, lim.SetOverride(t.Context(), limits.Subject{Kind: limits.SubjectOrg, ID: f.orgID}, limits.OrgCustomRoles, 2, uuid.Nil))
	log := slog.New(slog.DiscardHandler)
	svc := role.NewService(f.store, staffOrgs{}, log, apperror.NewReporter(log, false).Unexpected, fakes.UnitOfWork,
		role.WithLimits(limits.NewService(lim, config.ModeCloud)))
	ctx := f.as(t, "owner")

	for i := range 2 {
		_, err := svc.Create(ctx, fmt.Sprintf("Role %d", i), "", []role.Permission{authz.SheetsRead})
		require.NoError(t, err)
	}
	_, err := svc.Create(ctx, "Role 3", "", []role.Permission{authz.SheetsRead})
	re, ok := errors.AsType[*limits.ReachedError](err)
	require.True(t, ok, "want *ReachedError, got %T: %v", err, err)
	assert.Equal(t, limits.OrgCustomRoles, re.Key)
	list, err := svc.List(ctx)
	require.NoError(t, err)
	assert.Len(t, list, 2)
	assert.Equal(t, limits.Subject{Kind: limits.SubjectOrg, ID: f.orgID}, lim.Locked[len(lim.Locked)-1][0])
	require.True(t, limits.IsReachedError(svc.CreateAllowed(ctx)))
}
