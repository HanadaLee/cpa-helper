-- +goose Up
ALTER TABLE authorization_policies
ADD COLUMN system_key TEXT NOT NULL DEFAULT '';

CREATE UNIQUE INDEX ux_authorization_policies_system_key
ON authorization_policies(system_key) WHERE system_key <> '';

CREATE TABLE authorization_policy_permissions (
    policy_id BIGINT NOT NULL REFERENCES authorization_policies(id) ON DELETE CASCADE,
    permission_key TEXT NOT NULL,
    PRIMARY KEY (policy_id, permission_key)
);
CREATE INDEX ix_authorization_policy_permissions_permission ON authorization_policy_permissions(permission_key);

INSERT INTO authorization_policies(name, description, effect, enabled, system_key, created_at, updated_at)
SELECT '__cpa_helper_system_policy_administrator', '', 'allow', 1, 'administrator', created_at, updated_at
FROM user_tags WHERE id = -3
ON CONFLICT DO NOTHING;

INSERT INTO authorization_policy_user_tags(policy_id, user_tag_id)
SELECT id, -3 FROM authorization_policies WHERE system_key = 'administrator'
ON CONFLICT DO NOTHING;

INSERT INTO authorization_policy_permissions(policy_id, permission_key)
SELECT id, '*' FROM authorization_policies WHERE system_key = 'administrator'
ON CONFLICT DO NOTHING;

INSERT INTO authorization_policies(name, description, effect, enabled, system_key, created_at, updated_at)
SELECT '__cpa_helper_tag_permission_' || CAST(source.tag_id AS TEXT), '', 'allow', 1, '', tag.created_at, tag.updated_at
FROM (SELECT DISTINCT tag_id FROM user_tag_permissions WHERE tag_id <> -3) source
JOIN user_tags tag ON tag.id = source.tag_id
WHERE true
ON CONFLICT DO NOTHING;

INSERT INTO authorization_policy_user_tags(policy_id, user_tag_id)
SELECT policy.id, tag.id
FROM authorization_policies policy
JOIN user_tags tag ON policy.name = '__cpa_helper_tag_permission_' || CAST(tag.id AS TEXT)
WHERE policy.system_key = ''
ON CONFLICT DO NOTHING;

INSERT INTO authorization_policy_permissions(policy_id, permission_key)
SELECT policy.id, permissions.permission_key
FROM authorization_policies policy
JOIN user_tags tag ON policy.name = '__cpa_helper_tag_permission_' || CAST(tag.id AS TEXT)
JOIN user_tag_permissions permissions ON permissions.tag_id = tag.id
WHERE policy.system_key = '' AND tag.id <> -3
ON CONFLICT DO NOTHING;

DROP TABLE user_tag_permissions;

-- +goose Down
CREATE TABLE user_tag_permissions (
    tag_id BIGINT NOT NULL REFERENCES user_tags(id) ON DELETE CASCADE,
    permission_key TEXT NOT NULL,
    PRIMARY KEY (tag_id, permission_key)
);
CREATE INDEX ix_user_tag_permissions_permission ON user_tag_permissions(permission_key);

INSERT INTO user_tag_permissions(tag_id, permission_key)
SELECT links.user_tag_id, permissions.permission_key
FROM authorization_policy_user_tags links
JOIN authorization_policy_permissions permissions ON permissions.policy_id = links.policy_id
WHERE true
ON CONFLICT DO NOTHING;

DELETE FROM authorization_policies
WHERE system_key <> '' OR name LIKE '__cpa_helper_tag_permission_%';

DROP TABLE authorization_policy_permissions;
DROP INDEX IF EXISTS ux_authorization_policies_system_key;
ALTER TABLE authorization_policies DROP COLUMN system_key;
