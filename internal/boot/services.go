package boot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/apikey"
	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/auth"
	"altalune.id/opensheet/internal/invite"
	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/onboard"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/password"
	"altalune.id/opensheet/internal/platform"
	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/capabilities"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/ratelimit"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/platform/tokens"
	"altalune.id/opensheet/internal/project"
	"altalune.id/opensheet/internal/role"
	"altalune.id/opensheet/internal/todo"
	"altalune.id/opensheet/internal/user"
	"altalune.id/opensheet/internal/webhook"
	"altalune.id/opensheet/mailer"
)

const apiKeyUsageFlushInterval = 30 * time.Second

// Services is every domain store, service and workflow the composition root wires.
type Services struct {
	UserStore    user.Store
	OrgStore     org.Store
	ProjectStore project.Store
	TodoStore    todo.Store
	InviteStore  invite.Store
	OnboardStore onboard.Store
	WebhookStore webhook.Store
	RoleStore    role.Store

	Auth     *auth.Service
	Users    *user.Service
	Orgs     *org.Service
	Projects *project.Service
	Todos    *todo.Service
	Invites  *invite.Service
	Onboards *onboard.Service
	Webhooks *webhook.Service
	Roles    *role.Service

	Onboard *user.OnboardWorkflow

	Authn       authn.Authenticator
	KeyAuthn    *apikey.Authenticator
	Throttle    *ratelimit.Throttle
	APIKeys     *apikey.Service
	APIKeyUsage *apikey.UsageWorker

	Limits *limits.Service
	Audit  *audit.Recorder

	audited audit.Recording
	mail    mailer.Mailer

	opensheetServices
}

func buildServices(cfg *config.Config, k *platform.Kernel, caps capabilities.Capabilities) (*Services, error) {
	pool := k.Pool
	pgConn := k.PgConn
	log := k.Log
	reporter := k.Reporter
	mail := k.Mail

	userStore := user.NewStore(cfg.DB, pool)
	orgStore := org.NewStore(cfg.DB, pool, pgConn)
	projectStore := project.NewStore(cfg.DB, pool, pgConn)
	todoStore := todo.NewStore(cfg.DB, pool, pgConn)
	inviteStore := invite.NewStore(cfg.DB, pool, pgConn)
	onboardStore := onboard.NewStore(cfg.DB, pool)
	roleStore := role.NewStore(cfg.DB, pool, pgConn)
	uow := tenant.NewUnitOfWork(cfg.DB, pool, pgConn)
	resolver := newAuthzResolver(orgStore, roleStore, org.NewStaffDirectory(orgStore, cfg.Mode == config.ModeCloud))
	auditRec := audit.NewRecorder(cfg.DB, pool, pgConn)
	audited := audit.Recording{UoW: uow, Rec: auditRec}
	lim := limits.NewService(limits.NewStore(cfg.DB, pool), cfg.Mode, limits.WithContact(cfg.Compliance.ContactEmail),
		limits.WithAudit(audited, systemOrgID(orgStore)))

	orgs := org.NewService(orgStore, caps, log, reporter.Unexpected, uow, org.WithPermissions(resolver), org.WithProjects(projectStoreForGrants{store: projectStore}),
		org.WithLimits(lim), org.WithStaff(org.NewStaffDirectory(orgStore, cfg.Mode == config.ModeCloud)), org.WithAudit(audited))
	counter := orgs.Counter()
	roles := newRoleService(cfg, roleStore, orgStore, log, reporter.Unexpected, uow, role.WithLimits(lim), role.WithAudit(audited))
	projects := project.NewService(projectStore, log, reporter.Unexpected, uow, project.WithLimits(lim))
	todos := todo.NewService(todoStore, log, reporter.Unexpected, k.Queue)
	onboards := onboard.NewService(onboardStore, log, reporter.Unexpected)
	webhookStore := webhook.NewStore(cfg.DB, pool, pgConn)
	webhooks := webhook.NewService(webhookStore, log, reporter.Unexpected, k.Sealer, k.Outbox, projectSlugs{svc: projects}, webhook.WithLimits(lim, uow), webhook.WithAudit(audited))

	invitesEnabled := cfg.Mode == config.ModeCloud || cfg.OIDC.Issuer != ""

	sendWorkflow := invite.NewSendWorkflow(
		inviteStore,
		mail,
		strings.TrimRight(cfg.HTTP.BaseURL, "/")+cfg.HTTP.BasePath,
		log,
		reporter.Unexpected,
		invite.WithSendUnitOfWork(uow),
		invite.WithSendLimits(lim, counter),
		invite.WithSendAudit(audited),
		invite.WithSendCap(auditRec),
		invite.WithRecipientThrottle(newThrottle(cfg, k)),
	)
	acceptWorkflow := newAcceptWorkflow(inviteStore, userStore, orgStore, uow, log, reporter.Unexpected, invite.WithAcceptLimits(lim, counter), invite.WithAcceptAudit(audited))
	invites := invite.NewService(inviteStore, sendWorkflow, acceptWorkflow, invitesEnabled, log, reporter.Unexpected, invite.WithPermissions(resolver), invite.WithMembers(orgStore), invite.WithProjects(projectStoreForGrants{store: projectStore}), invite.WithAudit(audited))

	users := user.NewService(
		userStore,
		user.GenesisConfig{Email: cfg.Genesis.Email, Password: cfg.Genesis.Password},
		log,
		reporter.Unexpected,
		user.WithInviteFinder(invites),
		user.WithSuspension(staffDirectory{StaffDirectory: org.NewStaffDirectory(orgStore, cfg.Mode == config.ModeCloud), store: orgStore}, audited, cfg.Compliance.ContactEmail),
	)

	onboardWorkflow := newOnboardWorkflow(cfg, userStore, orgStore, projectStore, inviteStore, uow, log, reporter.Unexpected, user.WithOnboardLimits(lim, counter), user.WithOnboardAudit(audited))

	genesisHash, err := hashGenesisPassword(cfg.Genesis.Password)
	if err != nil {
		return nil, fmt.Errorf("boot: hash genesis password: %w", err)
	}
	local := auth.NewLocalLogin(
		userStoreForAuth{store: userStore},
		auth.Genesis{
			Email:        cfg.Genesis.Email,
			PasswordHash: genesisHash,
			Name:         cfg.Genesis.Email,
		},
		log,
		reporter.Unexpected,
		auth.WithLocalNotFound(user.IsNotFoundError),
	)

	oidcOpts := []auth.OIDCOption{
		auth.WithSignupRequired(user.IsSignupRequiredError),
	}
	if cfg.Mode == config.ModeSelfhosted {
		oidcOpts = append(oidcOpts, auth.WithAllowSignup(func(ctx context.Context, email string) error {
			if req, rerr := onboards.Required(ctx); rerr == nil && req {
				return nil
			}
			return users.CheckOIDCSignupEligibility(ctx, email)
		}))
	}
	oidcLogin := auth.NewOIDCLogin(
		func(ctx context.Context, claims auth.EnsureClaims) (*auth.UserRef, bool, error) {
			u, err := users.EnsureFromOIDC(ctx, user.Claims(claims))
			if err != nil {
				return nil, false, err
			}
			return &auth.UserRef{ID: u.ID, Email: u.Email, Name: u.Name, Source: u.Source, IsAdmin: u.IsAdmin, Locale: u.Locale, Theme: u.Theme, ColorMode: u.ColorMode, TipsSeen: u.TipsSeen, LastProjectID: u.LastProjectID, TermsAcceptedAt: u.TermsAcceptedAt}, false, nil
		},
		func(ctx context.Context, req auth.OnboardRequest) (auth.OnboardResult, error) {
			res, err := onboardWorkflow.Onboard(ctx, req.UserID, req.Email)
			if re, ok := errors.AsType[*limits.ReachedError](joinRefused(err)); ok {
				return auth.OnboardResult{Notice: limits.JoinNotice(req.Locale, cfg.Mode, re, cfg.Compliance.ContactEmail)}, err
			}
			if err != nil {
				return auth.OnboardResult{}, err
			}
			return auth.OnboardResult{OrgID: res.OrgID, ProjectID: res.ProjectID}, nil
		},
		log,
		reporter.Unexpected,
		oidcOpts...,
	)

	auths := auth.NewService(local, oidcLogin, log, reporter.Unexpected,
		auth.WithSignInGate(users.RequireActive),
		auth.WithSignInStamp(func(ctx context.Context, id uuid.UUID) error { return userStore.StampSignIn(ctx, id, time.Now()) }))

	keyStore := apikey.NewStore(cfg.DB, pool, pgConn)
	keyUsage := apikey.NewUsageWorker(keyStore, apiKeyUsageFlushInterval, log)
	keyScheme := apikey.NewScheme(cfg.API.KeyPrefix)
	keyAuthn := apikey.NewAuthenticator(keyStore, keyUsage, keyScheme, apikey.WithSuspendedCreators(users))
	keys := apikey.NewService(keyStore, keyScheme, orgs, projectServiceForAPIKeys{svc: projects}, log, reporter.Unexpected, apikey.WithLimits(lim, uow), apikey.WithAudit(audited))
	orgs.OnMemberRemoved(keys.RevokePersonalOf)
	// SECURITY: key first, so its shape gate rejects a non-key credential without a DB call.
	tenantResolution := user.WithTenantResolution(
		orgStoreForOnboard{store: orgStore},
		projectStoreForOnboard{store: projectStore},
	)
	tokenAuthn := tokens.NewAuthenticator(k.Verifier, credentialScheme(keyScheme, cfg.Tokens.Introspection))
	throttle := newThrottle(cfg, k)
	chain := throttledAuthn(authn.Chain{keyAuthn, user.NewAuthenticator(tokenAuthn, userStore, tenantResolution, user.WithSuspendedContact(cfg.Compliance.ContactEmail))}, throttle)

	return &Services{
		UserStore:    userStore,
		OrgStore:     orgStore,
		ProjectStore: projectStore,
		TodoStore:    todoStore,
		InviteStore:  inviteStore,
		OnboardStore: onboardStore,
		WebhookStore: webhookStore,
		RoleStore:    roleStore,
		Auth:         auths,
		Users:        users,
		Orgs:         orgs,
		Projects:     projects,
		Todos:        todos,
		Invites:      invites,
		Onboards:     onboards,
		Webhooks:     webhooks,
		Roles:        roles,
		Onboard:      onboardWorkflow,
		Authn:        chain,
		KeyAuthn:     keyAuthn,
		Throttle:     throttle,
		APIKeys:      keys,
		APIKeyUsage:  keyUsage,
		Limits:       lim,
		Audit:        auditRec,
		audited:      audited,
		mail:         mail,

		opensheetServices: opensheetServices{Authz: resolver},
	}, nil
}

func newRoleService(cfg *config.Config, roles role.Store, orgs org.Store, log *slog.Logger, unexpected apperror.UnexpectedFunc, uow tenant.UnitOfWork, opts ...role.Option) *role.Service {
	return role.NewService(roles, orgStaffForRoles{store: orgs, cloud: cfg.Mode == config.ModeCloud}, log, unexpected, uow, opts...)
}

func newAcceptWorkflow(invites invite.Store, users user.Store, orgs org.Store, uow tenant.UnitOfWork, log *slog.Logger, unexpected apperror.UnexpectedFunc, opts ...invite.AcceptOption) *invite.AcceptWorkflow {
	return invite.NewAcceptWorkflow(invites, userStoreForInvite{store: users}, orgStoreForInvite{store: orgs}, log, unexpected,
		append([]invite.AcceptOption{invite.WithUnitOfWork(uow)}, opts...)...)
}

func newOnboardWorkflow(cfg *config.Config, users user.Store, orgs org.Store, projects project.Store, invites invite.Store, uow tenant.UnitOfWork, log *slog.Logger, unexpected apperror.UnexpectedFunc, opts ...user.OnboardOption) *user.OnboardWorkflow {
	return user.NewOnboardWorkflow(users, orgStoreForOnboard{store: orgs}, projectStoreForOnboard{store: projects},
		inviteStoreForOnboard{store: invites}, onboardPolicyFrom(cfg), log, unexpected, append([]user.OnboardOption{user.WithOnboardUnitOfWork(uow)}, opts...)...)
}

func joinRefused(err error) error {
	if sr, ok := errors.AsType[*user.SignupRequiredError](err); ok {
		return sr.JoinRefused
	}
	return nil
}

func onboardPolicyFrom(cfg *config.Config) user.Policy {
	policyMode := user.PolicyModeCloud
	if cfg.Mode == config.ModeSelfhosted {
		policyMode = user.PolicyModeSelfhosted
	}
	return user.Policy{Mode: policyMode}
}

func hashGenesisPassword(plain string) (string, error) {
	if strings.TrimSpace(plain) == "" {
		return "", nil
	}
	return password.Hash(plain)
}
