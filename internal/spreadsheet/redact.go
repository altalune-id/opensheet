package spreadsheet

import (
	"context"

	"altalune.id/opensheet/internal/platform/authz"
)

// SECURITY: during a support visit a spreadsheet shows no title, which is Google user data.
func redacted(ctx context.Context, sps ...*Spreadsheet) []*Spreadsheet {
	if !authz.SupportVisit(ctx) {
		return sps
	}
	out := make([]*Spreadsheet, 0, len(sps))
	for _, sp := range sps {
		cp := *sp
		cp.Title = ""
		out = append(out, &cp)
	}
	return out
}
