package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type keeperCooldownMockCPA struct {
	mu           sync.Mutex
	files        map[string]map[string]any
	disabled     map[string]bool
	disableCalls int
	enableCalls  int
	server       *httptest.Server
}

func newKeeperCooldownMockCPA(t *testing.T, files ...map[string]any) *keeperCooldownMockCPA {
	t.Helper()
	mock := &keeperCooldownMockCPA{
		files:    map[string]map[string]any{},
		disabled: map[string]bool{},
	}
	for _, file := range files {
		name := keeperString(file["name"])
		copied := map[string]any{}
		for key, value := range file {
			copied[key] = value
		}
		mock.files[name] = copied
		mock.disabled[name] = keeperBool(file["disabled"])
	}
	mock.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v8/management/credentials":
			http.Error(w, "not found", http.StatusNotFound)
		case r.Method == http.MethodGet && r.URL.Path == "/v0/management/auth-files":
			mock.mu.Lock()
			items := make([]map[string]any, 0, len(mock.files))
			for name, file := range mock.files {
				item := map[string]any{}
				for key, value := range file {
					item[key] = value
				}
				item["disabled"] = mock.disabled[name]
				items = append(items, item)
			}
			mock.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"files": items})
		case r.Method == http.MethodPatch && r.URL.Path == "/v0/management/auth-files/status":
			var payload struct {
				Name     string `json:"name"`
				Disabled bool   `json:"disabled"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				http.Error(w, "invalid", http.StatusBadRequest)
				return
			}
			mock.mu.Lock()
			mock.disabled[payload.Name] = payload.Disabled
			if payload.Disabled {
				mock.disableCalls++
			} else {
				mock.enableCalls++
			}
			mock.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "disabled": payload.Disabled})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(mock.server.Close)
	return mock
}

func (m *keeperCooldownMockCPA) isDisabled(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.disabled[name]
}

func (m *keeperCooldownMockCPA) counts() (int, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.disableCalls, m.enableCalls
}

func TestKeeperCooldownRulesMatchInOrderAndRequireStatusCodeAndKeyword(t *testing.T) {
	rules := normalizeKeeperCooldownRules([]KeeperCooldownRule{
		{StatusCode: 503, Keywords: []string{"unavailable", "UNAVAILABLE", "maintenance"}, DurationMinutes: 30, Description: "服务不可用"},
		{StatusCode: 503, Keywords: []string{"maintenance"}, DurationMinutes: 10, Description: "维护"},
		{StatusCode: 429, Keywords: []string{"rate limit"}, DurationMinutes: 15, Description: "限流"},
	})
	if got := len(rules); got != 3 {
		t.Fatalf("normalized rule count = %d, want 3", got)
	}
	if got := len(rules[0].Keywords); got != 2 {
		t.Fatalf("duplicate keyword was not removed: %#v", rules[0].Keywords)
	}
	rule, index, keyword, ok := matchKeeperCooldownRule(rules, keeperUsageFailure{
		StatusCode: 503,
		MatchText:  strings.ToLower(`{"error":{"message":"upstream maintenance in progress"}}`),
	})
	if !ok || index != 0 || keyword != "maintenance" || rule.DurationMinutes != 30 {
		t.Fatalf("match = (%#v, %d, %q, %t), want first ordered rule", rule, index, keyword, ok)
	}
	if _, _, _, ok := matchKeeperCooldownRule(rules, keeperUsageFailure{StatusCode: 500, MatchText: "maintenance"}); ok {
		t.Fatal("different status code must not match")
	}
	if _, _, _, ok := matchKeeperCooldownRule(rules, keeperUsageFailure{StatusCode: 503, MatchText: "healthy"}); ok {
		t.Fatal("missing keyword must not match")
	}
	for _, invalid := range []KeeperCooldownRule{
		{StatusCode: 399, Keywords: []string{"x"}, DurationMinutes: 1},
		{StatusCode: 503, Keywords: nil, DurationMinutes: 1},
		{StatusCode: 503, Keywords: []string{"x"}, DurationMinutes: 0},
	} {
		if _, err := validateKeeperCooldownRules([]KeeperCooldownRule{invalid}); err == nil {
			t.Fatalf("invalid rule was accepted: %#v", invalid)
		}
	}
}

func TestKeeperCooldownDisablesExtendsAndRestoresWholeCredential(t *testing.T) {
	app := newQuotaTestApp(t)
	cpa := newKeeperCooldownMockCPA(t, map[string]any{
		"name":       "codex-a.json",
		"auth_index": "idx-a",
		"type":       "codex",
	})
	configureKeeperTestCPA(t, app, cpa.server.URL, func(cfg *AppConfig) {
		cfg.CodexKeeper.DryRun = false
		cfg.CodexKeeper.CooldownRules = []KeeperCooldownRule{
			{StatusCode: 503, Keywords: []string{"maintenance", "unavailable"}, DurationMinutes: 30, Description: "服务不可用"},
			{StatusCode: 429, Keywords: []string{"rate limit"}, DurationMinutes: 120, Description: "限流"},
		}
	})
	ctx := context.Background()
	if err := app.processKeeperCooldownEvent(ctx, keeperCooldownEvent{
		AuthIndex:  "idx-a",
		StatusCode: 503,
		RuleIndex:  0,
		Rule:       KeeperCooldownRule{StatusCode: 503, Keywords: []string{"maintenance"}, DurationMinutes: 30, Description: "服务不可用"},
		Keyword:    "maintenance",
	}); err != nil {
		t.Fatalf("process first cooldown: %v", err)
	}
	if !cpa.isDisabled("codex-a.json") {
		t.Fatal("credential was not disabled")
	}
	first, err := app.getKeeperCooldown(ctx, "codex-a.json")
	if err != nil || first == nil || !first.Applied || first.RuleOrder != 1 || first.MatchedStatusCode != 503 {
		t.Fatalf("stored first cooldown = %#v, err=%v", first, err)
	}
	firstUntil := first.CooldownUntil
	if err := app.processKeeperCooldownEvent(ctx, keeperCooldownEvent{
		AuthIndex:  "idx-a",
		StatusCode: 429,
		RuleIndex:  1,
		Rule:       KeeperCooldownRule{StatusCode: 429, Keywords: []string{"rate limit"}, DurationMinutes: 120, Description: "限流"},
		Keyword:    "rate limit",
	}); err != nil {
		t.Fatalf("extend cooldown: %v", err)
	}
	second, err := app.getKeeperCooldown(ctx, "codex-a.json")
	if err != nil || second == nil || second.RuleOrder != 2 || !second.CooldownUntil.After(firstUntil) {
		t.Fatalf("extended cooldown = %#v, firstUntil=%v, err=%v", second, firstUntil, err)
	}
	disableCalls, enableCalls := cpa.counts()
	if disableCalls != 1 || enableCalls != 0 {
		t.Fatalf("status patches = disable %d enable %d, want 1/0", disableCalls, enableCalls)
	}
	cfg, err := app.loadConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	accounts, degraded, err := app.listKeeperCredentials(ctx, cfg)
	if err != nil || degraded || len(accounts) != 1 {
		t.Fatalf("listKeeperCredentials = (%d, %t, %v)", len(accounts), degraded, err)
	}
	if accounts[0].CooldownUntil == nil || accounts[0].CooldownReason == nil || *accounts[0].CooldownReason != "限流" || !accounts[0].Disabled {
		t.Fatalf("account cooldown overlay = %#v", accounts[0])
	}
	if failures := app.restoreExpiredKeeperCooldowns(ctx, second.CooldownUntil.Add(time.Second)); len(failures) != 0 {
		t.Fatalf("restore failures = %#v", failures)
	}
	if cpa.isDisabled("codex-a.json") {
		t.Fatal("credential was not re-enabled after cooldown expiry")
	}
	if row, err := app.getKeeperCooldown(ctx, "codex-a.json"); err != nil || row != nil {
		t.Fatalf("cooldown row after restore = %#v, err=%v", row, err)
	}
	disableCalls, enableCalls = cpa.counts()
	if disableCalls != 1 || enableCalls != 1 {
		t.Fatalf("status patches after restore = disable %d enable %d, want 1/1", disableCalls, enableCalls)
	}
}

func TestKeeperCooldownSkipsDryRunAndAlreadyDisabledCredentials(t *testing.T) {
	for _, tc := range []struct {
		name     string
		dryRun   bool
		disabled bool
	}{
		{name: "dry-run", dryRun: true},
		{name: "already-disabled", disabled: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := newQuotaTestApp(t)
			cpa := newKeeperCooldownMockCPA(t, map[string]any{
				"name":       "codex-a.json",
				"auth_index": "idx-a",
				"type":       "codex",
				"disabled":   tc.disabled,
			})
			configureKeeperTestCPA(t, app, cpa.server.URL, func(cfg *AppConfig) {
				cfg.CodexKeeper.DryRun = tc.dryRun
			})
			if err := app.processKeeperCooldownEvent(context.Background(), keeperCooldownEvent{
				AuthIndex:  "idx-a",
				StatusCode: 503,
				RuleIndex:  0,
				Rule:       KeeperCooldownRule{StatusCode: 503, Keywords: []string{"maintenance"}, DurationMinutes: 30},
				Keyword:    "maintenance",
			}); err != nil {
				t.Fatal(err)
			}
			disableCalls, _ := cpa.counts()
			if disableCalls != 0 {
				t.Fatalf("disable calls = %d, want 0", disableCalls)
			}
			if row, err := app.getKeeperCooldown(context.Background(), "codex-a.json"); err != nil || row != nil {
				t.Fatalf("unexpected cooldown row = %#v, err=%v", row, err)
			}
		})
	}
}

func TestKeeperCooldownManualActionClearsHelperState(t *testing.T) {
	app := newQuotaTestApp(t)
	cpa := newKeeperCooldownMockCPA(t, map[string]any{
		"name":       "codex-a.json",
		"auth_index": "idx-a",
		"type":       "codex",
	})
	configureKeeperTestCPA(t, app, cpa.server.URL, func(cfg *AppConfig) {
		cfg.CodexKeeper.DryRun = false
	})
	ctx := context.Background()
	if err := app.processKeeperCooldownEvent(ctx, keeperCooldownEvent{
		AuthIndex:  "idx-a",
		StatusCode: 503,
		Rule:       KeeperCooldownRule{StatusCode: 503, Keywords: []string{"maintenance"}, DurationMinutes: 30},
		Keyword:    "maintenance",
	}); err != nil {
		t.Fatal(err)
	}
	if err := app.setKeeperAccountDisabled(ctx, "codex-a.json", false); err != nil {
		t.Fatalf("manual enable: %v", err)
	}
	if cpa.isDisabled("codex-a.json") {
		t.Fatal("manual enable did not re-enable credential")
	}
	if row, err := app.getKeeperCooldown(ctx, "codex-a.json"); err != nil || row != nil {
		t.Fatalf("manual action left cooldown row = %#v, err=%v", row, err)
	}
}

func TestKeeperCooldownManualDisableClearsCooldownAndDerivesManualSource(t *testing.T) {
	app := newQuotaTestApp(t)
	cpa := newKeeperCooldownMockCPA(t, map[string]any{
		"name":       "codex-a.json",
		"auth_index": "idx-a",
		"type":       "codex",
	})
	configureKeeperTestCPA(t, app, cpa.server.URL, func(cfg *AppConfig) {
		cfg.CodexKeeper.DryRun = false
	})
	ctx := context.Background()
	if _, _, err := app.syncKeeperAccountList(ctx); err != nil {
		t.Fatalf("sync keeper account list: %v", err)
	}
	if err := app.processKeeperCooldownEvent(ctx, keeperCooldownEvent{
		AuthIndex:  "idx-a",
		StatusCode: 503,
		Rule:       KeeperCooldownRule{StatusCode: 503, Keywords: []string{"maintenance"}, DurationMinutes: 30, Description: "服务不可用"},
		Keyword:    "maintenance",
	}); err != nil {
		t.Fatalf("process cooldown: %v", err)
	}

	if err := app.setKeeperAccountDisabled(ctx, "codex-a.json", true); err != nil {
		t.Fatalf("manual disable: %v", err)
	}
	if !cpa.isDisabled("codex-a.json") {
		t.Fatal("manual disable re-enabled credential")
	}
	if row, err := app.getKeeperCooldown(ctx, "codex-a.json"); err != nil || row != nil {
		t.Fatalf("manual disable left cooldown row = %#v, err=%v", row, err)
	}
	state, err := app.getKeeperState(ctx, "codex-a.json")
	if err != nil {
		t.Fatalf("get keeper state: %v", err)
	}
	if !state.Disabled || state.LatestAction != nil {
		t.Fatalf("persisted state after manual disable = %#v, want disabled without helper action", state)
	}

	cfg, err := app.loadConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	accounts, degraded, err := app.listKeeperCredentials(ctx, cfg)
	if err != nil || degraded || len(accounts) != 1 {
		t.Fatalf("listKeeperCredentials = (%d, %t, %v), want one non-degraded account", len(accounts), degraded, err)
	}
	response := app.keeperAccountResponses(accounts, nil)
	if len(response) != 1 {
		t.Fatalf("account responses length = %d, want 1", len(response))
	}
	if !response[0].Disabled || response[0].DisabledSource != "manual" || response[0].CooldownUntil != nil {
		t.Fatalf("response after manual disable = %#v, want disabled manual without cooldown", response[0])
	}
}

func TestKeeperManualDisableSurvivesInspectionAsManualSource(t *testing.T) {
	app := newQuotaTestApp(t)
	const authName = "manual-bad.json"
	var mu sync.Mutex
	remoteDisabled := false
	statusPatchCalls := 0
	usageCalls := 0
	detail := map[string]any{
		"name":         authName,
		"type":         "codex",
		"email":        "manual-bad@example.invalid",
		"account_type": "free",
		"access_token": "bad-token",
		"auth_index":   "manual-bad-index",
		"priority":     4,
		"disabled":     false,
	}
	cpa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v0/management/auth-files":
			mu.Lock()
			disabled := remoteDisabled
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"files": []map[string]any{{"name": authName, "type": "codex", "auth_index": "manual-bad-index", "disabled": disabled}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v0/management/auth-files/download":
			if r.URL.Query().Get("name") != authName {
				http.NotFound(w, r)
				return
			}
			mu.Lock()
			copied := make(map[string]any, len(detail))
			for key, value := range detail {
				copied[key] = value
			}
			copied["disabled"] = remoteDisabled
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(copied)
		case r.Method == http.MethodPost && r.URL.Path == "/v0/management/api-call":
			mu.Lock()
			usageCalls++
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status_code": http.StatusUnauthorized,
				"body": map[string]any{
					"error":  map[string]any{"message": "unauthorized", "code": "token_invalidated"},
					"status": http.StatusUnauthorized,
				},
			})
		case r.Method == http.MethodPatch && r.URL.Path == "/v0/management/auth-files/status":
			var payload struct {
				Name     string `json:"name"`
				Disabled bool   `json:"disabled"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			mu.Lock()
			statusPatchCalls++
			remoteDisabled = payload.Disabled
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
		case r.Method == http.MethodPatch && r.URL.Path == "/v0/management/auth-files/fields":
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer cpa.Close()

	configureKeeperTestCPA(t, app, cpa.URL, func(cfg *AppConfig) {
		cfg.CodexKeeper.DryRun = false
	})
	ctx := context.Background()
	if err := app.setKeeperAccountDisabled(ctx, authName, true); err != nil {
		t.Fatalf("manual disable without existing state: %v", err)
	}
	state, err := app.getKeeperState(ctx, authName)
	if err != nil {
		t.Fatalf("get keeper state after manual disable: %v", err)
	}
	if !state.Disabled || state.LatestAction != nil {
		t.Fatalf("state after manual disable = %#v, want disabled without automatic action", state)
	}

	cfg, err := app.loadConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	result := app.processKeeperAuth(ctx, cfg, map[string]any{"name": authName, "type": "codex"}, func(string) {}, true)
	if result.LastStatusCode == nil || *result.LastStatusCode != http.StatusUnauthorized {
		t.Fatalf("inspection last_status_code = %v, want 401", result.LastStatusCode)
	}
	if result.LatestAction != nil {
		t.Fatalf("manual-disabled inspection latest_action = %q, want nil", *result.LatestAction)
	}
	state, err = app.getKeeperState(ctx, authName)
	if err != nil {
		t.Fatalf("get keeper state after inspection: %v", err)
	}
	if !state.Disabled || state.LatestAction != nil || state.LastStatusCode == nil || *state.LastStatusCode != http.StatusUnauthorized {
		t.Fatalf("state after inspection = %#v, want manual-disabled with 401 diagnosis", state)
	}

	accounts, degraded, err := app.listKeeperCredentials(ctx, cfg)
	if err != nil || degraded || len(accounts) != 1 {
		t.Fatalf("listKeeperCredentials = (%d, %t, %v), want one non-degraded account", len(accounts), degraded, err)
	}
	response := app.keeperAccountResponses(accounts, nil)
	if len(response) != 1 || !response[0].Disabled || response[0].DisabledSource != "manual" {
		t.Fatalf("response after inspection = %#v, want manual disabled source", response)
	}
	mu.Lock()
	defer mu.Unlock()
	if statusPatchCalls != 1 || usageCalls != 1 {
		t.Fatalf("remote calls = status %d / usage %d, want 1 / 1", statusPatchCalls, usageCalls)
	}
}

func TestKeeperCooldownStateSurvivesRestart(t *testing.T) {
	t.Setenv("CPA_HELPER_DATA_DIR", t.TempDir())
	cpa := newKeeperCooldownMockCPA(t, map[string]any{
		"name":       "codex-a.json",
		"auth_index": "idx-a",
		"type":       "codex",
	})
	first, err := NewWithOptions(context.Background(), NewOptions{Migrate: true})
	if err != nil {
		t.Fatal(err)
	}
	configureKeeperTestCPA(t, first, cpa.server.URL, func(cfg *AppConfig) {
		cfg.CodexKeeper.DryRun = false
	})
	ctx := context.Background()
	if err := first.processKeeperCooldownEvent(ctx, keeperCooldownEvent{
		AuthIndex:  "idx-a",
		StatusCode: 503,
		Rule:       KeeperCooldownRule{StatusCode: 503, Keywords: []string{"maintenance"}, DurationMinutes: 30, Description: "服务不可用"},
		Keyword:    "maintenance",
	}); err != nil {
		first.Close()
		t.Fatal(err)
	}
	first.Close()

	second, err := NewWithOptions(context.Background(), NewOptions{Migrate: true})
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	row, err := second.getKeeperCooldown(ctx, "codex-a.json")
	if err != nil || row == nil || !row.Applied {
		t.Fatalf("cooldown after restart = %#v, err=%v", row, err)
	}
	if failures := second.restoreExpiredKeeperCooldowns(ctx, row.CooldownUntil.Add(time.Second)); len(failures) != 0 {
		t.Fatalf("restore after restart failures = %#v", failures)
	}
	if cpa.isDisabled("codex-a.json") {
		t.Fatal("credential stayed disabled after restart and expiry")
	}
}

func TestKeeperCooldownIngestMatchesFailBodyKeywordAndStatus(t *testing.T) {
	app := newQuotaTestApp(t)
	app.keeperCooldowns = NewKeeperCooldownRunner(app)
	cfg, err := defaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	cfg.CodexKeeper.CooldownRules = []KeeperCooldownRule{
		{StatusCode: 503, Keywords: []string{"maintenance", "unavailable"}, DurationMinutes: 30, Description: "服务不可用"},
	}
	raw := `{"failed":true,"auth_index":"idx-a","fail":{"status_code":503,"body":"{\"error\":{\"message\":\"upstream maintenance\"}}"}}`
	app.enqueueKeeperCooldownUsage(cfg, raw)
	select {
	case event := <-app.keeperCooldowns.events:
		if event.AuthIndex != "idx-a" || event.StatusCode != 503 || event.Keyword != "maintenance" || event.RuleIndex != 0 {
			t.Fatalf("queued event = %#v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("matched failure was not queued")
	}
	app.enqueueKeeperCooldownUsage(cfg, `{"failed":true,"auth_index":"idx-a","fail":{"status_code":500,"body":"maintenance"}}`)
	app.enqueueKeeperCooldownUsage(cfg, `{"failed":true,"auth_index":"idx-a","fail":{"status_code":503,"body":"capacity only"}}`)
	select {
	case event := <-app.keeperCooldowns.events:
		t.Fatalf("non-matching failure was queued: %#v", event)
	default:
	}
}
