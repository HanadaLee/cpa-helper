package app

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"cpa-helper/backend/internal/platform/database"
)

const (
	accessSystemUserAllTagID           int64 = -1
	accessSystemUserUngroupedTagID     int64 = -2
	accessSystemResourceAllTagID       int64 = -1
	accessSystemResourceUngroupedTagID int64 = -2

	accessSystemAllUsersKey             = "all_users"
	accessSystemUngroupedUsersKey       = "ungrouped_users"
	accessSystemAllCredentialsKey       = "all_credentials"
	accessSystemUngroupedCredentialsKey = "ungrouped_credentials"

	accessFallbackPolicyName = "存量访问兜底"
)

type accessSystemTagSpec struct {
	ID           int64
	Order        int
	Key          string
	DisplayName  string
	Description  string
	InternalName string
}

var accessSystemUserTags = []accessSystemTagSpec{
	{
		ID: accessSystemUserAllTagID, Order: 0, Key: accessSystemAllUsersKey,
		DisplayName: "所有用户", Description: "系统中的全部用户",
		InternalName: "__cpa_helper_system_user_all_users",
	},
	{
		ID: accessSystemUserUngroupedTagID, Order: 1, Key: accessSystemUngroupedUsersKey,
		DisplayName: "未分组用户", Description: "未加入任何普通用户标签的用户",
		InternalName: "__cpa_helper_system_user_ungrouped_users",
	},
	{
		ID: accessSystemUserAdministratorTagID, Order: 2, Key: accessSystemAdministratorKey,
		DisplayName: "全局管理员", Description: "拥有全部平台管理权限",
		InternalName: "__cpa_helper_system_user_administrator",
	},
}

var accessSystemResourceTags = []accessSystemTagSpec{
	{
		ID: accessSystemResourceAllTagID, Order: 0, Key: accessSystemAllCredentialsKey,
		DisplayName: "所有凭证", Description: "全部认证凭证和上游 API Key",
		InternalName: "__cpa_helper_system_resource_all_credentials",
	},
	{
		ID: accessSystemResourceUngroupedTagID, Order: 1, Key: accessSystemUngroupedCredentialsKey,
		DisplayName: "未分组凭证", Description: "未加入任何普通资源标签的认证凭证和上游 API Key",
		InternalName: "__cpa_helper_system_resource_ungrouped_credentials",
	},
}

func accessSystemUserTagSpecByID(id int64) (accessSystemTagSpec, bool) {
	for _, spec := range accessSystemUserTags {
		if spec.ID == id {
			return spec, true
		}
	}
	return accessSystemTagSpec{}, false
}

func accessSystemResourceTagSpecByID(id int64) (accessSystemTagSpec, bool) {
	for _, spec := range accessSystemResourceTags {
		if spec.ID == id {
			return spec, true
		}
	}
	return accessSystemTagSpec{}, false
}

func isSystemAccessUserTagID(id int64) bool {
	_, ok := accessSystemUserTagSpecByID(id)
	return ok
}

func isAssignableAccessUserTagID(id int64) bool {
	if id <= 0 {
		return id == accessSystemUserAdministratorTagID
	}
	return true
}

func isSystemAccessResourceTagID(id int64) bool {
	_, ok := accessSystemResourceTagSpecByID(id)
	return ok
}

// ensureAccessControlBootstrap installs the negative-ID system rows without a
// schema change. On an existing instance, the one-time allow-all fallback is
// created together with those rows so the default-deny rollout preserves
// current access. A new empty database installs the rows before any users
// exist and therefore remains deny-by-default after its first administrator is
// created.
func (a *App) ensureAccessControlBootstrap(ctx context.Context) error {
	a.accessBootstrapMu.Lock()
	defer a.accessBootstrapMu.Unlock()

	var existing int
	if err := a.db.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM user_tags WHERE id IN (?, ?, ?)) +
			(SELECT COUNT(*) FROM resource_tags WHERE id IN (?, ?))
	`, accessSystemUserAllTagID, accessSystemUserUngroupedTagID, accessSystemUserAdministratorTagID, accessSystemResourceAllTagID, accessSystemResourceUngroupedTagID).Scan(&existing); err != nil {
		return err
	}
	if existing != len(accessSystemUserTags)+len(accessSystemResourceTags) {
		tx, err := a.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		now := dbTime(time.Now())
		for _, spec := range accessSystemUserTags {
			if err := ensureSystemAccessTagRow(ctx, tx, "user_tags", spec, now); err != nil {
				return err
			}
		}
		for _, spec := range accessSystemResourceTags {
			if err := ensureSystemAccessTagRow(ctx, tx, "resource_tags", spec, now); err != nil {
				return err
			}
		}

		var users int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&users); err != nil {
			return err
		}
		if users > 0 {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO authorization_policies(name, description, effect, enabled, created_at, updated_at)
				VALUES (?, ?, 'allow', 1, ?, ?)
				ON CONFLICT DO NOTHING
			`, accessFallbackPolicyName, "升级时为存量用户保留全部凭证和上游访问", now, now); err != nil {
				return err
			}
			var policyID int64
			if err := tx.QueryRowContext(ctx, `SELECT id FROM authorization_policies WHERE lower(name) = lower(?)`, accessFallbackPolicyName).Scan(&policyID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO authorization_policy_user_tags(policy_id, user_tag_id)
				VALUES (?, ?)
				ON CONFLICT DO NOTHING
			`, policyID, accessSystemUserAllTagID); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO authorization_policy_resource_tags(policy_id, resource_tag_id)
				VALUES (?, ?)
				ON CONFLICT DO NOTHING
			`, policyID, accessSystemResourceAllTagID); err != nil {
				return err
			}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return a.ensureSystemAccessPolicies(ctx)
}

func (a *App) ensureSystemAccessPolicies(ctx context.Context) error {
	now := dbTime(time.Now())
	if _, err := a.db.ExecContext(ctx, `
		INSERT INTO authorization_policies(name, description, effect, enabled, system_key, created_at, updated_at)
		SELECT ?, '', 'allow', 1, ?, ?, ?
		WHERE NOT EXISTS (SELECT 1 FROM authorization_policies WHERE system_key = ?)
		ON CONFLICT DO NOTHING
	`, accessSystemAdministratorPolicyName, accessSystemAdministratorPolicyKey, now, now, accessSystemAdministratorPolicyKey); err != nil {
		return err
	}
	var policyID int64
	if err := a.db.QueryRowContext(ctx, `SELECT id FROM authorization_policies WHERE system_key = ?`, accessSystemAdministratorPolicyKey).Scan(&policyID); err != nil {
		return err
	}
	if _, err := a.db.ExecContext(ctx, `
		INSERT INTO authorization_policy_user_tags(policy_id, user_tag_id)
		VALUES (?, ?)
		ON CONFLICT DO NOTHING
	`, policyID, accessSystemUserAdministratorTagID); err != nil {
		return err
	}
	if _, err := a.db.ExecContext(ctx, `
		INSERT INTO authorization_policy_permissions(policy_id, permission_key)
		VALUES (?, ?)
		ON CONFLICT DO NOTHING
	`, policyID, permissionWildcard); err != nil {
		return err
	}
	return nil
}

func ensureSystemAccessTagRow(ctx context.Context, tx *database.Tx, table string, spec accessSystemTagSpec, now string) error {
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE id = ?`, spec.ID).Scan(&exists); err != nil {
		return err
	}
	if exists > 0 {
		return nil
	}
	internalName := spec.InternalName
	for suffix := 1; ; suffix++ {
		var used int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE lower(name) = lower(?) AND id <> ?`, internalName, spec.ID).Scan(&used); err != nil {
			return err
		}
		if used == 0 {
			break
		}
		internalName = spec.InternalName + ":" + strconv.FormatInt(spec.ID, 10) + ":" + strconv.Itoa(suffix)
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO `+table+`(id, name, description, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT DO NOTHING
	`, spec.ID, internalName, spec.InternalName, now, now)
	return err
}

func decorateAccessUserTag(record *accessUserTag) {
	if spec, ok := accessSystemUserTagSpecByID(record.ID); ok {
		record.SystemKey = spec.Key
		record.Name = spec.DisplayName
		record.Description = spec.Description
		record.IsSystem = true
	}
}

func decorateAccessResourceTag(record *accessResourceTag) {
	if spec, ok := accessSystemResourceTagSpecByID(record.ID); ok {
		record.SystemKey = spec.Key
		record.Name = spec.DisplayName
		record.Description = spec.Description
		record.IsSystem = true
	}
}

func decorateAccessPolicy(record *accessPolicy, userTags map[int64]*accessUserTag) {
	if record.SystemKey == accessSystemAdministratorPolicyKey {
		record.Name = "全局管理员权限"
		record.Description = "拥有全部平台管理权限"
		record.IsSystem = true
		return
	}
	switch record.Name {
	case accessSettingCredentialsViewPolicyName:
		record.Name = "凭证状态只读（所有用户）"
		if strings.TrimSpace(record.Description) == "" {
			record.Description = "允许所有用户只读查看凭证状态"
		}
		return
	case accessSettingInsightsUsageReadPolicyName:
		record.Name = "历史用量查看（所有用户）"
		if strings.TrimSpace(record.Description) == "" {
			record.Description = "允许所有用户查看全站用量分析"
		}
		return
	}
	if !strings.HasPrefix(record.Name, accessMigratedTagPermissionPolicyPrefix) {
		return
	}
	tagID, err := strconv.ParseInt(strings.TrimPrefix(record.Name, accessMigratedTagPermissionPolicyPrefix), 10, 64)
	if err != nil {
		return
	}
	name := ""
	if tag := userTags[tagID]; tag != nil {
		name = tag.Name
	}
	if spec, ok := accessSystemUserTagSpecByID(tagID); ok {
		name = spec.DisplayName
	}
	if name == "" {
		return
	}
	record.Name = "标签权限 · " + name
	if strings.TrimSpace(record.Description) == "" {
		record.Description = accessMigratedTagPermissionPolicyDescription
	}
}

func orderAccessUserTags(tags []accessUserTag) {
	sort.SliceStable(tags, func(i, j int) bool {
		if tags[i].IsSystem != tags[j].IsSystem {
			return tags[i].IsSystem
		}
		if !tags[i].IsSystem {
			return false
		}
		return accessSystemTagOrder(tags[i].SystemKey) < accessSystemTagOrder(tags[j].SystemKey)
	})
}

func orderAccessResourceTags(tags []accessResourceTag) {
	sort.SliceStable(tags, func(i, j int) bool {
		if tags[i].IsSystem != tags[j].IsSystem {
			return tags[i].IsSystem
		}
		if !tags[i].IsSystem {
			return false
		}
		return accessSystemTagOrder(tags[i].SystemKey) < accessSystemTagOrder(tags[j].SystemKey)
	})
}

func accessSystemTagOrder(key string) int {
	switch key {
	case accessSystemAllUsersKey, accessSystemAllCredentialsKey:
		return 0
	case accessSystemUngroupedUsersKey, accessSystemUngroupedCredentialsKey:
		return 1
	case accessSystemAdministratorKey:
		return 2
	default:
		return 3
	}
}

func populateAccessSystemUserMemberships(state *accessState) {
	grouped := map[int]bool{}
	for index := range state.UserTags {
		tag := &state.UserTags[index]
		decorateAccessUserTag(tag)
		if tag.IsSystem && !isAssignableAccessUserTagID(tag.ID) {
			continue
		}
		for _, userID := range tag.UserIDs {
			grouped[userID] = true
		}
	}
	for index := range state.UserTags {
		tag := &state.UserTags[index]
		if !tag.IsSystem {
			continue
		}
		switch tag.SystemKey {
		case accessSystemAllUsersKey:
			tag.UserIDs = append([]int(nil), state.AllUserIDs...)
		case accessSystemUngroupedUsersKey:
			tag.UserIDs = make([]int, 0, len(state.AllUserIDs))
			for _, userID := range state.AllUserIDs {
				if !grouped[userID] {
					tag.UserIDs = append(tag.UserIDs, userID)
				}
			}
		}
	}
	orderAccessUserTags(state.UserTags)
}

// validateExistingPolicyTagIDs accepts both ordinary positive IDs and the
// fixed built-in negative IDs. Member assignment paths continue to use
// validateExistingAccessIDs, which deliberately rejects every system tag.
func (a *App) validateExistingPolicyTagIDs(ctx context.Context, table string, ids []int) ([]int, error) {
	allowedSystem := accessSystemUserTagSpecByID
	if table == "resource_tags" {
		allowedSystem = accessSystemResourceTagSpecByID
	} else if table != "user_tags" {
		return nil, fmt.Errorf("unsupported policy tag table %s", table)
	}
	seen := map[int]bool{}
	normalized := make([]int, 0, len(ids))
	for _, id := range ids {
		if id > 0 {
			if !seen[id] {
				seen[id] = true
				normalized = append(normalized, id)
			}
			continue
		}
		if _, ok := allowedSystem(int64(id)); !ok {
			return nil, validationError("标签编号必须为正整数")
		}
		if !seen[id] {
			seen[id] = true
			normalized = append(normalized, id)
		}
	}
	sort.Ints(normalized)
	if len(normalized) == 0 {
		return normalized, nil
	}
	valid := map[int]bool{}
	rows, err := a.db.QueryContext(ctx, `SELECT id FROM `+table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		valid[int(id)] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range normalized {
		if !valid[id] {
			return nil, validationError(fmt.Sprintf("标签不存在：%d", id))
		}
	}
	return normalized, nil
}

func accessEffectiveResourceTagIDs(state accessState, ordinaryTagIDs []int) []int {
	seen := map[int]bool{}
	effective := make([]int, 0, len(ordinaryTagIDs)+2)
	ordinaryCount := 0
	for _, raw := range ordinaryTagIDs {
		tagID := int(raw)
		if tagID <= 0 {
			continue
		}
		if !seen[tagID] {
			seen[tagID] = true
			effective = append(effective, tagID)
			ordinaryCount++
		}
	}
	allID := int(accessSystemResourceAllTagID)
	if !seen[allID] {
		effective = append(effective, allID)
	}
	if ordinaryCount == 0 {
		effective = append(effective, int(accessSystemResourceUngroupedTagID))
	}
	sort.Ints(effective)
	return effective
}

func accessRefsForSelectedUserTags(state accessState, selected map[int]bool) []string {
	userIDs := map[int]bool{}
	grouped := map[int]bool{}
	for _, tag := range state.UserTags {
		if tag.IsSystem && !isAssignableAccessUserTagID(tag.ID) {
			continue
		}
		for _, userID := range tag.UserIDs {
			grouped[userID] = true
			if selected[int(tag.ID)] {
				userIDs[userID] = true
			}
		}
	}
	if selected[int(accessSystemUserAllTagID)] {
		for _, userID := range state.AllUserIDs {
			userIDs[userID] = true
		}
	}
	if selected[int(accessSystemUserUngroupedTagID)] {
		for _, userID := range state.AllUserIDs {
			if !grouped[userID] {
				userIDs[userID] = true
			}
		}
	}
	refs := []string{}
	for userID := range userIDs {
		refs = append(refs, state.RefsByUser[userID]...)
	}
	return normalizeResourceGroupRefs(refs)
}

func accessPolicyMatchesResource(policy accessPolicy, resourceTagIDs []int) bool {
	if len(policy.ResourceTagIDs) == 0 {
		return false
	}
	wanted := map[int]bool{}
	for _, tagID := range resourceTagIDs {
		wanted[tagID] = true
	}
	for _, tagID := range policy.ResourceTagIDs {
		if wanted[tagID] {
			return true
		}
	}
	return false
}

func accessSelectedUserTagSet(policies []accessPolicy, effect string, resourceTagIDs []int) map[int]bool {
	selected := map[int]bool{}
	for _, policy := range policies {
		if !policy.Enabled || policy.Effect != effect || !accessPolicyMatchesResource(policy, resourceTagIDs) {
			continue
		}
		for _, tagID := range policy.UserTagIDs {
			selected[tagID] = true
		}
	}
	return selected
}
