package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"

	"urlshortener/internal/auth"
	"urlshortener/internal/cache"
	"urlshortener/internal/handlers"
	"urlshortener/internal/middleware"
	"urlshortener/internal/repository/memory"
	"urlshortener/internal/services"
	"urlshortener/internal/validators"
)

type testServer struct {
	*httptest.Server
	store *memory.Store
	rec   *services.ClickRecorder
}

func newServer(t *testing.T, opts Options) *testServer {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mr := miniredis.RunT(t)
	c := cache.NewRedisFromClient(redis.NewClient(&redis.Options{Addr: mr.Addr()}))
	st := memory.New()
	jwtm := auth.NewTokenManager("route-test-secret-route-test-secret-1", "test", 15*time.Minute)
	authSvc := services.NewAuthService(st.Users(), st.Tokens(), auth.NewPasswordHasher(bcrypt.MinCost), jwtm, c, 24*time.Hour, log)
	urlSvc := services.NewURLService(st.URLs(), c, services.RandomCodeGenerator{}, services.URLPolicy{
		BaseURL: "http://sho.rt", ShortCodeLength: 7, GuestLinkTTL: time.Hour,
		Validation: validators.URLPolicy{MaxLength: 2048, SelfHost: "sho.rt"},
	}, log)
	rec := services.NewClickRecorder(st.Clicks(), log, 100, 1)
	h := handlers.New(handlers.Deps{
		Auth: authSvc, URLs: urlSvc, Log: log, FrontendURL: "http://app.test",
		Redirects:      services.NewRedirectService(st.URLs(), c, rec, time.Hour, time.Minute, log),
		Analytics:      services.NewAnalyticsService(st.Clicks(), urlSvc),
		Checks:         map[string]handlers.Check{"postgres": func(context.Context) error { return nil }, "redis": c.Ping},
		RequiredChecks: map[string]bool{"postgres": true},
	})
	if opts.RateAPIPerMin == 0 {
		opts = Options{CORSAllowedOrigins: []string{"http://app.test"}, RateAPIPerMin: 1000, RateAuthPerMin: 1000, RateCreatePerMin: 1000, RateRedirectPerMin: 1000}
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	srv := httptest.NewServer(New(ctx, h, middleware.NewAuthenticator(jwtm, authSvc.IsAccessTokenRevoked, log), log, opts))
	t.Cleanup(srv.Close)
	return &testServer{Server: srv, store: st, rec: rec}
}

// client is a browser-like client: cookie jar, no automatic redirects.
type client struct {
	t     *testing.T
	base  string
	http  *http.Client
	token string
}

func (s *testServer) client(t *testing.T) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: s.URL, http: &http.Client{
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *client) do(method, path string, body any, out any) *http.Response {
	c.t.Helper()
	var rdr io.Reader
	if body != nil {
		if s, ok := body.(string); ok {
			rdr = strings.NewReader(s)
		} else {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
	}
	req, _ := http.NewRequest(method, c.base+path, rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	return resp
}

type authResp struct {
	AccessToken string `json:"access_token"`
	User        struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	} `json:"user"`
}

type errResp struct {
	Error struct {
		Code   string            `json:"code"`
		Fields map[string]string `json:"fields"`
	} `json:"error"`
}

type urlResp struct {
	ID         string `json:"id"`
	ShortCode  string `json:"short_code"`
	ShortURL   string `json:"short_url"`
	Status     string `json:"status"`
	ClickCount int64  `json:"click_count"`
}

func (c *client) register(email string) {
	c.t.Helper()
	var ar authResp
	resp := c.do("POST", "/api/v1/auth/register", map[string]string{"email": email, "password": "password123", "name": "Test"}, &ar)
	if resp.StatusCode != http.StatusCreated || ar.AccessToken == "" {
		c.t.Fatalf("register: %d", resp.StatusCode)
	}
	c.token = ar.AccessToken
}

func TestHealthAndReady(t *testing.T) {
	s := newServer(t, Options{})
	c := s.client(t)
	if r := c.do("GET", "/health", nil, nil); r.StatusCode != 200 {
		t.Fatalf("health %d", r.StatusCode)
	}
	var ready map[string]any
	if r := c.do("GET", "/ready", nil, &ready); r.StatusCode != 200 || ready["status"] != "ready" {
		t.Fatalf("ready %d %v", r.StatusCode, ready)
	}
}

func TestAuthFlowWithCookies(t *testing.T) {
	s := newServer(t, Options{})
	c := s.client(t)

	var ar authResp
	resp := c.do("POST", "/api/v1/auth/register", map[string]string{"email": "a@example.com", "password": "password123", "name": "A"}, &ar)
	if resp.StatusCode != 201 {
		t.Fatalf("register %d", resp.StatusCode)
	}
	cookie := resp.Header.Get("Set-Cookie")
	for _, want := range []string{"refresh_token=", "HttpOnly", "SameSite=Strict", "Path=/api/v1/auth"} {
		if !strings.Contains(cookie, want) {
			t.Fatalf("cookie %q missing %q", cookie, want)
		}
	}
	if strings.Contains(resp.Header.Get("Cache-Control"), "no-store") == false {
		t.Fatal("auth responses must not be cached")
	}

	// /me requires a token.
	if r := c.do("GET", "/api/v1/auth/me", nil, nil); r.StatusCode != 401 {
		t.Fatalf("me without token %d", r.StatusCode)
	}
	c.token = ar.AccessToken
	var me map[string]map[string]any
	if r := c.do("GET", "/api/v1/auth/me", nil, &me); r.StatusCode != 200 || me["user"]["email"] != "a@example.com" {
		t.Fatalf("me %d %v", r.StatusCode, me)
	}
	if _, leaked := me["user"]["password_hash"]; leaked {
		t.Fatal("password hash must never be serialised")
	}

	// Refresh uses only the cookie.
	c.token = ""
	var refreshed authResp
	if r := c.do("POST", "/api/v1/auth/refresh", nil, &refreshed); r.StatusCode != 200 || refreshed.AccessToken == "" {
		t.Fatalf("refresh %d", r.StatusCode)
	}

	// Logout revokes the access token and the refresh cookie.
	c.token = refreshed.AccessToken
	if r := c.do("POST", "/api/v1/auth/logout", nil, nil); r.StatusCode != 204 {
		t.Fatalf("logout %d", r.StatusCode)
	}
	if r := c.do("GET", "/api/v1/auth/me", nil, nil); r.StatusCode != 401 {
		t.Fatalf("revoked access token still accepted: %d", r.StatusCode)
	}
	c.token = ""
	if r := c.do("POST", "/api/v1/auth/refresh", nil, nil); r.StatusCode != 401 {
		t.Fatalf("refresh after logout %d", r.StatusCode)
	}

	// Login with wrong password.
	var e errResp
	if r := c.do("POST", "/api/v1/auth/login", map[string]string{"email": "a@example.com", "password": "nope12345"}, &e); r.StatusCode != 401 || e.Error.Code != "unauthorized" {
		t.Fatalf("bad login %d %+v", r.StatusCode, e)
	}
}

func TestURLLifecycleAndRedirect(t *testing.T) {
	s := newServer(t, Options{})
	c := s.client(t)
	c.register("owner@example.com")

	var u urlResp
	resp := c.do("POST", "/api/v1/urls", map[string]any{"url": "https://example.com/landing", "alias": "promo-1", "max_clicks": 5}, &u)
	if resp.StatusCode != 201 || u.ShortURL != "http://sho.rt/promo-1" || resp.Header.Get("Location") == "" {
		t.Fatalf("create %d %+v", resp.StatusCode, u)
	}

	// Redirect.
	anon := s.client(t)
	r := anon.do("GET", "/promo-1", nil, nil)
	if r.StatusCode != http.StatusFound || r.Header.Get("Location") != "https://example.com/landing" {
		t.Fatalf("redirect %d %q", r.StatusCode, r.Header.Get("Location"))
	}

	// Edit destination and deactivate.
	var upd urlResp
	if r := c.do("PUT", "/api/v1/urls/"+u.ID, map[string]any{"original_url": "https://example.com/v2", "is_active": false}, &upd); r.StatusCode != 200 || upd.Status != "inactive" {
		t.Fatalf("update %d %+v", r.StatusCode, upd)
	}
	if r := anon.do("GET", "/promo-1", nil, nil); r.StatusCode != http.StatusGone {
		t.Fatalf("inactive link should be 410, got %d", r.StatusCode)
	}
	c.do("PUT", "/api/v1/urls/"+u.ID, map[string]any{"is_active": true}, nil)
	if r := anon.do("GET", "/promo-1", nil, nil); r.Header.Get("Location") != "https://example.com/v2" {
		t.Fatalf("expected updated destination, got %q", r.Header.Get("Location"))
	}

	// List + analytics.
	var page struct {
		Items      []urlResp `json:"items"`
		TotalItems int       `json:"total_items"`
	}
	if r := c.do("GET", "/api/v1/urls?sort=click_count&order=desc&search=promo", nil, &page); r.StatusCode != 200 || page.TotalItems != 1 {
		t.Fatalf("list %d %+v", r.StatusCode, page)
	}
	if err := s.rec.Close(context.Background()); err != nil { // flush async clicks
		t.Fatal(err)
	}
	var ov map[string]any
	if r := c.do("GET", "/api/v1/analytics/overview?days=7", nil, &ov); r.StatusCode != 200 || ov["total_clicks"].(float64) != 2 {
		t.Fatalf("overview %d %v", r.StatusCode, ov["total_clicks"])
	}
	if r := c.do("GET", "/api/v1/analytics/urls/"+u.ID, nil, nil); r.StatusCode != 200 {
		t.Fatalf("url analytics %d", r.StatusCode)
	}
	var clicks map[string]any
	if r := c.do("GET", "/api/v1/analytics/urls/"+u.ID+"/clicks", nil, &clicks); r.StatusCode != 200 || clicks["total_items"].(float64) != 2 {
		t.Fatalf("clicks %d %v", r.StatusCode, clicks)
	}

	// QR code.
	qr := anon.do("GET", "/api/v1/qr/promo-1?size=200", nil, nil)
	if qr.StatusCode != 200 || qr.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("qr %d %s", qr.StatusCode, qr.Header.Get("Content-Type"))
	}

	// Delete -> 410 and gone from list.
	if r := c.do("DELETE", "/api/v1/urls/"+u.ID, nil, nil); r.StatusCode != 204 {
		t.Fatalf("delete %d", r.StatusCode)
	}
	if r := anon.do("GET", "/promo-1", nil, nil); r.StatusCode != http.StatusGone {
		t.Fatalf("deleted link should be 410, got %d", r.StatusCode)
	}
	if r := c.do("GET", "/api/v1/urls/"+u.ID, nil, nil); r.StatusCode != 404 {
		t.Fatalf("deleted link GET %d", r.StatusCode)
	}
	if r := anon.do("GET", "/doesnotexist", nil, nil); r.StatusCode != 404 {
		t.Fatalf("unknown code %d", r.StatusCode)
	}
}

func TestAuthorizationBetweenUsers(t *testing.T) {
	s := newServer(t, Options{})
	alice, bob := s.client(t), s.client(t)
	alice.register("alice@example.com")
	bob.register("bob@example.com")

	var u urlResp
	alice.do("POST", "/api/v1/urls", map[string]any{"url": "https://example.com/private"}, &u)
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/v1/urls/" + u.ID},
		{"PUT", "/api/v1/urls/" + u.ID},
		{"DELETE", "/api/v1/urls/" + u.ID},
		{"GET", "/api/v1/analytics/urls/" + u.ID},
		{"GET", "/api/v1/analytics/urls/" + u.ID + "/clicks"},
	} {
		var body any
		if tc.method == "PUT" {
			body = map[string]any{"original_url": "https://evil.example.com"}
		}
		if r := bob.do(tc.method, tc.path, body, nil); r.StatusCode != 404 {
			t.Errorf("%s %s by another user = %d, want 404", tc.method, tc.path, r.StatusCode)
		}
	}
	// Unauthenticated management is rejected.
	anon := s.client(t)
	for _, p := range []string{"/api/v1/urls", "/api/v1/analytics/overview"} {
		if r := anon.do("GET", p, nil, nil); r.StatusCode != 401 {
			t.Errorf("GET %s anonymous = %d", p, r.StatusCode)
		}
	}
	// A garbage token is rejected even on optional-auth endpoints.
	anon.token = "garbage"
	if r := anon.do("POST", "/api/v1/urls", map[string]any{"url": "https://example.com"}, nil); r.StatusCode != 401 {
		t.Errorf("invalid token on create = %d", r.StatusCode)
	}
}

func TestGuestShortening(t *testing.T) {
	s := newServer(t, Options{})
	anon := s.client(t)
	var u urlResp
	if r := anon.do("POST", "/api/v1/urls", map[string]any{"url": "https://example.com/guest"}, &u); r.StatusCode != 201 || u.ShortCode == "" {
		t.Fatalf("guest create %d", r.StatusCode)
	}
	var e errResp
	if r := anon.do("POST", "/api/v1/urls", map[string]any{"url": "https://example.com", "alias": "guest-alias"}, &e); r.StatusCode != 422 || e.Error.Fields["alias"] == "" {
		t.Fatalf("guest alias %d %+v", r.StatusCode, e)
	}
}

func TestInvalidInputs(t *testing.T) {
	s := newServer(t, Options{})
	c := s.client(t)
	c.register("v@example.com")
	cases := []struct {
		name   string
		body   any
		status int
		code   string
	}{
		{"malformed json", `{"url":`, 422, "validation_error"},
		{"unknown field", map[string]any{"url": "https://example.com", "admin": true}, 422, "validation_error"},
		{"wrong type", map[string]any{"url": 42}, 422, "validation_error"},
		{"dangerous scheme", map[string]any{"url": "javascript:alert(1)"}, 422, "validation_error"},
		{"reserved alias", map[string]any{"url": "https://example.com", "alias": "api"}, 422, "validation_error"},
		{"too large", `{"url":"https://example.com/` + strings.Repeat("a", 2<<20) + `"}`, 413, "payload_too_large"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var e errResp
			r := c.do("POST", "/api/v1/urls", tc.body, &e)
			if r.StatusCode != tc.status || e.Error.Code != tc.code {
				t.Fatalf("got %d %q, want %d %q", r.StatusCode, e.Error.Code, tc.status, tc.code)
			}
		})
	}
	if r := c.do("GET", "/api/v1/urls/not-a-uuid", nil, nil); r.StatusCode != 404 {
		t.Fatalf("bad uuid %d", r.StatusCode)
	}
	var e errResp
	c.do("POST", "/api/v1/urls", map[string]any{"url": "https://example.com", "alias": "dup-alias"}, nil)
	if r := c.do("POST", "/api/v1/urls", map[string]any{"url": "https://example.com", "alias": "dup-alias"}, &e); r.StatusCode != 409 {
		t.Fatalf("duplicate alias %d", r.StatusCode)
	}
}

func TestRateLimitAndCORS(t *testing.T) {
	s := newServer(t, Options{CORSAllowedOrigins: []string{"http://app.test"}, RateAPIPerMin: 1000, RateAuthPerMin: 2, RateCreatePerMin: 1000, RateRedirectPerMin: 1000})
	c := s.client(t)
	var last *http.Response
	for i := 0; i < 3; i++ {
		last = c.do("POST", "/api/v1/auth/login", map[string]string{"email": "x@example.com", "password": "password1"}, nil)
	}
	if last.StatusCode != http.StatusTooManyRequests || last.Header.Get("Retry-After") == "" {
		t.Fatalf("expected 429 with Retry-After, got %d", last.StatusCode)
	}

	req, _ := http.NewRequest("OPTIONS", s.URL+"/api/v1/urls", nil)
	req.Header.Set("Origin", "http://app.test")
	req.Header.Set("Access-Control-Request-Method", "POST")
	resp, _ := http.DefaultClient.Do(req)
	if resp.Header.Get("Access-Control-Allow-Origin") != "http://app.test" || resp.Header.Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("CORS preflight headers wrong: %v", resp.Header)
	}
	req.Header.Set("Origin", "http://evil.test")
	resp, _ = http.DefaultClient.Do(req)
	if resp.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("disallowed origin must not be echoed")
	}
}
