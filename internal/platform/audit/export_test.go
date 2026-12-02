package audit

import "time"

func SetClock(r *Recorder, now func() time.Time) { r.now = now }
