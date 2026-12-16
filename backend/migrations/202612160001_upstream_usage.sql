-- +goose Up
CREATE TABLE upstream_usage_state (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    last_rolled_usage_id INTEGER NOT NULL DEFAULT 0
);
INSERT INTO upstream_usage_state (id) VALUES (1);

CREATE TABLE upstream_usage_hourly (
    bucket_start TEXT NOT NULL,
    provider TEXT NOT NULL,
    auth TEXT NOT NULL,
    auth_index TEXT NOT NULL,
    source_key TEXT NOT NULL,
    model TEXT NOT NULL,
    record_count INTEGER NOT NULL,
    failed_count INTEGER NOT NULL,
    input_tokens INTEGER NOT NULL,
    output_tokens INTEGER NOT NULL,
    cached_tokens INTEGER NOT NULL,
    reasoning_tokens INTEGER NOT NULL,
    total_tokens INTEGER NOT NULL,
    base_cost_usd REAL NOT NULL,
    unpriced_records INTEGER NOT NULL,
    PRIMARY KEY (bucket_start, provider, auth, auth_index, source_key, model)
);

-- +goose Down
DROP TABLE upstream_usage_hourly;
DROP TABLE upstream_usage_state;
