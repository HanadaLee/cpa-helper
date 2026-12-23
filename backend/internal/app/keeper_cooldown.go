package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	maxKeeperCooldownRules            = 32
	maxKeeperCooldownKeywords         = 32
	maxKeeperCooldownKeywordRunes     = 128
	maxKeeperCooldownDescriptionRunes = 200
	keeperCooldownEventBuffer         = 512
	keeperCooldownRetryInterval       = 5 * time.Second
)

// KeeperCooldownRule pauses the whole credential when an upstream failure
// matches both its HTTP status code and at least one keyword.
type KeeperCooldownRule struct {
	StatusCode      int      `json:"status_code"`
	Keywords        []string `json:"keywords"`
	DurationMinutes int      `json:"duration_minutes"`
	Description     string   `json:"description"`
}

type keeperCooldownEvent struct {
	AuthName   string
	AuthIndex  string
	StatusCode int
	RuleIndex  int
	Rule       KeeperCooldownRule
	Keyword    string
}

type keeperCooldownState struct {
	AuthName          string
	AuthIndex         string
	RuleOrder         int
	RuleDescription   string
	MatchedStatusCode int
	MatchedKeyword    string
	StartedAt         time.Time
	CooldownUntil     time.Time
	Applied           bool
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

type keeperUsageFailure struct {
	AuthName   string
	AuthIndex  string
	Provider   string
	Auth       string
	SourceKey  string
	StatusCode int
	MatchText  string
}

type keeperCooldownTarget struct {
	Name     string
	Disabled bool
}

type KeeperCooldownRunner struct {
	app              *App
	events           chan keeperCooldownEvent
	upstreamEvents   chan upstreamCooldownEvent
	mu               sync.Mutex
	cancel           context.CancelFunc
	done             chan struct{}
	lastRestoreError map[string]string
}

func normalizeKeeperCooldownRules(rules []KeeperCooldownRule) []KeeperCooldownRule {
	normalized := make([]KeeperCooldownRule, 0, min(len(rules), maxKeeperCooldownRules))
	for _, rule := range rules {
		value, ok := normalizeKeeperCooldownRule(rule)
		if !ok {
			continue
		}
		normalized = append(normalized, value)
		if len(normalized) >= maxKeeperCooldownRules {
			break
		}
	}
	return normalized
}

func normalizeKeeperCooldownRule(rule KeeperCooldownRule) (KeeperCooldownRule, bool) {
	if rule.StatusCode < 400 || rule.StatusCode > 599 {
		return KeeperCooldownRule{}, false
	}
	if rule.DurationMinutes < 1 || rule.DurationMinutes > maxCreditLeadMinutes {
		return KeeperCooldownRule{}, false
	}
	description := strings.TrimSpace(rule.Description)
	if utf8.RuneCountInString(description) > maxKeeperCooldownDescriptionRunes {
		return KeeperCooldownRule{}, false
	}
	keywords := make([]string, 0, min(len(rule.Keywords), maxKeeperCooldownKeywords))
	seen := make(map[string]struct{}, len(rule.Keywords))
	for _, raw := range rule.Keywords {
		keyword := strings.TrimSpace(raw)
		if keyword == "" || utf8.RuneCountInString(keyword) > maxKeeperCooldownKeywordRunes {
			return KeeperCooldownRule{}, false
		}
		key := strings.ToLower(keyword)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		keywords = append(keywords, keyword)
		if len(keywords) > maxKeeperCooldownKeywords {
			return KeeperCooldownRule{}, false
		}
	}
	if len(keywords) == 0 {
		return KeeperCooldownRule{}, false
	}
	return KeeperCooldownRule{
		StatusCode:      rule.StatusCode,
		Keywords:        keywords,
		DurationMinutes: rule.DurationMinutes,
		Description:     description,
	}, true
}

func validateKeeperCooldownRules(rules []KeeperCooldownRule) ([]KeeperCooldownRule, error) {
	if len(rules) > maxKeeperCooldownRules {
		return nil, validationError(fmt.Sprintf("冷却规则不能超过 %d 条", maxKeeperCooldownRules))
	}
	normalized := make([]KeeperCooldownRule, 0, len(rules))
	for index, rule := range rules {
		value, ok := normalizeKeeperCooldownRule(rule)
		if !ok {
			return nil, validationError(fmt.Sprintf(
				"第 %d 条冷却规则无效：错误码需为 400-599，持续时间为 1-%d 分钟，至少填写一个关键词，关键词最多 %d 个且每个不超过 %d 字，描述不超过 %d 字",
				index+1, maxCreditLeadMinutes, maxKeeperCooldownKeywords, maxKeeperCooldownKeywordRunes, maxKeeperCooldownDescriptionRunes,
			))
		}
		normalized = append(normalized, value)
	}
	return normalized, nil
}

func keeperCooldownRuleLabel(rule KeeperCooldownRule) string {
	if description := strings.TrimSpace(rule.Description); description != "" {
		return description
	}
	return fmt.Sprintf("HTTP %d · %dm", rule.StatusCode, rule.DurationMinutes)
}

func keeperUsageString(value any) string {
	text := toString(value)
	if text == nil {
		return ""
	}
	return strings.TrimSpace(*text)
}

func parseKeeperUsageFailure(raw []byte) (keeperUsageFailure, bool) {
	var parsed any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return keeperUsageFailure{}, false
	}
	root, ok := parsed.(map[string]any)
	if !ok {
		return keeperUsageFailure{}, false
	}
	fail, _ := root["fail"].(map[string]any)
	statusCode := toInt(fail["status_code"])
	if statusCode == 0 {
		statusCode = toInt(findFirst(root, "status_code", "statusCode"))
	}
	if statusCode < 400 || statusCode > 599 {
		return keeperUsageFailure{}, false
	}
	body := keeperUsageString(fail["body"])
	code := keeperUsageString(fail["code"])
	failureReason := keeperUsageString(root["failure_reason"])
	parts := make([]string, 0, 3)
	for _, part := range []string{body, code, failureReason} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return keeperUsageFailure{}, false
	}
	normalized, _ := normalizeUsage(raw)
	auth := ""
	provider := ""
	sourceKey := ""
	if normalized.Auth != nil {
		auth = strings.TrimSpace(*normalized.Auth)
	}
	if normalized.Provider != nil {
		provider = strings.TrimSpace(*normalized.Provider)
	}
	if hash := usageSourceKey(normalized.Source); hash != nil {
		sourceKey = *hash
	}
	return keeperUsageFailure{
		AuthName:   keeperUsageString(findFirst(root, "auth_name", "authName")),
		AuthIndex:  keeperUsageString(findFirst(root, "auth_index", "authIndex")),
		Provider:   provider,
		Auth:       auth,
		SourceKey:  sourceKey,
		StatusCode: statusCode,
		MatchText:  strings.ToLower(strings.Join(parts, "\n")),
	}, true
}

func matchKeeperCooldownRule(rules []KeeperCooldownRule, failure keeperUsageFailure) (KeeperCooldownRule, int, string, bool) {
	for index, rule := range rules {
		if rule.StatusCode != failure.StatusCode {
			continue
		}
		for _, keyword := range rule.Keywords {
			if keyword != "" && strings.Contains(failure.MatchText, strings.ToLower(keyword)) {
				return rule, index, keyword, true
			}
		}
	}
	return KeeperCooldownRule{}, -1, "", false
}

func NewKeeperCooldownRunner(app *App) *KeeperCooldownRunner {
	return &KeeperCooldownRunner{
		app:              app,
		events:           make(chan keeperCooldownEvent, keeperCooldownEventBuffer),
		upstreamEvents:   make(chan upstreamCooldownEvent, keeperCooldownEventBuffer),
		lastRestoreError: map[string]string{},
	}
}

func (r *KeeperCooldownRunner) Start(parent context.Context) {
	if r == nil {
		return
	}
	r.mu.Lock()
	if r.done != nil {
		select {
		case <-r.done:
		default:
			r.mu.Unlock()
			return
		}
	}
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	r.cancel = cancel
	r.done = make(chan struct{})
	done := r.done
	r.mu.Unlock()
	go r.loop(ctx, done)
}

func (r *KeeperCooldownRunner) Stop() {
	if r == nil {
		return
	}
	r.mu.Lock()
	cancel := r.cancel
	done := r.done
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (r *KeeperCooldownRunner) Enqueue(event keeperCooldownEvent) {
	if r == nil {
		return
	}
	select {
	case r.events <- event:
	default:
		log.Printf("codex keeper cooldown event queue full; dropping event for auth_index=%s", event.AuthIndex)
	}
}

func (r *KeeperCooldownRunner) EnqueueUpstream(event upstreamCooldownEvent) {
	if r == nil {
		return
	}
	select {
	case r.upstreamEvents <- event:
	default:
		log.Printf("upstream cooldown event queue full; dropping event for auth_index=%s", event.AuthIndex)
	}
}

func (r *KeeperCooldownRunner) loop(ctx context.Context, done chan struct{}) {
	defer close(done)
	r.restoreExpired(ctx, time.Now())
	ticker := time.NewTicker(keeperCooldownRetryInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case event := <-r.events:
			if err := r.app.processKeeperCooldownEvent(ctx, event); err != nil && ctx.Err() == nil {
				r.app.logKeeperCooldown("凭证冷却执行失败：" + err.Error())
			}
		case event := <-r.upstreamEvents:
			if err := r.app.processUpstreamCooldownEvent(ctx, event); err != nil && ctx.Err() == nil {
				r.app.logKeeperCooldown("上游冷却执行失败：" + err.Error())
			}
		case now := <-ticker.C:
			r.restoreExpired(ctx, now)
		}
	}
}

func (r *KeeperCooldownRunner) restoreExpired(ctx context.Context, now time.Time) {
	if r == nil || r.app == nil || ctx.Err() != nil {
		return
	}
	failures := r.app.restoreExpiredKeeperCooldowns(ctx, now)
	for name, err := range r.app.restoreExpiredUpstreamCooldowns(ctx, now) {
		if failures == nil {
			failures = map[string]error{}
		}
		failures[name] = err
	}
	for name, err := range failures {
		message := err.Error()
		if r.lastRestoreError[name] != message {
			r.lastRestoreError[name] = message
			r.app.logKeeperCooldown(fmt.Sprintf("%s: 冷却到期恢复失败：%s", name, message))
		}
	}
	for name := range r.lastRestoreError {
		if _, exists := failures[name]; !exists {
			delete(r.lastRestoreError, name)
		}
	}
}

func (a *App) logKeeperCooldown(message string) {
	if a != nil && a.keeper != nil {
		a.keeper.log(message)
		return
	}
	log.Printf("codex_keeper: %s", message)
}

func (a *App) enqueueKeeperCooldownUsage(cfg AppConfig, raw string) {
	if a == nil || a.keeperCooldowns == nil || strings.TrimSpace(raw) == "" {
		return
	}
	if len(cfg.CodexKeeper.CooldownRules) == 0 && len(cfg.CodexKeeper.UpstreamCooldownRules) == 0 {
		return
	}
	failure, ok := parseKeeperUsageFailure([]byte(raw))
	if !ok {
		return
	}
	if len(cfg.CodexKeeper.UpstreamCooldownRules) > 0 {
		a.enqueueUpstreamCooldownUsage(cfg, failure)
	}
	if len(cfg.CodexKeeper.CooldownRules) == 0 {
		return
	}
	rule, index, keyword, ok := matchKeeperCooldownRule(cfg.CodexKeeper.CooldownRules, failure)
	if ok {
		a.keeperCooldowns.Enqueue(keeperCooldownEvent{
			AuthName:   failure.AuthName,
			AuthIndex:  failure.AuthIndex,
			StatusCode: failure.StatusCode,
			RuleIndex:  index,
			Rule:       rule,
			Keyword:    keyword,
		})
	}
}

func resolveKeeperCooldownTarget(authFiles []map[string]any, authName, authIndex string) (keeperCooldownTarget, bool) {
	byName := keeperRemoteAuthFilesByName(authFiles)
	authName = strings.TrimSpace(authName)
	authIndex = strings.TrimSpace(authIndex)
	if authName != "" {
		if item, ok := byName[authName]; ok {
			matchedIndex := keeperRemoteAuthIndex(item)
			if authIndex == "" || matchedIndex == nil || *matchedIndex == authIndex {
				return keeperCooldownTarget{Name: authName, Disabled: keeperBool(item["disabled"])}, true
			}
		}
	}
	if authIndex == "" {
		return keeperCooldownTarget{}, false
	}
	names := map[string]struct{}{}
	nonRuntime := map[string]struct{}{}
	for _, item := range authFiles {
		index := keeperRemoteAuthIndex(item)
		if index == nil || *index != authIndex {
			continue
		}
		name := strings.TrimSpace(keeperString(item["name"]))
		if name == "" {
			continue
		}
		names[name] = struct{}{}
		if !keeperBool(item["runtime_only"], item["runtimeOnly"]) {
			nonRuntime[name] = struct{}{}
		}
	}
	if len(nonRuntime) == 1 {
		for name := range nonRuntime {
			names = map[string]struct{}{name: {}}
		}
	}
	if len(names) != 1 {
		return keeperCooldownTarget{}, false
	}
	var name string
	for candidate := range names {
		name = candidate
	}
	item, ok := byName[name]
	if !ok {
		return keeperCooldownTarget{}, false
	}
	return keeperCooldownTarget{Name: name, Disabled: keeperBool(item["disabled"])}, true
}

func (a *App) processKeeperCooldownEvent(ctx context.Context, event keeperCooldownEvent) error {
	if a == nil || (strings.TrimSpace(event.AuthName) == "" && strings.TrimSpace(event.AuthIndex) == "") {
		return nil
	}
	cfg, err := a.loadConfig(ctx)
	if err != nil {
		return err
	}
	label := keeperCooldownRuleLabel(event.Rule)
	if cfg.CodexKeeper.DryRun {
		a.logKeeperCooldown(fmt.Sprintf("命中冷却规则 #%d（%s），只检查不修改模式未暂停凭证", event.RuleIndex+1, label))
		return nil
	}
	authFiles, err := a.listKeeperRemoteAuthFiles(ctx, cfg)
	if err != nil {
		return err
	}
	target, ok := resolveKeeperCooldownTarget(authFiles, event.AuthName, event.AuthIndex)
	if !ok {
		a.logKeeperCooldown(fmt.Sprintf("命中冷却规则 #%d，但无法唯一定位凭证（auth_index=%s）", event.RuleIndex+1, event.AuthIndex))
		return nil
	}
	now := time.Now().In(appTimeLocation)
	existing, err := a.getKeeperCooldown(ctx, target.Name)
	if err != nil {
		return err
	}
	if existing != nil && existing.Applied {
		next := now.Add(time.Duration(event.Rule.DurationMinutes) * time.Minute)
		if next.After(existing.CooldownUntil) {
			existing.CooldownUntil = next
		}
		if !target.Disabled {
			if err := a.setKeeperRemoteDisabled(ctx, cfg, target.Name, true); err != nil {
				return err
			}
		}
		existing.AuthIndex = firstNonBlankString(event.AuthIndex, existing.AuthIndex)
		existing.RuleOrder = event.RuleIndex + 1
		existing.RuleDescription = label
		existing.MatchedStatusCode = event.StatusCode
		existing.MatchedKeyword = event.Keyword
		existing.UpdatedAt = now
		if err := a.upsertKeeperCooldown(ctx, *existing); err != nil {
			return err
		}
		_, _ = a.db.ExecContext(ctx, `UPDATE codex_keeper_auth_states SET disabled = 1, updated_at = ? WHERE auth_name = ?`, dbTime(now), target.Name)
		a.logKeeperCooldown(fmt.Sprintf("%s: 命中冷却规则 #%d（%s），整个凭证继续冷却至 %s", target.Name, event.RuleIndex+1, label, existing.CooldownUntil.Format(time.RFC3339)))
		return nil
	}
	if target.Disabled {
		return nil
	}
	until := now.Add(time.Duration(event.Rule.DurationMinutes) * time.Minute)
	state := keeperCooldownState{
		AuthName:          target.Name,
		AuthIndex:         event.AuthIndex,
		RuleOrder:         event.RuleIndex + 1,
		RuleDescription:   label,
		MatchedStatusCode: event.StatusCode,
		MatchedKeyword:    event.Keyword,
		StartedAt:         now,
		CooldownUntil:     until,
		Applied:           false,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if existing != nil {
		state.CreatedAt = existing.CreatedAt
	}
	if err := a.upsertKeeperCooldown(ctx, state); err != nil {
		return err
	}
	if err := a.setKeeperRemoteDisabled(ctx, cfg, target.Name, true); err != nil {
		_ = a.deleteKeeperCooldown(context.Background(), target.Name)
		return err
	}
	state.Applied = true
	state.UpdatedAt = time.Now().In(appTimeLocation)
	if err := a.upsertKeeperCooldown(ctx, state); err != nil {
		// Do not leave a credential disabled without a durable cooldown row.
		_ = a.setKeeperRemoteDisabled(context.Background(), cfg, target.Name, false)
		_ = a.deleteKeeperCooldown(context.Background(), target.Name)
		return err
	}
	_, _ = a.db.ExecContext(ctx, `UPDATE codex_keeper_auth_states SET disabled = 1, updated_at = ? WHERE auth_name = ?`, dbTime(state.UpdatedAt), target.Name)
	a.logKeeperCooldown(fmt.Sprintf("%s: 命中冷却规则 #%d（%s，HTTP %d，关键词 %q），整个凭证冷却至 %s", target.Name, event.RuleIndex+1, label, event.StatusCode, event.Keyword, until.Format(time.RFC3339)))
	return nil
}

func firstNonBlankString(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func scanKeeperCooldown(scanner interface{ Scan(dest ...any) error }) (keeperCooldownState, error) {
	var state keeperCooldownState
	var startedAt, cooldownUntil, createdAt, updatedAt int64
	err := scanner.Scan(
		&state.AuthName,
		&state.AuthIndex,
		&state.RuleOrder,
		&state.RuleDescription,
		&state.MatchedStatusCode,
		&state.MatchedKeyword,
		&startedAt,
		&cooldownUntil,
		&state.Applied,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return keeperCooldownState{}, err
	}
	state.StartedAt = time.UnixMilli(startedAt).In(appTimeLocation)
	state.CooldownUntil = time.UnixMilli(cooldownUntil).In(appTimeLocation)
	state.CreatedAt = time.UnixMilli(createdAt).In(appTimeLocation)
	state.UpdatedAt = time.UnixMilli(updatedAt).In(appTimeLocation)
	return state, nil
}

func (a *App) getKeeperCooldown(ctx context.Context, authName string) (*keeperCooldownState, error) {
	row := a.db.QueryRowContext(ctx, `
		SELECT auth_name, auth_index, rule_order, rule_description, matched_status_code, matched_keyword,
		       started_at, cooldown_until, applied, created_at, updated_at
		FROM codex_keeper_cooldowns WHERE auth_name = ?
	`, authName)
	state, err := scanKeeperCooldown(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &state, nil
}

func (a *App) upsertKeeperCooldown(ctx context.Context, state keeperCooldownState) error {
	createdAt := state.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().In(appTimeLocation)
	}
	updatedAt := state.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().In(appTimeLocation)
	}
	_, err := a.db.ExecContext(ctx, `
		INSERT INTO codex_keeper_cooldowns (
			auth_name, auth_index, rule_order, rule_description, matched_status_code,
			matched_keyword, started_at, cooldown_until, applied, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(auth_name) DO UPDATE SET
			auth_index = excluded.auth_index,
			rule_order = excluded.rule_order,
			rule_description = excluded.rule_description,
			matched_status_code = excluded.matched_status_code,
			matched_keyword = excluded.matched_keyword,
			started_at = excluded.started_at,
			cooldown_until = excluded.cooldown_until,
			applied = excluded.applied,
			updated_at = excluded.updated_at
	`, state.AuthName, state.AuthIndex, state.RuleOrder, state.RuleDescription, state.MatchedStatusCode,
		state.MatchedKeyword, state.StartedAt.UnixMilli(), state.CooldownUntil.UnixMilli(), state.Applied,
		createdAt.UnixMilli(), updatedAt.UnixMilli())
	return err
}

func (a *App) deleteKeeperCooldown(ctx context.Context, authName string) error {
	_, err := a.db.ExecContext(ctx, `DELETE FROM codex_keeper_cooldowns WHERE auth_name = ?`, authName)
	return err
}

func (a *App) restoreExpiredKeeperCooldowns(ctx context.Context, now time.Time) map[string]error {
	failures := map[string]error{}
	rows, err := a.db.QueryContext(ctx, `
		SELECT auth_name, auth_index, rule_order, rule_description, matched_status_code, matched_keyword,
		       started_at, cooldown_until, applied, created_at, updated_at
		FROM codex_keeper_cooldowns
		WHERE cooldown_until <= ?
		ORDER BY cooldown_until
		LIMIT 200
	`, now.In(appTimeLocation).UnixMilli())
	if err != nil {
		return map[string]error{"*": err}
	}
	expired := make([]keeperCooldownState, 0)
	for rows.Next() {
		state, scanErr := scanKeeperCooldown(rows)
		if scanErr != nil {
			_ = rows.Close()
			return map[string]error{"*": scanErr}
		}
		expired = append(expired, state)
	}
	if err := rows.Close(); err != nil {
		return map[string]error{"*": err}
	}
	if err := rows.Err(); err != nil {
		return map[string]error{"*": err}
	}
	if len(expired) == 0 {
		return failures
	}
	cfg, err := a.loadConfig(ctx)
	if err != nil {
		return map[string]error{"*": err}
	}
	for _, state := range expired {
		if !state.Applied {
			_ = a.deleteKeeperCooldown(ctx, state.AuthName)
			continue
		}
		if err := a.setKeeperRemoteDisabled(ctx, cfg, state.AuthName, false); err != nil {
			if strings.Contains(err.Error(), "HTTP 404") {
				_ = a.deleteKeeperCooldown(ctx, state.AuthName)
				continue
			}
			failures[state.AuthName] = err
			continue
		}
		if err := a.deleteKeeperCooldown(ctx, state.AuthName); err != nil {
			failures[state.AuthName] = err
			continue
		}
		_, _ = a.db.ExecContext(ctx, `UPDATE codex_keeper_auth_states SET disabled = 0, updated_at = ? WHERE auth_name = ?`, dbTime(time.Now()), state.AuthName)
		a.logKeeperCooldown(fmt.Sprintf("%s: 冷却已结束，恢复整个凭证调度", state.AuthName))
	}
	return failures
}

func (a *App) applyKeeperCooldownStates(ctx context.Context, accounts []keeperAccount, now time.Time) error {
	rows, err := a.db.QueryContext(ctx, `
		SELECT auth_name, auth_index, rule_order, rule_description, matched_status_code, matched_keyword,
		       started_at, cooldown_until, applied, created_at, updated_at
		FROM codex_keeper_cooldowns
		WHERE cooldown_until > ?
	`, now.In(appTimeLocation).UnixMilli())
	if err != nil {
		return err
	}
	defer rows.Close()
	byName := map[string]keeperCooldownState{}
	for rows.Next() {
		state, scanErr := scanKeeperCooldown(rows)
		if scanErr != nil {
			return scanErr
		}
		byName[state.AuthName] = state
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for index := range accounts {
		state, ok := byName[accounts[index].Name]
		if !ok {
			continue
		}
		until := state.CooldownUntil
		started := state.StartedAt
		reason := strings.TrimSpace(state.RuleDescription)
		if reason == "" {
			reason = fmt.Sprintf("HTTP %d · %dm", state.MatchedStatusCode, max(1, int(until.Sub(started).Minutes())))
		}
		accounts[index].Disabled = true
		accounts[index].CooldownUntil = &until
		accounts[index].CooldownStartedAt = &started
		accounts[index].CooldownReason = &reason
		statusCode := state.MatchedStatusCode
		accounts[index].CooldownStatusCode = &statusCode
		keyword := state.MatchedKeyword
		accounts[index].CooldownKeyword = &keyword
	}
	return nil
}
