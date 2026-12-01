package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/opensheet/internal/org"
	"altalune.id/opensheet/internal/platform/config"
	"altalune.id/opensheet/internal/platform/session"
	"altalune.id/opensheet/internal/user"
	"altalune.id/opensheet/internal/web/handlers"
)

func orgCreate(slug, name string, owner uuid.UUID) org.CreateRequest {
	return org.CreateRequest{Slug: slug, Name: name, OwnerID: owner}
}

func TestSignupHandler_GetSignup_RedirectsUnauth(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Cfg.Mode = config.ModeCloud
	h := handlers.NewSignupHandler(f.Deps, f.Users, f.Orgs, f.Projects)
	mux := http.NewServeMux()
	h.Register(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/signup/complete", nil))
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/login", rec.Header().Get("Location"))
}

func TestSignupHandler_GetSignup_NotFoundOutsideCloud(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Cfg.Mode = config.ModeSelfhosted
	h := handlers.NewSignupHandler(f.Deps, f.Users, f.Orgs, f.Projects)
	mux := http.NewServeMux()
	h.Register(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodGet, "/signup/complete", "", session.Principal{UserID: uuid.New()}))
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestSignupHandler_GetSignup_RedirectsWhenAlreadyHasMembership(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Cfg.Mode = config.ModeCloud
	ctx := context.Background()
	u, err := f.Users.Create(ctx, user.CreateRequest{Email: "alice@example.com", Name: "Alice", Source: user.SourceOIDC})
	require.NoError(t, err)
	_, err = f.Orgs.Create(ctx, orgCreate("acme", "Acme", u.ID))
	require.NoError(t, err)

	h := handlers.NewSignupHandler(f.Deps, f.Users, f.Orgs, f.Projects)
	mux := http.NewServeMux()
	h.Register(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodGet, "/signup/complete", "", session.Principal{UserID: u.ID, Email: u.Email, Name: u.Name}))
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/", rec.Header().Get("Location"))
}

func TestSignupHandler_GetSignup_Renders(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Cfg.Mode = config.ModeCloud
	ctx := context.Background()
	u, err := f.Users.Create(ctx, user.CreateRequest{Email: "alice@example.com", Name: "Alice", Source: user.SourceOIDC})
	require.NoError(t, err)

	h := handlers.NewSignupHandler(f.Deps, f.Users, f.Orgs, f.Projects)
	mux := http.NewServeMux()
	h.Register(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodGet, "/signup/complete", "", session.Principal{UserID: u.ID, Email: u.Email, Name: u.Name}))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `action="/signup/complete"`)
	assert.Contains(t, rec.Body.String(), `name="org_slug"`)
}

func TestSignupHandler_PostSignup_MissingOrgFieldsRerenders(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Cfg.Mode = config.ModeCloud
	ctx := context.Background()
	u, err := f.Users.Create(ctx, user.CreateRequest{Email: "alice@example.com", Name: "Alice", Source: user.SourceOIDC})
	require.NoError(t, err)

	h := handlers.NewSignupHandler(f.Deps, f.Users, f.Orgs, f.Projects)
	mux := http.NewServeMux()
	h.Register(mux)

	rec := httptest.NewRecorder()
	body := "org_name=&org_slug="
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodPost, "/signup/complete", body, session.Principal{UserID: u.ID, Email: u.Email, Name: u.Name}))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Enter an organization")
}

func TestSignupHandler_PostSignup_HappyPath(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Cfg.Mode = config.ModeCloud
	ctx := context.Background()
	u, err := f.Users.Create(ctx, user.CreateRequest{Email: "alice@example.com", Name: "Alice", Source: user.SourceOIDC})
	require.NoError(t, err)

	h := handlers.NewSignupHandler(f.Deps, f.Users, f.Orgs, f.Projects)
	mux := http.NewServeMux()
	h.Register(mux)

	rec := httptest.NewRecorder()
	body := "org_name=Acme&org_slug=acme&project_name=Main&project_slug=main"
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodPost, "/signup/complete", body, session.Principal{UserID: u.ID, Email: u.Email, Name: u.Name}))
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/orgs/acme/projects/main/overview", rec.Header().Get("Location"))

	o, err := f.Orgs.BySlug(ctx, "acme")
	require.NoError(t, err)
	assert.Equal(t, u.ID, o.OwnerID)
}

func TestSignupHandler_PostSignup_BlankProjectSlugIsGenerated(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Cfg.Mode = config.ModeCloud
	ctx := context.Background()
	u, err := f.Users.Create(ctx, user.CreateRequest{Email: "alice@example.com", Name: "Alice", Source: user.SourceOIDC})
	require.NoError(t, err)

	h := handlers.NewSignupHandler(f.Deps, f.Users, f.Orgs, f.Projects)
	mux := http.NewServeMux()
	h.Register(mux)

	rec := httptest.NewRecorder()
	body := "org_name=Acme&org_slug=acme&project_name=Main&project_slug="
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodPost, "/signup/complete", body, session.Principal{UserID: u.ID, Email: u.Email, Name: u.Name}))
	require.Equal(t, http.StatusSeeOther, rec.Code)

	loc := rec.Header().Get("Location")
	require.True(t, strings.HasPrefix(loc, "/orgs/acme/projects/"), loc)
	projectSlug := strings.TrimSuffix(strings.TrimPrefix(loc, "/orgs/acme/projects/"), "/overview")
	assert.Regexp(t, generatedSlugShape, projectSlug, "a blank project slug must be generated, not the literal default")
}

// TestSignupHandler_GetSignup_LogoutFormIsNotNested pins that "Wrong account" logs out: a browser drops a nested <form>, so its button would submit the signup form.
func TestSignupHandler_GetSignup_LogoutFormIsNotNested(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Cfg.Mode = config.ModeCloud
	u, err := f.Users.Create(context.Background(), user.CreateRequest{Email: "alice@example.com", Name: "Alice", Source: user.SourceOIDC})
	require.NoError(t, err)

	mux := http.NewServeMux()
	handlers.NewSignupHandler(f.Deps, f.Users, f.Orgs, f.Projects).Register(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodGet, "/signup/complete", "", session.Principal{UserID: u.ID, Email: u.Email, Name: u.Name}))
	require.Equal(t, http.StatusOK, rec.Code)

	body := rec.Body.String()
	require.Contains(t, body, `action="/logout"`, "the logout form must render, or this guard proves nothing")
	depth := 0
	for rest := body; ; {
		open, closing := strings.Index(rest, "<form"), strings.Index(rest, "</form>")
		if open < 0 && closing < 0 {
			break
		}
		if open >= 0 && (closing < 0 || open < closing) {
			depth++
			require.LessOrEqual(t, depth, 1, "a <form> opens inside another <form>")
			rest = rest[open+len("<form"):]
			continue
		}
		depth--
		rest = rest[closing+len("</form>"):]
	}
	require.Zero(t, depth)
}

func TestSignup_RetryAfterProjectFailureCreatesNoSecondOrg(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Cfg.Mode = config.ModeCloud
	ctx := context.Background()
	u, err := f.Users.Create(ctx, user.CreateRequest{Email: "alice@example.com", Name: "Alice", Source: user.SourceOIDC})
	require.NoError(t, err)
	p := session.Principal{UserID: u.ID, Email: u.Email, Name: u.Name}

	h := handlers.NewSignupHandler(f.Deps, f.Users, f.Orgs, f.Projects)
	mux := http.NewServeMux()
	h.Register(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodPost, "/signup/complete", "org_name=Acme&org_slug=acme&project_name=Main&project_slug=NOT+A+SLUG", p))
	require.Equal(t, http.StatusOK, rec.Code, "the project failure re-renders the form")
	require.Contains(t, rec.Body.String(), "Could not create the first project.")

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, f.authedRequest(t, http.MethodPost, "/signup/complete", "org_name=Acme+Two&org_slug=acme-two&project_name=Main&project_slug=main", p))
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/", rec.Header().Get("Location"))

	orgs, err := f.Orgs.List(ctx, u.ID)
	require.NoError(t, err)
	require.Len(t, orgs, 1, "a retry after a failed project must not create a second org")
}

func TestSignupHandler_GetSignup_ShowsJoinNoticeOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.Cfg.Mode = config.ModeCloud
	u, err := f.Users.Create(context.Background(), user.CreateRequest{Email: "alice@example.com", Name: "Alice", Source: user.SourceOIDC})
	require.NoError(t, err)
	h := handlers.NewSignupHandler(f.Deps, f.Users, f.Orgs, f.Projects)
	mux := http.NewServeMux()
	h.Register(mux)

	const notice = "Couldn't join Acme: Acme has 5 seats, all taken (0 pending)."
	req := f.authedRequest(t, http.MethodGet, "/signup/complete", "", session.Principal{UserID: u.ID, Email: u.Email, Name: u.Name, Notice: notice})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Couldn&#39;t join Acme")

	again := httptest.NewRequest(http.MethodGet, "/signup/complete", nil)
	for _, c := range req.Cookies() {
		again.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, again)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, rec.Body.String(), "Couldn&#39;t join Acme", "the notice shows once")
}
