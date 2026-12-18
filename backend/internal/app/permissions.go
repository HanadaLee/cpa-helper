package app

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

const (
	permissionWildcard                   = "*"
	permissionInsightsUsageRead          = "insights.usage.read"
	permissionInsightsBillingRead        = "insights.billing.read"
	permissionInsightsBillingReprice     = "insights.billing.reprice"
	permissionInsightsRecordsRead        = "insights.records.read"
	permissionCredentialsView            = "credentials.view"
	permissionCredentialsManage          = "credentials.manage"
	permissionCredentialInspectionManage = "credentials.inspection.manage"
	permissionProxiesUse                 = "proxies.use"
	permissionUsersView                  = "access.users.view"
	permissionUsersManage                = "access.users.manage"
	permissionQuotasManage               = "access.quotas.manage"
	permissionUserTagsManage             = "access.user_tags.manage"
	permissionResourceTagsManage         = "access.resource_tags.manage"
	permissionPoliciesManage             = "access.policies.manage"
	permissionModelsView                 = "models.view"
	permissionModelsManage               = "models.manage"
	permissionModelsSyncManage           = "models.sync.manage"
	permissionModelsRepricingManage      = "models.repricing.manage"
	permissionUpstreamsView              = "upstreams.view"
	permissionUpstreamsManage            = "upstreams.manage"
	permissionProxiesView                = "proxies.view"
	permissionProxiesManage              = "proxies.manage"
	permissionSettingsManage             = "settings.manage"
	permissionCPAConfigManage            = "cpa.config.manage"
	permissionFlowControlManage          = "cpa.flow_control.manage"
	permissionTutorialsManage            = "tutorials.manage"
)

type PermissionDefinition struct {
	Key           string `json:"key"`
	Group         string `json:"group"`
	Label         string `json:"label"`
	LabelEN       string `json:"label_en"`
	Description   string `json:"description"`
	DescriptionEN string `json:"description_en"`
}

type UserTagSummary struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	SystemKey   string `json:"system_key"`
	IsSystem    bool   `json:"is_system"`
}

func accessPermissionDefinitions() []PermissionDefinition {
	return []PermissionDefinition{
		{Key: permissionInsightsUsageRead, Group: "insights", Label: "查看用量分析", LabelEN: "View usage analytics", Description: "查看全站用量汇总、趋势、排行、分布、可观测性和筛选选项", DescriptionEN: "View site-wide usage summaries, trends, rankings, distributions, observability, and filter options"},
		{Key: permissionInsightsBillingRead, Group: "insights", Label: "查看费用核算", LabelEN: "View cost accounting", Description: "查看与导出全站费用核算数据", DescriptionEN: "View and export site-wide cost accounting data"},
		{Key: permissionInsightsRecordsRead, Group: "insights", Label: "查看请求明细", LabelEN: "View request records", Description: "查看全站请求明细和单条请求详情", DescriptionEN: "View site-wide request records and individual request details"},
		{Key: permissionInsightsBillingReprice, Group: "insights", Label: "历史费用重算", LabelEN: "Reprice historical usage", Description: "预览并确认历史用量费用重算", DescriptionEN: "Preview and confirm historical usage repricing"},
		{Key: permissionCredentialsView, Group: "credentials", Label: "查看凭证管理", LabelEN: "View credential management", Description: "查看全站凭证、认证文件和相关状态", DescriptionEN: "View site-wide credentials, auth files, and related status"},
		{Key: permissionCredentialsManage, Group: "credentials", Label: "管理凭证", LabelEN: "Manage credentials", Description: "上传、授权、启禁、删除凭证，管理认证文件、优先级和上游重置次数", DescriptionEN: "Upload, authorize, enable, disable, and delete credentials; manage auth files, priority, and upstream reset credits"},
		{Key: permissionCredentialInspectionManage, Group: "credentials", Label: "管理 Codex 巡检", LabelEN: "Manage Codex inspection", Description: "配置巡检调度、执行一轮、启停自动巡检和清理日志", DescriptionEN: "Configure inspection schedules, run rounds, start or stop automatic inspection, and clear logs"},
		{Key: permissionProxiesUse, Group: "credentials", Label: "在资源表单中使用代理", LabelEN: "Use proxies in resource forms", Description: "在凭证或上游表单中选择、创建和测试代理，不包含代理管理页的修改和删除", DescriptionEN: "Select, create, and test proxies from credential or upstream forms without managing existing proxies"},
		{Key: permissionUsersView, Group: "access", Label: "查看用户管理", LabelEN: "View user management", Description: "查看用户列表、标签、今日用量和配额状态", DescriptionEN: "View user lists, tags, today's usage, and quota status"},
		{Key: permissionUsersManage, Group: "access", Label: "管理用户账号", LabelEN: "Manage user accounts", Description: "创建、编辑、启禁用户并维护密码和已绑定 API Key", DescriptionEN: "Create, edit, enable, disable users, and manage passwords and bound API keys"},
		{Key: permissionQuotasManage, Group: "access", Label: "管理用户配额", LabelEN: "Manage user quotas", Description: "修改日/周配额，发放、吊销额度卡和重置卡，以及重置用户配额", DescriptionEN: "Manage daily/weekly quotas, issue or revoke quota cards and reset cards, and reset user quotas"},
		{Key: permissionUserTagsManage, Group: "access", Label: "管理用户标签", LabelEN: "Manage user tags", Description: "维护用户标签、成员关系与用户标签分配", DescriptionEN: "Manage user tags, membership, and user tag assignments"},
		{Key: permissionResourceTagsManage, Group: "access", Label: "管理资源标签", LabelEN: "Manage resource tags", Description: "维护资源标签名称、描述及凭证/上游成员", DescriptionEN: "Manage resource tag names, descriptions, credential and upstream membership"},
		{Key: permissionPoliciesManage, Group: "access", Label: "管理授权策略", LabelEN: "Manage authorization policies", Description: "维护允许/拒绝授权策略并同步到网关", DescriptionEN: "Manage allow and deny authorization policies and synchronize them to the gateway"},
		{Key: permissionModelsView, Group: "resources", Label: "查看模型管理", LabelEN: "View model management", Description: "查看模型列表、价格档位和同步状态", DescriptionEN: "View models, price tiers, and synchronization status"},
		{Key: permissionModelsManage, Group: "resources", Label: "管理模型与价格", LabelEN: "Manage models and pricing", Description: "新增、编辑、删除模型价格、档位和倍率", DescriptionEN: "Create, edit, and delete model prices, tiers, and multipliers"},
		{Key: permissionModelsSyncManage, Group: "resources", Label: "管理模型同步", LabelEN: "Manage model synchronization", Description: "同步 models.dev、节假日日历和同步代理设置", DescriptionEN: "Synchronize models.dev, holiday calendars, and synchronization proxy settings"},
		{Key: permissionModelsRepricingManage, Group: "resources", Label: "历史倍率覆盖", LabelEN: "Reprice historical multipliers", Description: "预览并确认模型历史倍率覆盖", DescriptionEN: "Preview and confirm historical quota multiplier overrides"},
		{Key: permissionUpstreamsView, Group: "resources", Label: "查看上游管理", LabelEN: "View upstream management", Description: "查看上游配置、路由权重和上游用量", DescriptionEN: "View upstream configurations, routing weights, and upstream usage"},
		{Key: permissionUpstreamsManage, Group: "resources", Label: "管理上游", LabelEN: "Manage upstreams", Description: "创建、编辑、启禁和删除上游配置", DescriptionEN: "Create, edit, enable, disable, and delete upstream configurations"},
		{Key: permissionProxiesView, Group: "resources", Label: "查看代理管理", LabelEN: "View proxy management", Description: "查看代理列表、关联资源和延迟测试结果", DescriptionEN: "View proxy lists, associations, and latency test results"},
		{Key: permissionProxiesManage, Group: "resources", Label: "管理代理服务器", LabelEN: "Manage proxy servers", Description: "新增、修改、删除代理和设置全局代理", DescriptionEN: "Create, edit, and delete proxies and set the global proxy"},
		{Key: permissionSettingsManage, Group: "system", Label: "管理系统设置", LabelEN: "Manage system settings", Description: "维护品牌、采集、认证、新用户默认配额、系统配置并访问 CPAMC", DescriptionEN: "Manage branding, collection, authentication, new-user defaults, and system settings, and access CPAMC"},
		{Key: permissionCPAConfigManage, Group: "system", Label: "管理 CPA 配置", LabelEN: "Manage CPA configuration", Description: "编辑并保存 CLIProxyAPI / CPA 配置", DescriptionEN: "Edit and save CLIProxyAPI / CPA configuration"},
		{Key: permissionFlowControlManage, Group: "system", Label: "管理 CPA 流控", LabelEN: "Manage CPA flow control", Description: "配置 CPA 并发与流量控制规则", DescriptionEN: "Configure CPA concurrency and flow-control rules"},
		{Key: permissionTutorialsManage, Group: "system", Label: "管理接入教程", LabelEN: "Manage tutorials", Description: "创建、编辑、发布和删除接入教程", DescriptionEN: "Create, edit, publish, and delete onboarding tutorials"},
	}
}

func findPermissionDefinition(key string) (PermissionDefinition, bool) {
	for _, definition := range accessPermissionDefinitions() {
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
	deniedSet := map[string]bool{}
	for _, denied := range u.DeniedPermissions {
		deniedSet[denied] = true
	}
	if deniedSet[permissionWildcard] || deniedSet[permission] {
		return false
	}
	for _, granted := range u.Permissions {
		if deniedSet[granted] {
			continue
		}
		if permissionImplies(granted, permission) {
			return true
		}
	}
	return false
}

func (u *AuthUser) HasAnyPermission(permissions ...string) bool {
	for _, permission := range permissions {
		if u.HasPermission(permission) {
			return true
		}
	}
	return false
}

func permissionImplies(granted, requested string) bool {
	if granted == permissionWildcard || granted == requested {
		return true
	}
	switch granted {
	case permissionCredentialsManage, permissionCredentialInspectionManage:
		return requested == permissionCredentialsView
	case permissionUsersManage, permissionQuotasManage, permissionUserTagsManage:
		return requested == permissionUsersView
	case permissionModelsManage, permissionModelsSyncManage, permissionModelsRepricingManage:
		return requested == permissionModelsView
	case permissionUpstreamsManage:
		return requested == permissionUpstreamsView
	case permissionProxiesManage:
		return requested == permissionProxiesView
	case permissionInsightsBillingReprice:
		return requested == permissionInsightsBillingRead
	default:
		return false
	}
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

func decorateAuthUserTag(tag *UserTagSummary) {
	if spec, ok := accessSystemUserTagSpecByID(tag.ID); ok {
		tag.SystemKey = spec.Key
		tag.Name = spec.DisplayName
		tag.Description = spec.Description
		tag.IsSystem = true
	}
}

func (a *App) populateAuthUserPermissions(ctx context.Context, user *AuthUser) error {
	if user == nil {
		return nil
	}
	user.Tags = []UserTagSummary{}
	user.Permissions = []string{}
	user.DeniedPermissions = []string{}
	rows, err := a.db.QueryContext(ctx, `
		SELECT t.id, t.name, t.description
		FROM user_tag_members m
		JOIN user_tags t ON t.id = m.tag_id
		WHERE m.user_id = ?
		ORDER BY CASE t.id WHEN -3 THEN 0 ELSE 1 END, lower(t.name), t.id
	`, user.ID)
	if err != nil {
		return err
	}
	directTags := map[int]bool{}
	grouped := false
	for rows.Next() {
		var tag UserTagSummary
		if err := rows.Scan(&tag.ID, &tag.Name, &tag.Description); err != nil {
			rows.Close()
			return err
		}
		decorateAuthUserTag(&tag)
		user.Tags = append(user.Tags, tag)
		directTags[int(tag.ID)] = true
		if tag.ID > 0 || tag.ID == accessSystemUserAdministratorTagID {
			grouped = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	effectiveSet := map[int]bool{int(accessSystemUserAllTagID): true}
	if !grouped {
		effectiveSet[int(accessSystemUserUngroupedTagID)] = true
	}
	for tagID := range directTags {
		if tagID != int(accessSystemUserAllTagID) && tagID != int(accessSystemUserUngroupedTagID) {
			effectiveSet[tagID] = true
		}
	}
	effectiveIDs := make([]int, 0, len(effectiveSet))
	for tagID := range effectiveSet {
		effectiveIDs = append(effectiveIDs, tagID)
	}
	sort.Ints(effectiveIDs)
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(effectiveIDs)), ",")
	args := make([]any, 0, len(effectiveIDs))
	for _, tagID := range effectiveIDs {
		args = append(args, tagID)
	}
	permissionRows, err := a.db.QueryContext(ctx, `
		SELECT policies.effect, permissions.permission_key
		FROM authorization_policies policies
		JOIN authorization_policy_user_tags user_tags ON user_tags.policy_id = policies.id
		JOIN authorization_policy_permissions permissions ON permissions.policy_id = policies.id
		WHERE policies.enabled = 1 AND user_tags.user_tag_id IN (`+placeholders+`)
		ORDER BY policies.effect, permissions.permission_key
	`, args...)
	if err != nil {
		return err
	}
	allowSet := map[string]bool{}
	denySet := map[string]bool{}
	for permissionRows.Next() {
		var effect, permission string
		if err := permissionRows.Scan(&effect, &permission); err != nil {
			permissionRows.Close()
			return err
		}
		permission = strings.TrimSpace(permission)
		if permission == "" {
			continue
		}
		if effect == "deny" {
			denySet[permission] = true
		} else {
			allowSet[permission] = true
		}
	}
	if err := permissionRows.Err(); err != nil {
		permissionRows.Close()
		return err
	}
	permissionRows.Close()
	if user.IsAdmin {
		allowSet[permissionWildcard] = true
	}
	if allowSet[permissionWildcard] {
		user.IsAdmin = true
		user.Permissions = []string{permissionWildcard}
		user.DeniedPermissions = []string{}
		return nil
	}
	for permission := range allowSet {
		user.Permissions = append(user.Permissions, permission)
	}
	for permission := range denySet {
		user.DeniedPermissions = append(user.DeniedPermissions, permission)
	}
	sort.Strings(user.Permissions)
	sort.Strings(user.DeniedPermissions)
	return nil
}

type permissionExecer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (a *App) assignUserTagByID(ctx context.Context, exec permissionExecer, userID int, tagID int64) error {
	_, err := exec.ExecContext(ctx, `
		INSERT INTO user_tag_members(tag_id, user_id) VALUES (?, ?)
		ON CONFLICT DO NOTHING
	`, tagID, userID)
	return err
}

func normalizePolicyPermissions(values []string) ([]string, error) {
	seen := map[string]bool{}
	permissions := []string{}
	for _, value := range values {
		key := strings.TrimSpace(value)
		if key == "" || seen[key] {
			continue
		}
		if key == permissionWildcard {
			return nil, validationError("普通授权策略不能包含通配符权限")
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

func (a *App) syncUserAdminFlagTx(ctx context.Context, exec permissionExecer, userID int) error {
	var count int
	if err := exec.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM user_tag_members WHERE user_id = ? AND tag_id = ?
	`, userID, accessSystemUserAdministratorTagID).Scan(&count); err != nil {
		return err
	}
	_, err := exec.ExecContext(ctx, `UPDATE users SET is_admin = ?, updated_at = ? WHERE id = ?`, count > 0, dbTime(time.Now()), userID)
	return err
}

func (a *App) activeAdministratorCount(ctx context.Context) (int, error) {
	return a.activeAdministratorCountWith(ctx, a.db)
}

func (a *App) activeAdministratorCountWith(ctx context.Context, queryer permissionExecer) (int, error) {
	var count int
	err := queryer.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM users u
		WHERE u.disabled_at IS NULL AND (
			u.is_admin = 1 OR EXISTS (
				SELECT 1 FROM user_tag_members m
				WHERE m.user_id = u.id AND m.tag_id = ?
			)
		)
	`, accessSystemUserAdministratorTagID).Scan(&count)
	return count, err
}

func (a *App) userIsAdministrator(ctx context.Context, userID int) (bool, error) {
	var isAdmin int
	err := a.db.QueryRowContext(ctx, `
		SELECT CASE WHEN u.is_admin = 1 OR EXISTS (
			SELECT 1 FROM user_tag_members m
			WHERE m.user_id = u.id AND m.tag_id = ?
		) THEN 1 ELSE 0 END
		FROM users u WHERE u.id = ?
	`, accessSystemUserAdministratorTagID, userID).Scan(&isAdmin)
	return isAdmin != 0, err
}
