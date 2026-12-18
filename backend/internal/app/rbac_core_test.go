package app_test

import (
	"net/http"
	"strconv"
	"testing"

	backendApp "cpa-helper/backend/internal/app"
)

type rbacRoleView struct {
	ID          int64    `json:"id"`
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	IsSystem    bool     `json:"is_system"`
	Permissions []string `json:"permissions"`
	UserCount   int      `json:"user_count"`
}

type rbacMeView struct {
	ID          int            `json:"id"`
	IsAdmin     bool           `json:"is_admin"`
	Roles       []rbacRoleView `json:"roles"`
	Permissions []string       `json:"permissions"`
}

func TestRBACBuiltInRolesAssignmentAndAdminProtection(t *testing.T) {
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
	var me rbacMeView
	requestJSON(t, handler, http.MethodGet, "/api/auth/me", nil, adminCookies, &me)
	if !me.IsAdmin || !containsString(me.Permissions, "*") || len(me.Roles) != 1 || me.Roles[0].Key != "administrator" {
		t.Fatalf("admin RBAC identity = %+v", me)
	}

	var roleList struct {
		Items       []rbacRoleView `json:"items"`
		Permissions []struct {
			Key string `json:"key"`
		} `json:"permissions"`
	}
	requestJSON(t, handler, http.MethodGet, "/api/rbac/roles", nil, adminCookies, &roleList)
	roleIDs := map[string]int64{}
	for _, role := range roleList.Items {
		roleIDs[role.Key] = role.ID
	}
	for _, key := range []string{"administrator", "credential_operator", "member"} {
		if roleIDs[key] == 0 {
			t.Fatalf("missing built-in role %s in %+v", key, roleList.Items)
		}
	}
	if len(roleList.Permissions) == 0 {
		t.Fatal("RBAC permission catalog is empty")
	}

	var operatorUser struct {
		ID      int            `json:"id"`
		IsAdmin bool           `json:"is_admin"`
		Roles   []rbacRoleView `json:"roles"`
	}
	requestJSON(t, handler, http.MethodPost, "/api/users", map[string]any{
		"username": "operator", "password": "operator-password", "nickname": "Operator",
		"role_ids": []int64{roleIDs["credential_operator"]},
	}, adminCookies, &operatorUser)
	if operatorUser.IsAdmin || len(operatorUser.Roles) != 1 || operatorUser.Roles[0].Key != "credential_operator" {
		t.Fatalf("credential operator user = %+v", operatorUser)
	}
	operatorCookies := requestJSON(t, handler, http.MethodPost, "/api/auth/login", map[string]any{
		"username": "operator", "password": "operator-password",
	}, nil, nil)
	requestJSON(t, handler, http.MethodGet, "/api/auth/me", nil, operatorCookies, &me)
	if me.IsAdmin || !containsString(me.Permissions, "credentials.manage") || !containsString(me.Permissions, "insights.usage.read") {
		t.Fatalf("credential operator permissions = %+v", me)
	}

	requestJSONExpectStatus(t, handler, http.MethodPut, "/api/users/1", map[string]any{
		"username": "admin", "nickname": "Admin", "role_ids": []int64{roleIDs["member"]},
	}, adminCookies, http.StatusConflict)
	requestJSONExpectStatus(t, handler, http.MethodPut, "/api/rbac/roles/"+itoa(roleIDs["administrator"]), map[string]any{
		"name": "Changed", "description": "", "permissions": []string{},
	}, adminCookies, http.StatusUnprocessableEntity)
	requestJSONExpectStatus(t, handler, http.MethodDelete, "/api/rbac/roles/"+itoa(roleIDs["member"]), nil, adminCookies, http.StatusUnprocessableEntity)
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/rbac/roles", map[string]any{
		"name": "Forbidden", "description": "", "permissions": []string{},
	}, operatorCookies, http.StatusForbidden)
}

func TestRBACCustomRoleLifecycle(t *testing.T) {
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

	var role rbacRoleView
	requestJSON(t, handler, http.MethodPost, "/api/rbac/roles", map[string]any{
		"name": "审计员", "description": "只读洞察", "permissions": []string{"insights.usage.read", "insights.records.read"},
	}, adminCookies, &role)
	if role.ID == 0 || role.IsSystem || len(role.Permissions) != 2 {
		t.Fatalf("created role = %+v", role)
	}
	var user struct {
		ID int `json:"id"`
	}
	requestJSON(t, handler, http.MethodPost, "/api/users", map[string]any{
		"username": "auditor", "password": "auditor-password", "nickname": "Auditor", "role_ids": []int64{role.ID},
	}, adminCookies, &user)
	role.Description = "updated"
	requestJSON(t, handler, http.MethodPut, "/api/rbac/roles/"+itoa(role.ID), map[string]any{
		"name": role.Name, "description": role.Description, "permissions": []string{"insights.usage.read"},
	}, adminCookies, &role)
	if role.Description != "updated" || len(role.Permissions) != 1 || role.UserCount != 1 {
		t.Fatalf("updated role = %+v", role)
	}
	requestJSON(t, handler, http.MethodDelete, "/api/rbac/roles/"+itoa(role.ID), nil, adminCookies, nil)
	var list struct {
		Items []rbacRoleView `json:"items"`
	}
	requestJSON(t, handler, http.MethodGet, "/api/rbac/roles", nil, adminCookies, &list)
	for _, item := range list.Items {
		if item.ID == role.ID {
			t.Fatalf("deleted custom role still present: %+v", item)
		}
	}
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

func itoa(value int64) string {
	return strconv.FormatInt(value, 10)
}
