package handlers_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/web/handlers"
)

func TestWelcomeGate_LocaleAndThemePass(t *testing.T) {
	t.Parallel()
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	gate := handlers.WelcomeGate("", true, time.Time{})(next)
	p := session.Principal{UserID: uuid.New(), Name: "Named"}
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/locale", http.StatusTeapot},
		{"/theme", http.StatusTeapot},
		{"/locale/x", http.StatusSeeOther},
		{"/themes", http.StatusSeeOther},
		{"/orgs", http.StatusSeeOther},
	} {
		r := httptest.NewRequest(http.MethodPost, tc.path, nil)
		r = r.WithContext(session.PrincipalInto(r.Context(), p))
		rec := httptest.NewRecorder()
		gate.ServeHTTP(rec, r)
		if rec.Code != tc.want {
			t.Errorf("POST %s before acceptance = %d, want %d", tc.path, rec.Code, tc.want)
		}
	}
}
