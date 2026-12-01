package audit

import (
	"context"

	"altalune.id/opensheet/internal/platform/db"
	"altalune.id/opensheet/internal/platform/tenant"
)

// Recording is the unit of work and recorder a service audits its writes with; the zero value runs writes unaudited.
type Recording struct {
	UoW tenant.UnitOfWork
	Rec *Recorder
}

// Do runs write and records the event it returns in one unit of work, joining the caller's when one is open; a write that fails records nothing.
func (r Recording) Do(ctx context.Context, write func(ctx context.Context) (Event, error)) error {
	if r.Rec == nil {
		_, err := write(ctx)
		return err
	}
	run := func(ctx context.Context) error {
		e, err := write(ctx)
		if err != nil {
			return err
		}
		return r.Rec.Record(ctx, e)
	}
	if _, ok := db.CurrentTx(ctx); ok {
		return run(ctx)
	}
	return r.UoW(ctx, run)
}
