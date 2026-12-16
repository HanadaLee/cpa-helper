package app

import (
	"context"
	"errors"
	"sort"
	"strings"
	"unicode"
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
