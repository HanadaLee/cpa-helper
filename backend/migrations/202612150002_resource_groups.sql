-- +goose Up
CREATE TABLE resource_groups (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX ux_resource_groups_name_ci ON resource_groups(lower(name));

CREATE TABLE resource_group_users (
    group_id INTEGER NOT NULL REFERENCES resource_groups(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (group_id, user_id)
);
CREATE INDEX ix_resource_group_users_user ON resource_group_users(user_id);

CREATE TABLE resource_group_upstreams (
    group_id INTEGER NOT NULL REFERENCES resource_groups(id) ON DELETE CASCADE,
    credential_id TEXT NOT NULL,
    fingerprint TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (group_id, credential_id)
);
CREATE INDEX ix_resource_group_upstreams_credential ON resource_group_upstreams(credential_id);

CREATE TABLE resource_group_auth_files (
    group_id INTEGER NOT NULL REFERENCES resource_groups(id) ON DELETE CASCADE,
    auth_file TEXT NOT NULL,
    PRIMARY KEY (group_id, auth_file)
);
CREATE INDEX ix_resource_group_auth_files_name ON resource_group_auth_files(auth_file);

CREATE TABLE resource_group_sync_state (
    resource_type TEXT NOT NULL,
    resource_name TEXT NOT NULL,
    manual_refs TEXT NOT NULL DEFAULT '[]',
    generated_refs TEXT NOT NULL DEFAULT '[]',
    updated_at TEXT NOT NULL,
    PRIMARY KEY (resource_type, resource_name)
);

CREATE TABLE resource_group_sync_meta (
    id INTEGER PRIMARY KEY,
    last_success_at TEXT,
    last_error TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL
);

CREATE TABLE resource_group_oauth_pending (
    state TEXT PRIMARY KEY,
    group_ids TEXT NOT NULL DEFAULT '[]',
    known_files TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL
);

-- +goose Down
DROP TABLE resource_group_oauth_pending;
DROP TABLE resource_group_sync_meta;
DROP TABLE resource_group_sync_state;
DROP TABLE resource_group_auth_files;
DROP TABLE resource_group_upstreams;
DROP TABLE resource_group_users;
DROP TABLE resource_groups;
