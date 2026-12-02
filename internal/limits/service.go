package limits

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/platform/audit"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/db"
)

// Service resolves and enforces limits.
type Service struct {
	store     Store
	mode      config.Mode
	contact   string
	audit     audit.Recording
	systemOrg func(context.Context) (uuid.UUID, error)
}

// Option configures a Service.
type Option func(*Service)

// WithContact names the address a cloud refusal tells the user to write to.
func WithContact(email string) Option {
	return func(s *Service) { s.contact = email }
}

// NewService binds the service to its store and deployment mode.
func NewService(store Store, mode config.Mode, opts ...Option) *Service {
	s := &Service{store: store, mode: mode}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Lock takes a row lock on each subject, user then org then project, so two concurrent creates serialize. It needs a unit of work on ctx.
func (s *Service) Lock(ctx context.Context, subs ...Subject) error {
	if _, ok := db.CurrentTx(ctx); !ok {
		return &NoUnitOfWorkError{}
	}
	sorted := slices.Clone(subs)
	slices.SortStableFunc(sorted, func(a, b Subject) int { return subjectRank(a.Kind) - subjectRank(b.Kind) })
	if err := s.store.Lock(ctx, sorted); err != nil {
		return fmt.Errorf("limits: lock: %w", err)
	}
	return nil
}

func subjectRank(k SubjectKind) int {
	switch k {
	case SubjectUser:
		return 0
	case SubjectOrg:
		return 1
	default:
		return 2
	}
}

// Check returns a *ReachedError when used is at or past the effective limit for (key, sub).
func (s *Service) Check(ctx context.Context, key Key, sub Subject, used int64) error {
	def, ok := Lookup(key)
	if !ok {
		return &UnknownKeyError{Key: key}
	}
	limit, err := s.effective(ctx, def, sub)
	if err != nil {
		return err
	}
	if limit == Unlimited || used < limit {
		return nil
	}
	re := &ReachedError{Key: key, Max: limit, Reason: ReasonLimit, Hidden: def.Hidden, mode: s.mode, contact: s.contact}
	if sub.Kind == SubjectOrg {
		if re.Name, err = s.store.OrgName(ctx, sub.ID); err != nil {
			return fmt.Errorf("limits: org name: %w", err)
		}
	}
	return re
}

// Effective returns the limit for (key, sub): the override, else the plan row, else the mode's default.
func (s *Service) Effective(ctx context.Context, key Key, sub Subject) (int64, error) {
	def, ok := Lookup(key)
	if !ok {
		return 0, &UnknownKeyError{Key: key}
	}
	return s.effective(ctx, def, sub)
}

func (s *Service) effective(ctx context.Context, def Def, sub Subject) (int64, error) {
	v, ok, err := s.store.Resolve(ctx, def.Key, sub)
	if err != nil {
		return 0, fmt.Errorf("limits: resolve %s: %w", def.Key, err)
	}
	if ok {
		return v, nil
	}
	if s.mode == config.ModeCloud {
		return def.Cloud, nil
	}
	return def.SelfHosted, nil
}

// Validate refuses a key the catalogue does not name, or a subject kind the key does not count against; kind "" means a plan row.
func Validate(key Key, kind SubjectKind) error {
	def, ok := Lookup(key)
	if !ok {
		return &UnknownKeyError{Key: key}
	}
	if kind != "" && kind != def.Subject {
		return &SubjectMismatchError{Key: key, Want: def.Subject, Got: kind}
	}
	return nil
}

// SetPlan sets key's value for every subject on plan; Unlimited stores no ceiling.
func (s *Service) SetPlan(ctx context.Context, plan string, key Key, value int64, by uuid.UUID) error {
	if err := Validate(key, ""); err != nil {
		return err
	}
	e := audit.Event{Action: "limit.plan_set", TargetKind: "plan", TargetID: plan, Detail: map[string]string{"plan": plan, "key": string(key), "value": valueLabel(value)}}
	return s.audited(ctx, e, func(ctx context.Context) error { return s.store.SetPlan(ctx, plan, key, value, by) })
}

// ClearPlan removes plan's row for key, reverting to the mode default.
func (s *Service) ClearPlan(ctx context.Context, plan string, key Key) error {
	if err := Validate(key, ""); err != nil {
		return err
	}
	e := audit.Event{Action: "limit.plan_cleared", TargetKind: "plan", TargetID: plan, Detail: map[string]string{"plan": plan, "key": string(key)}}
	return s.audited(ctx, e, func(ctx context.Context) error { return s.store.ClearPlan(ctx, plan, key) })
}

// SetOverride sets key's value for one subject, ahead of its plan.
func (s *Service) SetOverride(ctx context.Context, sub Subject, key Key, value int64, by uuid.UUID) error {
	if err := Validate(key, sub.Kind); err != nil {
		return err
	}
	e := audit.Event{Action: "limit.override_set", TargetKind: string(sub.Kind), TargetID: sub.ID.String(), Detail: map[string]string{"subject_kind": string(sub.Kind), "subject_id": sub.ID.String(), "key": string(key), "value": valueLabel(value)}}
	return s.audited(ctx, e, func(ctx context.Context) error { return s.store.SetOverride(ctx, sub, key, value, by) })
}

// DeleteOverride removes sub's override for key.
func (s *Service) DeleteOverride(ctx context.Context, sub Subject, key Key) error {
	if err := Validate(key, sub.Kind); err != nil {
		return err
	}
	e := audit.Event{Action: "limit.override_deleted", TargetKind: string(sub.Kind), TargetID: sub.ID.String(), Detail: map[string]string{"subject_kind": string(sub.Kind), "subject_id": sub.ID.String(), "key": string(key)}}
	return s.audited(ctx, e, func(ctx context.Context) error { return s.store.DeleteOverride(ctx, sub, key) })
}

// ListPlan returns plan's rows.
func (s *Service) ListPlan(ctx context.Context, plan string) ([]PlanEntry, error) {
	return s.store.ListPlan(ctx, plan)
}

// ListOverrides returns every override.
func (s *Service) ListOverrides(ctx context.Context) ([]Override, error) {
	return s.store.ListOverrides(ctx)
}

// Checker locks subjects and refuses a create past a limit; *Service is one.
type Checker interface {
	Lock(ctx context.Context, subs ...Subject) error
	Check(ctx context.Context, key Key, sub Subject, used int64) error
}

// Guard locks sub, counts what key measures with count and refuses adding n more rows past the limit; a nil l allows everything. It needs a unit of work on ctx.
func Guard(ctx context.Context, l Checker, key Key, sub Subject, n int64, count func(context.Context) (int64, error)) error {
	if l == nil {
		return nil
	}
	if err := l.Lock(ctx, sub); err != nil {
		return err
	}
	used, err := count(ctx)
	if err != nil {
		return err
	}
	return l.Check(ctx, key, sub, used+n-1)
}
