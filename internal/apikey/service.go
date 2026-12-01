package apikey

import (
	"context"
	"crypto/sha256"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/ratelimit"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
)

//nolint:gochecknoglobals // OTel tracer is a package-level fixture, not runtime state.
var tracer = otel.Tracer("altalune.id/opensheet/internal/apikey")

// Members is the org membership gate a personal token's owner passes.
type Members interface {
	RequireMember(ctx context.Context, orgID, userID uuid.UUID) error
}

// Projects lists an org's project ids, so a grant can only name the org's own projects.
type Projects interface {
	ProjectIDs(ctx context.Context, orgID uuid.UUID) ([]uuid.UUID, error)
}

// Service is the API key driving port. SECURITY: every caller-initiated write asks authz first — apikeys:write for an org or project key, membership for the owner of a personal token.
type Service struct {
	store      Store
	scheme     Scheme
	members    Members
	projects   Projects
	log        *slog.Logger
	unexpected apperror.UnexpectedFunc
	now        func() time.Time
	limits     limits.Checker
	uow        tenant.UnitOfWork
	audit      audit.Recording
}

// NewService binds the service to its dependencies.
func NewService(store Store, scheme Scheme, members Members, projects Projects, log *slog.Logger, unexpected apperror.UnexpectedFunc, opts ...Option) *Service {
	s := &Service{
		store:      store,
		scheme:     scheme,
		members:    members,
		projects:   projects,
		log:        log.With("module", "apikey"),
		unexpected: unexpected,
		now:        func() time.Time { return time.Now().UTC() },
		uow:        func(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) },
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Mint creates a new project key in the caller's project and returns it with its one-time plaintext secret.
func (s *Service) Mint(ctx context.Context, name string, scopes []string, resourceIDs []uuid.UUID, expiresAt *time.Time) (*APIKey, string, error) {
	ctx, span := tracer.Start(ctx, "apikey.Mint")
	defer span.End()

	tc, err := s.mintGate(ctx, KindProject, scopes, expiresAt)
	if err != nil {
		span.RecordError(err)
		return nil, "", err
	}
	span.SetAttributes(
		attribute.String("org_id", tc.OrgID.String()),
		attribute.String("project_id", tc.ProjectID.String()),
	)
	k, plaintext, err := s.scheme.Mint(tc.OrgID, tc.ProjectID, name, scopes, resourceIDs, expiresAt, s.now())
	if err != nil {
		span.RecordError(err)
		return nil, "", err
	}
	return s.saveMinted(ctx, span, tc, k, plaintext)
}

// MintOrg creates a new org key reaching grant and returns it with its one-time plaintext secret.
func (s *Service) MintOrg(ctx context.Context, name string, scopes []string, grant ProjectGrant, expiresAt *time.Time) (*APIKey, string, error) {
	ctx, span := tracer.Start(ctx, "apikey.MintOrg")
	defer span.End()

	tc, err := s.mintGate(ctx, KindOrg, scopes, expiresAt)
	if err != nil {
		span.RecordError(err)
		return nil, "", err
	}
	span.SetAttributes(attribute.String("org_id", tc.OrgID.String()), attribute.Bool("apikey.all_projects", grant.All))
	if err := s.requireOrgProjects(ctx, tc.OrgID, grant.ProjectIDs); err != nil {
		span.RecordError(err)
		return nil, "", err
	}
	k, plaintext, err := s.scheme.MintOrg(tc.OrgID, name, scopes, grant, expiresAt, s.now())
	if err != nil {
		span.RecordError(err)
		return nil, "", err
	}
	return s.saveMinted(ctx, span, tc, k, plaintext)
}

// MintPersonal creates a personal access token for the caller inside their org, reaching grant.
func (s *Service) MintPersonal(ctx context.Context, name string, scopes []string, grant ProjectGrant, expiresAt *time.Time) (*APIKey, string, error) {
	ctx, span := tracer.Start(ctx, "apikey.MintPersonal")
	defer span.End()

	tc, err := s.mintGate(ctx, KindPersonal, scopes, expiresAt)
	if err == nil {
		err = s.requireOrgProjects(ctx, tc.OrgID, grant.ProjectIDs)
	}
	if err != nil {
		span.RecordError(err)
		return nil, "", err
	}
	span.SetAttributes(attribute.String("org_id", tc.OrgID.String()), attribute.Bool("apikey.all_projects", grant.All))
	k, plaintext, err := s.scheme.MintPersonal(tc.OrgID, tc.UserID, name, scopes, grant, expiresAt, s.now())
	if err != nil {
		span.RecordError(err)
		return nil, "", err
	}
	return s.saveMinted(ctx, span, tc, k, plaintext)
}

func (s *Service) saveMinted(ctx context.Context, span trace.Span, tc tenant.Context, k *APIKey, plaintext string) (*APIKey, string, error) {
	k.CreatedBy = tc.UserID
	if saveErr := s.saveUnderLimit(ctx, tc, k); saveErr != nil {
		span.RecordError(saveErr)
		return nil, "", saveErr
	}
	span.SetAttributes(attribute.String("apikey.id", k.ID.String()))
	return k, plaintext, nil
}

// List returns the project keys in projectID within the caller's tenant scope.
func (s *Service) List(ctx context.Context, projectID uuid.UUID) ([]*APIKey, error) {
	ctx, span := tracer.Start(ctx, "apikey.List")
	defer span.End()
	span.SetAttributes(attribute.String("project_id", projectID.String()))
	if err := authz.Can(ctx, authz.APIKeysRead); err != nil {
		span.RecordError(err)
		return nil, err
	}

	out, err := s.store.List(ctx, projectID)
	if err != nil {
		span.RecordError(err)
		return nil, s.unexpected(ctx, "apikey.List: list", err, "project_id", projectID)
	}
	return out, nil
}

// ListOrg returns the org keys of the caller's org.
func (s *Service) ListOrg(ctx context.Context) ([]*APIKey, error) {
	ctx, span := tracer.Start(ctx, "apikey.ListOrg")
	defer span.End()
	if err := authz.Can(ctx, authz.APIKeysRead); err != nil {
		span.RecordError(err)
		return nil, err
	}

	out, err := s.store.ListOrg(ctx)
	if err != nil {
		span.RecordError(err)
		return nil, s.unexpected(ctx, "apikey.ListOrg: list", err)
	}
	return out, nil
}

// ListPersonal returns the caller's own personal access tokens in the caller's org.
func (s *Service) ListPersonal(ctx context.Context) ([]*APIKey, error) {
	ctx, span := tracer.Start(ctx, "apikey.ListPersonal")
	defer span.End()

	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.store.ListPersonal(ctx, tc.UserID)
	if err != nil {
		span.RecordError(err)
		return nil, s.unexpected(ctx, "apikey.ListPersonal: list", err)
	}
	return out, nil
}

// RevokePersonalOf permanently revokes every personal token userID holds in orgID; it is the org's member-removed hook. SECURITY: revoked is final; re-joining never revives a token.
func (s *Service) RevokePersonalOf(ctx context.Context, orgID, userID uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "apikey.RevokePersonalOf")
	defer span.End()
	span.SetAttributes(attribute.String("org_id", orgID.String()), attribute.String("user_id", userID.String()))

	if err := s.store.RevokePersonal(tenant.WithOrg(ctx, orgID), userID, s.now()); err != nil {
		span.RecordError(err)
		return s.unexpected(ctx, "apikey.RevokePersonalOf", err, "org_id", orgID, "user_id", userID)
	}
	return nil
}

// GrantProjects widens an org key's or personal token's selected projects by projectIDs.
func (s *Service) GrantProjects(ctx context.Context, id uuid.UUID, projectIDs []uuid.UUID) (*APIKey, error) {
	ctx, span := tracer.Start(ctx, "apikey.GrantProjects")
	defer span.End()
	span.SetAttributes(attribute.String("apikey.id", id.String()))

	return s.promote(ctx, id, func(tc tenant.Context, k *APIKey) error {
		if err := s.requireOrgProjects(ctx, tc.OrgID, projectIDs); err != nil {
			return err
		}
		return k.GrantProjects(projectIDs)
	})
}

// GrantAllProjects promotes an org key or personal token to every project of its org; the promotion cannot be undone.
func (s *Service) GrantAllProjects(ctx context.Context, id uuid.UUID) (*APIKey, error) {
	ctx, span := tracer.Start(ctx, "apikey.GrantAllProjects")
	defer span.End()
	span.SetAttributes(attribute.String("apikey.id", id.String()))

	return s.promote(ctx, id, func(_ tenant.Context, k *APIKey) error { return k.GrantAllProjects() })
}

func (s *Service) promote(ctx context.Context, id uuid.UUID, widen func(tenant.Context, *APIKey) error) (*APIKey, error) {
	tc, k, err := s.loadForChange(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := widen(tc, k); err != nil {
		return nil, err
	}
	err = s.audit.Do(ctx, func(ctx context.Context) (audit.Event, error) {
		if saveErr := s.store.Save(ctx, k); saveErr != nil {
			return audit.Event{}, s.unexpected(ctx, "apikey.promote: save", saveErr, "apikey_id", id)
		}
		return keyEvent("apikey.grant_changed", k), nil
	})
	if err != nil {
		return nil, err
	}
	return k, nil
}

// Revoke marks a key permanently unusable in the caller's tenant scope.
func (s *Service) Revoke(ctx context.Context, id uuid.UUID) error {
	ctx, span := tracer.Start(ctx, "apikey.Revoke")
	defer span.End()
	span.SetAttributes(attribute.String("apikey.id", id.String()))

	_, k, err := s.loadForChange(ctx, id)
	if err != nil {
		span.RecordError(err)
		return err
	}
	if k.RevokedAt == nil {
		now := s.now()
		k.RevokedAt = &now
	}
	return s.audit.Do(ctx, func(ctx context.Context) (audit.Event, error) {
		if saveErr := s.store.Save(ctx, k); saveErr != nil {
			span.RecordError(saveErr)
			return audit.Event{}, s.unexpected(ctx, "apikey.Revoke: save", saveErr, "apikey_id", id)
		}
		return keyEvent("apikey.revoked", k), nil
	})
}

// SECURITY: the one gate every mint passes — who may mint the kind, never a retired scope, and a lifetime within MaxLifetime.
func (s *Service) mintGate(ctx context.Context, kind Kind, scopes []string, expiresAt *time.Time) (tenant.Context, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return tenant.Context{}, err
	}
	if err := s.requireMinter(ctx, kind, tc, scopes); err != nil {
		return tenant.Context{}, err
	}
	if err := requireMintable(scopes); err != nil {
		return tenant.Context{}, err
	}
	for _, sc := range scopes {
		if err := authz.CanPutScope(ctx, sc); err != nil {
			if authz.IsDeniedError(err) {
				return tenant.Context{}, &ScopeNotHeldError{Scope: sc}
			}
			return tenant.Context{}, err
		}
	}
	return tc, validateLifetime(expiresAt, s.now())
}

func (s *Service) requireMinter(ctx context.Context, kind Kind, tc tenant.Context, scopes []string) error {
	switch kind {
	case KindPersonal:
		if err := s.members.RequireMember(ctx, tc.OrgID, tc.UserID); err != nil {
			return err
		}
		if hasOrgLevelScope(scopes) {
			return authz.CanOrgWide(ctx, authz.APIKeysWrite)
		}
		return nil
	case KindOrg:
		return authz.CanOrgWide(ctx, authz.APIKeysWrite)
	}
	if err := authz.Can(ctx, authz.APIKeysWrite); err != nil {
		return err
	}
	if !authz.ReachesProject(ctx, tc.OrgID, tc.ProjectID) {
		return &org.ProjectGrantEscalationError{ProjectID: tc.ProjectID}
	}
	return nil
}

// SECURITY: a personal token belongs to its owner alone — to anyone else it reads as absent — and every other kind needs an owner or admin.
func (s *Service) loadForChange(ctx context.Context, id uuid.UUID) (tenant.Context, *APIKey, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return tenant.Context{}, nil, err
	}
	k, err := s.load(ctx, tc, id)
	if err != nil {
		return tenant.Context{}, nil, err
	}
	switch k.Kind {
	case KindOrg:
		return tc, k, authz.CanOrgWide(ctx, authz.APIKeysWrite)
	case KindProject:
		// SECURITY: a project key outside the caller's grant reads as absent, like a key of another project.
		if !authz.ReachesProject(ctx, k.OrgID, k.ProjectID) {
			return tenant.Context{}, nil, &NotFoundError{}
		}
		return tc, k, authz.Can(ctx, authz.APIKeysWrite)
	}
	if tc.UserID == uuid.Nil || k.CreatedBy != tc.UserID {
		return tenant.Context{}, nil, &NotFoundError{}
	}
	return tc, k, s.members.RequireMember(ctx, tc.OrgID, tc.UserID)
}

func requireMintable(scopes []string) error {
	for _, sc := range scopes {
		if !authn.Valid(sc) {
			return &UnknownScopeError{Scope: sc}
		}
		if !authn.Mintable(sc) {
			return &RetiredScopeError{Scope: sc}
		}
	}
	return nil
}

func hasOrgLevelScope(scopes []string) bool {
	return slices.ContainsFunc(scopes, func(sc string) bool {
		level, ok := authn.LevelOf(sc)
		return ok && level == authn.LevelOrg
	})
}

// SECURITY: a key outside the caller's own project, or a granted key seen from a project, reports the same *NotFoundError as a missing id.
func (s *Service) load(ctx context.Context, tc tenant.Context, id uuid.UUID) (*APIKey, error) {
	k, err := s.store.ByID(ctx, id)
	if err != nil {
		if IsNotFoundError(err) {
			return nil, err
		}
		return nil, s.unexpected(ctx, "apikey.load", err, "apikey_id", id)
	}
	if k.OrgID != tc.OrgID || k.ProjectID != tc.ProjectID {
		return nil, &NotFoundError{}
	}
	return k, nil
}

// SECURITY: a project the caller does not reach is ROL012 before the org check, so a restricted caller learns nothing about which projects exist.
func (s *Service) requireOrgProjects(ctx context.Context, orgID uuid.UUID, projectIDs []uuid.UUID) error {
	if len(projectIDs) == 0 {
		return nil
	}
	for _, id := range projectIDs {
		if !authz.ReachesProject(ctx, orgID, id) {
			return &org.ProjectGrantEscalationError{ProjectID: id}
		}
	}
	owned, err := s.projects.ProjectIDs(ctx, orgID)
	if err != nil {
		return s.unexpected(ctx, "apikey: list org projects", err, "org_id", orgID)
	}
	for _, id := range projectIDs {
		if !slices.Contains(owned, id) {
			return &ProjectNotInOrgError{ProjectID: id.String()}
		}
	}
	return nil
}

// Authenticator turns a raw API key credential into a session.Principal.
type Authenticator struct {
	store     Store
	usage     *UsageWorker
	scheme    Scheme
	suspended SuspendedCreators
}

// SuspendedCreators reports whether the person a key acts for is suspended.
type SuspendedCreators interface {
	IsSuspended(ctx context.Context, userID uuid.UUID) (bool, error)
}

// AuthenticatorOption configures an Authenticator.
type AuthenticatorOption func(*Authenticator)

// WithSuspendedCreators stops every key whose creator or owner is suspended.
func WithSuspendedCreators(s SuspendedCreators) AuthenticatorOption {
	return func(a *Authenticator) { a.suspended = s }
}

// NewAuthenticator binds an Authenticator to its store, usage recorder and key scheme. usage may be nil.
func NewAuthenticator(s Store, u *UsageWorker, scheme Scheme, opts ...AuthenticatorOption) *Authenticator {
	a := &Authenticator{store: s, usage: u, scheme: scheme}
	for _, opt := range opts {
		opt(a)
	}
	return a
}

// Scheme returns the key scheme this Authenticator resolves, so a surface gate never restates it.
func (a *Authenticator) Scheme() Scheme { return a.scheme }

var _ authn.Authenticator = (*Authenticator)(nil)

// Authenticate implements authn.Authenticator.
func (a *Authenticator) Authenticate(ctx context.Context, raw string) (session.Principal, error) {
	k, err := a.resolve(ctx, raw)
	if err != nil {
		return session.Principal{}, err
	}
	return principalFor(k), nil
}

// SECURITY: every rejection collapses to one opaque *authn.UnauthorizedError and a store failure is *authn.UnavailableError; the shape gate short-circuits on purpose because the prefix is public config, and equalizing it would buy a DoS amplifier.
func (a *Authenticator) resolve(ctx context.Context, raw string) (*APIKey, error) {
	if a.scheme.Authn().Looks(raw) != authn.ShapeAPIKey {
		return nil, &authn.UnauthorizedError{}
	}
	sum := sha256.Sum256([]byte(raw))
	k, err := a.store.BySecretHash(ctx, sum)
	if err != nil && !IsNotFoundError(err) {
		return nil, &authn.UnavailableError{Cause: err}
	}
	if err != nil || k == nil || !k.Usable(time.Now().UTC()) {
		return nil, &authn.UnauthorizedError{}
	}
	if k.Kind == KindPersonal && k.CreatedBy == uuid.Nil {
		return nil, &authn.UnauthorizedError{}
	}
	if a.suspended != nil && k.CreatedBy != uuid.Nil {
		suspended, err := a.suspended.IsSuspended(ctx, k.CreatedBy)
		if err != nil {
			return nil, &authn.UnavailableError{Cause: err}
		}
		// SECURITY: the masked 401, so a third-party key holder learns nothing about the creator's account.
		if suspended {
			ratelimit.NoteGenuineCredential(ctx)
			return nil, &authn.UnauthorizedError{}
		}
	}
	if a.usage != nil {
		a.usage.Record(k.ID, tenant.Context{OrgID: k.OrgID, ProjectID: k.ProjectID}, time.Now().UTC())
	}
	return k, nil
}

// SECURITY: a key is not a person, so UserID stays nil and no secret travels with the principal.
func principalFor(k *APIKey) session.Principal {
	return session.Principal{
		UserID:          uuid.Nil,
		KeyID:           k.ID,
		KeyOwnerID:      k.CreatedBy,
		Name:            k.Name,
		Source:          session.SourceAPIKey,
		Scopes:          slices.Clone(k.Scopes),
		ActiveOrgID:     k.OrgID,
		ActiveProjectID: k.ProjectID,
		ProjectIDs:      k.ReachableProjects(),
		AllProjects:     k.AllProjects,
		ResourceIDs:     slices.Clone(k.ResourceIDs),
		IssuedAt:        k.CreatedAt,
	}
}
