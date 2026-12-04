package handlers

import (
	"context"
	"net/http"
	"time"

	"urlshortener/internal/httpx"
)

// Check is a readiness probe for one dependency.
type Check func(ctx context.Context) error

// Health handles GET /health: liveness only, no dependency checks.
func (h *Handler) Health(w http.ResponseWriter, _ *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"uptime": time.Since(h.started).Round(time.Second).String(),
	})
}

// Ready handles GET /ready. PostgreSQL is required; Redis is optional because
// redirects fall back to the database, so a Redis outage reports "degraded".
func (h *Handler) Ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	components := map[string]string{}
	status, code := "ready", http.StatusOK
	for name, check := range h.Checks {
		if err := check(ctx); err != nil {
			components[name] = "down"
			if h.RequiredChecks[name] {
				status, code = "not_ready", http.StatusServiceUnavailable
			} else if status == "ready" {
				status = "degraded"
			}
			continue
		}
		components[name] = "up"
	}
	httpx.JSON(w, code, map[string]any{"status": status, "components": components})
}
