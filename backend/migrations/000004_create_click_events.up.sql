-- One row per redirect. Deliberately stores no IP address and no raw
-- user-agent / referrer URL: only coarse categories and the referrer host.
CREATE TABLE click_events (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    url_id          UUID        NOT NULL REFERENCES urls (id) ON DELETE CASCADE,
    clicked_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    referrer_domain TEXT        NOT NULL DEFAULT '',
    device_type     TEXT        NOT NULL DEFAULT 'unknown',
    browser         TEXT        NOT NULL DEFAULT 'Other',
    os              TEXT        NOT NULL DEFAULT 'Other'
);

CREATE INDEX click_events_url_time_idx ON click_events (url_id, clicked_at DESC);
CREATE INDEX click_events_time_idx     ON click_events (clicked_at DESC);
