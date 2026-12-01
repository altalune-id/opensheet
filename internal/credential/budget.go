package credential

import (
	"context"
	"time"

	"altalune.id/opensheet/internal/platform/ratelimit"
)

// GoogleRule is one credential's Google budget, held under Google's 60 requests per minute per user.
func GoogleRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "google-credential", Rate: 30, Per: time.Minute, Burst: 10}
}

// GoogleOrgRule is one org's Google budget across all its credentials.
func GoogleOrgRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "google-org", Rate: 30, Per: time.Minute, Burst: 10}
}

// GoogleProjectRule is the budget every connected Google account shares, held under the deployment OAuth client's 300 requests per minute per project.
func GoogleProjectRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "google-project", Rate: 240, Per: time.Minute, Burst: 60}
}

// WithGoogleBudget spends the credential and org Google budgets on every TokenSourceFor, the one door to Google, and the project budget for a connected Google account.
func WithGoogleBudget(t *ratelimit.Throttle) ServiceOption {
	return func(s *Service) { s.google = t }
}

func (s *Service) spendGoogle(ctx context.Context, c *Credential) error {
	if err := s.google.Spend(ctx, GoogleRule(), "credential:"+c.ID.String()); err != nil {
		return err
	}
	if err := s.google.Spend(ctx, GoogleOrgRule(), "org:"+c.OrgID.String()); err != nil {
		return err
	}
	if c.Kind != KindGoogleOAuth {
		return nil
	}
	return s.google.Spend(ctx, GoogleProjectRule(), "all")
}
