package handlers

import (
	"net/http"
	"time"

	"urlshortener/internal/httpx"
	"urlshortener/internal/middleware"
	"urlshortener/internal/models"
	"urlshortener/internal/services"
)

const (
	refreshCookieName = "refresh_token"
	refreshCookiePath = "/api/v1/auth"
)

// AuthResponse is returned by register, login and refresh.
type AuthResponse struct {
	User        *models.User `json:"user"`
	AccessToken string       `json:"access_token"`
	TokenType   string       `json:"token_type"`
	ExpiresAt   time.Time    `json:"expires_at"`
}

func (h *Handler) setRefreshCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    token,
		Path:     refreshCookiePath,
		Domain:   h.Cookie.Domain,
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
		HttpOnly: true,
		Secure:   h.Cookie.Secure,
		SameSite: http.SameSiteStrictMode,
	})
}

func (h *Handler) clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: refreshCookieName, Value: "", Path: refreshCookiePath, Domain: h.Cookie.Domain,
		MaxAge: -1, Expires: time.Unix(0, 0), HttpOnly: true, Secure: h.Cookie.Secure, SameSite: http.SameSiteStrictMode,
	})
}

func (h *Handler) respondSession(w http.ResponseWriter, status int, u *models.User, p *services.TokenPair) {
	h.setRefreshCookie(w, p.RefreshToken, p.RefreshExpiresAt)
	httpx.JSON(w, status, AuthResponse{User: u, AccessToken: p.AccessToken, TokenType: "Bearer", ExpiresAt: p.AccessExpiresAt})
}

// Register handles POST /api/v1/auth/register.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var in services.RegisterInput
	if err := httpx.Decode(r, &in); err != nil {
		h.fail(w, r, err)
		return
	}
	u, pair, err := h.Auth.Register(r.Context(), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.respondSession(w, http.StatusCreated, u, pair)
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Login handles POST /api/v1/auth/login.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var in loginRequest
	if err := httpx.Decode(r, &in); err != nil {
		h.fail(w, r, err)
		return
	}
	u, pair, err := h.Auth.Login(r.Context(), in.Email, in.Password)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.respondSession(w, http.StatusOK, u, pair)
}

// Refresh handles POST /api/v1/auth/refresh using the HTTP-only cookie.
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var raw string
	if c, err := r.Cookie(refreshCookieName); err == nil {
		raw = c.Value
	}
	u, pair, err := h.Auth.Refresh(r.Context(), raw)
	if err != nil {
		h.clearRefreshCookie(w)
		h.fail(w, r, err)
		return
	}
	h.respondSession(w, http.StatusOK, u, pair)
}

// Logout handles POST /api/v1/auth/logout. It succeeds even without a
// session so clients can always clear local state.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	var raw string
	if c, err := r.Cookie(refreshCookieName); err == nil {
		raw = c.Value
	}
	if err := h.Auth.Logout(r.Context(), raw, middleware.Claims(r.Context())); err != nil {
		h.fail(w, r, err)
		return
	}
	h.clearRefreshCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// Me handles GET /api/v1/auth/me.
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	uid, err := mustUser(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	u, err := h.Auth.Me(r.Context(), uid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"user": u})
}

type updateProfileRequest struct {
	Name string `json:"name"`
}

// UpdateMe handles PATCH /api/v1/auth/me.
func (h *Handler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	uid, err := mustUser(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in updateProfileRequest
	if err := httpx.Decode(r, &in); err != nil {
		h.fail(w, r, err)
		return
	}
	u, err := h.Auth.UpdateProfile(r.Context(), uid, in.Name)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"user": u})
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// ChangePassword handles PUT /api/v1/auth/password. All other sessions are
// revoked and a fresh session is returned.
func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	uid, err := mustUser(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in changePasswordRequest
	if err := httpx.Decode(r, &in); err != nil {
		h.fail(w, r, err)
		return
	}
	pair, err := h.Auth.ChangePassword(r.Context(), uid, in.CurrentPassword, in.NewPassword)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	u, err := h.Auth.Me(r.Context(), uid)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.respondSession(w, http.StatusOK, u, pair)
}
