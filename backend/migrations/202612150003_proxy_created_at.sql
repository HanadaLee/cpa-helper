-- +goose Up
ALTER TABLE proxy_servers ADD COLUMN created_at TEXT NOT NULL DEFAULT '';
UPDATE proxy_servers SET created_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') WHERE created_at = '';

-- +goose Down
ALTER TABLE proxy_servers DROP COLUMN created_at;
