package boot

import (
	"context"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/auth"
	"altalune.id/opensheet/internal/dataplane"
	"altalune.id/opensheet/internal/invite"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/project"
	"altalune.id/opensheet/internal/user"
)

type userStoreForInvite struct{ store user.Store }

func (s userStoreForInvite) ByEmail(ctx context.Context, email string) (*invite.UserRef, error) {
	u, err := s.store.ByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	return &invite.UserRef{ID: u.ID, Email: u.Email, Name: u.Name, Source: u.Source}, nil
}

func (s userStoreForInvite) Save(ctx context.Context, u *invite.UserRef) error {
	return s.store.Save(ctx, &user.User{
		ID:     u.ID,
		Email:  u.Email,
		Name:   u.Name,
		Source: u.Source,
	})
}

type orgStoreForInvite struct{ store org.Store }

func (s orgStoreForInvite) ByID(ctx context.Context, id uuid.UUID) (*invite.OrgRef, error) {
	o, err := s.store.ByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return &invite.OrgRef{ID: o.ID, Slug: o.Slug, Name: o.Name}, nil
}

func (s orgStoreForInvite) SaveMembership(ctx context.Context, m *invite.MembershipRef) error {
	return saveWithGrant(ctx, s.store, &org.Membership{OrgID: m.OrgID, UserID: m.UserID, Role: org.Role(m.Role), RoleID: m.RoleID},
		org.ProjectGrant{All: m.AllProjects, ProjectIDs: m.ProjectIDs})
}

// SECURITY: the store never writes a grant on SaveMembership, so a restricted grant follows in the caller's unit of work; dropping it would widen the member to every project.
func saveWithGrant(ctx context.Context, store org.Store, m *org.Membership, g org.ProjectGrant) error {
	if err := store.SaveMembership(ctx, m); err != nil {
		return err
	}
	if g.All {
		return nil
	}
	return store.SetProjectGrant(ctx, m.OrgID, m.UserID, g)
}

func (s orgStoreForInvite) MembershipOf(ctx context.Context, orgID, userID uuid.UUID) (*invite.MembershipRef, error) {
	m, err := s.store.MembershipOf(ctx, orgID, userID)
	if org.IsMembershipMissingError(err) {
		return nil, &invite.MembershipMissingError{}
	}
	if err != nil {
		return nil, err
	}
	return &invite.MembershipRef{OrgID: m.OrgID, UserID: m.UserID, Role: invite.Role(m.Role), RoleID: m.RoleID, AllProjects: m.AllProjects, ProjectIDs: m.ProjectIDs}, nil
}

type orgStaffForRoles struct {
	store org.Store
	cloud bool
}

func (s orgStaffForRoles) IsStaff(ctx context.Context, orgID uuid.UUID) (bool, error) {
	if !s.cloud {
		return false, nil
	}
	o, err := s.store.ByID(ctx, orgID)
	if err != nil {
		return false, err
	}
	return o.System, nil
}

type userStoreForAuth struct{ store user.Store }

func (s userStoreForAuth) ByEmail(ctx context.Context, email string) (*auth.UserRef, error) {
	u, err := s.store.ByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	return &auth.UserRef{
		ID:              u.ID,
		Email:           u.Email,
		Name:            u.Name,
		Source:          u.Source,
		IsAdmin:         u.IsAdmin,
		Locale:          u.Locale,
		Theme:           u.Theme,
		ColorMode:       u.ColorMode,
		TipsSeen:        u.TipsSeen,
		LastProjectID:   u.LastProjectID,
		PasswordHash:    u.PasswordHash,
		TermsAcceptedAt: u.TermsAcceptedAt,
	}, nil
}

func (s userStoreForAuth) Save(ctx context.Context, u *auth.UserRef) error {
	return s.store.Save(ctx, &user.User{
		ID:           u.ID,
		Email:        u.Email,
		Name:         u.Name,
		Source:       u.Source,
		IsAdmin:      u.IsAdmin,
		PasswordHash: u.PasswordHash,
	})
}

type orgStoreForOnboard struct{ store org.Store }

func (s orgStoreForOnboard) SystemOrg(ctx context.Context) (*user.OrgRef, error) {
	o, err := s.store.SystemOrg(ctx)
	if err != nil {
		if org.IsNotFoundError(err) {
			return nil, &user.SingletonOrgMissingError{}
		}
		return nil, err
	}
	return orgRefForOnboard(o), nil
}

func (s orgStoreForOnboard) Save(ctx context.Context, o *user.OrgRef) error {
	return s.store.Save(ctx, &org.Org{ID: o.ID, Slug: o.Slug, Name: o.Name, OwnerID: o.OwnerID, CreatedAt: o.CreatedAt, System: o.System})
}

func orgRefForOnboard(o *org.Org) *user.OrgRef {
	return &user.OrgRef{ID: o.ID, Slug: o.Slug, Name: o.Name, OwnerID: o.OwnerID, CreatedAt: o.CreatedAt, System: o.System}
}

func (s orgStoreForOnboard) ListForUser(ctx context.Context, userID uuid.UUID) ([]*user.OrgRef, error) {
	orgs, err := s.store.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]*user.OrgRef, 0, len(orgs))
	for _, o := range orgs {
		out = append(out, orgRefForOnboard(o))
	}
	return out, nil
}

func (s orgStoreForOnboard) MembershipOf(ctx context.Context, orgID, userID uuid.UUID) (*user.MembershipRef, error) {
	m, err := s.store.MembershipOf(ctx, orgID, userID)
	if org.IsMembershipMissingError(err) {
		return nil, &user.MembershipMissingError{}
	}
	if err != nil {
		return nil, err
	}
	return &user.MembershipRef{OrgID: m.OrgID, UserID: m.UserID, Role: string(m.Role), RoleID: m.RoleID, AllProjects: m.AllProjects, ProjectIDs: m.ProjectIDs}, nil
}

func (s orgStoreForOnboard) SaveMembership(ctx context.Context, m *user.MembershipRef) error {
	return saveWithGrant(ctx, s.store, &org.Membership{OrgID: m.OrgID, UserID: m.UserID, Role: org.Role(m.Role), RoleID: m.RoleID},
		org.ProjectGrant{All: m.AllProjects, ProjectIDs: m.ProjectIDs})
}

type projectStoreForOnboard struct{ store project.Store }

func (s projectStoreForOnboard) BySlug(ctx context.Context, orgID uuid.UUID, slug string) (*user.ProjectRef, error) {
	p, err := s.store.BySlug(ctx, orgID, slug)
	if err != nil {
		return nil, err
	}
	return &user.ProjectRef{ID: p.ID, OrgID: p.OrgID, Slug: p.Slug, Name: p.Name, CreatedAt: p.CreatedAt}, nil
}

func (s projectStoreForOnboard) Save(ctx context.Context, p *user.ProjectRef) error {
	return s.store.Save(ctx, &project.Project{ID: p.ID, OrgID: p.OrgID, Slug: p.Slug, Name: p.Name, CreatedAt: p.CreatedAt})
}

func (s projectStoreForOnboard) ListByOrg(ctx context.Context, orgID uuid.UUID) ([]*user.ProjectRef, error) {
	projects, err := s.store.List(ctx, orgID)
	if err != nil {
		return nil, err
	}
	out := make([]*user.ProjectRef, 0, len(projects))
	for _, p := range projects {
		out = append(out, &user.ProjectRef{ID: p.ID, OrgID: p.OrgID, Slug: p.Slug, Name: p.Name, CreatedAt: p.CreatedAt})
	}
	return out, nil
}

type inviteStoreForOnboard struct{ store invite.Store }

func (s inviteStoreForOnboard) ListByOrg(ctx context.Context, orgID uuid.UUID) ([]*user.InviteRef, error) {
	invs, err := s.store.ListPending(ctx, orgID)
	if err != nil {
		return nil, err
	}
	return toUserInvites(invs), nil
}

func (s inviteStoreForOnboard) ListPendingForEmail(ctx context.Context, email string) ([]*user.InviteRef, error) {
	invs, err := s.store.FindPendingForEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	return toUserInvites(invs), nil
}

func (s inviteStoreForOnboard) Save(ctx context.Context, i *user.InviteRef) error {
	existing, err := s.store.ByID(ctx, i.ID)
	if err != nil {
		return err
	}
	existing.UsedAt = i.AcceptedAt
	return s.store.Save(ctx, existing)
}

func toUserInvites(invs []*invite.Invite) []*user.InviteRef {
	out := make([]*user.InviteRef, 0, len(invs))
	for _, inv := range invs {
		out = append(out, &user.InviteRef{
			ID:          inv.ID,
			OrgID:       inv.OrgID,
			Email:       inv.Email,
			Role:        string(inv.Role),
			RoleID:      inv.RoleID,
			ExpiresAt:   inv.ExpiresAt,
			AcceptedAt:  inv.UsedAt,
			AllProjects: inv.AllProjects,
			ProjectIDs:  inv.ProjectIDs,
		})
	}
	return out
}

type orgServiceForDataplane struct{ svc *org.Service }

func (s orgServiceForDataplane) BySlug(ctx context.Context, slug string) (dataplane.OrgRef, error) {
	o, err := s.svc.BySlug(ctx, slug)
	if err != nil {
		return dataplane.OrgRef{}, err
	}
	return dataplane.OrgRef{ID: o.ID}, nil
}

type projectServiceForDataplane struct{ svc *project.Service }

func (s projectServiceForDataplane) BySlug(ctx context.Context, orgID uuid.UUID, slug string) (dataplane.ProjectRef, error) {
	p, err := s.svc.BySlug(ctx, orgID, slug)
	if err != nil {
		return dataplane.ProjectRef{}, err
	}
	return dataplane.ProjectRef{ID: p.ID}, nil
}

type projectServiceForAPIKeys struct{ svc *project.Service }

// NOTE: tenant.WithOrg scopes the read to orgID, so the key service can check a grant before any project scope exists.
func (s projectServiceForAPIKeys) ProjectIDs(ctx context.Context, orgID uuid.UUID) ([]uuid.UUID, error) {
	list, err := s.svc.List(tenant.WithOrg(ctx, orgID), orgID)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(list))
	for _, p := range list {
		ids = append(ids, p.ID)
	}
	return ids, nil
}

type projectSlugs struct{ svc *project.Service }

func (s projectSlugs) SlugOf(ctx context.Context, projectID uuid.UUID) (string, error) {
	p, err := s.svc.ByID(ctx, projectID)
	if err != nil {
		return "", err
	}
	return p.Slug, nil
}

type projectStoreForGrants struct{ store project.Store }

// NOTE: reads the store, not the service, so the check sees every project of orgID whatever the caller reaches.
func (s projectStoreForGrants) ProjectIDs(ctx context.Context, orgID uuid.UUID) ([]uuid.UUID, error) {
	list, err := s.store.List(tenant.WithOrg(ctx, orgID), orgID)
	if err != nil {
		return nil, err
	}
	out := make([]uuid.UUID, 0, len(list))
	for _, p := range list {
		out = append(out, p.ID)
	}
	return out, nil
}

func systemOrgID(store org.Store) func(context.Context) (uuid.UUID, error) {
	return func(ctx context.Context) (uuid.UUID, error) {
		o, err := store.SystemOrg(ctx)
		if org.IsNotFoundError(err) {
			return uuid.Nil, nil
		}
		if err != nil {
			return uuid.Nil, err
		}
		return o.ID, nil
	}
}

type staffDirectory struct {
	org.StaffDirectory
	store org.Store
}

func (d staffDirectory) SystemOrgID(ctx context.Context) (uuid.UUID, error) {
	o, err := d.store.SystemOrg(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	return o.ID, nil
}
