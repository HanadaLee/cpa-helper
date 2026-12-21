package app

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

type upstreamAPIKeyUsageEntry struct {
	Success        int64                 `json:"success"`
	Failed         int64                 `json:"failed"`
	RecentRequests []recentRequestBucket `json:"recent_requests"`
}

type upstreamRecentRequests map[string][][]recentRequestBucket

func emptyUpstreamRecentRequests(snapshot upstreamSectionsSnapshot) upstreamRecentRequests {
	result := make(upstreamRecentRequests, len(upstreamSectionNames))
	for _, section := range upstreamSectionNames {
		rows := make([][]recentRequestBucket, len(snapshot.Sections[section]))
		for index := range rows {
			rows[index] = []recentRequestBucket{}
		}
		result[section] = rows
	}
	return result
}

func (a *App) loadUpstreamRecentRequests(ctx context.Context, cfg AppConfig, snapshot upstreamSectionsSnapshot) upstreamRecentRequests {
	result := emptyUpstreamRecentRequests(snapshot)
	hasRows := false
	for _, rows := range result {
		if len(rows) > 0 {
			hasRows = true
			break
		}
	}
	if !hasRows {
		return result
	}
	response, payload, err := a.keeperRequest(
		ctx,
		cfg,
		http.MethodGet,
		"/v0/management/api-key-usage",
		nil,
		nil,
		time.Duration(cfg.CodexKeeper.CPATimeoutSeconds)*time.Second,
	)
	if err != nil || response == nil || response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return result
	}
	usage := map[string]map[string]upstreamAPIKeyUsageEntry{}
	if err := json.Unmarshal(payload, &usage); err != nil {
		return result
	}
	return buildUpstreamRecentRequests(snapshot, usage)
}

func buildUpstreamRecentRequests(snapshot upstreamSectionsSnapshot, usage map[string]map[string]upstreamAPIKeyUsageEntry) upstreamRecentRequests {
	result := emptyUpstreamRecentRequests(snapshot)
	normalizedUsage := normalizeUpstreamAPIKeyUsage(usage)
	for _, section := range upstreamSectionNames {
		items := snapshot.Sections[section]
		for index, raw := range items {
			item, ok := raw.(map[string]any)
			if !ok || item == nil {
				continue
			}
			result[section][index] = matchUpstreamRecentRequests(section, item, normalizedUsage)
		}
	}
	return result
}

func normalizeUpstreamAPIKeyUsage(usage map[string]map[string]upstreamAPIKeyUsageEntry) map[string]map[string]upstreamAPIKeyUsageEntry {
	normalized := make(map[string]map[string]upstreamAPIKeyUsageEntry, len(usage))
	for provider, entries := range usage {
		provider = normalizeUpstreamProvider(provider)
		if provider == "" {
			continue
		}
		target := normalized[provider]
		if target == nil {
			target = map[string]upstreamAPIKeyUsageEntry{}
			normalized[provider] = target
		}
		for composite, entry := range entries {
			if existing, exists := target[composite]; exists {
				existing.Success += entry.Success
				existing.Failed += entry.Failed
				existing.RecentRequests = mergeRecentRequestBuckets(existing.RecentRequests, entry.RecentRequests)
				target[composite] = existing
				continue
			}
			target[composite] = entry
		}
	}
	return normalized
}

type upstreamConfiguredAPIKey struct {
	apiKey  string
	baseURL string
}

func matchUpstreamRecentRequests(section string, item map[string]any, usage map[string]map[string]upstreamAPIKeyUsageEntry) []recentRequestBucket {
	keys := upstreamConfiguredAPIKeys(section, item)
	if len(keys) == 0 {
		return []recentRequestBucket{}
	}
	for _, provider := range upstreamRecentProviderCandidates(section, item) {
		entries := usage[provider]
		if len(entries) == 0 {
			continue
		}
		matched := []recentRequestBucket{}
		seen := map[string]struct{}{}
		for composite, entry := range entries {
			if !upstreamCompositeMatchesKeys(composite, keys) {
				continue
			}
			if _, exists := seen[composite]; exists {
				continue
			}
			seen[composite] = struct{}{}
			matched = mergeRecentRequestBuckets(matched, entry.RecentRequests)
		}
		if len(seen) > 0 {
			return matched
		}
	}
	return []recentRequestBucket{}
}

func upstreamRecentProviderCandidates(section string, item map[string]any) []string {
	primary := normalizeUpstreamProvider(upstreamUsageSectionProvider(section, item))
	candidates := make([]string, 0, 4)
	add := func(value string) {
		value = normalizeUpstreamProvider(value)
		if value == "" {
			return
		}
		for _, existing := range candidates {
			if existing == value {
				return
			}
		}
		candidates = append(candidates, value)
	}
	add(primary)
	if section == "openai-compatibility" {
		name := normalizeUpstreamProvider(firstUpstreamString(item, "name"))
		add(name)
		add(strings.TrimPrefix(name, "openai-compatible-"))
		add(strings.TrimPrefix(primary, "openai-compatible-"))
	}
	return candidates
}

func upstreamConfiguredAPIKeys(section string, item map[string]any) []upstreamConfiguredAPIKey {
	keys := make([]upstreamConfiguredAPIKey, 0, 4)
	seen := map[string]struct{}{}
	baseURL := firstUpstreamString(item, "base-url", "base_url", "baseUrl")
	add := func(apiKey, overrideBaseURL string) {
		apiKey = strings.TrimSpace(apiKey)
		if apiKey == "" {
			return
		}
		entryBaseURL := strings.TrimSpace(overrideBaseURL)
		if entryBaseURL == "" {
			entryBaseURL = baseURL
		}
		identity := normalizeUpstreamRecentBaseURL(entryBaseURL) + "\x00" + apiKey
		if _, exists := seen[identity]; exists {
			return
		}
		seen[identity] = struct{}{}
		keys = append(keys, upstreamConfiguredAPIKey{apiKey: apiKey, baseURL: entryBaseURL})
	}

	add(firstUpstreamString(item, "api-key", "api_key", "apiKey"), "")
	if section == "openai-compatibility" {
		for _, entry := range upstreamUsageObjectList(item["api-key-entries"]) {
			add(
				firstUpstreamString(entry, "api-key", "api_key", "apiKey"),
				firstUpstreamString(entry, "base-url", "base_url", "baseUrl"),
			)
		}
	}
	for _, entry := range upstreamUsageObjectList(item["keys"]) {
		add(
			firstUpstreamString(entry, "api-key", "api_key", "apiKey"),
			firstUpstreamString(entry, "base-url", "base_url", "baseUrl"),
		)
	}
	return keys
}

func upstreamCompositeMatchesKeys(composite string, keys []upstreamConfiguredAPIKey) bool {
	baseURL, apiKey, ok := strings.Cut(composite, "|")
	if !ok || strings.TrimSpace(apiKey) == "" {
		return false
	}
	baseURL = normalizeUpstreamRecentBaseURL(baseURL)
	for _, configured := range keys {
		if configured.apiKey != apiKey {
			continue
		}
		expectedBaseURL := normalizeUpstreamRecentBaseURL(configured.baseURL)
		if expectedBaseURL == "" || expectedBaseURL == baseURL {
			return true
		}
	}
	return false
}

func normalizeUpstreamRecentBaseURL(value string) string {
	return strings.TrimRight(strings.TrimSpace(value), "/")
}
