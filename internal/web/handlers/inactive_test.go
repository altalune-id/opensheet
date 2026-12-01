package handlers_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

// SECURITY: a user store outage is a 503, never a sign-in redirect that loops while the store is down.
func TestRequireSignedIn_StoreFailureIs503(t *testing.T) {
	x := newRoleFixture(t)
	x.UserStore.ByIDErr = errors.New("store down")
	x.UserStore.StickyError = true
	rec := x.do(t, x.owner, http.MethodGet, "/orgs/acme/members", nil)
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
}
