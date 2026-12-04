// Package models contains the domain types shared across layers.
package models

import (
	"time"

	"github.com/google/uuid"
)

// User is a registered account.
type User struct {
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	Name         string    `json:"name"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// URL is a shortened link.
type URL struct {
	ID            uuid.UUID  `json:"id"`
	UserID        *uuid.UUID `json:"-"`
	ShortCode     string     `json:"short_code"`
	OriginalURL   string     `json:"original_url"`
	Title         string     `json:"title"`
	IsCustom      bool       `json:"is_custom"`
	IsActive      bool       `json:"is_active"`
	IsPublicStats bool       `json:"is_public_stats"`
	ExpiresAt     *time.Time `json:"expires_at"`
	MaxClicks     *int64     `json:"max_clicks"`
	ClickCount    int64      `json:"click_count"`
	LastClickedAt *time.Time `json:"last_clicked_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	DeletedAt     *time.Time `json:"-"`
}

// LinkStatus is the derived lifecycle state of a URL.
type LinkStatus string

const (
	StatusActive    LinkStatus = "active"
	StatusInactive  LinkStatus = "inactive"
	StatusExpired   LinkStatus = "expired"
	StatusExhausted LinkStatus = "limit_reached"
	StatusDeleted   LinkStatus = "deleted"
)

// Status derives the current status of the URL at time now.
func (u *URL) Status(now time.Time) LinkStatus {
	switch {
	case u.DeletedAt != nil:
		return StatusDeleted
	case u.ExpiresAt != nil && !now.Before(*u.ExpiresAt):
		return StatusExpired
	case u.MaxClicks != nil && u.ClickCount >= *u.MaxClicks:
		return StatusExhausted
	case !u.IsActive:
		return StatusInactive
	default:
		return StatusActive
	}
}

// RefreshToken is a persisted, hashed refresh token belonging to a session family.
type RefreshToken struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	FamilyID  uuid.UUID
	TokenHash string
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
}

// ClickEvent is a single privacy-preserving redirect record.
// No IP address or full user agent is stored.
type ClickEvent struct {
	URLID          uuid.UUID `json:"-"`
	ClickedAt      time.Time `json:"clicked_at"`
	ReferrerDomain string    `json:"referrer"`
	DeviceType     string    `json:"device_type"`
	Browser        string    `json:"browser"`
	OS             string    `json:"os"`
	// ShortCode is populated when listing clicks across URLs.
	ShortCode string `json:"short_code,omitempty"`
}

// URLListParams controls listing, filtering, sorting and pagination.
type URLListParams struct {
	Search   string
	Status   string // all | active | inactive | expired
	Sort     string // created_at | click_count
	Order    string // asc | desc
	Page     int
	PageSize int
}

// Page is a generic paginated result.
type Page[T any] struct {
	Items      []T `json:"items"`
	Page       int `json:"page"`
	PageSize   int `json:"page_size"`
	TotalItems int `json:"total_items"`
	TotalPages int `json:"total_pages"`
}

// NewPage builds a Page computing the total pages.
func NewPage[T any](items []T, page, pageSize, total int) Page[T] {
	if items == nil {
		items = []T{}
	}
	pages := 0
	if pageSize > 0 {
		pages = (total + pageSize - 1) / pageSize
	}
	return Page[T]{Items: items, Page: page, PageSize: pageSize, TotalItems: total, TotalPages: pages}
}

// DayCount is a click count for one time bucket.
type DayCount struct {
	Date  string `json:"date"` // YYYY-MM-DD (bucket start)
	Count int64  `json:"count"`
}

// LabelCount is a count for a categorical dimension (referrer, browser, ...).
type LabelCount struct {
	Label string `json:"label"`
	Count int64  `json:"count"`
}

// URLSummary is the aggregate counts for a user's links.
type URLSummary struct {
	TotalURLs    int64 `json:"total_urls"`
	TotalClicks  int64 `json:"total_clicks"`
	ActiveURLs   int64 `json:"active_urls"`
	ExpiredURLs  int64 `json:"expired_urls"`
	InactiveURLs int64 `json:"inactive_urls"`
}

// TopURL is an entry in the "most popular" list.
type TopURL struct {
	ID          uuid.UUID `json:"id"`
	ShortCode   string    `json:"short_code"`
	OriginalURL string    `json:"original_url"`
	Title       string    `json:"title"`
	ClickCount  int64     `json:"click_count"`
}

// ClickScope selects which clicks an analytics query covers:
// all of a user's links, or a single link.
type ClickScope struct {
	UserID *uuid.UUID
	URLID  *uuid.UUID
}

// Dimension is a categorical analytics breakdown.
type Dimension string

const (
	DimReferrer Dimension = "referrer_domain"
	DimDevice   Dimension = "device_type"
	DimBrowser  Dimension = "browser"
	DimOS       Dimension = "os"
)
