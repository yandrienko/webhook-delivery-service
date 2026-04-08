-- +goose Up
CREATE TABLE IF NOT EXISTS webhooks (
    id TEXT PRIMARY KEY,
    url TEXT NOT NULL,
    secret TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS webhook_subscriptions (
    webhook_id TEXT NOT NULL REFERENCES webhooks (id) ON DELETE CASCADE,
    event_type TEXT NOT NULL,
    PRIMARY KEY (webhook_id, event_type)
);

CREATE TABLE IF NOT EXISTS events (
    id TEXT PRIMARY KEY,
    source TEXT NOT NULL,
    source_event_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    payload_json JSONB NOT NULL,
    payload_body BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (source, source_event_id)
);

CREATE TABLE IF NOT EXISTS deliveries (
    id TEXT PRIMARY KEY,
    event_id TEXT NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    webhook_id TEXT NOT NULL REFERENCES webhooks (id) ON DELETE CASCADE,
    status TEXT NOT NULL,
    attempt_count INTEGER NOT NULL DEFAULT 0,
    max_attempts INTEGER NOT NULL,
    next_attempt_at TIMESTAMPTZ,
    lease_owner TEXT,
    lease_expires_at TIMESTAMPTZ,
    last_http_status INTEGER,
    last_error TEXT,
    delivered_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (event_id, webhook_id)
);

CREATE TABLE IF NOT EXISTS delivery_attempts (
    id TEXT PRIMARY KEY,
    delivery_id TEXT NOT NULL REFERENCES deliveries (id) ON DELETE CASCADE,
    attempt_no INTEGER NOT NULL,
    outcome TEXT NOT NULL,
    http_status INTEGER,
    error_text TEXT,
    duration_ms BIGINT NOT NULL,
    response_excerpt TEXT,
    started_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ NOT NULL,
    UNIQUE (delivery_id, attempt_no)
);

CREATE INDEX IF NOT EXISTS idx_webhook_subscriptions_event_type
    ON webhook_subscriptions (event_type);

CREATE INDEX IF NOT EXISTS idx_events_source_source_event_id
    ON events (source, source_event_id);

CREATE INDEX IF NOT EXISTS idx_deliveries_status_next_attempt_at
    ON deliveries (status, next_attempt_at);

CREATE INDEX IF NOT EXISTS idx_deliveries_lease_expires_at
    ON deliveries (lease_expires_at);

-- +goose Down
DROP INDEX IF EXISTS idx_deliveries_lease_expires_at;
DROP INDEX IF EXISTS idx_deliveries_status_next_attempt_at;
DROP INDEX IF EXISTS idx_events_source_source_event_id;
DROP INDEX IF EXISTS idx_webhook_subscriptions_event_type;

DROP TABLE IF EXISTS delivery_attempts;
DROP TABLE IF EXISTS deliveries;
DROP TABLE IF EXISTS events;
DROP TABLE IF EXISTS webhook_subscriptions;
DROP TABLE IF EXISTS webhooks;
