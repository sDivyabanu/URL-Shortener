package services

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"urlshortener/internal/apperror"
	"urlshortener/internal/auth"
	"urlshortener/internal/cache"
	"urlshortener/internal/models"
	"urlshortener/internal/repository"
	"urlshortener/internal/validators"
)

// TokenPair is returned on login, registration and refresh.
type TokenPair struct {
	AccessToken      string
	AccessExpiresAt  time.Time
	RefreshToken     string
	RefreshExpiresAt time.Time
}

// AuthService implements account and session business logic.
type AuthService struct {
	users      repository.UserRepository
	tokens     repository.TokenRepository
	hasher     *auth.PasswordHasher
	jwt        *auth.TokenManager
	deny       cache.TokenDenylist
	refreshTTL time.Duration
	log        *slog.Logger
	now        func() time.Time
}

// NewAuthService wires an AuthService.
func NewAuthService(users repository.UserRepository, tokens repository.TokenRepository, hasher *auth.PasswordHasher,
	jwt *auth.TokenManager, deny cache.TokenDenylist, refreshTTL time.Duration, log *slog.Logger) *AuthService {
	return &AuthService{users: users, tokens: tokens, hasher: hasher, jwt: jwt, deny: deny,
		refreshTTL: refreshTTL, log: log, now: time.Now}
}

// RegisterInput is the payload for Register.
type RegisterInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

// Register creates an account and starts a session.
func (s *AuthService) Register(ctx context.Context, in RegisterInput) (*models.User, *TokenPair, error) {
	fields := map[string]string{}
	email, err := validators.NormalizeEmail(in.Email)
	if err != nil {
		fields["email"] = err.Error()
	}
	name, err := validators.NormalizeName(in.Name)
	if err != nil {
		fields["name"] = err.Error()
	}
	if err := validators.ValidatePassword(in.Password); err != nil {
		fields["password"] = err.Error()
	}
	if len(fields) > 0 {
		return nil, nil, apperror.Validation("please correct the highlighted fields", fields)
	}
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return nil, nil, apperror.Internal(err)
	}
	u := &models.User{Email: email, Name: name, PasswordHash: hash}
	if err := s.users.Create(ctx, u); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return nil, nil, apperror.ErrEmailTaken
		}
		return nil, nil, apperror.Internal(err)
	}
	pair, err := s.startSession(ctx, u.ID, uuid.New())
	if err != nil {
		return nil, nil, err
	}
	return u, pair, nil
}

// Login verifies credentials and starts a session.
func (s *AuthService) Login(ctx context.Context, email, password string) (*models.User, *TokenPair, error) {
	email, err := validators.NormalizeEmail(email)
	if err != nil || password == "" || len(password) > 72 {
		return nil, nil, apperror.ErrInvalidCredentials
	}
	u, err := s.users.GetByEmail(ctx, email)
	if errors.Is(err, repository.ErrNotFound) {
		s.hasher.VerifyDummy(password) // equalise timing
		return nil, nil, apperror.ErrInvalidCredentials
	}
	if err != nil {
		return nil, nil, apperror.Internal(err)
	}
	if !s.hasher.Verify(u.PasswordHash, password) {
		return nil, nil, apperror.ErrInvalidCredentials
	}
	pair, err := s.startSession(ctx, u.ID, uuid.New())
	if err != nil {
		return nil, nil, err
	}
	return u, pair, nil
}

func (s *AuthService) newRefresh(userID, familyID uuid.UUID) (*models.RefreshToken, string, error) {
	raw, err := auth.NewOpaqueToken()
	if err != nil {
		return nil, "", err
	}
	return &models.RefreshToken{
		UserID:    userID,
		FamilyID:  familyID,
		TokenHash: auth.HashToken(raw),
		ExpiresAt: s.now().Add(s.refreshTTL),
	}, raw, nil
}

func (s *AuthService) issueAccess(userID, familyID uuid.UUID, refresh *models.RefreshToken, rawRefresh string) (*TokenPair, error) {
	access, claims, err := s.jwt.Issue(userID, familyID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &TokenPair{
		AccessToken:      access,
		AccessExpiresAt:  claims.ExpiresAt.Time,
		RefreshToken:     rawRefresh,
		RefreshExpiresAt: refresh.ExpiresAt,
	}, nil
}

func (s *AuthService) startSession(ctx context.Context, userID, familyID uuid.UUID) (*TokenPair, error) {
	rt, raw, err := s.newRefresh(userID, familyID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	if err := s.tokens.Create(ctx, rt); err != nil {
		return nil, apperror.Internal(err)
	}
	return s.issueAccess(userID, familyID, rt, raw)
}

// Refresh rotates a refresh token: the presented token is revoked and a new
// one issued in the same family. Presenting an already-revoked token is
// treated as theft and revokes the entire family.
func (s *AuthService) Refresh(ctx context.Context, rawRefresh string) (*models.User, *TokenPair, error) {
	if rawRefresh == "" {
		return nil, nil, apperror.ErrInvalidToken
	}
	old, err := s.tokens.GetByHash(ctx, auth.HashToken(rawRefresh))
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil, apperror.ErrInvalidToken
	}
	if err != nil {
		return nil, nil, apperror.Internal(err)
	}
	if old.RevokedAt != nil {
		s.log.Warn("refresh token reuse detected; revoking session family", "user_id", old.UserID)
		if err := s.tokens.RevokeFamily(ctx, old.FamilyID); err != nil {
			s.log.Error("revoke family failed", "err", err)
		}
		return nil, nil, apperror.ErrInvalidToken
	}
	if !s.now().Before(old.ExpiresAt) {
		return nil, nil, apperror.ErrInvalidToken
	}
	u, err := s.users.GetByID(ctx, old.UserID)
	if err != nil {
		return nil, nil, apperror.ErrInvalidToken
	}
	next, raw, err := s.newRefresh(old.UserID, old.FamilyID)
	if err != nil {
		return nil, nil, apperror.Internal(err)
	}
	if err := s.tokens.Rotate(ctx, old.ID, next); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			// Lost a race with a concurrent refresh using the same token.
			return nil, nil, apperror.ErrInvalidToken
		}
		return nil, nil, apperror.Internal(err)
	}
	pair, err := s.issueAccess(u.ID, old.FamilyID, next, raw)
	if err != nil {
		return nil, nil, err
	}
	return u, pair, nil
}

// Logout revokes the refresh-token family and denylists the current access
// token for its remaining lifetime. Both arguments are optional.
func (s *AuthService) Logout(ctx context.Context, rawRefresh string, claims *auth.AccessClaims) error {
	if rawRefresh != "" {
		if t, err := s.tokens.GetByHash(ctx, auth.HashToken(rawRefresh)); err == nil {
			if err := s.tokens.RevokeFamily(ctx, t.FamilyID); err != nil {
				return apperror.Internal(err)
			}
		}
	}
	if claims != nil {
		if fam, err := uuid.Parse(claims.SessionID); err == nil {
			if err := s.tokens.RevokeFamily(ctx, fam); err != nil {
				return apperror.Internal(err)
			}
		}
		if ttl := time.Until(claims.ExpiresAt.Time); ttl > 0 {
			if err := s.deny.Deny(ctx, claims.ID, ttl); err != nil {
				// Without Redis the access token stays valid until it expires (short TTL).
				s.log.Warn("could not denylist access token", "err", err)
			}
		}
	}
	return nil
}

// IsAccessTokenRevoked checks the denylist; on cache errors it fails open
// because access tokens are short-lived and refresh tokens are revoked in the DB.
func (s *AuthService) IsAccessTokenRevoked(ctx context.Context, jti string) bool {
	denied, err := s.deny.IsDenied(ctx, jti)
	if err != nil {
		s.log.Warn("token denylist unavailable", "err", err)
		return false
	}
	return denied
}

// Me returns the user's profile.
func (s *AuthService) Me(ctx context.Context, userID uuid.UUID) (*models.User, error) {
	u, err := s.users.GetByID(ctx, userID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, apperror.ErrUnauthorized
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return u, nil
}

// UpdateProfile changes the display name.
func (s *AuthService) UpdateProfile(ctx context.Context, userID uuid.UUID, name string) (*models.User, error) {
	name, err := validators.NormalizeName(name)
	if err != nil {
		return nil, apperror.Validation("invalid profile", map[string]string{"name": err.Error()})
	}
	u, err := s.users.UpdateName(ctx, userID, name)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return u, nil
}

// ChangePassword verifies the current password, sets a new one and revokes
// every other session. A fresh session is returned for the caller.
func (s *AuthService) ChangePassword(ctx context.Context, userID uuid.UUID, current, next string) (*TokenPair, error) {
	u, err := s.users.GetByID(ctx, userID)
	if err != nil {
		return nil, apperror.ErrUnauthorized
	}
	if !s.hasher.Verify(u.PasswordHash, current) {
		return nil, apperror.Validation("current password is incorrect", map[string]string{"current_password": "current password is incorrect"})
	}
	if err := validators.ValidatePassword(next); err != nil {
		return nil, apperror.Validation("invalid new password", map[string]string{"new_password": err.Error()})
	}
	hash, err := s.hasher.Hash(next)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	if err := s.users.UpdatePassword(ctx, userID, hash); err != nil {
		return nil, apperror.Internal(err)
	}
	if err := s.tokens.RevokeAllForUser(ctx, userID); err != nil {
		return nil, apperror.Internal(err)
	}
	return s.startSession(ctx, userID, uuid.New())
}

// CleanupExpiredTokens deletes expired refresh tokens.
func (s *AuthService) CleanupExpiredTokens(ctx context.Context) (int64, error) {
	return s.tokens.DeleteExpired(ctx, s.now())
}
