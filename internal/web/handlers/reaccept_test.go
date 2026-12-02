package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"

	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/web/handlers"
)

func gateCode(t *testing.T, required bool, termsUpdated, accepted time.Time) (int, string) {
	t.Helper()
	gate := handlers.WelcomeGate("", required, termsUpdated)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	r := httptest.NewRequest(http.MethodGet, "/orgs/acme", nil)
	r = r.WithContext(session.PrincipalInto(r.Context(), session.Principal{UserID: uuid.New(), Name: "Ada", TermsAcceptedAt: accepted}))
	rec := httptest.NewRecorder()
	gate.ServeHTTP(rec, r)
	return rec.Code, rec.Header().Get("Location")
}

func TestReaccept_OlderAcceptanceAsksAgain(t *testing.T) {
	updated := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	code, loc := gateCode(t, true, updated, updated.Add(-24*time.Hour))
	assert.Equal(t, http.StatusSeeOther, code)
	assert.Equal(t, "/welcome?return_to=/orgs/acme", loc)
}

func TestReaccept_NewerAcceptancePasses(t *testing.T) {
	updated := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	code, _ := gateCode(t, true, updated, updated.Add(time.Hour))
	assert.Equal(t, http.StatusOK, code)
	code, _ = gateCode(t, false, updated, updated.Add(-24*time.Hour))
	assert.Equal(t, http.StatusOK, code, "acceptance not required: nothing to ask")
	code, _ = gateCode(t, true, time.Time{}, updated.Add(-24*time.Hour))
	assert.Equal(t, http.StatusOK, code, "a zero terms date gates first acceptance only")
	code, _ = gateCode(t, true, time.Time{}, time.Time{})
	assert.Equal(t, http.StatusSeeOther, code, "first acceptance is still asked")
}

// SECURITY: staff on a visit are never sent to /welcome, which would loop a read-only visit through a write.
func TestReaccept_SupportVisitSkipsTheGate(t *testing.T) {
	updated := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	gate := handlers.WelcomeGate("", true, updated)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	r := httptest.NewRequest(http.MethodGet, "/orgs/acme", nil)
	r = r.WithContext(session.PrincipalInto(r.Context(), session.Principal{UserID: uuid.New(), Name: "Staff", TermsAcceptedAt: updated.Add(-time.Hour),
		Support: &session.Support{OrgID: uuid.New(), Until: time.Now().Add(time.Hour)}}))
	rec := httptest.NewRecorder()
	gate.ServeHTTP(rec, r)
	assert.Equal(t, http.StatusOK, rec.Code)
}
