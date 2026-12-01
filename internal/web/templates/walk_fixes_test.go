package templates

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/platform/authz"
	"altalune.id/opensheet/internal/platform/session"
)

func TestActivity_TimeSitsAtRowEndWithLocalTooltip(t *testing.T) {
	body := render(t, ActivityList(enData(), ActivityView{Rows: []ActivityRow{{Actor: "a@example.com", ActionKey: "activity.action.org.renamed", OccurredAt: time.Now()}}}))
	assert.Contains(t, body, `class="list-col-grow min-w-0 flex-1"`)
	assert.Contains(t, body, "data-local-title")
}

func TestWelcome_ValidationErrorFocusesAlertWithoutReference(t *testing.T) {
	d := enData()
	d.RequestID = "req-123"
	body := render(t, WelcomePage(d, WelcomeView{AskAccept: true, Error: "Please tick the box to continue."}))
	alert := between(t, body, `role="alert"`, "</div>")
	assert.Contains(t, alert, "Please tick the box to continue.")
	assert.NotContains(t, body, "req-123", "a validation error carries no reference")
	assert.Regexp(t, `<div[^>]*tabindex="-1"[^>]*autofocus|<div[^>]*autofocus[^>]*tabindex="-1"`, body)
	assert.Regexp(t, `name="accept_terms"[^>]*required`, body)
}

func TestWelcome_ServerErrorKeepsReference(t *testing.T) {
	d := enData()
	d.RequestID = "req-123"
	body := render(t, WelcomePage(d, WelcomeView{AskAccept: true, Error: "Could not record your acceptance.", ServerError: true}))
	assert.Contains(t, body, "req-123")
}

func TestWelcome_TermsOnlyHeading(t *testing.T) {
	assert.Contains(t, render(t, WelcomePage(enData(), WelcomeView{AskAccept: true})), "Accept the terms to continue")
	assert.Contains(t, render(t, WelcomePage(enData(), WelcomeView{AskAccept: true, AskDisplayName: true})), "One quick setup")
}

func TestWelcome_WrongAccountSitsOnTheCardEdge(t *testing.T) {
	signOut := between(t, render(t, WelcomePage(enData(), WelcomeView{AskAccept: true})), `action="/logout"`, "</form>")
	assert.NotContains(t, signOut, "btn", "a padded button indents the text off the card edge")
}

func TestDashboard_NewProjectBlockedAtTheLimit(t *testing.T) {
	d := enData()
	d.Principal = &session.Principal{Email: "o@example.com", Held: []string{string(authz.ProjectsWrite)}}
	d.ProjectCreateBlocked = "Acme can have 3 projects."
	for _, v := range []DashboardView{{}, {Projects: []ProjectSummary{{Slug: "p", Name: "P"}}}} {
		body := render(t, DashboardPage(d, v))
		assert.NotContains(t, body, `href="/projects/new"`)
		assert.Contains(t, body, "data-limit-blocked")
		assert.Contains(t, body, "Acme can have 3 projects.")
	}
}

func TestSystemBadge_AccessibleNameOnce(t *testing.T) {
	body := render(t, SystemBadge(enData(), false))
	hint := "Created by OpenSheet. It can&#39;t be renamed or removed."
	assert.NotContains(t, body, "data-tip", "a data-tip pseudo element adds the hint to the accessible name")
	assert.Equal(t, 2, strings.Count(body, hint))
	assert.Regexp(t, `class="tooltip-content"[^>]*aria-hidden="true"|aria-hidden="true"[^>]*class="tooltip-content"`, body)
}

func TestLegal_BackToSignInOnlyWhenSignedOut(t *testing.T) {
	out := render(t, LegalPage(enData(), LegalView{Doc: legalDoc()}))
	assert.Contains(t, out, `href="/login"`)
	d := enData()
	d.Principal = &session.Principal{Email: "o@example.com"}
	assert.NotContains(t, render(t, LegalPage(d, LegalView{Doc: legalDoc()})), `href="/login"`)
}

func TestLegal_UpdatedDateFormatsByLocale(t *testing.T) {
	doc := legalDoc()
	doc.UpdatedAt = time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	body := render(t, LegalPage(enData(), LegalView{Doc: doc}))
	assert.Contains(t, body, `<time datetime="2026-01-02" data-local="date" data-tz="UTC">2026-01-02</time>`)
}

func TestSheet_SupportVisitShowsNeutralHeadingAndNoEndpoints(t *testing.T) {
	body := render(t, SheetPage(enData(), SheetView{ProjectSlug: "p", ID: "0192f0aa-1111-7000-8000-000000000000", Curl: func(string, string) string { return "" }}))
	h1 := between(t, body, "<h1", "</h1>")
	assert.Contains(t, h1, "Sheet 0192f0aa")
	assert.NotContains(t, body, "data-endpoints")
	assert.Contains(t, body, "Endpoints are hidden during a support visit.")
	require.NotContains(t, body, "/data/")
}
