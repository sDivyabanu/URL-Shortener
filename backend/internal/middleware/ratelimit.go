package middleware

import (
	"context"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"urlshortener/internal/apperror"
	"urlshortener/internal/httpx"
)

// RateLimiter is a per-client token-bucket limiter kept in memory.
// Limits are per API instance; see README "Known limitations".
type RateLimiter struct {
	name    string
	limit   rate.Limit
	burst   int
	mu      sync.Mutex
	clients map[string]*client
	log     *slog.Logger
}

type client struct {
	lim  *rate.Limiter
	seen time.Time
}

// NewRateLimiter allows perMinute requests per client, with a burst of the
// same size. A background janitor evicts idle clients until ctx is done.
func NewRateLimiter(ctx context.Context, name string, perMinute int, log *slog.Logger) *RateLimiter {
	if perMinute < 1 {
		perMinute = 1
	}
	rl := &RateLimiter{
		name:    name,
		limit:   rate.Limit(float64(perMinute) / 60.0),
		burst:   perMinute,
		clients: map[string]*client{},
		log:     log,
	}
	go rl.janitor(ctx)
	return rl
}

func (rl *RateLimiter) janitor(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			rl.mu.Lock()
			for k, c := range rl.clients {
				if time.Since(c.seen) > 5*time.Minute {
					delete(rl.clients, k)
				}
			}
			rl.mu.Unlock()
		}
	}
}

func (rl *RateLimiter) get(key string) *rate.Limiter {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	c, ok := rl.clients[key]
	if !ok {
		c = &client{lim: rate.NewLimiter(rl.limit, rl.burst)}
		rl.clients[key] = c
	}
	c.seen = time.Now()
	return c.lim
}

// clientKey identifies the caller by IP (RemoteAddr, which RealIP middleware
// rewrites only when TRUST_PROXY is enabled).
func clientKey(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Handler enforces the limit and responds 429 with Retry-After when exceeded.
func (rl *RateLimiter) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lim := rl.get(clientKey(r))
		res := lim.Reserve()
		if delay := res.Delay(); delay > 0 {
			res.Cancel()
			w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(delay.Seconds()))))
			rl.log.Warn("rate limit exceeded", "limiter", rl.name, "path", r.URL.Path)
			httpx.Error(w, r, rl.log, apperror.New(apperror.KindRateLimited, "too many requests, please slow down"))
			return
		}
		next.ServeHTTP(w, r)
	})
}
