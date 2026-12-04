// Command api runs the URL shortener HTTP server.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"urlshortener/internal/auth"
	"urlshortener/internal/cache"
	"urlshortener/internal/config"
	"urlshortener/internal/database"
	"urlshortener/internal/handlers"
	"urlshortener/internal/middleware"
	"urlshortener/internal/repository"
	"urlshortener/internal/routes"
	"urlshortener/internal/services"
	"urlshortener/internal/validators"
	"urlshortener/migrations"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server exited with error", "err", err)
		os.Exit(1)
	}
}

func newLogger(level string) *slog.Logger {
	var l slog.Level
	switch strings.ToLower(level) {
	case "debug":
		l = slog.LevelDebug
	case "warn":
		l = slog.LevelWarn
	case "error":
		l = slog.LevelError
	default:
		l = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: l}))
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := newLogger(cfg.LogLevel)
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// ---- PostgreSQL ----
	pool, err := database.Connect(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	if cfg.AutoMigrate {
		m, err := database.NewMigrator(pool, migrations.FS)
		if err != nil {
			return err
		}
		applied, err := m.Up(ctx)
		if err != nil {
			return err
		}
		log.Info("migrations up to date", "applied", applied)
	}

	// ---- Redis (optional) ----
	var store cache.Store = cache.Noop{}
	if cfg.RedisURL != "" {
		rs, err := cache.NewRedis(cfg.RedisURL, cfg.RedisPassword)
		if err != nil {
			return err
		}
		defer rs.Close()
		pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		if err := rs.Ping(pctx); err != nil {
			// Start anyway: the cache degrades to PostgreSQL lookups.
			log.Warn("redis unreachable at startup; continuing with database fallback", "err", err)
		}
		cancel()
		store = rs
	} else {
		log.Warn("REDIS_URL not set; caching and access-token denylist disabled")
	}

	// ---- Wiring ----
	users := repository.NewPostgresUsers(pool)
	tokens := repository.NewPostgresTokens(pool)
	urlRepo := repository.NewPostgresURLs(pool)
	clickRepo := repository.NewPostgresClicks(pool)

	hasher := auth.NewPasswordHasher(cfg.BcryptCost)
	jwtm := auth.NewTokenManager(cfg.JWTSecret, cfg.JWTIssuer, cfg.AccessTokenTTL)
	authSvc := services.NewAuthService(users, tokens, hasher, jwtm, store, cfg.RefreshTokenTTL, log)
	urlSvc := services.NewURLService(urlRepo, store, services.RandomCodeGenerator{}, services.URLPolicy{
		BaseURL:         cfg.BaseURL,
		ShortCodeLength: cfg.ShortCodeLength,
		GuestLinkTTL:    cfg.GuestLinkTTL,
		Validation: validators.URLPolicy{
			MaxLength:           cfg.MaxURLLength,
			SelfHost:            cfg.BaseHost(),
			BlockedDomains:      cfg.BlockedDomains,
			AllowPrivateTargets: cfg.AllowPrivateTargets,
		},
	}, log)
	recorder := services.NewClickRecorder(clickRepo, log, cfg.ClickQueueSize, cfg.ClickWorkers)
	redirectSvc := services.NewRedirectService(urlRepo, store, recorder, cfg.CacheTTL, cfg.NegativeCacheTTL, log)
	analyticsSvc := services.NewAnalyticsService(clickRepo, urlSvc)

	checks := map[string]handlers.Check{"postgres": pool.Ping}
	if store.Enabled() {
		checks["redis"] = store.Ping
	}
	h := handlers.New(handlers.Deps{
		Auth: authSvc, URLs: urlSvc, Redirects: redirectSvc, Analytics: analyticsSvc, Log: log,
		Cookie:         handlers.CookieConfig{Secure: cfg.CookieSecure, Domain: cfg.CookieDomain},
		FrontendURL:    cfg.FrontendURL,
		Checks:         checks,
		RequiredChecks: map[string]bool{"postgres": true},
	})
	authn := middleware.NewAuthenticator(jwtm, authSvc.IsAccessTokenRevoked, log)
	router := routes.New(ctx, h, authn, log, routes.Options{
		CORSAllowedOrigins: cfg.CORSAllowedOrigins,
		TrustProxy:         cfg.TrustProxy,
		RateAPIPerMin:      cfg.RateLimitAPIPerMin,
		RateAuthPerMin:     cfg.RateLimitAuthPerMin,
		RateCreatePerMin:   cfg.RateLimitCreatePerMin,
		RateRedirectPerMin: cfg.RateLimitRedirectPerMin,
	})

	// Periodically purge expired refresh tokens.
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if n, err := authSvc.CleanupExpiredTokens(ctx); err != nil {
					log.Warn("token cleanup failed", "err", err)
				} else if n > 0 {
					log.Info("purged expired refresh tokens", "count", n)
				}
			}
		}
	}()

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 16,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Info("http server listening", "addr", cfg.HTTPAddr, "base_url", cfg.BaseURL, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	// ---- Graceful shutdown: stop accepting requests, then drain clicks ----
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("http shutdown", "err", err)
	}
	if err := recorder.Close(shutdownCtx); err != nil {
		log.Error("click queue drain incomplete", "err", err)
	}
	log.Info("shutdown complete")
	return nil
}
