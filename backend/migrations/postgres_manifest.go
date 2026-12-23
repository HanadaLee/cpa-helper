package migrations

// PostgreSQLBaselineVersion is also the schema understood by the atomic SQLite importer.
// Regenerate the import baseline/manifest when advancing the current schema.
const PostgreSQLBaselineVersion int64 = LatestVersion

// PostgreSQLTables is the baseline's dependency order. Keep it in sync with both
// schemas; the importer refuses missing/extra tables or columns.
var PostgreSQLTables = []string{"app_settings", "codex_keeper_auth_states", "codex_keeper_cooldowns", "codex_keeper_upstream_cooldowns", "codex_keeper_runs", "codex_keeper_run_accounts", "collector_state", "exchange_rate", "keeper_window_rollup_state", "model_prices", "proxy_servers", "oidc_flows", "pricing_calendar_settings", "pricing_holiday_years", "pricing_holidays", "tutorials", "usage_hourly_rollups", "usage_records", "usage_repricing_audit", "quota_multiplier_audit", "usage_ingest_dedup", "usage_rollup_state", "upstream_annotations", "upstream_usage_state", "upstream_usage_hourly", "users", "user_tags", "user_tag_members", "resource_tags", "resource_tag_upstreams", "resource_tag_auth_files", "authorization_policies", "authorization_policy_user_tags", "authorization_policy_resource_tags", "authorization_policy_permissions", "authorization_sync_state", "authorization_sync_meta", "authorization_oauth_pending", "resource_groups", "resource_group_users", "resource_group_upstreams", "resource_group_auth_files", "resource_group_sync_state", "resource_group_sync_meta", "resource_group_oauth_pending", "oidc_identities", "oidc_sessions", "quota_cards", "quota_resets", "user_api_keys", "user_card_shop_favorites", "user_card_shop_tags", "user_quota_charges", "quota_card_deductions"}
