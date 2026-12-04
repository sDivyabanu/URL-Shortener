// Package middleware contains HTTP middleware: authentication, rate limiting,
// structured logging, body limits and security headers.
package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"urlshortener/internal/apperror"
	"urlshortener/internal/auth"
	"urlshortener/internal/httpx"
)

type ctxKey int

const (
	userIDKey ctxKey = iota
	claimsKey
)

// TokenValidator validates access tokens and checks revocation.
type TokenValidator interface {
	Parse(token string) (*auth.AccessClaims, error)
}

// RevocationChecker reports whether an access token ID was revoked.
type RevocationChecker func(ctx context.Context, jti string) bool

// Authenticator authenticates requests carrying a Bearer access token.
type Authenticator struct {
	tokens  TokenValidator
	revoked RevocationChecker
	log     *slog.Logger
}

// NewAuthenticator creates an Authenticator.
func NewAuthenticator(tokens TokenValidator, revoked RevocationChecker, log *slog.Logger) *Authenticator {
	return &Authenticator{tokens: tokens, revoked: revoked, log: log}
}

func bearer(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:]), true
	}
	return "", false
}

func (a *Authenticator) authenticate(r *http.Request) (*http.Request, error) {
	tok, ok := bearer(r)
	if !ok {
		return r, apperror.ErrUnauthorized
	}
	claims, err := a.tokens.Parse(tok)
	if err != nil {
		return r, apperror.ErrInvalidToken
	}
	if a.revoked != nil && a.revoked(r.Context(), claims.ID) {
		return r, apperror.ErrInvalidToken
	}
	uid, err := claims.UserID()
	if err != nil {
		return r, apperror.ErrInvalidToken
	}
	ctx := context.WithValue(r.Context(), userIDKey, uid)
	ctx = context.WithValue(ctx, claimsKey, claims)
	return r.WithContext(ctx), nil
}

// Required rejects requests without a valid access token with 401.
func (a *Authenticator) Required(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r2, err := a.authenticate(r)
		if err != nil {
			w.Header().Set("WWW-Authenticate", `Bearer realm="api"`)
			httpx.Error(w, r, a.log, err)
			return
		}
		next.ServeHTTP(w, r2)
	})
}

// Optional attaches the user when a valid token is present but never rejects.
// A present-but-invalid token is rejected so clients notice expired sessions.
func (a *Authenticator) Optional(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := bearer(r); !ok {
			next.ServeHTTP(w, r)
			return
		}
		r2, err := a.authenticate(r)
		if err != nil {
			httpx.Error(w, r, a.log, err)
			return
		}
		next.ServeHTTP(w, r2)
	})
}

// UserID returns the authenticated user's ID from the context.
func UserID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(userIDKey).(uuid.UUID)
	return id, ok
}

// Claims returns the access token claims from the context.
func Claims(ctx context.Context) *auth.AccessClaims {
	c, _ := ctx.Value(claimsKey).(*auth.AccessClaims)
	return c
}

// WithUserID returns a context carrying a user ID (used in tests).
func WithUserID(ctx context.Context, id uuid.UUID) context.Context {
	return context.WithValue(ctx, userIDKey, id)
}
