package repository_test

// Integration tests against a real PostgreSQL. They run only when
// TEST_DATABASE_URL is set, e.g.:
//
//	TEST_DATABASE_URL=postgres://app:testpass@localhost:55432/urlshortener_test?sslmode=disable go test ./...
//
// WARNING: the target database is wiped (all migrations rolled back).

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"urlshortener/internal/database"
	"urlshortener/internal/models"
	"urlshortener/internal/repository"
	"urlshortener/migrations"
)

func setup(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration tests")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	m, err := database.NewMigrator(pool, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Down(ctx, 100); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if _, err := m.Up(ctx); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	return pool
}

func TestMigrationsUpDownUp(t *testing.T) {
	pool := setup(t)
	ctx := context.Background()
	m, _ := database.NewMigrator(pool, migrations.FS)

	st, err := m.Status(ctx)
	if err != nil || len(st) != 4 {
		t.Fatalf("status: %v %v", st, err)
	}
	for _, s := range st {
		if !s.Applied {
			t.Fatalf("migration %d not applied", s.Version)
		}
	}
	if again, _ := m.Up(ctx); len(again) != 0 {
		t.Fatalf("up must be idempotent, applied %v", again)
	}
	down, err := m.Down(ctx, 4)
	if err != nil || len(down) != 4 || down[0] != 4 {
		t.Fatalf("down: %v %v", down, err)
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_name IN ('users','urls','refresh_tokens','click_events')`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d tables remain after full rollback", n)
	}
	if up, err := m.Up(ctx); err != nil || len(up) != 4 {
		t.Fatalf("re-up: %v %v", up, err)
	}
}

func TestUsersAndTokens(t *testing.T) {
	pool := setup(t)
	ctx := context.Background()
	users := repository.NewPostgresUsers(pool)
	tokens := repository.NewPostgresTokens(pool)

	u := &models.User{Email: "Mixed@Example.com", Name: "M", PasswordHash: "hash"}
	if err := users.Create(ctx, u); err != nil || u.ID == uuid.Nil {
		t.Fatalf("create: %v", err)
	}
	if err := users.Create(ctx, &models.User{Email: "mixed@example.COM", Name: "x", PasswordHash: "h"}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("case-insensitive duplicate email allowed: %v", err)
	}
	if got, err := users.GetByEmail(ctx, "MIXED@example.com"); err != nil || got.ID != u.ID {
		t.Fatalf("get by email: %v", err)
	}
	if _, err := users.GetByID(ctx, uuid.New()); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("missing user: %v", err)
	}
	if got, _ := users.UpdateName(ctx, u.ID, "New"); got.Name != "New" {
		t.Fatal("update name")
	}

	fam := uuid.New()
	t1 := &models.RefreshToken{UserID: u.ID, FamilyID: fam, TokenHash: "h1", ExpiresAt: time.Now().Add(time.Hour)}
	if err := tokens.Create(ctx, t1); err != nil {
		t.Fatal(err)
	}
	t2 := &models.RefreshToken{UserID: u.ID, FamilyID: fam, TokenHash: "h2", ExpiresAt: time.Now().Add(time.Hour)}
	if err := tokens.Rotate(ctx, t1.ID, t2); err != nil {
		t.Fatal(err)
	}
	if err := tokens.Rotate(ctx, t1.ID, &models.RefreshToken{UserID: u.ID, FamilyID: fam, TokenHash: "h3", ExpiresAt: time.Now()}); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("double rotation must fail: %v", err)
	}
	if got, _ := tokens.GetByHash(ctx, "h3"); got != nil {
		t.Fatal("failed rotation must roll back the insert")
	}
	_ = tokens.RevokeFamily(ctx, fam)
	if got, _ := tokens.GetByHash(ctx, "h2"); got.RevokedAt == nil {
		t.Fatal("family revoke")
	}
	_ = tokens.Create(ctx, &models.RefreshToken{UserID: u.ID, FamilyID: uuid.New(), TokenHash: "old", ExpiresAt: time.Now().Add(-time.Hour)})
	if n, _ := tokens.DeleteExpired(ctx, time.Now()); n != 1 {
		t.Fatalf("delete expired = %d", n)
	}
}

func TestURLsAndClicks(t *testing.T) {
	pool := setup(t)
	ctx := context.Background()
	users := repository.NewPostgresUsers(pool)
	urls := repository.NewPostgresURLs(pool)
	clicks := repository.NewPostgresClicks(pool)
	now := time.Now()

	owner := &models.User{Email: "o@example.com", Name: "O", PasswordHash: "h"}
	other := &models.User{Email: "x@example.com", Name: "X", PasswordHash: "h"}
	_ = users.Create(ctx, owner)
	_ = users.Create(ctx, other)

	mk := func(code, dest string, mod func(*models.URL)) *models.URL {
		u := &models.URL{UserID: &owner.ID, ShortCode: code, OriginalURL: dest, IsActive: true}
		if mod != nil {
			mod(u)
		}
		if err := urls.Create(ctx, u); err != nil {
			t.Fatalf("create %s: %v", code, err)
		}
		return u
	}
	a := mk("aaaaaaa", "https://alpha.example.com/100%_off", nil)
	b := mk("bbbbbbb", "https://beta.example.com", nil)
	limited := mk("limit01", "https://gamma.example.com", func(u *models.URL) { m := int64(2); u.MaxClicks = &m })
	exp := now.Add(-time.Minute)
	mk("expired", "https://delta.example.com", func(u *models.URL) { u.ExpiresAt = &exp })
	mk("inactiv", "https://eps.example.com", func(u *models.URL) { u.IsActive = false })

	if err := urls.Create(ctx, &models.URL{ShortCode: "aaaaaaa", OriginalURL: "https://x.com", IsActive: true}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("duplicate code: %v", err)
	}
	if _, err := urls.GetByID(ctx, other.ID, a.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Fatal("other user must not read the link")
	}

	// Click limit enforced atomically.
	for i := 0; i < 2; i++ {
		if err := urls.ConsumeClick(ctx, limited.ID, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := urls.ConsumeClick(ctx, limited.ID, now); !errors.Is(err, repository.ErrLimitReached) {
		t.Fatalf("limit not enforced: %v", err)
	}

	// Click events.
	rec := func(u *models.URL, ref, dev, br string, at time.Time) {
		if err := clicks.Record(ctx, models.ClickEvent{URLID: u.ID, ClickedAt: at, ReferrerDomain: ref, DeviceType: dev, Browser: br, OS: "Windows"}, true); err != nil {
			t.Fatal(err)
		}
	}
	rec(a, "google.com", "desktop", "Chrome", now)
	rec(a, "google.com", "mobile", "Safari", now.Add(-24*time.Hour))
	rec(a, "", "desktop", "Chrome", now.Add(-3*24*time.Hour))
	rec(b, "t.co", "desktop", "Firefox", now)

	// List: search with LIKE wildcards matched literally, filters, sort, pagination.
	list := func(p models.URLListParams) ([]models.URL, int) {
		if p.Page == 0 {
			p.Page = 1
		}
		if p.PageSize == 0 {
			p.PageSize = 10
		}
		items, total, err := urls.List(ctx, owner.ID, p, now)
		if err != nil {
			t.Fatal(err)
		}
		return items, total
	}
	if _, total := list(models.URLListParams{Search: "100%_"}); total != 1 {
		t.Fatalf("literal wildcard search total = %d", total)
	}
	if _, total := list(models.URLListParams{Search: "%"}); total != 1 {
		t.Fatalf("'%%' must match literally, total = %d", total)
	}
	for status, want := range map[string]int{"": 5, "active": 2, "expired": 2, "inactive": 1} {
		if _, total := list(models.URLListParams{Status: status}); total != want {
			t.Errorf("status %q total = %d want %d", status, total, want)
		}
	}
	items, total := list(models.URLListParams{Sort: "click_count", Order: "desc", PageSize: 2})
	if total != 5 || items[0].ID != a.ID || len(items) != 2 {
		t.Fatalf("sort by clicks: total=%d first=%s", total, items[0].ShortCode)
	}
	if items, total := list(models.URLListParams{Page: 9, PageSize: 2}); len(items) != 0 || total != 5 {
		t.Fatalf("page past end: %d items total %d", len(items), total)
	}

	// Analytics queries.
	scope := models.ClickScope{UserID: &owner.ID}
	sum, err := clicks.Summary(ctx, owner.ID, now)
	if err != nil || sum.TotalURLs != 5 || sum.TotalClicks != 6 || sum.ActiveURLs != 2 || sum.ExpiredURLs != 2 || sum.InactiveURLs != 1 {
		t.Fatalf("summary %+v %v", sum, err)
	}
	daily, err := clicks.Series(ctx, scope, "day", now.AddDate(0, 0, -6), now)
	if err != nil || len(daily) != 7 {
		t.Fatalf("daily %v %v", daily, err)
	}
	var total7 int64
	for _, d := range daily {
		total7 += d.Count
	}
	if total7 != 4 || daily[6].Count != 2 {
		t.Fatalf("daily counts wrong: %+v", daily)
	}
	weekly, err := clicks.Series(ctx, models.ClickScope{URLID: &a.ID}, "week", now.AddDate(0, 0, -21), now)
	if err != nil || len(weekly) < 3 {
		t.Fatalf("weekly %v %v", weekly, err)
	}
	refs, _ := clicks.Breakdown(ctx, scope, models.DimReferrer, now.AddDate(0, 0, -30), 10)
	if len(refs) != 3 || refs[0].Label != "google.com" || refs[0].Count != 2 {
		t.Fatalf("referrers %+v", refs)
	}
	recent, n, _ := clicks.Recent(ctx, models.ClickScope{URLID: &a.ID}, 2, 0)
	if n != 3 || len(recent) != 2 || recent[0].ShortCode != "aaaaaaa" || !recent[0].ClickedAt.After(recent[1].ClickedAt) {
		t.Fatalf("recent %+v total %d", recent, n)
	}
	top, _ := clicks.TopURLs(ctx, owner.ID, 2)
	if len(top) != 2 || top[0].ID != a.ID {
		t.Fatalf("top %+v", top)
	}

	// Update incl. clearing expiry and alias conflict.
	newCode := "bbbbbbb"
	if _, err := urls.Update(ctx, owner.ID, a.ID, repository.URLUpdate{ShortCode: &newCode}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatalf("alias conflict: %v", err)
	}
	upd, err := urls.Update(ctx, owner.ID, a.ID, repository.URLUpdate{SetExpiresAt: true, ExpiresAt: nil, Title: ptr("T")})
	if err != nil || upd.ExpiresAt != nil || upd.Title != "T" {
		t.Fatalf("update: %+v %v", upd, err)
	}
	if _, err := urls.Update(ctx, other.ID, a.ID, repository.URLUpdate{Title: ptr("hack")}); !errors.Is(err, repository.ErrNotFound) {
		t.Fatal("other user must not update")
	}

	// Soft delete keeps code reserved.
	if _, err := urls.SoftDelete(ctx, owner.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := urls.GetByCode(ctx, "bbbbbbb"); got == nil || got.DeletedAt == nil {
		t.Fatal("soft-deleted row must remain addressable by code")
	}
	if err := urls.Create(ctx, &models.URL{ShortCode: "bbbbbbb", OriginalURL: "https://x.com", IsActive: true}); !errors.Is(err, repository.ErrDuplicate) {
		t.Fatal("deleted code must not be re-issued")
	}

	// Deleting a user cascades to URLs and clicks.
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, owner.ID); err != nil {
		t.Fatal(err)
	}
	var left int
	_ = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM urls) + (SELECT count(*) FROM click_events)`).Scan(&left)
	if left != 0 {
		t.Fatalf("cascade left %d rows", left)
	}
}

func ptr[T any](v T) *T { return &v }
