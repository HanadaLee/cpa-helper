package app_test

import (
	"fmt"
	"net/http"
	"strconv"
	"testing"

	backendApp "cpa-helper/backend/internal/app"
)

func TestAccessUserTagBuiltInNamesPermissionsAndAssignment(t *testing.T) {
	t.Setenv("CPA_HELPER_DATA_DIR", t.TempDir())
	app, err := backendApp.New()
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	handler := app.Routes()
	adminCookies := requestJSON(t, handler, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)

	for _, name := range []string{"所有用户", "未分组用户", "管理员", "凭证运维", "All users", "Ungrouped users", "Administrator", "Credential Operator"} {
		requestJSONExpectStatus(t, handler, http.MethodPost, "/api/access/user-tags", map[string]any{
			"name": name, "description": "", "user_ids": []int{}, "permissions": []string{},
		}, adminCookies, http.StatusUnprocessableEntity)
	}

	var created struct {
		Item userTagPermissionView `json:"item"`
	}
	requestJSON(t, handler, http.MethodPost, "/api/access/user-tags", map[string]any{
		"name": "只读审计", "description": "查看全站洞察", "user_ids": []int{},
		"permissions": []string{"insights.usage.read"},
	}, adminCookies, &created)
	if created.Item.ID <= 0 || len(created.Item.Permissions) != 1 || created.Item.Permissions[0] != "insights.usage.read" {
		t.Fatalf("created tag = %+v", created.Item)
	}

	var updated struct {
		Item userTagPermissionView `json:"item"`
	}
	requestJSON(t, handler, http.MethodPut, "/api/access/user-tags/"+strconv.FormatInt(created.Item.ID, 10), map[string]any{
		"name": "只读审计", "description": "更新描述", "user_ids": []int{},
	}, adminCookies, &updated)
	if len(updated.Item.Permissions) != 1 || updated.Item.Permissions[0] != "insights.usage.read" {
		t.Fatalf("omitted permissions did not preserve existing set: %+v", updated.Item)
	}

	var bob struct {
		ID int `json:"id"`
	}
	requestJSON(t, handler, http.MethodPost, "/api/users", map[string]any{
		"username": "bob", "password": "bob-password", "nickname": "Bob",
	}, adminCookies, &bob)
	requestJSON(t, handler, http.MethodPut, fmt.Sprintf("/api/access/users/%d", bob.ID), map[string]any{
		"tag_ids": []int{-4, int(created.Item.ID)},
	}, adminCookies, nil)
	bobCookies := requestJSON(t, handler, http.MethodPost, "/api/auth/login", map[string]any{
		"username": "bob", "password": "bob-password",
	}, nil, nil)
	var me userTagPermissionMeView
	requestJSON(t, handler, http.MethodGet, "/api/auth/me", nil, bobCookies, &me)
	if me.IsAdmin || !containsTagPermission(me.Permissions, "credentials.manage") || !containsTagPermission(me.Permissions, "insights.usage.read") || len(me.Tags) != 2 {
		t.Fatalf("bob identity = %+v", me)
	}

	requestJSONExpectStatus(t, handler, http.MethodPut, fmt.Sprintf("/api/access/users/%d", bob.ID), map[string]any{
		"tag_ids": []int{-1},
	}, adminCookies, http.StatusUnprocessableEntity)
	requestJSONExpectStatus(t, handler, http.MethodPut, fmt.Sprintf("/api/access/users/%d", bob.ID), map[string]any{
		"tag_ids": []int{-2},
	}, adminCookies, http.StatusUnprocessableEntity)

	requestJSON(t, handler, http.MethodPut, fmt.Sprintf("/api/access/users/%d", bob.ID), map[string]any{
		"tag_ids": []int{-3, int(created.Item.ID)},
	}, adminCookies, nil)
	requestJSON(t, handler, http.MethodGet, "/api/auth/me", nil, bobCookies, &me)
	if !me.IsAdmin || !containsTagPermission(me.Permissions, "*") || !accessTestContainsIntTag(me.Tags, -3) {
		t.Fatalf("administrator tag assignment = %+v", me)
	}
	requestJSON(t, handler, http.MethodPut, fmt.Sprintf("/api/access/users/%d", bob.ID), map[string]any{
		"tag_ids": []int{-4, int(created.Item.ID)},
	}, adminCookies, nil)

	var users struct {
		Items []struct {
			ID     int   `json:"id"`
			TagIDs []int `json:"tag_ids"`
		} `json:"items"`
	}
	requestJSON(t, handler, http.MethodGet, "/api/access/users", nil, adminCookies, &users)
	found := false
	for _, user := range users.Items {
		if user.ID != bob.ID {
			continue
		}
		found = true
		if len(user.TagIDs) != 2 || !containsTagPermissionInt(user.TagIDs, -4) || !containsTagPermissionInt(user.TagIDs, int(created.Item.ID)) {
			t.Fatalf("bob tag ids = %v", user.TagIDs)
		}
	}
	if !found {
		t.Fatal("bob missing from access users")
	}
}

func TestAccessTagManagementPermissionsAreSeparated(t *testing.T) {
	t.Setenv("CPA_HELPER_DATA_DIR", t.TempDir())
	app, err := backendApp.New()
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	handler := app.Routes()
	adminCookies := requestJSON(t, handler, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)

	createUserWithPermissions := func(username string, permissions []string) []*http.Cookie {
		t.Helper()
		var tag struct {
			Item userTagPermissionView `json:"item"`
		}
		requestJSON(t, handler, http.MethodPost, "/api/access/user-tags", map[string]any{
			"name": username + "-tag", "description": "", "user_ids": []int{}, "permissions": permissions,
		}, adminCookies, &tag)
		requestJSON(t, handler, http.MethodPost, "/api/users", map[string]any{
			"username": username, "password": username + "-password", "nickname": username,
			"tag_ids": []int{int(tag.Item.ID)},
		}, adminCookies, nil)
		return requestJSON(t, handler, http.MethodPost, "/api/auth/login", map[string]any{
			"username": username, "password": username + "-password",
		}, nil, nil)
	}

	userTagManager := createUserWithPermissions("user-tag-manager", []string{"access.user_tags.manage", "access.users.view"})
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/access/user-tags", nil, userTagManager, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/access/users", nil, userTagManager, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/access/user-tags", map[string]any{
		"name": "user-tag-manager-created", "description": "", "user_ids": []int{}, "permissions": []string{},
	}, userTagManager, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/access/resource-tags", map[string]any{
		"name": "blocked-resource-tag", "description": "", "upstreams": []string{}, "auth_files": []string{},
	}, userTagManager, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/access/resource-tags", nil, userTagManager, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/access/policies", map[string]any{
		"name": "blocked-policy", "effect": "allow", "user_tag_ids": []int{-1}, "resource_tag_ids": []int{-1},
	}, userTagManager, http.StatusForbidden)

	resourceTagManager := createUserWithPermissions("resource-tag-manager", []string{"access.resource_tags.manage"})
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/access/resource-tags", nil, resourceTagManager, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/access/resource-tags", map[string]any{
		"name": "managed-resource-tag", "description": "", "upstreams": []string{}, "auth_files": []string{},
	}, resourceTagManager, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/access/user-tags", nil, resourceTagManager, http.StatusForbidden)

	policyManager := createUserWithPermissions("policy-manager", []string{"access.policies.manage"})
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/access/user-tags", nil, policyManager, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/access/resource-tags", nil, policyManager, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/access/policies", map[string]any{
		"name": "managed-policy", "effect": "allow", "user_tag_ids": []int{-1}, "resource_tag_ids": []int{-1},
	}, policyManager, http.StatusOK)
}

func containsTagPermissionInt(items []int, target int) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func accessTestContainsIntTag(tags []userTagPermissionView, target int64) bool {
	for _, tag := range tags {
		if tag.ID == target {
			return true
		}
	}
	return false
}
