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

	"altalune.id/opensheet/internal/i18n"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/web/handlers"
)

type stubActivity struct {
	entries []audit.Entry
	filters *[]audit.Filter
}

func (s stubActivity) List(ctx context.Context, f audit.Filter) ([]audit.Entry, error) {
	if s.filters != nil {
		*s.filters = append(*s.filters, f)
	}
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	out := []audit.Entry{}
	for _, e := range s.entries {
		if e.OrgID == tc.OrgID {
			out = append(out, e)
		}
	}
	return out, nil
}

func newActivityFixture(t *testing.T, entries func(orgID uuid.UUID) []audit.Entry) (*roleFixture, *[]audit.Filter) {
	t.Helper()
	x := newRoleFixture(t)
	filters := &[]audit.Filter{}
	handlers.NewActivityHandler(x.Deps, stubActivity{entries: entries(x.org.ID), filters: filters}).Register(x.mux)
	return x, filters
}

func inviteEntry(orgID uuid.UUID) []audit.Entry {
	return []audit.Entry{{
		ID: uuid.New(), OrgID: orgID, ActorKind: audit.ActorUser, ActorEmail: "owner@example.com", Action: "invite.sent",
		TargetKind: "invite", TargetID: uuid.NewString(), Detail: map[string]string{"invitee_email": "new@example.com"}, OccurredAt: time.Now().UTC(),
	}}
}

func TestActivity_ManagersSeeEntries(t *testing.T) {
	t.Parallel()
	x, _ := newActivityFixture(t, inviteEntry)
	for _, who := range []uuid.UUID{x.owner, x.admin} {
		rec := x.do(t, who, http.MethodGet, "/orgs/acme/activity", nil)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, "owner@example.com")
		assert.Contains(t, body, "new@example.com")
		assert.Contains(t, body, "activity.action.invite.sent")
	}
}

func TestActivity_ListsStaffEntries(t *testing.T) {
	t.Parallel()
	targetID := uuid.NewString()
	x, _ := newActivityFixture(t, func(orgID uuid.UUID) []audit.Entry {
		return []audit.Entry{{
			ID: uuid.New(), OrgID: orgID, ActorKind: audit.ActorStaff, ActorEmail: "staff@altalune.id", Action: "member.removed",
			TargetKind: "credential", TargetID: targetID, Reason: "ticket 42", OccurredAt: time.Now().UTC(),
		}}
	})
	rec := x.do(t, x.owner, http.MethodGet, "/orgs/acme/activity", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "staff@altalune.id")
	assert.Contains(t, body, "activity.actor_staff")
	assert.Contains(t, body, "ticket 42")
	assert.Contains(t, body, "activity.target.credential")
	assert.NotContains(t, body, targetID, "a raw id never reaches the page")
}

func TestActivity_PagesByCursor(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 3, 4, 5, 6, 7, 8000, time.UTC)
	var last uuid.UUID
	x, filters := newActivityFixture(t, func(orgID uuid.UUID) []audit.Entry {
		out := make([]audit.Entry, 50)
		for i := range out {
			out[i] = audit.Entry{ID: uuid.New(), OrgID: orgID, ActorKind: audit.ActorSystem, Action: "limit.plan_set", OccurredAt: at}
		}
		last = out[49].ID
		return out
	})
	rec := x.do(t, x.owner, http.MethodGet, "/orgs/acme/activity", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	cursor := audit.Cursor{At: at, ID: last}.String()
	assert.Contains(t, rec.Body.String(), "/orgs/acme/activity?before="+url.QueryEscape(cursor))

	rec = x.do(t, x.owner, http.MethodGet, "/orgs/acme/activity?before="+url.QueryEscape(cursor), nil)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, audit.Cursor{At: at, ID: last}, (*filters)[len(*filters)-1].Before)

	rec = x.do(t, x.owner, http.MethodGet, "/orgs/acme/activity?before=garbage", nil)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestActivity_LimitEventsShowLabelsNotRawKeys(t *testing.T) {
	t.Parallel()
	x, _ := newActivityFixture(t, func(orgID uuid.UUID) []audit.Entry {
		now := time.Now().UTC()
		return []audit.Entry{
			{ID: uuid.New(), OrgID: orgID, ActorKind: audit.ActorStaff, ActorEmail: "staff@altalune.id", Action: "limit.override_set",
				TargetKind: "user", TargetID: uuid.NewString(), Detail: map[string]string{"subject_kind": "user", "key": "user.orgs_created", "value": "2"}, OccurredAt: now},
			{ID: uuid.New(), OrgID: orgID, ActorKind: audit.ActorStaff, ActorEmail: "staff@altalune.id", Action: "limit.override_set",
				TargetKind: "org", TargetID: uuid.NewString(), Detail: map[string]string{"subject_kind": "org", "key": "org.projects", "value": "unlimited"}, OccurredAt: now},
		}
	})
	body := x.do(t, x.owner, http.MethodGet, "/orgs/acme/activity", nil).Body.String()
	assert.Contains(t, body, "activity.limit.user_orgs_created")
	assert.Contains(t, body, "activity.limit.org_projects")
	assert.Contains(t, body, "<bdi>2</bdi>")
	assert.Contains(t, body, "<bdi>activity.limit_unlimited</bdi>")
	assert.NotContains(t, body, "user.orgs_created")
	assert.NotContains(t, body, "org.projects")
	assert.Contains(t, body, "activity.target.limit_user", "a per-user override names a user, not a member")
	assert.NotContains(t, body, "activity.target.user<", "a per-user override names a user, not a member")
}

func TestActivity_EveryLimitHasALabel(t *testing.T) {
	t.Parallel()
	b := i18n.NewEmbeddedBundle(i18n.EnUS)
	for _, loc := range b.All() {
		tr := b.For(loc)
		for _, def := range limits.Catalogue() {
			key := handlers.ActivityLimitLabelKey(string(def.Key))
			assert.NotEqual(t, key, tr.T(key), "%s has no label in %s", def.Key, loc)
		}
		assert.NotEqual(t, "activity.limit_unlimited", tr.T("activity.limit_unlimited"), loc)
		assert.NotEqual(t, "activity.target.limit_user", tr.T("activity.target.limit_user"), loc)
	}
}
