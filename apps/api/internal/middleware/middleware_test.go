package middleware_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/assessment-platform/api/internal/middleware"
	"github.com/assessment-platform/api/internal/platform"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

func init() { gin.SetMode(gin.TestMode) }

func newEngine() *gin.Engine {
	r := gin.New()
	r.HandleMethodNotAllowed = true
	r.Use(middleware.RequestID(), middleware.Recover(), middleware.Errors(), middleware.BodyLimit(64))
	r.NoRoute(middleware.NotFound)
	r.NoMethod(middleware.MethodNotAllowed)
	return r
}

func do(r http.Handler, method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func errorBody(t *testing.T, w *httptest.ResponseRecorder) apperr.BodyError {
	t.Helper()
	var b apperr.Body
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &b), w.Body.String())
	return b.Error
}

func TestRequestID(t *testing.T) {
	r := newEngine()
	var seen string
	r.GET("/x", func(c *gin.Context) { seen = platform.RequestID(c.Request.Context()) })

	w := do(r, http.MethodGet, "/x", "", map[string]string{"X-Request-ID": "abc-123"})
	assert.Equal(t, "abc-123", w.Header().Get("X-Request-ID"))
	assert.Equal(t, "abc-123", seen)

	w = do(r, http.MethodGet, "/x", "", map[string]string{"X-Request-ID": "bad id\nwith newline"})
	assert.NotEqual(t, "bad id\nwith newline", w.Header().Get("X-Request-ID"))
	assert.Len(t, w.Header().Get("X-Request-ID"), 36)
	assert.Equal(t, w.Header().Get("X-Request-ID"), seen)
}

func TestErrorsRenderAppErrors(t *testing.T) {
	r := newEngine()
	r.GET("/missing", func(c *gin.Context) {
		middleware.Fail(c, apperr.New(apperr.CodeNotFound, "module not found"))
	})
	r.GET("/boom", func(c *gin.Context) { middleware.Fail(c, errors.New("db password leaked")) })

	w := do(r, http.MethodGet, "/missing", "", nil)
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, apperr.BodyError{Code: apperr.CodeNotFound, Message: "module not found"}, errorBody(t, w))

	w = do(r, http.MethodGet, "/boom", "", nil)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Equal(t, apperr.CodeInternal, errorBody(t, w).Code)
	assert.NotContains(t, w.Body.String(), "password")
}

func TestRecover(t *testing.T) {
	r := newEngine()
	r.GET("/panic", func(c *gin.Context) { panic("kaboom") })
	w := do(r, http.MethodGet, "/panic", "", nil)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Equal(t, apperr.CodeInternal, errorBody(t, w).Code)
}

func TestNotFoundAndMethodNotAllowed(t *testing.T) {
	r := newEngine()
	r.GET("/only-get", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	w := do(r, http.MethodGet, "/nope", "", nil)
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, apperr.CodeNotFound, errorBody(t, w).Code)

	w = do(r, http.MethodPost, "/only-get", "", nil)
	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	assert.Equal(t, apperr.CodeMethodNotAllowed, errorBody(t, w).Code)
}

type createReq struct {
	Name  string `json:"name" binding:"required,max=10"`
	Email string `json:"email" binding:"required,email"`
}

func TestBindJSON(t *testing.T) {
	r := newEngine()
	r.POST("/items", func(c *gin.Context) {
		var req createReq
		if err := middleware.BindJSON(c, &req); err != nil {
			middleware.Fail(c, err)
			return
		}
		c.Status(http.StatusCreated)
	})

	w := do(r, http.MethodPost, "/items", `{"name":"a","email":"a@b.co"}`, nil)
	assert.Equal(t, http.StatusCreated, w.Code)

	w = do(r, http.MethodPost, "/items", `{"name":`, nil)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, apperr.CodeBadRequest, errorBody(t, w).Code)

	w = do(r, http.MethodPost, "/items", `{"name":"","email":"nope"}`, nil)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Equal(t, map[string]string{"Name": "is required", "Email": "must be a valid email address"}, errorBody(t, w).Fields)

	w = do(r, http.MethodPost, "/items", `{"name":"`+strings.Repeat("x", 100)+`"}`, nil)
	assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
	assert.Equal(t, apperr.CodePayloadTooLarge, errorBody(t, w).Code)
}

func TestRateLimit(t *testing.T) {
	r := newEngine()
	r.GET("/limited", middleware.RateLimit(middleware.ByIP, time.Hour, 2), func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	assert.Equal(t, http.StatusNoContent, do(r, http.MethodGet, "/limited", "", nil).Code)
	assert.Equal(t, http.StatusNoContent, do(r, http.MethodGet, "/limited", "", nil).Code)

	w := do(r, http.MethodGet, "/limited", "", nil)
	assert.Equal(t, http.StatusTooManyRequests, w.Code)
	assert.Equal(t, apperr.CodeRateLimited, errorBody(t, w).Code)
	assert.Equal(t, "3600", w.Header().Get("Retry-After"))
}
