package services

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"

	"urlshortener/internal/apperror"
	"urlshortener/internal/auth"
	"urlshortener/internal/cache"
	"urlshortener/internal/models"
	"urlshortener/internal/repository"
	"urlshortener/internal/repository/memory"
	"urlshortener/internal/validators"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

// syncSink records clicks synchronously so tests can assert immediately.
type syncSink struct {
	mu   sync.Mutex
	jobs []ClickJob
	repo interface {
		Record(context.Context, models.ClickEvent, bool) error
	}
}

func (s *syncSink) Enqueue(j ClickJob) {
	s.mu.Lock()
	s.jobs = append(s.jobs, j)
	s.mu.Unlock()
	if s.repo != nil {
		_ = s.repo.Record(context.Background(), j.Event, j.Count)
	}
}

// fixedGen returns predetermined codes, then falls back to random.
type fixedGen struct {
	codes   []string
	lengths []int
}

func (g *fixedGen) Generate(n int) (string, error) {
	g.lengths = append(g.lengths, n)
	if len(g.codes) > 0 {
		c := g.codes[0]
		g.codes = g.codes[1:]
		return c, nil
	}
	return RandomCodeGenerator{}.Generate(n)
}

type env struct {
	store     *memory.Store
	mr        *miniredis.Miniredis
	cache     *cache.RedisStore
	urls      *URLService
	redirects *RedirectService
	auth      *AuthService
	analytics *AnalyticsService
	sink      *syncSink
	gen       *fixedGen
}

func newEnv(t *testing.T) *env {
	t.Helper()
	mr := miniredis.RunT(t)
	c := cache.NewRedisFromClient(redis.NewClient(&redis.Options{Addr: mr.Addr()}))
	st := memory.New()
	gen := &fixedGen{}
	urls := NewURLService(st.URLs(), c, gen, URLPolicy{
		BaseURL: "https://sho.rt", ShortCodeLength: 7, GuestLinkTTL: 24 * time.Hour,
		Validation: validators.URLPolicy{MaxLength: 2048, SelfHost: "sho.rt"},
	}, discard)
	sink := &syncSink{repo: st.Clicks()}
	return &env{
		store: st, mr: mr, cache: c, urls: urls, sink: sink, gen: gen,
		redirects: NewRedirectService(st.URLs(), c, sink, time.Hour, 30*time.Second, discard),
		auth: NewAuthService(st.Users(), st.Tokens(), auth.NewPasswordHasher(bcrypt.MinCost),
			auth.NewTokenManager("test-secret-test-secret-test-secret-12", "test", 15*time.Minute), c, 7*24*time.Hour, discard),
		analytics: NewAnalyticsService(st.Clicks(), urls),
	}
}

func ptr[T any](v T) *T { return &v }

func wantKind(t *testing.T, err error, kind apperror.Kind) *apperror.Error {
	t.Helper()
	var ae *apperror.Error
	if !errors.As(err, &ae) || ae.Kind != kind {
		t.Fatalf("expected %s error, got %v", kind, err)
	}
	return ae
}

// ---------------------------------------------------------------- URL engine

func TestCreateGeneratesCompactUniqueCodes(t *testing.T) {
	e := newEnv(t)
	uid := uuid.New()
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		u, err := e.urls.Create(context.Background(), &uid, CreateURLInput{URL: "https://example.com/page"})
		if err != nil {
			t.Fatal(err)
		}
		if len(u.ShortCode) != 7 || !validators.IsValidShortCode(u.ShortCode) {
			t.Fatalf("bad code %q", u.ShortCode)
		}
		if seen[u.ShortCode] {
			t.Fatalf("duplicate code %q", u.ShortCode)
		}
		seen[u.ShortCode] = true
	}
	view := e.urls.View(&models.URL{ShortCode: "abc1234", IsActive: true})
	if view.ShortURL != "https://sho.rt/abc1234" || view.Status != models.StatusActive {
		t.Fatalf("view = %+v", view)
	}
}

func TestCreateRetriesOnCollision(t *testing.T) {
	e := newEnv(t)
	uid := uuid.New()
	e.store.FailCreateDuplicates = 5
	u, err := e.urls.Create(context.Background(), &uid, CreateURLInput{URL: "https://example.com"})
	if err != nil {
		t.Fatalf("expected success after retries, got %v", err)
	}
	// After 3 failed attempts at the base length the code grows.
	if got := e.gen.lengths; len(got) != 6 || got[0] != 7 || got[5] != 8 {
		t.Fatalf("generated lengths = %v", got)
	}
	if len(u.ShortCode) != 8 {
		t.Fatalf("code %q should have grown to 8 chars", u.ShortCode)
	}
}

func TestCreateGivesUpAfterMaxAttempts(t *testing.T) {
	e := newEnv(t)
	uid := uuid.New()
	e.store.FailCreateDuplicates = 100
	_, err := e.urls.Create(context.Background(), &uid, CreateURLInput{URL: "https://example.com"})
	wantKind(t, err, apperror.KindInternal)
}

func TestCreateSkipsReservedGeneratedCode(t *testing.T) {
	e := newEnv(t)
	e.gen.codes = []string{"api", "Zx9Kq2B"}
	uid := uuid.New()
	u, err := e.urls.Create(context.Background(), &uid, CreateURLInput{URL: "https://example.com"})
	if err != nil || u.ShortCode != "Zx9Kq2B" {
		t.Fatalf("got %v %v", u, err)
	}
}

func TestCreateCustomAlias(t *testing.T) {
	e := newEnv(t)
	uid := uuid.New()
	ctx := context.Background()
	u, err := e.urls.Create(ctx, &uid, CreateURLInput{URL: "https://example.com", Alias: "launch-2026"})
	if err != nil || u.ShortCode != "launch-2026" || !u.IsCustom {
		t.Fatalf("got %+v %v", u, err)
	}
	_, err = e.urls.Create(ctx, &uid, CreateURLInput{URL: "https://example.org", Alias: "launch-2026"})
	wantKind(t, err, apperror.KindConflict)

	_, err = e.urls.Create(ctx, &uid, CreateURLInput{URL: "https://example.org", Alias: "dashboard"})
	ae := wantKind(t, err, apperror.KindValidation)
	if ae.Fields["alias"] == "" {
		t.Fatal("expected alias field error")
	}
}

func TestCreateValidation(t *testing.T) {
	e := newEnv(t)
	uid := uuid.New()
	_, err := e.urls.Create(context.Background(), &uid, CreateURLInput{
		URL: "javascript:alert(1)", ExpiresAt: ptr(time.Now().Add(-time.Hour)), MaxClicks: ptr(int64(0)),
	})
	ae := wantKind(t, err, apperror.KindValidation)
	for _, f := range []string{"url", "expires_at", "max_clicks"} {
		if ae.Fields[f] == "" {
			t.Errorf("missing field error for %s: %v", f, ae.Fields)
		}
	}
}

func TestGuestRestrictions(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u, err := e.urls.Create(ctx, nil, CreateURLInput{URL: "https://example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if u.UserID != nil || u.ExpiresAt == nil || time.Until(*u.ExpiresAt) > 25*time.Hour {
		t.Fatalf("guest link should be anonymous and expire: %+v", u)
	}
	_, err = e.urls.Create(ctx, nil, CreateURLInput{URL: "https://example.com", Alias: "mine123", MaxClicks: ptr(int64(5))})
	ae := wantKind(t, err, apperror.KindValidation)
	if ae.Fields["alias"] == "" || ae.Fields["max_clicks"] == "" {
		t.Fatalf("expected guest feature errors: %v", ae.Fields)
	}
}

func TestOwnershipIsEnforced(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	owner, intruder := uuid.New(), uuid.New()
	u, _ := e.urls.Create(ctx, &owner, CreateURLInput{URL: "https://example.com"})

	_, err := e.urls.Get(ctx, intruder, u.ID)
	wantKind(t, err, apperror.KindNotFound)
	_, err = e.urls.Update(ctx, intruder, u.ID, UpdateURLInput{IsActive: ptr(false)})
	wantKind(t, err, apperror.KindNotFound)
	wantKind(t, e.urls.Delete(ctx, intruder, u.ID), apperror.KindNotFound)
	_, err = e.analytics.ForURL(ctx, intruder, u.ID, 30)
	wantKind(t, err, apperror.KindNotFound)

	page, _ := e.urls.List(ctx, intruder, models.URLListParams{})
	if page.TotalItems != 0 {
		t.Fatal("intruder must not see other users' links")
	}
}

func TestListFilterSortPaginate(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	uid := uuid.New()
	for i, dest := range []string{"https://alpha.com", "https://beta.com", "https://gamma.com"} {
		u, _ := e.urls.Create(ctx, &uid, CreateURLInput{URL: dest})
		for j := 0; j < i*2; j++ {
			_ = e.store.URLs().ConsumeClick(ctx, u.ID, time.Now())
		}
		time.Sleep(2 * time.Millisecond)
	}
	exp, _ := e.urls.Create(ctx, &uid, CreateURLInput{URL: "https://delta.com", ExpiresAt: ptr(time.Now().Add(time.Hour))})
	off, _ := e.urls.Create(ctx, &uid, CreateURLInput{URL: "https://epsilon.com"})
	_, _ = e.urls.Update(ctx, uid, off.ID, UpdateURLInput{IsActive: ptr(false)})
	e.urls.now = func() time.Time { return time.Now().Add(2 * time.Hour) } // delta now expired
	_ = exp

	page, _ := e.urls.List(ctx, uid, models.URLListParams{Sort: "click_count", Order: "desc", PageSize: 2})
	if page.TotalItems != 5 || page.TotalPages != 3 || page.Items[0].OriginalURL != "https://gamma.com" {
		t.Fatalf("sort/paginate wrong: %+v", page)
	}
	page, _ = e.urls.List(ctx, uid, models.URLListParams{Search: "BETA"})
	if page.TotalItems != 1 {
		t.Fatalf("search wrong: %d", page.TotalItems)
	}
	for status, want := range map[string]int{"active": 3, "expired": 1, "inactive": 1, "all": 5} {
		page, _ = e.urls.List(ctx, uid, models.URLListParams{Status: status})
		if page.TotalItems != want {
			t.Errorf("status %s: got %d want %d", status, page.TotalItems, want)
		}
	}
	_, err := e.urls.List(ctx, uid, models.URLListParams{Sort: "password_hash"})
	wantKind(t, err, apperror.KindValidation)
}

func TestUpdateClearsExpirationAndValidates(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	uid := uuid.New()
	u, _ := e.urls.Create(ctx, &uid, CreateURLInput{URL: "https://example.com", ExpiresAt: ptr(time.Now().Add(time.Hour)), MaxClicks: ptr(int64(3))})

	upd, err := e.urls.Update(ctx, uid, u.ID, UpdateURLInput{
		ExpiresAt: Optional[time.Time]{Set: true}, MaxClicks: Optional[int64]{Set: true},
		OriginalURL: ptr("https://example.org/new"), Title: ptr("New title"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if upd.ExpiresAt != nil || upd.MaxClicks != nil || upd.OriginalURL != "https://example.org/new" || upd.Title != "New title" {
		t.Fatalf("update not applied: %+v", upd)
	}
	_, err = e.urls.Update(ctx, uid, u.ID, UpdateURLInput{OriginalURL: ptr("ftp://x.com")})
	wantKind(t, err, apperror.KindValidation)
}

// ---------------------------------------------------------------- redirects & cache

func TestRedirectCacheMissThenHit(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	uid := uuid.New()
	u, _ := e.urls.Create(ctx, &uid, CreateURLInput{URL: "https://example.com/a"})

	if e.mr.Exists("url:" + u.ShortCode) {
		t.Fatal("should not be cached before first visit")
	}
	dest, err := e.redirects.Resolve(ctx, u.ShortCode, ClickMeta{UserAgent: "Mozilla/5.0 (iPhone)", Referer: "https://t.co/x?y=1"})
	if err != nil || dest != "https://example.com/a" {
		t.Fatalf("resolve: %q %v", dest, err)
	}
	if !e.mr.Exists("url:" + u.ShortCode) {
		t.Fatal("miss should populate the cache")
	}
	// Prove the next lookup is served from Redis: change the DB row behind the cache's back.
	_, _ = e.store.URLs().Update(ctx, uid, u.ID, repoUpdateDest("https://changed.example.com"))
	dest, _ = e.redirects.Resolve(ctx, u.ShortCode, ClickMeta{})
	if dest != "https://example.com/a" {
		t.Fatalf("expected cached destination, got %q", dest)
	}
	if n := len(e.store.ClickEvents()); n != 2 {
		t.Fatalf("expected 2 clicks recorded, got %d", n)
	}
	ev := e.store.ClickEvents()[0]
	if ev.ReferrerDomain != "t.co" || ev.DeviceType != "mobile" {
		t.Fatalf("click analytics wrong: %+v", ev)
	}
}

func TestUpdateAndDeleteInvalidateCache(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	uid := uuid.New()
	u, _ := e.urls.Create(ctx, &uid, CreateURLInput{URL: "https://example.com/old"})
	_, _ = e.redirects.Resolve(ctx, u.ShortCode, ClickMeta{})

	_, err := e.urls.Update(ctx, uid, u.ID, UpdateURLInput{OriginalURL: ptr("https://example.com/new")})
	if err != nil {
		t.Fatal(err)
	}
	if e.mr.Exists("url:" + u.ShortCode) {
		t.Fatal("update must invalidate cache")
	}
	if dest, _ := e.redirects.Resolve(ctx, u.ShortCode, ClickMeta{}); dest != "https://example.com/new" {
		t.Fatalf("stale destination %q", dest)
	}

	// Alias change invalidates the old code and the old code stops resolving.
	old := u.ShortCode
	_, _ = e.urls.Update(ctx, uid, u.ID, UpdateURLInput{Alias: ptr("renamed-link")})
	_, err = e.redirects.Resolve(ctx, old, ClickMeta{})
	wantKind(t, err, apperror.KindNotFound)

	_, _ = e.redirects.Resolve(ctx, "renamed-link", ClickMeta{})
	if err := e.urls.Delete(ctx, uid, u.ID); err != nil {
		t.Fatal(err)
	}
	_, err = e.redirects.Resolve(ctx, "renamed-link", ClickMeta{})
	if ae := wantKind(t, err, apperror.KindGone); ae.Reason != "deleted" {
		t.Fatalf("reason = %s", ae.Reason)
	}
}

func TestRedirectStates(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	uid := uuid.New()

	_, err := e.redirects.Resolve(ctx, "nope123", ClickMeta{})
	wantKind(t, err, apperror.KindNotFound)
	if !e.mr.Exists("url:nope123") {
		t.Fatal("unknown codes should be negatively cached")
	}
	// Creating that alias afterwards must clear the negative entry.
	_, _ = e.urls.Create(ctx, &uid, CreateURLInput{URL: "https://example.com", Alias: "nope123"})
	if _, err := e.redirects.Resolve(ctx, "nope123", ClickMeta{}); err != nil {
		t.Fatalf("new alias should resolve: %v", err)
	}

	_, err = e.redirects.Resolve(ctx, "../etc", ClickMeta{})
	wantKind(t, err, apperror.KindNotFound)

	off, _ := e.urls.Create(ctx, &uid, CreateURLInput{URL: "https://example.com"})
	_, _ = e.urls.Update(ctx, uid, off.ID, UpdateURLInput{IsActive: ptr(false)})
	_, err = e.redirects.Resolve(ctx, off.ShortCode, ClickMeta{})
	if ae := wantKind(t, err, apperror.KindGone); ae.Reason != "inactive" {
		t.Fatalf("reason = %s", ae.Reason)
	}
}

func TestRedirectExpiration(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	uid := uuid.New()
	u, _ := e.urls.Create(ctx, &uid, CreateURLInput{URL: "https://example.com", ExpiresAt: ptr(time.Now().Add(10 * time.Minute))})

	if _, err := e.redirects.Resolve(ctx, u.ShortCode, ClickMeta{}); err != nil {
		t.Fatal(err)
	}
	// Cache TTL is capped at the link's remaining lifetime.
	if ttl := e.mr.TTL("url:" + u.ShortCode); ttl > 10*time.Minute || ttl <= 0 {
		t.Fatalf("cache ttl %v should be bounded by expiry", ttl)
	}
	// Even if a cached entry survives, expiry is checked at read time.
	e.redirects.now = func() time.Time { return time.Now().Add(11 * time.Minute) }
	_, err := e.redirects.Resolve(ctx, u.ShortCode, ClickMeta{})
	if ae := wantKind(t, err, apperror.KindGone); ae.Reason != "expired" {
		t.Fatalf("reason = %s", ae.Reason)
	}
}

func TestRedirectClickLimit(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	uid := uuid.New()
	u, _ := e.urls.Create(ctx, &uid, CreateURLInput{URL: "https://example.com", MaxClicks: ptr(int64(2))})
	for i := 0; i < 2; i++ {
		if _, err := e.redirects.Resolve(ctx, u.ShortCode, ClickMeta{}); err != nil {
			t.Fatalf("click %d: %v", i, err)
		}
	}
	_, err := e.redirects.Resolve(ctx, u.ShortCode, ClickMeta{})
	if ae := wantKind(t, err, apperror.KindGone); ae.Reason != "limit_reached" {
		t.Fatalf("reason = %s", ae.Reason)
	}
	got, _ := e.urls.Get(ctx, uid, u.ID)
	if got.ClickCount != 2 {
		t.Fatalf("click count = %d, want exactly 2 (no double counting)", got.ClickCount)
	}
	for _, j := range e.sink.jobs {
		if j.Count {
			t.Fatal("limited links are counted synchronously; async job must not count again")
		}
	}
}

func TestRedirectFallsBackWhenRedisDown(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	uid := uuid.New()
	u, _ := e.urls.Create(ctx, &uid, CreateURLInput{URL: "https://example.com/fallback"})
	e.mr.Close()
	dest, err := e.redirects.Resolve(ctx, u.ShortCode, ClickMeta{})
	if err != nil || dest != "https://example.com/fallback" {
		t.Fatalf("expected DB fallback, got %q %v", dest, err)
	}
	// Management operations keep working too (invalidation failure is logged only).
	if _, err := e.urls.Update(ctx, uid, u.ID, UpdateURLInput{Title: ptr("x")}); err != nil {
		t.Fatalf("update with redis down: %v", err)
	}
}

func TestAnalyticsFailureDoesNotBreakRedirect(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	uid := uuid.New()
	u, _ := e.urls.Create(ctx, &uid, CreateURLInput{URL: "https://example.com"})
	e.store.RecordErr = errors.New("db write failed")
	rec := NewClickRecorder(e.store.Clicks(), discard, 1, 1)
	r := NewRedirectService(e.store.URLs(), e.cache, rec, time.Hour, time.Minute, discard)
	for i := 0; i < 5; i++ { // overflow the 1-slot queue to exercise the sync path
		if dest, err := r.Resolve(ctx, u.ShortCode, ClickMeta{}); err != nil || dest == "" {
			t.Fatalf("redirect must succeed even if analytics fail: %v", err)
		}
	}
	if err := rec.Close(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestClickRecorderDrainsOnClose(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	uid := uuid.New()
	u, _ := e.urls.Create(ctx, &uid, CreateURLInput{URL: "https://example.com"})
	rec := NewClickRecorder(e.store.Clicks(), discard, 100, 2)
	for i := 0; i < 50; i++ {
		rec.Enqueue(ClickJob{Event: models.ClickEvent{URLID: u.ID, ClickedAt: time.Now()}, Count: true})
	}
	if err := rec.Close(ctx); err != nil {
		t.Fatal(err)
	}
	got, _ := e.urls.Get(ctx, uid, u.ID)
	if got.ClickCount != 50 || len(e.store.ClickEvents()) != 50 {
		t.Fatalf("expected 50 persisted clicks, got count=%d events=%d", got.ClickCount, len(e.store.ClickEvents()))
	}
	rec.Enqueue(ClickJob{Event: models.ClickEvent{URLID: u.ID, ClickedAt: time.Now()}, Count: true}) // after close: still persisted
	if len(e.store.ClickEvents()) != 51 {
		t.Fatal("enqueue after close should persist synchronously")
	}
}

// ---------------------------------------------------------------- analytics

func TestAnalytics(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	uid := uuid.New()
	a, _ := e.urls.Create(ctx, &uid, CreateURLInput{URL: "https://a.com", IsPublicStats: true})
	b, _ := e.urls.Create(ctx, &uid, CreateURLInput{URL: "https://b.com"})
	chrome := "Mozilla/5.0 (Windows NT 10.0) Chrome/126.0 Safari/537.36"
	for i := 0; i < 3; i++ {
		_, _ = e.redirects.Resolve(ctx, a.ShortCode, ClickMeta{UserAgent: chrome, Referer: "https://news.ycombinator.com/"})
	}
	_, _ = e.redirects.Resolve(ctx, b.ShortCode, ClickMeta{UserAgent: "Mozilla/5.0 (iPhone) Safari/604.1"})

	ov, err := e.analytics.Overview(ctx, uid, 7)
	if err != nil {
		t.Fatal(err)
	}
	if ov.TotalURLs != 2 || ov.TotalClicks != 4 || ov.ActiveURLs != 2 || ov.ClicksPeriod != 4 {
		t.Fatalf("overview totals wrong: %+v", ov.URLSummary)
	}
	if len(ov.Daily) != 7 || ov.Daily[6].Count != 4 {
		t.Fatalf("daily series wrong: %+v", ov.Daily)
	}
	if ov.TopURLs[0].ID != a.ID || len(ov.RecentClicks) != 4 || len(ov.RecentURLs) != 2 {
		t.Fatalf("top/recent wrong: %+v", ov.TopURLs)
	}
	labels := map[string]int64{}
	for _, r := range ov.Referrers {
		labels[r.Label] = r.Count
	}
	if labels["news.ycombinator.com"] != 3 || labels["Direct"] != 1 {
		t.Fatalf("referrers wrong: %+v", ov.Referrers)
	}

	ua, err := e.analytics.ForURL(ctx, uid, a.ID, 30)
	if err != nil || ua.ClicksPeriod != 3 || ua.Browsers[0].Label != "Chrome" || len(ua.Weekly) == 0 {
		t.Fatalf("url analytics wrong: %+v %v", ua, err)
	}
	clicks, _ := e.analytics.Clicks(ctx, uid, a.ID, 1, 2)
	if clicks.TotalItems != 3 || len(clicks.Items) != 2 || clicks.TotalPages != 2 {
		t.Fatalf("click pagination wrong: %+v", clicks)
	}

	pub, err := e.analytics.Public(ctx, a.ShortCode)
	if err != nil || pub.ClickCount != 3 {
		t.Fatalf("public stats: %+v %v", pub, err)
	}
	_, err = e.analytics.Public(ctx, b.ShortCode)
	wantKind(t, err, apperror.KindNotFound)
}

// ---------------------------------------------------------------- auth

func TestRegisterLoginAndDuplicates(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u, pair, err := e.auth.Register(ctx, RegisterInput{Email: "Ada@Example.com", Password: "lovelace123", Name: "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != "ada@example.com" || u.PasswordHash == "lovelace123" || pair.AccessToken == "" || pair.RefreshToken == "" {
		t.Fatalf("register result wrong: %+v %+v", u, pair)
	}
	_, _, err = e.auth.Register(ctx, RegisterInput{Email: "ada@example.com", Password: "lovelace123", Name: "Ada"})
	wantKind(t, err, apperror.KindConflict)

	_, _, err = e.auth.Register(ctx, RegisterInput{Email: "bad", Password: "short", Name: ""})
	ae := wantKind(t, err, apperror.KindValidation)
	if len(ae.Fields) != 3 {
		t.Fatalf("expected 3 field errors: %v", ae.Fields)
	}

	if _, _, err := e.auth.Login(ctx, "ADA@example.com", "lovelace123"); err != nil {
		t.Fatalf("login: %v", err)
	}
	_, _, err = e.auth.Login(ctx, "ada@example.com", "wrong-pass1")
	wantKind(t, err, apperror.KindUnauthorized)
	_, _, err = e.auth.Login(ctx, "ghost@example.com", "whatever1")
	wantKind(t, err, apperror.KindUnauthorized)
}

func TestRefreshRotationAndReuseDetection(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, first, _ := e.auth.Register(ctx, RegisterInput{Email: "a@example.com", Password: "password1", Name: "A"})

	_, second, err := e.auth.Refresh(ctx, first.RefreshToken)
	if err != nil || second.RefreshToken == first.RefreshToken {
		t.Fatalf("refresh should rotate: %v", err)
	}
	// Reusing the old token is treated as theft: rejected and the family revoked.
	_, _, err = e.auth.Refresh(ctx, first.RefreshToken)
	wantKind(t, err, apperror.KindUnauthorized)
	_, _, err = e.auth.Refresh(ctx, second.RefreshToken)
	wantKind(t, err, apperror.KindUnauthorized)

	_, _, err = e.auth.Refresh(ctx, "")
	wantKind(t, err, apperror.KindUnauthorized)
	_, _, err = e.auth.Refresh(ctx, "made-up-token")
	wantKind(t, err, apperror.KindUnauthorized)
}

func TestRefreshExpired(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, pair, _ := e.auth.Register(ctx, RegisterInput{Email: "a@example.com", Password: "password1", Name: "A"})
	e.auth.now = func() time.Time { return time.Now().Add(8 * 24 * time.Hour) }
	_, _, err := e.auth.Refresh(ctx, pair.RefreshToken)
	wantKind(t, err, apperror.KindUnauthorized)
}

func TestLogoutRevokesSessionAndAccessToken(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, pair, _ := e.auth.Register(ctx, RegisterInput{Email: "a@example.com", Password: "password1", Name: "A"})
	claims, err := e.auth.jwt.Parse(pair.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if e.auth.IsAccessTokenRevoked(ctx, claims.ID) {
		t.Fatal("not yet revoked")
	}
	if err := e.auth.Logout(ctx, pair.RefreshToken, claims); err != nil {
		t.Fatal(err)
	}
	if !e.auth.IsAccessTokenRevoked(ctx, claims.ID) {
		t.Fatal("access token should be denylisted after logout")
	}
	_, _, err = e.auth.Refresh(ctx, pair.RefreshToken)
	wantKind(t, err, apperror.KindUnauthorized)
}

func TestChangePasswordRevokesOtherSessions(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	u, other, _ := e.auth.Register(ctx, RegisterInput{Email: "a@example.com", Password: "password1", Name: "A"})

	_, err := e.auth.ChangePassword(ctx, u.ID, "wrongpass1", "newpassword2")
	wantKind(t, err, apperror.KindValidation)

	fresh, err := e.auth.ChangePassword(ctx, u.ID, "password1", "newpassword2")
	if err != nil || fresh.RefreshToken == "" {
		t.Fatalf("change password: %v", err)
	}
	_, _, err = e.auth.Refresh(ctx, other.RefreshToken)
	wantKind(t, err, apperror.KindUnauthorized)
	if _, _, err := e.auth.Login(ctx, "a@example.com", "newpassword2"); err != nil {
		t.Fatal("new password should work")
	}
}

func TestOptionalUnmarshal(t *testing.T) {
	var in UpdateURLInput
	if err := jsonUnmarshal(`{"expires_at": null}`, &in); err != nil || !in.ExpiresAt.Set || in.ExpiresAt.Value != nil || in.MaxClicks.Set {
		t.Fatalf("null should set+clear: %+v %v", in, err)
	}
	in = UpdateURLInput{}
	if err := jsonUnmarshal(`{"max_clicks": 7}`, &in); err != nil || !in.MaxClicks.Set || *in.MaxClicks.Value != 7 || in.ExpiresAt.Set {
		t.Fatalf("value should set: %+v %v", in, err)
	}
}

func repoUpdateDest(dest string) repository.URLUpdate {
	return repository.URLUpdate{OriginalURL: &dest}
}

func jsonUnmarshal(s string, v any) error { return json.Unmarshal([]byte(s), v) }
