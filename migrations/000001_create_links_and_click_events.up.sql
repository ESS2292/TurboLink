CREATE TABLE links (
    id BIGSERIAL PRIMARY KEY,
    short_code VARCHAR(16) NOT NULL,
    original_url TEXT NOT NULL,
    normalized_url TEXT NOT NULL,
    url_hash BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    custom_alias BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE UNIQUE INDEX links_short_code_uq ON links (short_code);
CREATE INDEX links_url_hash_idx ON links (url_hash);
CREATE INDEX links_active_expires_idx ON links (is_active, expires_at);

CREATE TABLE click_events (
    id BIGSERIAL PRIMARY KEY,
    link_id BIGINT NOT NULL REFERENCES links(id),
    clicked_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ip INET NULL,
    user_agent TEXT NULL,
    referer TEXT NULL,
    country_code CHAR(2) NULL,
    request_id UUID NULL
);

CREATE INDEX click_events_link_id_clicked_at_idx ON click_events (link_id, clicked_at DESC);
CREATE INDEX click_events_clicked_at_idx ON click_events (clicked_at DESC);
