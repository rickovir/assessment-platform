package runner

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/assessment-platform/api/internal/grading"
	"github.com/assessment-platform/api/internal/library"
	"github.com/assessment-platform/api/internal/middleware"
	"github.com/assessment-platform/api/internal/platform/apperr"
	"github.com/assessment-platform/api/internal/tests"
)

// IdempotencyHeader carries a client key that makes a candidate write safe
// to retry: the first successful response is stored and replayed.
const IdempotencyHeader = "Idempotency-Key"

// Handler serves the candidate paths under /api/v1/c. They are public in
// openapi.yaml (security: []): the link token, then the attempt-session
// cookie, authenticate the candidate.
type Handler struct {
	svc          *Service
	cookieSecure bool
}

// NewHandler builds the handler; cookieSecure marks the cookie Secure.
func NewHandler(svc *Service, cookieSecure bool) *Handler {
	return &Handler{svc: svc, cookieSecure: cookieSecure}
}

// Register mounts M5's routes on the /api/v1 group.
func Register(v1 *gin.RouterGroup, h *Handler) {
	c := v1.Group("/c")
	c.GET("/:token", h.Open)

	auth := c.Group("", h.RequireCandidate)
	auth.GET("/attempt", h.State)
	auth.POST("/modules/:id/start", h.idempotent(h.StartModule))
	auth.GET("/modules/:id", h.Module)
	auth.POST("/modules/:id/submit", h.idempotent(h.SubmitModule))
	// Autosave: at most 2 per second per attempt (burst 4).
	auth.PUT("/answers/:questionId", middleware.RateLimit(ByAttempt, 500*time.Millisecond, 4), h.idempotent(h.SaveAnswer))
	auth.POST("/questions/:questionId/run", h.idempotent(h.Run))
	auth.POST("/questions/:questionId/submit-code", h.idempotent(h.SubmitCode))
	auth.GET("/submissions/:id", h.Submission)
	auth.POST("/finish", h.idempotent(h.Finish))
}

// ByAttempt keys a rate limit by the candidate's attempt (after
// RequireCandidate), or by client IP when there is none.
func ByAttempt(c *gin.Context) string {
	id, _ := c.Get(attemptKeyName)
	if a, ok := id.(AttemptID); ok {
		return a.String()
	}
	return c.ClientIP()
}

const attemptKeyName = "runner.attempt"

// CandidateAttempt is the attempt RequireCandidate authenticated; the zero
// ID when the request did not pass through it.
func CandidateAttempt(c *gin.Context) AttemptID { return attemptOf(c) }

func attemptOf(c *gin.Context) AttemptID {
	id, _ := c.Get(attemptKeyName)
	a, _ := id.(AttemptID)
	return a
}

// RequireCandidate checks the attempt-session cookie and scopes the request
// to the attempt's company (identity.WithCompany). Other modules mount their
// candidate paths under /c behind it (M8) and read the attempt with
// CandidateAttempt.
func (h *Handler) RequireCandidate(c *gin.Context) {
	cookie, err := c.Cookie(SessionCookie)
	if err != nil || cookie == "" {
		middleware.Fail(c, apperr.New(apperr.CodeUnauthorized, "open your test link again"))
		return
	}
	ctx, id, err := h.svc.Authenticate(c.Request.Context(), cookie)
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	c.Request = c.Request.WithContext(ctx)
	c.Set(attemptKeyName, id)
	c.Next()
}

// Open handles GET /c/{token}: resolves the link, sets the cookie and
// returns the session.
func (h *Handler) Open(c *gin.Context) {
	sess, cookie, expires, err := h.svc.Open(c.Request.Context(), c.Param("token"))
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{ //nolint:gosec // G124: Secure comes from config
		Name:     SessionCookie,
		Value:    cookie,
		Path:     SessionCookiePath,
		Expires:  expires,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, sess)
}

// State handles GET /c/attempt.
func (h *Handler) State(c *gin.Context) {
	st, err := h.svc.State(c.Request.Context(), attemptOf(c))
	respond(c, http.StatusOK, st, err)
}

// Module handles GET /c/modules/{id}.
func (h *Handler) Module(c *gin.Context) {
	id, ok := pathUUID(c, "id", errNoModule)
	if !ok {
		return
	}
	run, err := h.svc.Module(c.Request.Context(), attemptOf(c), tests.TestModuleID(id))
	respond(c, http.StatusOK, run, err)
}

// StartModule handles POST /c/modules/{id}/start.
func (h *Handler) StartModule(c *gin.Context) (int, any, error) {
	id, err := parseUUID(c.Param("id"), errNoModule)
	if err != nil {
		return 0, nil, err
	}
	run, err := h.svc.StartModule(c.Request.Context(), attemptOf(c), tests.TestModuleID(id))
	return http.StatusOK, run, err
}

// SubmitModule handles POST /c/modules/{id}/submit.
func (h *Handler) SubmitModule(c *gin.Context) (int, any, error) {
	id, err := parseUUID(c.Param("id"), errNoModule)
	if err != nil {
		return 0, nil, err
	}
	st, err := h.svc.SubmitModule(c.Request.Context(), attemptOf(c), tests.TestModuleID(id))
	return http.StatusOK, st, err
}

// SaveAnswer handles PUT /c/answers/{questionId}.
func (h *Handler) SaveAnswer(c *gin.Context) (int, any, error) {
	qid, err := parseUUID(c.Param("questionId"), errNoQuestion)
	if err != nil {
		return 0, nil, err
	}
	var in SaveAnswer
	if err := middleware.BindJSON(c, &in); err != nil {
		return 0, nil, err
	}
	a, err := h.svc.SaveAnswer(c.Request.Context(), attemptOf(c), library.QuestionID(qid), in)
	return http.StatusOK, a, err
}

// Run handles POST /c/questions/{questionId}/run.
func (h *Handler) Run(c *gin.Context) (int, any, error) {
	return h.code(c, h.svc.RunCode)
}

// SubmitCode handles POST /c/questions/{questionId}/submit-code.
func (h *Handler) SubmitCode(c *gin.Context) (int, any, error) {
	return h.code(c, h.svc.SubmitCode)
}

type codeFunc func(ctx context.Context, id AttemptID, qid library.QuestionID, in CodeRequest) (grading.Submission, error)

func (h *Handler) code(c *gin.Context, fn codeFunc) (int, any, error) {
	qid, err := parseUUID(c.Param("questionId"), errNoQuestion)
	if err != nil {
		return 0, nil, err
	}
	var in CodeRequest
	if err := middleware.BindJSON(c, &in); err != nil {
		return 0, nil, err
	}
	sub, err := fn(c.Request.Context(), attemptOf(c), library.QuestionID(qid), in)
	return http.StatusAccepted, sub, err
}

// Submission handles GET /c/submissions/{id} (polled every 2 s).
func (h *Handler) Submission(c *gin.Context) {
	id, ok := pathUUID(c, "id", errNoSubmission)
	if !ok {
		return
	}
	sub, err := h.svc.Submission(c.Request.Context(), attemptOf(c), grading.SubmissionID(id))
	c.Header("Cache-Control", "no-store")
	respond(c, http.StatusOK, sub, err)
}

// Finish handles POST /c/finish.
func (h *Handler) Finish(c *gin.Context) (int, any, error) {
	st, err := h.svc.Finish(c.Request.Context(), attemptOf(c))
	return http.StatusOK, st, err
}

// writeFunc is a candidate write: it returns the status and body to send.
type writeFunc func(c *gin.Context) (int, any, error)

// idempotent replays the stored response when the request carries an
// Idempotency-Key that already succeeded for this attempt, and stores the
// response of a new success. Failures are not stored, so a retry of a
// rate-limited or failed write runs again.
func (h *Handler) idempotent(fn writeFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		key := c.GetHeader(IdempotencyHeader)
		if len(key) > 200 {
			middleware.Fail(c, apperr.Validation(map[string]string{IdempotencyHeader: "must be at most 200 characters"}))
			return
		}
		if key != "" {
			stored, ok, err := h.svc.repo.GetIdempotent(ctx, attemptOf(c), key)
			if err != nil {
				middleware.Fail(c, err)
				return
			}
			if ok {
				c.Header("Idempotent-Replayed", "true")
				c.Data(stored.Status, "application/json; charset=utf-8", stored.Body)
				return
			}
		}
		status, body, err := fn(c)
		if err != nil {
			middleware.Fail(c, err)
			return
		}
		raw, err := json.Marshal(body)
		if err != nil {
			middleware.Fail(c, err)
			return
		}
		if key != "" {
			if err := h.svc.repo.SaveIdempotent(ctx, attemptOf(c), key, StoredResponse{Status: status, Body: raw}); err != nil {
				middleware.Fail(c, err)
				return
			}
		}
		c.Data(status, "application/json; charset=utf-8", raw)
	}
}

func respond(c *gin.Context, status int, body any, err error) {
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	c.JSON(status, body)
}

func parseUUID(s string, notFound error) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.UUID{}, notFound
	}
	return id, nil
}

func pathUUID(c *gin.Context, name string, notFound error) (uuid.UUID, bool) {
	id, err := parseUUID(c.Param(name), notFound)
	if err != nil {
		middleware.Fail(c, err)
		return id, false
	}
	return id, true
}
