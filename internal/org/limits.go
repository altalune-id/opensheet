package org

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/limits"
)

// Limiter locks a subject's row and refuses a create past its limit.
type Limiter interface {
	Lock(ctx context.Context, subs ...limits.Subject) error
	Check(ctx context.Context, key limits.Key, sub limits.Subject, used int64) error
}

// Staff reports whether a person is platform staff.
type Staff interface {
	IsStaff(ctx context.Context, userID uuid.UUID) (bool, error)
}

// WithLimits holds Create to the creator's org-creation and org-membership limits.
func WithLimits(l Limiter) Option {
	return func(s *Service) { s.limits = l }
}

// WithStaff exempts staff from the creator limits; without it nobody is exempt.
func WithStaff(st Staff) Option {
	return func(s *Service) { s.staff = st }
}

// IsStaff reports whether userID is platform staff; without WithStaff nobody is.
func (s *Service) IsStaff(ctx context.Context, userID uuid.UUID) (bool, error) {
	if s.staff == nil || userID == uuid.Nil {
		return false, nil
	}
	return s.staff.IsStaff(ctx, userID)
}

// Counter returns the counts the membership limits read, with this service's staff check.
func (s *Service) Counter() Counter { return NewCounter(s.store, s.staff) }

// CreateAllowed returns the *limits.ReachedError Create would refuse userID with, read without a lock, so the console can hide or disable "New organization" with its reason.
func (s *Service) CreateAllowed(ctx context.Context, userID uuid.UUID) error {
	if s.limits == nil {
		return nil
	}
	c, err := s.creatorCounts(ctx, userID)
	if err != nil || c.staff {
		return err
	}
	sub := limits.Subject{Kind: limits.SubjectUser, ID: userID}
	if err := s.limits.Check(ctx, limits.UserOrgsCreated, sub, c.created); err != nil {
		return err
	}
	return s.limits.Check(ctx, limits.UserOrgsJoined, sub, c.joined)
}

func (s *Service) checkCreatorLimits(ctx context.Context, userID uuid.UUID, name string) error {
	if s.limits == nil {
		return nil
	}
	sub := limits.Subject{Kind: limits.SubjectUser, ID: userID}
	if err := s.limits.Lock(ctx, sub); err != nil {
		return s.unexpected(ctx, "org.Create: limit lock", err, "user_id", userID.String())
	}
	c, err := s.creatorCounts(ctx, userID)
	if err != nil || c.staff {
		return err
	}
	if err := s.limits.Check(ctx, limits.UserOrgsCreated, sub, c.created); err != nil {
		return err
	}
	err = s.limits.Check(ctx, limits.UserOrgsJoined, sub, c.joined)
	if re, ok := errors.AsType[*limits.ReachedError](err); ok {
		re.Name = name
	}
	return err
}

type creatorCounts struct {
	staff           bool
	created, joined int64
}

func (s *Service) creatorCounts(ctx context.Context, userID uuid.UUID) (creatorCounts, error) {
	c := s.Counter()
	staff, err := c.IsStaff(ctx, userID)
	if err != nil {
		return creatorCounts{}, s.unexpected(ctx, "org.Create: staff check", err, "user_id", userID.String())
	}
	if staff {
		return creatorCounts{staff: true}, nil
	}
	created, err := s.store.CountCreatedBy(ctx, userID)
	if err != nil {
		return creatorCounts{}, s.unexpected(ctx, "org.Create: count created", err, "user_id", userID.String())
	}
	joined, err := c.CountOrgsJoined(ctx, userID)
	if err != nil {
		return creatorCounts{}, s.unexpected(ctx, "org.Create: count joined", err, "user_id", userID.String())
	}
	return creatorCounts{created: created, joined: joined}, nil
}
