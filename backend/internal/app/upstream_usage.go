package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

const upstreamUsageFilterParamLimit = 600

const upstreamUsageRawColumns = `id, CAST(timestamp AS TEXT), provider, model, auth, auth_index, source_key,
	failed, input_tokens, output_tokens, cached_tokens, cache_read_tokens, cache_creation_tokens,
	reasoning_tokens, total_tokens, COALESCE(base_cost_usd, cost_usd), unpriced`

type upstreamSectionsSnapshot struct {
	Sections   map[string][]any
	Revision   string
	APIVersion int
}

type upstreamUsageResponse struct {
	Revision string                        `json:"revision"`
	Start    string                        `json:"start"`
	End      string                        `json:"end"`
	Partial  bool                          `json:"partial"`
	Sections map[string][]upstreamUsageRow `json:"sections"`
}

type upstreamUsageRow struct {
	Records                 int64                `json:"records"`
	FailedRecords           int64                `json:"failed_records"`
	InputTokens             int64                `json:"input_tokens"`
	UncachedInputTokens     int64                `json:"uncached_input_tokens"`
	OutputTokens            int64                `json:"output_tokens"`
	CachedTokens            int64                `json:"cached_tokens"`
	ReasoningTokens         int64                `json:"reasoning_tokens"`
	TotalTokens             int64                `json:"total_tokens"`
	CacheHitRate            float64              `json:"cache_hit_rate"`
	SuccessRate             float64              `json:"success_rate"`
	AverageTokensPerRequest float64              `json:"average_tokens_per_request"`
	BaseCostUSD             float64              `json:"base_cost_usd"`
	UnpricedRecords         int64                `json:"unpriced_records"`
	Ambiguous               bool                 `json:"ambiguous"`
	SourceKey               string               `json:"source_key,omitempty"`
	SourceKeys              []string             `json:"source_keys"`
	Trends                  []upstreamUsageTrend `json:"trends"`
	Models                  []upstreamUsageModel `json:"models"`
}

type upstreamUsageTrend struct {
	Bucket        string  `json:"bucket"`
	Records       int64   `json:"records"`
	FailedRecords int64   `json:"failed_records"`
	TotalTokens   int64   `json:"total_tokens"`
	BaseCostUSD   float64 `json:"base_cost_usd"`
}

type upstreamUsageModel struct {
	Model           string  `json:"model"`
	Records         int64   `json:"records"`
	TotalTokens     int64   `json:"total_tokens"`
	BaseCostUSD     float64 `json:"base_cost_usd"`
	UnpricedRecords int64   `json:"unpriced_records"`
}

func (total *upstreamUsageRow) mergeTotals(delta upstreamUsageRow) {
	total.Records += delta.Records
	total.FailedRecords += delta.FailedRecords
	total.InputTokens += delta.InputTokens
	total.OutputTokens += delta.OutputTokens
	total.CachedTokens += delta.CachedTokens
	total.ReasoningTokens += delta.ReasoningTokens
	total.TotalTokens += delta.TotalTokens
	total.BaseCostUSD = mathRound(total.BaseCostUSD+delta.BaseCostUSD, 8)
	total.UnpricedRecords += delta.UnpricedRecords
}

func upstreamUsageRecordMetrics(record UsageRecord) upstreamUsageRow {
	metrics := upstreamUsageRow{
		Records:         1,
		InputTokens:     int64(usageAggregateInputTokens(record)),
		OutputTokens:    int64(record.OutputTokens),
		CachedTokens:    int64(usageCacheHitTokens(record)),
		ReasoningTokens: int64(record.ReasoningTokens),
		TotalTokens:     int64(usageAggregateTotalTokens(record)),
	}
	if record.Failed {
		metrics.FailedRecords = 1
	}
	if record.Unpriced {
		metrics.UnpricedRecords = 1
		return metrics
	}
	metrics.BaseCostUSD = mathRound(record.BaseCostUSD, 8)
	return metrics
}

type upstreamUsageAccumulator struct {
	row               *upstreamUsageRow
	expectedProvider  string
	disabledUnindexed bool
	cooldownTargets   []upstreamCooldownUsageTarget
	trends            map[string]*upstreamUsageTrend
	models            map[string]*upstreamUsageModel
}

type upstreamUsageCatalog struct {
	rows               map[string][]upstreamUsageRow
	accumulators       []*upstreamUsageAccumulator
	byAuthIndex        map[string][]*upstreamUsageAccumulator
	byProvider         map[string][]*upstreamUsageAccumulator
	bySourceKey        map[string][]*upstreamUsageAccumulator
	byHistoricalSource map[upstreamHistoryKey][]*upstreamUsageAccumulator
}

type upstreamHistoryKey struct {
	provider, source string
}

type upstreamUsageSample struct {
	timestamp time.Time
	provider  string
	auth      string
	authIndex string
	sourceKey string
	model     string
	metrics   upstreamUsageRow
}

func (a *App) handleUpstreamUsage(w http.ResponseWriter, r *http.Request) error {
	if err := requireMethod(r, http.MethodGet); err != nil {
		return err
	}
	query := r.URL.Query()
	startValue := strings.TrimSpace(query.Get("start"))
	endValue := strings.TrimSpace(query.Get("end"))
	if startValue == "" || endValue == "" {
		return validationError("start 和 end 为必填项")
	}
	start, err := parseQueryTime(startValue)
	if err != nil {
		return validationError("start 时间格式无效")
	}
	end, err := parseQueryTime(endValue)
	if err != nil {
		return validationError("end 时间格式无效")
	}
	now := time.Now()
	if start.After(now) {
		return validationError("start 不能晚于当前时间")
	}
	if end.After(now) {
		end = now
	}
	if !start.Before(end) {
		return validationError("start 必须早于 end")
	}

	cfg, err := a.loadConfig(r.Context())
	if err != nil {
		return err
	}
	snapshot, err := a.loadUpstreamSectionsSnapshot(r, cfg, false)
	if err != nil {
		return err
	}
	catalog := newUpstreamUsageCatalog(snapshot)
	partial, err := a.populateUpstreamUsage(r.Context(), catalog, start, end, cfg.UsageDetailRetentionDays)
	if err != nil {
		return err
	}
	catalog.finalize()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, upstreamUsageResponse{
		Revision: snapshot.Revision,
		Start:    usageAPITime(start),
		End:      usageAPITime(end),
		Partial:  partial,
		Sections: catalog.rows,
	})
	return nil
}

func (a *App) loadUpstreamSectionsSnapshot(r *http.Request, cfg AppConfig, captureProxies bool) (upstreamSectionsSnapshot, error) {
	native, err := a.loadUpstreamsV8Snapshot(r, cfg, captureProxies)
	if err != nil {
		return upstreamSectionsSnapshot{}, err
	}
	if native != nil {
		sections := make(map[string][]any, len(upstreamSectionNames))
		for _, name := range upstreamSectionNames {
			items, itemErr := upstreamV8Items(native.Groups[upstreamV8Family(name)], name)
			if itemErr != nil {
				return upstreamSectionsSnapshot{}, itemErr
			}
			if items == nil {
				items = []any{}
			}
			sections[name] = items
		}
		return upstreamSectionsSnapshot{
			Sections:   sections,
			Revision:   native.Revision,
			APIVersion: 8,
		}, nil
	}

	_, payload, err := a.keeperRequest(
		r.Context(),
		cfg,
		http.MethodGet,
		"/v0/management/config",
		nil,
		nil,
		time.Duration(cfg.CodexKeeper.CPATimeoutSeconds)*time.Second,
	)
	if err != nil {
		return upstreamSectionsSnapshot{}, err
	}
	var config map[string]json.RawMessage
	if err := json.Unmarshal(payload, &config); err != nil {
		return upstreamSectionsSnapshot{}, validationError("CLIProxyAPI 配置响应不是有效 JSON")
	}
	sections := make(map[string][]any, len(upstreamSectionNames))
	for _, name := range upstreamSectionNames {
		items := []any{}
		raw, ok := config[name]
		if ok && len(raw) > 0 && string(raw) != "null" {
			if err := json.Unmarshal(raw, &items); err != nil {
				return upstreamSectionsSnapshot{}, validationError("CLIProxyAPI 上游配置格式无效：" + name)
			}
			if items == nil {
				items = []any{}
			}
		}
		sections[name] = items
	}
	if captureProxies {
		sources := make([]any, 0, len(sections))
		for _, items := range sections {
			sources = append(sources, items)
		}
		a.rememberProxies(r.Context(), sources...)
	}
	return upstreamSectionsSnapshot{
		Sections:   sections,
		Revision:   upstreamSectionsRevision(sections),
		APIVersion: 0,
	}, nil
}

func upstreamSectionsRevision(sections map[string][]any) string {
	encoded, err := json.Marshal(sections)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func newUpstreamUsageCatalog(snapshot upstreamSectionsSnapshot) *upstreamUsageCatalog {
	catalog := &upstreamUsageCatalog{
		rows:               make(map[string][]upstreamUsageRow, len(upstreamSectionNames)),
		byAuthIndex:        map[string][]*upstreamUsageAccumulator{},
		byProvider:         map[string][]*upstreamUsageAccumulator{},
		bySourceKey:        map[string][]*upstreamUsageAccumulator{},
		byHistoricalSource: make(map[upstreamHistoryKey][]*upstreamUsageAccumulator),
	}
	for _, section := range upstreamSectionNames {
		items := snapshot.Sections[section]
		rows := make([]upstreamUsageRow, len(items))
		for i := range rows {
			rows[i].SourceKeys = []string{}
			rows[i].Trends = []upstreamUsageTrend{}
			rows[i].Models = []upstreamUsageModel{}
			acc := &upstreamUsageAccumulator{
				row:    &rows[i],
				trends: map[string]*upstreamUsageTrend{},
				models: map[string]*upstreamUsageModel{},
			}
			catalog.accumulators = append(catalog.accumulators, acc)
			item, ok := items[i].(map[string]any)
			if !ok || item == nil {
				continue
			}
			sourceKeys := upstreamUsageSourceKeys(section, item)
			rows[i].SourceKeys = sortedUpstreamUsageKeys(sourceKeys)
			acc.cooldownTargets = upstreamCooldownTargetsForItem(section, item, i)
			if len(rows[i].SourceKeys) == 1 {
				rows[i].SourceKey = rows[i].SourceKeys[0]
			}

			authIndexes := map[string]struct{}{}
			addAuthIndex := func(raw any) {
				text, ok := raw.(string)
				if !ok {
					return
				}
				if normalized := normalizeUpstreamUsageAuthIndex(text); normalized != "" {
					authIndexes[normalized] = struct{}{}
				}
			}
			addAuthIndex(item["auth-index"])
			addAuthIndex(item["auth_index"])
			if section == "openai-compatibility" {
				for _, entry := range upstreamUsageObjectList(item["api-key-entries"]) {
					addAuthIndex(entry["auth-index"])
					addAuthIndex(entry["auth_index"])
				}
			} else {
				// V8 rows are flattened per key. Accept a grouped fallback too so
				// legacy/shape-variant fixtures do not silently lose attribution.
				for _, entry := range upstreamUsageObjectList(item["keys"]) {
					addAuthIndex(entry["auth-index"])
					addAuthIndex(entry["auth_index"])
				}
			}
			for index := range authIndexes {
				catalog.byAuthIndex[index] = appendUniqueUpstreamUsageAccumulator(catalog.byAuthIndex[index], acc)
			}
			acc.expectedProvider = upstreamUsageSectionProvider(section, item)
			if section == "openai-compatibility" && acc.expectedProvider != "" {
				catalog.byProvider[acc.expectedProvider] = appendUniqueUpstreamUsageAccumulator(
					catalog.byProvider[acc.expectedProvider], acc,
				)
			}
			// Include indexed peers in collision checks, even though only disabled
			// rows without a live index can receive historical samples.
			acc.disabledUnindexed = len(authIndexes) == 0 && upstreamCooldownItemDisabled(section, item)
			for source := range sourceKeys {
				key := upstreamHistoryKey{acc.expectedProvider, source}
				catalog.byHistoricalSource[key] = append(catalog.byHistoricalSource[key], acc)
			}
			// Hash fallback is limited to unindexed rows. An indexed native row
			// must never collapse a different endpoint that reuses an API key.
			if len(authIndexes) == 0 {
				for sourceKey := range sourceKeys {
					catalog.bySourceKey[sourceKey] = appendUniqueUpstreamUsageAccumulator(catalog.bySourceKey[sourceKey], acc)
				}
			}
		}
		catalog.rows[section] = rows
	}
	return catalog
}

func appendUniqueUpstreamUsageAccumulator(items []*upstreamUsageAccumulator, item *upstreamUsageAccumulator) []*upstreamUsageAccumulator {
	for _, existing := range items {
		if existing == item {
			return items
		}
	}
	return append(items, item)
}

func upstreamUsageObjectList(value any) []map[string]any {
	switch typed := value.(type) {
	case []map[string]any:
		return typed
	case []any:
		out := make([]map[string]any, 0, len(typed))
		for _, item := range typed {
			if object, ok := item.(map[string]any); ok && object != nil {
				out = append(out, object)
			}
		}
		return out
	default:
		return nil
	}
}

func openAICompatibleProviderKey(name string) string {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if normalized == "" {
		return "openai-compatibility"
	}
	if normalized == "openai-compatibility" || strings.HasPrefix(normalized, "openai-compatible-") {
		return normalized
	}
	return "openai-compatible-" + normalized
}

func normalizeUpstreamProvider(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func upstreamUsageSectionProvider(section string, item map[string]any) string {
	var provider string
	switch section {
	case "gemini-api-key":
		provider = "gemini"
	case "interactions-api-key":
		provider = "gemini-interactions"
	case "codex-api-key":
		provider = "codex"
	case "xai-api-key":
		provider = "xai"
	case "meta-api-key":
		provider = "meta"
	case "claude-api-key":
		provider = "claude"
	case "vertex-api-key":
		provider = "vertex"
	case "openai-compatibility":
		provider = openAICompatibleProviderKey(firstUpstreamString(item, "name"))
	}
	return normalizeUpstreamProvider(provider)
}

func normalizeUpstreamUsageAuthIndex(value string) string {
	normalized := strings.TrimSpace(value)
	if normalized == "" || strings.EqualFold(normalized, "unknown") {
		return ""
	}
	return normalized
}

func normalizeUpstreamSourceKey(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func upstreamUsageSourceKeys(section string, item map[string]any) map[string]struct{} {
	keys := map[string]struct{}{}
	add := func(value string) {
		if key := usageSourceKey(&value); key != nil {
			keys[*key] = struct{}{}
		}
	}
	add(firstUpstreamString(item, "api-key", "api_key", "apiKey"))
	for _, entry := range upstreamUsageObjectList(item["keys"]) {
		add(firstUpstreamString(entry, "api-key", "api_key", "apiKey"))
	}
	if section == "openai-compatibility" {
		for _, entry := range upstreamUsageObjectList(item["api-key-entries"]) {
			add(firstUpstreamString(entry, "api-key", "api_key", "apiKey"))
		}
	}
	return keys
}

func (c *upstreamUsageCatalog) hasTargets() bool {
	return len(c.byAuthIndex) > 0 || len(c.byProvider) > 0 || len(c.bySourceKey) > 0
}

func (c *upstreamUsageCatalog) resolve(sample upstreamUsageSample) *upstreamUsageAccumulator {
	if isOAuthUpstreamAuth(sample.auth) {
		return nil
	}
	if authIndex := normalizeUpstreamUsageAuthIndex(sample.authIndex); authIndex != "" {
		refs := c.byAuthIndex[authIndex]
		switch len(refs) {
		case 0:
			return nil
		case 1:
			return refs[0]
		default:
			markUpstreamUsageAmbiguous(refs)
			return nil
		}
	}

	if provider := normalizeUpstreamProvider(sample.provider); provider != "" {
		refs := c.byProvider[provider]
		if len(refs) > 0 {
			if len(refs) == 1 {
				return refs[0]
			}
			markUpstreamUsageAmbiguous(refs)
			return nil
		}
	}

	auth := strings.TrimSpace(sample.auth)
	if auth != "" && isAPIKeyAuth(&auth) {
		if sourceKey := normalizeUpstreamSourceKey(sample.sourceKey); sourceKey != "" {
			refs := c.bySourceKey[sourceKey]
			provider := normalizeUpstreamProvider(sample.provider)
			if provider != "" {
				matched := make([]*upstreamUsageAccumulator, 0, len(refs))
				for _, ref := range refs {
					if ref == nil || ref.expectedProvider == "" || ref.expectedProvider == provider {
						matched = append(matched, ref)
					}
				}
				refs = matched
			}
			if len(refs) == 1 {
				return refs[0]
			}
			if len(refs) > 1 {
				markUpstreamUsageAmbiguous(refs)
			}
		}
	}
	return nil
}

// resolveUsage is only for reporting. Never use a historical identity to
// authorize a cooldown mutation. Core omits auth indexes for disabled groups.
func (c *upstreamUsageCatalog) resolveUsage(sample upstreamUsageSample) *upstreamUsageAccumulator {
	index := normalizeUpstreamUsageAuthIndex(sample.authIndex)
	if index == "" || len(c.byAuthIndex[index]) != 0 {
		return c.resolve(sample)
	}
	if isOAuthUpstreamAuth(sample.auth) {
		return nil
	}
	provider := normalizeUpstreamProvider(sample.provider)
	if provider == "" {
		return nil
	}
	// Keyless OpenAI-compatible groups have only the provider to identify them.
	if rows := c.byProvider[provider]; len(rows) == 1 && rows[0].disabledUnindexed && len(rows[0].row.SourceKeys) == 0 {
		return rows[0]
	}
	if !isAPIKeyAuth(&sample.auth) {
		return nil
	}
	key := upstreamHistoryKey{provider, normalizeUpstreamSourceKey(sample.sourceKey)}
	refs := c.byHistoricalSource[key]
	for _, ref := range refs {
		if ref.disabledUnindexed {
			if len(refs) == 1 {
				return ref
			}
			ref.row.Ambiguous = true
		}
	}
	return nil
}

func isOAuthUpstreamAuth(value string) bool {
	normalized := strings.ToLower(strings.TrimSpace(value))
	normalized = strings.ReplaceAll(normalized, "-", "")
	normalized = strings.ReplaceAll(normalized, "_", "")
	return normalized == "oauth" || normalized == "oauth2"
}

func markUpstreamUsageAmbiguous(refs []*upstreamUsageAccumulator) {
	for _, ref := range refs {
		if ref != nil && ref.row != nil {
			ref.row.Ambiguous = true
		}
	}
}

func (a *upstreamUsageAccumulator) add(sample upstreamUsageSample, trendFilters UsageFilters) {
	if a == nil || a.row == nil {
		return
	}
	metrics := sample.metrics
	a.row.mergeTotals(metrics)

	bucket := usageTrendBucket(trendFilters, sample.timestamp)
	trend := a.trends[bucket]
	if trend == nil {
		trend = &upstreamUsageTrend{Bucket: bucket}
		a.trends[bucket] = trend
	}
	trend.Records += metrics.Records
	trend.FailedRecords += metrics.FailedRecords
	trend.TotalTokens += metrics.TotalTokens
	trend.BaseCostUSD = mathRound(trend.BaseCostUSD+metrics.BaseCostUSD, 8)

	modelName := strings.TrimSpace(sample.model)
	if modelName == "" {
		modelName = "unknown"
	}
	model := a.models[modelName]
	if model == nil {
		model = &upstreamUsageModel{Model: modelName}
		a.models[modelName] = model
	}
	model.Records += metrics.Records
	model.TotalTokens += metrics.TotalTokens
	model.UnpricedRecords += metrics.UnpricedRecords
	model.BaseCostUSD = mathRound(model.BaseCostUSD+metrics.BaseCostUSD, 8)
}

func (c *upstreamUsageCatalog) finalize() {
	for _, acc := range c.accumulators {
		trends := make([]upstreamUsageTrend, 0, len(acc.trends))
		for _, trend := range acc.trends {
			trends = append(trends, *trend)
		}
		sort.Slice(trends, func(i, j int) bool {
			return trends[i].Bucket < trends[j].Bucket
		})
		models := make([]upstreamUsageModel, 0, len(acc.models))
		for _, model := range acc.models {
			models = append(models, *model)
		}
		sort.Slice(models, func(i, j int) bool {
			if models[i].TotalTokens != models[j].TotalTokens {
				return models[i].TotalTokens > models[j].TotalTokens
			}
			if models[i].Records != models[j].Records {
				return models[i].Records > models[j].Records
			}
			return models[i].Model < models[j].Model
		})
		acc.row.Trends = trends
		acc.row.Models = models
		acc.row.BaseCostUSD = mathRound(acc.row.BaseCostUSD, 8)
		acc.row.UncachedInputTokens = maxInt64(acc.row.InputTokens-acc.row.CachedTokens, 0)
		acc.row.CacheHitRate = upstreamUsageRate(acc.row.CachedTokens, acc.row.InputTokens)
		acc.row.SuccessRate = upstreamUsageRate(acc.row.Records-acc.row.FailedRecords, acc.row.Records)
		if acc.row.Records > 0 {
			acc.row.AverageTokensPerRequest = float64(acc.row.TotalTokens) / float64(acc.row.Records)
		}
	}
}

func upstreamUsageRate(numerator, denominator int64) float64 {
	if numerator <= 0 || denominator <= 0 {
		return 0
	}
	rate := float64(numerator) / float64(denominator)
	if rate > 1 {
		return 1
	}
	return rate
}

func maxInt64(value, minimum int64) int64 {
	if value < minimum {
		return minimum
	}
	return value
}

func (c *upstreamUsageCatalog) identifierFilter() (string, []any) {
	authIndexes := sortedUpstreamUsageKeys(c.byAuthIndex)
	providers := sortedUpstreamUsageKeys(c.byProvider)
	sourceKeys := sortedUpstreamUsageKeys(c.bySourceKey)
	if len(authIndexes)+len(providers)+len(sourceKeys) > upstreamUsageFilterParamLimit {
		return "", nil
	}
	parts := make([]string, 0, 3)
	args := make([]any, 0, len(authIndexes)+len(providers)+len(sourceKeys))
	if len(authIndexes) > 0 {
		parts = append(parts, "TRIM(auth_index) IN ("+upstreamUsagePlaceholders(len(authIndexes))+")")
		for _, value := range authIndexes {
			args = append(args, value)
		}
	}
	if len(providers) > 0 {
		parts = append(parts, "LOWER(TRIM(provider)) IN ("+upstreamUsagePlaceholders(len(providers))+")")
		for _, value := range providers {
			args = append(args, value)
		}
	}
	if len(sourceKeys) > 0 {
		parts = append(parts, "(source_key IN ("+upstreamUsagePlaceholders(len(sourceKeys))+") AND LOWER(TRIM(COALESCE(auth, ''))) IN ('apikey', 'api_key', 'api-key'))")
		for _, value := range sourceKeys {
			args = append(args, value)
		}
	}
	return strings.Join(parts, " OR "), args
}

func sortedUpstreamUsageKeys[T any](values map[string]T) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func upstreamUsagePlaceholders(count int) string {
	return strings.TrimSuffix(strings.Repeat("?,", count), ",")
}

type upstreamUsageQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (a *App) populateUpstreamUsage(ctx context.Context, catalog *upstreamUsageCatalog, start, end time.Time, retentionDays int) (bool, error) {
	partial := false
	effectiveStart := start
	if retentionDays > 0 {
		cutoff := time.Now().In(appTimeLocation).AddDate(0, 0, -retentionDays)
		if effectiveStart.Before(cutoff) {
			partial = true
			effectiveStart = cutoff
		}
	}
	if !effectiveStart.Before(end) || !catalog.hasTargets() {
		return partial, nil
	}

	filterSQL, filterArgs := catalog.identifierFilter()
	trendFilters := UsageFilters{Start: &start, End: &end}
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return partial, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var watermark int64
	watermarkErr := tx.QueryRowContext(ctx, `SELECT last_rolled_usage_id FROM upstream_usage_state WHERE id = 1`).Scan(&watermark)
	if watermarkErr != nil && !errors.Is(watermarkErr, sql.ErrNoRows) {
		return partial, watermarkErr
	}
	if errors.Is(watermarkErr, sql.ErrNoRows) {
		// Without rollup state, raw rows are the only consistent source.
		if err := walkUpstreamUsageRaw(ctx, tx, catalog, upstreamUsageRawQuery{
			start: effectiveStart, end: end, filterSQL: filterSQL, filterArgs: filterArgs,
		}, trendFilters); err != nil {
			return partial, err
		}
		if err := tx.Commit(); err != nil {
			return partial, err
		}
		committed = true
		return partial, nil
	}

	fullStart, leftBoundary := usageFullHourStart(&effectiveStart)
	fullEnd, rightBoundary := usageFullHourEnd(&end)
	if fullStart == nil || fullEnd == nil || !fullStart.Before(*fullEnd) {
		if err := walkUpstreamUsageRaw(ctx, tx, catalog, upstreamUsageRawQuery{
			start: effectiveStart, end: end, filterSQL: filterSQL, filterArgs: filterArgs,
		}, trendFilters); err != nil {
			return partial, err
		}
	} else {
		if err := walkUpstreamUsageRollups(ctx, tx, catalog, *fullStart, *fullEnd, filterSQL, filterArgs, trendFilters); err != nil {
			return partial, err
		}
		if err := walkUpstreamUsageRaw(ctx, tx, catalog, upstreamUsageRawQuery{
			start: *fullStart, end: *fullEnd, minID: &watermark, filterSQL: filterSQL, filterArgs: filterArgs,
		}, trendFilters); err != nil {
			return partial, err
		}
		if leftBoundary && effectiveStart.Before(*fullStart) {
			if err := walkUpstreamUsageRaw(ctx, tx, catalog, upstreamUsageRawQuery{
				start: effectiveStart, end: *fullStart, filterSQL: filterSQL, filterArgs: filterArgs,
			}, trendFilters); err != nil {
				return partial, err
			}
		}
		if rightBoundary && fullEnd.Before(end) {
			if err := walkUpstreamUsageRaw(ctx, tx, catalog, upstreamUsageRawQuery{
				start: *fullEnd, end: end, filterSQL: filterSQL, filterArgs: filterArgs,
			}, trendFilters); err != nil {
				return partial, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return partial, err
	}
	committed = true
	return partial, nil
}

type upstreamUsageRawQuery struct {
	start      time.Time
	end        time.Time
	minID      *int64
	filterSQL  string
	filterArgs []any
}

func walkUpstreamUsageRaw(ctx context.Context, queryer upstreamUsageQueryer, catalog *upstreamUsageCatalog, query upstreamUsageRawQuery, trendFilters UsageFilters) error {
	clauses := []string{"timestamp >= ?", "timestamp < ?"}
	args := []any{dbTime(query.start), dbTime(query.end)}
	orderBy := ""
	if query.minID != nil {
		// Keep the incremental tail on the primary-key range so SQLite does
		// not fall back to scanning the whole timestamp range to find new rows.
		clauses = []string{"id > ?", "timestamp >= ?", "timestamp < ?"}
		args = []any{*query.minID, dbTime(query.start), dbTime(query.end)}
		orderBy = " ORDER BY id"
	}
	if query.filterSQL != "" {
		clauses = append(clauses, "("+query.filterSQL+")")
		args = append(args, query.filterArgs...)
	}
	rows, err := queryer.QueryContext(ctx, `SELECT `+upstreamUsageRawColumns+` FROM usage_records WHERE `+strings.Join(clauses, " AND ")+orderBy, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		_, sample, err := scanUpstreamUsageSample(rows)
		if err != nil {
			return err
		}
		if accumulator := catalog.resolveUsage(sample); accumulator != nil {
			accumulator.add(sample, trendFilters)
		}
	}
	return rows.Err()
}

func scanUpstreamUsageSample(rows *sql.Rows) (int64, upstreamUsageSample, error) {
	var id int64
	var timestamp string
	var provider, model, auth, authIndex, sourceKey sql.NullString
	var failed, unpriced bool
	var baseCostUSD float64
	var record UsageRecord
	if err := rows.Scan(
		&id, &timestamp, &provider, &model, &auth, &authIndex, &sourceKey,
		&failed, &record.InputTokens, &record.OutputTokens, &record.CachedTokens,
		&record.CacheReadTokens, &record.CacheCreationTokens, &record.ReasoningTokens,
		&record.TotalTokens, &baseCostUSD, &unpriced,
	); err != nil {
		return 0, upstreamUsageSample{}, err
	}
	timestamp = strings.TrimSpace(timestamp)
	parsed, ok := parseDBTime(timestamp)
	if !ok {
		return 0, upstreamUsageSample{}, fmt.Errorf("invalid usage timestamp %q", timestamp)
	}
	record.Timestamp = parsed
	record.Provider = nullableString(provider)
	record.Model = nullableString(model)
	record.Failed = failed
	record.Unpriced = unpriced
	record.BaseCostUSD = baseCostUSD
	return id, upstreamUsageSample{
		timestamp: parsed,
		provider:  strings.TrimSpace(provider.String),
		auth:      strings.TrimSpace(auth.String),
		authIndex: strings.TrimSpace(authIndex.String),
		sourceKey: strings.TrimSpace(sourceKey.String),
		model:     strings.TrimSpace(model.String),
		metrics:   upstreamUsageRecordMetrics(record),
	}, nil
}

func walkUpstreamUsageRollups(ctx context.Context, queryer upstreamUsageQueryer, catalog *upstreamUsageCatalog, start, end time.Time, filterSQL string, filterArgs []any, trendFilters UsageFilters) error {
	clauses := []string{"bucket_start >= ?", "bucket_start < ?"}
	args := []any{dbTime(start), dbTime(end)}
	if filterSQL != "" {
		clauses = append(clauses, "("+filterSQL+")")
		args = append(args, filterArgs...)
	}
	rows, err := queryer.QueryContext(ctx, `
		SELECT CAST(bucket_start AS TEXT), provider, auth, auth_index, source_key, model,
		       record_count, failed_count, input_tokens, output_tokens, cached_tokens,
		       reasoning_tokens, total_tokens, base_cost_usd, unpriced_records
		FROM upstream_usage_hourly
		WHERE `+strings.Join(clauses, " AND "), args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var bucket string
		var provider, auth, authIndex, sourceKey, model sql.NullString
		var metrics upstreamUsageRow
		if err := rows.Scan(
			&bucket, &provider, &auth, &authIndex, &sourceKey, &model,
			&metrics.Records, &metrics.FailedRecords, &metrics.InputTokens,
			&metrics.OutputTokens, &metrics.CachedTokens, &metrics.ReasoningTokens,
			&metrics.TotalTokens, &metrics.BaseCostUSD, &metrics.UnpricedRecords,
		); err != nil {
			return err
		}
		timestamp, _ := parseDBTime(bucket)
		sample := upstreamUsageSample{
			timestamp: timestamp,
			provider:  provider.String,
			auth:      auth.String,
			authIndex: authIndex.String,
			sourceKey: sourceKey.String,
			model:     model.String,
			metrics:   metrics,
		}
		if accumulator := catalog.resolveUsage(sample); accumulator != nil {
			accumulator.add(sample, trendFilters)
		}
	}
	return rows.Err()
}
