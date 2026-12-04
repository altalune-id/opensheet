package authz

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
)

// StaffChecker answers whether a person is platform staff right now.
type StaffChecker interface {
	IsStaff(ctx context.Context, userID uuid.UUID) (bool, error)
}

type roleSource interface {
	RoleOf(ctx context.Context, orgID, userID uuid.UUID) (role string, roleID uuid.UUID, orgName string, grant session.Grant, err error)
	CustomPermissions(ctx context.Context, roleID uuid.UUID) ([]Permission, error)
}

// Resolver computes a principal's held set once, where a request's tenant scope is bound.
type Resolver struct {
	src   roleSource
	staff StaffChecker
}

// ResolverOption configures a Resolver.
type ResolverOption func(*Resolver)

// WithStaff admits staff on a live support visit; without it no support visit holds anything.
func WithStaff(s StaffChecker) ResolverOption {
	return func(r *Resolver) { r.staff = s }
}

// NewResolver binds a Resolver to its role source.
func NewResolver(src roleSource, opts ...ResolverOption) *Resolver {
	r := &Resolver{src: src}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// Bind returns ctx scoped to tc, carrying p with its held set for tc.OrgID. SECURITY: the one place a surface turns a principal into permissions; a non-member is refused.
func (r *Resolver) Bind(ctx context.Context, p session.Principal, tc tenant.Context) (context.Context, error) {
	tctx := tenant.Into(ctx, tc)
	g, err := r.held(tctx, p, tc.OrgID)
	if err != nil {
		return nil, err
	}
	p.Held = make([]string, 0, len(g.perms))
	for _, h := range g.perms {
		p.Held = append(p.Held, string(h))
	}
	p.HeldOrg, p.HeldOrgID, p.HeldRole, p.Member = g.orgName, tc.OrgID, g.role, g.member
	if !p.PinnedToOrg() {
		p.ActiveOrgID = tc.OrgID
	}
	return session.PrincipalInto(tctx, p), nil
}

// PermissionsOf returns what a built-in role, or the custom role roleID, holds in the org on ctx.
func (r *Resolver) PermissionsOf(ctx context.Context, role string, roleID uuid.UUID) ([]Permission, error) {
	if roleID == uuid.Nil {
		return Builtin(role), nil
	}
	return r.src.CustomPermissions(ctx, roleID)
}

type grant struct {
	perms   []Permission
	role    string
	orgName string
	member  session.Grant
}

func (r *Resolver) held(ctx context.Context, p session.Principal, orgID uuid.UUID) (grant, error) {
	switch p.Source {
	case session.SourceAPIKey:
		if p.ActiveOrgID != orgID {
			return grant{}, &authn.UnauthorizedError{}
		}
		g, err := r.keyRole(ctx, p, orgID)
		g.perms = admitted(g.perms, p.Scopes)
		return g, err
	case session.SourceSystem:
		if p.ActiveOrgID != orgID {
			return grant{}, &authn.UnauthorizedError{}
		}
		return grant{perms: admitted(all(), p.Scopes), member: session.Grant{OrgID: orgID, All: true}}, nil
	case session.SourceToken:
		g, err := r.roleOf(ctx, orgID, p.UserID)
		g.perms = admitted(g.perms, p.Scopes)
		return g, err
	default:
		g, err := r.roleOf(ctx, orgID, p.UserID)
		if authn.IsUnauthorizedError(err) && p.UserID != uuid.Nil {
			return r.support(ctx, p, orgID, err)
		}
		return g, err
	}
}

// SECURITY: a non-member holds the read permissions, over every project of the org, only in a read-only scope, during a live support visit to this org, and only while still staff.
func (r *Resolver) support(ctx context.Context, p session.Principal, orgID uuid.UUID, refused error) (grant, error) {
	tc, err := tenant.From(ctx)
	if err != nil || !tc.ReadOnly || r.staff == nil || !p.Support.Live(orgID, time.Now()) {
		return grant{}, refused
	}
	staff, err := r.staff.IsStaff(ctx, p.UserID)
	if err != nil {
		return grant{}, &authn.UnavailableError{Cause: fmt.Errorf("authz: staff check of %s: %w", p.UserID, err)}
	}
	if !staff {
		return grant{}, refused
	}
	return grant{perms: reads(), member: session.Grant{OrgID: orgID, All: true}}, nil
}

func reads() []Permission {
	return slices.DeleteFunc(all(), func(p Permission) bool { return !strings.HasSuffix(string(p), ":read") })
}

// SECURITY: a key acts for its creator, so it holds no more than the creator's current role; a key with no recorded creator holds what its scopes admit.
func (r *Resolver) keyRole(ctx context.Context, p session.Principal, orgID uuid.UUID) (grant, error) {
	if p.KeyOwnerID == uuid.Nil {
		return grant{perms: all(), member: session.Grant{OrgID: orgID, All: true}}, nil
	}
	return r.roleOf(ctx, orgID, p.KeyOwnerID)
}

func (r *Resolver) roleOf(ctx context.Context, orgID, userID uuid.UUID) (grant, error) {
	if userID == uuid.Nil {
		return grant{}, &authn.UnauthorizedError{}
	}
	role, roleID, name, member, err := r.src.RoleOf(ctx, orgID, userID)
	if err != nil {
		return grant{}, &authn.UnavailableError{Cause: fmt.Errorf("authz: role of %s: %w", userID, err)}
	}
	if role == "" {
		return grant{}, &authn.UnauthorizedError{}
	}
	perms, err := r.PermissionsOf(ctx, role, roleID)
	if err != nil {
		return grant{}, &authn.UnavailableError{Cause: fmt.Errorf("authz: permissions of %s: %w", role, err)}
	}
	if role == "owner" {
		member = session.Grant{OrgID: orgID, All: true}
	}
	return grant{perms: perms, role: role, orgName: name, member: member}, nil
}

// SECURITY: a token or key holds a permission only when one of its scopes admits it, and never a console permission.
func admitted(role []Permission, scopes []string) []Permission {
	return slices.DeleteFunc(slices.Clone(role), func(p Permission) bool {
		d, ok := Lookup(p)
		return !ok || d.Holder == HolderConsole || !admits(scopes, d.Scope)
	})
}
