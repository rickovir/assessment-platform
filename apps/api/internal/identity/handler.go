package identity

import (
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/assessment-platform/api/internal/middleware"
	"github.com/assessment-platform/api/internal/platform/apperr"
)

// Cookie names and paths. The access cookie goes to every path so the web
// app's server components can forward it; the refresh cookie only reaches
// the auth endpoints.
const (
	AccessCookie  = "ap_access"
	RefreshCookie = "ap_refresh"
	refreshPath   = "/api/v1/auth"
)

// LoginRateEvery and LoginRateBurst allow 10 sign-in attempts per minute per IP.
const (
	LoginRateEvery = 6 * time.Second
	LoginRateBurst = 10
)

// Handler serves the M1 endpoints.
type Handler struct {
	svc          *Service
	cookieSecure bool
}

// NewHandler builds the handler. cookieSecure marks cookies HTTPS-only.
func NewHandler(svc *Service, cookieSecure bool) *Handler {
	return &Handler{svc: svc, cookieSecure: cookieSecure}
}

// Register mounts M1's routes on the /api/v1 group.
func Register(v1 *gin.RouterGroup, h *Handler) {
	auth := v1.Group("/auth", noStore)
	auth.POST("/login", middleware.RateLimit(middleware.ByIP, LoginRateEvery, LoginRateBurst), h.Login)
	auth.POST("/refresh", h.Refresh)
	auth.POST("/logout", h.Logout)
	v1.GET("/me", noStore, RequireRecruiter(h.svc), h.Me)
}

// Login handles POST /auth/login.
func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := middleware.BindJSON(c, &req); err != nil {
		middleware.Fail(c, err)
		return
	}
	sess, err := h.svc.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	h.writeSession(c, sess)
}

// Refresh handles POST /auth/refresh.
func (h *Handler) Refresh(c *gin.Context) {
	token, _ := c.Cookie(RefreshCookie)
	sess, err := h.svc.Refresh(c.Request.Context(), token)
	if err != nil {
		if apperr.Is(err, apperr.CodeUnauthorized) {
			h.clearCookies(c)
		}
		middleware.Fail(c, err)
		return
	}
	h.writeSession(c, sess)
}

// Logout handles POST /auth/logout.
func (h *Handler) Logout(c *gin.Context) {
	token, _ := c.Cookie(RefreshCookie)
	if err := h.svc.Logout(c.Request.Context(), token); err != nil {
		middleware.Fail(c, err)
		return
	}
	h.clearCookies(c)
	c.Status(http.StatusNoContent)
}

// Me handles GET /me.
func (h *Handler) Me(c *gin.Context) {
	me, err := h.svc.Me(c.Request.Context())
	if err != nil {
		middleware.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, me)
}

func (h *Handler) writeSession(c *gin.Context, s Session) {
	now := h.svc.now()
	h.setCookie(c, AccessCookie, s.AccessToken, "/", s.AccessExpiresAt.Sub(now))
	h.setCookie(c, RefreshCookie, s.RefreshToken, refreshPath, s.RefreshExpiresAt.Sub(now))
	c.JSON(http.StatusOK, SessionResponse{
		AccessToken: s.AccessToken,
		TokenType:   "Bearer",
		ExpiresIn:   int(math.Round(s.AccessExpiresAt.Sub(now).Seconds())),
		User:        s.User,
		Company:     s.Company,
	})
}

func (h *Handler) clearCookies(c *gin.Context) {
	h.setCookie(c, AccessCookie, "", "/", -1)
	h.setCookie(c, RefreshCookie, "", refreshPath, -1)
}

// setCookie writes an httpOnly, SameSite=Lax cookie. maxAge < 0 deletes it.
func (h *Handler) setCookie(c *gin.Context, name, value, path string, maxAge time.Duration) {
	secs := -1
	if maxAge >= 0 {
		secs = max(int(maxAge.Seconds()), 1)
	}
	// Secure is off only in dev and test (COOKIE_SECURE), where the app runs on http://localhost.
	http.SetCookie(c.Writer, &http.Cookie{ //nolint:gosec // G124: Secure comes from config
		Name:     name,
		Value:    value,
		Path:     path,
		MaxAge:   secs,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func noStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Next()
}

// RequireRecruiter authenticates the request and scopes it to the
// recruiter's company. The access token comes from the Authorization
// Bearer header or, failing that, the ap_access cookie. Every route of
// M3 to M8 that a recruiter calls goes behind it:
//
//	g := v1.Group("", identity.RequireRecruiter(svc))
//
// Repositories then read the company with CompanyFromContext.
func RequireRecruiter(svc *Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		token := bearerToken(c.GetHeader("Authorization"))
		if token == "" {
			token, _ = c.Cookie(AccessCookie)
		}
		if token == "" {
			middleware.Fail(c, apperr.New(apperr.CodeUnauthorized, "sign in required"))
			return
		}
		p, err := svc.Authenticate(token)
		if err != nil {
			middleware.Fail(c, err)
			return
		}
		c.Request = c.Request.WithContext(WithPrincipal(c.Request.Context(), p))
		c.Next()
	}
}

func bearerToken(h string) string {
	scheme, token, ok := strings.Cut(h, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}
