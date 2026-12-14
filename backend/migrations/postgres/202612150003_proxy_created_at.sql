-- +goose Up
ALTER TABLE proxy_servers ADD COLUMN created_at TEXT NOT NULL DEFAULT '';
UPDATE proxy_servers SET created_at = to_char(now() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') WHERE created_at = '';

-- +goose Down
ALTER TABLE proxy_servers DROP COLUMN created_at;
