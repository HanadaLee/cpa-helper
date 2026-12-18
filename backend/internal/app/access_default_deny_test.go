package app_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	backendApp "cpa-helper/backend/internal/app"
	_ "modernc.org/sqlite"
)

type accessUserTagView struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	UserIDs     []int    `json:"user_ids"`
	Permissions []string `json:"permissions"`
	SystemKey   string   `json:"system_key"`
	IsSystem    bool     `json:"is_system"`
}

type accessResourceTagView struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	SystemKey string `json:"system_key"`
	IsSystem  bool   `json:"is_system"`
}

func accessTestContainsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func accessTestContainsInt(items []int, target int) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func accessTestHasPositiveInt(items []int) bool {
	for _, item := range items {
		if item > 0 {
			return true
		}
	}
	return false
}

func accessTestCoreRefs(t *testing.T, core *rgFakeCore, section, resource string) []string {
	t.Helper()
	refs, exists := core.refs(section, resource)
	if !exists {
		t.Fatalf("%s/%s is missing", section, resource)
	}
	return refs
}

func TestAccessBuiltInTagsAPIAndEditingProtection(t *testing.T) {
	core := newRGFakeCore()
	h, cookies := cpaManagementTestClient(t, core)
	bob, _ := rgCreateUser(t, h, cookies, "bob")
	var ordinaryUserTag, ordinaryResourceTag map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/user-tags", map[string]any{"name": "VIP", "user_ids": []int{1}}, cookies, &ordinaryUserTag)
	requestJSON(t, h, http.MethodPost, "/api/access/resource-tags", map[string]any{"name": "Tagged", "auth_files": []string{"fixture.json"}}, cookies, &ordinaryResourceTag)

	var userTags struct {
		Items []accessUserTagView `json:"items"`
	}
	requestJSON(t, h, http.MethodGet, "/api/access/user-tags", nil, cookies, &userTags)
	if len(userTags.Items) != 5 || userTags.Items[0].ID != -1 || userTags.Items[0].SystemKey != "all_users" || !userTags.Items[0].IsSystem || userTags.Items[0].Name != "所有用户" || userTags.Items[1].ID != -2 || userTags.Items[1].SystemKey != "ungrouped_users" || userTags.Items[2].ID != -3 || userTags.Items[2].SystemKey != "administrator" || userTags.Items[2].Name != "管理员" || !userTags.Items[3].IsSystem || userTags.Items[3].ID != -4 || userTags.Items[3].SystemKey != "credential_operator" || userTags.Items[3].Name != "凭证运维" || userTags.Items[4].IsSystem {
		t.Fatalf("user tags = %+v", userTags.Items)
	}
	if fmt.Sprint(userTags.Items[2].Permissions) != "[*]" || !accessTestContainsString(userTags.Items[3].Permissions, "credentials.manage") || !accessTestContainsString(userTags.Items[3].Permissions, "insights.usage.read") {
		t.Fatalf("built-in tag permissions = %+v / %+v", userTags.Items[2].Permissions, userTags.Items[3].Permissions)
	}
	if fmt.Sprint(userTags.Items[0].UserIDs) != fmt.Sprintf("[1 %d]", bob.ID) || fmt.Sprint(userTags.Items[1].UserIDs) != fmt.Sprintf("[%d]", bob.ID) {
		t.Fatalf("dynamic built-in user memberships = %+v", userTags.Items)
	}

	var resourceTags struct {
		Items []accessResourceTagView `json:"items"`
	}
	requestJSON(t, h, http.MethodGet, "/api/access/resource-tags", nil, cookies, &resourceTags)
	if len(resourceTags.Items) != 3 || resourceTags.Items[0].ID != -1 || resourceTags.Items[0].SystemKey != "all_credentials" || resourceTags.Items[0].Name != "所有凭证" || !resourceTags.Items[0].IsSystem || resourceTags.Items[1].ID != -2 || resourceTags.Items[1].SystemKey != "ungrouped_credentials" || resourceTags.Items[2].IsSystem {
		t.Fatalf("resource tags = %+v", resourceTags.Items)
	}

	var users struct {
		Items []struct {
			ID     int   `json:"id"`
			TagIDs []int `json:"tag_ids"`
		} `json:"items"`
	}
	requestJSON(t, h, http.MethodGet, "/api/access/users", nil, cookies, &users)
	if len(users.Items) == 0 || len(users.Items[0].TagIDs) != 2 || !accessTestContainsInt(users.Items[0].TagIDs, -3) || !accessTestHasPositiveInt(users.Items[0].TagIDs) {
		t.Fatalf("user memberships = %+v", users.Items)
	}

	for _, path := range []string{"/api/access/user-tags/-1", "/api/access/user-tags/-2", "/api/access/user-tags/-3", "/api/access/user-tags/-4", "/api/access/resource-tags/-1", "/api/access/resource-tags/-2"} {
		requestJSONExpectStatus(t, h, http.MethodPut, path, map[string]any{"name": "Changed"}, cookies, http.StatusUnprocessableEntity)
		requestJSONExpectStatus(t, h, http.MethodDelete, path, nil, cookies, http.StatusUnprocessableEntity)
	}
	requestJSONExpectStatus(t, h, http.MethodPut, "/api/access/users/1", map[string]any{"tag_ids": []int{-1}}, cookies, http.StatusUnprocessableEntity)
	requestJSONExpectStatus(t, h, http.MethodPost, "/api/codex-keeper/oauth/start", map[string]any{"provider": "codex", "tag_ids": []int{-2}}, cookies, http.StatusUnprocessableEntity)

	var policy map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{
		"name": "Built-ins allowed", "effect": "allow", "user_tag_ids": []int{-1}, "resource_tag_ids": []int{-1},
	}, cookies, &policy)
}

func TestAccessDefaultDenyAndResourceSystemTags(t *testing.T) {
	core := newRGFakeCore()
	core.enforceRules = true
	h, cookies := cpaManagementTestClient(t, core)
	alice, aliceCookies := rgCreateUser(t, h, cookies, "alice")
	aliceKey := rgCreateKey(t, h, aliceCookies, "alice")
	aliceScope := rgCallerScope(aliceKey.APIKey)

	var resources struct {
		Upstreams []rgUpstreamInventory `json:"upstreams"`
	}
	requestJSON(t, h, http.MethodGet, "/api/access/resources", nil, cookies, &resources)
	if len(resources.Upstreams) < 2 {
		t.Fatalf("upstreams = %+v", resources.Upstreams)
	}
	requestJSON(t, h, http.MethodPost, "/api/access/resource-tags", map[string]any{
		"name": "Tagged one", "auth_files": []string{"fixture.json"}, "upstreams": []string{resources.Upstreams[0].Key},
	}, cookies, nil)
	requestJSON(t, h, http.MethodGet, "/api/access/resources", nil, cookies, &resources)
	firstCredential := strings.ToLower(resources.Upstreams[0].CredentialID)
	secondCredential := strings.ToLower(resources.Upstreams[1].CredentialID)
	if firstCredential == "" || secondCredential == "" || firstCredential == secondCredential {
		t.Fatalf("stable credential ids missing: %+v", resources.Upstreams)
	}

	// Every credential, including untagged ones, is denied until an allow
	// policy matches it.
	rgRequireRefs(t, core, "auth-files", "fixture.json")
	rgRequireRefs(t, core, "auth-files", "other.json")
	rgRequireRefs(t, core, "upstream-api-keys", firstCredential)
	rgRequireRefs(t, core, "upstream-api-keys", secondCredential)

	var ungroupedPolicy map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{
		"name": "Only ungrouped", "effect": "allow", "user_tag_ids": []int{-1}, "resource_tag_ids": []int{-2},
	}, cookies, &ungroupedPolicy)
	rgRequireRefs(t, core, "auth-files", "other.json", aliceScope)
	rgRequireRefs(t, core, "auth-files", "fixture.json")
	rgRequireRefs(t, core, "upstream-api-keys", secondCredential, aliceScope)
	rgRequireRefs(t, core, "upstream-api-keys", firstCredential)

	// Once the remaining resources are tagged, none match the computed
	// ungrouped resource tag and their prior refs are revoked.
	requestJSON(t, h, http.MethodPost, "/api/access/resource-tags", map[string]any{
		"name": "Tagged two", "auth_files": []string{"other.json"}, "upstreams": []string{resources.Upstreams[1].Key},
	}, cookies, nil)
	rgRequireRefs(t, core, "auth-files", "other.json")
	rgRequireRefs(t, core, "upstream-api-keys", secondCredential)

	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{
		"name": "All access", "effect": "allow", "user_tag_ids": []int{-1}, "resource_tag_ids": []int{-1},
	}, cookies, nil)
	rgRequireRefs(t, core, "auth-files", "fixture.json", aliceScope)
	rgRequireRefs(t, core, "auth-files", "other.json", aliceScope)
	rgRequireRefs(t, core, "upstream-api-keys", firstCredential, aliceScope)
	rgRequireRefs(t, core, "upstream-api-keys", secondCredential, aliceScope)
	_ = alice
}

func TestAccessUserSystemTagsAndDenyPrecedence(t *testing.T) {
	core := newRGFakeCore()
	h, cookies := cpaManagementTestClient(t, core)
	alice, aliceCookies := rgCreateUser(t, h, cookies, "alice")
	_, bobCookies := rgCreateUser(t, h, cookies, "bob")
	aliceScope := rgCallerScope(rgCreateKey(t, h, aliceCookies, "alice").APIKey)
	bobScope := rgCallerScope(rgCreateKey(t, h, bobCookies, "bob").APIKey)
	var vip map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/user-tags", map[string]any{"name": "VIP", "user_ids": []int{alice.ID}}, cookies, &vip)
	vipID := accessTagID(t, vip)

	var allow map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{
		"name": "Ungrouped only", "effect": "allow", "user_tag_ids": []int{-2}, "resource_tag_ids": []int{-1},
	}, cookies, &allow)
	rgRequireRefs(t, core, "auth-files", "fixture.json", bobScope)
	rgRequireRefs(t, core, "auth-files", "other.json", bobScope)
	if got := len(accessTestCoreRefs(t, core, "auth-files", "fixture.json")); got != 1 {
		t.Fatalf("grouped alice received refs: %d", got)
	}

	var deny map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{
		"name": "Deny everyone", "effect": "deny", "user_tag_ids": []int{-1}, "resource_tag_ids": []int{-1},
	}, cookies, &deny)
	rgRequireRefs(t, core, "auth-files", "fixture.json")
	rgRequireRefs(t, core, "auth-files", "other.json")
	denyID := int(deny["item"].(map[string]any)["id"].(float64))
	requestJSON(t, h, http.MethodDelete, fmt.Sprintf("/api/access/policies/%d", denyID), nil, cookies, nil)
	rgRequireRefs(t, core, "auth-files", "fixture.json", bobScope)

	allowID := int(allow["item"].(map[string]any)["id"].(float64))
	requestJSON(t, h, http.MethodPut, fmt.Sprintf("/api/access/policies/%d", allowID), map[string]any{
		"name": "Ungrouped only", "effect": "allow", "user_tag_ids": []int{-1}, "resource_tag_ids": []int{-1},
	}, cookies, nil)
	rgRequireRefs(t, core, "auth-files", "fixture.json", aliceScope, bobScope)
	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{
		"name": "Deny VIP", "effect": "deny", "user_tag_ids": []int{vipID}, "resource_tag_ids": []int{-1},
	}, cookies, nil)
	rgRequireRefs(t, core, "auth-files", "fixture.json", bobScope)
	if got := len(accessTestCoreRefs(t, core, "auth-files", "fixture.json")); got != 1 {
		t.Fatalf("deny did not override VIP allow: %d refs", got)
	}
}

func TestStartupUpgradeFallbackAndAuthorizationSync(t *testing.T) {
	core := newRGFakeCore()
	core.enforceRules = true
	cpa := httptest.NewServer(core)
	defer cpa.Close()
	t.Setenv("CPA_HELPER_DATABASE_URL", "")
	dataDir := t.TempDir()
	t.Setenv("CPA_HELPER_DATA_DIR", dataDir)
	ctx := context.Background()

	first, err := backendApp.NewWithOptions(ctx, backendApp.NewOptions{Migrate: true})
	if err != nil {
		t.Fatal(err)
	}
	h := first.Routes()
	adminCookies := requestJSON(t, h, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)
	requestJSON(t, h, http.MethodPut, "/api/settings", map[string]any{
		"cliaproxy_url": cpa.URL, "management_key": "test-management-key",
	}, adminCookies, nil)
	adminKey := rgCreateKey(t, h, adminCookies, "admin")
	adminScope := rgCallerScope(adminKey.APIKey)
	first.Close()

	db, err := sql.Open("sqlite", filepath.Join(dataDir, "db", "cpa_helper.sqlite3")+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{`DELETE FROM user_tags WHERE id < 0`, `DELETE FROM resource_tags WHERE id < 0`} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			db.Close()
			t.Fatal(err)
		}
	}
	db.Close()

	second, err := backendApp.NewWithOptions(ctx, backendApp.NewOptions{RequireReady: true, StartBackground: true})
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	h = second.Routes()
	adminCookies = rgLogin(t, h, "admin", "test-password")

	var policies struct {
		Items []struct {
			Name           string `json:"name"`
			Effect         string `json:"effect"`
			Enabled        bool   `json:"enabled"`
			UserTagIDs     []int  `json:"user_tag_ids"`
			ResourceTagIDs []int  `json:"resource_tag_ids"`
		} `json:"items"`
	}
	requestJSON(t, h, http.MethodGet, "/api/access/policies", nil, adminCookies, &policies)
	if len(policies.Items) != 1 || policies.Items[0].Name != "存量访问兜底" || policies.Items[0].Effect != "allow" || !policies.Items[0].Enabled || fmt.Sprint(policies.Items[0].UserTagIDs) != "[-1]" || fmt.Sprint(policies.Items[0].ResourceTagIDs) != "[-1]" {
		t.Fatalf("upgrade fallback policy = %+v", policies.Items)
	}

	deadline := time.Now().Add(10 * time.Second)
	for {
		refs, exists := core.refs("auth-files", "fixture.json")
		if exists && len(refs) == 1 && refs[0] == adminScope {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("startup sync did not apply fallback: exists=%v refs=%v", exists, refs)
		}
		time.Sleep(25 * time.Millisecond)
	}
}
