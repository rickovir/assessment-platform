package results

import (
	"bytes"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/assessment-platform/api/internal/middleware"
	"github.com/assessment-platform/api/internal/platform/apperr"
	"github.com/assessment-platform/api/internal/runner"
	"github.com/assessment-platform/api/internal/tests"
)

// Handler serves M7's recruiter paths.
type Handler struct {
	svc *Service
}

// NewHandler builds the handler.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// Register mounts M7's routes on the /api/v1 group. auth is
// identity.RequireRecruiter.
func Register(v1 *gin.RouterGroup, h *Handler, auth gin.HandlerFunc) {
	g := v1.Group("", auth)
	g.GET("/tests/:id/results", h.Results)
	g.GET("/tests/:id/export.csv", h.Export)
	g.GET("/attempts/:id", h.Attempt)
	g.GET("/attempts/:id/review", h.Review)
	g.PUT("/attempts/:id/review", h.SaveReview)
}

// Results handles GET /tests/:id/results?sort=&order=&status=&passed=&q=.
func (h *Handler) Results(c *gin.Context) {
	id, q, ok := listRequest(c)
	if !ok {
		return
	}
	list, err := h.svc.Results(c.Request.Context(), id, q)
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

// Export handles GET /tests/:id/export.csv with the list's query.
func (h *Handler) Export(c *gin.Context) {
	id, q, ok := listRequest(c)
	if !ok {
		return
	}
	list, err := h.svc.Results(c.Request.Context(), id, q)
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	var buf bytes.Buffer
	if err := WriteCSV(&buf, list); err != nil {
		middleware.Fail(c, err)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="`+fileName(list.Test.Name)+`-results.csv"`)
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "text/csv; charset=utf-8", buf.Bytes())
}

// Attempt handles GET /attempts/:id.
func (h *Handler) Attempt(c *gin.Context) {
	id, ok := attemptID(c)
	if !ok {
		return
	}
	d, err := h.svc.Attempt(c.Request.Context(), id)
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, d)
}

// Review handles GET /attempts/:id/review.
func (h *Handler) Review(c *gin.Context) {
	id, ok := attemptID(c)
	if !ok {
		return
	}
	rv, err := h.svc.Review(c.Request.Context(), id)
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, rv)
}

// SaveReview handles PUT /attempts/:id/review.
func (h *Handler) SaveReview(c *gin.Context) {
	id, ok := attemptID(c)
	if !ok {
		return
	}
	var req SaveReview
	if err := middleware.BindJSON(c, &req); err != nil {
		middleware.Fail(c, err)
		return
	}
	rv, err := h.svc.SaveReview(c.Request.Context(), id, req)
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, rv)
}

// listRequest reads :id and the list's query string.
func listRequest(c *gin.Context) (tests.TestID, ResultsQuery, bool) {
	raw, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.Fail(c, apperr.New(apperr.CodeNotFound, "test not found"))
		return tests.TestID{}, ResultsQuery{}, false
	}
	q := ResultsQuery{
		Sort:   SortKey(c.Query("sort")),
		Status: runner.AttemptStatus(c.Query("status")),
		Search: c.Query("q"),
	}
	fields := map[string]string{}
	switch c.Query("order") {
	case "":
		q.Desc = q.Sort == "" || q.Sort == SortScore || q.Sort == SortRating || q.Sort == SortFlags
	case "asc":
	case "desc":
		q.Desc = true
	default:
		fields["order"] = "must be asc or desc"
	}
	switch c.Query("passed") {
	case "":
	case "true":
		q.Passed = ptr(true)
	case "false":
		q.Passed = ptr(false)
	default:
		fields["passed"] = "must be true or false"
	}
	if len(fields) > 0 {
		middleware.Fail(c, apperr.Validation(fields))
		return tests.TestID{}, ResultsQuery{}, false
	}
	return tests.TestID(raw), q, true
}

// attemptID parses :id; a malformed ID is a plain not_found.
func attemptID(c *gin.Context) (runner.AttemptID, bool) {
	raw, err := uuid.Parse(c.Param("id"))
	if err != nil {
		middleware.Fail(c, apperr.New(apperr.CodeNotFound, "attempt not found"))
		return runner.AttemptID{}, false
	}
	return runner.AttemptID(raw), true
}

var unsafeName = regexp.MustCompile(`[^a-z0-9]+`)

// fileName turns a test name into a safe file name.
func fileName(name string) string {
	s := strings.Trim(unsafeName.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if s == "" {
		return "test"
	}
	if len(s) > 60 {
		s = strings.TrimRight(s[:60], "-")
	}
	return s
}

func ptr[T any](v T) *T { return &v }
