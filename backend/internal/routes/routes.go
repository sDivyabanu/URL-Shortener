// Package routes registers every HTTP route and its middleware stack.
package routes

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"urlshortener/api"
	"urlshortener/internal/handlers"
	"urlshortener/internal/middleware"
)

// Options configures the router.
type Options struct {
	CORSAllowedOrigins []string
	TrustProxy         bool
	RateAPIPerMin      int
	RateAuthPerMin     int
	RateCreatePerMin   int
	RateRedirectPerMin int
	MaxBodyBytes       int64
}

// New builds the router. ctx bounds background goroutines (rate-limiter janitors).
func New(ctx context.Context, h *handlers.Handler, authn *middleware.Authenticator, log *slog.Logger, o Options) http.Handler {
	if o.MaxBodyBytes <= 0 {
		o.MaxBodyBytes = 1 << 20
	}
	r := chi.NewRouter()
	r.Use(chimw.RequestID)
	if o.TrustProxy {
		// Only honour X-Forwarded-For when running behind a trusted proxy;
		// otherwise clients could spoof their IP to evade rate limits.
		r.Use(chimw.RealIP)
	}
	r.Use(middleware.Logger(log))
	r.Use(chimw.Recoverer)
	r.Use(middleware.SecurityHeaders)
	r.Use(chimw.CleanPath)

	r.Get("/health", h.Health)
	r.Get("/ready", h.Ready)

	apiLimiter := middleware.NewRateLimiter(ctx, "api", o.RateAPIPerMin, log)
	authLimiter := middleware.NewRateLimiter(ctx, "auth", o.RateAuthPerMin, log)
	createLimiter := middleware.NewRateLimiter(ctx, "create", o.RateCreatePerMin, log)
	redirectLimiter := middleware.NewRateLimiter(ctx, "redirect", o.RateRedirectPerMin, log)

	r.Route("/api", func(r chi.Router) {
		r.Use(cors.Handler(cors.Options{
			AllowedOrigins:   o.CORSAllowedOrigins,
			AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
			AllowedHeaders:   []string{"Authorization", "Content-Type", "X-Request-ID"},
			ExposedHeaders:   []string{"Location", "Retry-After", "X-Request-ID"},
			AllowCredentials: true,
			MaxAge:           600,
		}))
		r.Use(middleware.BodyLimit(o.MaxBodyBytes))
		r.Use(chimw.Timeout(15 * time.Second))
		r.Use(apiLimiter.Handler)

		r.Get("/docs", api.SwaggerUI)
		r.Get("/openapi.yaml", api.Spec)

		r.Route("/v1", func(r chi.Router) {
			r.Use(middleware.NoStore)

			r.Route("/auth", func(r chi.Router) {
				r.With(authLimiter.Handler).Post("/register", h.Register)
				r.With(authLimiter.Handler).Post("/login", h.Login)
				r.With(authLimiter.Handler).Post("/refresh", h.Refresh)
				r.With(authn.Optional).Post("/logout", h.Logout)
				r.Group(func(r chi.Router) {
					r.Use(authn.Required)
					r.Get("/me", h.Me)
					r.Patch("/me", h.UpdateMe)
					r.With(authLimiter.Handler).Put("/password", h.ChangePassword)
				})
			})

			r.Route("/urls", func(r chi.Router) {
				r.With(authn.Optional, createLimiter.Handler).Post("/", h.CreateURL)
				r.Group(func(r chi.Router) {
					r.Use(authn.Required)
					r.Get("/", h.ListURLs)
					r.Get("/{id}", h.GetURL)
					r.Put("/{id}", h.UpdateURL)
					r.Delete("/{id}", h.DeleteURL)
				})
			})

			r.Route("/analytics", func(r chi.Router) {
				r.Use(authn.Required)
				r.Get("/overview", h.AnalyticsOverview)
				r.Get("/urls/{id}", h.URLAnalytics)
				r.Get("/urls/{id}/clicks", h.URLClicks)
			})

			r.Get("/qr/{code}", h.QRCode)
			r.Get("/public/stats/{code}", h.PublicStats)
		})
	})

	r.With(redirectLimiter.Handler).Get("/{shortCode}", h.Redirect)
	return r
}
