package handlers

import (
	"net/http"

	"github.com/google/uuid"

	"altalune.id/opensheet/internal/sheet"
	"altalune.id/opensheet/internal/web"
)

// WebhookErrorRuleOf returns the key, refusal flag and max of the rule matching err.
func WebhookErrorRuleOf(err error) (key string, refusal bool, maxLen int) {
	r := lookupWebhookError(err)
	return r.key, r.refusal, r.max
}

// WebhookErrorRuleCount returns how many rules the webhook error table holds.
func WebhookErrorRuleCount() int { return len(webhookErrorRules()) }

// IsSignInRefusal reports whether a sign-in failure answers the 403 refusal page rather than the 500 unavailable page.
func IsSignInRefusal(err error) bool { return isRefusal(err) }

// OrgScopeRequest returns the request an OrgScope carries.
func OrgScopeRequest(sc OrgScope) *http.Request { return sc.req }

// OrgScopeOrgID returns the org an OrgScope acts on.
func OrgScopeOrgID(sc OrgScope) uuid.UUID { return sc.org.ID }

// ProjectScopeRequest returns the request a ProjectScope carries.
func ProjectScopeRequest(sc ProjectScope) *http.Request { return sc.req }

// APIKeyErrorKindOf returns the banner kind the API key page shows for err.
func APIKeyErrorKindOf(err error) string { return apiKeyErrorKind(err) }

// NewTipsHandlerWith wires the tips handler against a test registry.
func NewTipsHandlerWith(d Deps, tips []web.Tip) *TipsHandler {
	return &TipsHandler{Deps: d, tips: tips}
}

// EndpointCurl returns the curl the sheet page copies for one endpoint.
func EndpointCurl(public bool, method, url string) string { return endpointCurl(public)(method, url) }

// KeyedReadCurl returns the curl the shared builder makes for a keyed GET of url with key filled in.
func KeyedReadCurl(url, key string) string {
	return curlFor(snippetInput{URL: url, Method: http.MethodGet, Key: key})
}

// MaskKey returns how the reveal's code blocks show key.
func MaskKey(key string) string { return maskKey(key) }

// SheetDisplayName returns the name the console shows for a sheet.
func SheetDisplayName(sh *sheet.Sheet) string { return sheetName(sh) }

// ActivityLimitLabelKey returns the label key the activity page shows for a limit key.
func ActivityLimitLabelKey(key string) string { return activityLimitKey(key) }
