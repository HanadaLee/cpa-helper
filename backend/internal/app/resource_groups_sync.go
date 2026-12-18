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
	"reflect"
	"sort"
	"strings"
	"time"
)

const (
	resourceGroupTypeAuthFile  = "auth_file"
	resourceGroupTypeUpstream  = "upstream_api_key"
	resourceGroupUpstreamFPKey = "fp:"
)

var errResourceGroupRevisionConflict = errors.New("resource group configuration revision conflict")

type resourceAllowlistRules struct {
	AuthFiles       map[string][]string `json:"auth-files,omitempty"`
	UpstreamAPIKeys map[string][]string `json:"upstream-api-keys,omitempty"`
	Models          map[string][]string `json:"models,omitempty"`
}

type resourceGroupSyncState struct {
	ManualRefs    []string `json:"manual_refs"`
	GeneratedRefs []string `json:"generated_refs"`
	DeniedRefs    []string `json:"denied_refs"`
}

type resourceGroupUpstreamInventory struct {
	Section      string `json:"section"`
	Family       string `json:"family"`
	GroupIndex   int    `json:"group_index"`
	KeyIndex     int    `json:"key_index"`
	GroupName    string `json:"group_name"`
	CredentialID string `json:"credential_id"`
	Key          string `json:"key"`
	Fingerprint  string `json:"fingerprint"`
	BaseURL      string `json:"base_url"`
	KeyHint      string `json:"key_hint"`
	Assignable   bool   `json:"assignable"`
	keyMap       map[string]any
	proxyURL     string
	authIndex    string
}

func cpaCallerScope(apiKey string) string {
	normalized := strings.TrimSpace(apiKey)
	if normalized == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("cli-proxy-api:caller-scope:v1\x00" + normalized))
	return hex.EncodeToString(sum[:])
}

func resourceGroupUpstreamFingerprint(section, baseURL, apiKey string) string {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(section + "\x00" + strings.TrimSpace(baseURL) + "\x00" + apiKey))
	return hex.EncodeToString(sum[:])
}

func resourceGroupKeyHint(apiKey string) string {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return ""
	}
	runes := []rune(apiKey)
	if len(runes) <= 8 {
		return "••••"
	}
	if len(runes) <= 12 {
		return string(runes[:2]) + "••••" + string(runes[len(runes)-2:])
	}
	return string(runes[:4]) + "••••" + string(runes[len(runes)-4:])
}

func inventoryResourceGroupsUpstreams(groups map[string][]map[string]any) ([]*resourceGroupUpstreamInventory, error) {
	items := []*resourceGroupUpstreamInventory{}
	for _, section := range upstreamSectionNames {
		family := upstreamV8Family(section)
		for groupIndex, group := range groups[family] {
			keys := inventoryUpstreamKeys(group)
			groupName := keeperString(group["name"])
			groupBaseURL := keeperString(group["base-url"])
			for keyIndex, key := range keys {
				apiKey := strings.TrimSpace(keeperString(key["api-key"]))
				credentialID := strings.ToLower(strings.TrimSpace(keeperString(key["credential-id"])))
				authIndex := normalizeUpstreamUsageAuthIndex(firstUpstreamString(key, "auth-index", "auth_index", "authIndex"))
				if authIndex == "" {
					authIndex = normalizeUpstreamUsageAuthIndex(firstUpstreamString(group, "auth-index", "auth_index", "authIndex"))
				}
				baseURL := strings.TrimSpace(keeperString(key["base-url"]))
				if baseURL == "" {
					baseURL = strings.TrimSpace(groupBaseURL)
				}
				fingerprint := resourceGroupUpstreamFingerprint(section, baseURL, apiKey)
				proxyURL := ""
				if rawProxy, exists := key["proxy-url"]; exists && rawProxy != nil {
					proxyURL = strings.TrimSpace(keeperString(rawProxy))
				} else {
					proxyURL = strings.TrimSpace(keeperString(group["proxy-url"]))
				}
				item := &resourceGroupUpstreamInventory{
					Section:      section,
					Family:       family,
					GroupIndex:   groupIndex,
					KeyIndex:     keyIndex,
					GroupName:    groupName,
					CredentialID: credentialID,
					Fingerprint:  fingerprint,
					BaseURL:      baseURL,
					KeyHint:      resourceGroupKeyHint(apiKey),
					Assignable:   apiKey != "",
					keyMap:       key,
					proxyURL:     proxyURL,
					authIndex:    authIndex,
				}
				switch {
				case credentialID != "":
					item.Key = credentialID
				case fingerprint != "":
					item.Key = resourceGroupUpstreamFPKey + fingerprint
				}
				items = append(items, item)
			}
		}
	}
	return items, nil
}

// inventoryUpstreamKeys returns the original key maps rather than JSON copies
// so assigning a credential-id updates the exact config document sent back to
// Core.
func inventoryUpstreamKeys(group map[string]any) []map[string]any {
	switch keys := group["keys"].(type) {
	case []map[string]any:
		return keys
	case []any:
		result := make([]map[string]any, 0, len(keys))
		for _, raw := range keys {
			if key, ok := raw.(map[string]any); ok {
				result = append(result, key)
			}
		}
		return result
	case nil:
		return nil
	default:
		encoded, err := json.Marshal(keys)
		if err != nil {
			return nil
		}
		var result []map[string]any
		if json.Unmarshal(encoded, &result) != nil {
			return nil
		}
		return result
	}
}

func (a *App) loadResourceGroupUpstreamConfig(ctx context.Context, cfg AppConfig) (map[string][]map[string]any, string, error) {
	timeout := time.Duration(cfg.CodexKeeper.CPATimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	response, payload, err := a.keeperRequest(ctx, cfg, http.MethodGet, "/v8/management/config/api-keys", nil, nil, timeout)
	if response != nil && response.StatusCode == http.StatusNotFound {
		return nil, "", validationError("CPA Core 的 V8 配置接口不可用，请升级并确认使用 CPA-Core-LTS v1-lts-0.2.13 或更高版本")
	}
	if err != nil {
		return nil, "", err
	}
	revision := cpaConfigRevisionFromETag(response.Header.Get("ETag"))
	if revision == "" {
		return nil, "", validationError("CPA V8 配置响应缺少有效版本，请检查 CPA Core 或反向代理配置")
	}
	groups := map[string][]map[string]any{}
	if len(payload) > 0 && string(payload) != "null" {
		if err := json.Unmarshal(payload, &groups); err != nil {
			return nil, "", validationError("CPA V8 上游配置响应格式无效")
		}
	}
	if groups == nil {
		groups = map[string][]map[string]any{}
	}
	return groups, revision, nil
}

func (a *App) putResourceGroupUpstreamConfig(ctx context.Context, cfg AppConfig, groups map[string][]map[string]any, revision string) error {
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
		"/v8/management/config/api-keys",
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

func (a *App) loadResourceGroupAllowlists(ctx context.Context, cfg AppConfig) (resourceAllowlistRules, string, error) {
	timeout := time.Duration(cfg.CodexKeeper.CPATimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	response, payload, err := a.keeperRawRequest(
		ctx,
		cfg,
		http.MethodGet,
		"/v8/management/config/access/resource-allowlists",
		nil,
		nil,
		"",
		timeout,
		cpaConfigMaxBytes,
	)
	revision := ""
	if response != nil {
		revision = cpaConfigRevisionFromETag(response.Header.Get("ETag"))
	}
	if response != nil && response.StatusCode == http.StatusNotFound && revision != "" {
		var notFound struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(payload, &notFound) == nil && notFound.Error == "not_found" {
			return resourceAllowlistRules{}, revision, nil
		}
	}
	if err != nil {
		return resourceAllowlistRules{}, "", err
	}
	if revision == "" {
		return resourceAllowlistRules{}, "", validationError("CPA V8 配置响应缺少有效版本，请检查 CPA Core 或反向代理配置")
	}
	rules := resourceAllowlistRules{}
	if len(payload) > 0 && string(payload) != "null" {
		if err := json.Unmarshal(payload, &rules); err != nil {
			return resourceAllowlistRules{}, "", validationError("CPA V8 资源授权名单响应格式无效")
		}
	}
	return rules, revision, nil
}

func (a *App) putResourceGroupAllowlists(ctx context.Context, cfg AppConfig, rules resourceAllowlistRules, revision string) error {
	normalized := resourceAllowlistRules{}
	if len(rules.AuthFiles) > 0 {
		normalized.AuthFiles = cloneResourceRuleMap(rules.AuthFiles)
	}
	if len(rules.UpstreamAPIKeys) > 0 {
		normalized.UpstreamAPIKeys = cloneResourceRuleMap(rules.UpstreamAPIKeys)
	}
	if len(rules.Models) > 0 {
		normalized.Models = cloneResourceRuleMap(rules.Models)
	}
	payload, err := json.Marshal(normalized)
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
		"/v8/management/config/access/resource-allowlists",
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

func normalizeResourceGroupRefs(refs []string) []string {
	if len(refs) == 0 {
		return []string{}
	}
	seen := map[string]struct{}{}
	for _, ref := range refs {
		normalized := strings.ToLower(strings.TrimSpace(ref))
		if normalized != "" {
			seen[normalized] = struct{}{}
		}
	}
	result := make([]string, 0, len(seen))
	for ref := range seen {
		result = append(result, ref)
	}
	sort.Strings(result)
	return result
}

func normalizeResourceGroupRuleMap(rules map[string][]string) map[string][]string {
	result := map[string][]string{}
	for name, refs := range rules {
		normalized := strings.ToLower(strings.TrimSpace(name))
		if normalized == "" {
			continue
		}
		result[normalized] = normalizeResourceGroupRefs(refs)
	}
	return result
}

func normalizeResourceGroupSyncState(previous map[string]resourceGroupSyncState) map[string]resourceGroupSyncState {
	result := make(map[string]resourceGroupSyncState, len(previous))
	for name, state := range previous {
		normalized := strings.ToLower(strings.TrimSpace(name))
		if normalized == "" {
			continue
		}
		result[normalized] = resourceGroupSyncState{
			ManualRefs:    normalizeResourceGroupRefs(state.ManualRefs),
			GeneratedRefs: normalizeResourceGroupRefs(state.GeneratedRefs),
			DeniedRefs:    normalizeResourceGroupRefs(state.DeniedRefs),
		}
	}
	return result
}

func mergeRefSets(values ...[]string) []string {
	combined := make([]string, 0)
	for _, value := range values {
		combined = append(combined, value...)
	}
	return normalizeResourceGroupRefs(combined)
}

// reconcileResourceGroupRules merges group-generated refs with rules maintained
// outside the group manager. State records what was generated last time so
// removing a group never removes an administrator's manual allowlist entries.
func reconcileResourceGroupRules(current map[string][]string, desired map[string][]string, managed map[string]bool, previous map[string]resourceGroupSyncState) (map[string][]string, map[string]resourceGroupSyncState, bool) {
	return reconcileResourceAccessRules(current, desired, nil, managed, previous)
}

// reconcileResourceAccessRules keeps administrator-maintained refs, adds
// policy-generated refs, and subtracts explicit denies. Manual refs hidden by
// a deny remain recorded in sync state and return when the deny is removed.
func reconcileResourceAccessRules(current map[string][]string, desired map[string][]string, denied map[string][]string, managed map[string]bool, previous map[string]resourceGroupSyncState) (map[string][]string, map[string]resourceGroupSyncState, bool) {
	normalizedCurrent := normalizeResourceGroupRuleMap(current)
	normalizedDesired := normalizeResourceGroupRuleMap(desired)
	normalizedDenied := normalizeResourceGroupRuleMap(denied)
	normalizedPrevious := normalizeResourceGroupSyncState(previous)
	keys := map[string]struct{}{}
	for key := range normalizedCurrent {
		keys[key] = struct{}{}
	}
	for key := range normalizedDesired {
		keys[key] = struct{}{}
	}
	for key := range normalizedDenied {
		keys[key] = struct{}{}
	}
	for key := range normalizedPrevious {
		keys[key] = struct{}{}
	}
	for key := range managed {
		keys[strings.ToLower(strings.TrimSpace(key))] = struct{}{}
	}

	next := make(map[string][]string, len(keys))
	nextState := make(map[string]resourceGroupSyncState)
	for key := range keys {
		currentRefs, currentExists := normalizedCurrent[key]
		previousState, previousExists := normalizedPrevious[key]
		isManaged := managed[key]
		if !previousExists && !isManaged {
			if currentExists {
				next[key] = currentRefs
			}
			continue
		}

		manualNow := map[string]struct{}{}
		if previousExists {
			manualPrevious := map[string]struct{}{}
			materializedPrevious := map[string]struct{}{}
			for _, ref := range previousState.ManualRefs {
				manualPrevious[ref] = struct{}{}
				materializedPrevious[ref] = struct{}{}
			}
			for _, ref := range previousState.GeneratedRefs {
				materializedPrevious[ref] = struct{}{}
			}
			for _, ref := range currentRefs {
				_, wasManual := manualPrevious[ref]
				_, wasMaterialized := materializedPrevious[ref]
				if wasManual || !wasMaterialized {
					manualNow[ref] = struct{}{}
				}
			}
		} else {
			for _, ref := range currentRefs {
				manualNow[ref] = struct{}{}
			}
		}
		if previousExists {
			currentSet := map[string]struct{}{}
			for _, ref := range currentRefs {
				currentSet[ref] = struct{}{}
			}
			priorManual := map[string]struct{}{}
			for _, ref := range previousState.ManualRefs {
				priorManual[ref] = struct{}{}
			}
			for _, ref := range previousState.DeniedRefs {
				_, wasManual := priorManual[ref]
				if _, exists := currentSet[ref]; !exists && wasManual {
					manualNow[ref] = struct{}{}
				}
			}
		}

		if isManaged {
			generatedNow := normalizedDesired[key]
			if generatedNow == nil {
				generatedNow = []string{}
			}
			manualList := make([]string, 0, len(manualNow))
			for ref := range manualNow {
				manualList = append(manualList, ref)
			}
			sort.Strings(manualList)
			manualList = normalizeResourceGroupRefs(manualList)
			deniedNow := normalizedDenied[key]
			deniedSet := map[string]struct{}{}
			for _, ref := range deniedNow {
				deniedSet[ref] = struct{}{}
			}
			visible := make([]string, 0, len(manualList)+len(generatedNow))
			for _, ref := range mergeRefSets(manualList, generatedNow) {
				if _, blocked := deniedSet[ref]; !blocked {
					visible = append(visible, ref)
				}
			}
			finalRefs := normalizeResourceGroupRefs(visible)
			next[key] = finalRefs
			nextState[key] = resourceGroupSyncState{
				ManualRefs:    manualList,
				GeneratedRefs: normalizeResourceGroupRefs(generatedNow),
				DeniedRefs:    normalizeResourceGroupRefs(deniedNow),
			}
			continue
		}

		if len(manualNow) > 0 {
			manualList := make([]string, 0, len(manualNow))
			for ref := range manualNow {
				manualList = append(manualList, ref)
			}
			next[key] = normalizeResourceGroupRefs(manualList)
		}
	}
	changed := !reflect.DeepEqual(normalizedCurrent, next)
	return next, nextState, changed
}

func (a *App) resourceGroupSyncMeta(ctx context.Context) (resourceGroupSyncMeta, error) {
	var lastSuccess, updated sql.NullString
	var lastError string
	err := a.db.QueryRowContext(ctx, `SELECT CAST(last_success_at AS TEXT), last_error, CAST(updated_at AS TEXT) FROM authorization_sync_meta WHERE id = 1`).Scan(&lastSuccess, &lastError, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return resourceGroupSyncMeta{}, nil
	}
	if err != nil {
		return resourceGroupSyncMeta{}, err
	}
	meta := resourceGroupSyncMeta{LastError: lastError}
	if lastSuccess.Valid {
		if parsed, ok := parseDBTime(lastSuccess.String); ok {
			meta.LastSuccessAt = apiDateTimePtr(&parsed)
		}
	}
	if updated.Valid {
		if parsed, ok := parseDBTime(updated.String); ok {
			meta.UpdatedAt = apiDateTimePtr(&parsed)
		}
	}
	return meta, nil
}

func (a *App) recordResourceGroupSyncError(ctx context.Context, syncErr error) {
	message := ""
	if syncErr != nil {
		message = syncErr.Error()
	}
	now := dbTime(time.Now())
	_, _ = a.db.ExecContext(ctx, `
		INSERT INTO authorization_sync_meta(id, last_success_at, last_error, updated_at)
		VALUES (1, NULL, ?, ?)
		ON CONFLICT(id) DO UPDATE SET last_error = excluded.last_error, updated_at = excluded.updated_at
	`, message, now)
}

func (a *App) loadResourceGroupPreviousState(ctx context.Context) (map[string]resourceGroupSyncState, map[string]resourceGroupSyncState, error) {
	rows, err := a.db.QueryContext(ctx, `SELECT resource_type, resource_name, manual_refs, generated_refs, denied_refs FROM authorization_sync_state`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	auth := map[string]resourceGroupSyncState{}
	upstreams := map[string]resourceGroupSyncState{}
	for rows.Next() {
		var resourceType, name, manualRaw, generatedRaw, deniedRaw string
		if err := rows.Scan(&resourceType, &name, &manualRaw, &generatedRaw, &deniedRaw); err != nil {
			return nil, nil, err
		}
		state := resourceGroupSyncState{}
		if err := json.Unmarshal([]byte(manualRaw), &state.ManualRefs); err != nil {
			return nil, nil, fmt.Errorf("resource group sync state is invalid for %s/%s", resourceType, name)
		}
		if err := json.Unmarshal([]byte(generatedRaw), &state.GeneratedRefs); err != nil {
			return nil, nil, fmt.Errorf("resource group sync state is invalid for %s/%s", resourceType, name)
		}
		if err := json.Unmarshal([]byte(deniedRaw), &state.DeniedRefs); err != nil {
			return nil, nil, fmt.Errorf("resource access sync deny state is invalid for %s/%s", resourceType, name)
		}
		switch resourceType {
		case resourceGroupTypeAuthFile:
			auth[strings.ToLower(strings.TrimSpace(name))] = state
		case resourceGroupTypeUpstream:
			upstreams[strings.ToLower(strings.TrimSpace(name))] = state
		}
	}
	return auth, upstreams, rows.Err()
}

func (a *App) resourceGroupHasActiveState(ctx context.Context) bool {
	var policies, state, memberships, authMemberships int
	if err := a.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM authorization_policies policy
		WHERE EXISTS (
			SELECT 1 FROM authorization_policy_resource_tags resource_tags
			WHERE resource_tags.policy_id = policy.id
		)
	`).Scan(&policies); err != nil {
		return false
	}
	if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM authorization_sync_state`).Scan(&state); err != nil {
		return false
	}
	if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM resource_tag_upstreams`).Scan(&memberships); err != nil {
		return false
	}
	if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM resource_tag_auth_files`).Scan(&authMemberships); err != nil {
		return false
	}
	return policies > 0 || state > 0 || memberships > 0 || authMemberships > 0
}

func (a *App) notifyResourceGroupsChanged(ctx context.Context) {
	_, err := a.syncResourceGroupsWithTimeout(ctx, 12*time.Second)
	if err != nil {
		log.Printf("resource group authorization sync failed: %v", err)
	}
}

func (a *App) syncResourceGroupsWithTimeout(ctx context.Context, timeout time.Duration) (resourceGroupSyncMeta, error) {
	syncCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	meta, err := a.syncResourceGroups(syncCtx)
	if err != nil {
		return meta, err
	}
	if meta.LastError != "" {
		return meta, errors.New(meta.LastError)
	}
	return meta, nil
}

func (a *App) syncResourceGroupsLockedWithTimeout(ctx context.Context, timeout time.Duration) (resourceGroupSyncMeta, error) {
	syncCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	defer cancel()
	meta, err := a.syncResourceGroupsLocked(syncCtx)
	if err != nil {
		return meta, err
	}
	if meta.LastError != "" {
		return meta, errors.New(meta.LastError)
	}
	return meta, nil
}

// Production startup kicks off one authorization reconciliation without
// delaying the listener. Failed attempts back off and retry until one reaches
// Core, so upgrading does not depend on an administrator opening the UI.
func (a *App) startAccessAuthorizationSync(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	a.accessSyncCancel = cancel
	a.accessSyncDone = make(chan struct{})
	go func() {
		defer close(a.accessSyncDone)
		delay := time.Second
		for ctx.Err() == nil {
			syncCtx, syncCancel := context.WithTimeout(ctx, 45*time.Second)
			meta, err := a.syncResourceGroups(syncCtx)
			syncCancel()
			if err == nil && meta.LastError == "" {
				return
			}
			if err != nil {
				log.Printf("startup access authorization sync failed: %v", err)
			} else {
				log.Printf("startup access authorization sync failed: %s", meta.LastError)
			}
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			if delay < 30*time.Second {
				delay *= 2
				if delay > 30*time.Second {
					delay = 30 * time.Second
				}
			}
		}
	}()
}

func (a *App) syncResourceGroups(ctx context.Context) (resourceGroupSyncMeta, error) {
	a.resourceGroupMu.Lock()
	defer a.resourceGroupMu.Unlock()
	return a.syncResourceGroupsLocked(ctx)
}

func (a *App) syncResourceGroupsLocked(ctx context.Context) (resourceGroupSyncMeta, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		meta, err := a.syncResourceGroupsAttempt(ctx)
		if err == nil {
			return meta, nil
		}
		lastErr = err
		if !errors.Is(err, errResourceGroupRevisionConflict) {
			break
		}
	}
	a.recordResourceGroupSyncError(ctx, lastErr)
	return a.resourceGroupSyncMeta(ctx)
}

func generateResourceGroupCredentialID(fingerprint string, used map[string]bool) string {
	base := "cpa-helper-" + strings.ToLower(fingerprint)
	if len(base) > 27 {
		base = base[:27]
	}
	if !used[base] {
		return base
	}
	for suffix := 2; ; suffix++ {
		candidate := fmt.Sprintf("%s-%d", base, suffix)
		if len(candidate) <= 64 && !used[candidate] {
			return candidate
		}
	}
}

type resourceGroupResolvedUpstream struct {
	CredentialID string
	Fingerprint  string
}

// Every upstream with a usable API key gets a persisted credential-id even
// before it is placed in an ordinary resource tag. That stable identifier is
// what lets the default-deny allowlist manager revoke untagged credentials.
func ensureResourceGroupUpstreamCredentialIDs(config map[string][]map[string]any) ([]*resourceGroupUpstreamInventory, bool, error) {
	inventory, err := inventoryResourceGroupsUpstreams(config)
	if err != nil {
		return nil, false, err
	}
	usedIDs := map[string]bool{}
	for _, item := range inventory {
		if item.CredentialID != "" {
			usedIDs[strings.ToLower(strings.TrimSpace(item.CredentialID))] = true
		}
	}
	changed := false
	for _, item := range inventory {
		if !item.Assignable || item.CredentialID != "" || item.Fingerprint == "" {
			continue
		}
		generated := generateResourceGroupCredentialID(item.Fingerprint, usedIDs)
		item.KeyMap()["credential-id"] = generated
		item.CredentialID = generated
		item.Key = generated
		usedIDs[generated] = true
		changed = true
	}
	return inventory, changed, nil
}

func resolveResourceGroupUpstreamMemberships(config map[string][]map[string]any, memberships []resourceGroupUpstreamRecord) (resolved []resourceGroupUpstreamRecord, removed int, changed bool, err error) {
	inventory, err := inventoryResourceGroupsUpstreams(config)
	if err != nil {
		return nil, 0, false, err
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
	seen := map[string]bool{}
	for _, membership := range memberships {
		credentialID := strings.ToLower(strings.TrimSpace(membership.CredentialID))
		fingerprint := strings.ToLower(strings.TrimSpace(membership.Fingerprint))
		entry := byCredential[credentialID]
		if entry == nil && fingerprint != "" {
			for _, candidate := range byFingerprint[fingerprint] {
				if !candidate.Assignable {
					continue
				}
				entry = candidate
				break
			}
		}
		if entry == nil {
			removed++
			continue
		}
		if entry.CredentialID == "" {
			generated := generateResourceGroupCredentialID(entry.Fingerprint, usedIDs)
			entry.KeyMap()["credential-id"] = generated
			entry.CredentialID = generated
			entry.Key = generated
			usedIDs[generated] = true
			byCredential[generated] = entry
			changed = true
		}
		key := fmt.Sprintf("%d\x00%s", membership.GroupID, entry.CredentialID)
		if seen[key] {
			continue
		}
		seen[key] = true
		resolved = append(resolved, resourceGroupUpstreamRecord{
			GroupID:      membership.GroupID,
			CredentialID: entry.CredentialID,
			Fingerprint:  entry.Fingerprint,
		})
	}
	return resolved, removed, changed, nil
}

func (i *resourceGroupUpstreamInventory) KeyMap() map[string]any {
	return i.keyMap
}

func (a *App) syncResourceGroupsAttempt(ctx context.Context) (resourceGroupSyncMeta, error) {
	cfg, err := a.loadConfig(ctx)
	if err != nil {
		return resourceGroupSyncMeta{}, err
	}
	state, err := a.loadAccessState(ctx)
	if err != nil {
		return resourceGroupSyncMeta{}, err
	}
	authFiles, err := a.listKeeperRemoteAuthFiles(ctx, cfg)
	if err != nil {
		return resourceGroupSyncMeta{}, err
	}
	availableAuth := make(map[string]struct{})
	for name := range keeperRemoteAuthFilesByName(authFiles) {
		normalized := strings.ToLower(strings.TrimSpace(name))
		if normalized != "" {
			availableAuth[normalized] = struct{}{}
		}
	}
	for index := range state.ResourceTags {
		retained := make([]string, 0, len(state.ResourceTags[index].AuthFiles))
		for _, name := range state.ResourceTags[index].AuthFiles {
			if _, ok := availableAuth[strings.ToLower(strings.TrimSpace(name))]; ok {
				retained = append(retained, name)
			}
		}
		state.ResourceTags[index].AuthFiles = retained
	}
	config, revision, err := a.loadResourceGroupUpstreamConfig(ctx, cfg)
	if err != nil {
		return resourceGroupSyncMeta{}, err
	}
	inventory, inventoryChanged, err := ensureResourceGroupUpstreamCredentialIDs(config)
	if err != nil {
		return resourceGroupSyncMeta{}, err
	}
	if inventoryChanged {
		if err := a.putResourceGroupUpstreamConfig(ctx, cfg, config, revision); err != nil {
			return resourceGroupSyncMeta{}, err
		}
	}
	upstreamMemberships := make([]resourceGroupUpstreamRecord, 0)
	for _, tag := range state.ResourceTags {
		if tag.IsSystem || tag.ID <= 0 {
			continue
		}
		upstreamMemberships = append(upstreamMemberships, tag.Upstreams...)
	}
	resolvedUpstreams, _, configChanged, err := resolveResourceGroupUpstreamMemberships(config, upstreamMemberships)
	if err != nil {
		return resourceGroupSyncMeta{}, err
	}
	if configChanged {
		if err := a.putResourceGroupUpstreamConfig(ctx, cfg, config, revision); err != nil {
			return resourceGroupSyncMeta{}, err
		}
	}

	managedAuth := map[string]bool{}
	desiredAuth := map[string][]string{}
	deniedAuth := map[string][]string{}
	managedUpstream := map[string]bool{}
	desiredUpstream := map[string][]string{}
	deniedUpstream := map[string][]string{}
	tagsByAuth := map[string][]int{}
	for _, tag := range state.ResourceTags {
		if tag.IsSystem || tag.ID <= 0 {
			continue
		}
		for _, authFile := range tag.AuthFiles {
			name := strings.ToLower(strings.TrimSpace(authFile))
			if _, available := availableAuth[name]; available {
				tagsByAuth[name] = append(tagsByAuth[name], int(tag.ID))
			}
		}
	}
	authNames := make([]string, 0, len(availableAuth))
	for name := range availableAuth {
		authNames = append(authNames, name)
	}
	sort.Strings(authNames)
	for _, name := range authNames {
		effectiveTags := accessEffectiveResourceTagIDs(state, tagsByAuth[name])
		managedAuth[name] = true
		desiredAuth[name] = accessAllowedRefs(state, effectiveTags)
		deniedAuth[name] = accessDeniedRefs(state, effectiveTags)
	}
	tagsByCredential := map[string][]int{}
	for _, membership := range resolvedUpstreams {
		name := strings.ToLower(strings.TrimSpace(membership.CredentialID))
		if name != "" {
			managedUpstream[name] = true
			tagsByCredential[name] = append(tagsByCredential[name], int(membership.GroupID))
		}
	}
	for _, item := range inventory {
		name := strings.ToLower(strings.TrimSpace(item.CredentialID))
		if name == "" || !item.Assignable {
			continue
		}
		effectiveTags := accessEffectiveResourceTagIDs(state, tagsByCredential[name])
		managedUpstream[name] = true
		desiredUpstream[name] = accessAllowedRefs(state, effectiveTags)
		deniedUpstream[name] = accessDeniedRefs(state, effectiveTags)
	}
	previousAuth, previousUpstream, err := a.loadResourceGroupPreviousState(ctx)
	if err != nil {
		return resourceGroupSyncMeta{}, err
	}
	for name := range previousAuth {
		managedAuth[name] = true
	}
	for name := range previousUpstream {
		managedUpstream[name] = true
	}

	current, allowRevision, err := a.loadResourceGroupAllowlists(ctx, cfg)
	if err != nil {
		return resourceGroupSyncMeta{}, err
	}
	nextAuth, nextAuthState, authChanged := reconcileResourceAccessRules(current.AuthFiles, desiredAuth, deniedAuth, managedAuth, previousAuth)
	nextUpstream, nextUpstreamState, upstreamChanged := reconcileResourceAccessRules(current.UpstreamAPIKeys, desiredUpstream, deniedUpstream, managedUpstream, previousUpstream)
	nextRules := resourceAllowlistRules{
		AuthFiles:       nextAuth,
		UpstreamAPIKeys: nextUpstream,
		Models:          current.Models,
	}
	if authChanged || upstreamChanged {
		if err := a.putResourceGroupAllowlists(ctx, cfg, nextRules, allowRevision); err != nil {
			return resourceGroupSyncMeta{}, err
		}
	}

	now := dbTime(time.Now())
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return resourceGroupSyncMeta{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM resource_tag_upstreams`); err != nil {
		return resourceGroupSyncMeta{}, err
	}
	for _, membership := range resolvedUpstreams {
		if _, err := tx.ExecContext(ctx, `INSERT INTO resource_tag_upstreams(tag_id, credential_id, fingerprint) VALUES (?, ?, ?)`, membership.GroupID, membership.CredentialID, membership.Fingerprint); err != nil {
			return resourceGroupSyncMeta{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM resource_tag_auth_files`); err != nil {
		return resourceGroupSyncMeta{}, err
	}
	for _, tag := range state.ResourceTags {
		for _, authFile := range tag.AuthFiles {
			if _, err := tx.ExecContext(ctx, `INSERT INTO resource_tag_auth_files(tag_id, auth_file) VALUES (?, ?)`, tag.ID, authFile); err != nil {
				return resourceGroupSyncMeta{}, err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM authorization_sync_state WHERE resource_type IN (?, ?)`, resourceGroupTypeAuthFile, resourceGroupTypeUpstream); err != nil {
		return resourceGroupSyncMeta{}, err
	}
	insertState := func(resourceType string, states map[string]resourceGroupSyncState) error {
		for name, item := range states {
			manual, _ := json.Marshal(item.ManualRefs)
			generated, _ := json.Marshal(item.GeneratedRefs)
			denied, _ := json.Marshal(item.DeniedRefs)
			if _, err := tx.ExecContext(ctx, `INSERT INTO authorization_sync_state(resource_type, resource_name, manual_refs, generated_refs, denied_refs, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, resourceType, name, string(manual), string(generated), string(denied), now); err != nil {
				return err
			}
		}
		return nil
	}
	if err := insertState(resourceGroupTypeAuthFile, nextAuthState); err != nil {
		return resourceGroupSyncMeta{}, err
	}
	if err := insertState(resourceGroupTypeUpstream, nextUpstreamState); err != nil {
		return resourceGroupSyncMeta{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO authorization_sync_meta(id, last_success_at, last_error, updated_at)
		VALUES (1, ?, '', ?)
		ON CONFLICT(id) DO UPDATE SET last_success_at = excluded.last_success_at, last_error = '', updated_at = excluded.updated_at
	`, now, now); err != nil {
		return resourceGroupSyncMeta{}, err
	}
	if err := tx.Commit(); err != nil {
		return resourceGroupSyncMeta{}, err
	}
	return a.resourceGroupSyncMeta(ctx)
}
