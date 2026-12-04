package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"urlshortener/internal/apperror"
	"urlshortener/internal/cache"
	"urlshortener/internal/models"
	"urlshortener/internal/repository"
	"urlshortener/internal/validators"
)

// Optional distinguishes "field absent" from "field explicitly null" in JSON
// update payloads (e.g. to clear an expiration date).
type Optional[T any] struct {
	Set   bool
	Value *T
}

// UnmarshalJSON marks the field as set and decodes null as a nil Value.
func (o *Optional[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		o.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

// URLPolicy groups the URL-related settings the service needs.
type URLPolicy struct {
	BaseURL         string
	ShortCodeLength int
	GuestLinkTTL    time.Duration
	Validation      validators.URLPolicy
	// MaxGenerateAttempts bounds retries on short-code collisions.
	MaxGenerateAttempts int
}

// URLService implements link management.
type URLService struct {
	repo   repository.URLRepository
	cache  cache.URLCache
	gen    CodeGenerator
	policy URLPolicy
	log    *slog.Logger
	now    func() time.Time
}

// NewURLService wires a URLService.
func NewURLService(repo repository.URLRepository, c cache.URLCache, gen CodeGenerator, policy URLPolicy, log *slog.Logger) *URLService {
	if policy.MaxGenerateAttempts <= 0 {
		policy.MaxGenerateAttempts = 8
	}
	return &URLService{repo: repo, cache: c, gen: gen, policy: policy, log: log, now: time.Now}
}

// URLResponse is the API representation of a URL.
type URLResponse struct {
	models.URL
	ShortURL string            `json:"short_url"`
	Status   models.LinkStatus `json:"status"`
}

// View converts a URL into its API representation.
func (s *URLService) View(u *models.URL) URLResponse {
	return URLResponse{URL: *u, ShortURL: s.ShortURL(u.ShortCode), Status: u.Status(s.now())}
}

// ShortURL builds the public short link for a code.
func (s *URLService) ShortURL(code string) string { return s.policy.BaseURL + "/" + code }

// CreateURLInput is the payload for creating a link.
type CreateURLInput struct {
	URL           string     `json:"url"`
	Alias         string     `json:"alias"`
	Title         string     `json:"title"`
	ExpiresAt     *time.Time `json:"expires_at"`
	MaxClicks     *int64     `json:"max_clicks"`
	IsPublicStats bool       `json:"is_public_stats"`
}

const maxClicksLimit = 1_000_000_000

func validateTitle(t string) (string, error) {
	t = strings.TrimSpace(t)
	if utf8.RuneCountInString(t) > 200 {
		return "", errors.New("title must be at most 200 characters")
	}
	return t, nil
}

// Create shortens a URL. userID is nil for guests, who may only create basic
// links that expire after GuestLinkTTL.
func (s *URLService) Create(ctx context.Context, userID *uuid.UUID, in CreateURLInput) (*models.URL, error) {
	fields := map[string]string{}
	now := s.now()

	dest, err := validators.NormalizeURL(in.URL, s.policy.Validation)
	if err != nil {
		fields["url"] = err.Error()
	}
	title, err := validateTitle(in.Title)
	if err != nil {
		fields["title"] = err.Error()
	}
	alias := strings.TrimSpace(in.Alias)
	if userID == nil {
		const msg = "sign in to use this feature"
		if alias != "" {
			fields["alias"] = msg
		}
		if in.ExpiresAt != nil {
			fields["expires_at"] = msg
		}
		if in.MaxClicks != nil {
			fields["max_clicks"] = msg
		}
		if in.IsPublicStats {
			fields["is_public_stats"] = msg
		}
	}
	if alias != "" && fields["alias"] == "" {
		if err := validators.ValidateAlias(alias); err != nil {
			fields["alias"] = err.Error()
		}
	}
	if in.ExpiresAt != nil && !in.ExpiresAt.After(now) {
		fields["expires_at"] = "expiration must be in the future"
	}
	if in.MaxClicks != nil && (*in.MaxClicks < 1 || *in.MaxClicks > maxClicksLimit) {
		fields["max_clicks"] = "click limit must be between 1 and 1,000,000,000"
	}
	if len(fields) > 0 {
		return nil, apperror.Validation("please correct the highlighted fields", fields)
	}

	u := &models.URL{
		UserID:        userID,
		OriginalURL:   dest,
		Title:         title,
		IsActive:      true,
		IsPublicStats: in.IsPublicStats,
		ExpiresAt:     in.ExpiresAt,
		MaxClicks:     in.MaxClicks,
	}
	if userID == nil && s.policy.GuestLinkTTL > 0 {
		exp := now.Add(s.policy.GuestLinkTTL)
		u.ExpiresAt = &exp
	}

	if alias != "" {
		u.ShortCode, u.IsCustom = alias, true
		if err := s.repo.Create(ctx, u); err != nil {
			if errors.Is(err, repository.ErrDuplicate) {
				return nil, apperror.ErrAliasTaken
			}
			return nil, apperror.Internal(err)
		}
	} else if err := s.createWithGeneratedCode(ctx, u); err != nil {
		return nil, err
	}
	// Clear any negative-cache entry for this code.
	s.invalidate(ctx, u.ShortCode)
	return u, nil
}

// createWithGeneratedCode retries on unique-constraint collisions, growing the
// code length after repeated collisions so the space never runs out.
func (s *URLService) createWithGeneratedCode(ctx context.Context, u *models.URL) error {
	length := s.policy.ShortCodeLength
	for attempt := 1; attempt <= s.policy.MaxGenerateAttempts; attempt++ {
		if attempt > 3 {
			length = s.policy.ShortCodeLength + (attempt-1)/3
		}
		code, err := s.gen.Generate(length)
		if err != nil {
			return apperror.Internal(err)
		}
		if validators.ValidateAlias(code) == validators.ErrAliasReserved {
			continue
		}
		u.ShortCode = code
		err = s.repo.Create(ctx, u)
		if err == nil {
			return nil
		}
		if !errors.Is(err, repository.ErrDuplicate) {
			return apperror.Internal(err)
		}
		s.log.Warn("short code collision; retrying", "attempt", attempt)
	}
	return apperror.Internal(errors.New("could not generate a unique short code"))
}

// Get returns a URL owned by the user.
func (s *URLService) Get(ctx context.Context, userID, id uuid.UUID) (*models.URL, error) {
	u, err := s.repo.GetByID(ctx, userID, id)
	if errors.Is(err, repository.ErrNotFound) {
		// Same response whether the link is missing or owned by someone else.
		return nil, apperror.ErrNotFound
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return u, nil
}

// List returns a filtered, sorted page of the user's URLs.
func (s *URLService) List(ctx context.Context, userID uuid.UUID, p models.URLListParams) (models.Page[models.URL], error) {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PageSize < 1 || p.PageSize > 100 {
		p.PageSize = 10
	}
	switch p.Status {
	case "", "all", "active", "inactive", "expired":
	default:
		return models.Page[models.URL]{}, apperror.Validation("invalid filter", map[string]string{"status": "must be one of all, active, inactive, expired"})
	}
	switch p.Sort {
	case "", "created_at", "click_count":
	default:
		return models.Page[models.URL]{}, apperror.Validation("invalid sort", map[string]string{"sort": "must be created_at or click_count"})
	}
	if len(p.Search) > 200 {
		p.Search = p.Search[:200]
	}
	items, total, err := s.repo.List(ctx, userID, p, s.now())
	if err != nil {
		return models.Page[models.URL]{}, apperror.Internal(err)
	}
	return models.NewPage(items, p.Page, p.PageSize, total), nil
}

// UpdateURLInput lists editable fields; absent fields are left unchanged.
type UpdateURLInput struct {
	OriginalURL   *string             `json:"original_url"`
	Alias         *string             `json:"alias"`
	Title         *string             `json:"title"`
	IsActive      *bool               `json:"is_active"`
	IsPublicStats *bool               `json:"is_public_stats"`
	ExpiresAt     Optional[time.Time] `json:"expires_at"`
	MaxClicks     Optional[int64]     `json:"max_clicks"`
}

// Update edits a URL and invalidates its cache entries.
func (s *URLService) Update(ctx context.Context, userID, id uuid.UUID, in UpdateURLInput) (*models.URL, error) {
	current, err := s.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	fields := map[string]string{}
	upd := repository.URLUpdate{IsActive: in.IsActive, IsPublicStats: in.IsPublicStats}

	if in.OriginalURL != nil {
		dest, err := validators.NormalizeURL(*in.OriginalURL, s.policy.Validation)
		if err != nil {
			fields["original_url"] = err.Error()
		} else {
			upd.OriginalURL = &dest
		}
	}
	if in.Alias != nil {
		alias := strings.TrimSpace(*in.Alias)
		if alias != current.ShortCode {
			if err := validators.ValidateAlias(alias); err != nil {
				fields["alias"] = err.Error()
			} else {
				upd.ShortCode = &alias
			}
		}
	}
	if in.Title != nil {
		t, err := validateTitle(*in.Title)
		if err != nil {
			fields["title"] = err.Error()
		} else {
			upd.Title = &t
		}
	}
	if in.ExpiresAt.Set {
		if in.ExpiresAt.Value != nil && !in.ExpiresAt.Value.After(s.now()) {
			fields["expires_at"] = "expiration must be in the future"
		}
		upd.SetExpiresAt, upd.ExpiresAt = true, in.ExpiresAt.Value
	}
	if in.MaxClicks.Set {
		if v := in.MaxClicks.Value; v != nil && (*v < 1 || *v > maxClicksLimit) {
			fields["max_clicks"] = "click limit must be between 1 and 1,000,000,000"
		}
		upd.SetMaxClicks, upd.MaxClicks = true, in.MaxClicks.Value
	}
	if len(fields) > 0 {
		return nil, apperror.Validation("please correct the highlighted fields", fields)
	}

	u, err := s.repo.Update(ctx, userID, id, upd)
	switch {
	case errors.Is(err, repository.ErrDuplicate):
		return nil, apperror.ErrAliasTaken
	case errors.Is(err, repository.ErrNotFound):
		return nil, apperror.ErrNotFound
	case err != nil:
		return nil, apperror.Internal(err)
	}
	s.invalidate(ctx, current.ShortCode, u.ShortCode)
	return u, nil
}

// Delete soft-deletes a URL; its code stays reserved and redirects return 410.
func (s *URLService) Delete(ctx context.Context, userID, id uuid.UUID) error {
	u, err := s.repo.SoftDelete(ctx, userID, id)
	if errors.Is(err, repository.ErrNotFound) {
		return apperror.ErrNotFound
	}
	if err != nil {
		return apperror.Internal(err)
	}
	s.invalidate(ctx, u.ShortCode)
	return nil
}

// LookupPublic returns a live URL by code for public endpoints (QR, stats).
func (s *URLService) LookupPublic(ctx context.Context, code string) (*models.URL, error) {
	if !validators.IsValidShortCode(code) {
		return nil, apperror.ErrNotFound
	}
	u, err := s.repo.GetByCode(ctx, code)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && u.DeletedAt != nil) {
		return nil, apperror.ErrNotFound
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return u, nil
}

func (s *URLService) invalidate(ctx context.Context, codes ...string) {
	if err := s.cache.Invalidate(ctx, codes...); err != nil {
		// Entries also carry a bounded TTL, so a failed invalidation self-heals.
		s.log.Warn("cache invalidation failed", "codes", codes, "err", err)
	}
}
