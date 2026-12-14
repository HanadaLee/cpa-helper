-- +goose Up
CREATE TABLE proxy_servers (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    url TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL DEFAULT ''
);

-- +goose Down
DROP TABLE proxy_servers;
