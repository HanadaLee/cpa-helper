package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"cpa-helper/backend/internal/platform/database"
)

type resourceGroupSyncMeta struct {
	LastSuccessAt *string `json:"last_success_at"`
	LastError     string  `json:"last_error"`
	UpdatedAt     *string `json:"updated_at"`
}

type resourceGroupRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type resourceGroupUpstreamRecord struct {
	GroupID      int64
	CredentialID string
	Fingerprint  string
}

type resourceGroupUpstreamRef struct {
	CredentialID string `json:"credential_id"`
	Fingerprint  string `json:"fingerprint"`
	Key          string `json:"key"`
}

type resourceGroupRecord struct {
	ID          int64
	Name        string
	Description string
	CreatedAt   string
	UpdatedAt   string
	UserIDs     []int
	Upstreams   []resourceGroupUpstreamRecord
	AuthFiles   []string
}

type resourceGroupResponse struct {
	ID          int64                      `json:"id"`
	Name        string                     `json:"name"`
	Description string                     `json:"description"`
	CreatedAt   string                     `json:"created_at"`
	UpdatedAt   string                     `json:"updated_at"`
	UserIDs     []int                      `json:"user_ids"`
	Upstreams   []resourceGroupUpstreamRef `json:"upstreams"`
	AuthFiles   []string                   `json:"auth_files"`
}

type resourceGroupPayload struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	UserIDs     []int    `json:"user_ids"`
	Upstreams   []string `json:"upstreams"`
	AuthFiles   []string `json:"auth_files"`
}

type resourceGroupStateSnapshot struct {
	groups     []resourceGroupRecord
	refsByUser map[int][]string
}

type resourceGroupUserInventory struct {
	ID          int    `json:"id"`
	Username    string `json:"username"`
	Nickname    string `json:"nickname"`
	IsAdmin     bool   `json:"is_admin"`
	Disabled    bool   `json:"disabled"`
	APIKeyCount int    `json:"api_key_count"`
}

type resourceGroupCredentialInventory struct {
	Name     string `json:"name"`
	Key      string `json:"key"`
	Provider string `json:"provider"`
	Email    string `json:"email"`
	Label    string `json:"label"`
}

func resourceGroupResponseFromRecord(record resourceGroupRecord) resourceGroupResponse {
	userIDs := append([]int(nil), record.UserIDs...)
	if userIDs == nil {
		userIDs = []int{}
	}
	upstreams := make([]resourceGroupUpstreamRef, 0, len(record.Upstreams))
	for _, item := range record.Upstreams {
		key := item.CredentialID
		if key == "" && item.Fingerprint != "" {
			key = resourceGroupUpstreamFPKey + item.Fingerprint
		}
		upstreams = append(upstreams, resourceGroupUpstreamRef{
			CredentialID: item.CredentialID,
			Fingerprint:  item.Fingerprint,
			Key:          key,
		})
	}
	authFiles := append([]string(nil), record.AuthFiles...)
	if authFiles == nil {
		authFiles = []string{}
	}
	return resourceGroupResponse{
		ID:          record.ID,
		Name:        record.Name,
		Description: record.Description,
		CreatedAt:   record.CreatedAt,
		UpdatedAt:   record.UpdatedAt,
		UserIDs:     userIDs,
		Upstreams:   upstreams,
		AuthFiles:   authFiles,
	}
}

func (a *App) loadResourceGroupState(ctx context.Context) (resourceGroupStateSnapshot, error) {
	snapshot := resourceGroupStateSnapshot{groups: []resourceGroupRecord{}, refsByUser: map[int][]string{}}
	rows, err := a.db.QueryContext(ctx, `SELECT id, name, description, CAST(created_at AS TEXT), CAST(updated_at AS TEXT) FROM resource_groups ORDER BY lower(name), id`)
	if err != nil {
		return snapshot, err
	}
	byID := map[int64]*resourceGroupRecord{}
	for rows.Next() {
		var group resourceGroupRecord
		if err := rows.Scan(&group.ID, &group.Name, &group.Description, &group.CreatedAt, &group.UpdatedAt); err != nil {
			rows.Close()
			return snapshot, err
		}
		group.UserIDs = []int{}
		group.Upstreams = []resourceGroupUpstreamRecord{}
		group.AuthFiles = []string{}
		snapshot.groups = append(snapshot.groups, group)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return snapshot, err
	}
	rows.Close()
	for i := range snapshot.groups {
		byID[snapshot.groups[i].ID] = &snapshot.groups[i]
	}

	userRows, err := a.db.QueryContext(ctx, `SELECT group_id, user_id FROM resource_group_users ORDER BY group_id, user_id`)
	if err != nil {
		return snapshot, err
	}
	for userRows.Next() {
		var groupID int64
		var userID int
		if err := userRows.Scan(&groupID, &userID); err != nil {
			userRows.Close()
			return snapshot, err
		}
		if group := byID[groupID]; group != nil {
			group.UserIDs = append(group.UserIDs, userID)
		}
	}
	if err := userRows.Err(); err != nil {
		userRows.Close()
		return snapshot, err
	}
	userRows.Close()

	upstreamRows, err := a.db.QueryContext(ctx, `SELECT group_id, credential_id, fingerprint FROM resource_group_upstreams ORDER BY group_id, credential_id`)
	if err != nil {
		return snapshot, err
	}
	for upstreamRows.Next() {
		item := resourceGroupUpstreamRecord{}
		if err := upstreamRows.Scan(&item.GroupID, &item.CredentialID, &item.Fingerprint); err != nil {
			upstreamRows.Close()
			return snapshot, err
		}
		if group := byID[item.GroupID]; group != nil {
			group.Upstreams = append(group.Upstreams, item)
		}
	}
	if err := upstreamRows.Err(); err != nil {
		upstreamRows.Close()
		return snapshot, err
	}
	upstreamRows.Close()

	authRows, err := a.db.QueryContext(ctx, `SELECT group_id, auth_file FROM resource_group_auth_files ORDER BY group_id, auth_file`)
	if err != nil {
		return snapshot, err
	}
	for authRows.Next() {
		var groupID int64
		var authFile string
		if err := authRows.Scan(&groupID, &authFile); err != nil {
			authRows.Close()
			return snapshot, err
		}
		if group := byID[groupID]; group != nil {
			group.AuthFiles = append(group.AuthFiles, authFile)
		}
	}
	if err := authRows.Err(); err != nil {
		authRows.Close()
		return snapshot, err
	}
	authRows.Close()

	keyRows, err := a.db.QueryContext(ctx, `SELECT user_id, api_key FROM user_api_keys WHERE api_key IS NOT NULL AND TRIM(api_key) <> ''`)
	if err != nil {
		return snapshot, err
	}
	for keyRows.Next() {
		var userID int
		var apiKey sql.NullString
		if err := keyRows.Scan(&userID, &apiKey); err != nil {
			keyRows.Close()
			return snapshot, err
		}
		scope := cpaCallerScope(apiKey.String)
		if scope != "" {
			snapshot.refsByUser[userID] = append(snapshot.refsByUser[userID], scope)
		}
	}
	if err := keyRows.Err(); err != nil {
		keyRows.Close()
		return snapshot, err
	}
	keyRows.Close()
	for userID, refs := range snapshot.refsByUser {
		snapshot.refsByUser[userID] = normalizeResourceGroupRefs(refs)
	}
	return snapshot, nil
}

func normalizeResourceGroupUserIDs(ids []int) []int {
	seen := map[int]bool{}
	result := []int{}
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}
	sort.Ints(result)
	return result
}

func normalizeResourceGroupAuthFiles(files []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, file := range files {
		name := strings.ToLower(strings.TrimSpace(file))
		if name != "" && !seen[name] {
			seen[name] = true
			result = append(result, name)
		}
	}
	sort.Strings(result)
	return result
}

func validResourceGroupAuthFile(name string) bool {
	if name == ".json" || !strings.HasSuffix(name, ".json") || len(name) > 255 || strings.ContainsAny(name, `/\*?`) {
		return false
	}
	return strings.IndexFunc(name, unicode.IsControl) < 0
}

func normalizeResourceGroupUpstreamInputs(keys []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, key := range keys {
		normalized := strings.ToLower(strings.TrimSpace(key))
		if normalized != "" && !seen[normalized] {
			seen[normalized] = true
			result = append(result, normalized)
		}
	}
	sort.Strings(result)
	return result
}

func (a *App) validateResourceGroupPayload(ctx context.Context, payload *resourceGroupPayload) error {
	payload.Name = strings.TrimSpace(payload.Name)
	payload.Description = strings.TrimSpace(payload.Description)
	if payload.Name == "" {
		return validationError("分组名称不能为空")
	}
	if len([]rune(payload.Name)) > 100 {
		return validationError("分组名称不能超过 100 个字符")
	}
	if len([]rune(payload.Description)) > 500 {
		return validationError("分组描述不能超过 500 个字符")
	}
	payload.UserIDs = normalizeResourceGroupUserIDs(payload.UserIDs)
	payload.AuthFiles = normalizeResourceGroupAuthFiles(payload.AuthFiles)
	for _, file := range payload.AuthFiles {
		if !validResourceGroupAuthFile(file) {
			return validationError("认证文件名称无效：" + file)
		}
	}
	payload.Upstreams = normalizeResourceGroupUpstreamInputs(payload.Upstreams)
	if len(payload.UserIDs) > 0 {
		validUsers := map[int]bool{}
		rows, err := a.db.QueryContext(ctx, `SELECT id FROM users`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			validUsers[id] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, id := range payload.UserIDs {
			if !validUsers[id] {
				return validationError(fmt.Sprintf("用户不存在：%d", id))
			}
		}
	}
	return nil
}

func (a *App) resolveResourceGroupUpstreamPayload(ctx context.Context, cfg AppConfig, keys []string) ([]resourceGroupUpstreamRecord, error) {
	if len(keys) == 0 {
		return []resourceGroupUpstreamRecord{}, nil
	}
	for attempt := 0; attempt < 3; attempt++ {
		groups, revision, err := a.loadResourceGroupUpstreamConfig(ctx, cfg)
		if err != nil {
			return nil, err
		}
		inventory, err := inventoryResourceGroupsUpstreams(groups)
		if err != nil {
			return nil, err
		}
		byCredential := map[string]*resourceGroupUpstreamInventory{}
		byFingerprint := map[string][]*resourceGroupUpstreamInventory{}
		usedIDs := map[string]bool{}
		for _, item := range inventory {
			if item.CredentialID != "" {
				if _, exists := byCredential[item.CredentialID]; !exists {
					byCredential[item.CredentialID] = item
				}
				usedIDs[item.CredentialID] = true
			}
			if item.Fingerprint != "" {
				byFingerprint[item.Fingerprint] = append(byFingerprint[item.Fingerprint], item)
			}
		}
		resolved := make([]resourceGroupUpstreamRecord, 0, len(keys))
		changed := false
		for _, key := range keys {
			var entry *resourceGroupUpstreamInventory
			if strings.HasPrefix(key, resourceGroupUpstreamFPKey) {
				fingerprint := strings.TrimPrefix(key, resourceGroupUpstreamFPKey)
				for _, candidate := range byFingerprint[fingerprint] {
					if candidate.Assignable {
						entry = candidate
						break
					}
				}
			} else {
				entry = byCredential[key]
			}
			if entry == nil {
				return nil, validationError("所选上游不存在或缺少有效 API KEY，请刷新后重试")
			}
			if entry.CredentialID == "" {
				if !entry.Assignable || entry.Fingerprint == "" {
					return nil, validationError("所选上游缺少有效 API KEY，无法加入资源分组")
				}
				generated := generateResourceGroupCredentialID(entry.Fingerprint, usedIDs)
				entry.KeyMap()["credential-id"] = generated
				entry.CredentialID = generated
				entry.Key = generated
				usedIDs[generated] = true
				byCredential[generated] = entry
				changed = true
			}
			resolved = append(resolved, resourceGroupUpstreamRecord{
				CredentialID: entry.CredentialID,
				Fingerprint:  entry.Fingerprint,
			})
		}
		if changed {
			if err := a.putResourceGroupUpstreamConfig(ctx, cfg, groups, revision); err != nil {
				if errors.Is(err, errResourceGroupRevisionConflict) {
					continue
				}
				return nil, err
			}
		}
		return resolved, nil
	}
	return nil, conflictError("CPA 上游配置正在被修改，请刷新后重试")
}

func replaceResourceGroupMemberships(ctx context.Context, tx *database.Tx, groupID int64, userIDs []int, upstreams []resourceGroupUpstreamRecord, authFiles []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM resource_group_users WHERE group_id = ?`, groupID); err != nil {
		return err
	}
	for _, userID := range userIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO resource_group_users(group_id, user_id) VALUES (?, ?)`, groupID, userID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM resource_group_upstreams WHERE group_id = ?`, groupID); err != nil {
		return err
	}
	seenUpstreams := map[string]bool{}
	for _, upstream := range upstreams {
		if upstream.CredentialID == "" || seenUpstreams[upstream.CredentialID] {
			continue
		}
		seenUpstreams[upstream.CredentialID] = true
		if _, err := tx.ExecContext(ctx, `INSERT INTO resource_group_upstreams(group_id, credential_id, fingerprint) VALUES (?, ?, ?)`, groupID, upstream.CredentialID, upstream.Fingerprint); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM resource_group_auth_files WHERE group_id = ?`, groupID); err != nil {
		return err
	}
	for _, authFile := range authFiles {
		if _, err := tx.ExecContext(ctx, `INSERT INTO resource_group_auth_files(group_id, auth_file) VALUES (?, ?)`, groupID, authFile); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) handleResourceGroups(w http.ResponseWriter, r *http.Request) error {
	if _, err := a.adminUser(r.Context(), r); err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	switch r.URL.Path {
	case "/api/groups":
		return a.handleResourceGroupCollection(w, r)
	case "/api/groups/resources":
		if err := requireMethod(r, http.MethodGet); err != nil {
			return err
		}
		return a.handleResourceGroupResources(w, r)
	case "/api/groups/sync":
		if err := requireMethod(r, http.MethodPost); err != nil {
			return err
		}
		if _, err := a.syncResourceGroups(r.Context()); err != nil {
			return err
		}
		meta, err := a.resourceGroupSyncMeta(r.Context())
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]any{"sync": meta})
		return nil
	}
	parts := splitPath(r.URL.Path, "/api/groups/")
	if len(parts) != 1 {
		return notFoundError("Not Found")
	}
	groupID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || groupID < 1 {
		return validationError("分组编号无效")
	}
	switch r.Method {
	case http.MethodGet:
		state, err := a.loadResourceGroupState(r.Context())
		if err != nil {
			return err
		}
		for _, group := range state.groups {
			if group.ID == groupID {
				writeJSON(w, http.StatusOK, map[string]any{"item": resourceGroupResponseFromRecord(group)})
				return nil
			}
		}
		return notFoundError("分组不存在")
	case http.MethodPut:
		var payload resourceGroupPayload
		if err := decodeJSON(r, &payload); err != nil {
			return validationError("分组参数无效")
		}
		return a.updateResourceGroup(w, r, groupID, payload)
	case http.MethodDelete:
		return a.deleteResourceGroup(w, r, groupID)
	default:
		return methodNotAllowed()
	}
}

func (a *App) handleResourceGroupCollection(w http.ResponseWriter, r *http.Request) error {
	switch r.Method {
	case http.MethodGet:
		state, err := a.loadResourceGroupState(r.Context())
		if err != nil {
			return err
		}
		meta, err := a.resourceGroupSyncMeta(r.Context())
		if err != nil {
			return err
		}
		items := make([]resourceGroupResponse, 0, len(state.groups))
		for _, group := range state.groups {
			items = append(items, resourceGroupResponseFromRecord(group))
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items, "sync": meta})
		return nil
	case http.MethodPost:
		var payload resourceGroupPayload
		if err := decodeJSON(r, &payload); err != nil {
			return validationError("分组参数无效")
		}
		return a.createResourceGroup(w, r, payload)
	default:
		return methodNotAllowed()
	}
}

func (a *App) createResourceGroup(w http.ResponseWriter, r *http.Request, payload resourceGroupPayload) error {
	if err := a.validateResourceGroupPayload(r.Context(), &payload); err != nil {
		return err
	}
	a.resourceGroupMu.Lock()
	defer a.resourceGroupMu.Unlock()
	cfg, err := a.loadConfig(r.Context())
	if err != nil {
		return err
	}
	upstreams, err := a.resolveResourceGroupUpstreamPayload(r.Context(), cfg, payload.Upstreams)
	if err != nil {
		return err
	}
	now := dbTime(time.Now())
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.InsertContext(r.Context(), `INSERT INTO resource_groups(name, description, created_at, updated_at) VALUES (?, ?, ?, ?)`, payload.Name, payload.Description, now, now)
	if err != nil {
		if isUniqueConstraintError(err) {
			return conflictError("分组名称已存在")
		}
		return err
	}
	groupID, err := result.LastInsertId()
	if err != nil {
		return err
	}
	if err := replaceResourceGroupMemberships(r.Context(), tx, groupID, payload.UserIDs, upstreams, payload.AuthFiles); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	meta, syncErr := a.syncResourceGroupsLocked(r.Context())
	if syncErr != nil {
		log.Printf("resource group sync after create failed: %v", syncErr)
	}
	state, err := a.loadResourceGroupState(r.Context())
	if err != nil {
		return err
	}
	for _, group := range state.groups {
		if group.ID == groupID {
			writeJSON(w, http.StatusOK, map[string]any{"item": resourceGroupResponseFromRecord(group), "sync": meta})
			return nil
		}
	}
	return notFoundError("分组不存在")
}

func (a *App) updateResourceGroup(w http.ResponseWriter, r *http.Request, groupID int64, payload resourceGroupPayload) error {
	if err := a.validateResourceGroupPayload(r.Context(), &payload); err != nil {
		return err
	}
	a.resourceGroupMu.Lock()
	defer a.resourceGroupMu.Unlock()
	cfg, err := a.loadConfig(r.Context())
	if err != nil {
		return err
	}
	upstreams, err := a.resolveResourceGroupUpstreamPayload(r.Context(), cfg, payload.Upstreams)
	if err != nil {
		return err
	}
	now := dbTime(time.Now())
	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(r.Context(), `UPDATE resource_groups SET name = ?, description = ?, updated_at = ? WHERE id = ?`, payload.Name, payload.Description, now, groupID)
	if err != nil {
		if isUniqueConstraintError(err) {
			return conflictError("分组名称已存在")
		}
		return err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return notFoundError("分组不存在")
	}
	if err := replaceResourceGroupMemberships(r.Context(), tx, groupID, payload.UserIDs, upstreams, payload.AuthFiles); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	meta, syncErr := a.syncResourceGroupsLocked(r.Context())
	if syncErr != nil {
		log.Printf("resource group sync after update failed: %v", syncErr)
	}
	state, err := a.loadResourceGroupState(r.Context())
	if err != nil {
		return err
	}
	for _, group := range state.groups {
		if group.ID == groupID {
			writeJSON(w, http.StatusOK, map[string]any{"item": resourceGroupResponseFromRecord(group), "sync": meta})
			return nil
		}
	}
	return notFoundError("分组不存在")
}

func (a *App) deleteResourceGroup(w http.ResponseWriter, r *http.Request, groupID int64) error {
	a.resourceGroupMu.Lock()
	defer a.resourceGroupMu.Unlock()
	result, err := a.db.ExecContext(r.Context(), `DELETE FROM resource_groups WHERE id = ?`, groupID)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return notFoundError("分组不存在")
	}
	meta, syncErr := a.syncResourceGroupsLocked(r.Context())
	if syncErr != nil {
		log.Printf("resource group sync after delete failed: %v", syncErr)
	}
	writeJSON(w, http.StatusOK, map[string]any{"sync": meta})
	return nil
}

func (a *App) handleResourceGroupResources(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	cfg, err := a.loadConfig(ctx)
	if err != nil {
		return err
	}
	users := []resourceGroupUserInventory{}
	rows, err := a.db.QueryContext(ctx, `
		SELECT u.id, u.username, u.nickname, u.is_admin, u.disabled_at IS NOT NULL,
		       (SELECT COUNT(*) FROM user_api_keys k WHERE k.user_id = u.id)
		FROM users u ORDER BY lower(u.username), u.id
	`)
	if err != nil {
		log.Printf("load resource group users failed: %v", err)
	} else {
		for rows.Next() {
			var item resourceGroupUserInventory
			if err := rows.Scan(&item.ID, &item.Username, &item.Nickname, &item.IsAdmin, &item.Disabled, &item.APIKeyCount); err != nil {
				rows.Close()
				return err
			}
			users = append(users, item)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
	}
	upstreams := []*resourceGroupUpstreamInventory{}
	credentials := []resourceGroupCredentialInventory{}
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
			credentials = append(credentials, resourceGroupCredentialInventory{
				Name:     name,
				Key:      strings.ToLower(name),
				Provider: account.Provider,
				Email:    keeperStringValue(account.Email),
				Label:    keeperStringValue(account.Label),
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"users":       users,
		"upstreams":   upstreams,
		"credentials": credentials,
		"core_error":  coreError,
		"sync":        mustResourceGroupSyncMeta(a, ctx),
	})
	return nil
}

func keeperStringValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func mustResourceGroupSyncMeta(a *App, ctx context.Context) resourceGroupSyncMeta {
	meta, err := a.resourceGroupSyncMeta(ctx)
	if err != nil {
		return resourceGroupSyncMeta{}
	}
	return meta
}

func (a *App) listUserResourceGroups(ctx context.Context) (map[int][]resourceGroupRef, error) {
	result := map[int][]resourceGroupRef{}
	rows, err := a.db.QueryContext(ctx, `
		SELECT gu.user_id, g.id, g.name
		FROM resource_group_users gu
		JOIN resource_groups g ON g.id = gu.group_id
		ORDER BY gu.user_id, lower(g.name), g.id
	`)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var userID int
		var group resourceGroupRef
		if err := rows.Scan(&userID, &group.ID, &group.Name); err != nil {
			return result, err
		}
		result[userID] = append(result[userID], group)
	}
	return result, rows.Err()
}

func (a *App) validateResourceGroupIDs(ctx context.Context, ids []int) ([]int, error) {
	normalized := normalizeResourceGroupUserIDs(ids)
	if len(normalized) == 0 {
		return normalized, nil
	}
	valid := map[int64]bool{}
	rows, err := a.db.QueryContext(ctx, `SELECT id FROM resource_groups`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		valid[id] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for _, id := range normalized {
		if !valid[int64(id)] {
			return nil, validationError(fmt.Sprintf("分组不存在：%d", id))
		}
	}
	return normalized, nil
}

func (a *App) replaceUserResourceGroups(ctx context.Context, userID int, groupIDs []int) error {
	normalized, err := a.validateResourceGroupIDs(ctx, groupIDs)
	if err != nil {
		return err
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM resource_group_users WHERE user_id = ?`, userID); err != nil {
		return err
	}
	for _, groupID := range normalized {
		if _, err := tx.ExecContext(ctx, `INSERT INTO resource_group_users(group_id, user_id) VALUES (?, ?)`, groupID, userID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (a *App) addAuthFilesToResourceGroups(ctx context.Context, groupIDs []int, authFiles []string) (resourceGroupSyncMeta, error) {
	normalizedGroups, err := a.validateResourceGroupIDs(ctx, groupIDs)
	if err != nil {
		return resourceGroupSyncMeta{}, err
	}
	files := normalizeResourceGroupAuthFiles(authFiles)
	for _, file := range files {
		if !validResourceGroupAuthFile(file) {
			return resourceGroupSyncMeta{}, validationError("认证文件名称无效：" + file)
		}
	}
	if len(normalizedGroups) == 0 || len(files) == 0 {
		return a.resourceGroupSyncMeta(ctx)
	}
	a.resourceGroupMu.Lock()
	defer a.resourceGroupMu.Unlock()
	for _, groupID := range normalizedGroups {
		for _, file := range files {
			if _, err := a.db.ExecContext(ctx, `INSERT INTO resource_group_auth_files(group_id, auth_file) VALUES (?, ?) ON CONFLICT DO NOTHING`, groupID, file); err != nil {
				return resourceGroupSyncMeta{}, err
			}
		}
	}
	return a.syncResourceGroupsLocked(ctx)
}

func (a *App) storeResourceGroupOAuthPending(ctx context.Context, state string, groupIDs []int, knownFiles []string) error {
	normalizedGroups, err := a.validateResourceGroupIDs(ctx, groupIDs)
	if err != nil {
		return err
	}
	if len(normalizedGroups) == 0 {
		return nil
	}
	groupJSON, _ := json.Marshal(normalizedGroups)
	knownFiles = normalizeResourceGroupAuthFiles(knownFiles)
	knownJSON, _ := json.Marshal(knownFiles)
	now := dbTime(time.Now())
	_, _ = a.db.ExecContext(ctx, `DELETE FROM resource_group_oauth_pending WHERE created_at < ?`, dbTime(time.Now().Add(-24*time.Hour)))
	_, err = a.db.ExecContext(ctx, `
		INSERT INTO resource_group_oauth_pending(state, group_ids, known_files, created_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(state) DO UPDATE SET group_ids = excluded.group_ids, known_files = excluded.known_files, created_at = excluded.created_at
	`, state, string(groupJSON), string(knownJSON), now)
	return err
}

func (a *App) discardResourceGroupOAuthPending(ctx context.Context, state string) {
	_, _ = a.db.ExecContext(ctx, `DELETE FROM resource_group_oauth_pending WHERE state = ?`, state)
}

func (a *App) completeResourceGroupOAuthPending(ctx context.Context, state, authID string) error {
	var groupRaw, knownRaw string
	err := a.db.QueryRowContext(ctx, `SELECT group_ids, known_files FROM resource_group_oauth_pending WHERE state = ?`, state).Scan(&groupRaw, &knownRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var groupIDs []int
	var knownFiles []string
	if err := json.Unmarshal([]byte(groupRaw), &groupIDs); err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(knownRaw), &knownFiles); err != nil {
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
		accounts, _, err := a.listKeeperCredentials(ctx, cfg)
		if err != nil {
			return err
		}
		known := map[string]bool{}
		for _, name := range normalizeResourceGroupAuthFiles(knownFiles) {
			known[name] = true
		}
		for _, account := range accounts {
			name := strings.ToLower(strings.TrimSpace(account.Name))
			if name != "" && !known[name] {
				names = append(names, name)
			}
		}
	}
	names = normalizeResourceGroupAuthFiles(names)
	if len(names) == 0 {
		return nil
	}
	meta, err := a.addAuthFilesToResourceGroups(ctx, groupIDs, names)
	if err != nil {
		return err
	}
	if meta.LastError != "" {
		return errors.New(meta.LastError)
	}
	a.discardResourceGroupOAuthPending(ctx, state)
	return nil
}
