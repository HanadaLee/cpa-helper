package app

import (
	"context"
	"strings"
)

const usageSourceKeyLookupBatch = 200

func keeperUsageSourceCandidates(account keeperAccount) []string {
	values := []string{}
	seen := map[string]bool{}
	add := func(value string) {
		normalized := strings.TrimSpace(value)
		if normalized == "" || seen[normalized] {
			return
		}
		seen[normalized] = true
		values = append(values, normalized)
		lower := strings.ToLower(normalized)
		if lower != normalized && !seen[lower] {
			seen[lower] = true
			values = append(values, lower)
		}
	}
	add(account.Name)
	name := strings.TrimSpace(account.Name)
	if strings.HasSuffix(strings.ToLower(name), ".json") {
		add(name[:len(name)-5])
	} else if name != "" {
		add(name + ".json")
	}
	for _, value := range []*string{account.Email, account.Account, account.AuthIndex} {
		if value != nil {
			add(*value)
		}
	}
	return values
}

func (a *App) existingUsageSourceKeys(ctx context.Context, hashes []string) (map[string]bool, error) {
	existing := map[string]bool{}
	if a == nil || a.db == nil || len(hashes) == 0 {
		return existing, nil
	}
	for _, table := range []string{"usage_records", "usage_hourly_rollups"} {
		for start := 0; start < len(hashes); start += usageSourceKeyLookupBatch {
			end := start + usageSourceKeyLookupBatch
			if end > len(hashes) {
				end = len(hashes)
			}
			batch := hashes[start:end]
			placeholders := strings.TrimSuffix(strings.Repeat("?,", len(batch)), ",")
			args := make([]any, 0, len(batch))
			for _, hash := range batch {
				args = append(args, hash)
			}
			rows, err := a.db.QueryContext(ctx, `SELECT DISTINCT source_key FROM `+table+` WHERE source_key IN (`+placeholders+`) AND LOWER(TRIM(COALESCE(auth, ''))) NOT IN ('apikey', 'api_key', 'api-key')`, args...)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var hash string
				if err := rows.Scan(&hash); err != nil {
					rows.Close()
					return nil, err
				}
				existing[hash] = true
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return nil, err
			}
			if err := rows.Close(); err != nil {
				return nil, err
			}
		}
	}
	return existing, nil
}

// keeperUsageSourceKeys returns a source_key only when one concrete usage
// source hash is associated with exactly one credential. Ambiguous or
// multi-source credentials are intentionally left without a shortcut key.
func (a *App) keeperUsageSourceKeys(ctx context.Context, accounts []keeperAccount) (map[string]string, error) {
	result := map[string]string{}
	if len(accounts) == 0 {
		return result, nil
	}
	accountHashes := make([][]string, len(accounts))
	owners := map[string]map[int]bool{}
	allHashes := make([]string, 0, len(accounts)*4)
	seenHashes := map[string]bool{}
	for index, account := range accounts {
		seenAccountHashes := map[string]bool{}
		for _, candidate := range keeperUsageSourceCandidates(account) {
			hash := usageSourceKey(&candidate)
			if hash == nil || *hash == "" || seenAccountHashes[*hash] {
				continue
			}
			seenAccountHashes[*hash] = true
			accountHashes[index] = append(accountHashes[index], *hash)
			if owners[*hash] == nil {
				owners[*hash] = map[int]bool{}
			}
			owners[*hash][index] = true
			if !seenHashes[*hash] {
				seenHashes[*hash] = true
				allHashes = append(allHashes, *hash)
			}
		}
	}
	existing, err := a.existingUsageSourceKeys(ctx, allHashes)
	if err != nil {
		return nil, err
	}
	for index, account := range accounts {
		name := strings.TrimSpace(account.Name)
		if name == "" {
			continue
		}
		matched := ""
		ambiguous := false
		for _, hash := range accountHashes[index] {
			if !existing[hash] || len(owners[hash]) != 1 {
				continue
			}
			if matched != "" && matched != hash {
				ambiguous = true
				break
			}
			matched = hash
		}
		if matched != "" && !ambiguous {
			result[name] = matched
		}
	}
	return result, nil
}
