-- +goose Up
ALTER TABLE model_prices ADD COLUMN quota_multiplier REAL NOT NULL DEFAULT 1 CHECK (quota_multiplier >= 0);
ALTER TABLE usage_records ADD COLUMN base_cost_usd REAL;
ALTER TABLE usage_records ADD COLUMN quota_multiplier REAL NOT NULL DEFAULT 1 CHECK (quota_multiplier >= 0);

-- SQLite cannot widen a CHECK constraint in place. Rebuild the retry ledger while
-- preserving every existing audit row. Historical rows predate the user-price
-- split, so their stored cost was both the original and user amount at x1.
CREATE TABLE usage_repricing_audit_next (
    usage_dedupe_key TEXT PRIMARY KEY NOT NULL,
    usage_record_id INTEGER NOT NULL,
    usage_timestamp TEXT NOT NULL,
    usage_username TEXT NOT NULL,
    model TEXT NOT NULL,
    price_id INTEGER NOT NULL,
    charge_id INTEGER,
    cost_usd REAL NOT NULL CHECK (cost_usd >= 0),
    base_cost_usd REAL NOT NULL CHECK (base_cost_usd >= 0),
    quota_multiplier REAL NOT NULL CHECK (quota_multiplier >= 0),
    deducted_usd REAL NOT NULL CHECK (deducted_usd >= 0),
    admin_id INTEGER NOT NULL,
    admin_username TEXT NOT NULL,
    revision TEXT NOT NULL,
    confirmed_at TEXT NOT NULL
);
INSERT INTO usage_repricing_audit_next (
    usage_dedupe_key, usage_record_id, usage_timestamp, usage_username, model, price_id, charge_id,
    cost_usd, base_cost_usd, quota_multiplier, deducted_usd, admin_id, admin_username, revision, confirmed_at
)
SELECT
    usage_dedupe_key, usage_record_id, usage_timestamp, usage_username, model, price_id, charge_id,
    cost_usd, cost_usd, 1, deducted_usd, admin_id, admin_username, revision, confirmed_at
FROM usage_repricing_audit;
DROP TABLE usage_repricing_audit;
ALTER TABLE usage_repricing_audit_next RENAME TO usage_repricing_audit;

CREATE TABLE quota_multiplier_audit (
    id INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL,
    price_id INTEGER NOT NULL,
    model TEXT NOT NULL,
    multiplier REAL NOT NULL,
    records INTEGER NOT NULL,
    old_cost_usd REAL NOT NULL,
    new_cost_usd REAL NOT NULL,
    admin_id INTEGER NOT NULL,
    revision TEXT NOT NULL,
    confirmed_at TEXT NOT NULL
);

-- +goose Down
-- Keep cost_usd >= 0 on rollback: zero-priced retry audits are valid data and
-- must not make rollback fail or be silently discarded.
CREATE TABLE usage_repricing_audit_previous (
    usage_dedupe_key TEXT PRIMARY KEY NOT NULL,
    usage_record_id INTEGER NOT NULL,
    usage_timestamp TEXT NOT NULL,
    usage_username TEXT NOT NULL,
    model TEXT NOT NULL,
    price_id INTEGER NOT NULL,
    charge_id INTEGER,
    cost_usd REAL NOT NULL CHECK (cost_usd >= 0),
    deducted_usd REAL NOT NULL CHECK (deducted_usd >= 0),
    admin_id INTEGER NOT NULL,
    admin_username TEXT NOT NULL,
    revision TEXT NOT NULL,
    confirmed_at TEXT NOT NULL
);
INSERT INTO usage_repricing_audit_previous (
    usage_dedupe_key, usage_record_id, usage_timestamp, usage_username, model, price_id, charge_id,
    cost_usd, deducted_usd, admin_id, admin_username, revision, confirmed_at
)
SELECT
    usage_dedupe_key, usage_record_id, usage_timestamp, usage_username, model, price_id, charge_id,
    cost_usd, deducted_usd, admin_id, admin_username, revision, confirmed_at
FROM usage_repricing_audit;
DROP TABLE usage_repricing_audit;
ALTER TABLE usage_repricing_audit_previous RENAME TO usage_repricing_audit;

DROP TABLE quota_multiplier_audit;
ALTER TABLE usage_records DROP COLUMN quota_multiplier;
ALTER TABLE usage_records DROP COLUMN base_cost_usd;
ALTER TABLE model_prices DROP COLUMN quota_multiplier;
