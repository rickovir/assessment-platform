package library

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/assessment-platform/api/internal/middleware"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

// Handler serves the M3 endpoints.
type Handler struct {
	svc *Service
}

// NewHandler builds the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Register mounts M3's routes on the /api/v1 group. auth is
// identity.RequireRecruiter: every M3 path is a recruiter path.
func Register(v1 *gin.RouterGroup, h *Handler, auth gin.HandlerFunc) {
	g := v1.Group("", auth)
	g.GET("/languages", h.ListLanguages)

	g.GET("/modules", h.ListModules)
	g.POST("/modules", h.CreateModule)
	g.GET("/modules/:id", h.GetModule)
	g.PATCH("/modules/:id", h.UpdateModule)
	g.DELETE("/modules/:id", h.ArchiveModule)
	g.POST("/modules/:id/copy", h.CopyModule)
	g.GET("/modules/:id/questions", h.ListQuestions)
	g.POST("/modules/:id/questions", h.CreateQuestion)

	g.GET("/questions/:id", h.GetQuestion)
	g.PATCH("/questions/:id", h.UpdateQuestion)
	g.DELETE("/questions/:id", h.DeleteQuestion)
	g.PUT("/questions/:id/test-cases", h.ReplaceTestCases)
	g.POST("/questions/:id/verify", h.VerifyQuestion)
}

type listResponse[T any] struct {
	Items []T `json:"items"`
}

// ListLanguages handles GET /languages.
func (h *Handler) ListLanguages(c *gin.Context) {
	langs, err := h.svc.Languages(c.Request.Context())
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, listResponse[Language]{Items: langs})
}

// ListModules handles GET /modules?type=&tag=&q=&archived=&cursor=&limit=.
func (h *Handler) ListModules(c *gin.Context) {
	f := ModuleList{
		Type:            ModuleType(c.Query("type")),
		Tag:             c.Query("tag"),
		Query:           c.Query("q"),
		IncludeArchived: c.Query("archived") == "true",
	}
	if v := c.Query("cursor"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			middleware.Fail(c, apperr.Validation(map[string]string{"cursor": "is invalid"}))
			return
		}
		mid := ModuleID(id)
		f.Cursor = &mid
	}
	if v := c.Query("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > MaxPageSize {
			middleware.Fail(c, apperr.Validation(map[string]string{"limit": "must be between 1 and 100"}))
			return
		}
		f.Limit = n
	}
	page, err := h.svc.ListModules(c.Request.Context(), f)
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, page)
}

// CreateModule handles POST /modules.
func (h *Handler) CreateModule(c *gin.Context) {
	var req CreateModule
	if err := middleware.BindJSON(c, &req); err != nil {
		middleware.Fail(c, err)
		return
	}
	m, err := h.svc.CreateModule(c.Request.Context(), req)
	respond(c, http.StatusCreated, m, err)
}

// GetModule handles GET /modules/:id.
func (h *Handler) GetModule(c *gin.Context) {
	id, ok := moduleID(c)
	if !ok {
		return
	}
	m, err := h.svc.GetModule(c.Request.Context(), id)
	respond(c, http.StatusOK, m, err)
}

// UpdateModule handles PATCH /modules/:id.
func (h *Handler) UpdateModule(c *gin.Context) {
	id, ok := moduleID(c)
	if !ok {
		return
	}
	var req UpdateModule
	if err := middleware.BindJSON(c, &req); err != nil {
		middleware.Fail(c, err)
		return
	}
	m, err := h.svc.UpdateModule(c.Request.Context(), id, req)
	respond(c, http.StatusOK, m, err)
}

// ArchiveModule handles DELETE /modules/:id.
func (h *Handler) ArchiveModule(c *gin.Context) {
	id, ok := moduleID(c)
	if !ok {
		return
	}
	if err := h.svc.ArchiveModule(c.Request.Context(), id); err != nil {
		middleware.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// CopyModule handles POST /modules/:id/copy.
func (h *Handler) CopyModule(c *gin.Context) {
	id, ok := moduleID(c)
	if !ok {
		return
	}
	m, err := h.svc.CopyModule(c.Request.Context(), id)
	respond(c, http.StatusCreated, m, err)
}

// ListQuestions handles GET /modules/:id/questions.
func (h *Handler) ListQuestions(c *gin.Context) {
	id, ok := moduleID(c)
	if !ok {
		return
	}
	qs, err := h.svc.ListQuestions(c.Request.Context(), id)
	respond(c, http.StatusOK, listResponse[Question]{Items: qs}, err)
}

// CreateQuestion handles POST /modules/:id/questions.
func (h *Handler) CreateQuestion(c *gin.Context) {
	id, ok := moduleID(c)
	if !ok {
		return
	}
	var req QuestionInput
	if err := middleware.BindJSON(c, &req); err != nil {
		middleware.Fail(c, err)
		return
	}
	q, err := h.svc.CreateQuestion(c.Request.Context(), id, req)
	respond(c, http.StatusCreated, q, err)
}

// GetQuestion handles GET /questions/:id.
func (h *Handler) GetQuestion(c *gin.Context) {
	id, ok := questionID(c)
	if !ok {
		return
	}
	q, err := h.svc.GetQuestion(c.Request.Context(), id)
	respond(c, http.StatusOK, q, err)
}

// UpdateQuestion handles PATCH /questions/:id.
func (h *Handler) UpdateQuestion(c *gin.Context) {
	id, ok := questionID(c)
	if !ok {
		return
	}
	var req QuestionInput
	if err := middleware.BindJSON(c, &req); err != nil {
		middleware.Fail(c, err)
		return
	}
	q, err := h.svc.UpdateQuestion(c.Request.Context(), id, req)
	respond(c, http.StatusOK, q, err)
}

// DeleteQuestion handles DELETE /questions/:id.
func (h *Handler) DeleteQuestion(c *gin.Context) {
	id, ok := questionID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteQuestion(c.Request.Context(), id); err != nil {
		middleware.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ReplaceTestCases handles PUT /questions/:id/test-cases.
func (h *Handler) ReplaceTestCases(c *gin.Context) {
	id, ok := questionID(c)
	if !ok {
		return
	}
	var req ReplaceTestCases
	if err := middleware.BindJSON(c, &req); err != nil {
		middleware.Fail(c, err)
		return
	}
	q, err := h.svc.ReplaceTestCases(c.Request.Context(), id, req)
	respond(c, http.StatusOK, q, err)
}

// VerifyQuestion handles POST /questions/:id/verify. It answers 202: the
// worker runs the reference solution, and GET /questions/:id shows the
// result once verification.status leaves pending.
func (h *Handler) VerifyQuestion(c *gin.Context) {
	id, ok := questionID(c)
	if !ok {
		return
	}
	q, err := h.svc.Verify(c.Request.Context(), id)
	respond(c, http.StatusAccepted, q, err)
}

func respond(c *gin.Context, status int, body any, err error) {
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	c.JSON(status, body)
}

// moduleID parses :id; a malformed ID is a plain not_found, like an unknown one.
func moduleID(c *gin.Context) (ModuleID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.Fail(c, apperr.New(apperr.CodeNotFound, "module not found"))
		return ModuleID{}, false
	}
	return ModuleID(id), true
}

func questionID(c *gin.Context) (QuestionID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.Fail(c, apperr.New(apperr.CodeNotFound, "question not found"))
		return QuestionID{}, false
	}
	return QuestionID(id), true
}
