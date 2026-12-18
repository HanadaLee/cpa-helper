-- +goose Up
CREATE TABLE user_tag_permissions (
    tag_id INTEGER NOT NULL REFERENCES user_tags(id) ON DELETE CASCADE,
    permission_key TEXT NOT NULL,
    PRIMARY KEY (tag_id, permission_key)
);
CREATE INDEX ix_user_tag_permissions_permission ON user_tag_permissions(permission_key);

INSERT INTO user_tags(id, name, description, legacy_group_id, created_at, updated_at) VALUES
(-3, '__cpa_helper_system_user_administrator', '', NULL, strftime('%Y-%m-%dT%H:%M:%S+08:00','now','+8 hours'), strftime('%Y-%m-%dT%H:%M:%S+08:00','now','+8 hours')),
(-4, '__cpa_helper_system_user_credential_operator', '', NULL, strftime('%Y-%m-%dT%H:%M:%S+08:00','now','+8 hours'), strftime('%Y-%m-%dT%H:%M:%S+08:00','now','+8 hours'))
ON CONFLICT DO NOTHING;

INSERT INTO user_tag_permissions(tag_id, permission_key)
SELECT -3, '*' WHERE EXISTS (SELECT 1 FROM user_tags WHERE id = -3)
ON CONFLICT DO NOTHING;
INSERT INTO user_tag_permissions(tag_id, permission_key)
SELECT -4, permission_key
FROM (
    SELECT 'credentials.view' AS permission_key
    UNION ALL SELECT 'credentials.manage'
    UNION ALL SELECT 'credentials.inspection.manage'
    UNION ALL SELECT 'proxies.use'
    UNION ALL SELECT 'insights.usage.read'
    UNION ALL SELECT 'insights.billing.read'
    UNION ALL SELECT 'insights.records.read'
) permissions
WHERE EXISTS (SELECT 1 FROM user_tags WHERE id = -4)
ON CONFLICT DO NOTHING;

INSERT INTO user_tag_members(tag_id, user_id)
SELECT -3, users.id FROM users WHERE users.is_admin = 1
ON CONFLICT DO NOTHING;
INSERT INTO user_tag_members(tag_id, user_id)
SELECT -3, user_roles.user_id
FROM user_roles JOIN roles ON roles.id = user_roles.role_id
WHERE roles.role_key = 'administrator'
ON CONFLICT DO NOTHING;
INSERT INTO user_tag_members(tag_id, user_id)
SELECT -4, user_roles.user_id
FROM user_roles JOIN roles ON roles.id = user_roles.role_id
WHERE roles.role_key = 'credential_operator'
ON CONFLICT DO NOTHING;

UPDATE users SET is_admin = CASE WHEN EXISTS (
    SELECT 1 FROM user_tag_members WHERE user_tag_members.user_id = users.id AND user_tag_members.tag_id = -3
) THEN 1 ELSE 0 END;

DROP TABLE user_roles;
DROP TABLE role_permissions;
DROP TABLE roles;

-- +goose Down
CREATE TABLE roles (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    role_key TEXT UNIQUE,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    is_system INTEGER NOT NULL DEFAULT 0,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX ux_roles_name_ci ON roles(lower(name));
CREATE TABLE role_permissions (
    role_id INTEGER NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_key TEXT NOT NULL,
    PRIMARY KEY (role_id, permission_key)
);
CREATE INDEX ix_role_permissions_permission ON role_permissions(permission_key);
CREATE TABLE user_roles (
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id INTEGER NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, role_id)
);
CREATE INDEX ix_user_roles_role ON user_roles(role_id);
INSERT INTO roles(role_key, name, description, is_system, created_at, updated_at) VALUES
('administrator', '管理员', '拥有全部平台管理权限', 1, strftime('%Y-%m-%dT%H:%M:%S+08:00','now','+8 hours'), strftime('%Y-%m-%dT%H:%M:%S+08:00','now','+8 hours')),
('credential_operator', '凭证运维', '管理凭证、OAuth 登录与 Codex 巡检，并查看全站洞察数据', 1, strftime('%Y-%m-%dT%H:%M:%S+08:00','now','+8 hours'), strftime('%Y-%m-%dT%H:%M:%S+08:00','now','+8 hours')),
('member', '普通用户', '仅使用我的网关能力', 1, strftime('%Y-%m-%dT%H:%M:%S+08:00','now','+8 hours'), strftime('%Y-%m-%dT%H:%M:%S+08:00','now','+8 hours'));
INSERT INTO role_permissions(role_id, permission_key) SELECT id, '*' FROM roles WHERE role_key = 'administrator';
INSERT INTO role_permissions(role_id, permission_key)
SELECT r.id, p.permission_key FROM roles r JOIN (
    SELECT 'credentials.manage' AS permission_key UNION ALL SELECT 'proxies.use'
    UNION ALL SELECT 'insights.usage.read' UNION ALL SELECT 'insights.billing.read'
    UNION ALL SELECT 'insights.records.read'
) p ON 1 = 1 WHERE r.role_key = 'credential_operator';
INSERT INTO user_roles(user_id, role_id)
SELECT m.user_id, r.id FROM user_tag_members m JOIN roles r ON r.role_key = 'administrator' WHERE m.tag_id = -3;
INSERT INTO user_roles(user_id, role_id)
SELECT m.user_id, r.id FROM user_tag_members m JOIN roles r ON r.role_key = 'credential_operator'
WHERE m.tag_id = -4 AND NOT EXISTS (SELECT 1 FROM user_roles ur WHERE ur.user_id = m.user_id AND ur.role_id = r.id);
INSERT INTO user_roles(user_id, role_id)
SELECT u.id, r.id FROM users u JOIN roles r ON r.role_key = 'member'
WHERE NOT EXISTS (SELECT 1 FROM user_roles ur JOIN roles existing ON existing.id = ur.role_id
                  WHERE ur.user_id = u.id AND existing.role_key IN ('administrator', 'credential_operator'));
DROP TABLE user_tag_permissions;
