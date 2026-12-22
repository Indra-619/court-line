package routes

import (
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"github.com/Indra-619/court-line/backend/internal/handlers"
	"github.com/Indra-619/court-line/backend/internal/middleware"
	"github.com/Indra-619/court-line/backend/pkg/config"
)

// defaultAllowedOrigins are the development-time CORS origins used
// when ALLOWED_ORIGINS is not set.
var defaultAllowedOrigins = []string{"http://localhost:3000", "http://frontend:3000"}

// allowedOrigins reads ALLOWED_ORIGINS (comma-separated). When it is
// set and yields at least one entry, those win; otherwise the dev
// defaults are used. Entries are trimmed and blanks are skipped.
func allowedOrigins() []string {
	raw := os.Getenv("ALLOWED_ORIGINS")
	if strings.TrimSpace(raw) == "" {
		return defaultAllowedOrigins
	}
	var origins []string
	for _, entry := range strings.Split(raw, ",") {
		if o := strings.TrimSpace(entry); o != "" {
			origins = append(origins, o)
		}
	}
	if len(origins) == 0 {
		return defaultAllowedOrigins
	}
	return origins
}

// Deps carries the handler structs wired by main with their
// repositories. Routes only reference these; nothing reaches for a
// global database handle.
type Deps struct {
	Courts   *handlers.CourtHandler
	Bookings *handlers.BookingHandler
	Auth     *handlers.AuthHandler
	Users    *handlers.UserHandler
}

// trustedProxies reads TRUSTED_PROXIES (comma-separated IPs or CIDRs) for
// the reverse proxies allowed to set X-Forwarded-For. When unset it
// returns nil, which means no proxy headers are trusted and ClientIP uses
// the direct peer address. Gin trusts every peer by default, so without
// this a client can send a fresh X-Forwarded-For per request and bypass
// per-IP rate limits.
func trustedProxies() []string {
	var proxies []string
	for _, entry := range strings.Split(os.Getenv("TRUSTED_PROXIES"), ",") {
		if p := strings.TrimSpace(entry); p != "" {
			proxies = append(proxies, p)
		}
	}
	return proxies
}

// maxRequestBody caps request bodies. The API only accepts small JSON
// payloads, so anything larger is rejected before it is buffered.
const maxRequestBody = 1 << 20 // 1 MiB

// bodyLimitMiddleware wraps every request body so reads beyond
// maxRequestBody fail instead of being buffered in memory.
func bodyLimitMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxRequestBody)
		c.Next()
	}
}

// rateLimitWrites applies a per-IP limit to state-changing requests only.
// Reads stay unlimited: the availability calendar polls them. It runs before
// authentication, so anonymous write spam is counted too.
func rateLimitWrites(limit int, window time.Duration) gin.HandlerFunc {
	limited := middleware.RateLimitMiddleware(limit, window)
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodGet {
			c.Next()
			return
		}
		limited(c)
	}
}

// securityHeadersMiddleware sets defensive headers on every API response.
// The API returns JSON only, so a strict CSP that blocks everything is safe.
// HSTS is sent only when cookies are Secure, i.e. when the API is served over HTTPS.
func securityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("Cross-Origin-Resource-Policy", "same-site")
		if config.CookieSecure() {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Next()
	}
}

// SetupRouter configures all routes
func SetupRouter(deps Deps) *gin.Engine {
	r := gin.Default()
	if err := r.SetTrustedProxies(trustedProxies()); err != nil {
		// Fail fast on a malformed TRUSTED_PROXIES rather than run with
		// an unintended trust configuration.
		panic("invalid TRUSTED_PROXIES: " + err.Error())
	}
	r.Use(bodyLimitMiddleware())
	r.Use(securityHeadersMiddleware())

	// CORS configuration
	config := cors.Config{
		AllowOrigins:     allowedOrigins(),
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
	}
	r.Use(cors.New(config))

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "OK"})
	})

	// Auth routes (public)
	auth := r.Group("/auth")
	auth.Use(middleware.RateLimitMiddleware(20, time.Minute))
	{
		auth.GET("/google", deps.Auth.GoogleLogin)
		auth.GET("/google/callback", deps.Auth.GoogleCallback)
		auth.POST("/exchange", deps.Auth.ExchangeToken)
		auth.POST("/refresh", deps.Auth.RefreshToken)
	}

	// Protected auth routes
	authProtected := r.Group("/auth")
	authProtected.Use(middleware.AuthMiddleware())
	{
		authProtected.GET("/me", deps.Auth.GetCurrentUser)
		authProtected.POST("/logout", deps.Auth.Logout)
	}

	// API routes
	api := r.Group("/api")
	{
		// Courts - public read, protected write
		api.GET("/courts", deps.Courts.GetCourts)
		api.GET("/courts/:id", deps.Courts.GetCourtByID)
		api.GET("/courts/:id/bookings", deps.Bookings.GetBookingsByCourtID)

		// Protected court routes (admin only)
		courtsProtected := api.Group("/courts")
		courtsProtected.Use(middleware.AuthMiddleware(), middleware.AdminMiddleware())
		{
			courtsProtected.POST("", deps.Courts.CreateCourt)
			courtsProtected.PUT("/:id", deps.Courts.UpdateCourt)
			courtsProtected.DELETE("/:id", deps.Courts.DeleteCourt)
		}

		// Bookings - all protected
		bookings := api.Group("/bookings")
		bookings.Use(rateLimitWrites(30, time.Minute), middleware.AuthMiddleware())
		{
			bookings.POST("", deps.Bookings.CreateBooking)
			bookings.GET("", deps.Bookings.GetBookings)
			bookings.DELETE("/:id", deps.Bookings.CancelBooking)
		}

		// Admin booking management
		adminBookings := api.Group("/admin/bookings")
		adminBookings.Use(middleware.AuthMiddleware(), middleware.AdminMiddleware())
		{
			adminBookings.GET("", deps.Bookings.GetAllBookings)
			adminBookings.PATCH("/:id/status", deps.Bookings.UpdateBookingStatus)
		}

		// Admin reports and user management
		admin := api.Group("/admin")
		admin.Use(middleware.AuthMiddleware(), middleware.AdminMiddleware())
		{
			admin.GET("/reports/bookings.xlsx", deps.Bookings.ExportReport)
			admin.GET("/users", deps.Users.ListUsers)
			admin.POST("/users", deps.Users.CreateUser)
			admin.PATCH("/users/:id/role", deps.Users.UpdateUserRole)
		}
	}

	return r
}
