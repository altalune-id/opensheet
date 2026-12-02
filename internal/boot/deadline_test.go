package boot

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"altalune.id/opensheet/internal/apperror"
	"altalune.id/opensheet/internal/platform"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/ratelimit/memory"
	"altalune.id/opensheet/internal/web"
)

func TestRequestBudget_LongOnlyWhereGoogleIsCalledInTheRequest(t *testing.T) {
	project := "/base/api/v1/orgs/acme/projects/p1"
	cases := []struct {
		name   string
		budget func(*http.Request) time.Duration
		method string
		path   string
		want   time.Duration
	}{
		{"data rows", dataBudget, http.MethodGet, project + "/sheets/prices", longRequestDeadline},
		{"data row", dataBudget, http.MethodGet, project + "/sheets/prices/rows/42", longRequestDeadline},
		{"data append", dataBudget, http.MethodPost, project + "/sheets/prices", longRequestDeadline},
		{"data create", dataBudget, http.MethodPost, project + "/sheets/prices/rows", longRequestDeadline},
		{"data batch", dataBudget, http.MethodPost, project + "/sheets/prices/rows/batch", longRequestDeadline},
		{"data replace", dataBudget, http.MethodPut, project + "/sheets/prices/rows/42", longRequestDeadline},
		{"data patch", dataBudget, http.MethodPatch, project + "/sheets/prices/rows/42", longRequestDeadline},
		{"data delete", dataBudget, http.MethodDelete, project + "/sheets/prices/rows/42", longRequestDeadline},
		{"data tabs", dataBudget, http.MethodGet, project + "/spreadsheets/s1/tabs", longRequestDeadline},
		{"data add tab", dataBudget, http.MethodPost, project + "/spreadsheets/s1/tabs", longRequestDeadline},
		{"data sheet named cache", dataBudget, http.MethodGet, project + "/sheets/cache", longRequestDeadline},
		{"data capabilities", dataBudget, http.MethodGet, project + "/sheets/prices/capabilities", requestDeadline},
		{"data purge", dataBudget, http.MethodDelete, project + "/sheets/prices/cache", requestDeadline},
		{"data unknown", dataBudget, http.MethodGet, project + "/posts", requestDeadline},
		{"control sheet list", controlBudget, http.MethodPost, "/base/api/sheet.v1.SheetService/List", requestDeadline},
		{"control spreadsheet update", controlBudget, http.MethodPost, "/base/api/spreadsheet.v1.SpreadsheetService/Update", requestDeadline},
		{"control spreadsheet create", controlBudget, http.MethodPost, "/base/api/spreadsheet.v1.SpreadsheetService/Create", longRequestDeadline},
		{"control list tabs", controlBudget, http.MethodPost, "/base/api/spreadsheet.v1.SpreadsheetService/ListTabs", longRequestDeadline},
		{"control provision", controlBudget, http.MethodPost, "/base/api/spreadsheet.v1.SpreadsheetService/Provision", longRequestDeadline},
		{"control sheet create", controlBudget, http.MethodPost, "/base/api/sheet.v1.SheetService/Create", longRequestDeadline},
		{"mcp", mcpBudget, http.MethodPost, "/base/mcp", longRequestDeadline},
	}
	for _, c := range cases {
		if got := c.budget(httptest.NewRequestWithContext(context.Background(), c.method, c.path, nil)); got != c.want {
			t.Errorf("%s: budget = %s, want %s", c.name, got, c.want)
		}
	}
}

// SECURITY: every machine surface bounds its requests, so a saturated pool cannot hold them until the client gives up.
func TestSurfaceChains_MachineSurfacesCarryADeadline(t *testing.T) {
	cfg := &config.Config{}
	kernel := &platform.Kernel{Log: slog.Default()}
	reporter := apperror.NewReporter(slog.Default(), false)
	bundle, loc, err := buildI18nBundle(cfg)
	if err != nil {
		t.Fatal(err)
	}
	chains := surfaceChains(cfg, kernel, slog.Default(), reporter, nil, bundle, loc, nil, nil, http.NewCrossOriginProtection())
	for name, chain := range map[string][]web.Middleware{"control": chains.Control, "data": chains.Data, "mcp": chains.MCP} {
		h := http.Handler(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			if _, ok := r.Context().Deadline(); !ok {
				t.Errorf("%s: the request context has no deadline", name)
			}
		}))
		for _, mw := range chain {
			h = mw(h)
		}
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/x", nil))
	}
}

func TestSurfaceChains_AValidRequestCutByTheDeadlineSpendsNoFailureBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := &config.Config{}
		cfg.RateLimit.Enabled = true
		frozen := time.Now()
		kernel := &platform.Kernel{Log: slog.New(slog.DiscardHandler), AuthFailures: memory.New(0, memory.WithClock(func() time.Time { return frozen }))}
		reporter := apperror.NewReporter(slog.New(slog.DiscardHandler), false)
		bundle, loc, err := buildI18nBundle(cfg)
		if err != nil {
			t.Fatal(err)
		}
		chains := surfaceChains(cfg, kernel, slog.New(slog.DiscardHandler), reporter, nil, bundle, loc, nil, nil, http.NewCrossOriginProtection())
		for name, surface := range map[string]struct {
			chain []web.Middleware
			ip    string
		}{"control": {chains.Control, "192.0.2.1"}, "data": {chains.Data, "192.0.2.2"}, "mcp": {chains.MCP, "192.0.2.3"}} {
			reached := 0
			h := http.Handler(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				reached++
				<-r.Context().Done()
			}))
			for _, mw := range slices.Backward(surface.chain) {
				h = mw(h)
			}
			want := authFailRule().Burst + 1
			for range want {
				req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/"+name, nil)
				req.RemoteAddr = surface.ip + ":1234"
				req.Header.Set("Authorization", "Bearer valid")
				h.ServeHTTP(httptest.NewRecorder(), req)
			}
			if reached != want {
				t.Errorf("%s: %d of %d valid slow requests reached the handler", name, reached, want)
			}
		}
	})
}
