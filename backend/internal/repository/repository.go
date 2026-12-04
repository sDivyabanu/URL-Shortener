// Package repository defines persistence interfaces and their PostgreSQL
// implementations. All SQL uses parameterised queries.
package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"urlshortener/internal/models"
)

// Repository errors. Services translate these into apperror values.
var (
	ErrNotFound      = errors.New("not found")
	ErrDuplicate     = errors.New("duplicate key")
	ErrLimitReached  = errors.New("click limit reached")
)

// UserRepository persists users.
type UserRepository interface {
	Create(ctx context.Context, u *models.User) error
	GetByID(ctx context.Context, id uuid.UUID) (*models.User, error)
	GetByEmail(ctx context.Context, email string) (*models.User, error)
	UpdateName(ctx context.Context, id uuid.UUID, name string) (*models.User, error)
	UpdatePassword(ctx context.Context, id uuid.UUID, hash string) error
}

// TokenRepository persists hashed refresh tokens.
type TokenRepository interface {
	Create(ctx context.Context, t *models.RefreshToken) error
	GetByHash(ctx context.Context, hash string) (*models.RefreshToken, error)
	// Rotate atomically revokes the old token (only if still active) and
	// inserts the replacement. Returns ErrNotFound if the old token was
	// already revoked (concurrent reuse).
	Rotate(ctx context.Context, oldID uuid.UUID, next *models.RefreshToken) error
	RevokeFamily(ctx context.Context, familyID uuid.UUID) error
	RevokeAllForUser(ctx context.Context, userID uuid.UUID) error
	DeleteExpired(ctx context.Context, before time.Time) (int64, error)
}

// URLUpdate lists the mutable fields of a URL; nil pointers mean "unchanged".
type URLUpdate struct {
	OriginalURL   *string
	ShortCode     *string
	Title         *string
	IsActive      *bool
	IsPublicStats *bool
	SetExpiresAt  bool
	ExpiresAt     *time.Time
	SetMaxClicks  bool
	MaxClicks     *int64
}

// URLRepository persists URLs.
type URLRepository interface {
	// Create inserts u; returns ErrDuplicate if the short code exists.
	Create(ctx context.Context, u *models.URL) error
	// GetByID returns a non-deleted URL owned by userID.
	GetByID(ctx context.Context, userID, id uuid.UUID) (*models.URL, error)
	// GetByCode returns the URL for a short code, including soft-deleted rows.
	GetByCode(ctx context.Context, code string) (*models.URL, error)
	List(ctx context.Context, userID uuid.UUID, p models.URLListParams, now time.Time) ([]models.URL, int, error)
	Update(ctx context.Context, userID, id uuid.UUID, upd URLUpdate) (*models.URL, error)
	SoftDelete(ctx context.Context, userID, id uuid.UUID) (*models.URL, error)
	// ConsumeClick atomically increments click_count only while the click
	// limit has not been reached; returns ErrLimitReached otherwise.
	ConsumeClick(ctx context.Context, id uuid.UUID, at time.Time) error
}

// ClickRepository records click events and serves analytics queries.
type ClickRepository interface {
	// Record inserts a click event. When countClick is true it also increments
	// the URL's click_count in the same transaction.
	Record(ctx context.Context, ev models.ClickEvent, countClick bool) error
	Summary(ctx context.Context, userID uuid.UUID, now time.Time) (models.URLSummary, error)
	// Series returns per-bucket counts ("day" or "week") between from and to inclusive.
	Series(ctx context.Context, scope models.ClickScope, bucket string, from, to time.Time) ([]models.DayCount, error)
	Breakdown(ctx context.Context, scope models.ClickScope, dim models.Dimension, since time.Time, limit int) ([]models.LabelCount, error)
	Recent(ctx context.Context, scope models.ClickScope, limit, offset int) ([]models.ClickEvent, int, error)
	TopURLs(ctx context.Context, userID uuid.UUID, limit int) ([]models.TopURL, error)
}
