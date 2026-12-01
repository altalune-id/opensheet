package org

import (
	"context"

	"github.com/google/uuid"
)

// Counter answers the membership counts, org names and staff check that limit checks read, straight from the store.
type Counter struct {
	store Store
	staff Staff
}

// NewCounter binds a Counter to the store; staff nil means nobody is staff.
func NewCounter(store Store, staff Staff) Counter {
	return Counter{store: store, staff: staff}
}

// CountMembers counts orgID's memberships.
func (c Counter) CountMembers(ctx context.Context, orgID uuid.UUID) (int64, error) {
	members, err := c.store.ListMembers(ctx, orgID)
	return int64(len(members)), err
}

// CountOrgsJoined counts the orgs userID belongs to, the system org aside.
func (c Counter) CountOrgsJoined(ctx context.Context, userID uuid.UUID) (int64, error) {
	orgs, err := c.store.List(ctx, userID)
	if err != nil {
		return 0, err
	}
	var n int64
	for _, o := range orgs {
		if !o.System {
			n++
		}
	}
	return n, nil
}

// StaffDirectory answers whether a person is platform staff: a built-in owner or admin of the system org, on a cloud deployment only.
type StaffDirectory struct {
	store Store
	cloud bool
}

// NewStaffDirectory reads staff from store; cloud false means nobody is staff.
func NewStaffDirectory(store Store, cloud bool) StaffDirectory {
	return StaffDirectory{store: store, cloud: cloud}
}

// IsStaff reports whether userID is platform staff. Computed per call, never stored.
func (d StaffDirectory) IsStaff(ctx context.Context, userID uuid.UUID) (bool, error) {
	if !d.cloud {
		return false, nil
	}
	return d.store.IsStaff(ctx, userID)
}

// IsStaff reports whether userID is platform staff, exempt from the per-user limits.
func (c Counter) IsStaff(ctx context.Context, userID uuid.UUID) (bool, error) {
	if c.staff == nil {
		return false, nil
	}
	return c.staff.IsStaff(ctx, userID)
}

// OrgName returns orgID's display name.
func (c Counter) OrgName(ctx context.Context, orgID uuid.UUID) (string, error) {
	o, err := c.store.ByID(ctx, orgID)
	if err != nil {
		return "", err
	}
	return o.Name, nil
}
