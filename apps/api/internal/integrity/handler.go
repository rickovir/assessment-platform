package integrity

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/assessment-platform/api/internal/middleware"
	"github.com/assessment-platform/api/internal/runner"
)

// Handler serves M8's candidate path. It is public in openapi.yaml
// (security: []): M5's attempt cookie authenticates the candidate.
type Handler struct {
	svc *Service
}

// NewHandler builds the handler.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Register mounts M8's routes on the /api/v1 group. candidate is M5's
// cookie middleware (runner.Handler.RequireCandidate): it scopes the
// request to the attempt's company and sets the attempt runner.CandidateAttempt
// reads.
func Register(v1 *gin.RouterGroup, h *Handler, candidate gin.HandlerFunc) {
	c := v1.Group("/c", candidate)
	// The runner sends a batch every 10 s and on page hide: 1 a second with
	// a burst of 10 leaves room for retries after a reconnect.
	c.POST("/integrity-events", middleware.RateLimit(runner.ByAttempt, time.Second, 10), h.Record)
}

// Record handles POST /c/integrity-events.
func (h *Handler) Record(c *gin.Context) {
	var in RecordBatch
	if err := middleware.BindJSON(c, &in); err != nil {
		middleware.Fail(c, err)
		return
	}
	out, err := h.svc.Record(c.Request.Context(), runner.CandidateAttempt(c), in)
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}
