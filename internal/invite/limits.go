package invite

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/limits"
	"altalune.id/opensheet/internal/platform/tenant"
)

// Limiter locks a subject's row and refuses a create past its limit.
type Limiter interface {
	Lock(ctx context.Context, subs ...limits.Subject) error
	Check(ctx context.Context, key limits.Key, sub limits.Subject, used int64) error
	Effective(ctx context.Context, key limits.Key, sub limits.Subject) (int64, error)
}

// Seats is an org's seat use: members plus pending unexpired invites against the org.members limit.
type Seats struct {
	Used    int64
	Max     int64
	Pending int64
}

// Unlimited reports whether the org has no seat limit.
func (s Seats) Unlimited() bool { return s.Max == limits.Unlimited }

// MemberCounter counts what the membership limits measure and names the org a seat refusal shows.
type MemberCounter interface {
	CountMembers(ctx context.Context, orgID uuid.UUID) (int64, error)
	CountOrgsJoined(ctx context.Context, userID uuid.UUID) (int64, error)
	IsStaff(ctx context.Context, userID uuid.UUID) (bool, error)
	OrgName(ctx context.Context, orgID uuid.UUID) (string, error)
}

// WithSendUnitOfWork saves each invite in a unit of work, under the org's seat lock.
func WithSendUnitOfWork(uow func(ctx context.Context, fn func(ctx context.Context) error) error) SendOption {
	return func(w *SendWorkflow) { w.uow = uow }
}

// WithSendLimits holds Send to the org's seats: members plus pending unexpired invites.
func WithSendLimits(l Limiter, c MemberCounter) SendOption {
	return func(w *SendWorkflow) { w.limits, w.counter = l, c }
}

// WithAcceptLimits holds Accept to the acceptor's org-membership limit and the org's seats.
func WithAcceptLimits(l Limiter, c MemberCounter) AcceptOption {
	return func(w *AcceptWorkflow) { w.limits, w.counter = l, c }
}

// Seats reports the caller's org seat use for the invites page.
func (s *Service) Seats(ctx context.Context) (Seats, error) {
	orgID, err := tenantOrg(ctx)
	if err != nil {
		return Seats{}, err
	}
	if s.send == nil {
		return Seats{Max: limits.Unlimited}, nil
	}
	return s.send.seats(ctx, orgID)
}

// SendAllowed returns the *limits.ReachedError Send would refuse the caller's org with, read without a lock, so the console can disable the invite form with its reason.
func (s *Service) SendAllowed(ctx context.Context) error {
	orgID, err := tenantOrg(ctx)
	if err != nil {
		return err
	}
	if s.send == nil || s.send.limits == nil {
		return nil
	}
	seats, err := s.send.seats(ctx, orgID)
	if err != nil {
		return err
	}
	return s.send.seatRefusal(ctx, orgID, seats)
}

func (w *SendWorkflow) lockOrg(ctx context.Context, orgID uuid.UUID) error {
	if w.limits == nil {
		return nil
	}
	if err := w.limits.Lock(ctx, limits.Subject{Kind: limits.SubjectOrg, ID: orgID}); err != nil {
		return w.unexpected(ctx, "invite.Send: limit lock", err, "org_id", orgID)
	}
	return nil
}

func (w *SendWorkflow) checkSeats(ctx context.Context, orgID uuid.UUID) error {
	if w.limits == nil {
		return nil
	}
	seats, err := w.seats(ctx, orgID)
	if err != nil {
		return err
	}
	return w.seatRefusal(ctx, orgID, seats)
}

func (w *SendWorkflow) seatRefusal(ctx context.Context, orgID uuid.UUID, seats Seats) error {
	err := w.limits.Check(ctx, limits.OrgMembers, limits.Subject{Kind: limits.SubjectOrg, ID: orgID}, seats.Used)
	re, ok := errors.AsType[*limits.ReachedError](err)
	if !ok {
		return err
	}
	re.Pending = seats.Pending
	if re.Name, err = w.counter.OrgName(ctx, orgID); err != nil {
		return w.unexpected(ctx, "invite.Send: org name", err, "org_id", orgID)
	}
	return re
}

func (w *SendWorkflow) seats(ctx context.Context, orgID uuid.UUID) (Seats, error) {
	if w.limits == nil {
		return Seats{Max: limits.Unlimited}, nil
	}
	maxSeats, err := w.limits.Effective(ctx, limits.OrgMembers, limits.Subject{Kind: limits.SubjectOrg, ID: orgID})
	if err != nil {
		return Seats{}, w.unexpected(ctx, "invite.Seats: limit", err, "org_id", orgID)
	}
	members, err := w.counter.CountMembers(ctx, orgID)
	if err != nil {
		return Seats{}, w.unexpected(ctx, "invite.Seats: count members", err, "org_id", orgID)
	}
	pending, err := w.invites.ListPending(ctx, orgID)
	if err != nil {
		return Seats{}, w.unexpected(ctx, "invite.Seats: count pending", err, "org_id", orgID)
	}
	open := countUnexpired(pending, w.clock())
	return Seats{Used: members + open, Max: maxSeats, Pending: open}, nil
}

func countUnexpired(invites []*Invite, now time.Time) int64 {
	var n int64
	for _, inv := range invites {
		if inv.ExpiresAt.After(now) {
			n++
		}
	}
	return n
}

func (w *AcceptWorkflow) checkJoin(ctx context.Context, userID uuid.UUID, o *OrgRef) error {
	if w.limits == nil {
		return nil
	}
	err := checkJoinLimits(ctx, w.limits, w.counter, userID, o.ID)
	if re, ok := errors.AsType[*limits.ReachedError](err); ok {
		re.Name = o.Name
		return re
	}
	if err != nil {
		return w.unexpected(ctx, "invite.Accept: limits", err, "org_id", o.ID)
	}
	return nil
}

func checkJoinLimits(ctx context.Context, l Limiter, c MemberCounter, userID, orgID uuid.UUID) error {
	user := limits.Subject{Kind: limits.SubjectUser, ID: userID}
	org := limits.Subject{Kind: limits.SubjectOrg, ID: orgID}
	if err := l.Lock(ctx, user, org); err != nil {
		return err
	}
	staff, err := c.IsStaff(ctx, userID)
	if err != nil {
		return err
	}
	if !staff {
		joined, err := c.CountOrgsJoined(ctx, userID)
		if err != nil {
			return err
		}
		if err := l.Check(ctx, limits.UserOrgsJoined, user, joined); err != nil {
			return err
		}
	}
	members, err := c.CountMembers(ctx, orgID)
	if err != nil {
		return err
	}
	return l.Check(ctx, limits.OrgMembers, org, members)
}

func tenantOrg(ctx context.Context) (uuid.UUID, error) {
	tc, err := tenant.From(ctx)
	return tc.OrgID, err
}
