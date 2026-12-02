package sheet

import (
	"context"

	"altalune.id/opensheet/internal/platform/authz"
)

// SECURITY: during a support visit a sheet shows no tab name, slug or header columns, which are Google user data; a slug often comes from the tab name.
func redacted(ctx context.Context, shs ...*Sheet) []*Sheet {
	if !authz.SupportVisit(ctx) {
		return shs
	}
	out := make([]*Sheet, 0, len(shs))
	for _, sh := range shs {
		cp := *sh
		cp.Tab, cp.Slug, cp.HeaderColumns = "", "", nil
		out = append(out, &cp)
	}
	return out
}
