package handlers

import (
	"html/template"
	"net/http"

	"github.com/go-chi/chi/v5"

	"urlshortener/internal/apperror"
	"urlshortener/internal/services"
)

var unavailablePage = template.Must(template.New("unavailable").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex"><title>{{.Title}} · Snip</title>
<style>
body{margin:0;min-height:100vh;display:grid;place-items:center;font-family:system-ui,-apple-system,Segoe UI,sans-serif;background:#f8fafc;color:#0f172a}
main{max-width:420px;padding:40px 32px;background:#fff;border:1px solid #e2e8f0;border-radius:16px;text-align:center;box-shadow:0 1px 3px rgba(15,23,42,.06)}
.code{font:600 13px ui-monospace,monospace;color:#4f46e5;letter-spacing:.08em}
h1{font-size:22px;margin:8px 0 12px}p{color:#475569;line-height:1.55;margin:0 0 24px}
a{display:inline-block;background:#4f46e5;color:#fff;text-decoration:none;padding:10px 18px;border-radius:10px;font-weight:600}
</style></head><body><main><div class="code">{{.Status}}</div><h1>{{.Title}}</h1><p>{{.Message}}</p>
<a href="{{.Home}}">Go to homepage</a></main></body></html>`))

type unavailableData struct {
	Status  int
	Title   string
	Message string
	Home    string
}

// Redirect handles GET /{shortCode}. Successful lookups return 302 so every
// visit reaches the server and is counted; failures render a small HTML page
// with the matching status code (404 unknown, 410 expired/disabled/deleted).
func (h *Handler) Redirect(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "shortCode")
	target, err := h.Redirects.Resolve(r.Context(), code, services.ClickMeta{
		UserAgent: r.UserAgent(),
		Referer:   r.Referer(),
	})
	if err != nil {
		h.renderUnavailable(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Referrer-Policy", "no-referrer-when-downgrade")
	http.Redirect(w, r, target, http.StatusFound)
}

func (h *Handler) renderUnavailable(w http.ResponseWriter, r *http.Request, err error) {
	ae := apperror.As(err)
	d := unavailableData{Status: ae.Status(), Home: h.FrontendURL}
	switch {
	case ae.Kind == apperror.KindNotFound:
		d.Title, d.Message = "Link not found", "This short link doesn't exist. Check the address for typos."
	case ae.Kind == apperror.KindGone && ae.Reason == "expired":
		d.Title, d.Message = "Link expired", "This short link has expired and no longer redirects."
	case ae.Kind == apperror.KindGone && ae.Reason == "limit_reached":
		d.Title, d.Message = "Link no longer available", "This short link has reached its maximum number of visits."
	case ae.Kind == apperror.KindGone && ae.Reason == "inactive":
		d.Title, d.Message = "Link disabled", "The owner of this short link has temporarily disabled it."
	case ae.Kind == apperror.KindGone:
		d.Title, d.Message = "Link removed", "This short link has been removed by its owner."
	default:
		h.Log.Error("redirect failed", "err", err)
		d.Status = http.StatusServiceUnavailable
		d.Title, d.Message = "Temporarily unavailable", "We couldn't resolve this link right now. Please try again shortly."
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.WriteHeader(d.Status)
	_ = unavailablePage.Execute(w, d)
}
