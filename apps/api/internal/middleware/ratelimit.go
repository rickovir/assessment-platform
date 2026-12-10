package middleware

import (
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"

	"github.com/assessment-platform/api/internal/platform/apperr"
)

// KeyFunc picks the bucket a request counts against.
type KeyFunc func(c *gin.Context) string

// ByIP limits per client IP (honours TRUSTED_PROXIES via gin's ClientIP).
func ByIP(c *gin.Context) string { return c.ClientIP() }

// RateLimit allows burst requests at once and then one every `every` per
// key. Over-limit requests get 429 rate_limited with Retry-After.
//
// Buckets live in this process's memory, so limits are per API instance.
// That is enough for one or two instances; move to Postgres or Redis if the
// API scales out further.
//
//	r.POST("/auth/login", middleware.RateLimit(middleware.ByIP, 6*time.Second, 10), h.Login)
func RateLimit(key KeyFunc, every time.Duration, burst int) gin.HandlerFunc {
	s := &limiterStore{limit: rate.Every(every), burst: burst, idle: 10 * time.Minute, buckets: map[string]*bucket{}}
	return func(c *gin.Context) {
		now := time.Now()
		r := s.get(key(c), now).ReserveN(now, 1)
		if !r.OK() {
			tooMany(c, every)
			return
		}
		if d := r.DelayFrom(now); d > 0 {
			r.CancelAt(now)
			tooMany(c, d)
			return
		}
		c.Next()
	}
}

func tooMany(c *gin.Context, wait time.Duration) {
	c.Header("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
	Fail(c, apperr.New(apperr.CodeRateLimited, "too many requests, retry later"))
}

type bucket struct {
	lim      *rate.Limiter
	lastSeen time.Time
}

type limiterStore struct {
	mu        sync.Mutex
	limit     rate.Limit
	burst     int
	idle      time.Duration
	buckets   map[string]*bucket
	lastSweep time.Time
}

func (s *limiterStore) get(key string, now time.Time) *rate.Limiter {
	s.mu.Lock()
	defer s.mu.Unlock()
	if now.Sub(s.lastSweep) > s.idle {
		for k, b := range s.buckets {
			if now.Sub(b.lastSeen) > s.idle {
				delete(s.buckets, k)
			}
		}
		s.lastSweep = now
	}
	b, ok := s.buckets[key]
	if !ok {
		b = &bucket{lim: rate.NewLimiter(s.limit, s.burst)}
		s.buckets[key] = b
	}
	b.lastSeen = now
	return b.lim
}
