package app

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strings"
)

// resolveUsageTagFilters expands current tag membership into the credential
// identifiers already recorded on usage. It only narrows queries: neither
// billing ownership nor the stored usage is changed.
func (a *App) resolveUsageTagFilters(ctx context.Context, filters UsageFilters) (UsageFilters, error) {
	if filters.tagFilterResolved {
		return filters, nil
	}
	filters.tagFilterResolved = true
	if filters.UserTagID != nil {
		err := a.db.QueryRowContext(ctx, `SELECT name FROM user_tags WHERE id = ?`, *filters.UserTagID).Scan(&filters.UserTagName)
		if errors.Is(err, sql.ErrNoRows) {
			return filters, validationError("用户标签不存在")
		}
		if err != nil {
			return filters, err
		}
		rows, err := a.db.QueryContext(ctx, `SELECT users.username FROM user_tag_members JOIN users ON users.id = user_tag_members.user_id WHERE user_tag_members.tag_id = ? ORDER BY users.username`, *filters.UserTagID)
		if err != nil {
			return filters, err
		}
		for rows.Next() {
			var username string
			if err := rows.Scan(&username); err != nil {
				rows.Close()
				return filters, err
			}
			filters.tagUsernames = append(filters.tagUsernames, username)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return filters, err
		}
		if err := rows.Close(); err != nil {
			return filters, err
		}
	}
	if filters.ResourceTagID == nil {
		return filters, nil
	}
	err := a.db.QueryRowContext(ctx, `SELECT name FROM resource_tags WHERE id = ?`, *filters.ResourceTagID).Scan(&filters.ResourceTagName)
	if errors.Is(err, sql.ErrNoRows) {
		return filters, validationError("资源标签不存在")
	}
	if err != nil {
		return filters, err
	}
	// Upstream API-key tags prefer the Core auth_index and only fall back to
	// the hashed source for historical rows without an index. Fetch current
	// config to translate stable credential IDs to both identities.
	rows, err := a.db.QueryContext(ctx, `SELECT credential_id, fingerprint FROM resource_tag_upstreams WHERE tag_id = ? ORDER BY credential_id`, *filters.ResourceTagID)
	if err != nil {
		return filters, err
	}
	memberships := []resourceGroupUpstreamRecord{}
	for rows.Next() {
		var membership resourceGroupUpstreamRecord
		if err := rows.Scan(&membership.CredentialID, &membership.Fingerprint); err != nil {
			rows.Close()
			return filters, err
		}
		memberships = append(memberships, membership)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return filters, err
	}
	if err := rows.Close(); err != nil {
		return filters, err
	}
	if len(memberships) > 0 {
		cfg, err := a.loadConfig(ctx)
		if err != nil {
			return filters, err
		}
		groups, _, err := a.loadResourceGroupUpstreamConfig(ctx, cfg)
		if err != nil {
			return filters, err
		}
		keys, authIndexes, err := usageUpstreamTagSourceKeys(groups, memberships)
		if err != nil {
			return filters, err
		}
		filters.tagSourceKeys = append(filters.tagSourceKeys, keys...)
		filters.tagAuthIndexes = append(filters.tagAuthIndexes, authIndexes...)
		if len(authIndexes) > 0 {
			// Hourly rollups do not retain auth_index. With an indexed upstream
			// identity, read retained detail so a reused API Key cannot attribute
			// another upstream's usage through source_key fallback.
			filters.resourceTagRaw = true
		}
	}
	// Auth-file usage records the hashed credential index from Core. Keeper
	// state provides the file-to-index alias; source/legacy names cover older
	// OAuth records and pre-hashed usage without broadening to other accounts.
	rows, err = a.db.QueryContext(ctx, `
		SELECT files.auth_file, COALESCE(state.auth_index, ''), COALESCE(state.email, '')
		FROM resource_tag_auth_files AS files
		LEFT JOIN codex_keeper_auth_states AS state ON LOWER(state.auth_name) = LOWER(files.auth_file)
		WHERE files.tag_id = ? ORDER BY files.auth_file`, *filters.ResourceTagID)
	if err != nil {
		return filters, err
	}
	type authUsageEntry struct{ file, index, email string }
	authEntries := []authUsageEntry{}
	for rows.Next() {
		var entry authUsageEntry
		if err := rows.Scan(&entry.file, &entry.index, &entry.email); err != nil {
			rows.Close()
			return filters, err
		}
		authEntries = append(authEntries, entry)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return filters, err
	}
	if err := rows.Close(); err != nil {
		return filters, err
	}
	// Keeper materialises Codex files; use the live credential inventory to
	// resolve any other auth file type to the same Core credential index.
	needsRemoteAuth := false
	for _, entry := range authEntries {
		if strings.TrimSpace(entry.index) == "" {
			needsRemoteAuth = true
			break
		}
	}
	remoteAuth := map[string]map[string]any{}
	if needsRemoteAuth {
		cfg, err := a.loadConfig(ctx)
		if err != nil {
			return filters, err
		}
		files, err := a.listKeeperRemoteAuthFiles(ctx, cfg)
		if err != nil {
			return filters, err
		}
		remoteAuth = keeperRemoteAuthFilesByName(files)
	}
	for _, entry := range authEntries {
		authFile, authIndex, email := entry.file, entry.index, entry.email
		if strings.TrimSpace(authIndex) == "" {
			if item := remoteAuth[strings.ToLower(strings.TrimSpace(authFile))]; item != nil {
				if value := keeperRemoteAuthIndex(item); value != nil {
					authIndex = *value
				}
				if keeperString(email) == "" {
					email = keeperString(item["email"])
				}
			}
		}
		filters.resourceTagRaw = true
		if name := strings.ToLower(strings.TrimSpace(authFile)); name != "" {
			filters.tagSourceValues = append(filters.tagSourceValues, name)
		}
		if index := strings.ToLower(strings.TrimSpace(authIndex)); index != "" && index != "unknown" {
			filters.tagAuthIndexes = append(filters.tagAuthIndexes, index)
		}
		if address := strings.ToLower(strings.TrimSpace(email)); address != "" {
			filters.tagSourceValues = append(filters.tagSourceValues, address)
		}
	}
	filters.tagSourceKeys = sortedUniqueUsageValues(filters.tagSourceKeys)
	filters.tagAuthIndexes = sortedUniqueUsageValues(filters.tagAuthIndexes)
	filters.tagSourceValues = sortedUniqueUsageValues(filters.tagSourceValues)
	return filters, nil
}

func clearUsageTagFilters(filters *UsageFilters) {
	if filters == nil {
		return
	}
	filters.UserTagID = nil
	filters.ResourceTagID = nil
	filters.UserTagName = ""
	filters.ResourceTagName = ""
	filters.tagFilterResolved = true
	filters.tagUsernames = nil
	filters.tagSourceKeys = nil
	filters.tagAuthIndexes = nil
	filters.tagSourceValues = nil
	filters.resourceTagRaw = false
}

func usageUpstreamTagSourceKeys(groups map[string][]map[string]any, memberships []resourceGroupUpstreamRecord) ([]string, []string, error) {
	inventory, err := inventoryResourceGroupsUpstreams(groups)
	if err != nil {
		return nil, nil, err
	}
	byCredential := map[string]*resourceGroupUpstreamInventory{}
	byFingerprint := map[string][]*resourceGroupUpstreamInventory{}
	for _, item := range inventory {
		if item.CredentialID != "" {
			byCredential[strings.ToLower(strings.TrimSpace(item.CredentialID))] = item
		}
		if item.Fingerprint != "" {
			key := strings.ToLower(strings.TrimSpace(item.Fingerprint))
			byFingerprint[key] = append(byFingerprint[key], item)
		}
	}
	keys := make([]string, 0, len(memberships))
	authIndexes := make([]string, 0, len(memberships))
	for _, membership := range memberships {
		item := byCredential[strings.ToLower(strings.TrimSpace(membership.CredentialID))]
		if item == nil {
			candidates := byFingerprint[strings.ToLower(strings.TrimSpace(membership.Fingerprint))]
			if len(candidates) == 1 {
				item = candidates[0]
			}
		}
		if item == nil {
			continue
		}
		if authIndex := strings.ToLower(strings.TrimSpace(item.authIndex)); authIndex != "" {
			authIndexes = append(authIndexes, authIndex)
		}
		apiKey := strings.TrimSpace(keeperString(item.keyMap["api-key"]))
		if apiKey == "" {
			continue
		}
		if key := usageSourceKey(&apiKey); key != nil {
			keys = append(keys, *key)
		}
	}
	return sortedUniqueUsageValues(keys), sortedUniqueUsageValues(authIndexes), nil
}

func sortedUniqueUsageValues(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func usagePlaceholders(count int) string {
	return strings.TrimSuffix(strings.Repeat("?,", count), ",")
}

func appendUsageTagWhere(clauses []string, args []any, filters UsageFilters) ([]string, []any) {
	if filters.UserTagID != nil {
		if len(filters.tagUsernames) == 0 {
			clauses = append(clauses, "1 = 0")
		} else {
			clauses = append(clauses, "usage_username IN ("+usagePlaceholders(len(filters.tagUsernames))+")")
			for _, username := range filters.tagUsernames {
				args = append(args, username)
			}
		}
	}
	if filters.ResourceTagID == nil {
		return clauses, args
	}
	matches := []string{}
	if len(filters.tagSourceKeys) > 0 {
		matches = append(matches, "(TRIM(COALESCE(auth_index, '')) = '' AND (TRIM(COALESCE(auth, '')) = '' OR LOWER(TRIM(COALESCE(auth, ''))) IN ('apikey', 'api_key', 'api-key')) AND source_key IN ("+usagePlaceholders(len(filters.tagSourceKeys))+"))")
		for _, key := range filters.tagSourceKeys {
			args = append(args, key)
		}
	}
	if len(filters.tagAuthIndexes) > 0 {
		matches = append(matches, "LOWER(auth_index) IN ("+usagePlaceholders(len(filters.tagAuthIndexes))+")")
		for _, index := range filters.tagAuthIndexes {
			args = append(args, index)
		}
	}
	if len(filters.tagSourceValues) > 0 {
		matches = append(matches, "TRIM(COALESCE(auth_index, '')) = '' AND LOWER(source) IN ("+usagePlaceholders(len(filters.tagSourceValues))+")")
		for _, source := range filters.tagSourceValues {
			args = append(args, source)
		}
	}
	if len(matches) == 0 {
		clauses = append(clauses, "1 = 0")
	} else {
		clauses = append(clauses, "("+strings.Join(matches, " OR ")+")")
	}
	return clauses, args
}

func usageOptionalInt(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func (a *App) attachUsageTagOptions(ctx context.Context, scope usageAccessScope, response map[string]any) error {
	response["user_tags"] = []map[string]any{}
	response["resource_tags"] = []map[string]any{}
	if !scope.IsAdmin {
		return nil
	}
	for _, option := range []struct {
		key, table string
	}{{"user_tags", "user_tags"}, {"resource_tags", "resource_tags"}} {
		rows, err := a.db.QueryContext(ctx, `SELECT id, name FROM `+option.table+` WHERE id > 0 ORDER BY lower(name), id`)
		if err != nil {
			return err
		}
		items := []map[string]any{}
		for rows.Next() {
			var id int64
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return err
			}
			items = append(items, map[string]any{"id": id, "name": name})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		response[option.key] = items
	}
	return nil
}
