package app_test

import (
	"net/http"
	"strconv"
	"testing"

	backendApp "cpa-helper/backend/internal/app"
)

type userTagPermissionView struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	SystemKey   string   `json:"system_key"`
	IsSystem    bool     `json:"is_system"`
	UserIDs     []int    `json:"user_ids"`
	Permissions []string `json:"permissions"`
}

type userTagPermissionMeView struct {
	ID          int                     `json:"id"`
	IsAdmin     bool                    `json:"is_admin"`
	Tags        []userTagPermissionView `json:"tags"`
	Permissions []string                `json:"permissions"`
}

func TestPermissionUserTagsAndLastAdminProtection(t *testing.T) {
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
	var me userTagPermissionMeView
	requestJSON(t, handler, http.MethodGet, "/api/auth/me", nil, adminCookies, &me)
	if !me.IsAdmin || !containsTagPermission(me.Permissions, "*") || len(me.Tags) != 1 || me.Tags[0].ID != -3 || me.Tags[0].SystemKey != "administrator" || !me.Tags[0].PermissionsContains("*") {
		t.Fatalf("admin tag identity = %+v", me)
	}

	var tagList struct {
		Items   []userTagPermissionView `json:"items"`
		Catalog []struct {
			Key string `json:"key"`
		} `json:"permission_catalog"`
	}
	requestJSON(t, handler, http.MethodGet, "/api/access/user-tags", nil, adminCookies, &tagList)
	tagsByID := map[int64]userTagPermissionView{}
	for _, tag := range tagList.Items {
		tagsByID[tag.ID] = tag
	}
	for _, id := range []int64{-1, -2, -3, -4} {
		if _, ok := tagsByID[id]; !ok {
			t.Fatalf("missing built-in user tag %d in %+v", id, tagList.Items)
		}
	}
	if !tagsByID[-3].IsSystem || !containsTagPermission(tagsByID[-3].Permissions, "*") || tagsByID[-4].SystemKey != "credential_operator" || !containsTagPermission(tagsByID[-4].Permissions, "credentials.manage") {
		t.Fatalf("built-in permission tags = %+v / %+v", tagsByID[-3], tagsByID[-4])
	}
	if len(tagList.Catalog) == 0 {
		t.Fatal("user tag permission catalog is empty")
	}
	for _, removed := range []string{"rbac.manage", "access.manage", "users.manage"} {
		for _, permission := range tagList.Catalog {
			if permission.Key == removed {
				t.Fatalf("permission catalog still exposes %s", removed)
			}
		}
	}
	hasUserTagManager := false
	for _, permission := range tagList.Catalog {
		if permission.Key == "access.user_tags.manage" {
			hasUserTagManager = true
			break
		}
	}
	if !hasUserTagManager {
		t.Fatal("permission catalog is missing access.user_tags.manage")
	}

	var operatorUser struct {
		ID      int                     `json:"id"`
		IsAdmin bool                    `json:"is_admin"`
		Tags    []userTagPermissionView `json:"tags"`
	}
	requestJSON(t, handler, http.MethodPost, "/api/users", map[string]any{
		"username": "operator", "password": "operator-password", "nickname": "Operator", "tag_ids": []int{-4},
	}, adminCookies, &operatorUser)
	if operatorUser.IsAdmin || len(operatorUser.Tags) != 1 || operatorUser.Tags[0].ID != -4 {
		t.Fatalf("credential operator user = %+v", operatorUser)
	}
	operatorCookies := requestJSON(t, handler, http.MethodPost, "/api/auth/login", map[string]any{
		"username": "operator", "password": "operator-password",
	}, nil, nil)
	requestJSON(t, handler, http.MethodGet, "/api/auth/me", nil, operatorCookies, &me)
	if me.IsAdmin || len(me.Tags) != 1 || me.Tags[0].ID != -4 || !containsTagPermission(me.Permissions, "credentials.manage") || !containsTagPermission(me.Permissions, "insights.usage.read") {
		t.Fatalf("credential operator identity = %+v", me)
	}

	requestJSONExpectStatus(t, handler, http.MethodPut, "/api/users/1", map[string]any{
		"username": "admin", "nickname": "Admin", "tag_ids": []int{},
	}, adminCookies, http.StatusConflict)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/users/1/disable", nil, adminCookies, http.StatusConflict)

	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/users", map[string]any{
		"username": "blocked", "password": "blocked-password", "nickname": "Blocked",
	}, operatorCookies, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/access/user-tags", nil, operatorCookies, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/settings", nil, operatorCookies, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/upstreams", nil, operatorCookies, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/model-prices", nil, operatorCookies, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/usage/billing/reprice?scope=admin&start=2026-12-18&end=2026-12-19", nil, operatorCookies, http.StatusForbidden)

	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/codex-keeper/status", nil, operatorCookies, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/codex-keeper/logs/clear", nil, operatorCookies, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/usage/billing?scope=admin", nil, operatorCookies, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/usage/records?scope=admin&page=1&page_size=10", nil, operatorCookies, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/proxies", nil, operatorCookies, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/proxies", map[string]any{
		"name": "ops-proxy", "url": "http://127.0.0.1:18080",
	}, operatorCookies, http.StatusNoContent)
	requestJSONExpectStatus(t, handler, http.MethodPut, "/api/proxies/1", map[string]any{
		"name": "renamed", "url": "http://127.0.0.1:18080",
	}, operatorCookies, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/access/resource-tags", nil, operatorCookies, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/access/resources", nil, operatorCookies, http.StatusForbidden)

	requestJSON(t, handler, http.MethodPost, "/api/users", map[string]any{
		"username": "member", "password": "member-password", "nickname": "Member",
	}, adminCookies, nil)
	memberCookies := requestJSON(t, handler, http.MethodPost, "/api/auth/login", map[string]any{
		"username": "member", "password": "member-password",
	}, nil, nil)
	requestJSON(t, handler, http.MethodGet, "/api/auth/me", nil, memberCookies, &me)
	if me.IsAdmin || len(me.Tags) != 0 || len(me.Permissions) != 0 {
		t.Fatalf("ordinary member tag identity = %+v", me)
	}
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/users", nil, memberCookies, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/usage/billing?scope=admin", nil, memberCookies, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/codex-keeper/logs/clear", nil, memberCookies, http.StatusForbidden)
}

func TestCustomUserTagPermissionsAndAssignment(t *testing.T) {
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

	var tag struct {
		Item userTagPermissionView `json:"item"`
	}
	requestJSON(t, handler, http.MethodPost, "/api/access/user-tags", map[string]any{
		"name": "审计员", "description": "只读洞察", "user_ids": []int{},
		"permissions": []string{"insights.usage.read", "insights.records.read"},
	}, adminCookies, &tag)
	if tag.Item.ID <= 0 || tag.Item.IsSystem || !containsTagPermission(tag.Item.Permissions, "insights.usage.read") || !containsTagPermission(tag.Item.Permissions, "insights.records.read") {
		t.Fatalf("created user tag = %+v", tag.Item)
	}

	var auditorUser struct {
		ID int `json:"id"`
	}
	requestJSON(t, handler, http.MethodPost, "/api/users", map[string]any{
		"username": "auditor", "password": "auditor-password", "nickname": "Auditor", "tag_ids": []int{int(tag.Item.ID)},
	}, adminCookies, &auditorUser)
	auditorCookies := requestJSON(t, handler, http.MethodPost, "/api/auth/login", map[string]any{
		"username": "auditor", "password": "auditor-password",
	}, nil, nil)
	var me userTagPermissionMeView
	requestJSON(t, handler, http.MethodGet, "/api/auth/me", nil, auditorCookies, &me)
	if me.IsAdmin || len(me.Tags) != 1 || me.Tags[0].ID != tag.Item.ID || !containsTagPermission(me.Permissions, "insights.usage.read") || !containsTagPermission(me.Permissions, "insights.records.read") {
		t.Fatalf("auditor identity = %+v", me)
	}

	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/access/user-tags", map[string]any{
		"name": "wildcard", "description": "", "user_ids": []int{}, "permissions": []string{"*"},
	}, adminCookies, http.StatusUnprocessableEntity)
	requestJSONExpectStatus(t, handler, http.MethodPut, "/api/access/user-tags/-3", map[string]any{
		"name": "changed", "description": "", "user_ids": []int{}, "permissions": []string{"*"},
	}, adminCookies, http.StatusUnprocessableEntity)
	requestJSONExpectStatus(t, handler, http.MethodDelete, "/api/access/user-tags/-3", nil, adminCookies, http.StatusUnprocessableEntity)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/users", map[string]any{
		"username": "dynamic-tag-user", "password": "dynamic-tag-password", "nickname": "Dynamic", "tag_ids": []int{-1},
	}, adminCookies, http.StatusUnprocessableEntity)

	requestJSON(t, handler, http.MethodPut, "/api/access/user-tags/"+strconv.FormatInt(tag.Item.ID, 10), map[string]any{
		"name": "审计员", "description": "更新权限", "user_ids": []int{auditorUser.ID},
		"permissions": []string{"insights.usage.read"},
	}, adminCookies, &tag)
	if containsTagPermission(tag.Item.Permissions, "insights.records.read") {
		t.Fatalf("updated user tag permissions = %+v", tag.Item.Permissions)
	}
	requestJSON(t, handler, http.MethodGet, "/api/auth/me", nil, auditorCookies, &me)
	if !containsTagPermission(me.Permissions, "insights.usage.read") || containsTagPermission(me.Permissions, "insights.records.read") {
		t.Fatalf("auditor permissions after tag update = %+v", me.Permissions)
	}

	requestJSON(t, handler, http.MethodDelete, "/api/access/user-tags/"+strconv.FormatInt(tag.Item.ID, 10), nil, adminCookies, nil)
	requestJSON(t, handler, http.MethodGet, "/api/auth/me", nil, auditorCookies, &me)
	if len(me.Tags) != 0 || len(me.Permissions) != 0 {
		t.Fatalf("auditor permissions after tag deletion = %+v", me)
	}

	var managerTag struct {
		Item userTagPermissionView `json:"item"`
	}
	requestJSON(t, handler, http.MethodPost, "/api/access/user-tags", map[string]any{
		"name": "标签管理员", "description": "", "user_ids": []int{},
		"permissions": []string{"access.user_tags.manage", "access.users.manage"},
	}, adminCookies, &managerTag)
	requestJSON(t, handler, http.MethodPost, "/api/users", map[string]any{
		"username": "tagadmin", "password": "tagadmin-password", "nickname": "Tag Admin", "tag_ids": []int{int(managerTag.Item.ID)},
	}, adminCookies, nil)
	tagAdminCookies := requestJSON(t, handler, http.MethodPost, "/api/auth/login", map[string]any{
		"username": "tagadmin", "password": "tagadmin-password",
	}, nil, nil)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/access/user-tags", map[string]any{
		"name": "越权权限", "description": "", "user_ids": []int{}, "permissions": []string{"models.manage"},
	}, tagAdminCookies, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodPut, "/api/access/users/"+strconv.Itoa(auditorUser.ID), map[string]any{
		"tag_ids": []int{-3},
	}, tagAdminCookies, http.StatusForbidden)

	var quotaTag struct {
		Item userTagPermissionView `json:"item"`
	}
	requestJSON(t, handler, http.MethodPost, "/api/access/user-tags", map[string]any{
		"name": "配额管理员", "description": "", "user_ids": []int{},
		"permissions": []string{"access.quotas.manage"},
	}, adminCookies, &quotaTag)
	requestJSON(t, handler, http.MethodPost, "/api/users", map[string]any{
		"username": "quotaop", "password": "quotaop-password", "nickname": "Quota Ops", "tag_ids": []int{int(quotaTag.Item.ID)},
	}, adminCookies, nil)
	quotaCookies := requestJSON(t, handler, http.MethodPost, "/api/auth/login", map[string]any{
		"username": "quotaop", "password": "quotaop-password",
	}, nil, nil)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/users", nil, quotaCookies, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/users/observed-api-keys", nil, quotaCookies, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodPut, "/api/users/"+strconv.Itoa(auditorUser.ID)+"/quota", map[string]any{
		"daily_quota_usd": 10, "weekly_quota_usd": 20,
	}, quotaCookies, http.StatusOK)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/users", map[string]any{
		"username": "quota-cannot-create", "password": "password-long", "nickname": "Blocked",
	}, quotaCookies, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodPut, "/api/users/"+strconv.Itoa(auditorUser.ID), map[string]any{
		"username": "auditor", "nickname": "Blocked rename",
	}, quotaCookies, http.StatusForbidden)
}

func (tag userTagPermissionView) PermissionsContains(permission string) bool {
	return containsTagPermission(tag.Permissions, permission)
}

func containsTagPermission(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
