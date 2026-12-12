-- +goose Up
CREATE TABLE usage_repricing_audit (
    usage_dedupe_key TEXT PRIMARY KEY NOT NULL,
    usage_record_id INTEGER NOT NULL,
    usage_timestamp TEXT NOT NULL,
    usage_username TEXT NOT NULL,
    model TEXT NOT NULL,
    price_id INTEGER NOT NULL,
    charge_id INTEGER,
    cost_usd REAL NOT NULL CHECK (cost_usd > 0),
    deducted_usd REAL NOT NULL CHECK (deducted_usd >= 0),
    admin_id INTEGER NOT NULL,
    admin_username TEXT NOT NULL,
    revision TEXT NOT NULL,
    confirmed_at TEXT NOT NULL
);
CREATE INDEX ix_usage_unpriced_pending ON usage_records(model, id) WHERE unpriced = 1 AND failed = 0 AND cost_usd = 0;

-- +goose Down
DROP INDEX ix_usage_unpriced_pending;
DROP TABLE usage_repricing_audit;
