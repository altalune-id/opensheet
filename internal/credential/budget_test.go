package credential_test

import (
	"context"
	"encoding/hex"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"altalune.id/opensheet/gworkspace/gsheet"
	"altalune.id/opensheet/internal/credential"
	"altalune.id/opensheet/internal/platform/ratelimit"
	"altalune.id/opensheet/internal/platform/ratelimit/memory"
	"altalune.id/opensheet/internal/platform/sealer"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/testutil/fakes"
)

// SECURITY: every Google call starts at TokenSourceFor, so one credential's budget is shared by every key, person and page that uses it.
func TestGoogleBudget_CredentialSharedAcrossKeys(t *testing.T) {
	throttle := ratelimit.NewThrottle(memory.New(0), nil)
	svc, _ := newSvc(t, fakes.NewCredential(), testSealer(t), credential.WithGoogleBudget(throttle))
	ctx, _ := tenantCtx(t)
	busy := upload(ctx, t, svc, "busy")
	quietCtx, _ := tenantCtx(t)
	quiet := upload(quietCtx, t, svc, "quiet")
	burst := credential.GoogleRule().Burst

	for i := range burst {
		key := session.PrincipalInto(ctx, session.Principal{KeyID: uuid.New()})
		if _, err := svc.TokenSourceFor(key, busy.ID, gsheet.ScopeReadOnly); err != nil {
			t.Fatalf("call %d within the burst: %v", i+1, err)
		}
	}
	_, err := svc.TokenSourceFor(session.PrincipalInto(ctx, session.Principal{KeyID: uuid.New()}), busy.ID, gsheet.ScopeReadOnly)
	le, ok := ratelimit.AsLimitedError(err)
	if !ok {
		t.Fatalf("a fresh key on the busy credential: err = %v, want *LimitedError", err)
	}
	if le.RetryAfter <= 0 || le.RetryAfter > time.Minute {
		t.Errorf("RetryAfter = %s", le.RetryAfter)
	}
	if _, err := svc.TokenSourceFor(quietCtx, quiet.ID, gsheet.ScopeReadOnly); err != nil {
		t.Fatalf("another credential has its own budget: %v", err)
	}
}

func TestGoogleBudget_UnknownCredentialSpendsNothing(t *testing.T) {
	throttle := ratelimit.NewThrottle(memory.New(0), nil)
	svc, _ := newSvc(t, fakes.NewCredential(), testSealer(t), credential.WithGoogleBudget(throttle))
	ctx, _ := tenantCtx(t)
	for range credential.GoogleRule().Burst + 1 {
		if _, err := svc.TokenSourceFor(ctx, uuid.New(), gsheet.ScopeReadOnly); !credential.IsNotFoundError(err) {
			t.Fatalf("err = %v, want NotFoundError", err)
		}
	}
}

func drain(ctx context.Context, t *testing.T, svc *credential.Service, id uuid.UUID, n int) {
	t.Helper()
	for i := range n {
		if _, err := svc.TokenSourceFor(ctx, id, gsheet.ScopeReadOnly); err != nil {
			t.Fatalf("call %d: %v", i+1, err)
		}
	}
}

// SECURITY: one org's credentials share one Google budget, so a tenant cannot add credentials to take the whole project quota.
func TestGoogleBudget_OrgSharedAcrossCredentials(t *testing.T) {
	throttle := ratelimit.NewThrottle(memory.New(0), nil)
	svc, _ := newSvc(t, fakes.NewCredential(), testSealer(t), credential.WithGoogleBudget(throttle))
	ctx, _ := tenantCtx(t)
	perCred := credential.GoogleRule().Burst
	for i := range credential.GoogleOrgRule().Burst / perCred {
		drain(ctx, t, svc, upload(ctx, t, svc, "c"+strconv.Itoa(i)).ID, perCred)
	}
	_, err := svc.TokenSourceFor(ctx, upload(ctx, t, svc, "fresh").ID, gsheet.ScopeReadOnly)
	le, ok := ratelimit.AsLimitedError(err)
	if !ok || le.Rule != credential.GoogleOrgRule().Name {
		t.Fatalf("a fresh credential in the busy org: err = %v, want the org rule", err)
	}
	other, _ := tenantCtx(t)
	if _, err := svc.TokenSourceFor(other, upload(other, t, svc, "other").ID, gsheet.ScopeReadOnly); err != nil {
		t.Fatalf("another org has its own budget: %v", err)
	}
}

func connectOAuth(ctx context.Context, t *testing.T, store *fakes.Credential, sl sealer.Sealer) *credential.Credential {
	t.Helper()
	tc, err := tenant.From(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return seedOAuth(t, store, sl, tc, testRefreshToken)
}

// SECURITY: connected Google accounts share the deployment's OAuth client and its per-project quota, so many busy tenants slow down instead of tripping it.
func TestGoogleBudget_ProjectSharedAcrossOrgs(t *testing.T) {
	throttle := ratelimit.NewThrottle(memory.New(0), nil)
	store, sl := fakes.NewCredential(), testSealer(t)
	svc, _ := newSvc(t, store, sl, credential.WithGoogleBudget(throttle), credential.WithGoogleOAuth(oauthConfig("http://127.0.0.1:1/token")))
	perCred := credential.GoogleRule().Burst
	perOrg := credential.GoogleOrgRule().Burst
	for range credential.GoogleProjectRule().Burst / perOrg {
		ctx, _ := tenantCtx(t)
		for range perOrg / perCred {
			drain(ctx, t, svc, connectOAuth(ctx, t, store, sl).ID, perCred)
		}
	}
	ctx, _ := tenantCtx(t)
	_, err := svc.TokenSourceFor(ctx, connectOAuth(ctx, t, store, sl).ID, gsheet.ScopeReadOnly)
	le, ok := ratelimit.AsLimitedError(err)
	if !ok || le.Rule != credential.GoogleProjectRule().Name {
		t.Fatalf("a fresh org once the project budget is gone: err = %v, want the project rule", err)
	}
	if _, err := svc.TokenSourceFor(ctx, upload(ctx, t, svc, "sa").ID, gsheet.ScopeReadOnly); err != nil {
		t.Fatalf("a service account bills its own GCP project, not the shared budget: %v", err)
	}
}

func TestGoogleBudget_ServiceAccountsSpendNoProjectBudget(t *testing.T) {
	throttle := ratelimit.NewThrottle(memory.New(0), nil)
	svc, _ := newSvc(t, fakes.NewCredential(), testSealer(t), credential.WithGoogleBudget(throttle))
	perCred := credential.GoogleRule().Burst
	perOrg := credential.GoogleOrgRule().Burst
	for range credential.GoogleProjectRule().Burst/perOrg + 1 {
		ctx, _ := tenantCtx(t)
		for i := range perOrg / perCred {
			drain(ctx, t, svc, upload(ctx, t, svc, "c"+strconv.Itoa(i)).ID, perCred)
		}
	}
}

func TestGoogleBudget_RulesNestUnderGoogleQuota(t *testing.T) {
	cred, org, project := credential.GoogleRule(), credential.GoogleOrgRule(), credential.GoogleProjectRule()
	if cred.Rate > org.Rate || org.Rate >= project.Rate || project.Rate >= 300 {
		t.Fatalf("rates %d <= %d < %d < 300 per minute", cred.Rate, org.Rate, project.Rate)
	}
	if org.Burst%cred.Burst != 0 || project.Burst%org.Burst != 0 {
		t.Fatalf("bursts must nest: %d, %d, %d", cred.Burst, org.Burst, project.Burst)
	}
	if org.Rate != 30 || org.Burst != 10 || project.Rate != 240 {
		t.Fatalf("org %d/min burst %d, project %d/min", org.Rate, org.Burst, project.Rate)
	}
}

// SECURITY: a credential that cannot be unsealed fails before the Google budget, so a broken one spends nothing.
func TestGoogleBudget_UnsealFailureSpendsNothing(t *testing.T) {
	throttle := ratelimit.NewThrottle(memory.New(0), nil)
	store := fakes.NewCredential()
	good, _ := newSvc(t, store, testSealer(t), credential.WithGoogleBudget(throttle))
	ctx, _ := tenantCtx(t)
	c := upload(ctx, t, good, "sealed")
	key, err := hex.DecodeString(strings.Repeat("cd", sealer.KeyLen))
	if err != nil {
		t.Fatal(err)
	}
	other, err := sealer.New(key)
	if err != nil {
		t.Fatal(err)
	}
	wrong, _ := newSvc(t, store, other, credential.WithGoogleBudget(throttle))
	for range credential.GoogleRule().Burst + 1 {
		if _, err := wrong.TokenSourceFor(ctx, c.ID, gsheet.ScopeReadOnly); err == nil || ratelimit.IsLimitedError(err) {
			t.Fatalf("err = %v, want an unseal failure", err)
		}
	}
	if _, err := good.TokenSourceFor(ctx, c.ID, gsheet.ScopeReadOnly); err != nil {
		t.Fatalf("the budget is untouched: %v", err)
	}
}
