package handlers_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/credential"
	"altalune.id/opensheet/internal/sheet"
	"altalune.id/opensheet/internal/web"
)

func TestBulkPanel_PublishedRowsShowTheDataURL(t *testing.T) {
	t.Parallel()
	f := newSheetsFixture(t)
	cred := f.seedCredential(t, credential.KindGoogleOAuth, "Connected")
	sp := f.seedSpreadsheet(t, cred.ID)
	_, err := f.Sheets.Create(f.ctx(), sheet.CreateRequest{SpreadsheetID: sp.ID, Tab: "First", Slug: "first", Visibility: sheet.VisibilityKey})
	require.NoError(t, err)
	url := func(slug string) string {
		return "http://localhost" + web.DataPath("", f.Org.Slug, f.Project.Slug, slug)
	}

	rec := f.do(t, http.MethodGet, f.path("/spreadsheets/"+sp.ID.String()+"/publish"), "")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), url("first"), "an already-published row shows its data URL")
	assert.NotContains(t, rec.Body.String(), url("second"), "an unpublished row has no data URL yet")

	rec = f.do(t, http.MethodPost, f.path("/spreadsheets/"+sp.ID.String()+"/publish"), "tab=1&slug.1=second&visibility=key&cache_ttl=300")
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), url("second"), "a row published just now shows its data URL")
}
