package app

import (
	"context"
	"errors"
	"log"
	"reflect"
	"sort"
	"strings"
)

// A grouped upstream must disappear from the generated allowlists before Core
// accepts the config that removes it. Keep the snapshot so a failed config
// write can put both the memberships and their authorization rules back.
func (a *App) detachResourceGroupUpstreamsLocked(ctx context.Context, credentialIDs []string) ([]resourceGroupUpstreamRecord, error) {
	wanted := make(map[string]struct{}, len(credentialIDs))
	for _, id := range credentialIDs {
		if normalized := strings.ToLower(strings.TrimSpace(id)); normalized != "" {
			wanted[normalized] = struct{}{}
		}
	}
	if len(wanted) == 0 {
		return nil, nil
	}
	rows, err := a.db.QueryContext(ctx, `SELECT tag_id, credential_id, fingerprint FROM resource_tag_upstreams`)
	if err != nil {
		return nil, err
	}
	removed := []resourceGroupUpstreamRecord{}
	for rows.Next() {
		var row resourceGroupUpstreamRecord
		if err := rows.Scan(&row.GroupID, &row.CredentialID, &row.Fingerprint); err != nil {
			rows.Close()
			return nil, err
		}
		if _, ok := wanted[strings.ToLower(strings.TrimSpace(row.CredentialID))]; ok {
			removed = append(removed, row)
		}
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(removed) == 0 {
		return nil, nil
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for _, row := range removed {
		if _, err := tx.ExecContext(ctx, `DELETE FROM resource_tag_upstreams WHERE tag_id = ? AND credential_id = ?`, row.GroupID, row.CredentialID); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return removed, nil
}

func (a *App) restoreResourceGroupUpstreamsLocked(ctx context.Context, rows []resourceGroupUpstreamRecord) error {
	if len(rows) == 0 {
		return nil
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, row := range rows {
		if _, err := tx.ExecContext(ctx, `INSERT INTO resource_tag_upstreams(tag_id, credential_id, fingerprint) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, row.GroupID, row.CredentialID, row.Fingerprint); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type resourceGroupAuthMembership struct {
	GroupID  int64
	AuthFile string
}

func (a *App) detachResourceGroupAuthFilesLocked(ctx context.Context, authNames []string) ([]resourceGroupAuthMembership, error) {
	wanted := make(map[string]struct{}, len(authNames))
	for _, name := range authNames {
		if normalized := strings.ToLower(strings.TrimSpace(name)); normalized != "" {
			wanted[normalized] = struct{}{}
		}
	}
	if len(wanted) == 0 {
		return nil, nil
	}
	rows, err := a.db.QueryContext(ctx, `SELECT tag_id, auth_file FROM resource_tag_auth_files`)
	if err != nil {
		return nil, err
	}
	removed := []resourceGroupAuthMembership{}
	for rows.Next() {
		var row resourceGroupAuthMembership
		if err := rows.Scan(&row.GroupID, &row.AuthFile); err != nil {
			rows.Close()
			return nil, err
		}
		if _, ok := wanted[strings.ToLower(strings.TrimSpace(row.AuthFile))]; ok {
			removed = append(removed, row)
		}
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(removed) == 0 {
		return nil, nil
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for _, row := range removed {
		if _, err := tx.ExecContext(ctx, `DELETE FROM resource_tag_auth_files WHERE tag_id = ? AND auth_file = ?`, row.GroupID, row.AuthFile); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return removed, nil
}

func (a *App) restoreResourceGroupAuthFilesLocked(ctx context.Context, rows []resourceGroupAuthMembership) error {
	if len(rows) == 0 {
		return nil
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, row := range rows {
		if _, err := tx.ExecContext(ctx, `INSERT INTO resource_tag_auth_files(tag_id, auth_file) VALUES (?, ?) ON CONFLICT DO NOTHING`, row.GroupID, row.AuthFile); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func cloneResourceRuleMap(source map[string][]string) map[string][]string {
	if len(source) == 0 {
		return nil
	}
	cloned := make(map[string][]string, len(source))
	for name, refs := range source {
		cloned[name] = cloneResourceRuleRefs(refs)
	}
	return cloned
}

// An empty allowlist is valid and means deny all. Keep it as a non-nil JSON
// array; encoding a nil slice would produce null, which Core rejects with 422.
func cloneResourceRuleRefs(refs []string) []string {
	return append(make([]string, 0, len(refs)), refs...)
}

func takeResourceAllowlistRules(source *map[string][]string, keys map[string]struct{}) map[string][]string {
	removed := map[string][]string{}
	if len(*source) == 0 {
		return nil
	}
	next := make(map[string][]string, len(*source))
	for name, refs := range *source {
		if _, ok := keys[strings.ToLower(strings.TrimSpace(name))]; ok {
			removed[name] = cloneResourceRuleRefs(refs)
			continue
		}
		next[name] = cloneResourceRuleRefs(refs)
	}
	if len(next) == 0 {
		next = nil
	}
	*source = next
	if len(removed) == 0 {
		return nil
	}
	return removed
}

// removeResourceGroupAllowlistRules removes only the named resources. Other
// manual rules and generated memberships are left byte-for-byte intact.
func (a *App) removeResourceGroupAllowlistRules(ctx context.Context, cfg AppConfig, authFiles, upstreams []string) (resourceAllowlistRules, error) {
	authKeys := make(map[string]struct{}, len(authFiles))
	for _, name := range authFiles {
		if normalized := strings.ToLower(strings.TrimSpace(name)); normalized != "" {
			authKeys[normalized] = struct{}{}
		}
	}
	upstreamKeys := make(map[string]struct{}, len(upstreams))
	for _, name := range upstreams {
		if normalized := strings.ToLower(strings.TrimSpace(name)); normalized != "" {
			upstreamKeys[normalized] = struct{}{}
		}
	}
	if len(authKeys) == 0 && len(upstreamKeys) == 0 {
		return resourceAllowlistRules{}, nil
	}
	for attempt := 0; attempt < 3; attempt++ {
		current, revision, err := a.loadResourceGroupAllowlists(ctx, cfg)
		if err != nil {
			return resourceAllowlistRules{}, err
		}
		next := resourceAllowlistRules{
			AuthFiles:       cloneResourceRuleMap(current.AuthFiles),
			UpstreamAPIKeys: cloneResourceRuleMap(current.UpstreamAPIKeys),
			Models:          cloneResourceRuleMap(current.Models),
		}
		removed := resourceAllowlistRules{
			AuthFiles:       takeResourceAllowlistRules(&next.AuthFiles, authKeys),
			UpstreamAPIKeys: takeResourceAllowlistRules(&next.UpstreamAPIKeys, upstreamKeys),
		}
		if len(removed.AuthFiles) == 0 && len(removed.UpstreamAPIKeys) == 0 {
			return resourceAllowlistRules{}, nil
		}
		if reflect.DeepEqual(current, next) {
			return removed, nil
		}
		if err := a.putResourceGroupAllowlists(ctx, cfg, next, revision); err != nil {
			if errors.Is(err, errResourceGroupRevisionConflict) {
				continue
			}
			return resourceAllowlistRules{}, err
		}
		return removed, nil
	}
	return resourceAllowlistRules{}, conflictError("CPA 资源授权名单正在被修改，请稍后重试")
}

func (a *App) restoreResourceGroupAllowlistRules(ctx context.Context, cfg AppConfig, removed resourceAllowlistRules) error {
	if len(removed.AuthFiles) == 0 && len(removed.UpstreamAPIKeys) == 0 {
		return nil
	}
	for attempt := 0; attempt < 3; attempt++ {
		current, revision, err := a.loadResourceGroupAllowlists(ctx, cfg)
		if err != nil {
			return err
		}
		next := resourceAllowlistRules{
			AuthFiles:       cloneResourceRuleMap(current.AuthFiles),
			UpstreamAPIKeys: cloneResourceRuleMap(current.UpstreamAPIKeys),
			Models:          cloneResourceRuleMap(current.Models),
		}
		merge := func(target *map[string][]string, saved map[string][]string) {
			if len(saved) == 0 {
				return
			}
			if *target == nil {
				*target = map[string][]string{}
			}
			for name, refs := range saved {
				(*target)[name] = mergeRefSets((*target)[name], refs)
			}
		}
		merge(&next.AuthFiles, removed.AuthFiles)
		merge(&next.UpstreamAPIKeys, removed.UpstreamAPIKeys)
		if reflect.DeepEqual(current, next) {
			return nil
		}
		if err := a.putResourceGroupAllowlists(ctx, cfg, next, revision); err != nil {
			if errors.Is(err, errResourceGroupRevisionConflict) {
				continue
			}
			return err
		}
		return nil
	}
	return conflictError("CPA 资源授权名单正在被修改，请稍后重试")
}

func (a *App) deleteResourceGroupSyncStatesLocked(ctx context.Context, resourceType string, names []string) error {
	if len(names) == 0 {
		return nil
	}
	for _, name := range names {
		if _, err := a.db.ExecContext(ctx, `DELETE FROM authorization_sync_state WHERE resource_type = ? AND resource_name = ?`, resourceType, strings.ToLower(strings.TrimSpace(name))); err != nil {
			return err
		}
	}
	return nil
}

func removedResourceGroupUpstreamIDs(before, after []map[string]any) []string {
	remaining := map[string]struct{}{}
	for _, group := range after {
		for _, key := range inventoryUpstreamKeys(group) {
			if id := strings.ToLower(strings.TrimSpace(keeperString(key["credential-id"]))); id != "" {
				remaining[id] = struct{}{}
			}
		}
	}
	removed := []string{}
	for _, group := range before {
		for _, key := range inventoryUpstreamKeys(group) {
			id := strings.ToLower(strings.TrimSpace(keeperString(key["credential-id"])))
			if id == "" {
				continue
			}
			if _, ok := remaining[id]; !ok {
				removed = append(removed, id)
			}
		}
	}
	sort.Strings(removed)
	return normalizeResourceGroupRefs(removed)
}

func (a *App) rollbackResourceGroupUpstreamRemoval(ctx context.Context, cfg AppConfig, rows []resourceGroupUpstreamRecord, removed resourceAllowlistRules) {
	if err := a.restoreResourceGroupUpstreamsLocked(ctx, rows); err != nil {
		log.Printf("restore resource group upstream memberships failed: %v", err)
		return
	}
	if _, err := a.syncResourceGroupsLocked(ctx); err != nil {
		log.Printf("restore resource group upstream authorization failed: %v", err)
	}
	if err := a.restoreResourceGroupAllowlistRules(ctx, cfg, removed); err != nil {
		log.Printf("restore resource group upstream allowlists failed: %v", err)
	}
}

func (a *App) rollbackResourceGroupAuthRemoval(ctx context.Context, cfg AppConfig, rows []resourceGroupAuthMembership, removed resourceAllowlistRules) {
	if err := a.restoreResourceGroupAuthFilesLocked(ctx, rows); err != nil {
		log.Printf("restore resource group auth memberships failed: %v", err)
		return
	}
	if _, err := a.syncResourceGroupsLocked(ctx); err != nil {
		log.Printf("restore resource group auth authorization failed: %v", err)
	}
	if err := a.restoreResourceGroupAllowlistRules(ctx, cfg, removed); err != nil {
		log.Printf("restore resource group auth allowlists failed: %v", err)
	}
}
