-- +goose Up
CREATE TABLE upstream_usage_state (
    id BIGINT PRIMARY KEY CHECK (id = 1),
    last_rolled_usage_id BIGINT NOT NULL DEFAULT 0
);
INSERT INTO upstream_usage_state (id) VALUES (1);

CREATE TABLE upstream_usage_hourly (
    bucket_start TEXT NOT NULL,
    provider TEXT NOT NULL,
    auth TEXT NOT NULL,
    auth_index TEXT NOT NULL,
    source_key TEXT NOT NULL,
    model TEXT NOT NULL,
    record_count BIGINT NOT NULL,
    failed_count BIGINT NOT NULL,
    input_tokens BIGINT NOT NULL,
    output_tokens BIGINT NOT NULL,
    cached_tokens BIGINT NOT NULL,
    reasoning_tokens BIGINT NOT NULL,
    total_tokens BIGINT NOT NULL,
    base_cost_usd NUMERIC NOT NULL,
    unpriced_records BIGINT NOT NULL,
    PRIMARY KEY (bucket_start, provider, auth, auth_index, source_key, model)
);

-- +goose Down
DROP TABLE upstream_usage_hourly;
DROP TABLE upstream_usage_state;
