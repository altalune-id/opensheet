package boot

import (
	"net/http"
	"strings"
	"time"

	"altalune.id/opensheet/gen/go/sheet/v1/sheetv1connect"
	"altalune.id/opensheet/gen/go/spreadsheet/v1/spreadsheetv1connect"
)

const (
	requestDeadline = 10 * time.Second
	// NOTE: matches the server's WriteTimeout; past it no response can be written anyway.
	longRequestDeadline = 30 * time.Second
)

// NOTE: a row read may miss the snapshot and fetch from Google, and writes and tab calls always reach Google; only capabilities and the cache purge stay in the store.
func dataBudget(r *http.Request) time.Duration {
	p := r.URL.Path
	if strings.Contains(p, "/spreadsheets/") && strings.HasSuffix(p, "/tabs") {
		return longRequestDeadline
	}
	_, rest, ok := strings.Cut(p, "/sheets/")
	if !ok {
		return requestDeadline
	}
	if _, sub, nested := strings.Cut(rest, "/"); nested && (sub == "capabilities" || sub == "cache") {
		return requestDeadline
	}
	return longRequestDeadline
}

func controlBudget(r *http.Request) time.Duration {
	for _, procedure := range []string{
		spreadsheetv1connect.SpreadsheetServiceCreateProcedure,
		spreadsheetv1connect.SpreadsheetServiceListTabsProcedure,
		spreadsheetv1connect.SpreadsheetServiceProvisionProcedure,
		sheetv1connect.SheetServiceCreateProcedure,
	} {
		if strings.HasSuffix(r.URL.Path, procedure) {
			return longRequestDeadline
		}
	}
	return requestDeadline
}

// NOTE: one MCP endpoint carries the tools that read, write and provision through Google, and the tool name sits in a body read only after authentication.
func mcpBudget(*http.Request) time.Duration { return longRequestDeadline }
