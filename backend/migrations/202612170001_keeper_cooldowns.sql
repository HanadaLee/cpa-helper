-- +goose Up
CREATE TABLE IF NOT EXISTS codex_keeper_cooldowns (
    auth_name VARCHAR(500) PRIMARY KEY,
    auth_index VARCHAR(500) NOT NULL DEFAULT '',
    rule_order INTEGER NOT NULL DEFAULT 0,
    rule_description TEXT NOT NULL DEFAULT '',
    matched_status_code INTEGER NOT NULL DEFAULT 0,
    matched_keyword VARCHAR(500) NOT NULL DEFAULT '',
    started_at INTEGER NOT NULL,
    cooldown_until INTEGER NOT NULL,
    applied BOOLEAN NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS ix_codex_keeper_cooldowns_until ON codex_keeper_cooldowns(cooldown_until);

-- +goose Down
DROP INDEX IF EXISTS ix_codex_keeper_cooldowns_until;
DROP TABLE IF EXISTS codex_keeper_cooldowns;
