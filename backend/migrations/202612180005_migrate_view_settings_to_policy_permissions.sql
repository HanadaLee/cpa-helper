-- +goose Up
INSERT OR IGNORE INTO user_tags(id, name, description, created_at, updated_at)
SELECT -1, '__cpa_helper_system_user_all_users', '', strftime('%Y-%m-%dT%H:%M:%S+08:00','now','+8 hours'), strftime('%Y-%m-%dT%H:%M:%S+08:00','now','+8 hours')
FROM app_settings
WHERE id = 1 AND (allow_user_account_status = 1 OR allow_user_usage_history = 1);

INSERT OR IGNORE INTO authorization_policies(name, description, effect, enabled, system_key, created_at, updated_at)
SELECT '__cpa_helper_access_setting_credentials_view', '', 'allow', 1, '',
       strftime('%Y-%m-%dT%H:%M:%S+08:00','now','+8 hours'), strftime('%Y-%m-%dT%H:%M:%S+08:00','now','+8 hours')
FROM app_settings WHERE id = 1 AND allow_user_account_status = 1;

INSERT OR IGNORE INTO authorization_policies(name, description, effect, enabled, system_key, created_at, updated_at)
SELECT '__cpa_helper_access_setting_insights_usage_read', '', 'allow', 1, '',
       strftime('%Y-%m-%dT%H:%M:%S+08:00','now','+8 hours'), strftime('%Y-%m-%dT%H:%M:%S+08:00','now','+8 hours')
FROM app_settings WHERE id = 1 AND allow_user_usage_history = 1;

INSERT INTO authorization_policy_user_tags(policy_id, user_tag_id)
SELECT policy.id, -1
FROM authorization_policies policy
JOIN app_settings settings ON settings.id = 1 AND settings.allow_user_account_status = 1
WHERE policy.name = '__cpa_helper_access_setting_credentials_view'
ON CONFLICT DO NOTHING;

INSERT INTO authorization_policy_permissions(policy_id, permission_key)
SELECT policy.id, 'credentials.view'
FROM authorization_policies policy
JOIN app_settings settings ON settings.id = 1 AND settings.allow_user_account_status = 1
WHERE policy.name = '__cpa_helper_access_setting_credentials_view'
ON CONFLICT DO NOTHING;

INSERT INTO authorization_policy_user_tags(policy_id, user_tag_id)
SELECT policy.id, -1
FROM authorization_policies policy
JOIN app_settings settings ON settings.id = 1 AND settings.allow_user_usage_history = 1
WHERE policy.name = '__cpa_helper_access_setting_insights_usage_read'
ON CONFLICT DO NOTHING;

INSERT INTO authorization_policy_permissions(policy_id, permission_key)
SELECT policy.id, 'insights.usage.read'
FROM authorization_policies policy
JOIN app_settings settings ON settings.id = 1 AND settings.allow_user_usage_history = 1
WHERE policy.name = '__cpa_helper_access_setting_insights_usage_read'
ON CONFLICT DO NOTHING;

ALTER TABLE app_settings DROP COLUMN allow_user_account_status;
ALTER TABLE app_settings DROP COLUMN allow_user_usage_history;

-- +goose Down
ALTER TABLE app_settings ADD COLUMN allow_user_account_status BOOLEAN NOT NULL DEFAULT 0;
ALTER TABLE app_settings ADD COLUMN allow_user_usage_history BOOLEAN NOT NULL DEFAULT 0;

UPDATE app_settings
SET allow_user_account_status = CASE WHEN EXISTS (
        SELECT 1 FROM authorization_policies WHERE name = '__cpa_helper_access_setting_credentials_view' AND enabled = 1 AND effect = 'allow'
    ) THEN 1 ELSE 0 END,
    allow_user_usage_history = CASE WHEN EXISTS (
        SELECT 1 FROM authorization_policies WHERE name = '__cpa_helper_access_setting_insights_usage_read' AND enabled = 1 AND effect = 'allow'
    ) THEN 1 ELSE 0 END
WHERE id = 1;

DELETE FROM authorization_policies
WHERE name IN ('__cpa_helper_access_setting_credentials_view', '__cpa_helper_access_setting_insights_usage_read');
