// Package handlers contains the HTTP handlers. Handlers only translate between
// HTTP and the service layer; all business rules live in internal/services.
package handlers

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"urlshortener/internal/apperror"
	"urlshortener/internal/httpx"
	"urlshortener/internal/middleware"
	"urlshortener/internal/services"
)

// CookieConfig controls the refresh-token cookie.
type CookieConfig struct {
	Secure bool
	Domain string
}

// Deps holds handler dependencies.
type Deps struct {
	Auth        *services.AuthService
	URLs        *services.URLService
	Redirects   *services.RedirectService
	Analytics   *services.AnalyticsService
	Log         *slog.Logger
	Cookie      CookieConfig
	FrontendURL string
	// Readiness checks keyed by component name ("postgres", "redis").
	Checks map[string]Check
	// RequiredChecks must pass for /ready to return 200.
	RequiredChecks map[string]bool
}

// Handler implements all HTTP endpoints.
type Handler struct {
	Deps
	started time.Time
}

// New creates a Handler.
func New(d Deps) *Handler { return &Handler{Deps: d, started: time.Now()} }

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	httpx.Error(w, r, h.Log, err)
}

func pathUUID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, apperror.ErrNotFound
	}
	return id, nil
}

func queryInt(r *http.Request, key string, def int) int {
	if v, err := strconv.Atoi(r.URL.Query().Get(key)); err == nil {
		return v
	}
	return def
}

func mustUser(r *http.Request) (uuid.UUID, error) {
	id, ok := middleware.UserID(r.Context())
	if !ok {
		return uuid.Nil, apperror.ErrUnauthorized
	}
	return id, nil
}
