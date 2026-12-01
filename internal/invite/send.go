package invite

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/ratelimit"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/mailer"
	"altalune.id/opensheet/nanoid"
)

// DefaultTTL is applied when SendRequest.TTL is zero.
const DefaultTTL = 7 * 24 * time.Hour

// TokenGenFunc mints a fresh raw token and its stored hash.
type TokenGenFunc = func() (raw, hash string, err error)

// SendRequest is the input to SendWorkflow.Execute.
type SendRequest struct {
	Email  string
	Role   Role
	RoleID uuid.UUID
	TTL    time.Duration
	// Grant names the projects the invitee reaches; nil reaches every project.
	Grant *org.ProjectGrant
}

// SendWorkflow issues an invite: mints a token, persists the aggregate, and emails the raw token in an accept URL.
type SendWorkflow struct {
	invites    Store
	mailer     mailer.Mailer
	baseURL    string
	tokenGen   TokenGenFunc
	clock      func() time.Time
	uow        tenant.UnitOfWork
	limits     Limiter
	counter    MemberCounter
	audit      audit.Recording
	sent       SentLog
	recipients *ratelimit.Throttle
	log        *slog.Logger
	unexpected apperror.UnexpectedFunc
}

// SendOption configures a SendWorkflow.
type SendOption func(*SendWorkflow)

// WithTokenGen overrides the token generator (defaults to nanoid.NewInviteToken).
func WithTokenGen(gen TokenGenFunc) SendOption {
	return func(w *SendWorkflow) { w.tokenGen = gen }
}

// WithClock overrides the workflow clock (defaults to time.Now UTC).
func WithClock(clock func() time.Time) SendOption {
	return func(w *SendWorkflow) { w.clock = clock }
}

// NewSendWorkflow wires the workflow.
func NewSendWorkflow(invites Store, mail mailer.Mailer, baseURL string, log *slog.Logger, unexpected apperror.UnexpectedFunc, opts ...SendOption) *SendWorkflow {
	w := &SendWorkflow{
		invites:    invites,
		mailer:     mail,
		baseURL:    strings.TrimRight(baseURL, "/"),
		tokenGen:   nanoid.NewInviteToken,
		clock:      func() time.Time { return time.Now().UTC() },
		uow:        func(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) },
		log:        log,
		unexpected: unexpected,
	}
	for _, opt := range opts {
		opt(w)
	}
	return w
}

// Execute mints an invite, persists it, and emails the raw token.
func (w *SendWorkflow) Execute(ctx context.Context, req SendRequest) (*Invite, error) {
	ctx, span := tracer.Start(ctx, "invite.Send.Execute")
	defer span.End()

	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	span.SetAttributes(
		attribute.String("org_id", tc.OrgID.String()),
	)

	if !validGrant(req.Role, req.RoleID) {
		return nil, &InvalidRoleError{Role: string(req.Role)}
	}
	if _, err := normalizeEmail(req.Email); err != nil {
		return nil, err
	}
	ttl := req.TTL
	if ttl <= 0 {
		ttl = DefaultTTL
	}

	raw, _, err := w.tokenGen()
	if err != nil {
		span.RecordError(err)
		return nil, w.unexpected(ctx, "invite.Send: tokenGen", fmt.Errorf("invite.Send: tokenGen: %w", err))
	}
	inv, err := New(NewParams{
		OrgID:  tc.OrgID,
		Email:  req.Email,
		Role:   req.Role,
		RoleID: req.RoleID,
		TTL:    ttl,
		Token:  raw,
		Now:    w.clock(),
	})
	if err != nil {
		span.RecordError(err)
		return nil, err
	}
	if req.Grant != nil {
		inv.AllProjects, inv.ProjectIDs = req.Grant.All, slices.Clone(req.Grant.ProjectIDs)
	}
	err = w.uow(ctx, func(ctx context.Context) error {
		if err := w.lockOrg(ctx, tc.OrgID); err != nil {
			return err
		}
		if err := w.replacePending(ctx, inv); err != nil {
			return err
		}
		if err := w.checkSeats(ctx, tc.OrgID); err != nil {
			return err
		}
		if err := w.checkDaily(ctx, tc.OrgID); err != nil {
			return err
		}
		if err := w.recipients.Check(ctx, RecipientRule(), recipientSubject(tc.OrgID, inv.Email)); err != nil {
			return err
		}
		if err := w.invites.Save(ctx, inv); err != nil {
			span.RecordError(err)
			return w.unexpected(ctx, "invite.Send: save", fmt.Errorf("invite.Send: save: %w", err),
				"invite_id", inv.ID)
		}
		return record(ctx, w.audit, inviteEvent("invite.sent", inv))
	})
	if err != nil {
		return nil, err
	}
	// NOTE: spent after commit, so a rolled-back send costs nothing; concurrent sends to one address can overshoot the budget slightly.
	_ = w.recipients.Spend(ctx, RecipientRule(), recipientSubject(tc.OrgID, inv.Email))

	msg := mailer.Message{
		To:      inv.Email,
		Subject: "You've been invited",
		TextBody: fmt.Sprintf(
			"Accept your invite:\n\n%s/invites/accept?token=%s\n\nExpires at %s.",
			w.baseURL, raw, inv.ExpiresAt.Format(time.RFC3339),
		),
	}
	if err := w.mailer.Send(ctx, msg); err != nil {
		span.RecordError(err)
		return nil, w.unexpected(ctx, "invite.Send: mail", fmt.Errorf("invite.Send: mail: %w", err),
			"invite_id", inv.ID)
	}
	span.SetAttributes(attribute.String("invite.id", inv.ID.String()))
	return inv, nil
}
