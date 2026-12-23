-- +goose Up
CREATE TABLE upstream_annotations (
    upstream_id TEXT PRIMARY KEY,
    section TEXT NOT NULL,
    display_name TEXT NOT NULL DEFAULT '',
    remark TEXT NOT NULL DEFAULT ''
);

-- +goose Down
DROP TABLE upstream_annotations;
