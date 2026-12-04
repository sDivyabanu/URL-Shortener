package services

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"urlshortener/internal/apperror"
	"urlshortener/internal/cache"
	"urlshortener/internal/models"
	"urlshortener/internal/repository"
	"urlshortener/internal/useragent"
	"urlshortener/internal/validators"
)

// ClickSink receives clicks to persist (implemented by ClickRecorder).
type ClickSink interface {
	Enqueue(job ClickJob)
}

// ClickMeta is the request information used for analytics.
type ClickMeta struct {
	UserAgent string
	Referer   string
}

// RedirectService resolves short codes using a Redis read-through cache.
type RedirectService struct {
	repo   repository.URLRepository
	cache  cache.URLCache
	clicks ClickSink
	ttl    time.Duration
	negTTL time.Duration
	log    *slog.Logger
	now    func() time.Time
}

// NewRedirectService wires a RedirectService.
func NewRedirectService(repo repository.URLRepository, c cache.URLCache, clicks ClickSink, ttl, negTTL time.Duration, log *slog.Logger) *RedirectService {
	return &RedirectService{repo: repo, cache: c, clicks: clicks, ttl: ttl, negTTL: negTTL, log: log, now: time.Now}
}

// lookup implements the cache-aside read: Redis first, PostgreSQL on miss or
// Redis failure, then populate Redis with a TTL bounded by the link's expiry.
func (s *RedirectService) lookup(ctx context.Context, code string) (*cache.CachedURL, error) {
	cached, err := s.cache.GetURL(ctx, code)
	if err == nil {
		return cached, nil
	}
	if !errors.Is(err, cache.ErrMiss) {
		s.log.Warn("cache read failed; falling back to database", "err", err)
	}

	u, err := s.repo.GetByCode(ctx, code)
	if errors.Is(err, repository.ErrNotFound) {
		s.store(ctx, code, &cache.CachedURL{NotFound: true}, s.negTTL)
		return &cache.CachedURL{NotFound: true}, nil
	}
	if err != nil {
		return nil, apperror.Internal(err)
	}
	entry := toCached(u)
	ttl := s.ttl
	if u.ExpiresAt != nil {
		if until := u.ExpiresAt.Sub(s.now()); until < ttl {
			ttl = until
		}
	}
	s.store(ctx, code, entry, ttl)
	return entry, nil
}

func (s *RedirectService) store(ctx context.Context, code string, v *cache.CachedURL, ttl time.Duration) {
	if ttl <= 0 {
		return
	}
	if err := s.cache.SetURL(ctx, code, v, ttl); err != nil {
		s.log.Warn("cache write failed", "err", err)
	}
}

func toCached(u *models.URL) *cache.CachedURL {
	return &cache.CachedURL{
		ID:          u.ID,
		OriginalURL: u.OriginalURL,
		IsActive:    u.IsActive,
		ExpiresAt:   u.ExpiresAt,
		MaxClicks:   u.MaxClicks,
		Deleted:     u.DeletedAt != nil,
	}
}

// Resolve returns the destination for code and records the click. Errors are
// *apperror.Error values: not_found (404) or gone (410) with a reason of
// deleted, expired, inactive or limit_reached.
func (s *RedirectService) Resolve(ctx context.Context, code string, meta ClickMeta) (string, error) {
	if !validators.IsValidShortCode(code) {
		return "", apperror.ErrNotFound
	}
	entry, err := s.lookup(ctx, code)
	if err != nil {
		return "", err
	}
	now := s.now()
	switch {
	case entry.NotFound:
		return "", apperror.ErrNotFound
	case entry.Deleted:
		return "", apperror.Gone("deleted", "this link has been deleted")
	case entry.ExpiresAt != nil && !now.Before(*entry.ExpiresAt):
		return "", apperror.Gone("expired", "this link has expired")
	case !entry.IsActive:
		return "", apperror.Gone("inactive", "this link has been deactivated")
	}

	counted := false
	if entry.MaxClicks != nil {
		// Click limits must be enforced exactly, so the counter is
		// incremented atomically in PostgreSQL before redirecting.
		if err := s.repo.ConsumeClick(ctx, entry.ID, now); err != nil {
			if errors.Is(err, repository.ErrLimitReached) {
				return "", apperror.Gone("limit_reached", "this link has reached its click limit")
			}
			return "", apperror.Internal(err)
		}
		counted = true
	}

	ua := useragent.Parse(meta.UserAgent)
	s.clicks.Enqueue(ClickJob{
		Event: models.ClickEvent{
			URLID:          entry.ID,
			ClickedAt:      now.UTC(),
			ReferrerDomain: useragent.ReferrerDomain(meta.Referer),
			DeviceType:     ua.DeviceType,
			Browser:        ua.Browser,
			OS:             ua.OS,
		},
		Count: !counted,
	})
	return entry.OriginalURL, nil
}
