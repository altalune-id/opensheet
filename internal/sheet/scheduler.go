package sheet

import (
	"context"
	"log/slog"
	"time"

	"altalune.id/opensheet/scheduler"
)

const (
	sweepEvery   = time.Hour
	sweepJitter  = 5 * time.Minute
	sweepTimeout = 2 * time.Minute
)

// SnapshotGrace is how long past expiry a snapshot stays for the stale-on-outage fallback before the sweep deletes it.
const SnapshotGrace = 24 * time.Hour

// NOTE: renaming these changes the leader lock key and breaks scheduler.jobs config overrides.
const (
	sweepJobName         = "sheet-write-attempt-sweep"
	snapshotSweepJobName = "sheet-snapshot-sweep"
)

// Scheduler adapts *Service to scheduler.Provider.
type Scheduler struct {
	svc *Service
	log *slog.Logger
}

// NewScheduler binds svc to the expired write-attempt and snapshot sweep jobs.
func NewScheduler(svc *Service, log *slog.Logger) *Scheduler {
	return &Scheduler{svc: svc, log: log.With("module", "sheet")}
}

// SchedulerJobs implements scheduler.Provider.
func (a *Scheduler) SchedulerJobs() []scheduler.Job {
	return []scheduler.Job{{
		Name:      sweepJobName,
		Scope:     scheduler.ScopeTenant,
		Schedule:  scheduler.MustEveryInterval(sweepEvery, sweepJitter),
		Timeout:   sweepTimeout,
		Singleton: true,
		Run: func(ctx context.Context) error {
			n, err := a.svc.SweepWriteAttempts(ctx)
			if err != nil {
				return err
			}
			if n > 0 {
				a.log.LogAttrs(ctx, slog.LevelInfo, "sheet.write_attempt_sweep", slog.Int("deleted", n))
			}
			return nil
		},
	}, {
		Name:      snapshotSweepJobName,
		Scope:     scheduler.ScopeTenant,
		Schedule:  scheduler.MustEveryInterval(sweepEvery, sweepJitter),
		Timeout:   sweepTimeout,
		Singleton: true,
		Run: func(ctx context.Context) error {
			n, err := a.svc.SweepSnapshots(ctx)
			if err != nil {
				return err
			}
			if n > 0 {
				a.log.LogAttrs(ctx, slog.LevelInfo, "sheet.snapshot_sweep", slog.Int64("deleted", n))
			}
			return nil
		},
	}}
}
