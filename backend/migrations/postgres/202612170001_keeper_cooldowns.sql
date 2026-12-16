-- +goose Up
CREATE TABLE codex_keeper_cooldowns (
    auth_name TEXT PRIMARY KEY,
    auth_index TEXT NOT NULL DEFAULT '',
    rule_order BIGINT NOT NULL DEFAULT 0,
    rule_description TEXT NOT NULL DEFAULT '',
    matched_status_code BIGINT NOT NULL DEFAULT 0,
    matched_keyword TEXT NOT NULL DEFAULT '',
    started_at BIGINT NOT NULL,
    cooldown_until BIGINT NOT NULL,
    applied SMALLINT NOT NULL DEFAULT 0,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL
);
CREATE INDEX ix_codex_keeper_cooldowns_until ON codex_keeper_cooldowns(cooldown_until);

-- +goose Down
DROP INDEX IF EXISTS ix_codex_keeper_cooldowns_until;
DROP TABLE IF EXISTS codex_keeper_cooldowns;
