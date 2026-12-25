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
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var usageEmailPattern = regexp.MustCompile(`(?i)[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`)

type UsageFilters struct {
	Scope             string
	Start             *time.Time
	End               *time.Time
	UserID            *int
	UsageUsername     *string
	APIKeyDescription *string
	Model             *string
	SourceKey         *string
	SourceKeys        []string
	Endpoint          *string
	Failed            *bool
	RequestID         *string
	UserTagID         *int
	ResourceTagID     *int
	UserTagName       string
	ResourceTagName   string

	tagFilterResolved bool
	tagUsernames      []string
	tagSourceKeys     []string
	tagAuthIndexes    []string
	tagSourceValues   []string
	resourceTagRaw    bool
}

type UsageRecord struct {
	CPAMetadataJSON     string
	ID                  int
	Timestamp           time.Time
	UsageUsername       *string
	APIKeyDescription   *string
	Provider            *string
	Model               *string
	ReasoningEffort     *string
	RequestServiceTier  *string
	Endpoint            *string
	Source              *string
	SourceAccount       *string
	RequestID           *string
	Auth                *string
	AuthIndex           *string
	LatencyMS           *float64
	TTFTMS              *float64
	Failed              bool
	InputTokens         int
	OutputTokens        int
	CachedTokens        int
	CacheReadTokens     int
	CacheCreationTokens int
	ReasoningTokens     int
	TotalTokens         int
	CostUSD             float64
	BaseCostUSD         float64
	QuotaMultiplier     float64
	Unpriced            bool
	CostStored          bool
	BaseCostStored      bool
	DedupeKey           string
	RawJSON             string
}

func usageAPITime(value time.Time) string {
	return apiDateTime(value)
}

func usageAPITimePtr(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := usageAPITime(*value)
	return &formatted
}

type usageAccessScope struct {
	UserID   int
	Username string
	IsAdmin  bool
}

type usageRedactionOptions struct {
	MaskSource    bool
	MaskAuthIndex bool
}

func (a *App) handleUsage(w http.ResponseWriter, r *http.Request) error {
	user, err := a.readyUser(r.Context(), r)
	if err != nil {
		return err
	}
	parts := splitPath(r.URL.Path, "/api/usage/")
	if len(parts) == 0 {
		return notFoundError("Not Found")
	}
	filters, err := parseUsageFilters(r)
	if err != nil {
		return err
	}
	switch parts[0] {
	case "billing":
		if len(parts) == 2 && parts[1] == "reprice" {
			if !user.HasPermission(permissionInsightsBillingReprice) {
				return forbiddenError(permissionRequiredMessage(permissionInsightsBillingReprice))
			}
			return a.handleUsageRepricing(w, r, user, filters)
		}
		if !user.HasPermission(permissionInsightsBillingRead) {
			return forbiddenError(permissionRequiredMessage(permissionInsightsBillingRead))
		}
		if err := requireMethod(r, http.MethodGet); err != nil {
			return err
		}
		if len(parts) == 2 && parts[1] == "export" {
			return a.exportUsageBilling(w, r, filters)
		}
		if len(parts) != 1 {
			return notFoundError("Not Found")
		}
		return a.usageBilling(w, r, filters)
	case "summary":
		if err := requireMethod(r, http.MethodGet); err != nil {
			return err
		}
		return a.usageSummary(w, r, filters, user)
	case "trends":
		if err := requireMethod(r, http.MethodGet); err != nil {
			return err
		}
		return a.usageTrends(w, r, filters, user)
	case "rankings":
		if err := requireMethod(r, http.MethodGet); err != nil {
			return err
		}
		return a.usageRankings(w, r, filters, user)
	case "distributions":
		if err := requireMethod(r, http.MethodGet); err != nil {
			return err
		}
		return a.usageDistributions(w, r, filters, user)
	case "observability":
		if err := requireMethod(r, http.MethodGet); err != nil {
			return err
		}
		return a.usageObservability(w, r, filters, user)
	case "overview":
		if err := requireMethod(r, http.MethodGet); err != nil {
			return err
		}
		return a.usageOverview(w, r, filters, user)
	case "records":
		if err := requireMethod(r, http.MethodGet); err != nil {
			return err
		}
		if len(parts) == 2 {
			id, err := parseIntPath(parts[1])
			if err != nil {
				return err
			}
			return a.usageRecordDetail(w, r, id, user)
		}
		return a.usageRecords(w, r, filters, user)
	case "options":
		if err := requireMethod(r, http.MethodGet); err != nil {
			return err
		}
		return a.usageOptions(w, r, filters, user)
	default:
		return notFoundError("Not Found")
	}
}

func parseUsageFilters(r *http.Request) (UsageFilters, error) {
	query := r.URL.Query()
	filters := UsageFilters{Scope: query.Get("scope")}
	if filters.Scope != "" && filters.Scope != "admin" && filters.Scope != "account" {
		return filters, validationError("scope 参数无效")
	}
	if value := strings.TrimSpace(query.Get("start")); value != "" {
		parsed, err := parseQueryTime(value)
		if err != nil {
			return filters, validationError("start 时间格式无效")
		}
		filters.Start = &parsed
	}
	if value := strings.TrimSpace(query.Get("end")); value != "" {
		parsed, err := parseQueryTime(value)
		if err != nil {
			return filters, validationError("end 时间格式无效")
		}
		filters.End = &parsed
	}
	if value := strings.TrimSpace(query.Get("user_id")); value != "" {
		id, err := strconv.Atoi(value)
		if err != nil {
			return filters, validationError("user_id 参数无效")
		}
		filters.UserID = &id
	}
	filters.APIKeyDescription = stringPtrFromQuery(query.Get("api_key_description"))
	filters.Model = stringPtrFromQuery(query.Get("model"))
	filters.SourceKey = stringPtrFromQuery(query.Get("source_key"))
	filters.SourceKeys = splitUsageSourceKeys(filters.SourceKey)
	filters.Endpoint = stringPtrFromQuery(query.Get("endpoint"))
	filters.RequestID = stringPtrFromQuery(query.Get("request_id"))
	for _, field := range []struct {
		name   string
		target **int
	}{{"user_tag_id", &filters.UserTagID}, {"resource_tag_id", &filters.ResourceTagID}} {
		value := strings.TrimSpace(query.Get(field.name))
		if value == "" {
			continue
		}
		id, err := strconv.Atoi(value)
		if err != nil || id < 1 {
			return filters, validationError(field.name + " 参数无效")
		}
		*field.target = &id
	}
	if value := strings.TrimSpace(query.Get("failed")); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return filters, validationError("failed 参数无效")
		}
		filters.Failed = &parsed
	}
	return filters, nil
}

func parseQueryTime(value string) (time.Time, error) {
	if parsed, ok := parseInputTime(value); ok {
		return parsed, nil
	}
	return time.Parse(time.RFC3339, value)
}

func stringPtrFromQuery(value string) *string {
	normalized := strings.TrimSpace(value)
	if normalized == "" {
		return nil
	}
	return &normalized
}

func splitUsageSourceKeys(value *string) []string {
	if value == nil {
		return nil
	}
	seen := map[string]bool{}
	keys := []string{}
	for _, raw := range strings.Split(*value, ",") {
		key := strings.ToLower(strings.TrimSpace(raw))
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		keys = append(keys, key)
		if len(keys) >= 200 {
			break
		}
	}
	sort.Strings(keys)
	return keys
}

func effectiveUsageSourceKeys(filters UsageFilters) []string {
	if len(filters.SourceKeys) > 0 {
		return filters.SourceKeys
	}
	return splitUsageSourceKeys(filters.SourceKey)
}

func defaultTodayRange() (time.Time, time.Time) {
	return defaultTodayRangeAt(time.Now())
}

func defaultTodayRangeAt(now time.Time) (time.Time, time.Time) {
	localNow := now.In(appTimeLocation)
	start := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, appTimeLocation)
	return start, localNow
}

func normalizedUsageFilters(filters UsageFilters) (UsageFilters, error) {
	return normalizedUsageFiltersAt(filters, time.Now())
}

func normalizedUsageFiltersAt(filters UsageFilters, now time.Time) (UsageFilters, error) {
	if filters.Start != nil && filters.Start.After(now) {
		return filters, validationError("start 不能晚于当前时间")
	}
	if filters.End != nil && filters.End.After(now) {
		end := now
		filters.End = &end
	}
	if filters.Start != nil && filters.End != nil && !filters.Start.Before(*filters.End) {
		return filters, validationError("start 必须早于 end")
	}
	if filters.Start == nil || filters.End == nil {
		start, end := defaultTodayRangeAt(now)
		if filters.Start == nil {
			filters.Start = &start
		}
		if filters.End == nil {
			filters.End = &end
		}
	}
	if filters.Start.After(*filters.End) {
		return filters, validationError("start 必须早于 end")
	}
	return filters, nil
}

func accessScope(user *AuthUser, requested string) usageAccessScope {
	return accessScopeWithPermission(user, requested, permissionInsightsUsageRead)
}

func accessScopeWithPermission(user *AuthUser, requested string, permission string) usageAccessScope {
	return accessScopeWithAnyPermission(user, requested, permission)
}

func accessScopeWithAnyPermission(user *AuthUser, requested string, permissions ...string) usageAccessScope {
	globalAllowed := false
	if requested == "admin" {
		for _, permission := range permissions {
			if user.HasPermission(permission) {
				globalAllowed = true
				break
			}
		}
	}
	accountScoped := requested == "account" || !globalAllowed
	return usageAccessScope{
		UserID:   user.ID,
		Username: user.Username,
		IsAdmin:  !accountScoped,
	}
}

func (a *App) scopedFilters(ctx context.Context, filters UsageFilters, scope usageAccessScope) (UsageFilters, error) {
	if !scope.IsAdmin {
		filters.UsageUsername = &scope.Username
		filters.UserID = &scope.UserID
		filters.SourceKey = nil
		filters.SourceKeys = nil
		clearUsageTagFilters(&filters)
		return filters, nil
	}
	if filters.UserID != nil && filters.UsageUsername == nil {
		user, err := a.getUser(ctx, *filters.UserID)
		if err != nil {
			return filters, nil
		}
		filters.UsageUsername = &user.Username
	}
	return a.resolveUsageTagFilters(ctx, filters)
}

func (a *App) usageSummary(w http.ResponseWriter, r *http.Request, filters UsageFilters, user *AuthUser) error {
	scope := accessScope(user, filters.Scope)
	normalized, err := normalizedUsageFilters(filters)
	if err != nil {
		return err
	}
	scoped, err := a.scopedFilters(r.Context(), normalized, scope)
	if err != nil {
		return err
	}
	aggregate, err := a.buildUsageAggregate(r.Context(), scoped, usageAggregateSummary, nil)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, aggregate.summaryResponse())
	return nil
}

func (a *App) usageTrends(w http.ResponseWriter, r *http.Request, filters UsageFilters, user *AuthUser) error {
	scope := accessScope(user, filters.Scope)
	normalized, err := normalizedUsageFilters(filters)
	if err != nil {
		return err
	}
	scoped, err := a.scopedFilters(r.Context(), normalized, scope)
	if err != nil {
		return err
	}
	aggregate, err := a.buildUsageAggregate(r.Context(), scoped, usageAggregateTrends, nil)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, aggregate.trendResponse())
	return nil
}

func (a *App) usageRankings(w http.ResponseWriter, r *http.Request, filters UsageFilters, user *AuthUser) error {
	groupBy := r.URL.Query().Get("group_by")
	if groupBy == "" || groupBy == "api_key" {
		groupBy = "api_key_description"
	}
	if groupBy != "api_key_description" && groupBy != "model" && groupBy != "user" {
		return validationError("group_by 参数无效")
	}
	scope := accessScope(user, filters.Scope)
	if !scope.IsAdmin && groupBy == "user" {
		writeJSON(w, http.StatusOK, map[string]any{"group_by": "user", "items": []any{}})
		return nil
	}
	normalized, err := normalizedUsageFilters(filters)
	if err != nil {
		return err
	}
	scoped, err := a.scopedFilters(r.Context(), normalized, scope)
	if err != nil {
		return err
	}
	users, err := a.userLookup(r.Context(), scope)
	if err != nil {
		return err
	}
	aggregate, err := a.buildUsageAggregate(r.Context(), scoped, usageAggregateRankings, users)
	if err != nil {
		return err
	}
	groups := aggregate.apiKeys
	if groupBy == "model" {
		groups = aggregate.models
	} else if groupBy == "user" {
		groups = aggregate.usersByKey
	}
	writeJSON(w, http.StatusOK, usageRankingResponse(groupBy, groups))
	return nil
}

func (a *App) usageDistributions(w http.ResponseWriter, r *http.Request, filters UsageFilters, user *AuthUser) error {
	scope := accessScope(user, filters.Scope)
	normalized, err := normalizedUsageFilters(filters)
	if err != nil {
		return err
	}
	scoped, err := a.scopedFilters(r.Context(), normalized, scope)
	if err != nil {
		return err
	}
	aggregate, err := a.buildUsageAggregate(r.Context(), scoped, usageAggregateDistributions, nil)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, aggregate.distributionsResponse())
	return nil
}

func (a *App) usageOverview(w http.ResponseWriter, r *http.Request, filters UsageFilters, user *AuthUser) error {
	scope := accessScope(user, filters.Scope)
	normalized, err := normalizedUsageFilters(filters)
	if err != nil {
		return err
	}
	scoped, err := a.scopedFilters(r.Context(), normalized, scope)
	if err != nil {
		return err
	}
	users, err := a.userLookup(r.Context(), scope)
	if err != nil {
		return err
	}
	response, err := a.usageOverviewAggregates(r.Context(), scoped, scope, users)
	if err != nil {
		return err
	}
	includeOptions := true
	if raw := strings.TrimSpace(r.URL.Query().Get("include_options")); raw != "" {
		includeOptions, err = strconv.ParseBool(raw)
		if err != nil {
			return validationError("include_options 参数无效")
		}
	}
	if includeOptions {
		optionsFilters := UsageFilters{Scope: filters.Scope, Start: scoped.Start, End: scoped.End}
		options, err := a.usageOptionsResponse(r.Context(), user, optionsFilters)
		if err != nil {
			return err
		}
		response["options"] = options
	}
	writeJSON(w, http.StatusOK, response)
	return nil
}

func (a *App) usageRecords(w http.ResponseWriter, r *http.Request, filters UsageFilters, user *AuthUser) error {
	scope := accessScopeWithPermission(user, filters.Scope, permissionInsightsRecordsRead)
	normalized, err := normalizedUsageFilters(filters)
	if err != nil {
		return err
	}
	scoped, err := a.scopedFilters(r.Context(), normalized, scope)
	if err != nil {
		return err
	}
	page := parsePositiveInt(r.URL.Query().Get("page"), 1)
	pageSize := parsePositiveInt(r.URL.Query().Get("page_size"), 50)
	if pageSize > 200 {
		pageSize = 200
	}
	includeTotal := true
	if raw := strings.TrimSpace(r.URL.Query().Get("include_total")); raw != "" {
		includeTotal, err = strconv.ParseBool(raw)
		if err != nil {
			return validationError("include_total 参数无效")
		}
	}
	total := 0
	if includeTotal {
		total, err = a.countUsageRecords(r.Context(), scoped)
		if err != nil {
			return err
		}
	}
	records, err := a.pagedUsageRecords(r.Context(), scoped, page, pageSize)
	if err != nil {
		return err
	}
	users, err := a.userLookup(r.Context(), scope)
	if err != nil {
		return err
	}
	items := make([]map[string]any, 0, len(records))
	redaction := usageRedactionOptions{MaskAuthIndex: !scope.IsAdmin}
	for _, record := range records {
		items = append(items, listItemFromRecord(record, users, redaction))
	}
	response := map[string]any{
		"items":     items,
		"page":      page,
		"page_size": pageSize,
		"start":     usageAPITimePtr(scoped.Start),
		"end":       usageAPITimePtr(scoped.End),
	}
	if includeTotal {
		response["total"] = total
	}
	writeJSON(w, http.StatusOK, response)
	return nil
}

func (a *App) usageRecordDetail(w http.ResponseWriter, r *http.Request, recordID int, user *AuthUser) error {
	scope := accessScopeWithPermission(user, r.URL.Query().Get("scope"), permissionInsightsRecordsRead)
	record, err := a.getUsageRecord(r.Context(), recordID)
	if err != nil {
		return err
	}
	if !scope.IsAdmin && (record.UsageUsername == nil || *record.UsageUsername != scope.Username) {
		return notFoundError("usage 记录不存在")
	}
	users, err := a.userLookup(r.Context(), scope)
	if err != nil {
		return err
	}
	redaction := usageRedactionOptions{MaskSource: !scope.IsAdmin, MaskAuthIndex: !scope.IsAdmin}
	item := listItemFromRecord(record, users, redaction)
	item["raw_json"] = redactedRawJSON(record.RawJSON, usageRecordAuth(record), redaction)
	writeJSON(w, http.StatusOK, item)
	return nil
}

func (a *App) usageOptions(w http.ResponseWriter, r *http.Request, filters UsageFilters, user *AuthUser) error {
	optionsFilters, err := usageOptionFilters(filters)
	if err != nil {
		return err
	}
	scope := accessScopeWithAnyPermission(user, optionsFilters.Scope,
		permissionInsightsUsageRead, permissionInsightsBillingRead, permissionInsightsRecordsRead)
	response, err := a.usageOptionsResponseWithScope(r.Context(), scope, optionsFilters)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, response)
	return nil
}

func usageOptionFilters(filters UsageFilters) (UsageFilters, error) {
	return normalizedUsageFilters(UsageFilters{
		Scope: filters.Scope,
		Start: filters.Start,
		End:   filters.End,
	})
}

func (a *App) usageOptionsResponse(ctx context.Context, user *AuthUser, filters UsageFilters) (map[string]any, error) {
	scope := accessScope(user, filters.Scope)
	return a.usageOptionsResponseWithScope(ctx, scope, filters)
}

func (a *App) usageOptionsResponseWithScope(ctx context.Context, scope usageAccessScope, filters UsageFilters) (map[string]any, error) {
	scoped, err := a.scopedFilters(ctx, filters, scope)
	if err != nil {
		return nil, err
	}
	cacheKey := fmt.Sprintf("admin=%t|user=%d|username=%s|start=%v|end=%v", scope.IsAdmin, scope.UserID, scope.Username, dbTimePtr(scoped.Start), dbTimePtr(scoped.End))
	cached, err := a.cachedUsageOptions(ctx, cacheKey, func(ctx context.Context) (map[string]any, error) {
		return a.loadUsageOptionsResponse(ctx, scope, scoped)
	})
	if err != nil {
		return nil, err
	}
	response := make(map[string]any, len(cached)+2)
	for key, value := range cached {
		response[key] = value
	}
	if err := a.attachUsageTagOptions(ctx, scope, response); err != nil {
		return nil, err
	}
	return response, nil
}

func (a *App) loadUsageOptionsResponse(ctx context.Context, scope usageAccessScope, scoped UsageFilters) (map[string]any, error) {
	where, args := usageWhere(scoped)
	users := []map[string]any{}
	distinctStrings := func(column string) ([]string, error) {
		valueSet := map[string]bool{}
		rows, err := a.db.QueryContext(ctx, fmt.Sprintf(`SELECT DISTINCT %s FROM usage_records %s AND %s IS NOT NULL`, column, where, column), args...)
		if err != nil {
			return nil, err
		}
		var values []string
		for rows.Next() {
			var value sql.NullString
			if err := rows.Scan(&value); err != nil {
				return nil, err
			}
			if value.Valid && strings.TrimSpace(value.String) != "" {
				valueSet[value.String] = true
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		rollupFilters := scoped
		rollupFilters.Start, _ = usageFullHourStart(scoped.Start)
		rollupFilters.End, _ = usageFullHourEnd(scoped.End)
		rollupWhere, rollupArgs := usageRollupWhere(rollupFilters)
		rollupRows, err := a.db.QueryContext(ctx, fmt.Sprintf(`SELECT DISTINCT %s FROM usage_hourly_rollups %s AND %s <> ''`, column, rollupWhere, column), rollupArgs...)
		if err != nil {
			return nil, err
		}
		defer rollupRows.Close()
		for rollupRows.Next() {
			var value string
			if err := rollupRows.Scan(&value); err != nil {
				return nil, err
			}
			if strings.TrimSpace(value) != "" {
				valueSet[value] = true
			}
		}
		if err := rollupRows.Err(); err != nil {
			return nil, err
		}
		values = values[:0]
		for value := range valueSet {
			values = append(values, value)
		}
		sort.Strings(values)
		return values, nil
	}
	distinctSourceOptions := func() ([]map[string]string, error) {
		type sourceOption struct {
			Key   string
			Label string
		}
		values := map[string]sourceOption{}
		addSource := func(sourceKey, source, auth sql.NullString) {
			sourceValue := strings.TrimSpace(source.String)
			if !source.Valid || sourceValue == "" {
				return
			}
			record := UsageRecord{Source: &sourceValue}
			if auth.Valid {
				record.Auth = &auth.String
			}
			displaySource := redactedUsageSource(record.Source, usageRecordAuth(record), usageRedactionOptions{})
			key := strings.TrimSpace(sourceKey.String)
			if displaySource == nil || !sourceKey.Valid || key == "" {
				return
			}
			existing, ok := values[key]
			if !ok || (existing.Label == sourceValue && *displaySource != sourceValue) {
				values[key] = sourceOption{Key: key, Label: *displaySource}
			}
		}

		rows, err := a.db.QueryContext(ctx, `SELECT DISTINCT source_key, source, auth FROM usage_records `+where+` AND source_key IS NOT NULL AND source IS NOT NULL`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var sourceKey, source, auth sql.NullString
			if err := rows.Scan(&sourceKey, &source, &auth); err != nil {
				_ = rows.Close()
				return nil, err
			}
			addSource(sourceKey, source, auth)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}

		rollupFilters := scoped
		rollupFilters.Start, _ = usageFullHourStart(scoped.Start)
		rollupFilters.End, _ = usageFullHourEnd(scoped.End)
		rollupWhere, rollupArgs := usageRollupWhere(rollupFilters)
		rollupRows, err := a.db.QueryContext(ctx, `SELECT DISTINCT source_key, source, auth FROM usage_hourly_rollups `+rollupWhere+` AND source_key <> '' AND source <> ''`, rollupArgs...)
		if err != nil {
			return nil, err
		}
		for rollupRows.Next() {
			var sourceKey, source, auth string
			if err := rollupRows.Scan(&sourceKey, &source, &auth); err != nil {
				_ = rollupRows.Close()
				return nil, err
			}
			addSource(
				sql.NullString{String: sourceKey, Valid: true},
				sql.NullString{String: source, Valid: true},
				sql.NullString{String: auth, Valid: auth != ""},
			)
		}
		if err := rollupRows.Err(); err != nil {
			_ = rollupRows.Close()
			return nil, err
		}
		if err := rollupRows.Close(); err != nil {
			return nil, err
		}

		options := make([]sourceOption, 0, len(values))
		for _, option := range values {
			options = append(options, option)
		}
		sort.Slice(options, func(i, j int) bool {
			if options[i].Label == options[j].Label {
				return options[i].Key < options[j].Key
			}
			return options[i].Label < options[j].Label
		})
		sources := make([]map[string]string, 0, len(options))
		for _, option := range options {
			sources = append(sources, map[string]string{
				"key":   option.Key,
				"label": option.Label,
			})
		}
		return sources, nil
	}
	if scope.IsAdmin {
		usernames, err := distinctStrings("usage_username")
		if err != nil {
			return nil, err
		}
		userLookup, err := a.userLookup(ctx, scope)
		if err != nil {
			return nil, err
		}
		for _, username := range usernames {
			if info, ok := userLookup[username]; ok {
				id := info.ID
				users = append(users, rankingItem(strconv.Itoa(id), info.Name, 0, 0, 0, 0, &id, nil))
			}
		}
	}
	models, err := distinctStrings("model")
	if err != nil {
		return nil, err
	}
	sources := []map[string]string{}
	if scope.IsAdmin {
		sources, err = distinctSourceOptions()
		if err != nil {
			return nil, err
		}
	}
	endpoints, err := distinctStrings("endpoint")
	if err != nil {
		return nil, err
	}
	descriptions, err := distinctStrings("api_key_description")
	if err != nil {
		return nil, err
	}
	descriptionItems := make([]map[string]any, 0, len(descriptions))
	for _, description := range descriptions {
		value := description
		descriptionItems = append(descriptionItems, rankingItem(value, value, 0, 0, 0, 0, nil, &value))
	}
	return map[string]any{
		"users":                users,
		"api_key_descriptions": descriptionItems,
		"models":               models,
		"sources":              sources,
		"endpoints":            endpoints,
	}, nil
}

func parsePositiveInt(value string, fallback int) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed < 1 {
		return fallback
	}
	return parsed
}

func (a *App) countUsageRecords(ctx context.Context, filters UsageFilters) (int, error) {
	where, args := usageWhere(filters)
	var total int
	err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM usage_records `+where, args...).Scan(&total)
	return total, err
}

func (a *App) pagedUsageRecords(ctx context.Context, filters UsageFilters, page, pageSize int) ([]UsageRecord, error) {
	where, args := usageWhere(filters)
	args = append(args, pageSize, (page-1)*pageSize)
	rows, err := a.db.QueryContext(ctx, `SELECT id, CAST(timestamp AS TEXT), usage_username, api_key_description, provider, model, reasoning_effort, request_service_tier, endpoint, source,
		NULL, request_id, auth, auth_index, latency_ms, ttft_ms, failed, input_tokens, output_tokens, cached_tokens,
		cache_read_tokens, cache_creation_tokens, reasoning_tokens, total_tokens, cost_usd, base_cost_usd, quota_multiplier, unpriced, '', '', cpa_metadata_json FROM usage_records `+where+` ORDER BY timestamp DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanUsageRecords(rows)
}

func (a *App) getUsageRecord(ctx context.Context, id int) (UsageRecord, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT id, CAST(timestamp AS TEXT), usage_username, api_key_description, provider, model, reasoning_effort, request_service_tier, endpoint, source,
		source_account, request_id, auth, auth_index, latency_ms, ttft_ms, failed, input_tokens, output_tokens, cached_tokens,
		cache_read_tokens, cache_creation_tokens, reasoning_tokens, total_tokens, cost_usd, base_cost_usd, quota_multiplier, unpriced, dedupe_key, raw_json, cpa_metadata_json FROM usage_records WHERE id = ?`, id)
	if err != nil {
		return UsageRecord{}, err
	}
	defer rows.Close()
	records, err := scanUsageRecords(rows)
	if err != nil {
		return UsageRecord{}, err
	}
	if len(records) == 0 {
		return UsageRecord{}, notFoundError("usage 记录不存在")
	}
	return records[0], nil
}

func usageWhere(filters UsageFilters) (string, []any) {
	clauses := []string{"1 = 1"}
	args := []any{}
	if filters.Start != nil {
		clauses = append(clauses, "timestamp >= ?")
		args = append(args, dbTime(*filters.Start))
	}
	if filters.End != nil {
		clauses = append(clauses, "timestamp < ?")
		args = append(args, dbTime(*filters.End))
	}
	if filters.UsageUsername != nil {
		clauses = append(clauses, "usage_username = ?")
		args = append(args, *filters.UsageUsername)
	}
	if filters.APIKeyDescription != nil {
		clauses = append(clauses, "api_key_description = ?")
		args = append(args, *filters.APIKeyDescription)
	}
	if filters.Model != nil {
		clauses = append(clauses, "model = ?")
		args = append(args, *filters.Model)
	}
	if sourceKeys := effectiveUsageSourceKeys(filters); len(sourceKeys) > 0 {
		clauses = append(clauses, "source_key IN ("+usagePlaceholders(len(sourceKeys))+")")
		for _, key := range sourceKeys {
			args = append(args, key)
		}
	}
	if filters.Endpoint != nil {
		clauses = append(clauses, "endpoint = ?")
		args = append(args, *filters.Endpoint)
	}
	if filters.Failed != nil {
		clauses = append(clauses, "failed = ?")
		args = append(args, *filters.Failed)
	}
	if filters.RequestID != nil {
		clauses = append(clauses, "LOWER(request_id) LIKE LOWER(?)")
		args = append(args, "%"+*filters.RequestID+"%")
	}
	clauses, args = appendUsageTagWhere(clauses, args, filters)
	return "WHERE " + strings.Join(clauses, " AND "), args
}

func scanUsageRecords(rows *sql.Rows) ([]UsageRecord, error) {
	var records []UsageRecord
	for rows.Next() {
		var record UsageRecord
		var timestamp, usageUsername, description, provider, model, reasoningEffort, requestServiceTier, endpoint, source, sourceAccount, requestID, auth, authIndex, latency sql.NullString
		var latencyFloat, ttftFloat, baseCost sql.NullFloat64
		if err := rows.Scan(&record.ID, &timestamp, &usageUsername, &description, &provider, &model, &reasoningEffort, &requestServiceTier, &endpoint, &source, &sourceAccount, &requestID, &auth, &authIndex, &latencyFloat, &ttftFloat, &record.Failed, &record.InputTokens, &record.OutputTokens, &record.CachedTokens, &record.CacheReadTokens, &record.CacheCreationTokens, &record.ReasoningTokens, &record.TotalTokens, &record.CostUSD, &baseCost, &record.QuotaMultiplier, &record.Unpriced, &record.DedupeKey, &record.RawJSON, &record.CPAMetadataJSON); err != nil {
			return nil, err
		}
		_ = latency
		if parsed, ok := parseDBTime(timestamp.String); ok {
			record.Timestamp = parsed
		}
		record.UsageUsername = nullableString(usageUsername)
		record.APIKeyDescription = nullableString(description)
		record.Provider = nullableString(provider)
		record.Model = nullableString(model)
		record.ReasoningEffort = nullableString(reasoningEffort)
		record.RequestServiceTier = nullableString(requestServiceTier)
		record.Endpoint = nullableString(endpoint)
		record.Source = nullableString(source)
		record.SourceAccount = nullableString(sourceAccount)
		record.RequestID = nullableString(requestID)
		record.Auth = nullableString(auth)
		record.AuthIndex = nullableString(authIndex)
		record.LatencyMS = nullableFloat(latencyFloat)
		record.TTFTMS = nullableFloat(ttftFloat)
		record.CostStored = true
		record.BaseCostStored = true
		record.BaseCostUSD = record.CostUSD
		if baseCost.Valid {
			record.BaseCostUSD = baseCost.Float64
		}
		records = append(records, record)
	}
	return records, rows.Err()
}

type userInfo struct {
	ID       int
	Username string
	Name     string
}

func (a *App) userLookup(ctx context.Context, scope usageAccessScope) (map[string]userInfo, error) {
	if !scope.IsAdmin {
		return map[string]userInfo{
			scope.Username: {ID: scope.UserID, Username: scope.Username, Name: scope.Username},
		}, nil
	}
	return a.cachedAdminUserLookup(ctx)
}

func (a *App) loadAdminUserLookup(ctx context.Context) (map[string]userInfo, error) {
	users, err := a.allUsers(ctx)
	if err != nil {
		return nil, err
	}
	lookup := map[string]userInfo{}
	for _, user := range users {
		name := displayUserName(user)
		if user.DisabledAt != nil {
			name += " (已禁用)"
		}
		lookup[user.Username] = userInfo{ID: user.ID, Username: user.Username, Name: name}
	}
	return lookup, nil
}

func listItemFromRecord(record UsageRecord, users map[string]userInfo, redaction usageRedactionOptions) map[string]any {
	amount, unpriced := recordCost(record, nil)
	tier, evidence := cpaServiceTier(record)
	userID := (*int)(nil)
	userLabel := "未绑定"
	if record.UsageUsername != nil {
		if info, ok := users[*record.UsageUsername]; ok {
			id := info.ID
			userID = &id
			userLabel = info.Name
		} else {
			userLabel = *record.UsageUsername
		}
	}
	authIndex := record.AuthIndex
	if authIndex == nil {
		authIndex = rawJSONStringField(record.RawJSON, "auth_index")
	}
	authIndex = redactedAuthIndex(authIndex, redaction)
	auth := usageRecordAuth(record)
	return map[string]any{
		"id":                     record.ID,
		"timestamp":              usageAPITime(record.Timestamp),
		"api_key_description":    record.APIKeyDescription,
		"user_id":                userID,
		"user_label":             userLabel,
		"provider":               record.Provider,
		"model":                  record.Model,
		"reasoning_effort":       record.ReasoningEffort,
		"request_service_tier":   record.RequestServiceTier,
		"effective_service_tier": tier,
		"billing_service_tier":   cpaBillingTier(record, tier),
		"service_tier_evidence":  evidence,
		"cpa":                    cpaUsageDetails(record, redaction),
		"endpoint":               record.Endpoint,
		"source":                 redactedUsageSource(record.Source, auth, redaction),
		"request_id":             record.RequestID,
		"auth_index":             authIndex,
		"auth":                   auth,
		"latency_ms":             record.LatencyMS,
		"ttft_ms":                record.TTFTMS,
		"failed":                 record.Failed,
		"failure_status_code":    usageFailureStatusCode(record),
		"input_tokens":           record.InputTokens,
		"output_tokens":          record.OutputTokens,
		"cached_tokens":          record.CachedTokens,
		"cache_read_tokens":      record.CacheReadTokens,
		"cache_creation_tokens":  record.CacheCreationTokens,
		"reasoning_tokens":       record.ReasoningTokens,
		"total_tokens":           record.TotalTokens,
		"estimated_cost_usd":     amount,
		"unpriced":               unpriced,
	}
}

func usageFailureStatusCode(record UsageRecord) *int {
	if !record.Failed {
		return nil
	}
	for _, raw := range []string{record.CPAMetadataJSON, record.RawJSON} {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		var payload map[string]any
		if json.Unmarshal([]byte(raw), &payload) != nil {
			continue
		}
		if failure, ok := payload["fail"].(map[string]any); ok {
			if code := validFailureStatusCode(failure["status_code"]); code != nil {
				return code
			}
			if code := validFailureStatusCode(failure["statusCode"]); code != nil {
				return code
			}
		}
		if code := validFailureStatusCode(payload["status_code"]); code != nil {
			return code
		}
		if code := validFailureStatusCode(payload["statusCode"]); code != nil {
			return code
		}
	}
	return nil
}

func validFailureStatusCode(value any) *int {
	var code int
	switch typed := value.(type) {
	case float64:
		if typed < 400 || typed > 599 || typed != float64(int(typed)) {
			return nil
		}
		code = int(typed)
	case int:
		code = typed
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err != nil {
			return nil
		}
		code = parsed
	default:
		return nil
	}
	if code < 400 || code > 599 {
		return nil
	}
	return &code
}

func usageSummaryFromRecords(filters UsageFilters, records []UsageRecord, prices map[[2]string]ModelPrice) map[string]any {
	failed := 0
	input, output, cached, reasoning, total := 0, 0, 0, 0, 0
	cacheHit := 0
	zeroToken := 0
	estimated := 0.0
	unpriced := 0
	ttftTotal := 0.0
	ttftCount := 0
	for _, record := range records {
		if record.Failed {
			failed++
		}
		input += usageAggregateInputTokens(record)
		output += record.OutputTokens
		cached += record.CachedTokens
		cacheHit += usageCacheHitTokens(record)
		reasoning += record.ReasoningTokens
		recordTotal := usageAggregateTotalTokens(record)
		total += recordTotal
		if recordTotal == 0 {
			zeroToken++
		}
		amount, isUnpriced := recordCost(record, prices)
		estimated = mathRound(estimated+amount, 8)
		if isUnpriced {
			unpriced++
		}
		if record.TTFTMS != nil && *record.TTFTMS > 0 {
			ttftTotal += *record.TTFTMS
			ttftCount++
		}
	}
	if filters.Start == nil || filters.End == nil {
		start, end := defaultTodayRange()
		filters.Start = &start
		filters.End = &end
	}
	return map[string]any{
		"start":              usageAPITimePtr(filters.Start),
		"end":                usageAPITimePtr(filters.End),
		"total_records":      len(records),
		"failed_records":     failed,
		"success_records":    len(records) - failed,
		"input_tokens":       input,
		"output_tokens":      output,
		"cached_tokens":      cached,
		"cache_hit_tokens":   cacheHit,
		"reasoning_tokens":   reasoning,
		"total_tokens":       total,
		"zero_token_records": zeroToken,
		"estimated_cost_usd": estimated,
		"unpriced_records":   unpriced,
		"average_ttft_ms":    averageTTFTMS(ttftTotal, ttftCount),
	}
}

func averageTTFTMS(total float64, count int) *float64 {
	if count == 0 {
		return nil
	}
	average := mathRound(total/float64(count), 2)
	return &average
}

func trendPointsFromRecords(filters UsageFilters, records []UsageRecord, prices map[[2]string]ModelPrice) []map[string]any {
	buckets := map[string][]UsageRecord{}
	duration := 24 * time.Hour
	if filters.Start != nil && filters.End != nil {
		duration = filters.End.Sub(*filters.Start)
	}
	for _, record := range records {
		timestamp := record.Timestamp.In(appTimeLocation)
		bucket := timestamp.Format("2006-01-02")
		if duration <= 48*time.Hour {
			bucket = timestamp.Format("2006-01-02 15:00")
		}
		buckets[bucket] = append(buckets[bucket], record)
	}
	keys := make([]string, 0, len(buckets))
	for key := range buckets {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	points := make([]map[string]any, 0, len(keys))
	for _, key := range keys {
		group := buckets[key]
		failed, tokens, cost := 0, 0, 0.0
		for _, record := range group {
			if record.Failed {
				failed++
			}
			tokens += usageAggregateTotalTokens(record)
			amount, _ := recordCost(record, prices)
			cost = mathRound(cost+amount, 8)
		}
		points = append(points, map[string]any{
			"bucket":             key,
			"records":            len(group),
			"failed_records":     failed,
			"total_tokens":       tokens,
			"estimated_cost_usd": cost,
		})
	}
	return points
}

func rankingFromRecords(records []UsageRecord, prices map[[2]string]ModelPrice, groupBy string, users map[string]userInfo) map[string]any {
	grouped := map[string][]UsageRecord{}
	labels := map[string]string{}
	userIDs := map[string]*int{}
	descriptions := map[string]*string{}
	for _, record := range records {
		key := ""
		label := ""
		switch groupBy {
		case "model":
			model := valueOr(record.Model, "unknown")
			key = model
			label = model
		case "user":
			if record.UsageUsername == nil {
				continue
			}
			info, ok := users[*record.UsageUsername]
			if !ok {
				key = *record.UsageUsername
				label = *record.UsageUsername
			} else {
				key = strconv.Itoa(info.ID)
				label = info.Name
				id := info.ID
				userIDs[key] = &id
			}
		default:
			description := ""
			if record.APIKeyDescription != nil {
				description = strings.TrimSpace(*record.APIKeyDescription)
			}
			key = description
			if key == "" {
				key = "unlabeled"
				label = "未设置 KEY 描述"
			} else {
				label = description
				value := description
				descriptions[key] = &value
			}
		}
		grouped[key] = append(grouped[key], record)
		labels[key] = label
	}
	items := make([]map[string]any, 0, len(grouped))
	for key, group := range grouped {
		failed, tokens, cost := 0, 0, 0.0
		for _, record := range group {
			if record.Failed {
				failed++
			}
			tokens += usageAggregateTotalTokens(record)
			amount, _ := recordCost(record, prices)
			cost = mathRound(cost+amount, 8)
		}
		items = append(items, rankingItem(key, labels[key], len(group), failed, tokens, cost, userIDs[key], descriptions[key]))
	}
	sort.Slice(items, func(i, j int) bool {
		leftTokens := items[i]["total_tokens"].(int)
		rightTokens := items[j]["total_tokens"].(int)
		if leftTokens == rightTokens {
			return items[i]["records"].(int) > items[j]["records"].(int)
		}
		return leftTokens > rightTokens
	})
	if len(items) > 20 {
		items = items[:20]
	}
	return map[string]any{"group_by": groupBy, "items": items}
}

func rankingItem(key, label string, records, failed, tokens int, cost float64, userID *int, description *string) map[string]any {
	return map[string]any{
		"key":                 key,
		"label":               label,
		"records":             records,
		"failed_records":      failed,
		"total_tokens":        tokens,
		"estimated_cost_usd":  cost,
		"user_id":             userID,
		"api_key_description": description,
	}
}

func distributionsFromRecords(records []UsageRecord, prices map[[2]string]ModelPrice) map[string]any {
	return map[string]any{
		"providers": distributionItems(records, prices, func(record UsageRecord) string { return valueOr(record.Provider, "unknown") }),
		"models":    distributionItems(records, prices, func(record UsageRecord) string { return valueOr(record.Model, "unknown") }),
		"endpoints": distributionItems(records, prices, func(record UsageRecord) string { return valueOr(record.Endpoint, "unknown") }),
	}
}

func distributionItems(records []UsageRecord, prices map[[2]string]ModelPrice, keyFn func(UsageRecord) string) []map[string]any {
	grouped := map[string][]UsageRecord{}
	for _, record := range records {
		key := keyFn(record)
		grouped[key] = append(grouped[key], record)
	}
	items := make([]map[string]any, 0, len(grouped))
	for key, group := range grouped {
		tokens, cost := 0, 0.0
		for _, record := range group {
			tokens += usageAggregateTotalTokens(record)
			amount, _ := recordCost(record, prices)
			cost = mathRound(cost+amount, 8)
		}
		items = append(items, map[string]any{
			"key":                key,
			"label":              key,
			"records":            len(group),
			"total_tokens":       tokens,
			"estimated_cost_usd": cost,
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i]["records"].(int) > items[j]["records"].(int) })
	if len(items) > 20 {
		items = items[:20]
	}
	return items
}

func valueOr(value *string, fallback string) string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return fallback
	}
	return *value
}

func rawJSONStringField(rawJSON, fieldName string) *string {
	var payload map[string]any
	if json.Unmarshal([]byte(rawJSON), &payload) != nil {
		return nil
	}
	return usageJSONFieldString(payload, fieldName)
}

func usageJSONFieldString(payload map[string]any, fieldName string) *string {
	value, ok := payload[fieldName]
	if !ok || value == nil {
		return nil
	}
	switch typed := value.(type) {
	case string:
		normalized := strings.TrimSpace(typed)
		if normalized == "" {
			return nil
		}
		return &normalized
	case float64:
		text := strconv.FormatFloat(typed, 'f', -1, 64)
		return &text
	case bool:
		text := strconv.FormatBool(typed)
		return &text
	default:
		return nil
	}
}

func sourceAccountFromUsageSource(source *string) *string {
	if source == nil {
		return nil
	}
	if match := usageEmailPattern.FindString(*source); match != "" {
		normalized := strings.ToLower(strings.TrimSpace(match))
		return &normalized
	}
	return nil
}

func authIndexFromUsagePayload(parsed any) *string {
	return toString(findFirst(parsed, "auth_index", "authIndex", "index", "auth_name", "authName", "account_id", "accountId"))
}

func usageRecordAuth(record UsageRecord) *string {
	auth := rawJSONStringField(record.RawJSON, "auth_type")
	if auth == nil {
		auth = record.Auth
	}
	return auth
}

func redactedUsageSource(source *string, authType *string, redaction usageRedactionOptions) *string {
	if source == nil {
		return nil
	}
	if !redaction.MaskSource && !isAPIKeyAuth(authType) {
		return source
	}
	masked := maskSecret(source)
	return &masked
}

func usageSourceKey(source *string) *string {
	if source == nil {
		return nil
	}
	normalized := strings.TrimSpace(*source)
	if normalized == "" {
		return nil
	}
	sum := sha256.Sum256([]byte(normalized))
	key := hex.EncodeToString(sum[:])
	return &key
}

func redactedAuthIndex(authIndex *string, redaction usageRedactionOptions) *string {
	if authIndex == nil || !redaction.MaskAuthIndex {
		return authIndex
	}
	masked := maskSecret(authIndex)
	return &masked
}

func isAPIKeyAuth(authType *string) bool {
	if authType == nil {
		return false
	}
	normalized := strings.ToLower(strings.TrimSpace(*authType))
	normalized = strings.ReplaceAll(normalized, "-", "")
	normalized = strings.ReplaceAll(normalized, "_", "")
	return normalized == "apikey"
}

func redactedRawJSON(rawJSON string, authType *string, redaction usageRedactionOptions) any {
	var payload any
	if err := json.Unmarshal([]byte(rawJSON), &payload); err != nil {
		value := rawJSON
		return maskSecret(&value)
	}
	return redactJSON(payload, authType, redaction)
}

func redactJSON(value any, inheritedAuthType *string, redaction usageRedactionOptions) any {
	switch typed := value.(type) {
	case map[string]any:
		result := map[string]any{}
		authType := jsonStringField(typed, "auth_type")
		if authType == nil {
			authType = jsonStringField(typed, "authType")
		}
		if authType == nil {
			authType = jsonStringField(typed, "auth")
		}
		if authType == nil {
			authType = inheritedAuthType
		}
		for key, child := range typed {
			if shouldRedactJSONField(key, authType, redaction) {
				if child == nil {
					result[key] = nil
				} else {
					text := fmt.Sprint(child)
					result[key] = maskSecret(&text)
				}
			} else {
				result[key] = redactJSON(child, authType, redaction)
			}
		}
		return result
	case []any:
		result := make([]any, 0, len(typed))
		for _, child := range typed {
			result = append(result, redactJSON(child, inheritedAuthType, redaction))
		}
		return result
	default:
		return value
	}
}

func jsonStringField(payload map[string]any, fieldName string) *string {
	value, ok := payload[fieldName]
	if !ok || value == nil {
		return nil
	}
	text := strings.TrimSpace(fmt.Sprint(value))
	if text == "" {
		return nil
	}
	return &text
}

func shouldRedactJSONField(key string, authType *string, redaction usageRedactionOptions) bool {
	lower := strings.ToLower(key)
	if (redaction.MaskSource || isAPIKeyAuth(authType)) && lower == "source" {
		return true
	}
	if redaction.MaskAuthIndex && (lower == "auth_index" || lower == "authindex") {
		return true
	}
	return strings.Contains(lower, "api_key") ||
		strings.Contains(lower, "apikey") ||
		strings.Contains(lower, "authorization") ||
		strings.Contains(lower, "bearer") ||
		strings.Contains(lower, "cookie") ||
		strings.Contains(lower, "key") ||
		strings.Contains(lower, "password") ||
		strings.Contains(lower, "secret") ||
		strings.Contains(lower, "token")
}

func (a *App) saveUsageMessage(ctx context.Context, raw []byte) (UsageRecord, bool, error) {
	normalized, err := normalizeUsage(raw)
	if err != nil {
		return UsageRecord{}, false, err
	}
	usageUsername, description, err := a.usageOwnerSnapshot(ctx, normalized.APIKeyHash)
	if err != nil {
		return UsageRecord{}, false, err
	}
	now := dbTime(time.Now())
	sourceKey := usageSourceKey(normalized.Source)
	prices, err := a.priceMap(ctx)
	if err != nil {
		return UsageRecord{}, false, err
	}
	baseCostUSD, costUSD, quotaMultiplier, unpriced := calculateRecordPricing(usageRecordFromNormalized(normalized), prices)
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return UsageRecord{}, false, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	// Serialize allocation/commit of usage IDs with the rollup watermark. PostgreSQL
	// sequences are not commit ordered; without this lock a late commit could be skipped.
	if tx.ForUpdate() != "" {
		var stateID int
		if err := tx.QueryRowContext(ctx, "SELECT id FROM usage_rollup_state WHERE id = 1"+tx.ForUpdate()).Scan(&stateID); err != nil {
			return UsageRecord{}, false, err
		}
	}
	dedupResult, err := tx.ExecContext(ctx, `
		INSERT INTO usage_ingest_dedup (dedupe_key, usage_timestamp, first_seen_at)
		VALUES (?, ?, ?) ON CONFLICT DO NOTHING
	`, normalized.DedupeKey, dbTime(normalized.Timestamp), now)
	if err != nil {
		return UsageRecord{}, false, err
	}
	dedupInserted, err := dedupResult.RowsAffected()
	if err != nil {
		return UsageRecord{}, false, err
	}
	if dedupInserted == 0 {
		if err := tx.Commit(); err != nil {
			return UsageRecord{}, false, err
		}
		committed = true
		record, getErr := a.usageRecordByDedupe(ctx, normalized.DedupeKey)
		if getErr != nil {
			var appErr *AppError
			if errors.As(getErr, &appErr) && appErr.Code == "not_found" {
				return UsageRecord{}, false, nil
			}
			return UsageRecord{}, false, getErr
		}
		if err := a.applyQuotaCharge(ctx, record); err != nil {
			return UsageRecord{}, false, err
		}
		return record, false, nil
	}

	result, err := tx.InsertContext(ctx, `
		INSERT INTO usage_records (
			created_at, timestamp, usage_username, api_key_description, provider, model, endpoint,
			reasoning_effort, request_service_tier, source, source_key, source_account, request_id, auth, auth_index, latency_ms, ttft_ms, failed, input_tokens, output_tokens,
			cached_tokens, cache_read_tokens, cache_creation_tokens, reasoning_tokens, total_tokens,
			cost_usd, base_cost_usd, quota_multiplier, unpriced, dedupe_key, raw_json, cpa_metadata_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, now, dbTime(normalized.Timestamp), usageUsername, description, normalized.Provider, normalized.Model, normalized.Endpoint, normalized.ReasoningEffort, normalized.RequestServiceTier, normalized.Source, sourceKey, normalized.SourceAccount, normalized.RequestID, normalized.Auth, normalized.AuthIndex, normalized.LatencyMS, normalized.TTFTMS, normalized.Failed, normalized.InputTokens, normalized.OutputTokens, normalized.CachedTokens, normalized.CacheReadTokens, normalized.CacheCreationTokens, normalized.ReasoningTokens, normalized.TotalTokens, costUSD, baseCostUSD, quotaMultiplier, unpriced, normalized.DedupeKey, normalized.RawJSON, normalized.CPAMetadataJSON)
	if err != nil {
		return UsageRecord{}, false, err
	}
	id, _ := result.LastInsertId()
	if _, err := tx.ExecContext(ctx, `UPDATE usage_ingest_dedup SET usage_record_id = ? WHERE dedupe_key = ?`, id, normalized.DedupeKey); err != nil {
		return UsageRecord{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return UsageRecord{}, false, err
	}
	committed = true
	a.invalidateUsageOptions()
	record, err := a.getUsageRecord(ctx, int(id))
	if err != nil {
		return UsageRecord{}, false, err
	}
	if err := a.applyQuotaCharge(ctx, record); err != nil {
		return UsageRecord{}, false, err
	}
	return record, true, nil
}

func (a *App) usageRecordByDedupe(ctx context.Context, dedupeKey string) (UsageRecord, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT id, CAST(timestamp AS TEXT), usage_username, api_key_description, provider, model, reasoning_effort, request_service_tier, endpoint, source,
		source_account, request_id, auth, auth_index, latency_ms, ttft_ms, failed, input_tokens, output_tokens, cached_tokens,
		cache_read_tokens, cache_creation_tokens, reasoning_tokens, total_tokens, cost_usd, base_cost_usd, quota_multiplier, unpriced, dedupe_key, raw_json, cpa_metadata_json FROM usage_records WHERE dedupe_key = ?`, dedupeKey)
	if err != nil {
		return UsageRecord{}, err
	}
	defer rows.Close()
	records, err := scanUsageRecords(rows)
	if err != nil {
		return UsageRecord{}, err
	}
	if len(records) == 0 {
		return UsageRecord{}, notFoundError("usage 记录不存在")
	}
	return records[0], nil
}

type normalizedUsage struct {
	CPAMetadataJSON     string
	Timestamp           time.Time
	APIKeyHash          string
	Provider            *string
	Model               *string
	Endpoint            *string
	Source              *string
	SourceAccount       *string
	RequestID           *string
	Auth                *string
	AuthIndex           *string
	LatencyMS           *float64
	ReasoningEffort     *string
	RequestServiceTier  *string
	TTFTMS              *float64
	Failed              bool
	InputTokens         int
	OutputTokens        int
	CachedTokens        int
	CacheReadTokens     int
	CacheCreationTokens int
	ReasoningTokens     int
	TotalTokens         int
	DedupeKey           string
	RawJSON             string
}

func usageRecordFromNormalized(normalized normalizedUsage) UsageRecord {
	// Keep the original event for the explicit-zero check in cpamcPriceSplit.
	var raw string
	if normalized.CacheReadTokens == 0 && normalized.CachedTokens > 0 && normalized.CPAMetadataJSON != "{}" {
		raw = normalized.RawJSON
	}
	return UsageRecord{
		RawJSON:             raw,
		CPAMetadataJSON:     normalized.CPAMetadataJSON,
		Timestamp:           normalized.Timestamp,
		Provider:            normalized.Provider,
		Model:               normalized.Model,
		RequestServiceTier:  normalized.RequestServiceTier,
		Failed:              normalized.Failed,
		InputTokens:         normalized.InputTokens,
		OutputTokens:        normalized.OutputTokens,
		CachedTokens:        normalized.CachedTokens,
		CacheReadTokens:     normalized.CacheReadTokens,
		CacheCreationTokens: normalized.CacheCreationTokens,
		ReasoningTokens:     normalized.ReasoningTokens,
		TotalTokens:         normalized.TotalTokens,
	}
}

func normalizeUsage(raw []byte) (normalizedUsage, error) {
	var parsed any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		parsed = map[string]any{"message": string(raw)}
	}
	canonical, err := json.Marshal(parsed)
	if err != nil {
		return normalizedUsage{}, err
	}
	apiKey := toString(findFirst(parsed, "api_key", "apiKey", "apikey", "key"))
	if apiKey == nil {
		unknown := "unknown"
		apiKey = &unknown
	}
	input := usageToken(parsed, "input_tokens", "prompt_tokens", "promptTokens", "input")
	output := usageToken(parsed, "output_tokens", "completion_tokens", "completionTokens", "output")
	cached := usageToken(parsed, "cached_tokens", "cached_input_tokens", "cached")
	cacheRead := usageToken(parsed, "cache_read_tokens", "cache_read_input_tokens")
	cacheCreation := usageToken(parsed, "cache_creation_tokens", "cache_creation_input_tokens")
	reasoning := usageToken(parsed, "reasoning_tokens", "reasoning")
	total := usageToken(parsed, "total_tokens", "totalTokens", "total")
	if total == 0 {
		total = input + output
		if total == 0 {
			total = cached + reasoning
		}
	}
	source := toString(findFirst(parsed, "source", "origin"))
	sum := sha256.Sum256(canonical)
	return normalizedUsage{
		CPAMetadataJSON:     cpaUsageMetadataJSON(parsed, true),
		Timestamp:           parseUsageTimestamp(findFirst(parsed, "timestamp", "time", "created_at", "createdAt", "request_time")),
		APIKeyHash:          hashAPIKey(*apiKey),
		Provider:            toString(findFirst(parsed, "provider", "provider_name")),
		Model:               usageDisplayModel(parsed),
		Endpoint:            toString(findFirst(parsed, "endpoint", "path", "route")),
		Source:              source,
		SourceAccount:       sourceAccountFromUsageSource(source),
		RequestID:           toString(findFirst(parsed, "request_id", "requestId", "id")),
		Auth:                authLabel(parsed),
		AuthIndex:           authIndexFromUsagePayload(parsed),
		LatencyMS:           toFloat(findFirst(parsed, "latency_ms", "latency", "duration_ms", "duration")),
		ReasoningEffort:     toString(findFirst(parsed, "reasoning_effort", "reasoningEffort")),
		RequestServiceTier:  toString(findFirst(parsed, "request_service_tier", "requestServiceTier", "service_tier", "serviceTier")),
		TTFTMS:              toPositiveFloat(findFirst(parsed, "ttft_ms", "ttftMs")),
		Failed:              isUsageFailed(parsed),
		InputTokens:         input,
		OutputTokens:        output,
		CachedTokens:        cached,
		CacheReadTokens:     cacheRead,
		CacheCreationTokens: cacheCreation,
		ReasoningTokens:     reasoning,
		TotalTokens:         total,
		DedupeKey:           "raw:" + hex.EncodeToString(sum[:]),
		RawJSON:             string(canonical),
	}, nil
}

// usageDisplayModel returns the client-visible model identifier used by the
// dashboard and pricing table. CLIProxyAPI reports the resolved upstream model
// in model and the requested, user-facing model in alias.
func usageDisplayModel(value any) *string {
	if root, ok := value.(map[string]any); ok {
		for _, key := range []string{"alias", "model_alias", "modelAlias"} {
			if alias := toString(root[key]); alias != nil {
				return alias
			}
		}
	}
	return toString(findFirst(value, "model", "model_name"))
}

func usageToken(value any, keys ...string) int {
	if root, ok := value.(map[string]any); ok {
		if tokens, ok := root["tokens"].(map[string]any); ok {
			for _, key := range keys {
				if token, exists := tokens[key]; exists {
					switch token.(type) {
					case float64, string, bool:
						return toInt(token)
					}
				}
			}
		}
	}
	return toInt(findFirst(value, keys...))
}

func (a *App) usageOwnerSnapshot(ctx context.Context, apiKeyHash string) (*string, *string, error) {
	var userID int
	var description sql.NullString
	err := a.db.QueryRowContext(ctx, `SELECT user_id, description FROM user_api_keys WHERE api_key_hash = ?`, apiKeyHash).Scan(&userID, &description)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var username string
	err = a.db.QueryRowContext(ctx, `SELECT username FROM users WHERE id = ?`, userID).Scan(&username)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nullableString(description), nil
	}
	if err != nil {
		return nil, nil, err
	}
	return &username, nullableString(description), nil
}

func findFirst(value any, keys ...string) any {
	keySet := map[string]bool{}
	for _, key := range keys {
		keySet[strings.ToLower(key)] = true
	}
	var walk func(any) any
	walk = func(current any) any {
		switch typed := current.(type) {
		case map[string]any:
			for _, key := range keys {
				if value, ok := typed[key]; ok {
					return value
				}
			}
			for key, child := range typed {
				if keySet[strings.ToLower(key)] {
					return child
				}
				if found := walk(child); found != nil {
					return found
				}
			}
		case []any:
			for _, child := range typed {
				if found := walk(child); found != nil {
					return found
				}
			}
		}
		return nil
	}
	return walk(value)
}

func toString(value any) *string {
	switch typed := value.(type) {
	case string:
		normalized := strings.TrimSpace(typed)
		if normalized == "" {
			return nil
		}
		return &normalized
	case float64:
		text := strconv.FormatFloat(typed, 'f', -1, 64)
		return &text
	case bool:
		text := strconv.FormatBool(typed)
		return &text
	default:
		return nil
	}
}

func toFloat(value any) *float64 {
	switch typed := value.(type) {
	case float64:
		return &typed
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		if err == nil {
			return &parsed
		}
	}
	return nil
}

func toPositiveFloat(value any) *float64 {
	parsed := toFloat(value)
	if parsed == nil || *parsed <= 0 {
		return nil
	}
	return parsed
}

func toInt(value any) int {
	switch typed := value.(type) {
	case float64:
		if typed < 0 {
			return 0
		}
		return int(typed)
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		if err == nil && parsed > 0 {
			return int(parsed)
		}
	case bool:
		if typed {
			return 1
		}
	}
	return 0
}

func parseUsageTimestamp(value any) time.Time {
	switch typed := value.(type) {
	case float64:
		seconds := typed
		if typed > 10_000_000_000 {
			seconds = typed / 1000
		}
		return time.Unix(int64(seconds), 0).In(appTimeLocation)
	case string:
		if parsed, ok := parseInputTime(typed); ok {
			return parsed
		}
	}
	return time.Now().In(appTimeLocation)
}

func authLabel(value any) *string {
	if authType := toString(findFirst(value, "auth_type")); authType != nil {
		return authType
	}
	return toString(findFirst(value, "auth", "authentication"))
}

func isUsageFailed(value any) bool {
	failed := findFirst(value, "failed", "is_failed", "error")
	switch typed := failed.(type) {
	case bool:
		return typed
	case string:
		normalized := strings.ToLower(strings.TrimSpace(typed))
		return normalized == "true" || normalized == "1" || normalized == "yes" || normalized == "failed" || normalized == "error"
	default:
		if failed != nil {
			return true
		}
	}
	success := findFirst(value, "success", "ok")
	if typed, ok := success.(bool); ok {
		return !typed
	}
	status := toInt(findFirst(value, "status", "status_code", "statusCode"))
	return status >= 400
}
