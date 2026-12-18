package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"cpa-helper/backend/internal/platform/database"
)

// User tags, resource tags and authorization policies are independent.
// All credentials and upstream API keys are denied by default; only enabled
// allow policies grant access. Generated allowlist rules never replace
// administrator-maintained CPA allowlist entries.
type accessUserTag struct {
	ID          int64
	Name        string
	Description string
	CreatedAt   string
	UpdatedAt   string
	UserIDs     []int
	SystemKey   string
	IsSystem    bool
}
type accessResourceTag struct {
	ID          int64
	Name        string
	Description string
	CreatedAt   string
	UpdatedAt   string
	Upstreams   []resourceGroupUpstreamRecord
	AuthFiles   []string
	SystemKey   string
	IsSystem    bool
}
type accessPolicy struct {
	ID             int64
	Name           string
	Description    string
	Effect         string
	Enabled        bool
	SystemKey      string
	IsSystem       bool
	CreatedAt      string
	UpdatedAt      string
	UserTagIDs     []int
	ResourceTagIDs []int
	Permissions    []string
}
type accessState struct {
	UserTags     []accessUserTag
	ResourceTags []accessResourceTag
	Policies     []accessPolicy
	RefsByUser   map[int][]string
	AllUserIDs   []int
}
type accessUserTagResponse struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
	UserIDs     []int  `json:"user_ids"`
	SystemKey   string `json:"system_key"`
	IsSystem    bool   `json:"is_system"`
}
type accessResourceTagResponse struct {
	ID          int64                      `json:"id"`
	Name        string                     `json:"name"`
	Description string                     `json:"description"`
	CreatedAt   string                     `json:"created_at"`
	UpdatedAt   string                     `json:"updated_at"`
	Upstreams   []resourceGroupUpstreamRef `json:"upstreams"`
	AuthFiles   []string                   `json:"auth_files"`
	SystemKey   string                     `json:"system_key"`
	IsSystem    bool                       `json:"is_system"`
}
type accessPolicyResponse struct {
	ID             int64    `json:"id"`
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Effect         string   `json:"effect"`
	Enabled        bool     `json:"enabled"`
	CreatedAt      string   `json:"created_at"`
	UpdatedAt      string   `json:"updated_at"`
	UserTagIDs     []int    `json:"user_tag_ids"`
	ResourceTagIDs []int    `json:"resource_tag_ids"`
	Permissions    []string `json:"permissions"`
	SystemKey      string   `json:"system_key"`
	IsSystem       bool     `json:"is_system"`
}
type accessUserTagPayload struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	UserIDs     []int  `json:"user_ids"`
}
type accessResourceTagPayload struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Upstreams   []string `json:"upstreams"`
	AuthFiles   []string `json:"auth_files"`
}
type accessPolicyPayload struct {
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Effect         string   `json:"effect"`
	Enabled        *bool    `json:"enabled"`
	UserTagIDs     []int    `json:"user_tag_ids"`
	ResourceTagIDs []int    `json:"resource_tag_ids"`
	Permissions    []string `json:"permissions"`
}

type accessCredentialInventory struct {
	Name     string `json:"name"`
	Key      string `json:"key"`
	Provider string `json:"provider"`
	Email    string `json:"email"`
	Label    string `json:"label"`
}

func accessUserTagResponseFromRecord(record accessUserTag) accessUserTagResponse {
	userIDs := append([]int(nil), record.UserIDs...)
	if userIDs == nil {
		userIDs = []int{}
	}
	return accessUserTagResponse{ID: record.ID, Name: record.Name, Description: record.Description, CreatedAt: record.CreatedAt, UpdatedAt: record.UpdatedAt, UserIDs: userIDs, SystemKey: record.SystemKey, IsSystem: record.IsSystem}
}
func accessResourceTagResponseFromRecord(record accessResourceTag) accessResourceTagResponse {
	upstreams := make([]resourceGroupUpstreamRef, 0, len(record.Upstreams))
	for _, item := range record.Upstreams {
		key := item.CredentialID
		if key == "" && item.Fingerprint != "" {
			key = resourceGroupUpstreamFPKey + item.Fingerprint
		}
		upstreams = append(upstreams, resourceGroupUpstreamRef{CredentialID: item.CredentialID, Fingerprint: item.Fingerprint, Key: key})
	}
	authFiles := append([]string(nil), record.AuthFiles...)
	if authFiles == nil {
		authFiles = []string{}
	}
	return accessResourceTagResponse{ID: record.ID, Name: record.Name, Description: record.Description, CreatedAt: record.CreatedAt, UpdatedAt: record.UpdatedAt, Upstreams: upstreams, AuthFiles: authFiles, SystemKey: record.SystemKey, IsSystem: record.IsSystem}
}
func accessPolicyResponseFromRecord(record accessPolicy) accessPolicyResponse {
	userTagIDs := append([]int(nil), record.UserTagIDs...)
	resourceTagIDs := append([]int(nil), record.ResourceTagIDs...)
	permissions := append([]string(nil), record.Permissions...)
	if userTagIDs == nil {
		userTagIDs = []int{}
	}
	if resourceTagIDs == nil {
		resourceTagIDs = []int{}
	}
	if permissions == nil {
		permissions = []string{}
	}
	return accessPolicyResponse{ID: record.ID, Name: record.Name, Description: record.Description, Effect: record.Effect, Enabled: record.Enabled, CreatedAt: record.CreatedAt, UpdatedAt: record.UpdatedAt, UserTagIDs: userTagIDs, ResourceTagIDs: resourceTagIDs, Permissions: permissions, SystemKey: record.SystemKey, IsSystem: record.IsSystem}
}

func (a *App) loadAccessState(ctx context.Context) (accessState, error) {
	if err := a.ensureAccessControlBootstrap(ctx); err != nil {
		return accessState{}, err
	}
	state := accessState{UserTags: []accessUserTag{}, ResourceTags: []accessResourceTag{}, Policies: []accessPolicy{}, RefsByUser: map[int][]string{}, AllUserIDs: []int{}}
	rows, err := a.db.QueryContext(ctx, `SELECT id, name, description, CAST(created_at AS TEXT), CAST(updated_at AS TEXT) FROM user_tags ORDER BY lower(name), id`)
	if err != nil {
		return state, err
	}
	userTags := map[int64]*accessUserTag{}
	for rows.Next() {
		var item accessUserTag
		if err := rows.Scan(&item.ID, &item.Name, &item.Description, &item.CreatedAt, &item.UpdatedAt); err != nil {
			rows.Close()
			return state, err
		}
		item.UserIDs = []int{}
		state.UserTags = append(state.UserTags, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return state, err
	}
	rows.Close()
	for i := range state.UserTags {
		userTags[state.UserTags[i].ID] = &state.UserTags[i]
	}
	rows, err = a.db.QueryContext(ctx, `SELECT tag_id, user_id FROM user_tag_members ORDER BY tag_id, user_id`)
	if err != nil {
		return state, err
	}
	for rows.Next() {
		var tagID int64
		var userID int
		if err := rows.Scan(&tagID, &userID); err != nil {
			rows.Close()
			return state, err
		}
		if tag := userTags[tagID]; tag != nil {
			tag.UserIDs = append(tag.UserIDs, userID)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return state, err
	}
	rows.Close()

	rows, err = a.db.QueryContext(ctx, `SELECT id, name, description, CAST(created_at AS TEXT), CAST(updated_at AS TEXT) FROM resource_tags ORDER BY lower(name), id`)
	if err != nil {
		return state, err
	}
	resourceTags := map[int64]*accessResourceTag{}
	for rows.Next() {
		var item accessResourceTag
		if err := rows.Scan(&item.ID, &item.Name, &item.Description, &item.CreatedAt, &item.UpdatedAt); err != nil {
			rows.Close()
			return state, err
		}
		item.Upstreams = []resourceGroupUpstreamRecord{}
		item.AuthFiles = []string{}
		state.ResourceTags = append(state.ResourceTags, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return state, err
	}
	rows.Close()
	for index := range state.ResourceTags {
		decorateAccessResourceTag(&state.ResourceTags[index])
	}
	orderAccessResourceTags(state.ResourceTags)
	for i := range state.ResourceTags {
		resourceTags[state.ResourceTags[i].ID] = &state.ResourceTags[i]
	}
	rows, err = a.db.QueryContext(ctx, `SELECT tag_id, credential_id, fingerprint FROM resource_tag_upstreams ORDER BY tag_id, credential_id`)
	if err != nil {
		return state, err
	}
	for rows.Next() {
		var item resourceGroupUpstreamRecord
		if err := rows.Scan(&item.GroupID, &item.CredentialID, &item.Fingerprint); err != nil {
			rows.Close()
			return state, err
		}
		if tag := resourceTags[item.GroupID]; tag != nil {
			tag.Upstreams = append(tag.Upstreams, item)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return state, err
	}
	rows.Close()
	rows, err = a.db.QueryContext(ctx, `SELECT tag_id, auth_file FROM resource_tag_auth_files ORDER BY tag_id, auth_file`)
	if err != nil {
		return state, err
	}
	for rows.Next() {
		var tagID int64
		var name string
		if err := rows.Scan(&tagID, &name); err != nil {
			rows.Close()
			return state, err
		}
		if tag := resourceTags[tagID]; tag != nil {
			tag.AuthFiles = append(tag.AuthFiles, name)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return state, err
	}
	rows.Close()

	rows, err = a.db.QueryContext(ctx, `SELECT id, name, description, effect, enabled, system_key, CAST(created_at AS TEXT), CAST(updated_at AS TEXT) FROM authorization_policies ORDER BY lower(name), id`)
	if err != nil {
		return state, err
	}
	policies := map[int64]*accessPolicy{}
	for rows.Next() {
		var item accessPolicy
		var enabled int
		if err := rows.Scan(&item.ID, &item.Name, &item.Description, &item.Effect, &enabled, &item.SystemKey, &item.CreatedAt, &item.UpdatedAt); err != nil {
			rows.Close()
			return state, err
		}
		item.Enabled = enabled != 0
		item.UserTagIDs = []int{}
		item.ResourceTagIDs = []int{}
		item.Permissions = []string{}
		state.Policies = append(state.Policies, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return state, err
	}
	rows.Close()
	for i := range state.Policies {
		policies[state.Policies[i].ID] = &state.Policies[i]
	}
	rows, err = a.db.QueryContext(ctx, `SELECT policy_id, user_tag_id FROM authorization_policy_user_tags ORDER BY policy_id, user_tag_id`)
	if err != nil {
		return state, err
	}
	for rows.Next() {
		var policyID, tagID int64
		if err := rows.Scan(&policyID, &tagID); err != nil {
			rows.Close()
			return state, err
		}
		if p := policies[policyID]; p != nil {
			p.UserTagIDs = append(p.UserTagIDs, int(tagID))
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return state, err
	}
	rows.Close()
	rows, err = a.db.QueryContext(ctx, `SELECT policy_id, resource_tag_id FROM authorization_policy_resource_tags ORDER BY policy_id, resource_tag_id`)
	if err != nil {
		return state, err
	}
	for rows.Next() {
		var policyID, tagID int64
		if err := rows.Scan(&policyID, &tagID); err != nil {
			rows.Close()
			return state, err
		}
		if p := policies[policyID]; p != nil {
			p.ResourceTagIDs = append(p.ResourceTagIDs, int(tagID))
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return state, err
	}
	rows.Close()
	rows, err = a.db.QueryContext(ctx, `SELECT policy_id, permission_key FROM authorization_policy_permissions ORDER BY policy_id, permission_key`)
	if err != nil {
		return state, err
	}
	for rows.Next() {
		var policyID int64
		var permission string
		if err := rows.Scan(&policyID, &permission); err != nil {
			rows.Close()
			return state, err
		}
		if p := policies[policyID]; p != nil {
			p.Permissions = append(p.Permissions, permission)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return state, err
	}
	rows.Close()
	for index := range state.Policies {
		decorateAccessPolicy(&state.Policies[index], userTags)
	}
	rows, err = a.db.QueryContext(ctx, `SELECT keys.user_id, keys.api_key FROM user_api_keys keys JOIN users u ON u.id = keys.user_id WHERE u.disabled_at IS NULL AND keys.api_key IS NOT NULL AND TRIM(keys.api_key) <> ''`)
	if err != nil {
		return state, err
	}
	for rows.Next() {
		var userID int
		var apiKey string
		if err := rows.Scan(&userID, &apiKey); err != nil {
			rows.Close()
			return state, err
		}
		if scope := cpaCallerScope(apiKey); scope != "" {
			state.RefsByUser[userID] = append(state.RefsByUser[userID], scope)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return state, err
	}
	rows.Close()
	for userID, refs := range state.RefsByUser {
		state.RefsByUser[userID] = normalizeResourceGroupRefs(refs)
	}
	rows, err = a.db.QueryContext(ctx, `SELECT id FROM users ORDER BY id`)
	if err != nil {
		return state, err
	}
	for rows.Next() {
		var userID int
		if err := rows.Scan(&userID); err != nil {
			rows.Close()
			return state, err
		}
		state.AllUserIDs = append(state.AllUserIDs, userID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return state, err
	}
	rows.Close()
	populateAccessSystemUserMemberships(&state)
	return state, nil
}

func validateAccessText(name, description string) error {
	name = strings.TrimSpace(name)
	description = strings.TrimSpace(description)
	if name == "" {
		return validationError("名称不能为空")
	}
	if len([]rune(name)) > 100 {
		return validationError("名称不能超过 100 个字符")
	}
	if len([]rune(description)) > 500 {
		return validationError("描述不能超过 500 个字符")
	}
	return nil
}

func (a *App) validateExistingAccessIDs(ctx context.Context, table string, ids []int) ([]int, error) {
	normalized := []int{}
	if table == "user_tags" {
		seen := map[int]bool{}
		for _, id := range ids {
			if id <= 0 && !isAssignableAccessUserTagID(int64(id)) {
				return nil, validationError("标签编号无效")
			}
			if !seen[id] {
				seen[id] = true
				normalized = append(normalized, id)
			}
		}
		slices.Sort(normalized)
	} else {
		for _, id := range ids {
			if id <= 0 {
				return nil, validationError("编号必须为正整数")
			}
		}
		normalized = normalizeResourceGroupUserIDs(ids)
	}
	if len(normalized) == 0 {
		return normalized, nil
	}
	allowed := map[string]bool{"user_tags": true, "resource_tags": true, "users": true}
	if !allowed[table] {
		return nil, fmt.Errorf("unsupported id table %s", table)
	}
	valid := map[int]bool{}
	rows, err := a.db.QueryContext(ctx, `SELECT id FROM `+table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		valid[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range normalized {
		if !valid[id] {
			return nil, validationError(fmt.Sprintf("资源不存在：%d", id))
		}
	}
	return normalized, nil
}

func (a *App) validateUserTagPayload(ctx context.Context, payload *accessUserTagPayload) error {
	payload.Name = strings.TrimSpace(payload.Name)
	payload.Description = strings.TrimSpace(payload.Description)
	if err := validateAccessText(payload.Name, payload.Description); err != nil {
		return err
	}
	for _, spec := range accessSystemUserTags {
		englishName := map[string]string{
			accessSystemAllUsersKey:       "All users",
			accessSystemUngroupedUsersKey: "Ungrouped users",
			accessSystemAdministratorKey:  "Global administrator",
		}[spec.Key]
		if strings.EqualFold(payload.Name, spec.DisplayName) || (englishName != "" && strings.EqualFold(payload.Name, englishName)) {
			return validationError("标签名称不能与内置标签相同")
		}
	}
	ids, err := a.validateExistingAccessIDs(ctx, "users", payload.UserIDs)
	if err != nil {
		return err
	}
	payload.UserIDs = ids
	return nil
}

func (a *App) validateResourceTagPayload(ctx context.Context, cfg AppConfig, payload *accessResourceTagPayload) ([]resourceGroupUpstreamRecord, error) {
	payload.Name = strings.TrimSpace(payload.Name)
	payload.Description = strings.TrimSpace(payload.Description)
	if err := validateAccessText(payload.Name, payload.Description); err != nil {
		return nil, err
	}
	payload.AuthFiles = normalizeResourceGroupAuthFiles(payload.AuthFiles)
	for _, file := range payload.AuthFiles {
		if !validResourceGroupAuthFile(file) {
			return nil, validationError("认证文件名称无效：" + file)
		}
	}
	payload.Upstreams = normalizeResourceGroupUpstreamInputs(payload.Upstreams)
	return a.resolveResourceGroupUpstreamPayload(ctx, cfg, payload.Upstreams)
}

func (a *App) validatePolicyPayload(ctx context.Context, payload *accessPolicyPayload) error {
	payload.Name = strings.TrimSpace(payload.Name)
	payload.Description = strings.TrimSpace(payload.Description)
	if err := validateAccessText(payload.Name, payload.Description); err != nil {
		return err
	}
	payload.Effect = strings.ToLower(strings.TrimSpace(payload.Effect))
	if payload.Effect == "" {
		payload.Effect = "allow"
	}
	if payload.Effect != "allow" && payload.Effect != "deny" {
		return validationError("授权策略效果必须为允许或拒绝")
	}
	permissions, err := normalizePolicyPermissions(payload.Permissions)
	if err != nil {
		return err
	}
	payload.Permissions = permissions
	if len(payload.UserTagIDs) == 0 {
		return validationError("授权策略必须至少选择一个用户标签")
	}
	if len(payload.ResourceTagIDs) == 0 && len(permissions) == 0 {
		return validationError("授权策略必须至少选择一个资源标签或权限类型")
	}
	u, err := a.validateExistingPolicyTagIDs(ctx, "user_tags", payload.UserTagIDs)
	if err != nil {
		return err
	}
	r, err := a.validateExistingPolicyTagIDs(ctx, "resource_tags", payload.ResourceTagIDs)
	if err != nil {
		return err
	}
	payload.UserTagIDs = u
	payload.ResourceTagIDs = r
	return nil
}

func (a *App) saveUserTag(w http.ResponseWriter, r *http.Request, id int64, payload accessUserTagPayload, actor *AuthUser) error {
	if isSystemAccessUserTagID(id) {
		return validationError("内置标签不可编辑")
	}
	if err := a.validateUserTagPayload(r.Context(), &payload); err != nil {
		return err
	}
	if id > 0 {
		existing, err := userTagPermissionKeys(r.Context(), a.db, []int{int(id)})
		if err != nil {
			return err
		}
		if actor != nil && !actor.CanGrantPermissions(existing) {
			return forbiddenError("不能修改超出当前账号权限范围的标签")
		}
	}
	a.resourceGroupMu.Lock()
	defer a.resourceGroupMu.Unlock()
	now := dbTime(time.Now())
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if id == 0 {
		result, err := tx.InsertContext(r.Context(), `INSERT INTO user_tags(name, description, created_at, updated_at) VALUES (?, ?, ?, ?)`, payload.Name, payload.Description, now, now)
		if err != nil {
			if isUniqueConstraintError(err) {
				return conflictError("用户标签名称已存在")
			}
			return err
		}
		id, err = result.LastInsertId()
		if err != nil {
			return err
		}
	} else {
		result, err := tx.ExecContext(r.Context(), `UPDATE user_tags SET name = ?, description = ?, updated_at = ? WHERE id = ?`, payload.Name, payload.Description, now, id)
		if err != nil {
			if isUniqueConstraintError(err) {
				return conflictError("用户标签名称已存在")
			}
			return err
		}
		if n, _ := result.RowsAffected(); n == 0 {
			return notFoundError("用户标签不存在")
		}
		if _, err := tx.ExecContext(r.Context(), `DELETE FROM user_tag_members WHERE tag_id = ?`, id); err != nil {
			return err
		}
	}
	for _, userID := range payload.UserIDs {
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO user_tag_members(tag_id, user_id) VALUES (?, ?)`, id, userID); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	meta, _ := a.syncResourceGroupsLocked(r.Context())
	state, err := a.loadAccessState(r.Context())
	if err != nil {
		return err
	}
	for _, tag := range state.UserTags {
		if tag.ID == id {
			writeJSON(w, http.StatusOK, map[string]any{"item": accessUserTagResponseFromRecord(tag), "sync": meta})
			return nil
		}
	}
	return notFoundError("用户标签不存在")
}

func (a *App) deleteAccessTag(w http.ResponseWriter, r *http.Request, id int64, user bool, actor *AuthUser) error {
	if (user && isSystemAccessUserTagID(id)) || (!user && isSystemAccessResourceTagID(id)) {
		return validationError("内置标签不可删除")
	}
	a.resourceGroupMu.Lock()
	defer a.resourceGroupMu.Unlock()
	ctx := r.Context()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Only these fixed identifiers vary between the two sides of a policy.
	tags, links, column, missing := "user_tags", "authorization_policy_user_tags", "user_tag_id", "用户标签不存在"
	if !user {
		tags, links, column, missing = "resource_tags", "authorization_policy_resource_tags", "resource_tag_id", "资源标签不存在"
	}
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT policy_id FROM `+links+` WHERE `+column+` = ?`, id)
	if err != nil {
		return err
	}
	var relatedPolicies []int64
	for rows.Next() {
		var policyID int64
		if err := rows.Scan(&policyID); err != nil {
			rows.Close()
			return err
		}
		relatedPolicies = append(relatedPolicies, policyID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, policyID := range relatedPolicies {
		permissions, err := policyPermissionKeys(ctx, tx, policyID)
		if err != nil {
			return err
		}
		if actor != nil && !actor.CanGrantPermissions(permissions) {
			return forbiddenError("不能删除关联超出当前账号权限范围策略的标签")
		}
	}
	// An empty selector is not a wildcard. Drop only policies losing their
	// last tag on this side; permission-only policies remain when a resource
	// tag is removed.
	affected := `SELECT policy_id FROM ` + links + ` WHERE ` + column + ` = ?`
	if user {
		if _, err := tx.ExecContext(ctx, `DELETE FROM authorization_policies WHERE id IN (`+affected+`)
			AND NOT EXISTS (SELECT 1 FROM `+links+` WHERE policy_id = authorization_policies.id AND `+column+` <> ?)`, id, id); err != nil {
			return err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `DELETE FROM authorization_policies WHERE id IN (`+affected+`)
			AND NOT EXISTS (SELECT 1 FROM `+links+` WHERE policy_id = authorization_policies.id AND `+column+` <> ?)
			AND NOT EXISTS (SELECT 1 FROM authorization_policy_permissions WHERE policy_id = authorization_policies.id)`, id, id); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE authorization_policies SET updated_at = ? WHERE id IN (`+affected+`)`, dbTime(time.Now()), id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+links+` WHERE `+column+` = ?`, id); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM `+tags+` WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return notFoundError(missing)
	}
	if !user {
		if err := unlinkPendingResourceTag(ctx, tx, id); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	syncCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 12*time.Second)
	defer cancel()
	meta, err := a.syncResourceGroupsLocked(syncCtx)
	if err != nil {
		meta.LastError = err.Error()
	}
	writeJSON(w, http.StatusOK, map[string]any{"sync": meta})
	return nil
}

func (a *App) saveResourceTag(w http.ResponseWriter, r *http.Request, id int64, payload accessResourceTagPayload) error {
	if isSystemAccessResourceTagID(id) {
		return validationError("内置标签不可编辑")
	}
	a.resourceGroupMu.Lock()
	defer a.resourceGroupMu.Unlock()
	cfg, err := a.loadConfig(r.Context())
	if err != nil {
		return err
	}
	upstreams, err := a.validateResourceTagPayload(r.Context(), cfg, &payload)
	if err != nil {
		return err
	}
	now := dbTime(time.Now())
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if id == 0 {
		result, err := tx.InsertContext(r.Context(), `INSERT INTO resource_tags(name, description, created_at, updated_at) VALUES (?, ?, ?, ?)`, payload.Name, payload.Description, now, now)
		if err != nil {
			if isUniqueConstraintError(err) {
				return conflictError("资源标签名称已存在")
			}
			return err
		}
		id, err = result.LastInsertId()
		if err != nil {
			return err
		}
	} else {
		result, err := tx.ExecContext(r.Context(), `UPDATE resource_tags SET name = ?, description = ?, updated_at = ? WHERE id = ?`, payload.Name, payload.Description, now, id)
		if err != nil {
			if isUniqueConstraintError(err) {
				return conflictError("资源标签名称已存在")
			}
			return err
		}
		if n, _ := result.RowsAffected(); n == 0 {
			return notFoundError("资源标签不存在")
		}
		if _, err := tx.ExecContext(r.Context(), `DELETE FROM resource_tag_upstreams WHERE tag_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), `DELETE FROM resource_tag_auth_files WHERE tag_id = ?`, id); err != nil {
			return err
		}
	}
	for _, upstream := range upstreams {
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO resource_tag_upstreams(tag_id, credential_id, fingerprint) VALUES (?, ?, ?)`, id, upstream.CredentialID, upstream.Fingerprint); err != nil {
			return err
		}
	}
	for _, name := range payload.AuthFiles {
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO resource_tag_auth_files(tag_id, auth_file) VALUES (?, ?)`, id, name); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	meta, _ := a.syncResourceGroupsLocked(r.Context())
	state, err := a.loadAccessState(r.Context())
	if err != nil {
		return err
	}
	for _, tag := range state.ResourceTags {
		if tag.ID == id {
			writeJSON(w, http.StatusOK, map[string]any{"item": accessResourceTagResponseFromRecord(tag), "sync": meta})
			return nil
		}
	}
	return notFoundError("资源标签不存在")
}

// updateResourceTagMembership allows resource operators to adjust only the
// membership they manage without granting full tag or authorization control.
func (a *App) updateResourceTagMembership(w http.ResponseWriter, r *http.Request, id int64, field string) error {
	if isSystemAccessResourceTagID(id) {
		return validationError("内置标签不可编辑")
	}
	ctx := r.Context()
	var authFiles []string
	var upstreams []resourceGroupUpstreamRecord
	switch field {
	case "auth-files":
		var payload struct {
			AuthFiles *[]string `json:"auth_files"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			return validationError("认证文件参数无效")
		}
		if payload.AuthFiles == nil {
			return validationError("缺少认证文件列表")
		}
		authFiles = normalizeResourceGroupAuthFiles(*payload.AuthFiles)
		for _, name := range authFiles {
			if !validResourceGroupAuthFile(name) {
				return validationError("认证文件名称无效：" + name)
			}
		}
	case "upstreams":
		var payload struct {
			Upstreams *[]string `json:"upstreams"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			return validationError("上游参数无效")
		}
		if payload.Upstreams == nil {
			return validationError("缺少上游列表")
		}
		cfg, err := a.loadConfig(ctx)
		if err != nil {
			return err
		}
		normalized := normalizeResourceGroupUpstreamInputs(*payload.Upstreams)
		upstreams, err = a.resolveResourceGroupUpstreamPayload(ctx, cfg, normalized)
		if err != nil {
			return err
		}
	default:
		return notFoundError("Not Found")
	}

	a.resourceGroupMu.Lock()
	defer a.resourceGroupMu.Unlock()
	var exists bool
	if err := a.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM resource_tags WHERE id = ?)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return notFoundError("资源标签不存在")
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := dbTime(time.Now())
	if _, err := tx.ExecContext(ctx, `UPDATE resource_tags SET updated_at = ? WHERE id = ?`, now, id); err != nil {
		return err
	}
	if field == "auth-files" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM resource_tag_auth_files WHERE tag_id = ?`, id); err != nil {
			return err
		}
		for _, name := range authFiles {
			if _, err := tx.ExecContext(ctx, `INSERT INTO resource_tag_auth_files(tag_id, auth_file) VALUES (?, ?)`, id, name); err != nil {
				return err
			}
		}
	} else {
		if _, err := tx.ExecContext(ctx, `DELETE FROM resource_tag_upstreams WHERE tag_id = ?`, id); err != nil {
			return err
		}
		for _, upstream := range upstreams {
			if _, err := tx.ExecContext(ctx, `INSERT INTO resource_tag_upstreams(tag_id, credential_id, fingerprint) VALUES (?, ?, ?)`, id, upstream.CredentialID, upstream.Fingerprint); err != nil {
				return err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	meta, syncErr := a.syncResourceGroupsLocked(ctx)
	if syncErr != nil {
		meta.LastError = syncErr.Error()
	}
	state, err := a.loadAccessState(ctx)
	if err != nil {
		return err
	}
	for _, tag := range state.ResourceTags {
		if tag.ID == id {
			writeJSON(w, http.StatusOK, map[string]any{"item": accessResourceTagResponseFromRecord(tag), "sync": meta})
			return nil
		}
	}
	return notFoundError("资源标签不存在")
}

func (a *App) savePolicy(w http.ResponseWriter, r *http.Request, id int64, payload accessPolicyPayload, actor *AuthUser) error {
	a.resourceGroupMu.Lock()
	defer a.resourceGroupMu.Unlock()
	if id > 0 {
		var systemKey string
		err := a.db.QueryRowContext(r.Context(), `SELECT system_key FROM authorization_policies WHERE id = ?`, id).Scan(&systemKey)
		if errors.Is(err, sql.ErrNoRows) {
			return notFoundError("授权策略不存在")
		}
		if err != nil {
			return err
		}
		if systemKey != "" {
			return validationError("内置策略不可编辑")
		}
		existing, err := policyPermissionKeys(r.Context(), a.db, id)
		if err != nil {
			return err
		}
		if actor == nil || !actor.CanGrantPermissions(existing) {
			return forbiddenError("不能修改超出当前账号权限范围的策略")
		}
	}
	if err := a.validatePolicyPayload(r.Context(), &payload); err != nil {
		return err
	}
	if actor == nil || !actor.CanGrantPermissions(payload.Permissions) {
		return forbiddenError("不能授予超出当前账号权限范围的权限")
	}
	enabled := true
	if payload.Enabled != nil {
		enabled = *payload.Enabled
	}
	flag := 0
	if enabled {
		flag = 1
	}
	now := dbTime(time.Now())
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if id == 0 {
		result, err := tx.InsertContext(r.Context(), `INSERT INTO authorization_policies(name, description, effect, enabled, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, payload.Name, payload.Description, payload.Effect, flag, now, now)
		if err != nil {
			if isUniqueConstraintError(err) {
				return conflictError("授权策略名称已存在")
			}
			return err
		}
		id, err = result.LastInsertId()
		if err != nil {
			return err
		}
	} else {
		result, err := tx.ExecContext(r.Context(), `UPDATE authorization_policies SET name = ?, description = ?, effect = ?, enabled = ?, updated_at = ? WHERE id = ? AND system_key = ''`, payload.Name, payload.Description, payload.Effect, flag, now, id)
		if err != nil {
			if isUniqueConstraintError(err) {
				return conflictError("授权策略名称已存在")
			}
			return err
		}
		if n, _ := result.RowsAffected(); n == 0 {
			return notFoundError("授权策略不存在")
		}
		if _, err := tx.ExecContext(r.Context(), `DELETE FROM authorization_policy_user_tags WHERE policy_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), `DELETE FROM authorization_policy_resource_tags WHERE policy_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), `DELETE FROM authorization_policy_permissions WHERE policy_id = ?`, id); err != nil {
			return err
		}
	}
	for _, tagID := range payload.UserTagIDs {
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO authorization_policy_user_tags(policy_id, user_tag_id) VALUES (?, ?)`, id, tagID); err != nil {
			return err
		}
	}
	for _, tagID := range payload.ResourceTagIDs {
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO authorization_policy_resource_tags(policy_id, resource_tag_id) VALUES (?, ?)`, id, tagID); err != nil {
			return err
		}
	}
	for _, permission := range payload.Permissions {
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO authorization_policy_permissions(policy_id, permission_key) VALUES (?, ?)`, id, permission); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	meta, _ := a.syncResourceGroupsLocked(r.Context())
	state, err := a.loadAccessState(r.Context())
	if err != nil {
		return err
	}
	for _, policy := range state.Policies {
		if policy.ID == id {
			writeJSON(w, http.StatusOK, map[string]any{"item": accessPolicyResponseFromRecord(policy), "sync": meta})
			return nil
		}
	}
	return notFoundError("授权策略不存在")
}

func (a *App) deletePolicy(w http.ResponseWriter, r *http.Request, id int64, actor *AuthUser) error {
	a.resourceGroupMu.Lock()
	defer a.resourceGroupMu.Unlock()
	var systemKey string
	err := a.db.QueryRowContext(r.Context(), `SELECT system_key FROM authorization_policies WHERE id = ?`, id).Scan(&systemKey)
	if errors.Is(err, sql.ErrNoRows) {
		return notFoundError("授权策略不存在")
	}
	if err != nil {
		return err
	}
	if systemKey != "" {
		return validationError("内置策略不可删除")
	}
	existing, err := policyPermissionKeys(r.Context(), a.db, id)
	if err != nil {
		return err
	}
	if actor == nil || !actor.CanGrantPermissions(existing) {
		return forbiddenError("不能删除超出当前账号权限范围的策略")
	}
	result, err := a.db.ExecContext(r.Context(), `DELETE FROM authorization_policies WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return notFoundError("授权策略不存在")
	}
	meta, _ := a.syncResourceGroupsLocked(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"sync": meta})
	return nil
}

func normalizeAssignableUserTagIDs(ids []int) ([]int, error) {
	seen := map[int]bool{}
	normalized := []int{}
	for _, id := range ids {
		if id <= 0 && !isAssignableAccessUserTagID(int64(id)) {
			return nil, validationError("标签编号无效")
		}
		if !seen[id] {
			seen[id] = true
			normalized = append(normalized, id)
		}
	}
	slices.Sort(normalized)
	return normalized, nil
}

func policyPermissionKeys(ctx context.Context, queryer permissionExecer, policyID int64) ([]string, error) {
	rows, err := queryer.QueryContext(ctx, `SELECT permission_key FROM authorization_policy_permissions WHERE policy_id = ? ORDER BY permission_key`, policyID)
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

func userTagPermissionKeys(ctx context.Context, queryer permissionExecer, tagIDs []int) ([]string, error) {
	if len(tagIDs) == 0 {
		return []string{}, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(tagIDs)), ",")
	args := make([]any, 0, len(tagIDs))
	for _, tagID := range tagIDs {
		args = append(args, tagID)
	}
	rows, err := queryer.QueryContext(ctx, `
		SELECT DISTINCT permissions.permission_key
		FROM authorization_policy_permissions permissions
		JOIN authorization_policies policies ON policies.id = permissions.policy_id
		JOIN authorization_policy_user_tags user_tags ON user_tags.policy_id = policies.id
		WHERE user_tags.user_tag_id IN (`+placeholders+`) AND policies.enabled = 1 AND policies.effect = 'allow'
		ORDER BY permissions.permission_key
	`, args...)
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

func replaceUserTagMemberships(ctx context.Context, exec permissionExecer, actor *AuthUser, userID int, tagIDs []int) error {
	normalized, err := normalizeAssignableUserTagIDs(tagIDs)
	if err != nil {
		return err
	}
	valid := map[int]bool{}
	rows, err := exec.QueryContext(ctx, `SELECT id FROM user_tags`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		valid[int(id)] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, id := range normalized {
		if !valid[id] {
			return validationError(fmt.Sprintf("标签不存在：%d", id))
		}
	}
	permissions, err := userTagPermissionKeys(ctx, exec, normalized)
	if err != nil {
		return err
	}
	if actor != nil && !actor.CanGrantPermissions(permissions) {
		return forbiddenError("不能分配超出当前账号权限范围的标签")
	}
	existingRows, err := exec.QueryContext(ctx, `SELECT tag_id FROM user_tag_members WHERE user_id = ? ORDER BY tag_id`, userID)
	if err != nil {
		return err
	}
	existingTagIDs := []int{}
	for existingRows.Next() {
		var tagID int
		if err := existingRows.Scan(&tagID); err != nil {
			existingRows.Close()
			return err
		}
		existingTagIDs = append(existingTagIDs, tagID)
	}
	if err := existingRows.Err(); err != nil {
		existingRows.Close()
		return err
	}
	existingRows.Close()
	existingPermissions, err := userTagPermissionKeys(ctx, exec, existingTagIDs)
	if err != nil {
		return err
	}
	if actor != nil && !actor.CanGrantPermissions(existingPermissions) {
		return forbiddenError("不能修改超出当前账号权限范围的用户标签")
	}
	var disabled bool
	err = exec.QueryRowContext(ctx, `SELECT disabled_at IS NOT NULL FROM users WHERE id = ?`, userID).Scan(&disabled)
	if errors.Is(err, sql.ErrNoRows) {
		return notFoundError("用户不存在")
	}
	if err != nil {
		return err
	}
	if _, err := exec.ExecContext(ctx, `DELETE FROM user_tag_members WHERE user_id = ?`, userID); err != nil {
		return err
	}
	for _, tagID := range normalized {
		if _, err := exec.ExecContext(ctx, `INSERT INTO user_tag_members(tag_id, user_id) VALUES (?, ?)`, tagID, userID); err != nil {
			return err
		}
	}
	permissionApp := &App{}
	if err := permissionApp.syncUserAdminFlagTx(ctx, exec, userID); err != nil {
		return err
	}
	if !disabled {
		activeAdmins, err := permissionApp.activeAdministratorCountWith(ctx, exec)
		if err != nil {
			return err
		}
		if activeAdmins == 0 {
			return conflictError("至少需要保留一个启用的全局管理员标签用户")
		}
	}
	return nil
}

func (a *App) replaceUserTags(ctx context.Context, actor *AuthUser, userID int, tagIDs []int) error {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := replaceUserTagMemberships(ctx, tx, actor, userID, tagIDs); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *App) handleAccessControl(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	path := strings.TrimSuffix(r.URL.Path, "/")
	parts := splitPath(path, "/api/access/")
	if len(parts) == 3 && parts[0] == "resource-tags" && r.Method == http.MethodPut &&
		(parts[2] == "auth-files" || parts[2] == "upstreams") {
		user, err := a.readyUser(ctx, r)
		if err != nil {
			return err
		}
		allowed := user.HasPermission(permissionResourceTagsManage)
		if parts[2] == "auth-files" {
			allowed = allowed || user.HasPermission(permissionCredentialsManage)
		} else {
			allowed = allowed || user.HasPermission(permissionUpstreamsManage)
		}
		if !allowed {
			return forbiddenError(permissionRequiredMessage(permissionResourceTagsManage))
		}
		id, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil || id < 1 {
			return validationError("标签编号无效")
		}
		return a.updateResourceTagMembership(w, r, id, parts[2])
	}
	if len(parts) == 1 && parts[0] == "resource-tags" && r.Method == http.MethodGet {
		user, err := a.readyUser(ctx, r)
		if err != nil {
			return err
		}
		if !user.HasPermission(permissionResourceTagsManage) &&
			!user.HasPermission(permissionPoliciesManage) &&
			!user.HasPermission(permissionCredentialsView) &&
			!user.HasPermission(permissionUpstreamsView) {
			return forbiddenError(permissionRequiredMessage(permissionResourceTagsManage))
		}
		return a.handleAccessTagPath(w, r, parts, false, user)
	}
	if path == "/api/access/resources" && r.Method == http.MethodGet {
		user, err := a.readyUser(ctx, r)
		if err != nil {
			return err
		}
		if !user.HasPermission(permissionResourceTagsManage) &&
			!user.HasPermission(permissionPoliciesManage) &&
			!user.HasPermission(permissionUpstreamsView) {
			return forbiddenError(permissionRequiredMessage(permissionResourceTagsManage))
		}
		return a.handleAccessResources(w, r)
	}
	if len(parts) == 1 && parts[0] == "user-tags" && r.Method == http.MethodGet {
		user, err := a.readyUser(ctx, r)
		if err != nil {
			return err
		}
		if !user.HasPermission(permissionUserTagsManage) &&
			!user.HasPermission(permissionPoliciesManage) &&
			!user.HasPermission(permissionUsersView) &&
			!user.HasPermission(permissionUsersManage) &&
			!user.HasPermission(permissionQuotasManage) {
			return forbiddenError(permissionRequiredMessage(permissionUserTagsManage))
		}
		return a.handleAccessTagPath(w, r, parts, true, user)
	}
	if path == "/api/access/sync" {
		if _, err := a.permissionUser(ctx, r, permissionPoliciesManage); err != nil {
			return err
		}
		if err := requireMethod(r, http.MethodPost); err != nil {
			return err
		}
		meta, err := a.syncResourceGroups(ctx)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]any{"sync": meta})
		return nil
	}
	if len(parts) == 0 {
		return notFoundError("Not Found")
	}
	if len(parts) == 1 && parts[0] == "users" && r.Method == http.MethodGet {
		user, err := a.readyUser(ctx, r)
		if err != nil {
			return err
		}
		if !user.HasPermission(permissionUserTagsManage) && !user.HasPermission(permissionUsersView) && !user.HasPermission(permissionUsersManage) {
			return forbiddenError(permissionRequiredMessage(permissionUsersView))
		}
		return a.handleAccessUsers(w, r)
	}
	if len(parts) == 2 && parts[0] == "users" && r.Method == http.MethodPut {
		actor, err := a.permissionUser(ctx, r, permissionUserTagsManage)
		if err != nil {
			return err
		}
		userID, err := strconv.Atoi(parts[1])
		if err != nil || userID < 1 {
			return validationError("用户编号无效")
		}
		var payload struct {
			TagIDs         *[]int `json:"tag_ids"`
			LegacyGroupIDs *[]int `json:"group_ids"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			return validationError("标签参数无效")
		}
		if payload.LegacyGroupIDs != nil && len(*payload.LegacyGroupIDs) > 0 {
			return validationError("分组接口已停用，请刷新页面后使用用户标签")
		}
		if payload.TagIDs == nil {
			return validationError("用户标签参数缺失，请刷新页面后重试")
		}
		if err := a.replaceUserTags(ctx, actor, userID, *payload.TagIDs); err != nil {
			return err
		}
		a.resourceGroupMu.Lock()
		meta, syncErr := a.syncResourceGroupsLocked(ctx)
		a.resourceGroupMu.Unlock()
		if syncErr != nil {
			return syncErr
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": userID, "tag_ids": *payload.TagIDs, "sync": meta})
		return nil
	}
	switch parts[0] {
	case "user-tags":
		actor, err := a.permissionUser(ctx, r, permissionUserTagsManage)
		if err != nil {
			return err
		}
		return a.handleAccessTagPath(w, r, parts, true, actor)
	case "resource-tags":
		actor, err := a.permissionUser(ctx, r, permissionResourceTagsManage)
		if err != nil {
			return err
		}
		return a.handleAccessTagPath(w, r, parts, false, actor)
	case "policies":
		actor, err := a.permissionUser(ctx, r, permissionPoliciesManage)
		if err != nil {
			return err
		}
		return a.handleAccessPolicyPath(w, r, parts, actor)
	default:
		return notFoundError("Not Found")
	}
}

func (a *App) handleAccessPolicyPath(w http.ResponseWriter, r *http.Request, parts []string, actor *AuthUser) error {
	if len(parts) == 1 {
		if r.Method == http.MethodGet {
			state, err := a.loadAccessState(r.Context())
			if err != nil {
				return err
			}
			items := make([]accessPolicyResponse, 0, len(state.Policies))
			for _, policy := range state.Policies {
				items = append(items, accessPolicyResponseFromRecord(policy))
			}
			meta, err := a.resourceGroupSyncMeta(r.Context())
			if err != nil {
				return err
			}
			writeJSON(w, http.StatusOK, map[string]any{"items": items, "sync": meta, "permission_catalog": accessPermissionDefinitions()})
			return nil
		}
		if r.Method == http.MethodPost {
			var payload accessPolicyPayload
			if err := decodeJSON(r, &payload); err != nil {
				return validationError("策略参数无效")
			}
			return a.savePolicy(w, r, 0, payload, actor)
		}
		return methodNotAllowed()
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || id < 1 {
		return validationError("策略编号无效")
	}
	switch r.Method {
	case http.MethodPut:
		var payload accessPolicyPayload
		if err := decodeJSON(r, &payload); err != nil {
			return validationError("策略参数无效")
		}
		return a.savePolicy(w, r, id, payload, actor)
	case http.MethodDelete:
		return a.deletePolicy(w, r, id, actor)
	default:
		return methodNotAllowed()
	}
}

func (a *App) handleAccessTagPath(w http.ResponseWriter, r *http.Request, parts []string, user bool, actor *AuthUser) error {
	if len(parts) == 1 {
		if r.Method == http.MethodGet {
			state, err := a.loadAccessState(r.Context())
			if err != nil {
				return err
			}
			meta, err := a.resourceGroupSyncMeta(r.Context())
			if err != nil {
				return err
			}
			if user {
				items := make([]accessUserTagResponse, 0, len(state.UserTags))
				for _, tag := range state.UserTags {
					items = append(items, accessUserTagResponseFromRecord(tag))
				}
				writeJSON(w, http.StatusOK, map[string]any{"items": items, "sync": meta})
			} else {
				items := make([]accessResourceTagResponse, 0, len(state.ResourceTags))
				for _, tag := range state.ResourceTags {
					items = append(items, accessResourceTagResponseFromRecord(tag))
				}
				writeJSON(w, http.StatusOK, map[string]any{"items": items, "sync": meta})
			}
			return nil
		}
		if r.Method == http.MethodPost {
			if user {
				var payload accessUserTagPayload
				if err := decodeJSON(r, &payload); err != nil {
					return validationError("用户标签参数无效")
				}
				return a.saveUserTag(w, r, 0, payload, actor)
			}
			var payload accessResourceTagPayload
			if err := decodeJSON(r, &payload); err != nil {
				return validationError("资源标签参数无效")
			}
			return a.saveResourceTag(w, r, 0, payload)
		}
		return methodNotAllowed()
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return validationError("标签编号无效")
	}
	if id < 1 {
		if (user && isSystemAccessUserTagID(id)) || (!user && isSystemAccessResourceTagID(id)) {
			switch r.Method {
			case http.MethodPut:
				return validationError("内置标签不可编辑")
			case http.MethodDelete:
				return validationError("内置标签不可删除")
			}
		}
		return validationError("标签编号无效")
	}
	switch r.Method {
	case http.MethodPut:
		if user {
			var payload accessUserTagPayload
			if err := decodeJSON(r, &payload); err != nil {
				return validationError("用户标签参数无效")
			}
			return a.saveUserTag(w, r, id, payload, actor)
		}
		var payload accessResourceTagPayload
		if err := decodeJSON(r, &payload); err != nil {
			return validationError("资源标签参数无效")
		}
		return a.saveResourceTag(w, r, id, payload)
	case http.MethodDelete:
		return a.deleteAccessTag(w, r, id, user, actor)
	default:
		return methodNotAllowed()
	}
}

func (a *App) handleAccessUsers(w http.ResponseWriter, r *http.Request) error {
	state, err := a.loadAccessState(r.Context())
	if err != nil {
		return err
	}
	tagsByUser := map[int][]int{}
	for _, tag := range state.UserTags {
		if tag.IsSystem && !isAssignableAccessUserTagID(tag.ID) {
			continue
		}
		for _, userID := range tag.UserIDs {
			tagsByUser[userID] = append(tagsByUser[userID], int(tag.ID))
		}
	}
	items := []map[string]any{}
	rows, err := a.db.QueryContext(r.Context(), `SELECT u.id, u.username, u.nickname, u.is_admin, u.disabled_at IS NOT NULL, (SELECT COUNT(*) FROM user_api_keys k WHERE k.user_id = u.id) FROM users u ORDER BY lower(u.username), u.id`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int
		var username, nickname string
		var admin, disabled bool
		var keyCount int
		if err := rows.Scan(&id, &username, &nickname, &admin, &disabled, &keyCount); err != nil {
			rows.Close()
			return err
		}
		tags := tagsByUser[id]
		if tags == nil {
			tags = []int{}
		}
		items = append(items, map[string]any{"id": id, "username": username, "nickname": nickname, "is_admin": admin, "disabled": disabled, "api_key_count": keyCount, "tag_ids": tags})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	tags := make([]accessUserTagResponse, 0, len(state.UserTags))
	for _, tag := range state.UserTags {
		tags = append(tags, accessUserTagResponseFromRecord(tag))
	}
	meta, err := a.resourceGroupSyncMeta(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "tags": tags, "sync": meta})
	return nil
}

func (a *App) handleAccessResources(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	cfg, err := a.loadConfig(ctx)
	if err != nil {
		return err
	}
	upstreams := []*resourceGroupUpstreamInventory{}
	credentials := []accessCredentialInventory{}
	coreError := ""
	if groups, _, loadErr := a.loadResourceGroupUpstreamConfig(ctx, cfg); loadErr != nil {
		coreError = loadErr.Error()
	} else if inventory, inventoryErr := inventoryResourceGroupsUpstreams(groups); inventoryErr != nil {
		coreError = inventoryErr.Error()
	} else {
		upstreams = inventory
	}
	if accounts, _, credentialErr := a.listKeeperCredentials(ctx, cfg); credentialErr != nil {
		if coreError == "" {
			coreError = credentialErr.Error()
		}
	} else {
		for _, account := range accounts {
			name := strings.TrimSpace(account.Name)
			if name == "" {
				continue
			}
			credentials = append(credentials, accessCredentialInventory{Name: name, Key: strings.ToLower(name), Provider: account.Provider, Email: keeperStringValue(account.Email), Label: keeperStringValue(account.Label)})
		}
	}
	meta, err := a.resourceGroupSyncMeta(ctx)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"upstreams": upstreams, "credentials": credentials, "core_error": coreError, "sync": meta})
	return nil
}

func (a *App) validateResourceTagIDs(ctx context.Context, ids []int) ([]int, error) {
	return a.validateExistingAccessIDs(ctx, "resource_tags", ids)
}

func (a *App) addAuthFilesToResourceTags(ctx context.Context, tagIDs []int, authFiles []string) (resourceGroupSyncMeta, error) {
	a.resourceGroupMu.Lock()
	defer a.resourceGroupMu.Unlock()
	return a.addAuthFilesToResourceTagsLocked(ctx, tagIDs, authFiles)
}

func (a *App) addAuthFilesToResourceTagsLocked(ctx context.Context, tagIDs []int, authFiles []string) (resourceGroupSyncMeta, error) {
	normalized, err := a.validateResourceTagIDs(ctx, tagIDs)
	if err != nil {
		return resourceGroupSyncMeta{}, err
	}
	files := normalizeResourceGroupAuthFiles(authFiles)
	for _, file := range files {
		if !validResourceGroupAuthFile(file) {
			return resourceGroupSyncMeta{}, validationError("认证文件名称无效：" + file)
		}
	}
	if len(normalized) == 0 || len(files) == 0 {
		return a.resourceGroupSyncMeta(ctx)
	}
	for _, tagID := range normalized {
		for _, file := range files {
			if _, err := a.db.ExecContext(ctx, `INSERT INTO resource_tag_auth_files(tag_id, auth_file) VALUES (?, ?) ON CONFLICT DO NOTHING`, tagID, file); err != nil {
				return resourceGroupSyncMeta{}, err
			}
		}
	}
	return a.syncResourceGroupsLocked(ctx)
}

// Pending OAuth selections are JSON rather than foreign keys. Update them in
// the same transaction as the policy links, without touching the OAuth flow.
func unlinkPendingResourceTag(ctx context.Context, tx *database.Tx, id int64) error {
	rows, err := tx.QueryContext(ctx, `SELECT state, resource_tag_ids FROM authorization_oauth_pending`)
	if err != nil {
		return err
	}
	defer rows.Close()
	changes := make(map[string][]int64)
	for rows.Next() {
		var state, raw string
		if err := rows.Scan(&state, &raw); err != nil {
			return err
		}
		var ids []int64
		if err := json.Unmarshal([]byte(raw), &ids); err != nil {
			return err
		}
		remaining := slices.DeleteFunc(ids, func(tagID int64) bool { return tagID == id })
		if len(remaining) != len(ids) {
			changes[state] = remaining
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for state, ids := range changes {
		if len(ids) == 0 {
			_, err = tx.ExecContext(ctx, `DELETE FROM authorization_oauth_pending WHERE state = ?`, state)
		} else {
			raw, _ := json.Marshal(ids)
			_, err = tx.ExecContext(ctx, `UPDATE authorization_oauth_pending SET resource_tag_ids = ? WHERE state = ?`, string(raw), state)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (a *App) storeResourceTagOAuthPending(ctx context.Context, state string, tagIDs []int, knownFiles []string) error {
	a.resourceGroupMu.Lock()
	defer a.resourceGroupMu.Unlock()
	normalized, err := a.validateResourceTagIDs(ctx, tagIDs)
	if err != nil {
		return err
	}
	if len(normalized) == 0 {
		return nil
	}
	raw, _ := json.Marshal(normalized)
	known, _ := json.Marshal(normalizeResourceGroupAuthFiles(knownFiles))
	_, _ = a.db.ExecContext(ctx, `DELETE FROM authorization_oauth_pending WHERE created_at < ?`, dbTime(time.Now().Add(-24*time.Hour)))
	_, err = a.db.ExecContext(ctx, `INSERT INTO authorization_oauth_pending(state, resource_tag_ids, known_files, created_at) VALUES (?, ?, ?, ?) ON CONFLICT(state) DO UPDATE SET resource_tag_ids = excluded.resource_tag_ids, known_files = excluded.known_files, created_at = excluded.created_at`, state, string(raw), string(known), dbTime(time.Now()))
	return err
}

func (a *App) discardResourceTagOAuthPending(ctx context.Context, state string) {
	_, _ = a.db.ExecContext(ctx, `DELETE FROM authorization_oauth_pending WHERE state = ?`, state)
}

func (a *App) completeResourceTagOAuthPending(ctx context.Context, state, authID string) error {
	a.resourceGroupMu.Lock()
	defer a.resourceGroupMu.Unlock()
	var raw, knownRaw string
	err := a.db.QueryRowContext(ctx, `SELECT resource_tag_ids, known_files FROM authorization_oauth_pending WHERE state = ?`, state).Scan(&raw, &knownRaw)
	if errors.Is(err, sql.ErrNoRows) {
		_, err := a.syncResourceGroupsLockedWithTimeout(ctx, 12*time.Second)
		return err
	}
	if err != nil {
		return err
	}
	var tagIDs []int
	var known []string
	if err := json.Unmarshal([]byte(raw), &tagIDs); err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(knownRaw), &known); err != nil {
		return err
	}
	names := []string{}
	if strings.TrimSpace(authID) != "" {
		names = append(names, strings.ToLower(strings.TrimSpace(authID)))
	} else {
		cfg, err := a.loadConfig(ctx)
		if err != nil {
			return err
		}
		files, err := a.listKeeperRemoteAuthFiles(ctx, cfg)
		if err != nil {
			return err
		}
		for name := range keeperRemoteAuthFilesByName(files) {
			if !containsString(known, name) {
				names = append(names, name)
			}
		}
	}
	if len(names) > 0 {
		meta, err := a.addAuthFilesToResourceTagsLocked(ctx, tagIDs, names)
		if err != nil {
			return err
		}
		if meta.LastError != "" {
			return errors.New(meta.LastError)
		}
	}
	a.discardResourceTagOAuthPending(ctx, state)
	if len(names) == 0 {
		_, err = a.syncResourceGroupsLockedWithTimeout(ctx, 12*time.Second)
		return err
	}
	return nil
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), strings.TrimSpace(target)) {
			return true
		}
	}
	return false
}

func (a *App) listAccessUserTags(ctx context.Context) (map[int][]resourceGroupRef, error) {
	result := map[int][]resourceGroupRef{}
	rows, err := a.db.QueryContext(ctx, `
		SELECT members.user_id, tag.id, tag.name
		FROM user_tag_members members JOIN user_tags tag ON tag.id = members.tag_id
		ORDER BY members.user_id, lower(tag.name), tag.id
	`)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var userID int
		var tag resourceGroupRef
		if err := rows.Scan(&userID, &tag.ID, &tag.Name); err != nil {
			return result, err
		}
		if spec, ok := accessSystemUserTagSpecByID(tag.ID); ok {
			tag.Name = spec.DisplayName
		}
		result[userID] = append(result[userID], tag)
	}
	return result, rows.Err()
}

// accessAllowedRefs evaluates allow policies as a union and deny policies with
// precedence. resourceTagIDs already includes the two computed system resource
// tags, so policies can match all resources or only ungrouped resources.
func accessAllowedRefs(state accessState, resourceTagIDs []int) []string {
	allowTags := accessSelectedUserTagSet(state.Policies, "allow", resourceTagIDs)
	denyTags := accessSelectedUserTagSet(state.Policies, "deny", resourceTagIDs)
	allowed := accessRefsForSelectedUserTags(state, allowTags)
	denied := accessRefsForSelectedUserTags(state, denyTags)
	deniedSet := make(map[string]bool, len(denied))
	for _, ref := range denied {
		deniedSet[ref] = true
	}
	visible := make([]string, 0, len(allowed))
	for _, ref := range allowed {
		if !deniedSet[ref] {
			visible = append(visible, ref)
		}
	}
	return normalizeResourceGroupRefs(visible)
}

func accessDeniedRefs(state accessState, resourceTagIDs []int) []string {
	deniedTags := accessSelectedUserTagSet(state.Policies, "deny", resourceTagIDs)
	return accessRefsForSelectedUserTags(state, deniedTags)
}
