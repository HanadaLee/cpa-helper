package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const maxUpstreamCooldownTargets = 128

var upstreamCooldownTargetIDPattern = regexp.MustCompile(`^(gemini-api-key|interactions-api-key|codex-api-key|xai-api-key|meta-api-key|claude-api-key|vertex-api-key|openai-compatibility):fp:[a-f0-9]{64}$`)

// UpstreamCooldownRule pauses only the selected upstream credentials when a
// failure matches both the HTTP status and at least one keyword.
type UpstreamCooldownRule struct {
	StatusCode      int      `json:"status_code"`
	Keywords        []string `json:"keywords"`
	DurationMinutes int      `json:"duration_minutes"`
	Description     string   `json:"description"`
	TargetIDs       []string `json:"target_ids"`
}

type upstreamCooldownEvent struct {
	AuthName   string
	AuthIndex  string
	Provider   string
	Auth       string
	SourceKey  string
	StatusCode int
	MatchText  string
	ObservedAt time.Time
}

type upstreamCooldownState struct {
	ControlID             string
	TargetID              string
	TargetLabel           string
	Section               string
	RuleOrder             int
	RuleDescription       string
	MatchedStatusCode     int
	MatchedKeyword        string
	StartedAt             time.Time
	CooldownUntil         time.Time
	Applied               bool
	OriginalExcludedEmpty bool
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

type upstreamCooldownUsageTarget struct {
	TargetID  string
	ControlID string
	AuthIndex string
	SourceKey string
	Label     string
}

type upstreamCooldownTargetOption struct {
	ID       string `json:"id"`
	Section  string `json:"section"`
	Name     string `json:"name"`
	KeyHint  string `json:"key_hint"`
	BaseURL  string `json:"base_url"`
	Disabled bool   `json:"disabled"`
}

type upstreamCooldownMutation struct {
	Found    bool
	Changed  bool
	Disabled bool
}

func normalizeUpstreamCooldownRules(rules []UpstreamCooldownRule) []UpstreamCooldownRule {
	normalized := make([]UpstreamCooldownRule, 0, min(len(rules), maxKeeperCooldownRules))
	for _, rule := range rules {
		value, ok := normalizeUpstreamCooldownRule(rule)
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

func normalizeUpstreamCooldownRule(rule UpstreamCooldownRule) (UpstreamCooldownRule, bool) {
	if rule.StatusCode < 400 || rule.StatusCode > 599 {
		return UpstreamCooldownRule{}, false
	}
	if rule.DurationMinutes < 1 || rule.DurationMinutes > maxCreditLeadMinutes {
		return UpstreamCooldownRule{}, false
	}
	description := strings.TrimSpace(rule.Description)
	if utf8.RuneCountInString(description) > maxKeeperCooldownDescriptionRunes {
		return UpstreamCooldownRule{}, false
	}
	keywords := make([]string, 0, min(len(rule.Keywords), maxKeeperCooldownKeywords))
	seenKeywords := make(map[string]struct{}, len(rule.Keywords))
	for _, raw := range rule.Keywords {
		keyword := strings.TrimSpace(raw)
		if keyword == "" || utf8.RuneCountInString(keyword) > maxKeeperCooldownKeywordRunes {
			return UpstreamCooldownRule{}, false
		}
		key := strings.ToLower(keyword)
		if _, exists := seenKeywords[key]; exists {
			continue
		}
		seenKeywords[key] = struct{}{}
		keywords = append(keywords, keyword)
		if len(keywords) > maxKeeperCooldownKeywords {
			return UpstreamCooldownRule{}, false
		}
	}
	if len(keywords) == 0 {
		return UpstreamCooldownRule{}, false
	}
	targets := make([]string, 0, min(len(rule.TargetIDs), maxUpstreamCooldownTargets))
	seenTargets := make(map[string]struct{}, len(rule.TargetIDs))
	for _, raw := range rule.TargetIDs {
		target := strings.ToLower(strings.TrimSpace(raw))
		if !upstreamCooldownTargetIDPattern.MatchString(target) {
			return UpstreamCooldownRule{}, false
		}
		if _, exists := seenTargets[target]; exists {
			continue
		}
		seenTargets[target] = struct{}{}
		targets = append(targets, target)
		if len(targets) > maxUpstreamCooldownTargets {
			return UpstreamCooldownRule{}, false
		}
	}
	if len(targets) == 0 {
		return UpstreamCooldownRule{}, false
	}
	return UpstreamCooldownRule{
		StatusCode:      rule.StatusCode,
		Keywords:        keywords,
		DurationMinutes: rule.DurationMinutes,
		Description:     description,
		TargetIDs:       targets,
	}, true
}

func validateUpstreamCooldownRules(rules []UpstreamCooldownRule) ([]UpstreamCooldownRule, error) {
	if len(rules) > maxKeeperCooldownRules {
		return nil, validationError(fmt.Sprintf("上游冷却规则不能超过 %d 条", maxKeeperCooldownRules))
	}
	normalized := make([]UpstreamCooldownRule, 0, len(rules))
	for index, rule := range rules {
		value, ok := normalizeUpstreamCooldownRule(rule)
		if !ok {
			return nil, validationError(fmt.Sprintf(
				"第 %d 条上游冷却规则无效：错误码需为 400-599，持续时间为 1-%d 分钟，至少填写一个关键词和至少选择一个上游目标；关键词最多 %d 个且每个不超过 %d 字，描述不超过 %d 字",
				index+1, maxCreditLeadMinutes, maxKeeperCooldownKeywords, maxKeeperCooldownKeywordRunes, maxKeeperCooldownDescriptionRunes,
			))
		}
		normalized = append(normalized, value)
	}
	return normalized, nil
}

func matchUpstreamCooldownRule(rules []UpstreamCooldownRule, event upstreamCooldownEvent, targetID string) (UpstreamCooldownRule, int, string, bool) {
	targetID = strings.ToLower(strings.TrimSpace(targetID))
	if targetID == "" {
		return UpstreamCooldownRule{}, -1, "", false
	}
	for index, rule := range rules {
		if rule.StatusCode != event.StatusCode || !containsStringFold(rule.TargetIDs, targetID) {
			continue
		}
		for _, keyword := range rule.Keywords {
			if keyword != "" && strings.Contains(event.MatchText, strings.ToLower(keyword)) {
				return rule, index, keyword, true
			}
		}
	}
	return UpstreamCooldownRule{}, -1, "", false
}

func containsStringFold(values []string, want string) bool {
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), strings.TrimSpace(want)) {
			return true
		}
	}
	return false
}

func upstreamCooldownTargetID(section string, key map[string]any, fallbackBaseURL string) string {
	apiKey := strings.TrimSpace(keeperString(key["api-key"]))
	baseURL := strings.TrimSpace(keeperString(key["base-url"]))
	if baseURL == "" {
		baseURL = strings.TrimSpace(fallbackBaseURL)
	}
	fingerprint := resourceGroupUpstreamFingerprint(section, baseURL, apiKey)
	if fingerprint == "" {
		return ""
	}
	return section + ":fp:" + fingerprint
}

func upstreamCooldownGroupControlID(section, name, baseURL string) string {
	section = strings.ToLower(strings.TrimSpace(section))
	name = strings.TrimSpace(name)
	baseURL = strings.TrimSpace(baseURL)
	sum := sha256.Sum256([]byte(section + "\x00" + name + "\x00" + baseURL))
	return section + ":group:" + hex.EncodeToString(sum[:])
}

func upstreamCooldownTargetsForItem(section string, item map[string]any, rowIndex int) []upstreamCooldownUsageTarget {
	if section == "openai-compatibility" {
		entries := upstreamUsageObjectList(item["api-key-entries"])
		baseURL := firstUpstreamString(item, "base-url")
		rawGroupName := firstUpstreamString(item, "name")
		controlID := upstreamCooldownGroupControlID(section, rawGroupName, baseURL)
		groupName := rawGroupName
		if groupName == "" {
			groupName = fmt.Sprintf("提供商 #%d", rowIndex+1)
		}
		targets := make([]upstreamCooldownUsageTarget, 0, len(entries))
		for entryIndex, entry := range entries {
			targetID := upstreamCooldownTargetID(section, entry, baseURL)
			if targetID == "" {
				continue
			}
			apiKey := strings.TrimSpace(keeperString(entry["api-key"]))
			hash := usageSourceKey(&apiKey)
			sourceKey := ""
			if hash != nil {
				sourceKey = *hash
			}
			targets = append(targets, upstreamCooldownUsageTarget{
				TargetID:  targetID,
				ControlID: controlID,
				AuthIndex: normalizeUpstreamUsageAuthIndex(firstUpstreamString(entry, "auth-index", "auth_index", "authIndex")),
				SourceKey: sourceKey,
				Label:     fmt.Sprintf("%s · %s · #%d", groupName, resourceGroupKeyHint(apiKey), entryIndex+1),
			})
		}
		return targets
	}
	targetID := upstreamCooldownTargetID(section, item, firstUpstreamString(item, "base-url"))
	if targetID == "" {
		return nil
	}
	apiKey := strings.TrimSpace(keeperString(item["api-key"]))
	hash := usageSourceKey(&apiKey)
	sourceKey := ""
	if hash != nil {
		sourceKey = *hash
	}
	name := firstUpstreamString(item, "prefix", "credential-id")
	if name == "" {
		name = fmt.Sprintf("配置 #%d", rowIndex+1)
	}
	return []upstreamCooldownUsageTarget{{
		TargetID:  targetID,
		ControlID: targetID,
		AuthIndex: normalizeUpstreamUsageAuthIndex(firstUpstreamString(item, "auth-index", "auth_index", "authIndex")),
		SourceKey: sourceKey,
		Label:     fmt.Sprintf("%s · %s", name, resourceGroupKeyHint(apiKey)),
	}}
}

func resolveUpstreamCooldownTarget(accumulator *upstreamUsageAccumulator, event upstreamCooldownEvent) *upstreamCooldownUsageTarget {
	if accumulator == nil || len(accumulator.cooldownTargets) == 0 {
		return nil
	}
	targets := accumulator.cooldownTargets
	if authIndex := normalizeUpstreamUsageAuthIndex(event.AuthIndex); authIndex != "" {
		matches := make([]upstreamCooldownUsageTarget, 0, 1)
		for _, target := range targets {
			if target.AuthIndex == authIndex {
				matches = append(matches, target)
			}
		}
		if len(matches) == 1 {
			return &matches[0]
		}
	}
	auth := strings.TrimSpace(event.Auth)
	if isAPIKeyAuth(&auth) {
		sourceKey := normalizeUpstreamSourceKey(event.SourceKey)
		if sourceKey != "" {
			matches := make([]upstreamCooldownUsageTarget, 0, 1)
			for _, target := range targets {
				if normalizeUpstreamSourceKey(target.SourceKey) == sourceKey {
					matches = append(matches, target)
				}
			}
			if len(matches) == 1 {
				return &matches[0]
			}
			return nil
		}
	}
	if len(targets) == 1 {
		target := targets[0]
		return &target
	}
	return nil
}

func upstreamSectionsSnapshotFromGroups(groups map[string][]map[string]any, revision string) (upstreamSectionsSnapshot, error) {
	snapshot := upstreamSectionsSnapshot{
		Sections:   make(map[string][]any, len(upstreamSectionNames)),
		Revision:   revision,
		APIVersion: 8,
	}
	for _, section := range upstreamSectionNames {
		items, err := upstreamV8Items(groups[upstreamV8Family(section)], section)
		if err != nil {
			return upstreamSectionsSnapshot{}, err
		}
		if items == nil {
			items = []any{}
		}
		snapshot.Sections[section] = items
	}
	return snapshot, nil
}

func upstreamCooldownTargetOptionsFromGroups(groups map[string][]map[string]any, annotations upstreamAnnotations) []upstreamCooldownTargetOption {
	options := make([]upstreamCooldownTargetOption, 0)
	seen := map[string]struct{}{}
	for _, section := range upstreamSectionNames {
		familyGroups := groups[upstreamV8Family(section)]
		for groupIndex, group := range familyGroups {
			keys := inventoryUpstreamKeys(group)
			groupBaseURL := strings.TrimSpace(keeperString(group["base-url"]))
			groupName := strings.TrimSpace(keeperString(group["name"]))
			if groupName == "" {
				groupName = fmt.Sprintf("配置 #%d", groupIndex+1)
			}
			for keyIndex, key := range keys {
				effective := key
				if section != "openai-compatibility" {
					effective = upstreamV8Effective(group, key)
				}
				targetID := upstreamCooldownTargetID(section, effective, groupBaseURL)
				if targetID == "" {
					continue
				}
				if _, exists := seen[targetID]; exists {
					continue
				}
				seen[targetID] = struct{}{}
				name := groupName
				if section != "openai-compatibility" {
					name = firstUpstreamString(effective, "prefix", "credential-id")
					if name == "" {
						name = fmt.Sprintf("配置 #%d", keyIndex+1)
					}
				}
				apiKey := strings.TrimSpace(keeperString(effective["api-key"]))
				baseURL := strings.TrimSpace(keeperString(effective["base-url"]))
				if baseURL == "" {
					baseURL = groupBaseURL
				}
				annotationID := targetID
				if section == "openai-compatibility" {
					annotationID = upstreamAnnotationID(section, group)
				}
				if label := annotations[annotationID].DisplayName; label != "" {
					name = label
				}
				disabled := keeperBool(group["disabled"])
				if section != "openai-compatibility" {
					disabled = upstreamCooldownItemDisabled(section, effective)
				}
				options = append(options, upstreamCooldownTargetOption{
					ID:       targetID,
					Section:  section,
					Name:     name,
					KeyHint:  resourceGroupKeyHint(apiKey),
					BaseURL:  baseURL,
					Disabled: disabled,
				})
			}
		}
	}
	sectionOrder := make(map[string]int, len(upstreamSectionNames))
	for index, section := range upstreamSectionNames {
		sectionOrder[section] = index
	}
	sort.SliceStable(options, func(i, j int) bool {
		if sectionOrder[options[i].Section] != sectionOrder[options[j].Section] {
			return sectionOrder[options[i].Section] < sectionOrder[options[j].Section]
		}
		if options[i].Name != options[j].Name {
			return options[i].Name < options[j].Name
		}
		return options[i].ID < options[j].ID
	})
	return options
}

func (a *App) handleUpstreamCooldownTargets(w http.ResponseWriter, r *http.Request, user *AuthUser) error {
	if !user.HasPermission(permissionUpstreamsView) {
		return forbiddenError(permissionRequiredMessage(permissionUpstreamsView))
	}
	if err := requireMethod(r, http.MethodGet); err != nil {
		return err
	}
	cfg, err := a.loadConfig(r.Context())
	if err != nil {
		return err
	}
	groups, _, err := a.loadResourceGroupUpstreamConfig(r.Context(), cfg)
	if err != nil {
		return err
	}
	annotations, err := a.loadUpstreamAnnotations(r.Context(), "")
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"targets": upstreamCooldownTargetOptionsFromGroups(groups, annotations)})
	return nil
}

type upstreamCooldownControl struct {
	section         string
	group           map[string]any
	key             map[string]any
	disabled        bool
	excludedPresent bool
}

func upstreamCooldownExcludedModels(value any) []string {
	switch typed := value.(type) {
	case []string:
		return append([]string(nil), typed...)
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
				out = append(out, strings.TrimSpace(text))
			}
		}
		return out
	default:
		return nil
	}
}

func upstreamCooldownExcludedModelsExplicit(key map[string]any) bool {
	if key == nil {
		return false
	}
	value, exists := key["excluded-models"]
	return exists && value != nil
}

func upstreamCooldownItemDisabled(section string, item map[string]any) bool {
	if section == "openai-compatibility" {
		return keeperBool(item["disabled"])
	}
	return containsStringFold(upstreamCooldownExcludedModels(item["excluded-models"]), "*")
}

func locateUpstreamCooldownControl(groups map[string][]map[string]any, controlID string) *upstreamCooldownControl {
	controlID = strings.TrimSpace(controlID)
	if controlID == "" {
		return nil
	}
	for _, section := range upstreamSectionNames {
		for _, group := range groups[upstreamV8Family(section)] {
			keys := inventoryUpstreamKeys(group)
			groupBaseURL := strings.TrimSpace(keeperString(group["base-url"]))
			if section == "openai-compatibility" {
				groupName := strings.TrimSpace(keeperString(group["name"]))
				if upstreamCooldownGroupControlID(section, groupName, groupBaseURL) == controlID {
					return &upstreamCooldownControl{
						section:         section,
						group:           group,
						disabled:        keeperBool(group["disabled"]),
						excludedPresent: false,
					}
				}
				continue
			}
			for _, key := range keys {
				effective := upstreamV8Effective(group, key)
				if upstreamCooldownTargetID(section, effective, groupBaseURL) != controlID {
					continue
				}
				return &upstreamCooldownControl{
					section:         section,
					group:           group,
					key:             key,
					disabled:        upstreamCooldownItemDisabled(section, effective),
					excludedPresent: upstreamCooldownExcludedModelsExplicit(key),
				}
			}
		}
	}
	return nil
}

func setUpstreamCooldownControlDisabled(control *upstreamCooldownControl, disabled, preserveEmpty bool) {
	if control == nil {
		return
	}
	if control.section == "openai-compatibility" {
		control.group["disabled"] = disabled
		return
	}
	excluded := upstreamCooldownExcludedModels(control.key["excluded-models"])
	filtered := excluded[:0]
	for _, model := range excluded {
		if strings.EqualFold(strings.TrimSpace(model), "*") {
			continue
		}
		filtered = append(filtered, model)
	}
	if disabled {
		filtered = append([]string{"*"}, filtered...)
	}
	if len(filtered) == 0 {
		if !disabled && preserveEmpty {
			control.key["excluded-models"] = []string{}
		} else {
			delete(control.key, "excluded-models")
		}
	} else {
		control.key["excluded-models"] = filtered
	}
	control.disabled = disabled
}

func (a *App) setUpstreamCooldownDisabled(ctx context.Context, cfg AppConfig, controlID string, disabled, preserveEmpty bool) (upstreamCooldownMutation, error) {
	for attempt := 0; attempt < 3; attempt++ {
		groups, revision, err := a.loadResourceGroupUpstreamConfig(ctx, cfg)
		if err != nil {
			return upstreamCooldownMutation{}, err
		}
		control := locateUpstreamCooldownControl(groups, controlID)
		if control == nil {
			return upstreamCooldownMutation{}, nil
		}
		if control.disabled == disabled {
			return upstreamCooldownMutation{Found: true, Disabled: disabled}, nil
		}
		setUpstreamCooldownControlDisabled(control, disabled, preserveEmpty)
		err = a.putUpstreamCooldownFamilyConfig(ctx, cfg, control.section, groups[upstreamV8Family(control.section)], revision)
		if errors.Is(err, errResourceGroupRevisionConflict) {
			continue
		}
		if err != nil {
			// A transport failure can hide a successful Core write. Re-read before
			// deciding whether the pending cooldown still needs to be applied.
			verifyGroups, _, verifyErr := a.loadResourceGroupUpstreamConfig(ctx, cfg)
			if verifyErr == nil {
				current := locateUpstreamCooldownControl(verifyGroups, controlID)
				if current == nil {
					return upstreamCooldownMutation{}, nil
				}
				if current.disabled == disabled {
					return upstreamCooldownMutation{Found: true, Disabled: disabled}, nil
				}
			}
			return upstreamCooldownMutation{Found: true, Disabled: control.disabled}, err
		}
		return upstreamCooldownMutation{Found: true, Changed: true, Disabled: disabled}, nil
	}
	return upstreamCooldownMutation{Found: true}, errResourceGroupRevisionConflict
}

func (a *App) putUpstreamCooldownFamilyConfig(ctx context.Context, cfg AppConfig, section string, groups []map[string]any, revision string) error {
	payload, err := json.Marshal(groups)
	if err != nil {
		return err
	}
	timeout := time.Duration(cfg.CodexKeeper.CPATimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	response, _, err := a.keeperRawRequest(
		ctx,
		cfg,
		http.MethodPut,
		"/v8/management/config/api-keys/"+upstreamV8Family(section),
		nil,
		payload,
		"application/json",
		timeout,
		cpaConfigMaxBytes,
		http.Header{"If-Match": {revision}},
	)
	if response != nil && (response.StatusCode == http.StatusPreconditionFailed || response.StatusCode == http.StatusPreconditionRequired) {
		return errResourceGroupRevisionConflict
	}
	return err
}

func upstreamCooldownControlsForSection(section string, groups []map[string]any) map[string]bool {
	controls := map[string]bool{}
	for _, group := range groups {
		keys := inventoryUpstreamKeys(group)
		groupBaseURL := strings.TrimSpace(keeperString(group["base-url"]))
		if section == "openai-compatibility" {
			groupName := strings.TrimSpace(keeperString(group["name"]))
			controlID := upstreamCooldownGroupControlID(section, groupName, groupBaseURL)
			controls[controlID] = keeperBool(group["disabled"])
			continue
		}
		for _, key := range keys {
			effective := upstreamV8Effective(group, key)
			if controlID := upstreamCooldownTargetID(section, effective, groupBaseURL); controlID != "" {
				controls[controlID] = upstreamCooldownItemDisabled(section, effective)
			}
		}
	}
	return controls
}

func (a *App) lockUpstreamCooldownMutation() func() {
	a.upstreamCooldownMu.Lock()
	return a.upstreamCooldownMu.Unlock
}

func (a *App) upstreamCooldownEventFencedLocked(controlID string, observedAt time.Time) bool {
	if a == nil || controlID == "" || len(a.upstreamCooldownFences) == 0 {
		return false
	}
	fence, ok := a.upstreamCooldownFences[controlID]
	if !ok {
		return false
	}
	if observedAt.IsZero() {
		observedAt = time.Now()
	}
	return !observedAt.After(fence)
}

func (a *App) clearUpstreamCooldownsAfterManualMutation(ctx context.Context, section string, before, after []map[string]any) {
	if a == nil {
		return
	}
	a.upstreamCooldownMu.Lock()
	defer a.upstreamCooldownMu.Unlock()
	a.clearUpstreamCooldownsAfterManualMutationLocked(ctx, section, before, after)
}

func (a *App) clearUpstreamCooldownsAfterManualMutationLocked(ctx context.Context, section string, before, after []map[string]any) {
	beforeControls := upstreamCooldownControlsForSection(section, before)
	afterControls := upstreamCooldownControlsForSection(section, after)
	fenceAt := time.Now().In(appTimeLocation)
	if a.upstreamCooldownFences == nil {
		a.upstreamCooldownFences = map[string]time.Time{}
	}
	for controlID, beforeDisabled := range beforeControls {
		afterDisabled, exists := afterControls[controlID]
		if exists && afterDisabled == beforeDisabled {
			continue
		}
		a.upstreamCooldownFences[controlID] = fenceAt
		if err := a.deleteUpstreamCooldown(ctx, controlID); err != nil {
			logUpstreamCooldownDeleteError(controlID, err)
		}
	}
}

func logUpstreamCooldownDeleteError(controlID string, err error) {
	// Kept as a small helper so callers never turn a completed Core write into
	// an apparent API failure solely because local cooldown cleanup failed.
	if err != nil {
		log.Printf("upstream cooldown cleanup failed for %s: %v", controlID, err)
	}
}

func scanUpstreamCooldown(scanner interface{ Scan(dest ...any) error }) (upstreamCooldownState, error) {
	var state upstreamCooldownState
	var startedAt, cooldownUntil, createdAt, updatedAt int64
	err := scanner.Scan(
		&state.ControlID,
		&state.TargetID,
		&state.TargetLabel,
		&state.Section,
		&state.RuleOrder,
		&state.RuleDescription,
		&state.MatchedStatusCode,
		&state.MatchedKeyword,
		&startedAt,
		&cooldownUntil,
		&state.Applied,
		&state.OriginalExcludedEmpty,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return upstreamCooldownState{}, err
	}
	state.StartedAt = time.UnixMilli(startedAt).In(appTimeLocation)
	state.CooldownUntil = time.UnixMilli(cooldownUntil).In(appTimeLocation)
	state.CreatedAt = time.UnixMilli(createdAt).In(appTimeLocation)
	state.UpdatedAt = time.UnixMilli(updatedAt).In(appTimeLocation)
	return state, nil
}

func (a *App) getUpstreamCooldown(ctx context.Context, controlID string) (*upstreamCooldownState, error) {
	row := a.db.QueryRowContext(ctx, `
		SELECT control_id, target_id, target_label, section, rule_order, rule_description,
		       matched_status_code, matched_keyword, started_at, cooldown_until,
		       applied, original_excluded_empty, created_at, updated_at
		FROM codex_keeper_upstream_cooldowns WHERE control_id = ?
	`, controlID)
	state, err := scanUpstreamCooldown(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &state, nil
}

func (a *App) upsertUpstreamCooldown(ctx context.Context, state upstreamCooldownState) error {
	createdAt := state.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().In(appTimeLocation)
	}
	updatedAt := state.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now().In(appTimeLocation)
	}
	_, err := a.db.ExecContext(ctx, `
		INSERT INTO codex_keeper_upstream_cooldowns (
			control_id, target_id, target_label, section, rule_order, rule_description,
			matched_status_code, matched_keyword, started_at, cooldown_until,
			applied, original_excluded_empty, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(control_id) DO UPDATE SET
			target_id = excluded.target_id,
			target_label = excluded.target_label,
			section = excluded.section,
			rule_order = excluded.rule_order,
			rule_description = excluded.rule_description,
			matched_status_code = excluded.matched_status_code,
			matched_keyword = excluded.matched_keyword,
			started_at = excluded.started_at,
			cooldown_until = excluded.cooldown_until,
			applied = excluded.applied,
			original_excluded_empty = excluded.original_excluded_empty,
			updated_at = excluded.updated_at
	`, state.ControlID, state.TargetID, state.TargetLabel, state.Section, state.RuleOrder,
		state.RuleDescription, state.MatchedStatusCode, state.MatchedKeyword,
		state.StartedAt.UnixMilli(), state.CooldownUntil.UnixMilli(), state.Applied, state.OriginalExcludedEmpty,
		createdAt.UnixMilli(), updatedAt.UnixMilli())
	return err
}

func (a *App) deleteUpstreamCooldown(ctx context.Context, controlID string) error {
	_, err := a.db.ExecContext(ctx, `DELETE FROM codex_keeper_upstream_cooldowns WHERE control_id = ?`, controlID)
	return err
}

func upstreamCooldownRuleLabel(rule UpstreamCooldownRule) string {
	if description := strings.TrimSpace(rule.Description); description != "" {
		return description
	}
	return fmt.Sprintf("HTTP %d · %dm", rule.StatusCode, rule.DurationMinutes)
}

func (a *App) enqueueUpstreamCooldownUsage(cfg AppConfig, failure keeperUsageFailure) {
	if a == nil || a.keeperCooldowns == nil || len(cfg.CodexKeeper.UpstreamCooldownRules) == 0 {
		return
	}
	a.keeperCooldowns.EnqueueUpstream(upstreamCooldownEvent{
		AuthName:   failure.AuthName,
		AuthIndex:  failure.AuthIndex,
		Provider:   failure.Provider,
		Auth:       failure.Auth,
		SourceKey:  failure.SourceKey,
		StatusCode: failure.StatusCode,
		MatchText:  failure.MatchText,
		ObservedAt: time.Now().In(appTimeLocation),
	})
}

func (a *App) processUpstreamCooldownEvent(ctx context.Context, event upstreamCooldownEvent) error {
	if a == nil || a.db == nil {
		return nil
	}
	if strings.TrimSpace(event.AuthIndex) == "" && strings.TrimSpace(event.SourceKey) == "" && strings.TrimSpace(event.Provider) == "" {
		return nil
	}
	cfg, err := a.loadConfig(ctx)
	if err != nil {
		return err
	}
	if len(cfg.CodexKeeper.UpstreamCooldownRules) == 0 {
		return nil
	}
	groups, revision, err := a.loadResourceGroupUpstreamConfig(ctx, cfg)
	if err != nil {
		return err
	}
	snapshot, err := upstreamSectionsSnapshotFromGroups(groups, revision)
	if err != nil {
		return err
	}
	catalog := newUpstreamUsageCatalog(snapshot)
	sample := upstreamUsageSample{
		provider:  event.Provider,
		auth:      event.Auth,
		authIndex: event.AuthIndex,
		sourceKey: event.SourceKey,
	}
	accumulator := catalog.resolve(sample)
	if accumulator == nil && strings.TrimSpace(event.AuthIndex) != "" {
		// OpenAI-compatible groups stop synthesizing auth_index after the group
		// is disabled. Fall back to the hashed API-key source so later failures
		// can still resolve and extend the existing cooldown.
		sample.authIndex = ""
		accumulator = catalog.resolve(sample)
	}
	target := resolveUpstreamCooldownTarget(accumulator, event)
	if target == nil {
		return nil
	}
	rule, index, keyword, ok := matchUpstreamCooldownRule(cfg.CodexKeeper.UpstreamCooldownRules, event, target.TargetID)
	if !ok {
		return nil
	}
	label := upstreamCooldownRuleLabel(rule)
	if cfg.CodexKeeper.DryRun {
		a.logKeeperCooldown(fmt.Sprintf("上游 %s 命中冷却规则 #%d（%s），只检查不修改模式未停用上游", target.Label, index+1, label))
		return nil
	}
	unlock := a.lockUpstreamCooldownMutation()
	defer unlock()
	observedAt := event.ObservedAt
	if observedAt.IsZero() {
		observedAt = time.Now().In(appTimeLocation)
	}
	if a.upstreamCooldownEventFencedLocked(target.ControlID, observedAt) {
		return nil
	}
	now := time.Now().In(appTimeLocation)
	nextUntil := now.Add(time.Duration(rule.DurationMinutes) * time.Minute)
	existing, err := a.getUpstreamCooldown(ctx, target.ControlID)
	if err != nil {
		return err
	}
	currentGroups, _, err := a.loadResourceGroupUpstreamConfig(ctx, cfg)
	if err != nil {
		return err
	}
	control := locateUpstreamCooldownControl(currentGroups, target.ControlID)
	if control == nil {
		if existing != nil {
			_ = a.deleteUpstreamCooldown(ctx, target.ControlID)
		}
		return nil
	}
	if existing == nil && control.disabled {
		// This target was already manually disabled before any cooldown existed.
		// Do not take ownership of it and do not restore it automatically.
		return nil
	}
	state := upstreamCooldownState{
		ControlID:             target.ControlID,
		TargetID:              target.TargetID,
		TargetLabel:           target.Label,
		Section:               strings.SplitN(target.ControlID, ":", 2)[0],
		RuleOrder:             index + 1,
		RuleDescription:       label,
		MatchedStatusCode:     event.StatusCode,
		MatchedKeyword:        keyword,
		StartedAt:             now,
		CooldownUntil:         nextUntil,
		Applied:               false,
		OriginalExcludedEmpty: control.excludedPresent,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	if existing != nil {
		state.CreatedAt = existing.CreatedAt
		state.OriginalExcludedEmpty = existing.OriginalExcludedEmpty
		if !existing.StartedAt.IsZero() {
			state.StartedAt = existing.StartedAt
		}
		if existing.CooldownUntil.After(state.CooldownUntil) {
			state.CooldownUntil = existing.CooldownUntil
		}
	}

	if control.disabled {
		// A previous pending write (or an already-applied cooldown) is confirmed
		// by Core. Mark it owned and keep it tracked so expiry restores it.
		state.Applied = true
		state.UpdatedAt = now
		if err := a.upsertUpstreamCooldown(ctx, state); err != nil {
			return err
		}
		a.logKeeperCooldown(fmt.Sprintf("上游 %s 命中冷却规则 #%d（%s），继续冷却至 %s", target.Label, index+1, label, state.CooldownUntil.Format(time.RFC3339)))
		return nil
	}

	// Persist pending intent before the Core write. If the process crashes or
	// the response is lost, expiry still performs a conditional restore.
	state.Applied = false
	if err := a.upsertUpstreamCooldown(ctx, state); err != nil {
		return err
	}
	mutation, err := a.setUpstreamCooldownDisabled(ctx, cfg, target.ControlID, true, false)
	if err != nil {
		// Keep the pending row: Core may have accepted the write even though the
		// response was lost. A later event or expiry will reconcile/restore it.
		return err
	}
	if !mutation.Found {
		_ = a.deleteUpstreamCooldown(ctx, target.ControlID)
		return nil
	}
	state.Applied = true
	state.UpdatedAt = time.Now().In(appTimeLocation)
	if err := a.upsertUpstreamCooldown(ctx, state); err != nil {
		// The pending row written above remains authoritative and will be
		// reconciled by a later event or by expiry.
		return err
	}
	a.logKeeperCooldown(fmt.Sprintf("上游 %s 命中冷却规则 #%d（%s，HTTP %d，关键词 %q），冷却至 %s", target.Label, index+1, label, event.StatusCode, keyword, state.CooldownUntil.Format(time.RFC3339)))
	return nil
}

func (a *App) restoreExpiredUpstreamCooldowns(ctx context.Context, now time.Time) map[string]error {
	failures := map[string]error{}
	if a == nil || a.db == nil {
		return failures
	}
	a.upstreamCooldownMu.Lock()
	defer a.upstreamCooldownMu.Unlock()
	rows, err := a.db.QueryContext(ctx, `
		SELECT control_id, target_id, target_label, section, rule_order, rule_description,
		       matched_status_code, matched_keyword, started_at, cooldown_until,
		       applied, original_excluded_empty, created_at, updated_at
		FROM codex_keeper_upstream_cooldowns
		WHERE cooldown_until <= ?
		ORDER BY cooldown_until
		LIMIT 200
	`, now.In(appTimeLocation).UnixMilli())
	if err != nil {
		return map[string]error{"upstream:*": err}
	}
	expired := make([]upstreamCooldownState, 0)
	for rows.Next() {
		state, scanErr := scanUpstreamCooldown(rows)
		if scanErr != nil {
			_ = rows.Close()
			return map[string]error{"upstream:*": scanErr}
		}
		expired = append(expired, state)
	}
	if err := rows.Close(); err != nil {
		return map[string]error{"upstream:*": err}
	}
	if err := rows.Err(); err != nil {
		return map[string]error{"upstream:*": err}
	}
	if len(expired) == 0 {
		return failures
	}
	cfg, err := a.loadConfig(ctx)
	if err != nil {
		return map[string]error{"upstream:*": err}
	}
	for _, state := range expired {
		// Pending rows are restored conditionally too: if Core accepted a write
		// before a crash or lost response, the current configuration will be
		// disabled and must be rolled back even though Applied was never marked.
		mutation, restoreErr := a.setUpstreamCooldownDisabled(
			ctx, cfg, state.ControlID, false, state.OriginalExcludedEmpty,
		)
		if restoreErr != nil {
			failures[state.ControlID] = restoreErr
			continue
		}
		if err := a.deleteUpstreamCooldown(ctx, state.ControlID); err != nil {
			failures[state.ControlID] = err
			continue
		}
		if mutation.Found && mutation.Changed {
			a.logKeeperCooldown(fmt.Sprintf("上游 %s 冷却已结束，恢复上游调度", state.TargetLabel))
		}
	}
	return failures
}
