package boot_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	apperrorv1 "altalune.id/opensheet/gen/go/apperror/v1"
	"altalune.id/opensheet/internal/apikey"
	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/authn"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/ratelimit"
	"altalune.id/opensheet/internal/platform/ratelimit/memory"
	"altalune.id/opensheet/internal/platform/tenant"
	"altalune.id/opensheet/internal/user"
)

const forgedJWT = "aaa.bbb.ccc"

const failedCredentialBudget = 30

func requireLimited(t *testing.T, rec *httptest.ResponseRecorder, code string) {
	t.Helper()
	require.Equal(t, http.StatusTooManyRequests, rec.Code, rec.Body.String())
	assert.NotEmpty(t, rec.Header().Get("Retry-After"))
	assert.Contains(t, rec.Body.String(), code)
}

// SECURITY: forged tokens from one IP stop before authentication once the budget runs out, so they never reach the issuer's introspection.
func TestControlPlane_BadTokensFromOneIPThrottled(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{})
	for i := range failedCredentialBudget {
		rec := f.connectRPC(t, forgedJWT, projectListProcedure, map[string]any{})
		require.Equal(t, http.StatusUnauthorized, rec.Code, "attempt %d: %s", i+1, rec.Body.String())
	}
	requireLimited(t, f.connectRPC(t, forgedJWT, projectListProcedure, map[string]any{}), `"code":"resource_exhausted"`)
}

func TestMCP_BadTokensFromOneIPThrottled(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	for i := range failedCredentialBudget {
		rec := f.call(t, forgedJWT, listToolsBody())
		require.Equal(t, http.StatusUnauthorized, rec.Code, "attempt %d: %s", i+1, rec.Body.String())
	}
	requireLimited(t, f.call(t, forgedJWT, listToolsBody()), apperror.CodeRateLimited)
}

// SECURITY: the data plane answers a bad key with the masked not-found, so the gate must count it even though the status is not 401.
func TestDataPlane_BadKeysFromOneIPThrottled(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{dataPlane: true})
	for i := range failedCredentialBudget {
		rec := f.dataGet(t, apikey.DefaultPrefix+"forged"+uuid.NewString()[:8])
		require.Equal(t, http.StatusNotFound, rec.Code, "attempt %d: %s", i+1, rec.Body.String())
	}
	rec := f.dataGet(t, apikey.DefaultPrefix+"forged")
	requireLimited(t, rec, `{"error":{"code":"`+apperror.CodeRateLimited+`"`)
}

func TestDataPlane_ValidKeyMissesSpendNoFailedCredentialBudget(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{dataPlane: true})
	for i := range failedCredentialBudget + 1 {
		rec := f.dataGet(t, f.readKey)
		require.Equal(t, http.StatusNotFound, rec.Code, "attempt %d: a key short of the scope is refused, not throttled: %s", i+1, rec.Body.String())
	}
}

func TestDataPlane_KeyOverRateGets429WithRetryAfter(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{dataPlane: true})
	owner := f.owner(t)
	orgs, err := f.srv.Orgs.List(t.Context(), owner.ID)
	require.NoError(t, err)
	projCtx := tenant.WithProject(bindAs(t, f.srv, tenant.Context{OrgID: orgs[0].ID, UserID: owner.ID}), uuid.MustParse(f.projectID))
	_, key, err := f.srv.APIKeys.Mint(projCtx, "busy", []string{authn.ScopeSpreadsheetsRead}, nil, soon())
	require.NoError(t, err)

	var last *httptest.ResponseRecorder
	for range 40 {
		last = f.dataGet(t, key)
		if last.Code == http.StatusTooManyRequests {
			break
		}
	}
	requireLimited(t, last, apperror.CodeRateLimited)
}

// SECURITY: one data-plane call spends the principal bucket once, though a bearer token runs both Authenticate and Authorize.
func TestDataPlane_OneCallSpendsThePrincipalBucketOnce(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{dataPlane: true})
	token := f.issuer.mint(t, controlAudience, []string{authn.ScopeSpreadsheetsRead})
	for i := range principalBurst {
		rec := f.dataGet(t, token)
		require.NotEqual(t, http.StatusTooManyRequests, rec.Code, "call %d of a %d burst", i+1, principalBurst)
	}
	requireLimited(t, f.dataGet(t, token), apperror.CodeRateLimited)
}

const principalBurst = 20

func overRate(t *testing.T, call func() *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	t.Helper()
	var last *httptest.ResponseRecorder
	for range 40 {
		last = call()
		if last.Code == http.StatusTooManyRequests {
			return last
		}
	}
	return last
}

// SECURITY: a key over its rate is refused with 429, never folded into a 401 that would also spend its IP's failed-credential budget.
func TestControlPlane_KeyOverRateGets429(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{})
	rec := overRate(t, func() *httptest.ResponseRecorder {
		return f.connectRPC(t, f.readKey, projectListProcedure, map[string]any{})
	})
	requireLimited(t, rec, `"code":"resource_exhausted"`)
}

func TestMCP_KeyOverRateGets429(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	rec := overRate(t, func() *httptest.ResponseRecorder { return f.call(t, f.readKey, listToolsBody()) })
	requireLimited(t, rec, apperror.CodeRateLimited)
}

func grpcWebCall(t *testing.T, f *mcpFixture, credential string) *httptest.ResponseRecorder {
	t.Helper()
	body := append([]byte{0, 0, 0, 0, 2}, '{', '}')
	req := httptest.NewRequest(http.MethodPost, projectListProcedure, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/grpc-web+json")
	req.Header.Set("Authorization", "Bearer "+credential)
	rec := httptest.NewRecorder()
	f.srv.Web.ServeHTTP(rec, req)
	return rec
}

// SECURITY: gRPC-Web answers a bad credential with HTTP 200 and grpc-status 16, so the gate must count authn's note, not the status.
func TestControlPlane_BadTokensOverGRPCWebThrottled(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{})
	for i := range failedCredentialBudget {
		rec := grpcWebCall(t, f, forgedJWT)
		require.Equal(t, http.StatusOK, rec.Code, "attempt %d", i+1)
		require.Contains(t, rec.Header().Get("Grpc-Status")+rec.Body.String(), "16", "attempt %d is unauthenticated", i+1)
	}
	rec := grpcWebCall(t, f, forgedJWT)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "8", rec.Header().Get("Grpc-Status"), "the refusal is ResourceExhausted in the caller's protocol")
}

// SECURITY: a key in X-API-Key is gated like one in Authorization.
func TestDataPlane_BadKeysInXAPIKeyThrottled(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{dataPlane: true})
	get := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, tabsURL+uuid.NewString()+"/tabs", nil)
		req.Header.Set("X-API-Key", apikey.DefaultPrefix+"forged")
		rec := httptest.NewRecorder()
		f.srv.Web.ServeHTTP(rec, req)
		return rec
	}
	for i := range failedCredentialBudget {
		require.Equal(t, http.StatusNotFound, get().Code, "attempt %d", i+1)
	}
	requireLimited(t, get(), apperror.CodeRateLimited)
}

// SECURITY: the failed-credential store is its own and fails open, so flooding it with spoofed IPs cannot refuse every caller.
func TestRateLimit_AuthFailureStoreIsSeparateAndFailsOpen(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{})
	var open, closed int
	for _, w := range f.srv.Supervisor.Workers() {
		if s, ok := w.(*memory.Store); ok {
			if s.FailsOpen() {
				open++
				continue
			}
			closed++
		}
	}
	assert.Equal(t, 1, open, "one fail-open store for failed credentials")
	assert.Equal(t, 1, closed, "one fail-closed store for the principal, org and Google budgets")
}

func (f *mcpFixture) mintReadKey(t *testing.T, owner *user.User) string {
	t.Helper()
	orgs, err := f.srv.Orgs.List(t.Context(), owner.ID)
	require.NoError(t, err)
	projCtx := tenant.WithProject(bindAs(t, f.srv, tenant.Context{OrgID: orgs[0].ID, UserID: owner.ID}), uuid.MustParse(f.projectID))
	_, key, err := f.srv.APIKeys.Mint(projCtx, "reader-"+uuid.NewString()[:6], []string{authn.ScopeSpreadsheetsRead}, nil, soon())
	require.NoError(t, err)
	return key
}

func requireForgedThrottled(t *testing.T, f *mcpFixture) {
	t.Helper()
	requireLimited(t, f.dataGet(t, apikey.DefaultPrefix+"forged"), apperror.CodeRateLimited)
}

// SECURITY: a suspended person's token keeps its gate token on every refusal, so retrying it runs out of IP budget before introspection.
func TestSuspendedTokenHolderSpendsIPBudget(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{dataPlane: true})
	owner := f.owner(t)
	controlToken := f.issuer.mint(t, controlAudience, []string{authn.ScopeSpreadsheetsRead})
	require.NoError(t, f.srv.Users.Suspend(staffPrincipalCtx(t, f), owner.ID))
	for i := range failedCredentialBudget / 2 {
		requireSuspended(t, f.dataGet(t, controlToken), "data plane attempt "+strconv.Itoa(i+1))
		requireSuspended(t, f.connectRPC(t, controlToken, projectListProcedure, map[string]any{}), "control plane attempt "+strconv.Itoa(i+1))
	}
	requireForgedThrottled(t, f)
}

// SECURITY: each 429 for a key over its rate keeps its gate token, so a holder hammering past the limit runs out of IP budget.
func TestDataPlane_KeyOverRateSpendsIPBudget(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{dataPlane: true})
	key := f.mintReadKey(t, f.owner(t))
	refused := 0
	for range 200 {
		if f.dataGet(t, key).Code == http.StatusTooManyRequests {
			refused++
		}
		if refused > failedCredentialBudget {
			break
		}
	}
	require.Greater(t, refused, failedCredentialBudget)
	requireForgedThrottled(t, f)
}

// SECURITY: a real key whose creator is suspended gets the masked answer but spends no IP budget, so one suspended tenant cannot throttle a shared egress IP.
func TestDataPlane_SuspendedCreatorKeySpendsNoIPBudget(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{dataPlane: true})
	owner := f.owner(t)
	key := f.mintReadKey(t, owner)
	require.NoError(t, f.srv.Users.Suspend(staffPrincipalCtx(t, f), owner.ID))
	for i := range failedCredentialBudget + 5 {
		rec := f.dataGet(t, key)
		require.Equal(t, http.StatusNotFound, rec.Code, "attempt %d: %s", i+1, rec.Body.String())
		require.JSONEq(t, missingSheetBody, rec.Body.String())
	}
	assert.Equal(t, http.StatusNotFound, f.dataGet(t, apikey.DefaultPrefix+"forged").Code, "the IP's budget is untouched")
}

func apiOrgRemaining(t *testing.T, f *mcpFixture, orgID uuid.UUID) int {
	t.Helper()
	rule := ratelimit.Rule{Name: "api-org", Rate: 300, Per: time.Minute, Burst: 60}
	for _, w := range f.srv.Supervisor.Workers() {
		if s, ok := w.(*memory.Store); ok && !s.FailsOpen() {
			res, err := s.Peek(t.Context(), ratelimit.Key(rule, "org:"+orgID.String()), rule)
			require.NoError(t, err)
			return res.Remaining
		}
	}
	t.Fatal("no principal store")
	return 0
}

// SECURITY: a person in several orgs has no active org at authentication, so the per-org bucket is charged once the org is bound.
func TestControlPlane_UntenantedTokenChargesBoundOrgs(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{enabled: true})
	owner := f.owner(t)
	other, err := f.srv.Users.Create(t.Context(), user.CreateRequest{Email: "second-owner@example.com", Name: "Second Owner", Source: user.SourceOIDC})
	require.NoError(t, err)
	second, err := f.srv.Orgs.Create(t.Context(), org.CreateRequest{Slug: "second-org", Name: "Second", OwnerID: other.ID})
	require.NoError(t, err)
	_, err = f.srv.Orgs.AddMember(tenant.WithOrg(t.Context(), second.ID), second.ID, owner.ID, org.RoleMember)
	require.NoError(t, err)
	orgs, err := f.srv.Orgs.List(t.Context(), owner.ID)
	require.NoError(t, err)
	require.Len(t, orgs, 2)
	token := f.issuer.mint(t, controlAudience, authn.AllScopes())

	rec := f.connectRPC(t, token, projectListProcedure, map[string]any{})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	for _, o := range orgs {
		assert.Less(t, apiOrgRemaining(t, f, o.ID), 60, "org %s is charged", o.Slug)
	}

	before := apiOrgRemaining(t, f, second.ID)
	mcpToken := f.issuer.mint(t, mcpAudience, authn.AllScopes())
	rec = f.call(t, mcpToken, callToolBody("project_list", map[string]any{}))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Less(t, apiOrgRemaining(t, f, second.ID), before, "the MCP surface charges the bound org too")
}

func connectDetailCode(t *testing.T, body []byte) string {
	t.Helper()
	var env struct {
		Details []struct {
			Type  string `json:"type"`
			Value string `json:"value"`
		} `json:"details"`
	}
	require.NoError(t, json.Unmarshal(body, &env), string(body))
	for _, d := range env.Details {
		if d.Type != "apperror.v1.ErrorDetail" {
			continue
		}
		raw, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(d.Value, "="))
		require.NoError(t, err)
		var det apperrorv1.ErrorDetail
		require.NoError(t, proto.Unmarshal(raw, &det))
		return det.GetCode()
	}
	return ""
}

// The control plane's per-IP refusal carries the same RTL001 detail as its per-principal one, so a client parses one shape.
func TestControlPlane_GateRefusalCarriesRTL001(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{})
	perPrincipal := overRate(t, func() *httptest.ResponseRecorder {
		return f.connectRPC(t, f.readKey, projectListProcedure, map[string]any{})
	})
	require.Equal(t, http.StatusTooManyRequests, perPrincipal.Code)
	assert.Equal(t, apperror.CodeRateLimited, connectDetailCode(t, perPrincipal.Body.Bytes()))

	f = newMCPFixture(t, mcpOpts{})
	for range failedCredentialBudget {
		f.connectRPC(t, forgedJWT, projectListProcedure, map[string]any{})
	}
	perIP := f.connectRPC(t, forgedJWT, projectListProcedure, map[string]any{})
	requireLimited(t, perIP, `"code":"resource_exhausted"`)
	assert.Equal(t, apperror.CodeRateLimited, connectDetailCode(t, perIP.Body.Bytes()))
}

// A self-hosted operator who turns rate limiting off gets no refusal from any rule.
func TestRateLimit_DisabledRefusesNothing(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{dataPlane: true, db: func(c *config.Config) { c.RateLimit.Enabled = false }})
	key := f.mintReadKey(t, f.owner(t))
	for i := range 3 * failedCredentialBudget {
		require.NotEqual(t, http.StatusTooManyRequests, f.dataGet(t, key).Code, "key call %d", i+1)
		require.Equal(t, http.StatusNotFound, f.dataGet(t, apikey.DefaultPrefix+"forged").Code, "forged call %d", i+1)
	}
}

func TestRateLimit_JanitorsHaveDistinctNames(t *testing.T) {
	f := newMCPFixture(t, mcpOpts{})
	names := map[string]bool{}
	for _, w := range f.srv.Supervisor.Workers() {
		if s, ok := w.(*memory.Store); ok {
			assert.False(t, names[s.Name()], "two stores share the worker name %q", s.Name())
			names[s.Name()] = true
		}
	}
	assert.Len(t, names, 2)
}
