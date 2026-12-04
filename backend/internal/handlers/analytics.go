package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"urlshortener/internal/httpx"
)

// AnalyticsOverview handles GET /api/v1/analytics/overview?days=30.
func (h *Handler) AnalyticsOverview(w http.ResponseWriter, r *http.Request) {
	uid, err := mustUser(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.Analytics.Overview(r.Context(), uid, queryInt(r, "days", 30))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

// URLAnalytics handles GET /api/v1/analytics/urls/{id}?days=30.
func (h *Handler) URLAnalytics(w http.ResponseWriter, r *http.Request) {
	uid, err := mustUser(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	id, err := pathUUID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.Analytics.ForURL(r.Context(), uid, id, queryInt(r, "days", 30))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

// URLClicks handles GET /api/v1/analytics/urls/{id}/clicks?page=1&page_size=20.
func (h *Handler) URLClicks(w http.ResponseWriter, r *http.Request) {
	uid, err := mustUser(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	id, err := pathUUID(r, "id")
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out, err := h.Analytics.Clicks(r.Context(), uid, id, queryInt(r, "page", 1), queryInt(r, "page_size", 20))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

// PublicStats handles GET /api/v1/public/stats/{code} (opt-in links only).
func (h *Handler) PublicStats(w http.ResponseWriter, r *http.Request) {
	out, err := h.Analytics.Public(r.Context(), chi.URLParam(r, "code"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}
