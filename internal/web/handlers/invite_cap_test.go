package handlers_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/invite"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/testutil/fakes"
	"altalune.id/opensheet/internal/web/handlers"
)

type fullDay struct{}

func (fullDay) CountSince(context.Context, string, time.Time) (int, time.Time, error) {
	return 20, time.Now().Add(-time.Hour), nil
}

type noSeats struct{}

func (noSeats) CountMembers(context.Context, uuid.UUID) (int64, error)    { return 1, nil }
func (noSeats) CountOrgsJoined(context.Context, uuid.UUID) (int64, error) { return 1, nil }
func (noSeats) IsStaff(context.Context, uuid.UUID) (bool, error)          { return false, nil }
func (noSeats) OrgName(context.Context, uuid.UUID) (string, error)        { return "Acme", nil }

func TestInvites_DailyCapKeepsTheFormWithRetryAfter(t *testing.T) {
	t.Parallel()
	x := newRoleFixture(t)
	send := invite.NewSendWorkflow(x.InvStore, nopMailer{}, "http://localhost", discardLogger(), passthroughUnexpected(),
		invite.WithSendUnitOfWork(fakes.UnitOfWork),
		invite.WithSendLimits(limits.NewService(fakes.NewLimits(), config.ModeCloud), noSeats{}),
		invite.WithSendCap(fullDay{}))
	x.Invites = invite.NewService(x.InvStore, send, nil, true, discardLogger(), passthroughUnexpected(), invite.WithMembers(x.OrgStore), invite.WithProjects(x.known))
	x.mux = http.NewServeMux()
	handlers.NewInviteHandler(x.Deps, x.Orgs, x.Invites).Register(x.mux)

	rec := x.do(t, x.owner, http.MethodPost, "/orgs/acme/invites", url.Values{"email": {"later@example.com"}, "role": {"member"}, "grant": {"all"}})
	require.Equal(t, http.StatusTooManyRequests, rec.Code, rec.Body.String())
	assert.NotEmpty(t, rec.Header().Get("Retry-After"))
	assert.Contains(t, rec.Body.String(), "invites.error.daily_cap")
	assert.Contains(t, rec.Body.String(), `value="later@example.com"`)
	_, _, found := x.pendingInvite(t, "later@example.com")
	assert.False(t, found)
}
