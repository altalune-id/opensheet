package gsheet

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/oauth2"
	driveapi "google.golang.org/api/drive/v3"
	sheetsapi "google.golang.org/api/sheets/v4"

	"altalune.id/opensheet/gworkspace"
)

// ScopeReadWrite is the OAuth2 scope a credential needs for every method on Writer.
const ScopeReadWrite = sheetsapi.SpreadsheetsScope

// SECURITY: every write is RAW, with no override — under USER_ENTERED a caller could write =Payroll!A1 and read the evaluated value back through the read path, or =IMPORTXML to exfiltrate through Google's servers.
const valueInputRaw = "RAW"

const insertDataRows = "INSERT_ROWS"

// MaxTabTitleRunes is Google's limit on the length of a tab title. https://developers.google.com/workspace/sheets/api/reference/rest/v4/spreadsheets/sheets#SheetProperties
const MaxTabTitleRunes = 100

var a1Span = regexp.MustCompile(`^[A-Z]{1,3}[1-9]\d{0,6}(:[A-Z]{1,3}[1-9]\d{0,6})?$`)

// WriterFactory builds a Writer for one credential.
type WriterFactory func(ctx context.Context, ts oauth2.TokenSource) (*Writer, error)

// Writer mutates spreadsheets on behalf of one credential. NOTE: the embedded *Client is method-set separation — a plain *Client carries no write methods — not proof of the token's scope.
type Writer struct {
	*Client
	drive *driveapi.Service
}

// NewWriter builds a Writer whose every request carries a token from ts.
func NewWriter(ctx context.Context, ts oauth2.TokenSource, opts ...gworkspace.Option) (*Writer, error) {
	apiOpts, err := gworkspace.ClientOptions(ts, ScopeReadWrite, opts...)
	if err != nil {
		return nil, err
	}
	svc, err := sheetsapi.NewService(ctx, apiOpts...)
	if err != nil {
		return nil, fmt.Errorf("gsheet: build service: %w", err)
	}
	drv, err := driveapi.NewService(ctx, apiOpts...)
	if err != nil {
		return nil, fmt.Errorf("gsheet: build drive service: %w", err)
	}
	return &Writer{Client: &Client{svc: svc}, drive: drv}, nil
}

// DeleteFile deletes a file the app created; drive.file allows deleting only those. https://developers.google.com/workspace/drive/api/reference/rest/v3/files/delete
func (w *Writer) DeleteFile(ctx context.Context, fileID string) error {
	if err := w.drive.Files.Delete(fileID).Context(ctx).Do(); err != nil {
		return gworkspace.Translate(err, "")
	}
	return nil
}

// AppendResult reports the 1-based spreadsheet row an append landed on and how many rows Google wrote.
type AppendResult struct {
	StartRow int
	Rows     int
}

// Append adds cells as one row at the end of tab and reports where Google wrote it.
func (w *Writer) Append(ctx context.Context, fileID, tab string, cells []any) (AppendResult, error) {
	return w.AppendRows(ctx, fileID, tab, [][]any{cells})
}

// AppendRows adds rows as one block at the end of tab in a single request and reports where Google wrote it.
func (w *Writer) AppendRows(ctx context.Context, fileID, tab string, rows [][]any) (AppendResult, error) {
	tab = strings.TrimSpace(tab)
	if tab == "" {
		return AppendResult{}, &TabNotFoundError{Tab: tab}
	}
	if len(rows) == 0 {
		return AppendResult{}, &InvalidRangeError{Range: quoteRange(tab)}
	}

	resp, err := w.svc.Spreadsheets.Values.
		Append(fileID, quoteRange(tab), &sheetsapi.ValueRange{Values: rows}).
		ValueInputOption(valueInputRaw).
		InsertDataOption(insertDataRows).
		Context(ctx).Do()
	if err != nil {
		return AppendResult{}, translateRange(err, fileID, tab)
	}
	if resp.Updates == nil {
		return AppendResult{}, &AppendRangeError{Range: ""}
	}
	start, err := spanStartRow(resp.Updates.UpdatedRange)
	if err != nil {
		return AppendResult{}, err
	}
	return AppendResult{StartRow: start, Rows: int(resp.Updates.UpdatedRows)}, nil
}

// UpdateRow overwrites the cells of one 1-based row of tab.
func (w *Writer) UpdateRow(ctx context.Context, fileID, tab string, rowIndex int, cells []any) error {
	tab = strings.TrimSpace(tab)
	if tab == "" {
		return &TabNotFoundError{Tab: tab}
	}
	if rowIndex < 1 {
		return &InvalidRowIndexError{Row: rowIndex}
	}

	// NOTE: the end column makes the write's extent part of the request, so Google rejects a mis-sized cells slice.
	rng := fmt.Sprintf("%s!A%d:%s%d", quoteRange(tab), rowIndex, ColumnLabel(len(cells)), rowIndex)
	_, err := w.svc.Spreadsheets.Values.
		Update(fileID, rng, &sheetsapi.ValueRange{Values: [][]any{cells}}).
		ValueInputOption(valueInputRaw).
		Context(ctx).Do()
	if err != nil {
		return translateRange(err, fileID, tab)
	}
	return nil
}

// UpdateRange overwrites the cells of span — an A1 span within tab, such as "C1" or "C1:C40" — with rows.
func (w *Writer) UpdateRange(ctx context.Context, fileID, tab, span string, rows [][]any) error {
	tab = strings.TrimSpace(tab)
	if tab == "" {
		return &TabNotFoundError{Tab: tab}
	}
	// SECURITY: the span is matched against a closed pattern, so it cannot carry a quote, a second "!" or a tab name of its own out of the caller and into the A1 expression.
	if len(rows) == 0 || !a1Span.MatchString(span) {
		return &InvalidRangeError{Range: span}
	}

	rng := quoteRange(tab) + "!" + span
	_, err := w.svc.Spreadsheets.Values.
		Update(fileID, rng, &sheetsapi.ValueRange{Values: rows}).
		ValueInputOption(valueInputRaw).
		Context(ctx).Do()
	if err != nil {
		return translateRange(err, fileID, tab)
	}
	return nil
}

// AddTab creates a tab titled title, trimmed of surrounding space.
func (w *Writer) AddTab(ctx context.Context, fileID, title string) error {
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > MaxTabTitleRunes {
		return &InvalidTabTitleError{Title: title}
	}

	req := &sheetsapi.BatchUpdateSpreadsheetRequest{
		Requests: []*sheetsapi.Request{{
			AddSheet: &sheetsapi.AddSheetRequest{
				Properties: &sheetsapi.SheetProperties{Title: title},
			},
		}},
	}
	if _, err := w.svc.Spreadsheets.BatchUpdate(fileID, req).Context(ctx).Do(); err != nil {
		return gworkspace.Translate(err, fileID)
	}
	return nil
}

// HeaderRow is the row-1 content UpdateHeaders writes into one tab.
type HeaderRow struct {
	Tab   string
	Cells []any
}

// UpdateHeaders overwrites row 1 of every tab in rows with one values batchUpdate.
func (w *Writer) UpdateHeaders(ctx context.Context, fileID string, rows []HeaderRow) error {
	data := make([]*sheetsapi.ValueRange, 0, len(rows))
	for _, row := range rows {
		tab := strings.TrimSpace(row.Tab)
		if tab == "" {
			return &TabNotFoundError{Tab: tab}
		}
		if len(row.Cells) == 0 {
			return &InvalidRangeError{Range: tab}
		}
		data = append(data, &sheetsapi.ValueRange{
			Range:  quoteRange(tab) + "!A1:" + ColumnLabel(len(row.Cells)) + "1",
			Values: [][]any{row.Cells},
		})
	}
	req := &sheetsapi.BatchUpdateValuesRequest{ValueInputOption: valueInputRaw, Data: data}
	if _, err := w.svc.Spreadsheets.Values.BatchUpdate(fileID, req).Context(ctx).Do(); err != nil {
		return gworkspace.Translate(err, fileID)
	}
	return nil
}

// CreateSpreadsheet creates a spreadsheet titled title with one tab per entry of tabs and returns its file id.
func (w *Writer) CreateSpreadsheet(ctx context.Context, title string, tabs []string) (string, error) {
	sheets := make([]*sheetsapi.Sheet, 0, len(tabs))
	for _, tab := range tabs {
		sheets = append(sheets, &sheetsapi.Sheet{Properties: &sheetsapi.SheetProperties{Title: tab}})
	}
	resp, err := w.svc.Spreadsheets.Create(&sheetsapi.Spreadsheet{
		Properties: &sheetsapi.SpreadsheetProperties{Title: title},
		Sheets:     sheets,
	}).Context(ctx).Do()
	if err != nil {
		return "", gworkspace.Translate(err, "")
	}
	return resp.SpreadsheetId, nil
}
