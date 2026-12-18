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

	for _, name := range []string{"所有用户", "未分组用户", "全局管理员", "All users", "Ungrouped users", "Global administrator"} {
		requestJSONExpectStatus(t, handler, http.MethodPost, "/api/access/user-tags", map[string]any{
			"name": name, "description": "", "user_ids": []int{},
		}, adminCookies, http.StatusUnprocessableEntity)
	}

	var created struct {
		Item userTagPermissionView `json:"item"`
	}
	operatorPermissions := []string{
		"credentials.view",
		"credentials.manage",
		"credentials.inspection.manage",
		"proxies.use",
		"insights.usage.read",
		"insights.billing.read",
		"insights.records.read",
	}
	requestJSON(t, handler, http.MethodPost, "/api/access/user-tags", map[string]any{
		"name": "凭证运维", "description": "管理凭证并查看全站洞察数据", "user_ids": []int{},
	}, adminCookies, &created)
	if created.Item.ID <= 0 || created.Item.IsSystem {
		t.Fatalf("created tag = %+v", created.Item)
	}
	var operatorPolicy struct {
		Item struct {
			ID int64 `json:"id"`
		} `json:"item"`
	}
	requestJSON(t, handler, http.MethodPost, "/api/access/policies", map[string]any{
		"name": "凭证运维权限", "description": "管理凭证并查看全站洞察数据", "effect": "allow", "enabled": true,
		"user_tag_ids": []int{int(created.Item.ID)}, "resource_tag_ids": []int{}, "permissions": operatorPermissions,
	}, adminCookies, &operatorPolicy)
	if operatorPolicy.Item.ID <= 0 {
		t.Fatalf("created permission policy = %+v", operatorPolicy)
	}

	var updated struct {
		Item userTagPermissionView `json:"item"`
	}
	requestJSON(t, handler, http.MethodPut, "/api/access/user-tags/"+strconv.FormatInt(created.Item.ID, 10), map[string]any{
		"name": "凭证运维", "description": "更新描述", "user_ids": []int{},
	}, adminCookies, &updated)
	if updated.Item.Name != "凭证运维" || updated.Item.Description != "更新描述" {
		t.Fatalf("updated tag = %+v", updated.Item)
	}

	var bob struct {
		ID int `json:"id"`
	}
	requestJSON(t, handler, http.MethodPost, "/api/users", map[string]any{
		"username": "bob", "password": "bob-password", "nickname": "Bob",
	}, adminCookies, &bob)
	requestJSON(t, handler, http.MethodPut, fmt.Sprintf("/api/access/users/%d", bob.ID), map[string]any{
		"tag_ids": []int{int(created.Item.ID)},
	}, adminCookies, nil)
	bobCookies := requestJSON(t, handler, http.MethodPost, "/api/auth/login", map[string]any{
		"username": "bob", "password": "bob-password",
	}, nil, nil)
	var me userTagPermissionMeView
	requestJSON(t, handler, http.MethodGet, "/api/auth/me", nil, bobCookies, &me)
	if me.IsAdmin || !containsTagPermission(me.Permissions, "credentials.manage") || !containsTagPermission(me.Permissions, "insights.usage.read") || len(me.Tags) != 1 || me.Tags[0].ID != created.Item.ID {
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
		"tag_ids": []int{int(created.Item.ID)},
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
		if len(user.TagIDs) != 1 || user.TagIDs[0] != int(created.Item.ID) {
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
			"name": username + "-tag", "description": "", "user_ids": []int{},
		}, adminCookies, &tag)
		requestJSON(t, handler, http.MethodPost, "/api/access/policies", map[string]any{
			"name": username + "-policy", "description": "", "effect": "allow", "enabled": true,
			"user_tag_ids": []int{int(tag.Item.ID)}, "resource_tag_ids": []int{}, "permissions": permissions,
		}, adminCookies, nil)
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
		"name": "user-tag-manager-created", "description": "", "user_ids": []int{},
	}, userTagManager, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/access/resource-tags", map[string]any{
		"name": "blocked-resource-tag", "description": "", "upstreams": []string{}, "auth_files": []string{},
	}, userTagManager, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/access/resource-tags", nil, userTagManager, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/access/policies", map[string]any{
		"name": "blocked-policy", "effect": "allow", "user_tag_ids": []int{-1}, "resource_tag_ids": []int{-1}, "permissions": []string{},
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
		"name": "escalated-policy", "effect": "allow", "user_tag_ids": []int{-1}, "resource_tag_ids": []int{}, "permissions": []string{"models.manage"},
	}, policyManager, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/access/policies", map[string]any{
		"name": "managed-policy", "effect": "allow", "user_tag_ids": []int{-1}, "resource_tag_ids": []int{-1}, "permissions": []string{},
	}, policyManager, http.StatusOK)
}

func accessTestContainsIntTag(tags []userTagPermissionView, target int64) bool {
	for _, tag := range tags {
		if tag.ID == target {
			return true
		}
	}
	return false
}
