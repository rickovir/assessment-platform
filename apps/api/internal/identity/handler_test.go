package identity

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/assessment-platform/api/internal/middleware"
)

func init() { gin.SetMode(gin.TestMode) }

func newRouter(t *testing.T) (*gin.Engine, *fixture) {
	t.Helper()
	f := newFixture(t)
	r := gin.New()
	r.Use(middleware.Errors())
	Register(r.Group("/api/v1"), NewHandler(f.svc, true))
	return r, f
}

func do(r http.Handler, method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "203.0.113.7:4000"
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func cookieNamed(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

const loginBody = `{"email":"ann@acme.test","password":"correct horse battery staple"}`

func TestLoginSetsCookiesAndReturnsSession(t *testing.T) {
	r, f := newRouter(t)
	rec := do(r, http.MethodPost, "/api/v1/auth/login", loginBody)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))

	var body map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "Bearer", body["token_type"])
	assert.InDelta(t, 900, body["expires_in"], 2)
	assert.Equal(t, f.user.ID.String(), body["user"].(map[string]any)["id"])
	assert.Equal(t, "acme-corp", body["company"].(map[string]any)["slug"])
	assert.NotContains(t, rec.Body.String(), "password")

	access, refresh := cookieNamed(rec, AccessCookie), cookieNamed(rec, RefreshCookie)
	require.NotNil(t, access)
	require.NotNil(t, refresh)
	assert.Equal(t, body["access_token"], access.Value)
	for _, c := range []*http.Cookie{access, refresh} {
		assert.True(t, c.HttpOnly, c.Name)
		assert.True(t, c.Secure, c.Name)
		assert.Equal(t, http.SameSiteLaxMode, c.SameSite, c.Name)
	}
	assert.Equal(t, "/", access.Path)
	assert.Equal(t, "/api/v1/auth", refresh.Path)
	assert.InDelta(t, 900, access.MaxAge, 2)
}

func TestLoginErrors(t *testing.T) {
	r, _ := newRouter(t)
	rec := do(r, http.MethodPost, "/api/v1/auth/login", `{"email":"ann@acme.test","password":"nope"}`)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.JSONEq(t, `{"error":{"code":"unauthorized","message":"invalid email or password"}}`, rec.Body.String())

	rec = do(r, http.MethodPost, "/api/v1/auth/login", `{"email":"not-an-email","password":"`+strings.Repeat("p", 73)+`"}`)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	// M0's BindJSON names fields by their Go name.
	assert.Contains(t, rec.Body.String(), `"Email":"must be a valid email address"`)
	assert.Contains(t, rec.Body.String(), `"Password":"must be at most 72"`)
}

func TestLoginIsRateLimitedPerIP(t *testing.T) {
	r, _ := newRouter(t)
	for i := range 10 {
		rec := do(r, http.MethodPost, "/api/v1/auth/login", `{"email":"x@acme.test","password":"wrong"}`)
		require.Equal(t, http.StatusUnauthorized, rec.Code, "attempt %d", i+1)
	}
	rec := do(r, http.MethodPost, "/api/v1/auth/login", loginBody)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.NotEmpty(t, rec.Header().Get("Retry-After"))
}

func TestMeAcceptsBearerOrCookie(t *testing.T) {
	r, _ := newRouter(t)
	login := do(r, http.MethodPost, "/api/v1/auth/login", loginBody)
	access := cookieNamed(login, AccessCookie)

	rec := do(r, http.MethodGet, "/api/v1/me", "", access)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"email":"ann@acme.test"`)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+access.Value)
	bearer := httptest.NewRecorder()
	r.ServeHTTP(bearer, req)
	assert.Equal(t, http.StatusOK, bearer.Code)

	rec = do(r, http.MethodGet, "/api/v1/me", "")
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	rec = do(r, http.MethodGet, "/api/v1/me", "", &http.Cookie{Name: AccessCookie, Value: "garbage"})
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestRefreshAndLogoutOverHTTP(t *testing.T) {
	r, _ := newRouter(t)
	login := do(r, http.MethodPost, "/api/v1/auth/login", loginBody)
	refresh := cookieNamed(login, RefreshCookie)

	rec := do(r, http.MethodPost, "/api/v1/auth/refresh", "", refresh)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	rotated := cookieNamed(rec, RefreshCookie)
	require.NotNil(t, rotated)
	assert.NotEqual(t, refresh.Value, rotated.Value)

	rec = do(r, http.MethodPost, "/api/v1/auth/logout", "", rotated)
	assert.Equal(t, http.StatusNoContent, rec.Code)
	for _, name := range []string{AccessCookie, RefreshCookie} {
		c := cookieNamed(rec, name)
		require.NotNil(t, c, name)
		assert.Negative(t, c.MaxAge, "%s is cleared", name)
	}

	rec = do(r, http.MethodPost, "/api/v1/auth/refresh", "", rotated)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.NotNil(t, cookieNamed(rec, RefreshCookie), "a failed refresh clears the cookies")

	rec = do(r, http.MethodPost, "/api/v1/auth/refresh", "")
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	rec = do(r, http.MethodPost, "/api/v1/auth/logout", "")
	assert.Equal(t, http.StatusNoContent, rec.Code, "logout without a cookie still succeeds")
}
