// Package cache provides the Redis-backed caches used for fast redirects and
// access-token revocation, plus a no-op implementation used when Redis is not
// configured.
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// ErrMiss is returned when a key is not cached.
var ErrMiss = errors.New("cache miss")

// CachedURL is the redirect-relevant subset of a URL stored in the cache.
type CachedURL struct {
	ID          uuid.UUID  `json:"id"`
	OriginalURL string     `json:"u"`
	IsActive    bool       `json:"a"`
	ExpiresAt   *time.Time `json:"e,omitempty"`
	MaxClicks   *int64     `json:"m,omitempty"`
	Deleted     bool       `json:"d,omitempty"`
	// NotFound marks a negative-cache entry for a code that does not exist.
	NotFound bool `json:"nf,omitempty"`
}

// URLCache caches short-code lookups.
type URLCache interface {
	GetURL(ctx context.Context, code string) (*CachedURL, error)
	SetURL(ctx context.Context, code string, v *CachedURL, ttl time.Duration) error
	Invalidate(ctx context.Context, codes ...string) error
}

// TokenDenylist records revoked access-token IDs until they expire.
type TokenDenylist interface {
	Deny(ctx context.Context, jti string, ttl time.Duration) error
	IsDenied(ctx context.Context, jti string) (bool, error)
}

// Store combines all cache capabilities.
type Store interface {
	URLCache
	TokenDenylist
	Ping(ctx context.Context) error
	Enabled() bool
}

const (
	urlKeyPrefix  = "url:"
	denyKeyPrefix = "deny:"
)

// RedisStore implements Store on top of Redis.
type RedisStore struct {
	rdb *redis.Client
}

// NewRedis connects to Redis using a redis:// URL. Short timeouts keep the
// redirect path fast if Redis becomes slow or unavailable.
func NewRedis(redisURL string, password string) (*RedisStore, error) {
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	if password != "" {
		opts.Password = password
	}
	opts.DialTimeout = 2 * time.Second
	opts.ReadTimeout = 300 * time.Millisecond
	opts.WriteTimeout = 300 * time.Millisecond
	opts.PoolTimeout = 500 * time.Millisecond
	opts.MaxRetries = 1
	return &RedisStore{rdb: redis.NewClient(opts)}, nil
}

// NewRedisFromClient wraps an existing client (used in tests).
func NewRedisFromClient(c *redis.Client) *RedisStore { return &RedisStore{rdb: c} }

// Close closes the underlying client.
func (s *RedisStore) Close() error { return s.rdb.Close() }

// Enabled reports true: this store is backed by Redis.
func (s *RedisStore) Enabled() bool { return true }

// Ping checks connectivity.
func (s *RedisStore) Ping(ctx context.Context) error { return s.rdb.Ping(ctx).Err() }

// GetURL returns the cached entry or ErrMiss.
func (s *RedisStore) GetURL(ctx context.Context, code string) (*CachedURL, error) {
	b, err := s.rdb.Get(ctx, urlKeyPrefix+code).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrMiss
	}
	if err != nil {
		return nil, err
	}
	var v CachedURL
	if err := json.Unmarshal(b, &v); err != nil {
		// Corrupt entry: drop it and treat as a miss.
		_ = s.rdb.Del(ctx, urlKeyPrefix+code).Err()
		return nil, ErrMiss
	}
	return &v, nil
}

// SetURL stores an entry with the given TTL.
func (s *RedisStore) SetURL(ctx context.Context, code string, v *CachedURL, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, urlKeyPrefix+code, b, ttl).Err()
}

// Invalidate removes entries for the given codes.
func (s *RedisStore) Invalidate(ctx context.Context, codes ...string) error {
	if len(codes) == 0 {
		return nil
	}
	keys := make([]string, len(codes))
	for i, c := range codes {
		keys[i] = urlKeyPrefix + c
	}
	return s.rdb.Del(ctx, keys...).Err()
}

// Deny adds a token ID to the denylist.
func (s *RedisStore) Deny(ctx context.Context, jti string, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}
	return s.rdb.Set(ctx, denyKeyPrefix+jti, "1", ttl).Err()
}

// IsDenied reports whether a token ID was revoked.
func (s *RedisStore) IsDenied(ctx context.Context, jti string) (bool, error) {
	n, err := s.rdb.Exists(ctx, denyKeyPrefix+jti).Result()
	return n > 0, err
}

// Noop is a Store that caches nothing; used when REDIS_URL is unset.
type Noop struct{}

func (Noop) Enabled() bool                                                   { return false }
func (Noop) Ping(context.Context) error                                      { return nil }
func (Noop) GetURL(context.Context, string) (*CachedURL, error)              { return nil, ErrMiss }
func (Noop) SetURL(context.Context, string, *CachedURL, time.Duration) error { return nil }
func (Noop) Invalidate(context.Context, ...string) error                     { return nil }
func (Noop) Deny(context.Context, string, time.Duration) error               { return nil }
func (Noop) IsDenied(context.Context, string) (bool, error)                  { return false, nil }
