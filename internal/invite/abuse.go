package invite

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/ratelimit"
)

const dailyWindow = 24 * time.Hour

// SentLog counts the org on ctx's audit events of action since a time, with the oldest one's time.
type SentLog interface {
	CountSince(ctx context.Context, action string, since time.Time) (int, time.Time, error)
}

// RecipientRule is one org's invite budget for one address: 5 a day.
func RecipientRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "invite-recipient", Rate: 5, Per: dailyWindow, Burst: 5}
}

// WithRecipientThrottle spends RecipientRule per org and invited address.
func WithRecipientThrottle(t *ratelimit.Throttle) SendOption {
	return func(w *SendWorkflow) { w.recipients = t }
}

// WithSendCap holds Send to the org.invites_daily limit, counted from log.
func WithSendCap(log SentLog) SendOption {
	return func(w *SendWorkflow) { w.sent = log }
}

// SECURITY: counts invite.sent events, not rows, because a revoke deletes the row and would otherwise refund the budget.
func (w *SendWorkflow) checkDaily(ctx context.Context, orgID uuid.UUID) error {
	if w.sent == nil || w.limits == nil {
		return nil
	}
	maxSent, err := w.limits.Effective(ctx, limits.OrgInvitesDaily, limits.Subject{Kind: limits.SubjectOrg, ID: orgID})
	if err != nil {
		return w.unexpected(ctx, "invite.Send: daily limit", err, "org_id", orgID)
	}
	if maxSent == limits.Unlimited {
		return nil
	}
	now := w.clock()
	n, oldest, err := w.sent.CountSince(ctx, "invite.sent", now.Add(-dailyWindow))
	if err != nil {
		return w.unexpected(ctx, "invite.Send: count sent", err, "org_id", orgID)
	}
	if int64(n) < maxSent {
		return nil
	}
	freed := oldest.Add(dailyWindow)
	if int64(n) > maxSent {
		freed = now.Add(dailyWindow)
	}
	w.log.WarnContext(ctx, "ratelimit: refused", "rule", string(limits.OrgInvitesDaily), "subject", "org:"+orgID.String())
	return &ratelimit.LimitedError{Rule: string(limits.OrgInvitesDaily), RetryAfter: max(time.Second, freed.Sub(now))}
}

// SECURITY: keyed by org and the address without its plus tag, so one org cannot block another's invites or dodge its own budget with tags.
func recipientSubject(orgID uuid.UUID, email string) string {
	local, domain, ok := strings.Cut(strings.ToLower(strings.TrimSpace(email)), "@")
	if ok {
		local, _, _ = strings.Cut(local, "+")
		email = local + "@" + domain
	}
	return "org:" + orgID.String() + ":" + ratelimit.EmailSubject(email)
}

// SECURITY: one pending invite per address and org, so a resend replaces the old link instead of adding a second.
func (w *SendWorkflow) replacePending(ctx context.Context, inv *Invite) error {
	pending, err := w.invites.ListPending(ctx, inv.OrgID)
	if err != nil {
		return w.unexpected(ctx, "invite.Send: list pending", err, "org_id", inv.OrgID)
	}
	for _, p := range pending {
		if p.Email != inv.Email {
			continue
		}
		if err := w.invites.Delete(ctx, p.ID); err != nil {
			return w.unexpected(ctx, "invite.Send: replace pending", err, "invite_id", p.ID)
		}
	}
	return nil
}
