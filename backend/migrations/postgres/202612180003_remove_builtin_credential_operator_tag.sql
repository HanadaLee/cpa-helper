-- +goose Up
INSERT INTO user_tags(name, description, legacy_group_id, created_at, updated_at)
SELECT '凭证运维', '管理凭证、OAuth 登录与 Codex 巡检，并查看全站洞察数据', NULL, created_at, updated_at
FROM user_tags
WHERE id = -4
  AND (
      EXISTS (SELECT 1 FROM user_tag_members WHERE tag_id = -4)
      OR EXISTS (SELECT 1 FROM authorization_policy_user_tags WHERE user_tag_id = -4)
  )
ON CONFLICT DO NOTHING;

INSERT INTO user_tag_permissions(tag_id, permission_key)
SELECT target.id, permissions.permission_key
FROM user_tags target
JOIN user_tag_permissions permissions ON permissions.tag_id = -4
WHERE target.id = (SELECT id FROM user_tags WHERE name = '凭证运维' AND id > 0 LIMIT 1)
ON CONFLICT DO NOTHING;

INSERT INTO user_tag_members(tag_id, user_id)
SELECT target.id, members.user_id
FROM user_tags target
JOIN user_tag_members members ON members.tag_id = -4
WHERE target.id = (SELECT id FROM user_tags WHERE name = '凭证运维' AND id > 0 LIMIT 1)
ON CONFLICT DO NOTHING;

INSERT INTO authorization_policy_user_tags(policy_id, user_tag_id)
SELECT links.policy_id, target.id
FROM authorization_policy_user_tags links
JOIN user_tags target ON target.id = (SELECT id FROM user_tags WHERE name = '凭证运维' AND id > 0 LIMIT 1)
WHERE links.user_tag_id = -4
ON CONFLICT DO NOTHING;

DELETE FROM authorization_policy_user_tags WHERE user_tag_id = -4;
DELETE FROM user_tags WHERE id = -4;

-- +goose Down
-- The old built-in tag is recreated by the previous release's bootstrap when needed.
-- Keep converted custom tags intact during rollback.
SELECT 1;
