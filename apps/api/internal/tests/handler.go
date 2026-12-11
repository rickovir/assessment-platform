package tests

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/assessment-platform/api/internal/middleware"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

// Handler serves the M4 endpoints.
type Handler struct {
	svc *Service
}

// NewHandler builds the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Register mounts M4's routes on the /api/v1 group. auth is
// identity.RequireRecruiter: every M4 path is a recruiter path.
func Register(v1 *gin.RouterGroup, h *Handler, auth gin.HandlerFunc) {
	g := v1.Group("", auth)
	g.GET("/tests", h.ListTests)
	g.POST("/tests", h.CreateTest)
	g.GET("/tests/:id", h.GetTest)
	g.PATCH("/tests/:id", h.UpdateTest)
	g.DELETE("/tests/:id", h.DeleteTest)
	g.PUT("/tests/:id/modules", h.SetModules)
	g.POST("/tests/:id/publish", h.Publish)
	g.GET("/tests/:id/invitations", h.ListInvitations)
	g.POST("/tests/:id/invitations", h.Invite)
	g.POST("/invitations/:id/resend", h.Resend)
}

// ListTests handles GET /tests?status=&cursor=&limit=.
func (h *Handler) ListTests(c *gin.Context) {
	f := TestList{Status: Status(c.Query("status"))}
	cursor, limit, ok := paging(c)
	if !ok {
		return
	}
	if cursor != nil {
		id := TestID(*cursor)
		f.Cursor = &id
	}
	f.Limit = limit
	page, err := h.svc.ListTests(c.Request.Context(), f)
	respond(c, http.StatusOK, page, err)
}

// CreateTest handles POST /tests.
func (h *Handler) CreateTest(c *gin.Context) {
	var req CreateTest
	if err := middleware.BindJSON(c, &req); err != nil {
		middleware.Fail(c, err)
		return
	}
	t, err := h.svc.CreateTest(c.Request.Context(), req)
	respond(c, http.StatusCreated, t, err)
}

// GetTest handles GET /tests/:id.
func (h *Handler) GetTest(c *gin.Context) {
	id, ok := testID(c)
	if !ok {
		return
	}
	t, err := h.svc.GetTest(c.Request.Context(), id)
	respond(c, http.StatusOK, t, err)
}

// UpdateTest handles PATCH /tests/:id.
func (h *Handler) UpdateTest(c *gin.Context) {
	id, ok := testID(c)
	if !ok {
		return
	}
	var req UpdateTest
	if err := middleware.BindJSON(c, &req); err != nil {
		middleware.Fail(c, err)
		return
	}
	t, err := h.svc.UpdateTest(c.Request.Context(), id, req)
	respond(c, http.StatusOK, t, err)
}

// DeleteTest handles DELETE /tests/:id (drafts only).
func (h *Handler) DeleteTest(c *gin.Context) {
	id, ok := testID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteTest(c.Request.Context(), id); err != nil {
		middleware.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// SetModules handles PUT /tests/:id/modules.
func (h *Handler) SetModules(c *gin.Context) {
	id, ok := testID(c)
	if !ok {
		return
	}
	var req SetModules
	if err := middleware.BindJSON(c, &req); err != nil {
		middleware.Fail(c, err)
		return
	}
	t, err := h.svc.SetModules(c.Request.Context(), id, req)
	respond(c, http.StatusOK, t, err)
}

// Publish handles POST /tests/:id/publish.
func (h *Handler) Publish(c *gin.Context) {
	id, ok := testID(c)
	if !ok {
		return
	}
	t, err := h.svc.Publish(c.Request.Context(), id)
	respond(c, http.StatusOK, t, err)
}

// ListInvitations handles GET /tests/:id/invitations?status=&cursor=&limit=.
func (h *Handler) ListInvitations(c *gin.Context) {
	id, ok := testID(c)
	if !ok {
		return
	}
	f := InvitationList{Status: InvitationStatus(c.Query("status"))}
	cursor, limit, ok := paging(c)
	if !ok {
		return
	}
	if cursor != nil {
		iid := InvitationID(*cursor)
		f.Cursor = &iid
	}
	f.Limit = limit
	page, err := h.svc.ListInvitations(c.Request.Context(), id, f)
	respond(c, http.StatusOK, page, err)
}

// Invite handles POST /tests/:id/invitations.
func (h *Handler) Invite(c *gin.Context) {
	id, ok := testID(c)
	if !ok {
		return
	}
	var req Invite
	if err := middleware.BindJSON(c, &req); err != nil {
		middleware.Fail(c, err)
		return
	}
	res, err := h.svc.Invite(c.Request.Context(), id, req)
	respond(c, http.StatusCreated, res, err)
}

// Resend handles POST /invitations/:id/resend. It answers 202: the worker
// sends the email.
func (h *Handler) Resend(c *gin.Context) {
	raw, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.Fail(c, apperr.New(apperr.CodeNotFound, "invitation not found"))
		return
	}
	inv, err := h.svc.Resend(c.Request.Context(), InvitationID(raw))
	respond(c, http.StatusAccepted, inv, err)
}

func respond(c *gin.Context, status int, body any, err error) {
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	c.JSON(status, body)
}

// testID parses :id; a malformed ID is a plain not_found, like an unknown one.
func testID(c *gin.Context) (TestID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.Fail(c, apperr.New(apperr.CodeNotFound, "test not found"))
		return TestID{}, false
	}
	return TestID(id), true
}

// paging reads ?cursor= and ?limit=.
func paging(c *gin.Context) (*uuid.UUID, int, bool) {
	var cursor *uuid.UUID
	if v := c.Query("cursor"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			middleware.Fail(c, apperr.Validation(map[string]string{"cursor": "is invalid"}))
			return nil, 0, false
		}
		cursor = &id
	}
	limit := 0
	if v := c.Query("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > MaxPageSize {
			middleware.Fail(c, apperr.Validation(map[string]string{"limit": "must be between 1 and 100"}))
			return nil, 0, false
		}
		limit = n
	}
	return cursor, limit, true
}
