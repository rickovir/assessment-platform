// Package middleware holds the Gin middleware shared by every module:
// request IDs, access logs, panic recovery, body limits, rate limits and the
// standard error response.
package middleware

import (
	"regexp"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/assessment-platform/api/internal/platform"
)

// HeaderRequestID is read from the client and echoed on every response.
const HeaderRequestID = "X-Request-ID"

var safeRequestID = regexp.MustCompile(`^[A-Za-z0-9._\-]{1,128}$`)

// RequestID reuses a safe client-supplied X-Request-ID or creates a UUID v7,
// echoes it on the response and puts it in the request context for logging.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(HeaderRequestID)
		if !safeRequestID.MatchString(id) {
			id = newID()
		}
		c.Header(HeaderRequestID, id)
		c.Request = c.Request.WithContext(platform.WithRequestID(c.Request.Context(), id))
		c.Next()
	}
}

func newID() string {
	if id, err := uuid.NewV7(); err == nil {
		return id.String()
	}
	return uuid.NewString()
}
