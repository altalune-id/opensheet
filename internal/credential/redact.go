package credential

import (
	"context"

	"altalune.id/opensheet/internal/platform/authz"
)

// SECURITY: during a support visit a credential shows its id, kind and status only; the name defaults to the Google account email.
func redacted(ctx context.Context, cs ...*Credential) []*Credential {
	if !authz.SupportVisit(ctx) {
		return cs
	}
	out := make([]*Credential, 0, len(cs))
	for _, c := range cs {
		cp := *c
		cp.Name, cp.GoogleAccountEmail = "", ""
		out = append(out, &cp)
	}
	return out
}
