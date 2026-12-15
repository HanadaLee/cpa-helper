-- +goose Up
CREATE TABLE exchange_rate (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    usd_cny NUMERIC NOT NULL DEFAULT 0 CHECK (usd_cny >= 0),
    published_at TEXT NOT NULL DEFAULT '',
    fetched_at TEXT NOT NULL DEFAULT '',
    attempted_at TEXT NOT NULL DEFAULT ''
);
INSERT INTO exchange_rate (id) VALUES (1);

-- +goose Down
DROP TABLE exchange_rate;
