// Package health serves GET /healthz, used by `make dev`, Docker health
// checks and load balancers.
package health

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/assessment-platform/api/internal/platform"
)

// Pinger is the part of the DB pool health needs.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Handler reports whether the API can reach Postgres and River's tables.
type Handler struct {
	db     Pinger
	jobsOK func(ctx context.Context) error
}

// NewHandler builds the handler.
func NewHandler(db *platform.DB) *Handler {
	return &Handler{
		db:     db,
		jobsOK: func(ctx context.Context) error { return platform.CheckJobTables(ctx, db) },
	}
}

// Response matches HealthResponse in packages/api-contract/openapi.yaml.
type Response struct {
	Status string            `json:"status"` // ok | degraded
	Checks map[string]string `json:"checks"` // name -> ok | down
}

// Get handles GET /healthz: 200 when every check passes, 503 otherwise.
func (h *Handler) Get(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	res := Response{Status: "ok", Checks: map[string]string{"db": "ok", "jobs": "ok"}}
	if err := h.db.Ping(ctx); err != nil {
		res.Checks["db"], res.Checks["jobs"] = "down", "down"
	} else if err := h.jobsOK(ctx); err != nil {
		res.Checks["jobs"] = "down"
	}
	code := http.StatusOK
	for _, v := range res.Checks {
		if v != "ok" {
			res.Status, code = "degraded", http.StatusServiceUnavailable
		}
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(code, res)
}
