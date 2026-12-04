// Package config loads application configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime configuration for the API server.
type Config struct {
	Env      string // "development" | "production" | "test"
	HTTPAddr string
	LogLevel string

	// BaseURL is the public origin used to build short links, e.g. https://sho.rt
	BaseURL string
	// FrontendURL is the origin of the web app (used for links on error pages).
	FrontendURL string
	// CORSAllowedOrigins lists origins allowed to call the API with credentials.
	CORSAllowedOrigins []string

	DatabaseURL   string
	DBMaxConns    int32
	DBMinConns    int32
	DBMaxConnIdle time.Duration
	DBMaxConnLife time.Duration
	AutoMigrate   bool
	RedisURL      string
	// RedisPassword overrides any password in RedisURL (e.g. an ElastiCache AUTH token injected as a secret).
	RedisPassword    string
	CacheTTL         time.Duration
	NegativeCacheTTL time.Duration

	JWTSecret       string
	JWTIssuer       string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	BcryptCost      int
	CookieSecure    bool
	CookieDomain    string

	// TrustProxy makes the server honour X-Forwarded-For / X-Real-IP headers.
	TrustProxy bool

	ShortCodeLength int
	GuestLinkTTL    time.Duration
	MaxURLLength    int
	BlockedDomains  []string
	// AllowPrivateTargets permits links to localhost / private networks (dev only).
	AllowPrivateTargets bool

	RateLimitAPIPerMin      int
	RateLimitAuthPerMin     int
	RateLimitCreatePerMin   int
	RateLimitRedirectPerMin int

	ClickQueueSize int
	ClickWorkers   int

	ShutdownTimeout time.Duration
}

// Load reads configuration from the environment and validates it.
func Load() (*Config, error) {
	c := &Config{
		Env:                     getStr("APP_ENV", "development"),
		HTTPAddr:                getStr("HTTP_ADDR", ":8080"),
		LogLevel:                getStr("LOG_LEVEL", "info"),
		BaseURL:                 strings.TrimRight(getStr("BASE_URL", "http://localhost:8080"), "/"),
		FrontendURL:             strings.TrimRight(getStr("FRONTEND_URL", "http://localhost:5173"), "/"),
		CORSAllowedOrigins:      getList("CORS_ALLOWED_ORIGINS", []string{"http://localhost:5173"}),
		DatabaseURL:             DatabaseURLFromEnv(),
		DBMaxConns:              int32(getInt("DB_MAX_CONNS", 20)),
		DBMinConns:              int32(getInt("DB_MIN_CONNS", 2)),
		DBMaxConnIdle:           getDuration("DB_MAX_CONN_IDLE", 5*time.Minute),
		DBMaxConnLife:           getDuration("DB_MAX_CONN_LIFETIME", time.Hour),
		AutoMigrate:             getBool("AUTO_MIGRATE", true),
		RedisURL:                getStr("REDIS_URL", ""),
		RedisPassword:           getStr("REDIS_PASSWORD", ""),
		CacheTTL:                getDuration("CACHE_TTL", time.Hour),
		NegativeCacheTTL:        getDuration("NEGATIVE_CACHE_TTL", 30*time.Second),
		JWTSecret:               getStr("JWT_SECRET", ""),
		JWTIssuer:               getStr("JWT_ISSUER", "url-shortener"),
		AccessTokenTTL:          getDuration("ACCESS_TOKEN_TTL", 15*time.Minute),
		RefreshTokenTTL:         getDuration("REFRESH_TOKEN_TTL", 7*24*time.Hour),
		BcryptCost:              getInt("BCRYPT_COST", 12),
		CookieSecure:            getBool("COOKIE_SECURE", false),
		CookieDomain:            getStr("COOKIE_DOMAIN", ""),
		TrustProxy:              getBool("TRUST_PROXY", false),
		ShortCodeLength:         getInt("SHORT_CODE_LENGTH", 7),
		GuestLinkTTL:            getDuration("GUEST_LINK_TTL", 30*24*time.Hour),
		MaxURLLength:            getInt("MAX_URL_LENGTH", 2048),
		BlockedDomains:          getList("BLOCKED_DOMAINS", nil),
		AllowPrivateTargets:     getBool("ALLOW_PRIVATE_TARGETS", false),
		RateLimitAPIPerMin:      getInt("RATE_LIMIT_API_PER_MIN", 300),
		RateLimitAuthPerMin:     getInt("RATE_LIMIT_AUTH_PER_MIN", 10),
		RateLimitCreatePerMin:   getInt("RATE_LIMIT_CREATE_PER_MIN", 30),
		RateLimitRedirectPerMin: getInt("RATE_LIMIT_REDIRECT_PER_MIN", 600),
		ClickQueueSize:          getInt("CLICK_QUEUE_SIZE", 10000),
		ClickWorkers:            getInt("CLICK_WORKERS", 4),
		ShutdownTimeout:         getDuration("SHUTDOWN_TIMEOUT", 15*time.Second),
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return c, nil
}

// DatabaseURLFromEnv returns DATABASE_URL when set. Otherwise it assembles a URL
// from DB_HOST, DB_PORT, DB_USER, DB_PASSWORD, DB_NAME and DB_SSLMODE, which is
// how managed platforms (e.g. ECS with an RDS-generated secret) inject credentials.
// The password is escaped, so it may contain any character. Returns "" when
// neither form is configured.
func DatabaseURLFromEnv() string {
	if v := getStr("DATABASE_URL", ""); v != "" {
		return v
	}
	host := getStr("DB_HOST", "")
	if host == "" {
		return ""
	}
	u := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(getStr("DB_USER", "postgres"), os.Getenv("DB_PASSWORD")),
		Host:   host + ":" + getStr("DB_PORT", "5432"),
		Path:   "/" + getStr("DB_NAME", "postgres"),
	}
	q := url.Values{}
	q.Set("sslmode", getStr("DB_SSLMODE", "require"))
	u.RawQuery = q.Encode()
	return u.String()
}

// IsProduction reports whether the app runs in production mode.
func (c *Config) IsProduction() bool { return c.Env == "production" }

// BaseHost returns the host portion of BaseURL (used to prevent self-referencing links).
func (c *Config) BaseHost() string {
	u, err := url.Parse(c.BaseURL)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// Validate checks that required settings are present and sane.
func (c *Config) Validate() error {
	var errs []error
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL (or DB_HOST and related DB_* variables) is required"))
	}
	if len(c.JWTSecret) < 32 {
		errs = append(errs, errors.New("JWT_SECRET must be at least 32 characters"))
	}
	if u, err := url.Parse(c.BaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		errs = append(errs, fmt.Errorf("BASE_URL %q must be an absolute http(s) URL", c.BaseURL))
	}
	if c.ShortCodeLength < 5 || c.ShortCodeLength > 16 {
		errs = append(errs, errors.New("SHORT_CODE_LENGTH must be between 5 and 16"))
	}
	if c.BcryptCost < 4 || c.BcryptCost > 31 {
		errs = append(errs, errors.New("BCRYPT_COST must be between 4 and 31"))
	}
	if c.AccessTokenTTL <= 0 || c.RefreshTokenTTL <= c.AccessTokenTTL {
		errs = append(errs, errors.New("token TTLs must be positive and REFRESH_TOKEN_TTL > ACCESS_TOKEN_TTL"))
	}
	if c.ClickWorkers < 1 || c.ClickQueueSize < 1 {
		errs = append(errs, errors.New("CLICK_WORKERS and CLICK_QUEUE_SIZE must be >= 1"))
	}
	if c.IsProduction() && !c.CookieSecure {
		errs = append(errs, errors.New("COOKIE_SECURE must be true in production"))
	}
	return errors.Join(errs...)
}

func getStr(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func getInt(key string, def int) int {
	if v, err := strconv.Atoi(getStr(key, "")); err == nil {
		return v
	}
	return def
}

func getBool(key string, def bool) bool {
	if v, err := strconv.ParseBool(getStr(key, "")); err == nil {
		return v
	}
	return def
}

func getDuration(key string, def time.Duration) time.Duration {
	if v, err := time.ParseDuration(getStr(key, "")); err == nil {
		return v
	}
	return def
}

func getList(key string, def []string) []string {
	raw := getStr(key, "")
	if raw == "" {
		return def
	}
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
