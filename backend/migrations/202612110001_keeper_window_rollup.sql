-- +goose Up
CREATE TABLE keeper_window_rollup_state (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    snapshot TEXT NOT NULL DEFAULT '{}'
);
INSERT INTO keeper_window_rollup_state (id) VALUES (1);

-- +goose Down
DROP TABLE keeper_window_rollup_state;
