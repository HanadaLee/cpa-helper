package app_test

import (
	"fmt"
	"net/http"
	"testing"

	backendApp "cpa-helper/backend/internal/app"
)

type rbacRoleListResponse struct {
	Items []struct {
		ID   int64  `json:"id"`
		Key  string `json:"key"`
		Name string `json:"name"`
	} `json:"items"`
}

func roleIDByKey(t *testing.T, roles rbacRoleListResponse, key string) int64 {
	t.Helper()
	for _, role := range roles.Items {
		if role.Key == key {
			return role.ID
		}
	}
	t.Fatalf("role %q not found in %+v", key, roles.Items)
	return 0
}

func TestCredentialOperatorRBACBoundaries(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("CPA_HELPER_DATA_DIR", dataDir)
	app, err := backendApp.New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	defer app.Close()
	handler := app.Routes()

	admin := requestJSON(t, handler, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)
	var roles rbacRoleListResponse
	requestJSON(t, handler, http.MethodGet, "/api/rbac/roles", nil, admin, &roles)
	opsRoleID := roleIDByKey(t, roles, "credential_operator")
	memberRoleID := roleIDByKey(t, roles, "member")

	requestJSON(t, handler, http.MethodPost, "/api/users", map[string]any{
		"username": "ops", "password": "ops-password", "nickname": "Credential Ops",
		"role_ids": []int64{opsRoleID},
	}, admin, nil)
	requestJSON(t, handler, http.MethodPost, "/api/users", map[string]any{
		"username": "member", "password": "member-password", "nickname": "Member",
		"role_ids": []int64{memberRoleID},
	}, admin, nil)

	ops := requestJSON(t, handler, http.MethodPost, "/api/auth/login", map[string]any{
		"username": "ops", "password": "ops-password",
	}, nil, nil)
	member := requestJSON(t, handler, http.MethodPost, "/api/auth/login", map[string]any{
		"username": "member", "password": "member-password",
	}, nil, nil)

	seedUsageRecordWithValues(t, dataDir, usageRecordSeed{
		Timestamp: "2026-12-18T10:00:00+08:00", Username: "admin", Source: "admin-source",
		RequestID: "req-rbac-boundary", DedupeKey: "rbac-boundary-1",
		RawJSON: `{"request_id":"req-rbac-boundary"}`, InputTokens: 10, OutputTokens: 2, TotalTokens: 12,
	})

	// Credential operators can operate credentials and read global insights.
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/codex-keeper/status", nil, ops, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/codex-keeper/logs/clear", nil, ops, http.StatusOK)
	summary := struct {
		TotalRecords int `json:"total_records"`
	}{}
	requestJSON(t, handler, http.MethodGet, "/api/usage/summary?scope=admin&start=2026-12-18T00:00:00%2B08:00&end=2026-12-19T00:00:00%2B08:00", nil, ops, &summary)
	if summary.TotalRecords != 1 {
		t.Fatalf("credential operator global usage records = %d, want 1", summary.TotalRecords)
	}
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/usage/billing?scope=admin", nil, ops, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/usage/records?scope=admin&page=1&page_size=10", nil, ops, http.StatusOK)

	// Form support permissions allow using/creating proxies but not managing them.
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/proxies", nil, ops, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/proxies", map[string]any{
		"name": "ops-proxy", "url": "http://127.0.0.1:18080",
	}, ops, http.StatusNoContent)
	requestJSONExpectStatus(t, handler, http.MethodPut, "/api/proxies/1", map[string]any{
		"name": "renamed", "url": "http://127.0.0.1:18080",
	}, ops, http.StatusForbidden)

	// Resource operators can assign membership through scoped routes, not edit metadata.
	var tagResponse struct {
		Item struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"item"`
	}
	requestJSON(t, handler, http.MethodPost, "/api/access/resource-tags", map[string]any{
		"name": "ops-tag", "description": "ops", "upstreams": []string{}, "auth_files": []string{},
	}, admin, &tagResponse)
	if tagResponse.Item.ID == 0 {
		t.Fatal("created resource tag missing id")
	}
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/access/resource-tags", nil, ops, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/access/resources", nil, ops, http.StatusForbidden)
	scopedTagPath := fmt.Sprintf("/api/access/resource-tags/%d", tagResponse.Item.ID)
	requestJSONExpectStatus(t, handler, http.MethodPut, scopedTagPath+"/auth-files", map[string]any{
		"auth_files": []string{"ops.json"},
	}, ops, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodPut, scopedTagPath+"/upstreams", map[string]any{
		"upstreams": []string{},
	}, ops, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodPut, scopedTagPath, map[string]any{
		"name": "renamed", "description": "changed", "upstreams": []string{}, "auth_files": []string{},
	}, ops, http.StatusForbidden)
	var tagsAfter struct {
		Items []struct {
			ID        int64    `json:"id"`
			Name      string   `json:"name"`
			AuthFiles []string `json:"auth_files"`
		} `json:"items"`
	}
	requestJSON(t, handler, http.MethodGet, "/api/access/resource-tags", nil, ops, &tagsAfter)
	foundTag := false
	for _, item := range tagsAfter.Items {
		if item.ID == tagResponse.Item.ID {
			foundTag = true
			if item.Name != "ops-tag" {
				t.Fatalf("scoped tag update changed name to %q", item.Name)
			}
			if len(item.AuthFiles) != 1 || item.AuthFiles[0] != "ops.json" {
				t.Fatalf("scoped auth-file memberships = %#v", item.AuthFiles)
			}
		}
	}
	if !foundTag {
		t.Fatal("resource tag missing after scoped update")
	}

	// Operators cannot cross into unrelated administration or financial mutation.
	for _, path := range []string{
		"/api/users",
		"/api/rbac/roles",
		"/api/settings",
		"/api/settings/user-defaults",
		"/api/cpamc/config",
		"/api/upstreams",
		"/api/model-prices",
	} {
		requestJSONExpectStatus(t, handler, http.MethodGet, path, nil, ops, http.StatusForbidden)
	}
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/rbac/roles", map[string]any{
		"name": "forbidden-role", "description": "", "permissions": []string{},
	}, ops, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/usage/billing/reprice?scope=admin&start=2026-12-18&end=2026-12-19", nil, ops, http.StatusForbidden)

	// A normal member falls back to their own account data and cannot read global billing.
	memberSummary := struct {
		TotalRecords int `json:"total_records"`
	}{}
	requestJSON(t, handler, http.MethodGet, "/api/usage/summary?scope=admin&start=2026-12-18T00:00:00%2B08:00&end=2026-12-19T00:00:00%2B08:00", nil, member, &memberSummary)
	if memberSummary.TotalRecords != 0 {
		t.Fatalf("member scope=admin leaked %d global records", memberSummary.TotalRecords)
	}
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/usage/billing?scope=admin", nil, member, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/proxies", nil, member, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/codex-keeper/logs/clear", nil, member, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodPut, scopedTagPath+"/auth-files", map[string]any{
		"auth_files": []string{"member.json"},
	}, member, http.StatusForbidden)

	// Verify the response uses the permission catalog and role key, not a hard-coded name.
	me := struct {
		IsAdmin     bool     `json:"is_admin"`
		Permissions []string `json:"permissions"`
		Roles       []struct {
			Key string `json:"key"`
		} `json:"roles"`
	}{}
	requestJSON(t, handler, http.MethodGet, "/api/auth/me", nil, ops, &me)
	if me.IsAdmin {
		t.Fatal("credential operator must not be treated as administrator")
	}
	if !containsString(me.Permissions, "credentials.manage") || !containsString(me.Permissions, "insights.usage.read") {
		t.Fatalf("credential operator permissions = %#v", me.Permissions)
	}
	if len(me.Roles) != 1 || me.Roles[0].Key != "credential_operator" {
		t.Fatalf("credential operator roles = %#v", me.Roles)
	}

	// Standalone usage filter options require any one insight read permission,
	// because billing and request-record pages both use this endpoint.
	var billingRole struct {
		ID int64 `json:"id"`
	}
	requestJSON(t, handler, http.MethodPost, "/api/rbac/roles", map[string]any{
		"name": "billing-viewer", "description": "", "permissions": []string{"insights.billing.read"},
	}, admin, &billingRole)
	requestJSON(t, handler, http.MethodPost, "/api/users", map[string]any{
		"username": "billingviewer", "password": "billing-password", "nickname": "Billing Viewer",
		"role_ids": []int64{billingRole.ID},
	}, admin, nil)
	billingViewer := requestJSON(t, handler, http.MethodPost, "/api/auth/login", map[string]any{
		"username": "billingviewer", "password": "billing-password",
	}, nil, nil)
	var globalOptions struct {
		Users []struct {
			Label string `json:"label"`
		} `json:"users"`
	}
	requestJSON(t, handler, http.MethodGet, "/api/usage/options?scope=admin&start=2026-12-18T00:00:00%2B08:00&end=2026-12-19T00:00:00%2B08:00", nil, billingViewer, &globalOptions)
	hasAdminOption := false
	for _, option := range globalOptions.Users {
		if option.Label == "Admin" {
			hasAdminOption = true
			break
		}
	}
	if !hasAdminOption {
		t.Fatalf("billing-only user did not receive global usage options: %#v", globalOptions.Users)
	}
}
