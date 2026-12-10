package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"

	"github.com/assessment-platform/api/internal/platform/apperr"
)

// Fail records err and stops the handler chain. Handlers call it and return:
//
//	if err != nil { middleware.Fail(c, err); return }
//
// Errors renders the response.
func Fail(c *gin.Context, err error) {
	_ = c.Error(err)
	c.Abort()
}

// Errors renders the last error recorded with Fail (or c.Error) as
// {"error":{"code","message"}}. 5xx causes are logged; clients only see the
// generic message.
func Errors() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if len(c.Errors) == 0 || c.Writer.Written() {
			return
		}
		writeError(c, c.Errors.Last().Err)
	}
}

func writeError(c *gin.Context, err error) {
	ae := apperr.From(err)
	if ae.Status() >= 500 {
		slog.ErrorContext(c.Request.Context(), "request failed", "code", ae.Code, "err", err)
	}
	c.AbortWithStatusJSON(ae.Status(), ae.ToBody())
}

// Recover turns a panic into a 500 with the standard body and logs the stack.
func Recover() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			p := recover()
			if p == nil {
				return
			}
			if err, ok := p.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(p) // client went away; let net/http handle it
			}
			slog.ErrorContext(c.Request.Context(), "panic in handler",
				"panic", p, "stack", string(debug.Stack()))
			if !c.Writer.Written() {
				c.AbortWithStatusJSON(http.StatusInternalServerError,
					apperr.New(apperr.CodeInternal, "internal server error").ToBody())
			}
		}()
		c.Next()
	}
}

// NotFound is the engine's NoRoute handler.
func NotFound(c *gin.Context) {
	writeError(c, apperr.New(apperr.CodeNotFound, "route not found"))
}

// MethodNotAllowed is the engine's NoMethod handler.
func MethodNotAllowed(c *gin.Context) {
	writeError(c, apperr.New(apperr.CodeMethodNotAllowed, "method not allowed"))
}

// BodyLimit caps request bodies at n bytes. Reading past it fails with
// *http.MaxBytesError, which BindJSON and apperr.From map to 413.
func BodyLimit(n int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, n)
		}
		c.Next()
	}
}

// BindJSON decodes and validates the JSON body into dst. It returns an
// *apperr.Error: payload_too_large, bad_request for malformed JSON, or
// validation_failed with one message per invalid field.
func BindJSON(c *gin.Context, dst any) error {
	err := c.ShouldBindWith(dst, binding.JSON)
	if err == nil {
		return nil
	}
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		return apperr.Wrap(err, apperr.CodePayloadTooLarge, "request body too large")
	}
	var ve validator.ValidationErrors
	if errors.As(err, &ve) {
		fields := make(map[string]string, len(ve))
		for _, fe := range ve {
			fields[jsonFieldPath(fe)] = fieldMessage(fe)
		}
		return apperr.Validation(fields)
	}
	return apperr.Wrap(err, apperr.CodeBadRequest, "request body is not valid JSON for this endpoint")
}

func jsonFieldPath(fe validator.FieldError) string {
	ns := fe.Namespace()
	if i := strings.IndexByte(ns, '.'); i >= 0 {
		ns = ns[i+1:] // drop the root struct name
	}
	return ns
}

func fieldMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "is required"
	case "email":
		return "must be a valid email address"
	case "min", "gte":
		return "must be at least " + fe.Param()
	case "max", "lte":
		return "must be at most " + fe.Param()
	case "oneof":
		return "must be one of: " + fe.Param()
	default:
		return "is invalid (" + fe.Tag() + ")"
	}
}
