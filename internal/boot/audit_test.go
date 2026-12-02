package boot_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/apikey"
	"altalune.id/opensheet/internal/invite"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/events"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/user"
)

// TestAuditGuard_SecurityWritesRecord drives each audited write through the booted services. SECURITY: each one lands in its org's audit log, in the same transaction as the write.
func TestAuditGuard_SecurityWritesRecord(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	owner, err := f.srv.Users.EnsureFromOIDC(t.Context(), user.Claims{Issuer: f.issuer.url, Subject: tokenSubject, Email: tokenEmail, EmailVerified: true, Name: "MCP Agent"})
	require.NoError(t, err)
	orgs, err := f.srv.Orgs.List(t.Context(), owner.ID)
	require.NoError(t, err)
	require.Len(t, orgs, 1)
	orgID, projectID := orgs[0].ID, uuid.MustParse(f.projectID)
	ctx := bindAs(t, f.srv, tenant.Context{OrgID: orgID, UserID: owner.ID})
	projCtx := tenant.WithProject(ctx, projectID)

	k, _, err := f.srv.APIKeys.MintOrg(ctx, "audited-org", []string{authn.ScopeSheetsRead}, apikey.ProjectGrant{All: true}, soon())
	require.NoError(t, err)
	require.NoError(t, f.srv.APIKeys.Revoke(ctx, k.ID))
	_, _, err = f.srv.APIKeys.MintPersonal(ctx, "audited-personal", []string{authn.ScopeSheetsRead}, apikey.ProjectGrant{All: true}, soon())
	require.NoError(t, err)
	_, _, err = f.srv.APIKeys.Mint(projCtx, "audited-project", []string{authn.ScopeSheetsRead}, nil, soon())
	require.NoError(t, err)

	inv, err := f.srv.Invites.Send(ctx, invite.SendRequest{Email: "audit-invitee@example.com", Role: invite.RoleMember})
	require.NoError(t, err)
	require.NoError(t, f.srv.Invites.Revoke(ctx, inv.ID))
	raw := seedInvite(t, f, orgID, owner.ID, "audit-linked@example.com")
	_, err = f.srv.Invites.Accept(t.Context(), invite.AcceptRequest{Token: raw, Email: "audit-linked@example.com"})
	require.NoError(t, err)
	seedInvite(t, f, orgID, owner.ID, "audit-signin@example.com")
	signin, err := f.srv.Users.Create(t.Context(), user.CreateRequest{Email: "audit-signin@example.com", Name: "Signin", Source: user.SourceOIDC})
	require.NoError(t, err)
	_, err = f.srv.Onboard.Onboard(t.Context(), signin.ID, signin.Email)
	require.NoError(t, err)

	_, err = f.srv.Orgs.Rename(ctx, orgID, "Renamed Org")
	require.NoError(t, err)
	joiner, err := f.srv.Users.Create(t.Context(), user.CreateRequest{Email: "audit-joiner@example.com", Name: "Joiner", Source: user.SourceOIDC})
	require.NoError(t, err)
	_, err = f.srv.Orgs.AddMember(ctx, orgID, joiner.ID, org.RoleMember)
	require.NoError(t, err)
	require.NoError(t, f.srv.Orgs.SetRole(ctx, orgID, joiner.ID, org.RoleAdmin, uuid.Nil))
	require.NoError(t, f.srv.Orgs.SetProjectGrant(ctx, orgID, joiner.ID, org.ProjectGrant{ProjectIDs: []uuid.UUID{projectID}}))
	require.NoError(t, f.srv.Orgs.RemoveMember(ctx, orgID, joiner.ID))

	r, err := f.srv.Roles.Create(ctx, "Auditor", "", []authz.Permission{authz.MembersRead})
	require.NoError(t, err)
	r, err = f.srv.Roles.Update(ctx, r.ID, "Auditors", "", []authz.Permission{authz.MembersRead}, r.Version)
	require.NoError(t, err)
	require.NoError(t, f.srv.Roles.Delete(ctx, r.ID))

	ep, _, err := f.srv.Webhooks.Create(projCtx, "https://hooks.example.com/secret-path?token=abc", "audit", []events.Type{events.PostPublished})
	require.NoError(t, err)
	_, err = f.srv.Webhooks.Update(projCtx, ep.ID, "https://hooks.example.com/other", "audit", []events.Type{events.PostPublished}, true)
	require.NoError(t, err)
	_, err = f.srv.Webhooks.Rotate(projCtx, ep.ID)
	require.NoError(t, err)
	require.NoError(t, f.srv.Webhooks.Delete(projCtx, ep.ID))

	entries, err := f.srv.Audit.List(ctx, audit.Filter{Limit: 200})
	require.NoError(t, err)
	got := map[string]int{}
	for _, e := range entries {
		got[e.Action]++
		require.Equal(t, orgID, e.OrgID)
		require.Equal(t, audit.ActorUser, e.ActorKind, e.Action)
		if e.Action != "invite.accepted" {
			require.Equal(t, owner.ID, e.ActorID, e.Action)
		}
		for k, v := range e.Detail {
			require.NotContains(t, v, "secret-path", "%s detail %s carries the webhook path", e.Action, k)
			require.NotContains(t, v, "token=", "%s detail %s carries the webhook query", e.Action, k)
		}
	}
	for want, n := range map[string]int{
		"apikey.created": 5, "apikey.revoked": 1, "invite.sent": 1, "invite.revoked": 1, "invite.accepted": 2, "org.renamed": 1,
		"member.added": 1, "member.role_changed": 1, "member.grant_changed": 1, "member.removed": 1,
		"role.created": 1, "role.updated": 1, "role.deleted": 1,
		"webhook.created": 1, "webhook.updated": 1, "webhook.secret_rotated": 1, "webhook.deleted": 1,
	} {
		require.Equal(t, n, got[want], "audit log count for %s; got %v", want, got)
	}
}

// SECURITY: platform limit changes land in the system org's log, attributed to the system when no person acts.
func TestAuditGuard_LimitOverridesRecordInSystemOrg(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	sys := bootstrapSystemOrg(t, f, "operator@example.com")
	sub := limits.Subject{Kind: limits.SubjectProject, ID: uuid.MustParse(f.projectID)}
	require.NoError(t, f.srv.Limits.SetOverride(t.Context(), sub, limits.ProjectSheets, 4, uuid.Nil))
	require.NoError(t, f.srv.Limits.DeleteOverride(t.Context(), sub, limits.ProjectSheets))
	require.NoError(t, f.srv.Limits.SetPlan(t.Context(), limits.DefaultPlan, limits.OrgProjects, 7, uuid.Nil))
	require.NoError(t, f.srv.Limits.ClearPlan(t.Context(), limits.DefaultPlan, limits.OrgProjects))

	entries, err := f.srv.Audit.List(authz.AsSystem(tenant.Into(t.Context(), tenant.Context{OrgID: sys.ID})), audit.Filter{})
	require.NoError(t, err)
	got := map[string]bool{}
	for _, e := range entries {
		got[e.Action] = true
		require.Equal(t, audit.ActorSystem, e.ActorKind)
	}
	for _, want := range []string{"limit.override_set", "limit.override_deleted", "limit.plan_set", "limit.plan_cleared"} {
		require.True(t, got[want], "system org log misses %s; got %v", want, got)
	}
}

// SECURITY: a built-in admin of the system org is staff in cloud, so the per-user org limit does not hold them.
func TestOrgCreate_StaffExemptWired(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	sys := bootstrapSystemOrg(t, f, "operator@example.com")
	staff, err := f.srv.Users.Create(t.Context(), user.CreateRequest{Email: "staff@example.com", Name: "Staff", Source: user.SourceOIDC})
	require.NoError(t, err)
	_, err = f.srv.Orgs.AddMember(tenant.Into(t.Context(), tenant.Context{OrgID: sys.ID}), sys.ID, staff.ID, org.RoleAdmin)
	require.NoError(t, err)
	for _, slug := range []string{"staff-one", "staff-two"} {
		_, err = f.srv.Orgs.Create(t.Context(), org.CreateRequest{Slug: slug, Name: slug, OwnerID: staff.ID})
		require.NoError(t, err, "staff creates past user.orgs_created")
	}
}

func bootstrapSystemOrg(t *testing.T, f *mcpFixture, email string) *org.Org {
	t.Helper()
	op, err := f.srv.Users.Create(t.Context(), user.CreateRequest{Email: email, Name: "Operator", Source: user.SourceOIDC})
	require.NoError(t, err)
	sys, err := f.srv.Orgs.BootstrapSingleton(t.Context(), "system", "System", op.ID)
	require.NoError(t, err)
	return sys
}

func seedInvite(t *testing.T, f *mcpFixture, orgID, by uuid.UUID, email string) string {
	t.Helper()
	raw, now := "raw-"+uuid.NewString(), time.Now().UTC().Format(time.RFC3339Nano)
	_, err := f.srv.Platform.Pool.W.ExecContext(t.Context(), "INSERT INTO "+f.srv.Cfg.DB.TablePrefix+"invites (id, org_id, email, role, token_hash, expires_at, invited_by, created_at) VALUES (?, ?, ?, 'member', ?, ?, ?, ?)",
		uuid.NewString(), orgID.String(), email, invite.HashToken(raw), time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano), by.String(), now)
	require.NoError(t, err)
	return raw
}

// SECURITY: an invite accepted by link or at sign-in records the joining person as the actor, never the system.
func TestAuditGuard_InviteAcceptsRecordTheJoiner(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	owner := f.owner(t)
	orgs, err := f.srv.Orgs.List(t.Context(), owner.ID)
	require.NoError(t, err)
	orgID := orgs[0].ID

	raw := seedInvite(t, f, orgID, owner.ID, "link-joiner@example.com")
	res, err := f.srv.Invites.Accept(t.Context(), invite.AcceptRequest{Token: raw, Email: "link-joiner@example.com"})
	require.NoError(t, err)

	seedInvite(t, f, orgID, owner.ID, "signin-joiner@example.com")
	joiner, err := f.srv.Users.Create(t.Context(), user.CreateRequest{Email: "signin-joiner@example.com", Name: "Joiner", Source: user.SourceOIDC})
	require.NoError(t, err)
	_, err = f.srv.Onboard.Onboard(t.Context(), joiner.ID, joiner.Email)
	require.NoError(t, err)

	entries, err := f.srv.Audit.List(bindAs(t, f.srv, tenant.Context{OrgID: orgID, UserID: owner.ID}), audit.Filter{})
	require.NoError(t, err)
	got := map[uuid.UUID]audit.Entry{}
	for _, e := range entries {
		if e.Action == "invite.accepted" {
			got[e.ActorID] = e
		}
	}
	for id, email := range map[uuid.UUID]string{res.User.ID: "link-joiner@example.com", joiner.ID: "signin-joiner@example.com"} {
		e, ok := got[id]
		require.True(t, ok, "no invite.accepted by %s; got %v", email, entries)
		assert.Equal(t, audit.ActorUser, e.ActorKind)
		assert.Equal(t, email, e.Detail["invitee_email"])
		assert.Equal(t, "member", e.Detail["role"])
	}
}
