package cache

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

func newStore(t *testing.T) (*RedisStore, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	return NewRedisFromClient(redis.NewClient(&redis.Options{Addr: mr.Addr()})), mr
}

func TestURLCacheRoundTripAndTTL(t *testing.T) {
	s, mr := newStore(t)
	ctx := context.Background()

	if _, err := s.GetURL(ctx, "abc"); !errors.Is(err, ErrMiss) {
		t.Fatalf("expected miss, got %v", err)
	}
	max := int64(5)
	in := &CachedURL{ID: uuid.New(), OriginalURL: "https://example.com", IsActive: true, MaxClicks: &max}
	if err := s.SetURL(ctx, "abc", in, time.Minute); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetURL(ctx, "abc")
	if err != nil || got.ID != in.ID || got.OriginalURL != in.OriginalURL || *got.MaxClicks != 5 {
		t.Fatalf("round trip mismatch: %+v %v", got, err)
	}
	if ttl := mr.TTL("url:abc"); ttl != time.Minute {
		t.Fatalf("ttl = %v", ttl)
	}
	mr.FastForward(61 * time.Second)
	if _, err := s.GetURL(ctx, "abc"); !errors.Is(err, ErrMiss) {
		t.Fatal("entry should expire")
	}
}

func TestInvalidate(t *testing.T) {
	s, _ := newStore(t)
	ctx := context.Background()
	_ = s.SetURL(ctx, "a", &CachedURL{OriginalURL: "https://a.com"}, time.Minute)
	_ = s.SetURL(ctx, "b", &CachedURL{OriginalURL: "https://b.com"}, time.Minute)
	if err := s.Invalidate(ctx, "a", "b"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"a", "b"} {
		if _, err := s.GetURL(ctx, c); !errors.Is(err, ErrMiss) {
			t.Fatalf("%s not invalidated", c)
		}
	}
}

func TestCorruptEntryIsMiss(t *testing.T) {
	s, mr := newStore(t)
	_ = mr.Set("url:bad", "{not json")
	if _, err := s.GetURL(context.Background(), "bad"); !errors.Is(err, ErrMiss) {
		t.Fatalf("corrupt entry should be a miss, got %v", err)
	}
	if mr.Exists("url:bad") {
		t.Fatal("corrupt entry should be deleted")
	}
}

func TestDenylist(t *testing.T) {
	s, mr := newStore(t)
	ctx := context.Background()
	if d, _ := s.IsDenied(ctx, "jti1"); d {
		t.Fatal("not yet denied")
	}
	_ = s.Deny(ctx, "jti1", time.Minute)
	if d, _ := s.IsDenied(ctx, "jti1"); !d {
		t.Fatal("should be denied")
	}
	mr.FastForward(2 * time.Minute)
	if d, _ := s.IsDenied(ctx, "jti1"); d {
		t.Fatal("denial should expire with the token")
	}
}

func TestRedisUnavailableReturnsError(t *testing.T) {
	s, mr := newStore(t)
	mr.Close()
	if _, err := s.GetURL(context.Background(), "x"); err == nil || errors.Is(err, ErrMiss) {
		t.Fatalf("expected connection error, got %v", err)
	}
}
