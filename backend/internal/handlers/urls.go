package handlers

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/skip2/go-qrcode"

	"urlshortener/internal/apperror"
	"urlshortener/internal/httpx"
	"urlshortener/internal/middleware"
	"urlshortener/internal/models"
	"urlshortener/internal/services"
)

// CreateURL handles POST /api/v1/urls. Guests may create basic links;
// authenticated users get aliases, expiry, click limits and management.
func (h *Handler) CreateURL(w http.ResponseWriter, r *http.Request) {
	var in services.CreateURLInput
	if err := httpx.Decode(r, &in); err != nil {
		h.fail(w, r, err)
		return
	}
	var userID *uuid.UUID // nil for guests
	if uid, ok := middleware.UserID(r.Context()); ok {
		userID = &uid
	}
	u, err := h.URLs.Create(r.Context(), userID, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/urls/"+u.ID.String())
	httpx.JSON(w, http.StatusCreated, h.URLs.View(u))
}

// ListURLs handles GET /api/v1/urls.
func (h *Handler) ListURLs(w http.ResponseWriter, r *http.Request) {
	uid, err := mustUser(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	page, err := h.URLs.List(r.Context(), uid, models.URLListParams{
		Search:   q.Get("search"),
		Status:   q.Get("status"),
		Sort:     q.Get("sort"),
		Order:    q.Get("order"),
		Page:     queryInt(r, "page", 1),
		PageSize: queryInt(r, "page_size", 10),
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	views := make([]services.URLResponse, 0, len(page.Items))
	for i := range page.Items {
		views = append(views, h.URLs.View(&page.Items[i]))
	}
	httpx.JSON(w, http.StatusOK, models.NewPage(views, page.Page, page.PageSize, page.TotalItems))
}

// GetURL handles GET /api/v1/urls/{id}.
func (h *Handler) GetURL(w http.ResponseWriter, r *http.Request) {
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
	u, err := h.URLs.Get(r.Context(), uid, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, h.URLs.View(u))
}

// UpdateURL handles PUT /api/v1/urls/{id}. Omitted fields are unchanged;
// expires_at and max_clicks may be set to null to clear them.
func (h *Handler) UpdateURL(w http.ResponseWriter, r *http.Request) {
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
	var in services.UpdateURLInput
	if err := httpx.Decode(r, &in); err != nil {
		h.fail(w, r, err)
		return
	}
	u, err := h.URLs.Update(r.Context(), uid, id, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, h.URLs.View(u))
}

// DeleteURL handles DELETE /api/v1/urls/{id}.
func (h *Handler) DeleteURL(w http.ResponseWriter, r *http.Request) {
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
	if err := h.URLs.Delete(r.Context(), uid, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// QRCode handles GET /api/v1/qr/{code}: a PNG QR code encoding the short URL.
// It is public because the short URL itself is public information.
func (h *Handler) QRCode(w http.ResponseWriter, r *http.Request) {
	u, err := h.URLs.LookupPublic(r.Context(), chi.URLParam(r, "code"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	size := queryInt(r, "size", 256)
	if size < 128 || size > 1024 {
		h.fail(w, r, apperror.Validation("invalid size", map[string]string{"size": "must be between 128 and 1024"}))
		return
	}
	png, err := qrcode.Encode(h.URLs.ShortURL(u.ShortCode), qrcode.Medium, size)
	if err != nil {
		h.fail(w, r, apperror.Internal(err))
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(png)))
	w.Header().Set("Cache-Control", "public, max-age=3600")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", `attachment; filename="qr-`+u.ShortCode+`.png"`)
	}
	_, _ = w.Write(png)
}
