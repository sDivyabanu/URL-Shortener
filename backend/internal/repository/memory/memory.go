// Package memory provides thread-safe in-memory implementations of the
// repository interfaces. They mirror the PostgreSQL semantics closely enough
// for service- and handler-level tests to run without a database.
package memory

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"urlshortener/internal/models"
	"urlshortener/internal/repository"
)

// Store holds all in-memory tables and implements every repository interface
// through the accessor methods Users(), Tokens(), URLs() and Clicks().
type Store struct {
	mu     sync.Mutex
	users  map[uuid.UUID]*models.User
	tokens map[uuid.UUID]*models.RefreshToken
	urls   map[uuid.UUID]*models.URL
	clicks []models.ClickEvent

	// FailCreateDuplicates makes the next N URL creates fail with
	// ErrDuplicate, simulating short-code collisions.
	FailCreateDuplicates int
	// RecordErr, when set, is returned by Clicks().Record.
	RecordErr error
}

// New returns an empty Store.
func New() *Store {
	return &Store{
		users:  map[uuid.UUID]*models.User{},
		tokens: map[uuid.UUID]*models.RefreshToken{},
		urls:   map[uuid.UUID]*models.URL{},
	}
}

// Users returns the UserRepository view.
func (s *Store) Users() repository.UserRepository { return (*users)(s) }

// Tokens returns the TokenRepository view.
func (s *Store) Tokens() repository.TokenRepository { return (*tokens)(s) }

// URLs returns the URLRepository view.
func (s *Store) URLs() repository.URLRepository { return (*urls)(s) }

// Clicks returns the ClickRepository view.
func (s *Store) Clicks() repository.ClickRepository { return (*clicks)(s) }

// ClickEvents returns a copy of recorded click events.
func (s *Store) ClickEvents() []models.ClickEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]models.ClickEvent(nil), s.clicks...)
}

// ---------------- users ----------------

type users Store

func (r *users) Create(_ context.Context, u *models.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, e := range r.users {
		if strings.EqualFold(e.Email, u.Email) {
			return repository.ErrDuplicate
		}
	}
	u.ID = uuid.New()
	u.CreatedAt = time.Now()
	u.UpdatedAt = u.CreatedAt
	cp := *u
	r.users[u.ID] = &cp
	return nil
}

func (r *users) GetByID(_ context.Context, id uuid.UUID) (*models.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if u, ok := r.users[id]; ok {
		cp := *u
		return &cp, nil
	}
	return nil, repository.ErrNotFound
}

func (r *users) GetByEmail(_ context.Context, email string) (*models.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.users {
		if strings.EqualFold(u.Email, email) {
			cp := *u
			return &cp, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (r *users) UpdateName(_ context.Context, id uuid.UUID, name string) (*models.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return nil, repository.ErrNotFound
	}
	u.Name = name
	u.UpdatedAt = time.Now()
	cp := *u
	return &cp, nil
}

func (r *users) UpdatePassword(_ context.Context, id uuid.UUID, hash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return repository.ErrNotFound
	}
	u.PasswordHash = hash
	return nil
}

// ---------------- tokens ----------------

type tokens Store

func (r *tokens) Create(_ context.Context, t *models.RefreshToken) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.insert(t)
}

func (r *tokens) insert(t *models.RefreshToken) error {
	for _, e := range r.tokens {
		if e.TokenHash == t.TokenHash {
			return repository.ErrDuplicate
		}
	}
	t.ID = uuid.New()
	t.CreatedAt = time.Now()
	cp := *t
	r.tokens[t.ID] = &cp
	return nil
}

func (r *tokens) GetByHash(_ context.Context, hash string) (*models.RefreshToken, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, t := range r.tokens {
		if t.TokenHash == hash {
			cp := *t
			return &cp, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (r *tokens) Rotate(_ context.Context, oldID uuid.UUID, next *models.RefreshToken) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	old, ok := r.tokens[oldID]
	if !ok || old.RevokedAt != nil {
		return repository.ErrNotFound
	}
	now := time.Now()
	old.RevokedAt = &now
	return r.insert(next)
}

func (r *tokens) revokeWhere(match func(*models.RefreshToken) bool) {
	now := time.Now()
	for _, t := range r.tokens {
		if t.RevokedAt == nil && match(t) {
			t.RevokedAt = &now
		}
	}
}

func (r *tokens) RevokeFamily(_ context.Context, familyID uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.revokeWhere(func(t *models.RefreshToken) bool { return t.FamilyID == familyID })
	return nil
}

func (r *tokens) RevokeAllForUser(_ context.Context, userID uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.revokeWhere(func(t *models.RefreshToken) bool { return t.UserID == userID })
	return nil
}

func (r *tokens) DeleteExpired(_ context.Context, before time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var n int64
	for id, t := range r.tokens {
		if t.ExpiresAt.Before(before) {
			delete(r.tokens, id)
			n++
		}
	}
	return n, nil
}

// ---------------- urls ----------------

type urls Store

func (r *urls) Create(_ context.Context, u *models.URL) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.FailCreateDuplicates > 0 {
		r.FailCreateDuplicates--
		return repository.ErrDuplicate
	}
	for _, e := range r.urls {
		if e.ShortCode == u.ShortCode {
			return repository.ErrDuplicate
		}
	}
	u.ID = uuid.New()
	u.CreatedAt = time.Now()
	u.UpdatedAt = u.CreatedAt
	cp := *u
	r.urls[u.ID] = &cp
	return nil
}

func (r *urls) owned(userID, id uuid.UUID) (*models.URL, bool) {
	u, ok := r.urls[id]
	if !ok || u.DeletedAt != nil || u.UserID == nil || *u.UserID != userID {
		return nil, false
	}
	return u, true
}

func (r *urls) GetByID(_ context.Context, userID, id uuid.UUID) (*models.URL, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if u, ok := r.owned(userID, id); ok {
		cp := *u
		return &cp, nil
	}
	return nil, repository.ErrNotFound
}

func (r *urls) GetByCode(_ context.Context, code string) (*models.URL, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.urls {
		if u.ShortCode == code {
			cp := *u
			return &cp, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (r *urls) List(_ context.Context, userID uuid.UUID, p models.URLListParams, now time.Time) ([]models.URL, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	search := strings.ToLower(strings.TrimSpace(p.Search))
	var all []models.URL
	for _, u := range r.urls {
		if u.DeletedAt != nil || u.UserID == nil || *u.UserID != userID {
			continue
		}
		st := u.Status(now)
		switch p.Status {
		case "active":
			if st != models.StatusActive {
				continue
			}
		case "inactive":
			if st != models.StatusInactive {
				continue
			}
		case "expired":
			if st != models.StatusExpired && st != models.StatusExhausted {
				continue
			}
		}
		if search != "" && !strings.Contains(strings.ToLower(u.OriginalURL+" "+u.ShortCode+" "+u.Title), search) {
			continue
		}
		all = append(all, *u)
	}
	asc := strings.EqualFold(p.Order, "asc")
	sort.Slice(all, func(i, j int) bool {
		var less bool
		if p.Sort == "click_count" && all[i].ClickCount != all[j].ClickCount {
			less = all[i].ClickCount < all[j].ClickCount
		} else {
			less = all[i].CreatedAt.Before(all[j].CreatedAt)
		}
		if asc {
			return less
		}
		return !less
	})
	total := len(all)
	start := (p.Page - 1) * p.PageSize
	if start >= total {
		return nil, total, nil
	}
	end := min(start+p.PageSize, total)
	return all[start:end], total, nil
}

func (r *urls) Update(_ context.Context, userID, id uuid.UUID, upd repository.URLUpdate) (*models.URL, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.owned(userID, id)
	if !ok {
		return nil, repository.ErrNotFound
	}
	if upd.ShortCode != nil {
		for _, e := range r.urls {
			if e.ID != id && e.ShortCode == *upd.ShortCode {
				return nil, repository.ErrDuplicate
			}
		}
		u.ShortCode = *upd.ShortCode
		u.IsCustom = true
	}
	if upd.OriginalURL != nil {
		u.OriginalURL = *upd.OriginalURL
	}
	if upd.Title != nil {
		u.Title = *upd.Title
	}
	if upd.IsActive != nil {
		u.IsActive = *upd.IsActive
	}
	if upd.IsPublicStats != nil {
		u.IsPublicStats = *upd.IsPublicStats
	}
	if upd.SetExpiresAt {
		u.ExpiresAt = upd.ExpiresAt
	}
	if upd.SetMaxClicks {
		u.MaxClicks = upd.MaxClicks
	}
	u.UpdatedAt = time.Now()
	cp := *u
	return &cp, nil
}

func (r *urls) SoftDelete(_ context.Context, userID, id uuid.UUID) (*models.URL, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.owned(userID, id)
	if !ok {
		return nil, repository.ErrNotFound
	}
	now := time.Now()
	u.DeletedAt = &now
	u.IsActive = false
	cp := *u
	return &cp, nil
}

func (r *urls) ConsumeClick(_ context.Context, id uuid.UUID, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.urls[id]
	if !ok || u.DeletedAt != nil || (u.MaxClicks != nil && u.ClickCount >= *u.MaxClicks) {
		return repository.ErrLimitReached
	}
	u.ClickCount++
	u.LastClickedAt = &at
	return nil
}

// ---------------- clicks ----------------

type clicks Store

func (r *clicks) Record(_ context.Context, ev models.ClickEvent, countClick bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.RecordErr != nil {
		return r.RecordErr
	}
	u, ok := r.urls[ev.URLID]
	if !ok {
		return repository.ErrNotFound
	}
	ev.ShortCode = u.ShortCode
	r.clicks = append(r.clicks, ev)
	if countClick {
		u.ClickCount++
		if u.LastClickedAt == nil || ev.ClickedAt.After(*u.LastClickedAt) {
			t := ev.ClickedAt
			u.LastClickedAt = &t
		}
	}
	return nil
}

func (r *clicks) inScope(scope models.ClickScope, ev models.ClickEvent) bool {
	if scope.URLID != nil {
		return ev.URLID == *scope.URLID
	}
	u, ok := r.urls[ev.URLID]
	return ok && scope.UserID != nil && u.UserID != nil && *u.UserID == *scope.UserID && u.DeletedAt == nil
}

func (r *clicks) Summary(_ context.Context, userID uuid.UUID, now time.Time) (models.URLSummary, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var s models.URLSummary
	for _, u := range r.urls {
		if u.DeletedAt != nil || u.UserID == nil || *u.UserID != userID {
			continue
		}
		s.TotalURLs++
		s.TotalClicks += u.ClickCount
		switch u.Status(now) {
		case models.StatusActive:
			s.ActiveURLs++
		case models.StatusInactive:
			s.InactiveURLs++
		case models.StatusExpired, models.StatusExhausted:
			s.ExpiredURLs++
		}
	}
	return s, nil
}

func truncate(t time.Time, bucket string) time.Time {
	t = t.UTC()
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	if bucket == "week" {
		// ISO weeks start on Monday, matching PostgreSQL date_trunc('week').
		offset := (int(d.Weekday()) + 6) % 7
		d = d.AddDate(0, 0, -offset)
	}
	return d
}

func (r *clicks) Series(_ context.Context, scope models.ClickScope, bucket string, from, to time.Time) ([]models.DayCount, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	counts := map[string]int64{}
	start := truncate(from, bucket)
	for _, ev := range r.clicks {
		if r.inScope(scope, ev) && !ev.ClickedAt.Before(start) {
			counts[truncate(ev.ClickedAt, bucket).Format("2006-01-02")]++
		}
	}
	step := 1
	if bucket == "week" {
		step = 7
	}
	var out []models.DayCount
	for d := start; !d.After(truncate(to, bucket)); d = d.AddDate(0, 0, step) {
		key := d.Format("2006-01-02")
		out = append(out, models.DayCount{Date: key, Count: counts[key]})
	}
	return out, nil
}

func (r *clicks) Breakdown(_ context.Context, scope models.ClickScope, dim models.Dimension, since time.Time, limit int) ([]models.LabelCount, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	counts := map[string]int64{}
	for _, ev := range r.clicks {
		if !r.inScope(scope, ev) || ev.ClickedAt.Before(since) {
			continue
		}
		var label string
		switch dim {
		case models.DimReferrer:
			label = ev.ReferrerDomain
		case models.DimDevice:
			label = ev.DeviceType
		case models.DimBrowser:
			label = ev.Browser
		case models.DimOS:
			label = ev.OS
		}
		counts[label]++
	}
	out := make([]models.LabelCount, 0, len(counts))
	for l, c := range counts {
		out = append(out, models.LabelCount{Label: l, Count: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Label < out[j].Label
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *clicks) Recent(_ context.Context, scope models.ClickScope, limit, offset int) ([]models.ClickEvent, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var all []models.ClickEvent
	for _, ev := range r.clicks {
		if r.inScope(scope, ev) {
			all = append(all, ev)
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].ClickedAt.After(all[j].ClickedAt) })
	total := len(all)
	if offset >= total {
		return nil, total, nil
	}
	return all[offset:min(offset+limit, total)], total, nil
}

func (r *clicks) TopURLs(_ context.Context, userID uuid.UUID, limit int) ([]models.TopURL, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []models.TopURL
	for _, u := range r.urls {
		if u.DeletedAt == nil && u.UserID != nil && *u.UserID == userID && u.ClickCount > 0 {
			out = append(out, models.TopURL{ID: u.ID, ShortCode: u.ShortCode, OriginalURL: u.OriginalURL, Title: u.Title, ClickCount: u.ClickCount})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ClickCount > out[j].ClickCount })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
