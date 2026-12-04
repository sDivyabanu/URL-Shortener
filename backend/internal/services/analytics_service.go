package services

import (
	"context"
	"time"

	"github.com/google/uuid"

	"urlshortener/internal/apperror"
	"urlshortener/internal/models"
	"urlshortener/internal/repository"
)

// AnalyticsService builds dashboard and per-link analytics.
type AnalyticsService struct {
	clicks repository.ClickRepository
	urls   *URLService
	now    func() time.Time
}

// NewAnalyticsService wires an AnalyticsService.
func NewAnalyticsService(clicks repository.ClickRepository, urls *URLService) *AnalyticsService {
	return &AnalyticsService{clicks: clicks, urls: urls, now: time.Now}
}

// Breakdowns groups the categorical analytics.
type Breakdowns struct {
	Referrers []models.LabelCount `json:"referrers"`
	Devices   []models.LabelCount `json:"devices"`
	Browsers  []models.LabelCount `json:"browsers"`
	OS        []models.LabelCount `json:"os"`
}

// Overview is the dashboard-wide analytics response.
type Overview struct {
	models.URLSummary
	Days         int                 `json:"days"`
	ClicksPeriod int64               `json:"clicks_in_period"`
	Daily        []models.DayCount   `json:"daily"`
	Weekly       []models.DayCount   `json:"weekly"`
	TopURLs      []models.TopURL     `json:"top_urls"`
	RecentClicks []models.ClickEvent `json:"recent_clicks"`
	RecentURLs   []URLResponse       `json:"recent_urls"`
	Breakdowns
}

// URLAnalytics is the per-link analytics response.
type URLAnalytics struct {
	URL          URLResponse       `json:"url"`
	Days         int               `json:"days"`
	ClicksPeriod int64             `json:"clicks_in_period"`
	Daily        []models.DayCount `json:"daily"`
	Weekly       []models.DayCount `json:"weekly"`
	Breakdowns
}

// PublicStats is the limited view exposed when a link opts in.
type PublicStats struct {
	ShortCode   string            `json:"short_code"`
	ShortURL    string            `json:"short_url"`
	OriginalURL string            `json:"original_url"`
	Title       string            `json:"title"`
	ClickCount  int64             `json:"click_count"`
	CreatedAt   time.Time         `json:"created_at"`
	Daily       []models.DayCount `json:"daily"`
}

// NormalizeDays clamps the analytics window to 1..365 (default 30).
func NormalizeDays(d int) int {
	switch {
	case d <= 0:
		return 30
	case d > 365:
		return 365
	default:
		return d
	}
}

func (s *AnalyticsService) window(days int) (from, to time.Time) {
	to = s.now().UTC()
	from = to.AddDate(0, 0, -(days - 1))
	from = time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	return from, to
}

func sum(series []models.DayCount) int64 {
	var n int64
	for _, d := range series {
		n += d.Count
	}
	return n
}

func (s *AnalyticsService) breakdowns(ctx context.Context, scope models.ClickScope, since time.Time) (Breakdowns, error) {
	var b Breakdowns
	var err error
	if b.Referrers, err = s.clicks.Breakdown(ctx, scope, models.DimReferrer, since, 8); err != nil {
		return b, err
	}
	for i := range b.Referrers {
		if b.Referrers[i].Label == "" {
			b.Referrers[i].Label = "Direct"
		}
	}
	if b.Devices, err = s.clicks.Breakdown(ctx, scope, models.DimDevice, since, 6); err != nil {
		return b, err
	}
	if b.Browsers, err = s.clicks.Breakdown(ctx, scope, models.DimBrowser, since, 8); err != nil {
		return b, err
	}
	b.OS, err = s.clicks.Breakdown(ctx, scope, models.DimOS, since, 8)
	return b, err
}

func emptyIfNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// Overview aggregates analytics across all of the user's links.
func (s *AnalyticsService) Overview(ctx context.Context, userID uuid.UUID, days int) (*Overview, error) {
	days = NormalizeDays(days)
	from, to := s.window(days)
	scope := models.ClickScope{UserID: &userID}
	out := &Overview{Days: days}
	var err error
	if out.URLSummary, err = s.clicks.Summary(ctx, userID, s.now()); err != nil {
		return nil, apperror.Internal(err)
	}
	if out.Daily, err = s.clicks.Series(ctx, scope, "day", from, to); err != nil {
		return nil, apperror.Internal(err)
	}
	if out.Weekly, err = s.clicks.Series(ctx, scope, "week", to.AddDate(0, 0, -7*11), to); err != nil {
		return nil, apperror.Internal(err)
	}
	if out.TopURLs, err = s.clicks.TopURLs(ctx, userID, 5); err != nil {
		return nil, apperror.Internal(err)
	}
	if out.RecentClicks, _, err = s.clicks.Recent(ctx, scope, 10, 0); err != nil {
		return nil, apperror.Internal(err)
	}
	if out.Breakdowns, err = s.breakdowns(ctx, scope, from); err != nil {
		return nil, apperror.Internal(err)
	}
	recent, err := s.urls.List(ctx, userID, models.URLListParams{Page: 1, PageSize: 5, Sort: "created_at"})
	if err != nil {
		return nil, err
	}
	out.RecentURLs = make([]URLResponse, 0, len(recent.Items))
	for i := range recent.Items {
		out.RecentURLs = append(out.RecentURLs, s.urls.View(&recent.Items[i]))
	}
	out.ClicksPeriod = sum(out.Daily)
	out.TopURLs = emptyIfNil(out.TopURLs)
	out.RecentClicks = emptyIfNil(out.RecentClicks)
	return out, nil
}

// ForURL returns analytics for one of the user's links.
func (s *AnalyticsService) ForURL(ctx context.Context, userID, urlID uuid.UUID, days int) (*URLAnalytics, error) {
	u, err := s.urls.Get(ctx, userID, urlID)
	if err != nil {
		return nil, err
	}
	days = NormalizeDays(days)
	from, to := s.window(days)
	scope := models.ClickScope{URLID: &u.ID}
	out := &URLAnalytics{URL: s.urls.View(u), Days: days}
	if out.Daily, err = s.clicks.Series(ctx, scope, "day", from, to); err != nil {
		return nil, apperror.Internal(err)
	}
	if out.Weekly, err = s.clicks.Series(ctx, scope, "week", to.AddDate(0, 0, -7*11), to); err != nil {
		return nil, apperror.Internal(err)
	}
	if out.Breakdowns, err = s.breakdowns(ctx, scope, from); err != nil {
		return nil, apperror.Internal(err)
	}
	out.ClicksPeriod = sum(out.Daily)
	return out, nil
}

// Clicks returns a page of raw (privacy-reduced) click events for a link.
func (s *AnalyticsService) Clicks(ctx context.Context, userID, urlID uuid.UUID, page, pageSize int) (models.Page[models.ClickEvent], error) {
	if _, err := s.urls.Get(ctx, userID, urlID); err != nil {
		return models.Page[models.ClickEvent]{}, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}
	items, total, err := s.clicks.Recent(ctx, models.ClickScope{URLID: &urlID}, pageSize, (page-1)*pageSize)
	if err != nil {
		return models.Page[models.ClickEvent]{}, apperror.Internal(err)
	}
	for i := range items {
		if items[i].ReferrerDomain == "" {
			items[i].ReferrerDomain = "Direct"
		}
	}
	return models.NewPage(items, page, pageSize, total), nil
}

// Public returns stats for a link whose owner enabled public statistics.
// Links without opt-in return 404 so their existence is not revealed.
func (s *AnalyticsService) Public(ctx context.Context, code string) (*PublicStats, error) {
	u, err := s.urls.LookupPublic(ctx, code)
	if err != nil {
		return nil, err
	}
	if !u.IsPublicStats {
		return nil, apperror.ErrNotFound
	}
	from, to := s.window(30)
	daily, err := s.clicks.Series(ctx, models.ClickScope{URLID: &u.ID}, "day", from, to)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &PublicStats{
		ShortCode: u.ShortCode, ShortURL: s.urls.ShortURL(u.ShortCode), OriginalURL: u.OriginalURL,
		Title: u.Title, ClickCount: u.ClickCount, CreatedAt: u.CreatedAt, Daily: daily,
	}, nil
}
