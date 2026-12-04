package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"urlshortener/internal/models"
)

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// ============================ Users ============================

// PostgresUsers implements UserRepository.
type PostgresUsers struct{ db *pgxpool.Pool }

// NewPostgresUsers creates a PostgresUsers.
func NewPostgresUsers(db *pgxpool.Pool) *PostgresUsers { return &PostgresUsers{db: db} }

const userCols = `id, email, name, password_hash, created_at, updated_at`

func scanUser(row pgx.Row) (*models.User, error) {
	var u models.User
	if err := row.Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt); err != nil {
		return nil, notFound(err)
	}
	return &u, nil
}

func (r *PostgresUsers) Create(ctx context.Context, u *models.User) error {
	err := r.db.QueryRow(ctx,
		`INSERT INTO users (email, name, password_hash) VALUES ($1, $2, $3)
		 RETURNING id, created_at, updated_at`,
		u.Email, u.Name, u.PasswordHash).Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt)
	if isUniqueViolation(err) {
		return ErrDuplicate
	}
	return err
}

func (r *PostgresUsers) GetByID(ctx context.Context, id uuid.UUID) (*models.User, error) {
	return scanUser(r.db.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id = $1`, id))
}

func (r *PostgresUsers) GetByEmail(ctx context.Context, email string) (*models.User, error) {
	return scanUser(r.db.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE lower(email) = lower($1)`, email))
}

func (r *PostgresUsers) UpdateName(ctx context.Context, id uuid.UUID, name string) (*models.User, error) {
	return scanUser(r.db.QueryRow(ctx,
		`UPDATE users SET name = $2, updated_at = now() WHERE id = $1 RETURNING `+userCols, id, name))
}

func (r *PostgresUsers) UpdatePassword(ctx context.Context, id uuid.UUID, hash string) error {
	tag, err := r.db.Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1`, id, hash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ======================== Refresh tokens ========================

// PostgresTokens implements TokenRepository.
type PostgresTokens struct{ db *pgxpool.Pool }

// NewPostgresTokens creates a PostgresTokens.
func NewPostgresTokens(db *pgxpool.Pool) *PostgresTokens { return &PostgresTokens{db: db} }

func (r *PostgresTokens) Create(ctx context.Context, t *models.RefreshToken) error {
	return insertToken(ctx, r.db, t)
}

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func insertToken(ctx context.Context, q queryRower, t *models.RefreshToken) error {
	return q.QueryRow(ctx,
		`INSERT INTO refresh_tokens (user_id, family_id, token_hash, expires_at)
		 VALUES ($1, $2, $3, $4) RETURNING id, created_at`,
		t.UserID, t.FamilyID, t.TokenHash, t.ExpiresAt).Scan(&t.ID, &t.CreatedAt)
}

func (r *PostgresTokens) GetByHash(ctx context.Context, hash string) (*models.RefreshToken, error) {
	var t models.RefreshToken
	err := r.db.QueryRow(ctx,
		`SELECT id, user_id, family_id, token_hash, expires_at, revoked_at, created_at
		 FROM refresh_tokens WHERE token_hash = $1`, hash).
		Scan(&t.ID, &t.UserID, &t.FamilyID, &t.TokenHash, &t.ExpiresAt, &t.RevokedAt, &t.CreatedAt)
	if err != nil {
		return nil, notFound(err)
	}
	return &t, nil
}

func (r *PostgresTokens) Rotate(ctx context.Context, oldID uuid.UUID, next *models.RefreshToken) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE refresh_tokens SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, oldID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return insertToken(ctx, tx, next)
	})
}

func (r *PostgresTokens) RevokeFamily(ctx context.Context, familyID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now() WHERE family_id = $1 AND revoked_at IS NULL`, familyID)
	return err
}

func (r *PostgresTokens) RevokeAllForUser(ctx context.Context, userID uuid.UUID) error {
	_, err := r.db.Exec(ctx,
		`UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, userID)
	return err
}

func (r *PostgresTokens) DeleteExpired(ctx context.Context, before time.Time) (int64, error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM refresh_tokens WHERE expires_at < $1`, before)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// ============================= URLs =============================

// PostgresURLs implements URLRepository.
type PostgresURLs struct{ db *pgxpool.Pool }

// NewPostgresURLs creates a PostgresURLs.
func NewPostgresURLs(db *pgxpool.Pool) *PostgresURLs { return &PostgresURLs{db: db} }

const urlCols = `id, user_id, short_code, original_url, title, is_custom, is_active, is_public_stats,
	expires_at, max_clicks, click_count, last_clicked_at, created_at, updated_at, deleted_at`

func scanURLFrom(row pgx.Row, extra ...any) (*models.URL, error) {
	var u models.URL
	dest := []any{&u.ID, &u.UserID, &u.ShortCode, &u.OriginalURL, &u.Title, &u.IsCustom, &u.IsActive,
		&u.IsPublicStats, &u.ExpiresAt, &u.MaxClicks, &u.ClickCount, &u.LastClickedAt, &u.CreatedAt,
		&u.UpdatedAt, &u.DeletedAt}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return nil, notFound(err)
	}
	return &u, nil
}

func (r *PostgresURLs) Create(ctx context.Context, u *models.URL) error {
	err := r.db.QueryRow(ctx,
		`INSERT INTO urls (user_id, short_code, original_url, title, is_custom, is_active, is_public_stats, expires_at, max_clicks)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		 RETURNING id, click_count, created_at, updated_at`,
		u.UserID, u.ShortCode, u.OriginalURL, u.Title, u.IsCustom, u.IsActive, u.IsPublicStats, u.ExpiresAt, u.MaxClicks).
		Scan(&u.ID, &u.ClickCount, &u.CreatedAt, &u.UpdatedAt)
	if isUniqueViolation(err) {
		return ErrDuplicate
	}
	return err
}

func (r *PostgresURLs) GetByID(ctx context.Context, userID, id uuid.UUID) (*models.URL, error) {
	return scanURLFrom(r.db.QueryRow(ctx,
		`SELECT `+urlCols+` FROM urls WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL`, id, userID))
}

func (r *PostgresURLs) GetByCode(ctx context.Context, code string) (*models.URL, error) {
	return scanURLFrom(r.db.QueryRow(ctx, `SELECT `+urlCols+` FROM urls WHERE short_code = $1`, code))
}

// Status predicates shared by List and Summary; $NOW is substituted with the
// placeholder holding the reference time.
const (
	condExpired  = `((expires_at IS NOT NULL AND expires_at <= $NOW) OR (max_clicks IS NOT NULL AND click_count >= max_clicks))`
	condActive   = `(is_active AND NOT ` + condExpired + `)`
	condInactive = `(NOT is_active AND NOT ` + condExpired + `)`
)

var sortColumns = map[string]string{"created_at": "created_at", "click_count": "click_count"}

// escapeLike escapes LIKE wildcards so user search text is matched literally.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (r *PostgresURLs) List(ctx context.Context, userID uuid.UUID, p models.URLListParams, now time.Time) ([]models.URL, int, error) {
	args := []any{userID}
	where := []string{"user_id = $1", "deleted_at IS NULL"}
	// Status predicates compare against `now`; bind it only when used so
	// PostgreSQL never sees an unreferenced (untyped) parameter.
	statusCond := map[string]string{"active": condActive, "inactive": condInactive, "expired": condExpired}[p.Status]
	if statusCond != "" {
		args = append(args, now)
		where = append(where, strings.ReplaceAll(statusCond, "$NOW", fmt.Sprintf("$%d", len(args))))
	}
	if s := strings.TrimSpace(p.Search); s != "" {
		args = append(args, "%"+escapeLike(s)+"%")
		where = append(where, fmt.Sprintf(`(original_url || ' ' || short_code || ' ' || title) ILIKE $%d`, len(args)))
	}
	col, ok := sortColumns[p.Sort]
	if !ok {
		col = "created_at"
	}
	dir := "DESC"
	if strings.EqualFold(p.Order, "asc") {
		dir = "ASC"
	}
	whereSQL := strings.Join(where, " AND ")
	args = append(args, p.PageSize, (p.Page-1)*p.PageSize)
	q := fmt.Sprintf(`SELECT %s, COUNT(*) OVER() FROM urls WHERE %s ORDER BY %s %s, id %s LIMIT $%d OFFSET $%d`,
		urlCols, whereSQL, col, dir, dir, len(args)-1, len(args))

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var (
		out   []models.URL
		total int
	)
	for rows.Next() {
		u, err := scanURLFrom(rows, &total)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, *u)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	// Past the last page the window count is unavailable; count separately.
	if len(out) == 0 && p.Page > 1 {
		countArgs := args[:len(args)-2]
		if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM urls WHERE `+whereSQL, countArgs...).Scan(&total); err != nil {
			return nil, 0, err
		}
	}
	return out, total, nil
}

func (r *PostgresURLs) Update(ctx context.Context, userID, id uuid.UUID, upd URLUpdate) (*models.URL, error) {
	sets := []string{"updated_at = now()"}
	args := []any{id, userID}
	add := func(col string, v any) {
		args = append(args, v)
		sets = append(sets, fmt.Sprintf("%s = $%d", col, len(args)))
	}
	if upd.OriginalURL != nil {
		add("original_url", *upd.OriginalURL)
	}
	if upd.ShortCode != nil {
		add("short_code", *upd.ShortCode)
		sets = append(sets, "is_custom = TRUE")
	}
	if upd.Title != nil {
		add("title", *upd.Title)
	}
	if upd.IsActive != nil {
		add("is_active", *upd.IsActive)
	}
	if upd.IsPublicStats != nil {
		add("is_public_stats", *upd.IsPublicStats)
	}
	if upd.SetExpiresAt {
		add("expires_at", upd.ExpiresAt)
	}
	if upd.SetMaxClicks {
		add("max_clicks", upd.MaxClicks)
	}
	u, err := scanURLFrom(r.db.QueryRow(ctx,
		`UPDATE urls SET `+strings.Join(sets, ", ")+
			` WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL RETURNING `+urlCols, args...))
	if isUniqueViolation(err) {
		return nil, ErrDuplicate
	}
	return u, err
}

func (r *PostgresURLs) SoftDelete(ctx context.Context, userID, id uuid.UUID) (*models.URL, error) {
	return scanURLFrom(r.db.QueryRow(ctx,
		`UPDATE urls SET deleted_at = now(), is_active = FALSE, updated_at = now()
		 WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL RETURNING `+urlCols, id, userID))
}

func (r *PostgresURLs) ConsumeClick(ctx context.Context, id uuid.UUID, at time.Time) error {
	tag, err := r.db.Exec(ctx,
		`UPDATE urls SET click_count = click_count + 1, last_clicked_at = $2
		 WHERE id = $1 AND deleted_at IS NULL AND (max_clicks IS NULL OR click_count < max_clicks)`, id, at)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrLimitReached
	}
	return nil
}

// ============================ Clicks ============================

// PostgresClicks implements ClickRepository.
type PostgresClicks struct{ db *pgxpool.Pool }

// NewPostgresClicks creates a PostgresClicks.
func NewPostgresClicks(db *pgxpool.Pool) *PostgresClicks { return &PostgresClicks{db: db} }

func (r *PostgresClicks) Record(ctx context.Context, ev models.ClickEvent, countClick bool) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`INSERT INTO click_events (url_id, clicked_at, referrer_domain, device_type, browser, os)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			ev.URLID, ev.ClickedAt, ev.ReferrerDomain, ev.DeviceType, ev.Browser, ev.OS); err != nil {
			return err
		}
		if countClick {
			if _, err := tx.Exec(ctx,
				`UPDATE urls SET click_count = click_count + 1,
				        last_clicked_at = GREATEST(COALESCE(last_clicked_at, $2), $2)
				 WHERE id = $1`, ev.URLID, ev.ClickedAt); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *PostgresClicks) Summary(ctx context.Context, userID uuid.UUID, now time.Time) (models.URLSummary, error) {
	var s models.URLSummary
	q := strings.ReplaceAll(`SELECT COUNT(*), COALESCE(SUM(click_count), 0),
		COUNT(*) FILTER (WHERE `+condActive+`),
		COUNT(*) FILTER (WHERE `+condExpired+`),
		COUNT(*) FILTER (WHERE `+condInactive+`)
		FROM urls WHERE user_id = $1 AND deleted_at IS NULL`, "$NOW", "$2")
	err := r.db.QueryRow(ctx, q, userID, now).Scan(&s.TotalURLs, &s.TotalClicks, &s.ActiveURLs, &s.ExpiredURLs, &s.InactiveURLs)
	return s, err
}

// scopeSQL returns a WHERE fragment restricting click_events (alias ce) joined
// with urls (alias u) to the scope, using placeholder $n.
func scopeSQL(scope models.ClickScope, n int) (string, any, error) {
	switch {
	case scope.URLID != nil:
		return fmt.Sprintf("ce.url_id = $%d", n), *scope.URLID, nil
	case scope.UserID != nil:
		return fmt.Sprintf("u.user_id = $%d AND u.deleted_at IS NULL", n), *scope.UserID, nil
	default:
		return "", nil, errors.New("click scope requires a user or url id")
	}
}

func (r *PostgresClicks) Series(ctx context.Context, scope models.ClickScope, bucket string, from, to time.Time) ([]models.DayCount, error) {
	if bucket != "day" && bucket != "week" {
		return nil, fmt.Errorf("invalid bucket %q", bucket)
	}
	cond, arg, err := scopeSQL(scope, 4)
	if err != nil {
		return nil, err
	}
	q := `WITH buckets AS (
			SELECT generate_series(
				date_trunc($3, $1::timestamptz AT TIME ZONE 'UTC'),
				date_trunc($3, $2::timestamptz AT TIME ZONE 'UTC'),
				('1 ' || $3)::interval) AS b
		), counts AS (
			SELECT date_trunc($3, ce.clicked_at AT TIME ZONE 'UTC') AS b, COUNT(*) AS n
			FROM click_events ce JOIN urls u ON u.id = ce.url_id
			WHERE ` + cond + `
			  AND ce.clicked_at >= (date_trunc($3, $1::timestamptz AT TIME ZONE 'UTC') AT TIME ZONE 'UTC')
			GROUP BY 1
		)
		SELECT to_char(buckets.b, 'YYYY-MM-DD'), COALESCE(counts.n, 0)
		FROM buckets LEFT JOIN counts USING (b) ORDER BY buckets.b`
	rows, err := r.db.Query(ctx, q, from, to, bucket, arg)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.DayCount, error) {
		var d models.DayCount
		err := row.Scan(&d.Date, &d.Count)
		return d, err
	})
}

var dimensionColumns = map[models.Dimension]string{
	models.DimReferrer: "ce.referrer_domain",
	models.DimDevice:   "ce.device_type",
	models.DimBrowser:  "ce.browser",
	models.DimOS:       "ce.os",
}

func (r *PostgresClicks) Breakdown(ctx context.Context, scope models.ClickScope, dim models.Dimension, since time.Time, limit int) ([]models.LabelCount, error) {
	col, ok := dimensionColumns[dim]
	if !ok {
		return nil, fmt.Errorf("invalid dimension %q", dim)
	}
	cond, arg, err := scopeSQL(scope, 1)
	if err != nil {
		return nil, err
	}
	rows, err := r.db.Query(ctx,
		`SELECT `+col+`, COUNT(*) FROM click_events ce JOIN urls u ON u.id = ce.url_id
		 WHERE `+cond+` AND ce.clicked_at >= $2 GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT $3`, arg, since, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.LabelCount, error) {
		var l models.LabelCount
		err := row.Scan(&l.Label, &l.Count)
		return l, err
	})
}

func (r *PostgresClicks) Recent(ctx context.Context, scope models.ClickScope, limit, offset int) ([]models.ClickEvent, int, error) {
	cond, arg, err := scopeSQL(scope, 1)
	if err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Query(ctx,
		`SELECT ce.url_id, ce.clicked_at, ce.referrer_domain, ce.device_type, ce.browser, ce.os, u.short_code, COUNT(*) OVER()
		 FROM click_events ce JOIN urls u ON u.id = ce.url_id
		 WHERE `+cond+` ORDER BY ce.clicked_at DESC, ce.id DESC LIMIT $2 OFFSET $3`, arg, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var (
		out   []models.ClickEvent
		total int
	)
	for rows.Next() {
		var e models.ClickEvent
		if err := rows.Scan(&e.URLID, &e.ClickedAt, &e.ReferrerDomain, &e.DeviceType, &e.Browser, &e.OS, &e.ShortCode, &total); err != nil {
			return nil, 0, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(out) == 0 && offset > 0 {
		if err := r.db.QueryRow(ctx,
			`SELECT COUNT(*) FROM click_events ce JOIN urls u ON u.id = ce.url_id WHERE `+cond, arg).Scan(&total); err != nil {
			return nil, 0, err
		}
	}
	return out, total, nil
}

func (r *PostgresClicks) TopURLs(ctx context.Context, userID uuid.UUID, limit int) ([]models.TopURL, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id, short_code, original_url, title, click_count FROM urls
		 WHERE user_id = $1 AND deleted_at IS NULL AND click_count > 0
		 ORDER BY click_count DESC, created_at DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (models.TopURL, error) {
		var t models.TopURL
		err := row.Scan(&t.ID, &t.ShortCode, &t.OriginalURL, &t.Title, &t.ClickCount)
		return t, err
	})
}
