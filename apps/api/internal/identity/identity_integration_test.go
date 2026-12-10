package identity_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/assessment-platform/api/internal/identity"
	"github.com/assessment-platform/api/internal/identity/identitytest"
	"github.com/assessment-platform/api/internal/middleware"
	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/platform/apperr"
	"github.com/assessment-platform/api/internal/platform/pgtest"
	"github.com/assessment-platform/api/internal/server"
)

// One container for every integration check in this package: each subtest
// seeds its own companies, so they do not interfere.
func TestIdentityIntegration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg, db := pgtest.Start(t)
	svc := identitytest.Service(t, cfg, db)
	router, err := server.New(server.Deps{Config: cfg, DB: db})
	require.NoError(t, err)

	t.Run("sign in, me, refresh, sign out through the router", func(t *testing.T) {
		tenant := identitytest.NewTenant(t, svc, "flow")
		body := `{"email":"` + strings.ToUpper(tenant.Email) + `","password":"` + identitytest.Password + `"}`

		login := serve(router, http.MethodPost, "/api/v1/auth/login", body, "")
		require.Equal(t, http.StatusOK, login.Code, login.Body.String())
		access, refresh := cookie(login, identity.AccessCookie), cookie(login, identity.RefreshCookie)
		require.NotNil(t, access)
		require.NotNil(t, refresh)

		me := serve(router, http.MethodGet, "/api/v1/me", "", "", access)
		require.Equal(t, http.StatusOK, me.Code, me.Body.String())
		var got struct {
			User    map[string]any `json:"user"`
			Company map[string]any `json:"company"`
		}
		require.NoError(t, json.Unmarshal(me.Body.Bytes(), &got))
		assert.Equal(t, tenant.Email, got.User["email"])
		assert.Equal(t, tenant.Company.Slug, got.Company["slug"])
		assert.NotNil(t, got.User["last_login_at"])

		rotated := serve(router, http.MethodPost, "/api/v1/auth/refresh", "", "", refresh)
		require.Equal(t, http.StatusOK, rotated.Code, rotated.Body.String())
		newRefresh := cookie(rotated, identity.RefreshCookie)
		require.NotEqual(t, refresh.Value, newRefresh.Value)

		out := serve(router, http.MethodPost, "/api/v1/auth/logout", "", "", newRefresh)
		require.Equal(t, http.StatusNoContent, out.Code)
		again := serve(router, http.MethodPost, "/api/v1/auth/refresh", "", "", newRefresh)
		assert.Equal(t, http.StatusUnauthorized, again.Code, "a signed-out refresh token is dead")
	})

	t.Run("refresh tokens are stored hashed", func(t *testing.T) {
		tenant := identitytest.NewTenant(t, svc, "hash")
		sess, err := svc.Login(context.Background(), tenant.Email, identitytest.Password)
		require.NoError(t, err)
		var n int
		require.NoError(t, db.QueryRow(context.Background(),
			"SELECT count(*) FROM refresh_tokens WHERE token_hash = convert_to($1, 'UTF8')", sess.RefreshToken).Scan(&n))
		assert.Zero(t, n, "the raw token is never stored")
		var hash string
		require.NoError(t, db.QueryRow(context.Background(),
			"SELECT password_hash FROM users WHERE id = $1", tenant.User.ID.UUID()).Scan(&hash))
		assert.True(t, strings.HasPrefix(hash, "$2a$"), "bcrypt hash")
	})

	t.Run("concurrent refreshes of one token: exactly one wins", func(t *testing.T) {
		tenant := identitytest.NewTenant(t, svc, "race")
		sess, err := svc.Login(context.Background(), tenant.Email, identitytest.Password)
		require.NoError(t, err)

		const n = 5
		var wg sync.WaitGroup
		errs := make([]error, n)
		for i := range n {
			wg.Go(func() { _, errs[i] = svc.Refresh(context.Background(), sess.RefreshToken) })
		}
		wg.Wait()
		ok := 0
		for _, err := range errs {
			if err == nil {
				ok++
			} else {
				assert.True(t, apperr.Is(err, apperr.CodeUnauthorized), err)
			}
		}
		assert.Equal(t, 1, ok)
	})

	t.Run("seed refuses a duplicate email or slug and leaves nothing behind", func(t *testing.T) {
		tenant := identitytest.NewTenant(t, svc, "dup")
		ctx := context.Background()
		_, _, _, err := svc.SeedCompany(ctx, identity.SeedInput{
			CompanyName: "Fresh " + uuid.NewString()[:8], AdminEmail: tenant.Email, Password: identitytest.Password,
		})
		assert.True(t, apperr.Is(err, apperr.CodeConflict), err)
		_, _, _, err = svc.SeedCompany(ctx, identity.SeedInput{
			CompanyName: tenant.Company.Name, AdminEmail: "new-" + tenant.Email, Password: identitytest.Password,
		})
		assert.True(t, apperr.Is(err, apperr.CodeConflict), err)

		var companies int
		require.NoError(t, db.QueryRow(ctx, "SELECT count(*) FROM companies WHERE name LIKE 'Fresh %'").Scan(&companies))
		assert.Zero(t, companies, "the company insert rolled back with the failed user insert")
	})

	// The cross-company check every module repeats with its own resource.
	t.Run("company isolation: users", func(t *testing.T) {
		identitytest.AssertCompanyIsolation(t, cfg, db, identitytest.Case{
			Name: "user",
			Create: func(ctx context.Context) (string, error) {
				p, err := identity.PrincipalFromContext(ctx)
				return p.UserID.String(), err
			},
			Read: func(ctx context.Context, id string) error {
				_, err := svc.UserByID(ctx, identity.UserID(uuid.MustParse(id)))
				return err
			},
		})
	})

	// Proves the HTTP helper other modules use, on a test-only by-ID route.
	t.Run("company isolation over HTTP: by-ID route", func(t *testing.T) {
		r := gin.New()
		r.Use(middleware.Errors())
		r.GET("/api/v1/test-users/:id", identity.RequireRecruiter(svc), func(c *gin.Context) {
			id, err := uuid.Parse(c.Param("id"))
			if err != nil {
				middleware.Fail(c, apperr.New(apperr.CodeNotFound, "user not found"))
				return
			}
			u, err := svc.UserByID(c.Request.Context(), identity.UserID(id))
			if err != nil {
				middleware.Fail(c, err)
				return
			}
			c.JSON(http.StatusOK, u)
		})
		identitytest.AssertHTTPCompanyIsolation(t, cfg, db, r, identitytest.HTTPCase{
			Name: "user",
			Create: func(ctx context.Context) (string, error) {
				p, err := identity.PrincipalFromContext(ctx)
				return p.UserID.String(), err
			},
			Path: func(id string) string { return "/api/v1/test-users/" + id },
		})
	})

	t.Run("company isolation over HTTP: a token only ever sees its own company", func(t *testing.T) {
		a := identitytest.NewTenant(t, svc, "http-a")
		b := identitytest.NewTenant(t, svc, "http-b")
		for _, tc := range []identitytest.Tenant{a, b} {
			rec := serve(router, http.MethodGet, "/api/v1/me", "", tc.AccessToken)
			require.Equal(t, http.StatusOK, rec.Code)
			assert.Contains(t, rec.Body.String(), tc.Company.ID.String())
			other := a
			if tc.Company.ID == a.Company.ID {
				other = b
			}
			assert.NotContains(t, rec.Body.String(), other.Company.ID.String())
		}

		// A well-formed token signed with a key the API does not hold is refused.
		forgedCfg := cfg
		forgedCfg.JWTKeys = []platform.JWTKey{{ID: cfg.JWTKeys[0].ID, Secret: []byte(strings.Repeat("f", 32))}}
		forger := identitytest.Service(t, forgedCfg, db)
		forged := identitytest.NewTenant(t, forger, "forged")
		rec := serve(router, http.MethodGet, "/api/v1/me", "", forged.AccessToken)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})
}

func serve(h http.Handler, method, path, body, bearer string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func cookie(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}
