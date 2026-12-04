CREATE TABLE urls (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    -- NULL for links created by guests.
    user_id         UUID        REFERENCES users (id) ON DELETE CASCADE,
    -- Holds both generated codes and custom aliases (is_custom distinguishes them).
    short_code      TEXT        NOT NULL,
    original_url    TEXT        NOT NULL,
    title           TEXT        NOT NULL DEFAULT '',
    is_custom       BOOLEAN     NOT NULL DEFAULT FALSE,
    is_active       BOOLEAN     NOT NULL DEFAULT TRUE,
    is_public_stats BOOLEAN     NOT NULL DEFAULT FALSE,
    expires_at      TIMESTAMPTZ,
    max_clicks      BIGINT,
    click_count     BIGINT      NOT NULL DEFAULT 0,
    last_clicked_at TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- Soft delete keeps the short code reserved so it is never re-issued.
    deleted_at      TIMESTAMPTZ,
    CONSTRAINT urls_short_code_key UNIQUE (short_code),
    CONSTRAINT urls_short_code_format CHECK (short_code ~ '^[A-Za-z0-9_-]{3,32}$'),
    CONSTRAINT urls_original_url_length CHECK (char_length(original_url) BETWEEN 1 AND 4096),
    CONSTRAINT urls_title_length CHECK (char_length(title) <= 200),
    CONSTRAINT urls_max_clicks_positive CHECK (max_clicks IS NULL OR max_clicks > 0),
    CONSTRAINT urls_click_count_nonneg CHECK (click_count >= 0)
);

-- Dashboard listing (newest first / most clicked) for a user's live links.
CREATE INDEX urls_user_created_idx ON urls (user_id, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX urls_user_clicks_idx  ON urls (user_id, click_count DESC) WHERE deleted_at IS NULL;
-- Substring search over destination, code and title.
CREATE INDEX urls_search_trgm_idx ON urls
    USING gin ((original_url || ' ' || short_code || ' ' || title) gin_trgm_ops)
    WHERE deleted_at IS NULL;
