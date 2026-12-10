package health

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakePinger struct{ err error }

func (f fakePinger) Ping(context.Context) error { return f.err }

func get(t *testing.T, h *Handler) (int, Response) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/healthz", h.Get)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	var res Response
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
	return w.Code, res
}

func TestHealth(t *testing.T) {
	ok := func(context.Context) error { return nil }
	down := func(context.Context) error { return errors.New("missing") }

	code, res := get(t, &Handler{db: fakePinger{}, jobsOK: ok})
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, Response{Status: "ok", Checks: map[string]string{"db": "ok", "jobs": "ok"}}, res)

	code, res = get(t, &Handler{db: fakePinger{}, jobsOK: down})
	assert.Equal(t, http.StatusServiceUnavailable, code)
	assert.Equal(t, "degraded", res.Status)
	assert.Equal(t, "down", res.Checks["jobs"])

	code, res = get(t, &Handler{db: fakePinger{err: errors.New("conn refused")}, jobsOK: ok})
	assert.Equal(t, http.StatusServiceUnavailable, code)
	assert.Equal(t, map[string]string{"db": "down", "jobs": "down"}, res.Checks)
}
