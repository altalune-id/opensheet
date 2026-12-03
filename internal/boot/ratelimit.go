package boot

import (
	"context"
	"net/http"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/controlplane/interceptor"
	"altalune.id/opensheet/internal/dataplane"
	"altalune.id/opensheet/internal/platform"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/ratelimit"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/web"
	webmw "altalune.id/opensheet/internal/web/middleware"
)

func principalRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "api-principal", Rate: 60, Per: time.Minute, Burst: 20}
}

func orgRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "api-org", Rate: 300, Per: time.Minute, Burst: 60}
}

func authFailRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "auth-fail-ip", Rate: 30, Per: time.Minute, Burst: 30}
}

func newThrottle(cfg *config.Config, k *platform.Kernel) *ratelimit.Throttle {
	if !cfg.RateLimit.Enabled {
		return ratelimit.NewThrottle(ratelimit.Disabled(), k.Log)
	}
	if k.RateLimit == nil {
		return nil
	}
	return ratelimit.NewThrottle(k.RateLimit, k.Log)
}

func throttledAuthn(next authn.Authenticator, throttle *ratelimit.Throttle) authn.Authenticator {
	return authn.Throttled{Next: next, Throttle: throttle, Principal: principalRule(), Org: orgRule()}
}

// SECURITY: forged credentials from one IP stop here before the issuer's introspection budget, which every tenant shares.
func credentialGate(cfg *config.Config, kernel *platform.Kernel, code string, body func(*ratelimit.LimitedError) any, refuse func(http.ResponseWriter, *http.Request, *ratelimit.LimitedError)) web.Middleware {
	if !cfg.RateLimit.Enabled || kernel.AuthFailures == nil {
		return func(next http.Handler) http.Handler { return next }
	}
	return webmw.CredentialGate{
		Limiter: kernel.AuthFailures,
		Rule:    authFailRule(),
		Header:  cfg.HTTP.ClientIPHeader,
		Hops:    cfg.HTTP.TrustedProxyHops,
		Code:    code,
		Body:    body,
		Refuse:  refuse,
		Log:     kernel.Log,
	}.Wrap
}

// SECURITY: a principal with no active org at authentication is charged in the org the control plane binds it to.
func orgCharge(cfg *config.Config, kernel *platform.Kernel) web.Middleware {
	spend := authn.Throttled{Throttle: newThrottle(cfg, kernel), Org: orgRule()}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(ratelimit.WithOrgCharge(r.Context(), spend.SpendOrg)))
		})
	}
}

// NOTE: the same Connect error and RTL001 detail a per-principal refusal carries, in the caller's protocol.
func controlLimited(w http.ResponseWriter, r *http.Request, le *ratelimit.LimitedError) {
	_ = connect.NewErrorWriter().Write(w, r, interceptor.Translate(r.Context(), le, nil))
}

func dataplaneLimitedBody(le *ratelimit.LimitedError) any {
	ae := le.ToAppError()
	return map[string]any{"error": map[string]string{"code": ae.Code(), "message": ae.Message()}}
}

func mcpLimitedBody(le *ratelimit.LimitedError) any {
	return map[string]string{"code": apperror.CodeRateLimited, "message": le.ToAppError().Message()}
}

type dataplaneThrottle struct {
	next  dataplane.Authorizer
	spend authn.Throttled
}

func (d dataplaneThrottle) after(ctx context.Context, orgID uuid.UUID, p session.Principal, err error) (context.Context, session.Principal, error) {
	if err != nil {
		return ctx, p, err
	}
	charged := p
	if charged.ActiveOrgID == uuid.Nil {
		charged.ActiveOrgID = orgID
	}
	if err := d.spend.Spend(ctx, charged); err != nil {
		return nil, session.Principal{}, err
	}
	return ctx, p, nil
}

// NOTE: Authenticate only pre-verifies a bearer JWT that Authorize re-reads, so it spends nothing; charging both would bill a token twice.
func (d dataplaneThrottle) Authenticate(ctx context.Context, raw string) (session.Principal, error) {
	return d.next.Authenticate(ctx, raw)
}

func (d dataplaneThrottle) Authorize(ctx context.Context, raw, scope string, orgID, projectID, resourceID uuid.UUID) (context.Context, session.Principal, error) {
	bctx, p, err := d.next.Authorize(ctx, raw, scope, orgID, projectID, resourceID)
	return d.after(bctx, orgID, p, err)
}

func (d dataplaneThrottle) AuthorizeProject(ctx context.Context, raw, scope string, orgID, projectID uuid.UUID) (context.Context, session.Principal, error) {
	bctx, p, err := d.next.AuthorizeProject(ctx, raw, scope, orgID, projectID)
	return d.after(bctx, orgID, p, err)
}

func throttledDataplane(next dataplane.Authorizer, throttle *ratelimit.Throttle) dataplane.Authorizer {
	return dataplaneThrottle{next: next, spend: authn.Throttled{Throttle: throttle, Principal: principalRule(), Org: orgRule()}}
}

func publicReadRule() ratelimit.Rule {
	return ratelimit.Rule{Name: "public-read-ip", Rate: 60, Per: time.Minute, Burst: 30}
}

func publicReadLimit(header string, hops int, throttle *ratelimit.Throttle) func(*http.Request) error {
	if throttle == nil {
		return nil
	}
	return func(r *http.Request) error {
		return throttle.Spend(r.Context(), publicReadRule(), ratelimit.IPSubject(web.ClientIP(r, header, hops)))
	}
}
