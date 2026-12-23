package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type upstreamCooldownMockCPA struct {
	mu               sync.Mutex
	groups           map[string][]map[string]any
	revision         string
	revisionSequence int
	dropNextPut      bool
	server           *httptest.Server
}

func newUpstreamCooldownMockCPA(t *testing.T, groups map[string][]map[string]any) *upstreamCooldownMockCPA {
	t.Helper()
	mock := &upstreamCooldownMockCPA{
		groups:           cloneUpstreamCooldownGroups(groups),
		revision:         fmt.Sprintf(`"%064x"`, 1),
		revisionSequence: 1,
	}
	mock.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-management-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		const apiKeysPath = "/v8/management/config/api-keys"
		if r.URL.Path != apiKeysPath && !strings.HasPrefix(r.URL.Path, apiKeysPath+"/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		mock.mu.Lock()
		defer mock.mu.Unlock()
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("ETag", mock.revision)
			_ = json.NewEncoder(w).Encode(mock.groups)
		case http.MethodPut:
			if r.Header.Get("If-Match") != mock.revision {
				http.Error(w, "revision conflict", http.StatusPreconditionFailed)
				return
			}
			family := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, apiKeysPath), "/")
			if family != "" {
				var next []map[string]any
				if err := json.NewDecoder(r.Body).Decode(&next); err != nil {
					http.Error(w, "invalid json", http.StatusBadRequest)
					return
				}
				mock.groups[family] = cloneUpstreamCooldownGroups(map[string][]map[string]any{"family": next})["family"]
			} else {
				var next map[string][]map[string]any
				if err := json.NewDecoder(r.Body).Decode(&next); err != nil {
					http.Error(w, "invalid json", http.StatusBadRequest)
					return
				}
				mock.groups = cloneUpstreamCooldownGroups(next)
			}
			mock.revisionSequence++
			mock.revision = fmt.Sprintf(`"%064x"`, mock.revisionSequence)
			if mock.dropNextPut {
				mock.dropNextPut = false
				hijacker, ok := w.(http.Hijacker)
				if !ok {
					http.Error(w, "hijacking unavailable", http.StatusInternalServerError)
					return
				}
				conn, _, hijackErr := hijacker.Hijack()
				if hijackErr != nil {
					return
				}
				_ = conn.Close()
				return
			}
			w.Header().Set("ETag", mock.revision)
			_, _ = w.Write([]byte(`{"status":"updated"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(mock.server.Close)
	return mock
}

func cloneUpstreamCooldownValue(value any) any {
	encoded, err := json.Marshal(value)
	if err != nil {
		return value
	}
	var cloned any
	if json.Unmarshal(encoded, &cloned) != nil {
		return value
	}
	return cloned
}

func cloneUpstreamCooldownGroups(groups map[string][]map[string]any) map[string][]map[string]any {
	encoded, err := json.Marshal(groups)
	if err != nil {
		return groups
	}
	var cloned map[string][]map[string]any
	if json.Unmarshal(encoded, &cloned) != nil || cloned == nil {
		return groups
	}
	return cloned
}

func (m *upstreamCooldownMockCPA) snapshot() map[string][]map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	return cloneUpstreamCooldownGroups(m.groups)
}

func (m *upstreamCooldownMockCPA) setGroups(groups map[string][]map[string]any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.groups = cloneUpstreamCooldownGroups(groups)
}

func (m *upstreamCooldownMockCPA) dropNextPUTResponse() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dropNextPut = true
}

func upstreamCooldownTestGroups() map[string][]map[string]any {
	return map[string][]map[string]any{
		"codex": {
			{
				"name":     "primary",
				"base-url": "https://a.example.test/v1",
				"keys": []any{map[string]any{
					"api-key":       "ak-a",
					"credential-id": "cred-a",
					"auth-index":    "idx-a",
				}},
			},
			{
				"name":     "backup",
				"base-url": "https://b.example.test/v1",
				"keys": []any{map[string]any{
					"api-key":       "ak-b",
					"credential-id": "cred-b",
					"auth-index":    "idx-b",
				}},
			},
		},
	}
}

func upstreamCooldownTestTargetID(section, baseURL, apiKey string) string {
	return section + ":fp:" + resourceGroupUpstreamFingerprint(section, baseURL, apiKey)
}

func TestUpstreamCooldownRulesRequireTargetsAndMatchInOrder(t *testing.T) {
	targetA := upstreamCooldownTestTargetID("codex-api-key", "https://a.example.test/v1", "ak-a")
	targetB := upstreamCooldownTestTargetID("codex-api-key", "https://b.example.test/v1", "ak-b")
	rules := normalizeUpstreamCooldownRules([]UpstreamCooldownRule{
		{StatusCode: 503, Keywords: []string{"unavailable"}, DurationMinutes: 30, TargetIDs: []string{targetA, strings.ToUpper(targetA)}},
		{StatusCode: 503, Keywords: []string{"maintenance"}, DurationMinutes: 10, TargetIDs: []string{targetB}},
	})
	if len(rules) != 2 || len(rules[0].TargetIDs) != 1 || rules[0].TargetIDs[0] != targetA {
		t.Fatalf("normalized upstream rules = %#v", rules)
	}
	for _, invalid := range []UpstreamCooldownRule{
		{StatusCode: 503, Keywords: []string{"unavailable"}, DurationMinutes: 30},
		{StatusCode: 503, Keywords: []string{"unavailable"}, DurationMinutes: 30, TargetIDs: []string{"invalid"}},
		{StatusCode: 503, Keywords: nil, DurationMinutes: 30, TargetIDs: []string{targetA}},
		{StatusCode: 503, Keywords: []string{"unavailable"}, DurationMinutes: 0, TargetIDs: []string{targetA}},
	} {
		if _, ok := normalizeUpstreamCooldownRule(invalid); ok {
			t.Fatalf("invalid upstream rule accepted: %#v", invalid)
		}
	}
	event := upstreamCooldownEvent{StatusCode: 503, MatchText: "upstream maintenance"}
	rule, index, keyword, ok := matchUpstreamCooldownRule(rules, event, targetB)
	if !ok || index != 1 || keyword != "maintenance" || rule.DurationMinutes != 10 {
		t.Fatalf("match = (%#v, %d, %q, %t)", rule, index, keyword, ok)
	}
	if _, _, _, ok := matchUpstreamCooldownRule(rules, event, upstreamCooldownTestTargetID("codex-api-key", "https://other.example.test/v1", "ak-other")); ok {
		t.Fatal("rule without a matching target must not match")
	}
}

func TestUpstreamCooldownDisablesOnlySelectedUpstreamAndRestores(t *testing.T) {
	app := newQuotaTestApp(t)
	groups := upstreamCooldownTestGroups()
	targetA := upstreamCooldownTestTargetID("codex-api-key", "https://a.example.test/v1", "ak-a")
	mock := newUpstreamCooldownMockCPA(t, groups)
	configureKeeperTestCPA(t, app, mock.server.URL, func(cfg *AppConfig) {
		cfg.CodexKeeper.DryRun = false
		cfg.CodexKeeper.UpstreamCooldownRules = []UpstreamCooldownRule{{
			StatusCode:      503,
			Keywords:        []string{"maintenance"},
			DurationMinutes: 30,
			Description:     "上游维护",
			TargetIDs:       []string{targetA},
		}}
	})
	ctx := context.Background()
	event := upstreamCooldownEvent{StatusCode: 503, MatchText: "upstream maintenance"}

	event.AuthIndex = "idx-b"
	if err := app.processUpstreamCooldownEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	afterOther := mock.snapshot()
	if a, b := afterOther["codex"], afterOther["codex"][1]; len(a) != 2 || upstreamCooldownItemDisabled("codex-api-key", b["keys"].([]any)[0].(map[string]any)) {
		t.Fatalf("non-target upstream was changed: %#v", afterOther)
	}

	event.AuthIndex = "idx-a"
	if err := app.processUpstreamCooldownEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	afterHit := mock.snapshot()
	keyA := afterHit["codex"][0]["keys"].([]any)[0].(map[string]any)
	keyB := afterHit["codex"][1]["keys"].([]any)[0].(map[string]any)
	if !upstreamCooldownItemDisabled("codex-api-key", keyA) || upstreamCooldownItemDisabled("codex-api-key", keyB) {
		t.Fatalf("targeted cooldown states = a:%v b:%v, want only a disabled", upstreamCooldownItemDisabled("codex-api-key", keyA), upstreamCooldownItemDisabled("codex-api-key", keyB))
	}
	state, err := app.getUpstreamCooldown(ctx, targetA)
	if err != nil || state == nil || !state.Applied || state.MatchedKeyword != "maintenance" {
		t.Fatalf("cooldown state = %#v, err=%v", state, err)
	}

	if failures := app.restoreExpiredUpstreamCooldowns(ctx, time.Now().Add(31*time.Minute)); len(failures) != 0 {
		t.Fatalf("restore failures = %#v", failures)
	}
	afterExpiry := mock.snapshot()
	if upstreamCooldownItemDisabled("codex-api-key", afterExpiry["codex"][0]["keys"].([]any)[0].(map[string]any)) {
		t.Fatal("target upstream remained disabled after cooldown expiry")
	}
	if state, err := app.getUpstreamCooldown(ctx, targetA); err != nil || state != nil {
		t.Fatalf("cooldown state after expiry = %#v, err=%v", state, err)
	}
}

func TestUpstreamCooldownDoesNotRestoreAlreadyDisabledTarget(t *testing.T) {
	app := newQuotaTestApp(t)
	groups := upstreamCooldownTestGroups()
	key := groups["codex"][1]["keys"].([]any)[0].(map[string]any)
	key["excluded-models"] = []string{"*", "already-excluded"}
	targetB := upstreamCooldownTestTargetID("codex-api-key", "https://b.example.test/v1", "ak-b")
	mock := newUpstreamCooldownMockCPA(t, groups)
	configureKeeperTestCPA(t, app, mock.server.URL, func(cfg *AppConfig) {
		cfg.CodexKeeper.DryRun = false
		cfg.CodexKeeper.UpstreamCooldownRules = []UpstreamCooldownRule{{
			StatusCode:      429,
			Keywords:        []string{"rate limit"},
			DurationMinutes: 15,
			TargetIDs:       []string{targetB},
		}}
	})
	ctx := context.Background()
	event := upstreamCooldownEvent{AuthIndex: "idx-b", StatusCode: 429, MatchText: "rate limit exceeded"}
	if err := app.processUpstreamCooldownEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	if state, err := app.getUpstreamCooldown(ctx, targetB); err != nil || state != nil {
		t.Fatalf("already-disabled target created cooldown state: %#v, err=%v", state, err)
	}
	if failures := app.restoreExpiredUpstreamCooldowns(ctx, time.Now().Add(time.Hour)); len(failures) != 0 {
		t.Fatalf("restore failures = %#v", failures)
	}
	after := mock.snapshot()
	keyAfter := after["codex"][1]["keys"].([]any)[0].(map[string]any)
	if !upstreamCooldownItemDisabled("codex-api-key", keyAfter) {
		t.Fatal("already-disabled upstream was re-enabled by cooldown cleanup")
	}
}

func TestUpstreamCooldownOpenAICompatibilityUsesGroupScopeAndManualChangeCancels(t *testing.T) {
	app := newQuotaTestApp(t)
	groups := map[string][]map[string]any{
		"openai-compatibility": {
			{
				"name":     "compat-team",
				"base-url": "https://compat.example.test/v1",
				"keys": []any{
					map[string]any{"api-key": "ck-a", "credential-id": "compat-a", "auth-index": "idx-a"},
					map[string]any{"api-key": "ck-b", "credential-id": "compat-b", "auth-index": "idx-b"},
				},
			},
		},
	}
	annotations := upstreamAnnotations{
		upstreamAnnotationID("openai-compatibility", groups["openai-compatibility"][0]): {DisplayName: "Upstream A"},
	}
	options := upstreamCooldownTargetOptionsFromGroups(groups, annotations)
	if len(options) != 2 || options[0].Name != "Upstream A" || options[1].Name != "Upstream A" {
		t.Fatalf("openai compatibility target options = %#v, want two key targets", options)
	}
	targetA := ""
	for _, option := range options {
		if option.ID == upstreamCooldownTestTargetID("openai-compatibility", "https://compat.example.test/v1", "ck-a") {
			targetA = option.ID
		}
	}
	if targetA == "" {
		t.Fatalf("compat-a target missing from %#v", options)
	}
	mock := newUpstreamCooldownMockCPA(t, groups)
	configureKeeperTestCPA(t, app, mock.server.URL, func(cfg *AppConfig) {
		cfg.CodexKeeper.DryRun = false
		cfg.CodexKeeper.UpstreamCooldownRules = []UpstreamCooldownRule{{
			StatusCode:      503,
			Keywords:        []string{"unavailable"},
			DurationMinutes: 20,
			TargetIDs:       []string{targetA},
		}}
	})
	ctx := context.Background()
	event := upstreamCooldownEvent{StatusCode: 503, MatchText: "service unavailable"}
	event.AuthIndex = "idx-b"
	if err := app.processUpstreamCooldownEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	if keeperBool(mock.snapshot()["openai-compatibility"][0]["disabled"]) {
		t.Fatal("unselected compatibility key should not cool its provider group")
	}

	event.AuthIndex = "idx-a"
	if err := app.processUpstreamCooldownEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	disabledGroups := mock.snapshot()
	if !keeperBool(disabledGroups["openai-compatibility"][0]["disabled"]) {
		t.Fatal("selected compatibility key did not cool the provider group")
	}
	controlID := upstreamCooldownGroupControlID("openai-compatibility", "compat-team", "https://compat.example.test/v1")
	state, err := app.getUpstreamCooldown(ctx, controlID)
	if err != nil || state == nil || !state.Applied || state.TargetID != targetA {
		t.Fatalf("compat cooldown state = %#v, err=%v", state, err)
	}

	// A manual enable from upstream management must cancel the helper-owned
	// cooldown so a later timer cannot disable or re-enable the group again.
	manualGroups := cloneUpstreamCooldownGroups(disabledGroups)
	manualGroups["openai-compatibility"][0]["disabled"] = false
	mock.setGroups(manualGroups)
	staleObservedAt := time.Now().Add(-time.Minute)
	app.clearUpstreamCooldownsAfterManualMutation(
		ctx,
		"openai-compatibility",
		disabledGroups["openai-compatibility"],
		manualGroups["openai-compatibility"],
	)
	if state, err := app.getUpstreamCooldown(ctx, controlID); err != nil || state != nil {
		t.Fatalf("manual change did not clear cooldown state: %#v, err=%v", state, err)
	}
	event.ObservedAt = staleObservedAt
	if err := app.processUpstreamCooldownEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	if keeperBool(mock.snapshot()["openai-compatibility"][0]["disabled"]) {
		t.Fatal("queued failure observed before manual enable re-disabled the provider group")
	}
	if state, err := app.getUpstreamCooldown(ctx, controlID); err != nil || state != nil {
		t.Fatalf("queued event recreated cooldown state after manual enable: %#v, err=%v", state, err)
	}
}

func TestUpstreamCooldownUsageIngestQueuesTargetResolutionPayload(t *testing.T) {
	app := newQuotaTestApp(t)
	app.keeperCooldowns = NewKeeperCooldownRunner(app)
	cfg, err := app.loadConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	cfg.CodexKeeper.UpstreamCooldownRules = []UpstreamCooldownRule{{
		StatusCode:      503,
		Keywords:        []string{"maintenance"},
		DurationMinutes: 30,
		TargetIDs:       []string{upstreamCooldownTestTargetID("codex-api-key", "https://a.example.test/v1", "ak-a")},
	}}
	raw := `{"failed":true,"auth_index":"idx-a","provider":"codex","auth_type":"apikey","source":"ak-a","fail":{"status_code":503,"body":"upstream maintenance"}}`
	app.enqueueKeeperCooldownUsage(cfg, raw)
	select {
	case event := <-app.keeperCooldowns.upstreamEvents:
		if event.AuthIndex != "idx-a" || event.Provider != "codex" || event.Auth != "apikey" || event.SourceKey == "" || event.StatusCode != 503 || !strings.Contains(event.MatchText, "maintenance") {
			t.Fatalf("queued upstream event = %#v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("upstream cooldown event was not queued")
	}
}

func TestUpstreamCooldownSettingsPersistAndResponseIncludesRules(t *testing.T) {
	app := newQuotaTestApp(t)
	ctx := context.Background()
	cfg, err := app.loadConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := validateUpstreamCooldownRules([]UpstreamCooldownRule{{
		StatusCode:      429,
		Keywords:        []string{"rate limit", "too many requests"},
		DurationMinutes: 15,
		Description:     "限流",
		TargetIDs: []string{
			upstreamCooldownTestTargetID("codex-api-key", "https://a.example.test/v1", "ak-a"),
			upstreamCooldownTestTargetID("openai-compatibility", "https://compat.example.test/v1", "ck-a"),
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	cfg.CodexKeeper.UpstreamCooldownRules = rules
	if err := app.saveConfig(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := app.loadConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.CodexKeeper.UpstreamCooldownRules) != 1 || len(loaded.CodexKeeper.UpstreamCooldownRules[0].TargetIDs) != 2 {
		t.Fatalf("persisted upstream rules = %#v", loaded.CodexKeeper.UpstreamCooldownRules)
	}
	response := keeperSettingsResponse(loaded, &AuthUser{IsAdmin: true})
	if _, ok := response["upstream_cooldown_rules"]; !ok {
		t.Fatalf("settings response missing upstream_cooldown_rules: %#v", response)
	}
}

func TestUpstreamCooldownSettingsAPIListsTargetsAndRejectsEmptyTargets(t *testing.T) {
	app := newQuotaTestApp(t)
	groups := upstreamCooldownTestGroups()
	mock := newUpstreamCooldownMockCPA(t, groups)
	configureKeeperTestCPA(t, app, mock.server.URL, nil)
	if got := keeperEndpointPermission([]string{"upstream-cooldown-targets"}, http.MethodGet); got != permissionCredentialsView {
		t.Fatalf("upstream cooldown target permission = %q, want %q", got, permissionCredentialsView)
	}

	var targets struct {
		Targets []upstreamCooldownTargetOption `json:"targets"`
	}
	recorder := httptest.NewRecorder()
	if err := app.handleUpstreamCooldownTargets(recorder, httptest.NewRequest(http.MethodGet, "/api/codex-keeper/upstream-cooldown-targets", nil), &AuthUser{Permissions: []string{permissionCredentialsView, permissionUpstreamsView}}); err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(recorder.Body).Decode(&targets); err != nil {
		t.Fatal(err)
	}
	if len(targets.Targets) != 2 || targets.Targets[0].ID == "" || targets.Targets[0].KeyHint == "" {
		t.Fatalf("cooldown targets = %#v", targets.Targets)
	}
	invalidBody, _ := json.Marshal(map[string]any{
		"upstream_cooldown_rules": []map[string]any{{
			"status_code":      503,
			"keywords":         []string{"maintenance"},
			"duration_minutes": 30,
			"target_ids":       []string{},
		}},
	})
	recorder = httptest.NewRecorder()
	err := app.updateKeeperSettings(recorder, httptest.NewRequest(http.MethodPut, "/api/codex-keeper/settings", strings.NewReader(string(invalidBody))), &AuthUser{Permissions: []string{permissionCredentialInspectionManage, permissionUpstreamsManage}})
	if err == nil {
		t.Fatalf("empty targets were accepted: err=%v body=%s", err, recorder.Body.String())
	}

	targetA := upstreamCooldownTestTargetID("codex-api-key", "https://a.example.test/v1", "ak-a")
	validBody, _ := json.Marshal(map[string]any{
		"upstream_cooldown_rules": []map[string]any{{
			"status_code":      503,
			"keywords":         []string{"maintenance"},
			"duration_minutes": 30,
			"description":      "上游维护",
			"target_ids":       []string{targetA},
		}},
	})
	recorder = httptest.NewRecorder()
	if err := app.updateKeeperSettings(recorder, httptest.NewRequest(http.MethodPut, "/api/codex-keeper/settings", strings.NewReader(string(validBody))), &AuthUser{Permissions: []string{permissionCredentialInspectionManage, permissionUpstreamsManage}}); err != nil {
		t.Fatal(err)
	}
	var settings struct {
		Rules []UpstreamCooldownRule `json:"upstream_cooldown_rules"`
	}
	if err := json.NewDecoder(recorder.Body).Decode(&settings); err != nil {
		t.Fatal(err)
	}
	if len(settings.Rules) != 1 || len(settings.Rules[0].TargetIDs) != 1 || settings.Rules[0].TargetIDs[0] != targetA {
		t.Fatalf("settings upstream rules = %#v", settings.Rules)
	}
}

func TestUpstreamCooldownTargetIDIgnoresCredentialIDChanges(t *testing.T) {
	groups := upstreamCooldownTestGroups()
	before := upstreamCooldownTargetOptionsFromGroups(groups, nil)
	key := groups["codex"][0]["keys"].([]any)[0].(map[string]any)
	delete(key, "credential-id")
	withoutCredentialID := upstreamCooldownTargetOptionsFromGroups(groups, nil)
	key["credential-id"] = "credential-renamed"
	want := upstreamCooldownTestTargetID("codex-api-key", "https://a.example.test/v1", "ak-a")
	after := upstreamCooldownTargetOptionsFromGroups(groups, upstreamAnnotations{want: {DisplayName: "Tokyo"}})
	for name, options := range map[string][]upstreamCooldownTargetOption{
		"before": before, "without credential-id": withoutCredentialID, "after": after,
	} {
		found := false
		for _, option := range options {
			if option.ID == want {
				if name == "after" && option.Name != "Tokyo" {
					t.Fatal("display name missing from cooldown target")
				}
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("%s targets = %#v, want stable ID %q", name, options, want)
		}
	}
}

func TestUpstreamCooldownLostPutResponseKeepsAppliedState(t *testing.T) {
	app := newQuotaTestApp(t)
	groups := upstreamCooldownTestGroups()
	targetA := upstreamCooldownTestTargetID("codex-api-key", "https://a.example.test/v1", "ak-a")
	mock := newUpstreamCooldownMockCPA(t, groups)
	configureKeeperTestCPA(t, app, mock.server.URL, func(cfg *AppConfig) {
		cfg.CodexKeeper.DryRun = false
		cfg.CodexKeeper.UpstreamCooldownRules = []UpstreamCooldownRule{{
			StatusCode:      503,
			Keywords:        []string{"maintenance"},
			DurationMinutes: 30,
			TargetIDs:       []string{targetA},
		}}
	})
	mock.dropNextPUTResponse()
	ctx := context.Background()
	event := upstreamCooldownEvent{AuthIndex: "idx-a", StatusCode: 503, MatchText: "upstream maintenance"}
	if err := app.processUpstreamCooldownEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	key := mock.snapshot()["codex"][0]["keys"].([]any)[0].(map[string]any)
	if !upstreamCooldownItemDisabled("codex-api-key", key) {
		t.Fatal("Core accepted the disable write but the cooldown target is enabled")
	}
	state, err := app.getUpstreamCooldown(ctx, targetA)
	if err != nil || state == nil || !state.Applied {
		t.Fatalf("lost response cooldown state = %#v, err=%v", state, err)
	}
}

func TestUpstreamCooldownPendingRowRestoresAfterRestart(t *testing.T) {
	app := newQuotaTestApp(t)
	groups := upstreamCooldownTestGroups()
	key := groups["codex"][0]["keys"].([]any)[0].(map[string]any)
	key["excluded-models"] = []string{"*"}
	targetA := upstreamCooldownTestTargetID("codex-api-key", "https://a.example.test/v1", "ak-a")
	mock := newUpstreamCooldownMockCPA(t, groups)
	configureKeeperTestCPA(t, app, mock.server.URL, nil)
	now := time.Now().In(appTimeLocation)
	if err := app.upsertUpstreamCooldown(context.Background(), upstreamCooldownState{
		ControlID: targetA, TargetID: targetA, TargetLabel: "pending", Section: "codex-api-key",
		StartedAt: now.Add(-time.Hour), CooldownUntil: now.Add(-time.Minute), Applied: false,
		CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	restarted := &App{db: app.db}
	failures := restarted.restoreExpiredUpstreamCooldowns(context.Background(), now)
	if len(failures) != 0 {
		t.Fatalf("pending restore failures = %#v", failures)
	}
	restored := mock.snapshot()["codex"][0]["keys"].([]any)[0].(map[string]any)
	if upstreamCooldownItemDisabled("codex-api-key", restored) {
		t.Fatal("pending cooldown accepted before crash remained disabled after restart expiry")
	}
	if state, err := restarted.getUpstreamCooldown(context.Background(), targetA); err != nil || state != nil {
		t.Fatalf("pending cooldown row after restart restore = %#v, err=%v", state, err)
	}
}

func TestUpstreamCooldownPreservesExplicitEmptyExcludedModels(t *testing.T) {
	app := newQuotaTestApp(t)
	groups := upstreamCooldownTestGroups()
	key := groups["codex"][0]["keys"].([]any)[0].(map[string]any)
	key["excluded-models"] = []string{}
	targetA := upstreamCooldownTestTargetID("codex-api-key", "https://a.example.test/v1", "ak-a")
	mock := newUpstreamCooldownMockCPA(t, groups)
	configureKeeperTestCPA(t, app, mock.server.URL, func(cfg *AppConfig) {
		cfg.CodexKeeper.DryRun = false
		cfg.CodexKeeper.UpstreamCooldownRules = []UpstreamCooldownRule{{
			StatusCode: 503, Keywords: []string{"maintenance"}, DurationMinutes: 10, TargetIDs: []string{targetA},
		}}
	})
	ctx := context.Background()
	event := upstreamCooldownEvent{AuthIndex: "idx-a", StatusCode: 503, MatchText: "maintenance"}
	if err := app.processUpstreamCooldownEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	state, err := app.getUpstreamCooldown(ctx, targetA)
	if err != nil || state == nil || !state.OriginalExcludedEmpty {
		t.Fatalf("explicit empty metadata = %#v, err=%v", state, err)
	}
	if failures := app.restoreExpiredUpstreamCooldowns(ctx, time.Now().Add(time.Hour)); len(failures) != 0 {
		t.Fatalf("restore failures = %#v", failures)
	}
	restored := mock.snapshot()["codex"][0]["keys"].([]any)[0].(map[string]any)
	raw, exists := restored["excluded-models"]
	if !exists || len(upstreamCooldownExcludedModels(raw)) != 0 {
		t.Fatalf("explicit empty excluded-models was not preserved: %#v", restored)
	}
}

func TestUpstreamCooldownOpenAIGroupControlIDSurvivesMemberChanges(t *testing.T) {
	app := newQuotaTestApp(t)
	groups := map[string][]map[string]any{
		"openai-compatibility": {{
			"name": "compat-team", "base-url": "https://compat.example.test/v1",
			"keys": []any{map[string]any{"api-key": "ck-a", "auth-index": "idx-a"}},
		}},
	}
	targetA := upstreamCooldownTestTargetID("openai-compatibility", "https://compat.example.test/v1", "ck-a")
	mock := newUpstreamCooldownMockCPA(t, groups)
	configureKeeperTestCPA(t, app, mock.server.URL, func(cfg *AppConfig) {
		cfg.CodexKeeper.DryRun = false
		cfg.CodexKeeper.UpstreamCooldownRules = []UpstreamCooldownRule{{
			StatusCode: 503, Keywords: []string{"unavailable"}, DurationMinutes: 20, TargetIDs: []string{targetA},
		}}
	})
	ctx := context.Background()
	if err := app.processUpstreamCooldownEvent(ctx, upstreamCooldownEvent{AuthIndex: "idx-a", StatusCode: 503, MatchText: "unavailable"}); err != nil {
		t.Fatal(err)
	}
	controlID := upstreamCooldownGroupControlID("openai-compatibility", "compat-team", "https://compat.example.test/v1")
	updated := mock.snapshot()
	updated["openai-compatibility"][0]["keys"] = append(updated["openai-compatibility"][0]["keys"].([]any), map[string]any{"api-key": "ck-new"})
	if got := upstreamCooldownGroupControlID("openai-compatibility", "compat-team", "https://compat.example.test/v1"); got != controlID {
		t.Fatalf("group control ID changed with membership: before=%q after=%q", controlID, got)
	}
	mock.setGroups(updated)
	if failures := app.restoreExpiredUpstreamCooldowns(ctx, time.Now().Add(time.Hour)); len(failures) != 0 {
		t.Fatalf("restore failures after group membership change = %#v", failures)
	}
	if keeperBool(mock.snapshot()["openai-compatibility"][0]["disabled"]) {
		t.Fatal("OpenAI compatibility group stayed disabled after membership change and expiry")
	}
}

func TestUpstreamCooldownOpenAIFallsBackToSourceKeyWithoutAuthIndex(t *testing.T) {
	app := newQuotaTestApp(t)
	groups := map[string][]map[string]any{
		"openai-compatibility": {{
			"name": "compat-team", "base-url": "https://compat.example.test/v1",
			"keys": []any{
				map[string]any{"api-key": "ck-a", "auth-index": "idx-a"},
				map[string]any{"api-key": "ck-b", "auth-index": "idx-b"},
			},
		}},
	}
	targetA := upstreamCooldownTestTargetID("openai-compatibility", "https://compat.example.test/v1", "ck-a")
	mock := newUpstreamCooldownMockCPA(t, groups)
	configureKeeperTestCPA(t, app, mock.server.URL, func(cfg *AppConfig) {
		cfg.CodexKeeper.DryRun = false
		cfg.CodexKeeper.UpstreamCooldownRules = []UpstreamCooldownRule{{
			StatusCode: 503, Keywords: []string{"unavailable"}, DurationMinutes: 20, TargetIDs: []string{targetA},
		}}
	})
	source := "ck-a"
	sourceHash := usageSourceKey(&source)
	event := upstreamCooldownEvent{
		AuthIndex: "idx-a", Provider: "openai-compatible-compat-team", Auth: "apikey",
		SourceKey: *sourceHash, StatusCode: 503, MatchText: "unavailable",
	}
	ctx := context.Background()
	if err := app.processUpstreamCooldownEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	controlID := upstreamCooldownGroupControlID("openai-compatibility", "compat-team", "https://compat.example.test/v1")
	state, err := app.getUpstreamCooldown(ctx, controlID)
	if err != nil || state == nil {
		t.Fatalf("initial OpenAI cooldown = %#v, err=%v", state, err)
	}
	disabled := mock.snapshot()
	for _, raw := range disabled["openai-compatibility"][0]["keys"].([]any) {
		delete(raw.(map[string]any), "auth-index")
	}
	mock.setGroups(disabled)
	state.CooldownUntil = time.Now().Add(time.Minute)
	if err := app.upsertUpstreamCooldown(ctx, *state); err != nil {
		t.Fatal(err)
	}
	event.ObservedAt = time.Now().Add(time.Second)
	if err := app.processUpstreamCooldownEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	extended, err := app.getUpstreamCooldown(ctx, controlID)
	if err != nil || extended == nil || !extended.CooldownUntil.After(time.Now().Add(10*time.Minute)) {
		t.Fatalf("cooldown was not extended via source_key fallback: %#v, err=%v", extended, err)
	}
}

func TestUpstreamCooldownRequiresUpstreamPermissions(t *testing.T) {
	app := newQuotaTestApp(t)
	inspector := &AuthUser{Permissions: []string{permissionCredentialInspectionManage}}
	viewer := &AuthUser{Permissions: []string{permissionCredentialInspectionManage, permissionUpstreamsView}}
	denied := &AuthUser{Permissions: []string{permissionCredentialInspectionManage, permissionUpstreamsManage}, DeniedPermissions: []string{permissionUpstreamsView}}
	expectForbidden := func(err error) {
		t.Helper()
		if e, ok := err.(*AppError); !ok || e.Status != http.StatusForbidden {
			t.Fatalf("want 403, got %v", err)
		}
	}
	for _, user := range []*AuthUser{inspector, denied} {
		expectForbidden(app.handleUpstreamCooldownTargets(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/codex-keeper/upstream-cooldown-targets", nil), user))
		if _, ok := keeperSettingsResponse(AppConfig{}, user)["upstream_cooldown_rules"]; ok {
			t.Fatal("upstream rules exposed without upstream view")
		}
	}
	if _, ok := keeperSettingsResponse(AppConfig{}, viewer)["upstream_cooldown_rules"]; !ok {
		t.Fatal("upstream viewer cannot read rules")
	}
	for _, user := range []*AuthUser{inspector, viewer, denied} {
		expectForbidden(app.updateKeeperSettings(httptest.NewRecorder(), httptest.NewRequest(http.MethodPut, "/api/codex-keeper/settings", strings.NewReader(`{"upstream_cooldown_rules":[]}`)), user))
	}
	w := httptest.NewRecorder()
	if err := app.updateKeeperSettings(w, httptest.NewRequest(http.MethodPut, "/api/codex-keeper/settings", strings.NewReader(`{"worker_threads":3}`)), inspector); err != nil || strings.Contains(w.Body.String(), "upstream_cooldown_rules") {
		t.Fatalf("ordinary update: %v, %s", err, w.Body.String())
	}
}
