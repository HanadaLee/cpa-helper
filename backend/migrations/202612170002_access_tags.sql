-- +goose Up
CREATE TABLE user_tags (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    legacy_group_id INTEGER UNIQUE,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX ux_user_tags_name_ci ON user_tags(lower(name));
CREATE TABLE user_tag_members (
    tag_id INTEGER NOT NULL REFERENCES user_tags(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (tag_id, user_id)
);
CREATE INDEX ix_user_tag_members_user ON user_tag_members(user_id);

CREATE TABLE resource_tags (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    legacy_group_id INTEGER UNIQUE,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX ux_resource_tags_name_ci ON resource_tags(lower(name));
CREATE TABLE resource_tag_upstreams (
    tag_id INTEGER NOT NULL REFERENCES resource_tags(id) ON DELETE CASCADE,
    credential_id TEXT NOT NULL,
    fingerprint TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (tag_id, credential_id)
);
CREATE INDEX ix_resource_tag_upstreams_credential ON resource_tag_upstreams(credential_id);
CREATE TABLE resource_tag_auth_files (
    tag_id INTEGER NOT NULL REFERENCES resource_tags(id) ON DELETE CASCADE,
    auth_file TEXT NOT NULL,
    PRIMARY KEY (tag_id, auth_file)
);
CREATE INDEX ix_resource_tag_auth_files_name ON resource_tag_auth_files(auth_file);

CREATE TABLE authorization_policies (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    effect TEXT NOT NULL DEFAULT 'allow' CHECK (effect IN ('allow', 'deny')),
    enabled INTEGER NOT NULL DEFAULT 1,
    legacy_group_id INTEGER UNIQUE,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX ux_authorization_policies_name_ci ON authorization_policies(lower(name));
CREATE TABLE authorization_policy_user_tags (
    policy_id INTEGER NOT NULL REFERENCES authorization_policies(id) ON DELETE CASCADE,
    user_tag_id INTEGER NOT NULL REFERENCES user_tags(id) ON DELETE RESTRICT,
    PRIMARY KEY (policy_id, user_tag_id)
);
CREATE INDEX ix_authorization_policy_user_tags_tag ON authorization_policy_user_tags(user_tag_id);
CREATE TABLE authorization_policy_resource_tags (
    policy_id INTEGER NOT NULL REFERENCES authorization_policies(id) ON DELETE CASCADE,
    resource_tag_id INTEGER NOT NULL REFERENCES resource_tags(id) ON DELETE RESTRICT,
    PRIMARY KEY (policy_id, resource_tag_id)
);
CREATE INDEX ix_authorization_policy_resource_tags_tag ON authorization_policy_resource_tags(resource_tag_id);

CREATE TABLE authorization_sync_state (
    resource_type TEXT NOT NULL,
    resource_name TEXT NOT NULL,
    manual_refs TEXT NOT NULL DEFAULT '[]',
    generated_refs TEXT NOT NULL DEFAULT '[]',
    denied_refs TEXT NOT NULL DEFAULT '[]',
    updated_at TEXT NOT NULL,
    PRIMARY KEY (resource_type, resource_name)
);
CREATE TABLE authorization_sync_meta (
    id INTEGER PRIMARY KEY,
    last_success_at TEXT,
    last_error TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL
);
CREATE TABLE authorization_oauth_pending (
    state TEXT PRIMARY KEY,
    resource_tag_ids TEXT NOT NULL DEFAULT '[]',
    known_files TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL
);

INSERT INTO user_tags(name, description, legacy_group_id, created_at, updated_at)
SELECT name, description, id, created_at, updated_at FROM resource_groups;
INSERT INTO user_tag_members(tag_id, user_id)
SELECT ut.id, memberships.user_id FROM resource_group_users memberships JOIN user_tags ut ON ut.legacy_group_id = memberships.group_id;
INSERT INTO resource_tags(name, description, legacy_group_id, created_at, updated_at)
SELECT name, description, id, created_at, updated_at FROM resource_groups;
INSERT INTO resource_tag_upstreams(tag_id, credential_id, fingerprint)
SELECT rt.id, memberships.credential_id, memberships.fingerprint FROM resource_group_upstreams memberships JOIN resource_tags rt ON rt.legacy_group_id = memberships.group_id;
INSERT INTO resource_tag_auth_files(tag_id, auth_file)
SELECT rt.id, memberships.auth_file FROM resource_group_auth_files memberships JOIN resource_tags rt ON rt.legacy_group_id = memberships.group_id;
INSERT INTO authorization_policies(name, description, effect, enabled, legacy_group_id, created_at, updated_at)
SELECT name, description, 'allow', 1, id, created_at, updated_at FROM resource_groups;
INSERT INTO authorization_policy_user_tags(policy_id, user_tag_id)
SELECT p.id, ut.id FROM authorization_policies p JOIN user_tags ut ON ut.legacy_group_id = p.legacy_group_id WHERE p.legacy_group_id IS NOT NULL;
INSERT INTO authorization_policy_resource_tags(policy_id, resource_tag_id)
SELECT p.id, rt.id FROM authorization_policies p JOIN resource_tags rt ON rt.legacy_group_id = p.legacy_group_id WHERE p.legacy_group_id IS NOT NULL;
INSERT INTO authorization_sync_state(resource_type, resource_name, manual_refs, generated_refs, updated_at)
SELECT resource_type, resource_name, manual_refs, generated_refs, updated_at FROM resource_group_sync_state;
INSERT INTO authorization_sync_meta(id, last_success_at, last_error, updated_at)
SELECT id, last_success_at, last_error, updated_at FROM resource_group_sync_meta;
INSERT INTO authorization_oauth_pending(state, resource_tag_ids, known_files, created_at)
SELECT p.state,
       COALESCE((SELECT '[' || group_concat(CAST(rt.id AS TEXT), ',') || ']'
                 FROM json_each(p.group_ids) j
                 JOIN resource_tags rt ON rt.legacy_group_id = CAST(j.value AS INTEGER)), '[]'),
       p.known_files, p.created_at
FROM resource_group_oauth_pending p;

-- +goose Down
DROP TABLE authorization_oauth_pending;
DROP TABLE authorization_sync_meta;
DROP TABLE authorization_sync_state;
DROP TABLE authorization_policy_resource_tags;
DROP TABLE authorization_policy_user_tags;
DROP TABLE authorization_policies;
DROP TABLE resource_tag_auth_files;
DROP TABLE resource_tag_upstreams;
DROP TABLE resource_tags;
DROP TABLE user_tag_members;
DROP TABLE user_tags;
