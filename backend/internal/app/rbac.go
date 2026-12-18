package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"cpa-helper/backend/internal/platform/database"
)

const (
	permissionWildcard               = "*"
	permissionInsightsUsageRead      = "insights.usage.read"
	permissionInsightsBillingRead    = "insights.billing.read"
	permissionInsightsBillingReprice = "insights.billing.reprice"
	permissionInsightsRecordsRead    = "insights.records.read"
	permissionCredentialsManage      = "credentials.manage"
	permissionProxiesUse             = "proxies.use"
	permissionResourceTagsAssign     = "resource_tags.assign"
	permissionUsersManage            = "users.manage"
	permissionRBACManage             = "rbac.manage"
	permissionAccessManage           = "access.manage"
	permissionModelsManage           = "models.manage"
	permissionUpstreamsManage        = "upstreams.manage"
	permissionProxiesManage          = "proxies.manage"
	permissionCPAMCAccess            = "cpamc.access"
	permissionSettingsManage         = "settings.manage"

	roleKeyAdministrator      = "administrator"
	roleKeyCredentialOperator = "credential_operator"
	roleKeyMember             = "member"
)

type PermissionDefinition struct {
	Key           string `json:"key"`
	Group         string `json:"group"`
	Label         string `json:"label"`
	LabelEN       string `json:"label_en"`
	Description   string `json:"description"`
	DescriptionEN string `json:"description_en"`
}

type RoleSummary struct {
	ID       int64  `json:"id"`
	Key      string `json:"key"`
	Name     string `json:"name"`
	IsSystem bool   `json:"is_system"`
}

type RoleResponse struct {
	ID          int64    `json:"id"`
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	IsSystem    bool     `json:"is_system"`
	Permissions []string `json:"permissions"`
	UserCount   int      `json:"user_count"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

type rolePayload struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

func rbacPermissionDefinitions() []PermissionDefinition {
	return []PermissionDefinition{
		{Key: permissionInsightsUsageRead, Group: "insights", Label: "查看用量分析", LabelEN: "View usage analytics", Description: "查看全站用量汇总、趋势、排行、分布、可观测性和筛选选项", DescriptionEN: "View site-wide usage summaries, trends, rankings, distributions, observability, and filter options"},
		{Key: permissionInsightsBillingRead, Group: "insights", Label: "查看费用核算", LabelEN: "View cost accounting", Description: "查看与导出全站费用核算数据", DescriptionEN: "View and export site-wide cost accounting data"},
		{Key: permissionInsightsRecordsRead, Group: "insights", Label: "查看请求明细", LabelEN: "View request records", Description: "查看全站请求明细和单条请求详情", DescriptionEN: "View site-wide request records and individual request details"},
		{Key: permissionInsightsBillingReprice, Group: "insights", Label: "历史费用重算", LabelEN: "Reprice historical usage", Description: "预览并确认历史用量费用重算", DescriptionEN: "Preview and confirm historical usage repricing"},
		{Key: permissionCredentialsManage, Group: "credentials", Label: "管理凭证", LabelEN: "Manage credentials", Description: "上传、授权、巡检、启禁、删除凭证及管理认证文件", DescriptionEN: "Upload, authorize, inspect, enable, disable, delete credentials, and manage auth files"},
		{Key: permissionProxiesUse, Group: "credentials", Label: "在资源表单中使用代理", LabelEN: "Use proxies in resource forms", Description: "在凭证或上游表单中选择、创建和测试代理，不包含代理管理页的修改和删除", DescriptionEN: "Select, create, and test proxies from credential or upstream forms without managing existing proxies"},
		{Key: permissionResourceTagsAssign, Group: "credentials", Label: "分配资源标签", LabelEN: "Assign resource tags", Description: "在凭证和上游页面调整认证文件或上游与现有资源标签的关联", DescriptionEN: "Adjust auth-file or upstream membership in existing resource tags from credential and upstream pages"},
		{Key: permissionAccessManage, Group: "access", Label: "管理标签与授权策略", LabelEN: "Manage tags and policies", Description: "维护用户标签、资源标签、授权策略及同步", DescriptionEN: "Manage user tags, resource tags, authorization policies, and synchronization"},
		{Key: permissionUsersManage, Group: "access", Label: "管理用户与配额", LabelEN: "Manage users and quotas", Description: "创建、编辑、启禁用户，维护用户配额、额度卡和已绑定密钥", DescriptionEN: "Create, edit, enable, disable users, and manage quotas, quota cards, and bound API keys"},
		{Key: permissionRBACManage, Group: "access", Label: "管理角色与授权", LabelEN: "Manage roles and assignments", Description: "维护平台角色、权限集合，并为用户分配角色", DescriptionEN: "Manage platform roles, permission sets, and user role assignments"},
		{Key: permissionModelsManage, Group: "resources", Label: "管理模型与价格", LabelEN: "Manage models and pricing", Description: "维护模型价格、倍率、节假日日历及模型同步", DescriptionEN: "Manage model prices, multipliers, holiday calendars, and model synchronization"},
		{Key: permissionUpstreamsManage, Group: "resources", Label: "管理上游", LabelEN: "Manage upstreams", Description: "查看、创建、编辑、启禁和删除上游配置", DescriptionEN: "View, create, edit, enable, disable, and delete upstream configurations"},
		{Key: permissionProxiesManage, Group: "resources", Label: "管理代理服务器", LabelEN: "Manage proxy servers", Description: "维护代理管理页中的代理名称、地址和全局代理设置", DescriptionEN: "Manage proxy names, addresses, and the global proxy setting"},
		{Key: permissionCPAMCAccess, Group: "resources", Label: "访问 CPAMC", LabelEN: "Access CPAMC", Description: "打开 CPAMC 管理界面", DescriptionEN: "Open the CPAMC management interface"},
		{Key: permissionSettingsManage, Group: "system", Label: "管理系统设置", LabelEN: "Manage system settings", Description: "维护系统设置、CPA 配置、流控、教程与采集状态", DescriptionEN: "Manage system settings, CPA configuration, flow control, tutorials, and collector status"},
	}
}

func findPermissionDefinition(key string) (PermissionDefinition, bool) {
	for _, definition := range rbacPermissionDefinitions() {
		if definition.Key == key {
			return definition, true
		}
	}
	return PermissionDefinition{}, false
}

func (u *AuthUser) HasPermission(permission string) bool {
	if u == nil {
		return false
	}
	if permission == "" {
		return true
	}
	if u.IsAdmin {
		return true
	}
	for _, granted := range u.Permissions {
		if granted == permissionWildcard || granted == permission {
			return true
		}
	}
	return false
}

func (u *AuthUser) CanGrantPermissions(permissions []string) bool {
	if u == nil {
		return false
	}
	if u.HasPermission(permissionWildcard) {
		return true
	}
	for _, permission := range permissions {
		if permission == permissionWildcard || !u.HasPermission(permission) {
			return false
		}
	}
	return true
}

func (a *App) permissionUser(ctx context.Context, r *http.Request, permission string) (*AuthUser, error) {
	user, err := a.readyUser(ctx, r)
	if err != nil {
		return nil, err
	}
	if !user.HasPermission(permission) {
		return nil, forbiddenError(permissionRequiredMessage(permission))
	}
	return user, nil
}

func permissionRequiredMessage(permission string) string {
	if definition, ok := findPermissionDefinition(permission); ok {
		return "需要权限：" + definition.Label
	}
	return "缺少所需权限"
}

func (a *App) populateAuthUserRBAC(ctx context.Context, user *AuthUser) error {
	if user == nil {
		return nil
	}
	user.Roles = []RoleSummary{}
	user.Permissions = []string{}
	rows, err := a.db.QueryContext(ctx, `
		SELECT r.id, COALESCE(r.role_key, ''), r.name, r.is_system, COALESCE(rp.permission_key, '')
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id
		LEFT JOIN role_permissions rp ON rp.role_id = r.id
		WHERE ur.user_id = ?
		ORDER BY r.id, rp.permission_key
	`, user.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	seenRoles := map[int64]bool{}
	permissionSet := map[string]bool{}
	hasWildcard := false
	for rows.Next() {
		var role RoleSummary
		var isSystem int
		var permission sql.NullString
		if err := rows.Scan(&role.ID, &role.Key, &role.Name, &isSystem, &permission); err != nil {
			return err
		}
		role.IsSystem = isSystem != 0
		if !seenRoles[role.ID] {
			seenRoles[role.ID] = true
			user.Roles = append(user.Roles, role)
		}
		if permission.Valid && strings.TrimSpace(permission.String) != "" {
			key := strings.TrimSpace(permission.String)
			permissionSet[key] = true
			if key == permissionWildcard || (role.Key == roleKeyAdministrator && key != "") {
				hasWildcard = true
			}
		}
		if role.Key == roleKeyAdministrator {
			hasWildcard = true
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if user.IsAdmin {
		permissionSet[permissionWildcard] = true
		hasWildcard = true
	}
	if hasWildcard {
		user.IsAdmin = true
	}
	for permission := range permissionSet {
		user.Permissions = append(user.Permissions, permission)
	}
	sort.Strings(user.Permissions)
	return nil
}

func (a *App) rolesByUserIDs(ctx context.Context, userIDs []int) (map[int][]RoleSummary, error) {
	result := make(map[int][]RoleSummary, len(userIDs))
	if len(userIDs) == 0 {
		return result, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(userIDs)), ",")
	args := make([]any, 0, len(userIDs))
	for _, id := range userIDs {
		args = append(args, id)
	}
	rows, err := a.db.QueryContext(ctx, `
		SELECT ur.user_id, r.id, COALESCE(r.role_key, ''), r.name, r.is_system
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id IN (`+placeholders+`)
		ORDER BY ur.user_id, r.id
	`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var userID int
		var role RoleSummary
		var isSystem int
		if err := rows.Scan(&userID, &role.ID, &role.Key, &role.Name, &isSystem); err != nil {
			return nil, err
		}
		role.IsSystem = isSystem != 0
		result[userID] = append(result[userID], role)
	}
	return result, rows.Err()
}

func (a *App) userRoleIDs(ctx context.Context, userID int) ([]int64, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT role_id FROM user_roles WHERE user_id = ? ORDER BY role_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

type rbacExecer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (a *App) assignRoleByKey(ctx context.Context, exec rbacExecer, userID int, roleKey string) error {
	_, err := exec.ExecContext(ctx, `
		INSERT INTO user_roles(user_id, role_id)
		SELECT ?, id FROM roles WHERE role_key = ?
		ON CONFLICT DO NOTHING
	`, userID, roleKey)
	return err
}

func (a *App) replaceUserRoles(ctx context.Context, tx *database.Tx, actor *AuthUser, userID int, roleIDs []int64) (bool, error) {
	normalized := make([]int64, 0, len(roleIDs))
	seen := map[int64]bool{}
	for _, id := range roleIDs {
		if id < 1 {
			return false, validationError("角色编号无效")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		normalized = append(normalized, id)
	}
	sort.Slice(normalized, func(i, j int) bool { return normalized[i] < normalized[j] })
	isAdmin := false
	for _, roleID := range normalized {
		var roleKey string
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(role_key, '') FROM roles WHERE id = ?`, roleID).Scan(&roleKey); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return false, validationError("角色不存在")
			}
			return false, err
		}
		permissions, err := rolePermissions(ctx, tx, roleID)
		if err != nil {
			return false, err
		}
		if roleKey == roleKeyAdministrator {
			isAdmin = true
		}
		for _, permission := range permissions {
			if permission == permissionWildcard {
				isAdmin = true
			}
		}
		if actor != nil && !actor.CanGrantPermissions(permissions) {
			return false, forbiddenError("不能分配超出当前账号权限范围的角色")
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_roles WHERE user_id = ?`, userID); err != nil {
		return false, err
	}
	for _, roleID := range normalized {
		if _, err := tx.ExecContext(ctx, `INSERT INTO user_roles(user_id, role_id) VALUES (?, ?)`, userID, roleID); err != nil {
			return false, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE users SET is_admin = ?, updated_at = ? WHERE id = ?`, isAdmin, dbTime(time.Now()), userID); err != nil {
		return false, err
	}
	return isAdmin, nil
}

func rolePermissions(ctx context.Context, queryer rbacExecer, roleID int64) ([]string, error) {
	rows, err := queryer.QueryContext(ctx, `SELECT permission_key FROM role_permissions WHERE role_id = ? ORDER BY permission_key`, roleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	permissions := []string{}
	for rows.Next() {
		var permission string
		if err := rows.Scan(&permission); err != nil {
			return nil, err
		}
		permissions = append(permissions, permission)
	}
	return permissions, rows.Err()
}

func normalizeRolePermissions(values []string) ([]string, error) {
	seen := map[string]bool{}
	permissions := []string{}
	for _, value := range values {
		key := strings.TrimSpace(value)
		if key == "" || seen[key] {
			continue
		}
		if key == permissionWildcard {
			return nil, validationError("自定义角色不能包含通配符权限")
		}
		if _, ok := findPermissionDefinition(key); !ok {
			return nil, validationError(fmt.Sprintf("未知权限：%s", key))
		}
		seen[key] = true
		permissions = append(permissions, key)
	}
	sort.Strings(permissions)
	return permissions, nil
}

func rbacAPITime(raw string) string {
	if parsed, ok := parseDBTime(raw); ok {
		return apiDateTime(parsed)
	}
	return raw
}

func (a *App) listRoles(ctx context.Context) ([]RoleResponse, error) {
	rows, err := a.db.QueryContext(ctx, `
		SELECT r.id, COALESCE(r.role_key, ''), r.name, r.description, r.is_system,
			CAST(r.created_at AS TEXT), CAST(r.updated_at AS TEXT),
			(SELECT COUNT(*) FROM user_roles ur WHERE ur.role_id = r.id)
		FROM roles r
		ORDER BY CASE WHEN r.role_key = 'administrator' THEN 0
			WHEN r.role_key = 'credential_operator' THEN 1
			WHEN r.role_key = 'member' THEN 2 ELSE 3 END, lower(r.name), r.id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []RoleResponse{}
	for rows.Next() {
		var item RoleResponse
		var isSystem int
		var createdAt, updatedAt string
		if err := rows.Scan(&item.ID, &item.Key, &item.Name, &item.Description, &isSystem, &createdAt, &updatedAt, &item.UserCount); err != nil {
			return nil, err
		}
		item.IsSystem = isSystem != 0
		item.CreatedAt = rbacAPITime(createdAt)
		item.UpdatedAt = rbacAPITime(updatedAt)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for index := range items {
		permissions, err := rolePermissions(ctx, a.db, items[index].ID)
		if err != nil {
			return nil, err
		}
		items[index].Permissions = permissions
	}
	return items, nil
}

func (a *App) getRoleResponse(ctx context.Context, id int64) (RoleResponse, error) {
	var item RoleResponse
	var isSystem int
	var createdAt, updatedAt string
	err := a.db.QueryRowContext(ctx, `
		SELECT r.id, COALESCE(r.role_key, ''), r.name, r.description, r.is_system,
			CAST(r.created_at AS TEXT), CAST(r.updated_at AS TEXT),
			(SELECT COUNT(*) FROM user_roles ur WHERE ur.role_id = r.id)
		FROM roles r WHERE r.id = ?
	`, id).Scan(&item.ID, &item.Key, &item.Name, &item.Description, &isSystem, &createdAt, &updatedAt, &item.UserCount)
	if errors.Is(err, sql.ErrNoRows) {
		return RoleResponse{}, notFoundError("角色不存在")
	}
	if err != nil {
		return RoleResponse{}, err
	}
	item.IsSystem = isSystem != 0
	item.CreatedAt = rbacAPITime(createdAt)
	item.UpdatedAt = rbacAPITime(updatedAt)
	permissions, err := rolePermissions(ctx, a.db, item.ID)
	if err != nil {
		return RoleResponse{}, err
	}
	item.Permissions = permissions
	return item, nil
}

func validateRoleText(name, description string) (string, string, error) {
	name = strings.TrimSpace(name)
	description = strings.TrimSpace(description)
	if name == "" {
		return "", "", validationError("角色名称不能为空")
	}
	if utf8.RuneCountInString(name) > 80 {
		return "", "", validationError("角色名称不能超过 80 个字符")
	}
	if utf8.RuneCountInString(description) > 300 {
		return "", "", validationError("角色描述不能超过 300 个字符")
	}
	return name, description, nil
}

func (a *App) createRole(ctx context.Context, actor *AuthUser, payload rolePayload) (RoleResponse, error) {
	name, description, err := validateRoleText(payload.Name, payload.Description)
	if err != nil {
		return RoleResponse{}, err
	}
	permissions, err := normalizeRolePermissions(payload.Permissions)
	if err != nil {
		return RoleResponse{}, err
	}
	if !actor.CanGrantPermissions(permissions) {
		return RoleResponse{}, forbiddenError("不能授予超出当前账号权限范围的权限")
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return RoleResponse{}, err
	}
	defer tx.Rollback()
	now := dbTime(time.Now())
	result, err := tx.InsertContext(ctx, `INSERT INTO roles(role_key, name, description, is_system, created_at, updated_at) VALUES (NULL, ?, ?, 0, ?, ?)`, name, description, now, now)
	if err != nil {
		if isUniqueConstraintError(err) {
			return RoleResponse{}, conflictError("角色名称已存在")
		}
		return RoleResponse{}, err
	}
	id, _ := result.LastInsertId()
	for _, permission := range permissions {
		if _, err := tx.ExecContext(ctx, `INSERT INTO role_permissions(role_id, permission_key) VALUES (?, ?)`, id, permission); err != nil {
			return RoleResponse{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return RoleResponse{}, err
	}
	return a.getRoleResponse(ctx, id)
}

func (a *App) updateRole(ctx context.Context, actor *AuthUser, id int64, payload rolePayload) (RoleResponse, error) {
	var currentKey, currentName string
	var isSystem int
	err := a.db.QueryRowContext(ctx, `SELECT COALESCE(role_key, ''), name, is_system FROM roles WHERE id = ?`, id).Scan(&currentKey, &currentName, &isSystem)
	if errors.Is(err, sql.ErrNoRows) {
		return RoleResponse{}, notFoundError("角色不存在")
	}
	if err != nil {
		return RoleResponse{}, err
	}
	if currentKey == roleKeyAdministrator {
		return RoleResponse{}, validationError("内置管理员角色不可编辑")
	}
	name, description, err := validateRoleText(payload.Name, payload.Description)
	if err != nil {
		return RoleResponse{}, err
	}
	if isSystem != 0 && !strings.EqualFold(name, currentName) {
		return RoleResponse{}, validationError("内置角色不可重命名")
	}
	permissions, err := normalizeRolePermissions(payload.Permissions)
	if err != nil {
		return RoleResponse{}, err
	}
	if !actor.CanGrantPermissions(permissions) {
		return RoleResponse{}, forbiddenError("不能授予超出当前账号权限范围的权限")
	}
	existingPermissions, err := rolePermissions(ctx, a.db, id)
	if err != nil {
		return RoleResponse{}, err
	}
	if !actor.CanGrantPermissions(existingPermissions) {
		return RoleResponse{}, forbiddenError("不能修改超出当前账号权限范围的角色")
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return RoleResponse{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE roles SET name = ?, description = ?, updated_at = ? WHERE id = ?`, name, description, dbTime(time.Now()), id); err != nil {
		if isUniqueConstraintError(err) {
			return RoleResponse{}, conflictError("角色名称已存在")
		}
		return RoleResponse{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM role_permissions WHERE role_id = ?`, id); err != nil {
		return RoleResponse{}, err
	}
	for _, permission := range permissions {
		if _, err := tx.ExecContext(ctx, `INSERT INTO role_permissions(role_id, permission_key) VALUES (?, ?)`, id, permission); err != nil {
			return RoleResponse{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return RoleResponse{}, err
	}
	return a.getRoleResponse(ctx, id)
}

func (a *App) deleteRole(ctx context.Context, actor *AuthUser, id int64) error {
	var roleKey string
	var isSystem int
	err := a.db.QueryRowContext(ctx, `SELECT COALESCE(role_key, ''), is_system FROM roles WHERE id = ?`, id).Scan(&roleKey, &isSystem)
	if errors.Is(err, sql.ErrNoRows) {
		return notFoundError("角色不存在")
	}
	if err != nil {
		return err
	}
	if isSystem != 0 || roleKey != "" {
		return validationError("内置角色不可删除")
	}
	existingPermissions, err := rolePermissions(ctx, a.db, id)
	if err != nil {
		return err
	}
	if !actor.CanGrantPermissions(existingPermissions) {
		return forbiddenError("不能删除超出当前账号权限范围的角色")
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM roles WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *App) handleRBACPermissions(w http.ResponseWriter, r *http.Request) error {
	if err := requireMethod(r, http.MethodGet); err != nil {
		return err
	}
	if _, err := a.permissionUser(r.Context(), r, permissionRBACManage); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": rbacPermissionDefinitions()})
	return nil
}

func (a *App) handleRBACRoles(w http.ResponseWriter, r *http.Request) error {
	actor, err := a.permissionUser(r.Context(), r, permissionRBACManage)
	if err != nil {
		return err
	}
	switch r.Method {
	case http.MethodGet:
		items, err := a.listRoles(r.Context())
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "permissions": rbacPermissionDefinitions()})
		return nil
	case http.MethodPost:
		var payload rolePayload
		if err := decodeJSON(r, &payload); err != nil {
			return err
		}
		item, err := a.createRole(r.Context(), actor, payload)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusCreated, item)
		return nil
	default:
		return methodNotAllowed()
	}
}

func (a *App) handleRBACRoleByPath(w http.ResponseWriter, r *http.Request) error {
	actor, err := a.permissionUser(r.Context(), r, permissionRBACManage)
	if err != nil {
		return err
	}
	parts := splitPath(r.URL.Path, "/api/rbac/roles/")
	if len(parts) != 1 {
		return notFoundError("Not Found")
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id < 1 {
		return validationError("角色编号无效")
	}
	switch r.Method {
	case http.MethodPut:
		var payload rolePayload
		if err := decodeJSON(r, &payload); err != nil {
			return err
		}
		item, err := a.updateRole(r.Context(), actor, id, payload)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, item)
		return nil
	case http.MethodDelete:
		if err := a.deleteRole(r.Context(), actor, id); err != nil {
			return err
		}
		writeNoContent(w)
		return nil
	default:
		return methodNotAllowed()
	}
}

func (a *App) activeAdministratorCount(ctx context.Context) (int, error) {
	return a.activeAdministratorCountWith(ctx, a.db)
}

func (a *App) activeAdministratorCountWith(ctx context.Context, queryer rbacExecer) (int, error) {
	var count int
	err := queryer.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM users u
		WHERE u.disabled_at IS NULL AND (
			u.is_admin = 1 OR EXISTS (
				SELECT 1 FROM user_roles ur
				JOIN roles r ON r.id = ur.role_id
				LEFT JOIN role_permissions rp ON rp.role_id = r.id
				WHERE ur.user_id = u.id AND (r.role_key = 'administrator' OR rp.permission_key = '*')
			)
		)
	`).Scan(&count)
	return count, err
}

func (a *App) userIsAdministrator(ctx context.Context, userID int) (bool, error) {
	var isAdmin int
	err := a.db.QueryRowContext(ctx, `
		SELECT CASE WHEN u.is_admin = 1 OR EXISTS (
			SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id
			WHERE ur.user_id = u.id AND r.role_key = 'administrator'
		) THEN 1 ELSE 0 END
		FROM users u WHERE u.id = ?
	`, userID).Scan(&isAdmin)
	return isAdmin != 0, err
}
