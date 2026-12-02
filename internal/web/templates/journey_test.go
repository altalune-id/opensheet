package templates

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func overviewView(usable bool) ProjectOverviewView {
	return ProjectOverviewView{ProjectSlug: "alpha", Credentials: 1, Spreadsheets: 1, Sheets: 1, HasUsableKey: usable}
}

func TestProjectOverview_ChecklistStaysUntilAUsableKey(t *testing.T) {
	open := render(t, ProjectOverviewPage(settingsData(), overviewView(false)))
	assert.Contains(t, open, `data-empty="overview"`)
	assert.NotRegexp(t, regexp.MustCompile(`data-step="apikey"[^>]*data-step-done`), open)
	assert.Contains(t, open, "Create an API key")

	done := render(t, ProjectOverviewPage(settingsData(), overviewView(true)))
	assert.NotContains(t, done, `data-empty="overview"`)
	assert.Contains(t, done, `data-ready="overview"`)
	assert.Contains(t, done, `href="/orgs/acme/projects/alpha/developers"`)
}

func TestProjectOverview_KeylessCurlOnlyWithAPublicSheet(t *testing.T) {
	v := overviewView(false)
	v.KeylessCurl = "curl 'https://x.test/a?b=1&c=2'"
	v.KeylessSheet = "people"
	body := render(t, ProjectOverviewPage(settingsData(), v))
	assert.Contains(t, body, "data-keyless-curl")
	assert.Contains(t, body, "Try it without a key")
	assert.Contains(t, body, "people is public, so this request needs no key.")
	assert.Contains(t, body, `aria-label="Copy: curl"`)
	assert.Contains(t, body, "b=1&amp;c=2")
	assert.Contains(t, body, `data-copy="curl &#39;https://x.test/a?b=1&amp;c=2&#39;"`)

	assert.NotContains(t, render(t, ProjectOverviewPage(settingsData(), overviewView(false))), "data-keyless-curl")
}

func TestBulkPublish_NextStepAPIKeyOnlyWithoutAUsableKey(t *testing.T) {
	v := BulkPublishView{ProjectSlug: "alpha", SpreadsheetID: "s1"}
	body := render(t, SpreadsheetBulkPublish(settingsData(), v))
	assert.Contains(t, body, `data-next-step="apikey"`)
	assert.Contains(t, body, `href="/orgs/acme/projects/alpha/apikeys"`)
	assert.Contains(t, body, ">create an API key</a>")

	v.HasUsableKey = true
	assert.NotContains(t, render(t, SpreadsheetBulkPublish(settingsData(), v)), `data-next-step="apikey"`)
}

func TestCodeBlock_LineNumbersStayOutOfTheCopy(t *testing.T) {
	body := render(t, CodeBlock("curl", "a\nb\n", ""))
	assert.Contains(t, body, `dir="ltr"`)
	assert.Equal(t, 2, strings.Count(body, "select-none tabular-nums"))
}

func TestSystemBadge_ExplainsItself(t *testing.T) {
	assert.NotContains(t, render(t, SystemBadge(enData(), false)), "tabindex", "a badge inside a link must not add a second tab stop")
	body := render(t, SystemBadge(enData(), true))
	assert.Contains(t, body, ">Protected<")
	assert.Contains(t, body, `<span class="tooltip-content" aria-hidden="true">Created by OpenSheet. It can&#39;t be renamed or removed.</span>`)
	assert.Contains(t, body, `class="sr-only"`)
	assert.Contains(t, body, `tabindex="0"`)
}

func TestSheetPage_EndpointCopiesTheServerBuiltCurl(t *testing.T) {
	v := SheetView{ProjectSlug: "alpha", ID: "s1", Slug: "people", DataURL: "https://x.test/d", Writable: true,
		Curl: func(method, url string) string { return "CURL " + method + " " + url }}
	body := render(t, SheetPage(settingsData(), v))
	assert.Contains(t, body, `data-copy="CURL GET https://x.test/d"`)
	assert.Contains(t, body, `data-copy="CURL PATCH https://x.test/d/rows/$ROW_ID"`)
	assert.NotContains(t, body, "data-copy-curl")
	assert.NotContains(t, body, "function curlFor")
}

func TestProjectOverview_StepCTAsAndKeylessRow(t *testing.T) {
	v := ProjectOverviewView{ProjectSlug: "alpha", KeylessCurl: "curl x", KeylessSheet: "Products"}
	body := render(t, ProjectOverviewPage(settingsData(), v))
	for _, cta := range []string{"Connect Google", "Add a spreadsheet", "Publish a tab", "Create an API key"} {
		assert.Regexp(t, regexp.MustCompile(`data-step-action="[a-z]+"[^>]*>(?:<svg[\s\S]*?</svg>)?<span[^>]*>`+cta+`</span>`), body)
	}
	assert.Contains(t, body, "Connect a Google account, or upload a service-account key, so OpenSheet can open your sheets.")
	assert.Regexp(t, regexp.MustCompile(`data-step="apikey"[\s\S]*?</div>\s*<div data-keyless-curl`), body, "the keyless block sits under the step row, not inside it")
	assert.Contains(t, body, "Products is public")
}
