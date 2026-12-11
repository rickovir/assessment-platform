package grading

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/assessment-platform/api/internal/middleware"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

// Handler serves M6's recruiter endpoint. Candidates reach submissions
// through M5's /c/ paths, which call Submissions.
type Handler struct {
	svc *Service
}

// NewHandler builds the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Register mounts M6's routes on the /api/v1 group. auth is
// identity.RequireRecruiter.
func Register(v1 *gin.RouterGroup, h *Handler, auth gin.HandlerFunc) {
	g := v1.Group("", auth)
	g.POST("/code-submissions/:id/regrade", h.Regrade)
}

// Regrade handles POST /code-submissions/:id/regrade.
func (h *Handler) Regrade(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.Fail(c, apperr.New(apperr.CodeNotFound, "submission not found"))
		return
	}
	sub, err := h.svc.Regrade(c.Request.Context(), SubmissionID(id))
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	c.JSON(http.StatusAccepted, sub)
}
