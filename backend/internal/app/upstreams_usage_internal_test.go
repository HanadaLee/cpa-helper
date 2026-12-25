package app

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

type upstreamUsageTestTrend struct {
	Bucket        string  `json:"bucket"`
	Records       int     `json:"records"`
	FailedRecords int     `json:"failed_records"`
	TotalTokens   int     `json:"total_tokens"`
	BaseCostUSD   float64 `json:"base_cost_usd"`
}

type upstreamUsageTestModel struct {
	Model           string  `json:"model"`
	Records         int     `json:"records"`
	TotalTokens     int     `json:"total_tokens"`
	BaseCostUSD     float64 `json:"base_cost_usd"`
	UnpricedRecords int     `json:"unpriced_records"`
}

type upstreamUsageTestRow struct {
	Records                 int                      `json:"records"`
	FailedRecords           int                      `json:"failed_records"`
	InputTokens             int                      `json:"input_tokens"`
	UncachedInputTokens     int                      `json:"uncached_input_tokens"`
	OutputTokens            int                      `json:"output_tokens"`
	CachedTokens            int                      `json:"cached_tokens"`
	ReasoningTokens         int                      `json:"reasoning_tokens"`
	TotalTokens             int                      `json:"total_tokens"`
	CacheHitRate            float64                  `json:"cache_hit_rate"`
	SuccessRate             float64                  `json:"success_rate"`
	AverageTokensPerRequest float64                  `json:"average_tokens_per_request"`
	BaseCostUSD             float64                  `json:"base_cost_usd"`
	UnpricedRecords         int                      `json:"unpriced_records"`
	Ambiguous               bool                     `json:"ambiguous"`
	Trends                  []upstreamUsageTestTrend `json:"trends"`
	Models                  []upstreamUsageTestModel `json:"models"`
}

type upstreamUsageTestResponse struct {
	Revision string                            `json:"revision"`
	Start    string                            `json:"start"`
	End      string                            `json:"end"`
	Partial  bool                              `json:"partial"`
	Sections map[string][]upstreamUsageTestRow `json:"sections"`
}

type upstreamUsageTestSeed struct {
	Timestamp       time.Time
	Dedupe          string
	Provider        string
	Model           string
	Auth            string
	AuthIndex       string
	Source          string
	Failed          bool
	InputTokens     int
	OutputTokens    int
	CachedTokens    int
	ReasoningTokens int
	TotalTokens     int
	BaseCostUSD     float64
	CostUSD         float64
	QuotaMultiplier float64
	ZeroMultiplier  bool
	Unpriced        bool
}

func upstreamUsageTestFixture() map[string]any {
	return map[string]any{
		"openai-compatibility": []any{
			map[string]any{
				"name":     "Team Relay",
				"base-url": "https://relay-one.example.test/v1",
				"keys": []any{
					map[string]any{"api-key": "compat-secret-one", "auth_index": "idx-compat-one"},
					map[string]any{"api-key": "compat-secret-two", "auth_index": "idx-compat-two"},
				},
			},
			map[string]any{
				"name":     "Second Relay",
				"base-url": "https://relay-two.example.test/v1",
				"keys": []any{
					map[string]any{"api-key": "compat-secret-three", "auth_index": "idx-compat-three"},
				},
			},
		},
		"codex": []any{
			map[string]any{
				"name":     "codex-alpha",
				"base-url": "https://codex-a.example.test/v1",
				"keys": []any{
					map[string]any{"api-key": "codex-secret-a", "auth_index": "idx-codex-a"},
					map[string]any{"api-key": "codex-secret-b", "auth_index": "idx-codex-b"},
				},
			},
			map[string]any{
				"name":     "codex-beta",
				"base-url": "https://codex-b.example.test/v1",
				"keys": []any{
					map[string]any{"api-key": "codex-secret-c", "auth_index": "idx-codex-c"},
				},
			},
		},
		"claude": []any{
			map[string]any{
				"name":     "claude-group",
				"base-url": "https://claude.example.test",
				"keys": []any{
					map[string]any{"api-key": "claude-secret", "auth_index": "idx-claude"},
				},
			},
		},
	}
}

func newUpstreamUsageTestEnvironment(t *testing.T, engine string, groups map[string]any) (*App, http.Handler, []*http.Cookie, string) {
	t.Helper()
	if engine == "postgres" {
		t.Setenv("CPA_HELPER_DATABASE_URL", isolatedPostgres(t))
	}
	revision := `"` + strings.Repeat("a", 64) + `"`
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v8/management/config/api-keys" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-management-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("ETag", revision)
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(groups); err != nil {
			t.Errorf("encode core groups: %v", err)
		}
	}))
	t.Cleanup(core.Close)
	a := newQuotaTestApp(t)
	h := a.Routes()
	admin := requestJSONForPricingTest(t, h, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)
	requestJSONForPricingTest(t, h, http.MethodPut, "/api/settings", map[string]any{
		"cliaproxy_url": core.URL, "management_key": "test-management-key", "collector_enabled": false,
	}, admin, nil)
	return a, h, admin, revision
}

func upstreamUsageTestURL(start, end time.Time) string {
	query := url.Values{}
	if !start.IsZero() {
		query.Set("start", start.Format(time.RFC3339))
	}
	if !end.IsZero() {
		query.Set("end", end.Format(time.RFC3339))
	}
	return "/api/upstreams/usage?" + query.Encode()
}

func upstreamUsageTestRequest(t *testing.T, h http.Handler, path string, cookies []*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, path, nil)
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, request)
	return recorder
}

func upstreamUsageTestExpectStatus(t *testing.T, h http.Handler, path string, cookies []*http.Cookie, want int) {
	t.Helper()
	recorder := upstreamUsageTestRequest(t, h, path, cookies)
	if recorder.Code != want {
		t.Fatalf("GET %s returned %d, want %d: %s", path, recorder.Code, want, recorder.Body.String())
	}
}

func getUpstreamUsageForTest(t *testing.T, h http.Handler, cookies []*http.Cookie, start, end time.Time) (upstreamUsageTestResponse, []byte) {
	t.Helper()
	path := upstreamUsageTestURL(start, end)
	recorder := upstreamUsageTestRequest(t, h, path, cookies)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET %s returned %d: %s", path, recorder.Code, recorder.Body.String())
	}
	body := append([]byte(nil), recorder.Body.Bytes()...)
	var response upstreamUsageTestResponse
	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatalf("decode %s: %v; body=%s", path, err, body)
	}
	return response, body
}

func insertUpstreamUsageForTest(t *testing.T, a *App, seed upstreamUsageTestSeed) {
	t.Helper()
	now := dbTime(time.Now().In(appTimeLocation))
	when := dbTime(seed.Timestamp.In(appTimeLocation))
	source := seed.Source
	var sourceKey any
	if key := usageSourceKey(&source); key != nil {
		sourceKey = *key
	}
	var auth, authIndex any
	if strings.TrimSpace(seed.Auth) != "" {
		auth = seed.Auth
	}
	if strings.TrimSpace(seed.AuthIndex) != "" {
		authIndex = seed.AuthIndex
	}
	multiplier := seed.QuotaMultiplier
	if multiplier == 0 && !seed.ZeroMultiplier {
		multiplier = 1
	}
	raw, err := json.Marshal(map[string]any{
		"request_id": seed.Dedupe, "auth": seed.Auth, "source": seed.Source,
		"auth_index": seed.AuthIndex, "provider": seed.Provider, "model": seed.Model,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.db.Exec(`
		INSERT INTO usage_records (
			created_at, timestamp, usage_username, api_key_description, provider, model,
			endpoint, source, source_key, request_id, auth, auth_index, latency_ms, failed,
			input_tokens, output_tokens, cached_tokens, cache_read_tokens, cache_creation_tokens,
			reasoning_tokens, total_tokens, cost_usd, base_cost_usd, quota_multiplier, unpriced,
			dedupe_key, raw_json
		) VALUES (
			?, ?, 'member', 'test client', ?, ?, '/v1/responses', ?, ?, ?, ?, ?, 100, ?,
			?, ?, ?, 0, 0, ?, ?, ?, ?, ?, ?, ?, ?
		)
	`, now, when, seed.Provider, seed.Model, seed.Source, sourceKey, seed.Dedupe, auth, authIndex, seed.Failed,
		seed.InputTokens, seed.OutputTokens, seed.CachedTokens, seed.ReasoningTokens, seed.TotalTokens,
		seed.CostUSD, seed.BaseCostUSD, multiplier, seed.Unpriced, "upstream-usage-"+seed.Dedupe, string(raw))
	if err != nil {
		t.Fatalf("insert usage record %s: %v", seed.Dedupe, err)
	}
}

func assertUpstreamUsageRow(t *testing.T, row upstreamUsageTestRow, records, failed, input, output, cached, reasoning, total int, baseCost float64, unpriced int, ambiguous bool) {
	t.Helper()
	if row.Records != records || row.FailedRecords != failed || row.InputTokens != input || row.OutputTokens != output ||
		row.CachedTokens != cached || row.ReasoningTokens != reasoning || row.TotalTokens != total ||
		math.Abs(row.BaseCostUSD-baseCost) > 1e-9 || row.UnpricedRecords != unpriced || row.Ambiguous != ambiguous {
		t.Fatalf("upstream usage row = %+v, want records=%d failed=%d input=%d output=%d cached=%d reasoning=%d total=%d base=%g unpriced=%d ambiguous=%v",
			row, records, failed, input, output, cached, reasoning, total, baseCost, unpriced, ambiguous)
	}
	uncached := input - cached
	if uncached < 0 {
		uncached = 0
	}
	cacheHitRate := 0.0
	if input > 0 {
		cacheHitRate = math.Min(1, float64(cached)/float64(input))
	}
	successRate := 0.0
	if records > 0 {
		successRate = math.Min(1, math.Max(0, float64(records-failed)/float64(records)))
	}
	averageTokens := 0.0
	if records > 0 {
		averageTokens = float64(total) / float64(records)
	}
	if row.UncachedInputTokens != uncached || math.Abs(row.CacheHitRate-cacheHitRate) > 1e-9 ||
		math.Abs(row.SuccessRate-successRate) > 1e-9 || math.Abs(row.AverageTokensPerRequest-averageTokens) > 1e-9 {
		t.Fatalf("upstream usage derived metrics = uncached:%d cacheHit:%g success:%g avg:%g, want uncached:%d cacheHit:%g success:%g avg:%g",
			row.UncachedInputTokens, row.CacheHitRate, row.SuccessRate, row.AverageTokensPerRequest, uncached, cacheHitRate, successRate, averageTokens)
	}
}

func upstreamUsageTestModelMap(items []upstreamUsageTestModel) map[string]upstreamUsageTestModel {
	result := make(map[string]upstreamUsageTestModel, len(items))
	for _, item := range items {
		result[item.Model] = item
	}
	return result
}

func assertUpstreamUsageTrendsMatchRow(t *testing.T, row upstreamUsageTestRow) {
	t.Helper()
	if len(row.Trends) == 0 {
		t.Fatalf("missing upstream usage trends for row: %+v", row)
	}
	records, failed, tokens := 0, 0, 0
	cost := 0.0
	for _, trend := range row.Trends {
		if strings.TrimSpace(trend.Bucket) == "" {
			t.Fatalf("empty trend bucket in row: %+v", row)
		}
		records += trend.Records
		failed += trend.FailedRecords
		tokens += trend.TotalTokens
		cost += trend.BaseCostUSD
	}
	if records != row.Records || failed != row.FailedRecords || tokens != row.TotalTokens || math.Abs(cost-row.BaseCostUSD) > 1e-9 {
		t.Fatalf("trend totals = %d/%d/%d/%g, want %d/%d/%d/%g", records, failed, tokens, cost, row.Records, row.FailedRecords, row.TotalTokens, row.BaseCostUSD)
	}
}

func upstreamUsageTestBillingSnapshot(t *testing.T, a *App) string {
	t.Helper()
	var count int
	var costs, bases, charges float64
	if err := a.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(cost_usd), 0), COALESCE(SUM(base_cost_usd), 0) FROM usage_records`).Scan(&count, &costs, &bases); err != nil {
		t.Fatal(err)
	}
	if err := a.db.QueryRow(`SELECT COALESCE(SUM(amount_usd), 0) FROM user_quota_charges`).Scan(&charges); err != nil {
		t.Fatal(err)
	}
	var watermark int64
	if err := a.db.QueryRow(`SELECT last_rolled_usage_id FROM upstream_usage_state WHERE id = 1`).Scan(&watermark); err != nil {
		t.Fatal(err)
	}
	var rolledRows int
	var rolledBase float64
	if err := a.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(base_cost_usd), 0) FROM upstream_usage_hourly`).Scan(&rolledRows, &rolledBase); err != nil {
		t.Fatal(err)
	}
	return jsonString(map[string]any{
		"count": count, "cost": costs, "base": bases, "charges": charges,
		"watermark": watermark, "rolled_rows": rolledRows, "rolled_base": rolledBase,
	})
}

func jsonString(value any) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func rollUpstreamUsageForTest(t *testing.T, a *App) int {
	t.Helper()
	total := 0
	for attempts := 0; attempts < 4; attempts++ {
		processed, err := a.rollupUpstreamUsageBatch(context.Background(), 2000)
		if err != nil {
			t.Fatalf("rollupUpstreamUsageBatch: %v", err)
		}
		if processed == 0 {
			return total
		}
		total += processed
	}
	t.Fatal("upstream usage rollup did not reach an idle state")
	return 0
}

func TestUpstreamUsageRequiresAdministratorAndValidatesRange(t *testing.T) {
	_, h, admin, _ := newUpstreamUsageTestEnvironment(t, "sqlite", map[string]any{})
	requestJSONForPricingTest(t, h, http.MethodPost, "/api/users", map[string]any{
		"username": "member", "password": "member-password", "nickname": "Member", "is_admin": false,
	}, admin, nil)
	member := requestJSONForPricingTest(t, h, http.MethodPost, "/api/auth/login", map[string]any{
		"username": "member", "password": "member-password",
	}, nil, nil)

	start := time.Now().In(appTimeLocation).Add(-2 * time.Hour).Truncate(time.Hour)
	end := start.Add(time.Hour)
	valid := upstreamUsageTestURL(start, end)
	upstreamUsageTestExpectStatus(t, h, valid, nil, http.StatusUnauthorized)
	upstreamUsageTestExpectStatus(t, h, valid, member, http.StatusForbidden)
	for _, path := range []string{
		"/api/upstreams/usage",
		"/api/upstreams/usage?start=" + url.QueryEscape(start.Format(time.RFC3339)),
		"/api/upstreams/usage?end=" + url.QueryEscape(end.Format(time.RFC3339)),
		"/api/upstreams/usage?start=invalid&end=" + url.QueryEscape(end.Format(time.RFC3339)),
		upstreamUsageTestURL(end, start),
		upstreamUsageTestURL(start, start),
	} {
		upstreamUsageTestExpectStatus(t, h, path, admin, http.StatusUnprocessableEntity)
	}
	upstreamUsageTestExpectStatus(t, h, valid, admin, http.StatusOK)
}

func TestUpstreamUsageClampsFutureEndAndRejectsFutureStart(t *testing.T) {
	a, h, admin, _ := newUpstreamUsageTestEnvironment(t, "sqlite", upstreamUsageTestFixture())
	now := time.Now().In(appTimeLocation)
	start := now.Add(-2 * time.Hour).Truncate(time.Hour)
	futureStart := now.Add(time.Hour)
	futureEnd := now.Add(24 * time.Hour)
	insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
		Timestamp: now.Add(-30 * time.Minute), Dedupe: "upstream-range-past", Provider: "openai-compatible-team-relay",
		Model: "model-one", Auth: "apikey", AuthIndex: "idx-compat-one", Source: "compat-secret-one",
		InputTokens: 100, TotalTokens: 100, BaseCostUSD: 1, CostUSD: 1,
	})
	insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
		Timestamp: now.Add(30 * time.Minute), Dedupe: "upstream-range-future", Provider: "openai-compatible-team-relay",
		Model: "model-one", Auth: "apikey", AuthIndex: "idx-compat-one", Source: "compat-secret-one",
		InputTokens: 900, TotalTokens: 900, BaseCostUSD: 9, CostUSD: 9,
	})

	upstreamUsageTestExpectStatus(t, h, upstreamUsageTestURL(futureStart, futureEnd), admin, http.StatusUnprocessableEntity)

	before := time.Now()
	recorder := upstreamUsageTestRequest(t, h, upstreamUsageTestURL(start, futureEnd), admin)
	if recorder.Code != http.StatusOK {
		t.Fatalf("future end request returned %d: %s", recorder.Code, recorder.Body.String())
	}
	var response upstreamUsageTestResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode upstream usage response: %v", err)
	}
	gotStart, err := parseQueryTime(response.Start)
	if err != nil || !gotStart.Equal(start) {
		t.Fatalf("response start = %q (%v), want %v", response.Start, err, start)
	}
	gotEnd, err := parseQueryTime(response.End)
	if err != nil {
		t.Fatalf("parse response end %q: %v", response.End, err)
	}
	if gotEnd.After(before.Add(time.Second)) || !gotEnd.Before(futureEnd) {
		t.Fatalf("response end = %v, want clamped to now (requested %v)", gotEnd, futureEnd)
	}
	rows := response.Sections["openai-compatibility"]
	if len(rows) == 0 || rows[0].Records != 1 || rows[0].TotalTokens != 100 || math.Abs(rows[0].BaseCostUSD-1) > 1e-9 {
		t.Fatalf("future-dated upstream usage was not excluded: %+v", rows)
	}
}

func TestUpstreamUsageAggregatesBaseCostAndSurvivesRollupAndTail(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			a, h, admin, revision := newUpstreamUsageTestEnvironment(t, engine, upstreamUsageTestFixture())
			start := time.Now().In(appTimeLocation).Add(-4 * time.Hour).Truncate(time.Hour)
			end := start.Add(2 * time.Hour)

			var list struct {
				Sections map[string][]map[string]any `json:"sections"`
				Revision string                      `json:"revision"`
			}
			requestJSONForPricingTest(t, h, http.MethodGet, "/api/upstreams", nil, admin, &list)
			if list.Revision != revision || len(list.Sections["openai-compatibility"]) != 2 || len(list.Sections["codex-api-key"]) != 3 {
				t.Fatalf("unexpected upstream inventory: revision=%q sections=%+v", list.Revision, list.Sections)
			}

			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: start.Add(-time.Second), Dedupe: "before-start", Provider: "openai-compatible-team-relay",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-compat-one", Source: "compat-secret-one",
				InputTokens: 900, TotalTokens: 900, BaseCostUSD: 9, CostUSD: 9,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: start, Dedupe: "compat-one", Provider: "openai-compatible-team-relay",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-compat-one", Source: "compat-secret-one",
				InputTokens: 100, OutputTokens: 50, CachedTokens: 20, ReasoningTokens: 5, TotalTokens: 150,
				BaseCostUSD: 0.25, CostUSD: 0.75, QuotaMultiplier: 3,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: start.Add(30 * time.Minute), Dedupe: "compat-two", Provider: "openai-compatible-team-relay",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-compat-two", Source: "compat-secret-two",
				InputTokens: 200, OutputTokens: 100, TotalTokens: 300, BaseCostUSD: 0.40, CostUSD: 0.40,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: start.Add(45 * time.Minute), Dedupe: "compat-unpriced", Provider: "openai-compatible-team-relay",
				Model: "model-two", Auth: "apikey", AuthIndex: "idx-compat-one", Source: "compat-secret-one",
				Failed: true, Unpriced: true,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: start.Add(20 * time.Minute), Dedupe: "compat-second", Provider: "openai-compatible-second-relay",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-compat-three", Source: "compat-secret-three",
				InputTokens: 10, OutputTokens: 5, TotalTokens: 15, BaseCostUSD: 1, CostUSD: 1,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: start.Add(70 * time.Minute), Dedupe: "codex-a", Provider: "codex",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-codex-a", Source: "codex-secret-a",
				InputTokens: 11, OutputTokens: 4, TotalTokens: 15, BaseCostUSD: 0.05, CostUSD: 0.15, QuotaMultiplier: 3,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: start.Add(75 * time.Minute), Dedupe: "codex-a-zero-multiplier", Provider: "codex",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-codex-a", Source: "codex-secret-a",
				InputTokens: 100, OutputTokens: 50, TotalTokens: 150, BaseCostUSD: 0.50, CostUSD: 0, ZeroMultiplier: true,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: start.Add(95 * time.Minute), Dedupe: "codex-b-auth-index", Provider: "codex",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-codex-b", Source: "codex-secret-b", Failed: true,
				InputTokens: 20, OutputTokens: 5, TotalTokens: 25, BaseCostUSD: 0.10, CostUSD: 0.10,
			})
			// Same source as an API key, but an OAuth record must never be attributed through source_key.
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: start.Add(100 * time.Minute), Dedupe: "codex-c-oauth-isolated", Provider: "codex",
				Model: "model-one", Auth: "oauth", AuthIndex: "oauth-account-index", Source: "codex-secret-c",
				InputTokens: 900, TotalTokens: 900, BaseCostUSD: 9, CostUSD: 9,
			})
			// A known auth_index takes precedence over a colliding source_key.
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: start.Add(110 * time.Minute), Dedupe: "codex-c-stale-index", Provider: "codex",
				Model: "model-one", Auth: "apikey", AuthIndex: "stale-upstream-index", Source: "codex-secret-c",
				InputTokens: 500, TotalTokens: 500, BaseCostUSD: 5, CostUSD: 5,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: end, Dedupe: "at-end", Provider: "openai-compatible-team-relay",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-compat-one", Source: "compat-secret-one",
				InputTokens: 700, TotalTokens: 700, BaseCostUSD: 7, CostUSD: 7,
			})

			before := upstreamUsageTestBillingSnapshot(t, a)
			rawResponse, rawBody := getUpstreamUsageForTest(t, h, admin, start, end)
			after := upstreamUsageTestBillingSnapshot(t, a)
			if before != after {
				t.Fatalf("upstream usage changed billing state: before=%s after=%s", before, after)
			}
			assertUpstreamUsageResponseForTest(t, list, revision, rawResponse, rawBody, start, end)

			processed := rollUpstreamUsageForTest(t, a)
			if processed == 0 {
				t.Fatal("upstream usage rollup processed no records")
			}
			var rollupRows int
			if err := a.db.QueryRow(`SELECT COUNT(*) FROM upstream_usage_hourly`).Scan(&rollupRows); err != nil {
				t.Fatalf("count upstream rollups: %v", err)
			}
			if rollupRows == 0 {
				t.Fatal("upstream usage rollup wrote no hourly rows")
			}
			rolled, rolledBody := getUpstreamUsageForTest(t, h, admin, start, end)
			if !reflect.DeepEqual(rawResponse, rolled) {
				t.Fatalf("rollup changed upstream usage response:\nraw=%s\nrolled=%s", rawBody, rolledBody)
			}

			// A late-arriving record after the rollup must be counted exactly once through the raw tail.
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: start.Add(40 * time.Minute), Dedupe: "tail-after-rollup", Provider: "codex",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-codex-a", Source: "codex-secret-a",
				InputTokens: 30, OutputTokens: 10, TotalTokens: 40, BaseCostUSD: 0.20, CostUSD: 0.20,
			})
			tail, _ := getUpstreamUsageForTest(t, h, admin, start, end)
			assertUpstreamUsageRow(t, tail.Sections["codex-api-key"][0], 3, 0, 141, 64, 0, 0, 205, 0.75, 0, false)
			if processed := rollUpstreamUsageForTest(t, a); processed == 0 {
				t.Fatal("tail rollup processed no new record")
			}
			tailRolled, _ := getUpstreamUsageForTest(t, h, admin, start, end)
			if !reflect.DeepEqual(tail, tailRolled) {
				t.Fatalf("tail changed after rollup: before=%+v after=%+v", tail, tailRolled)
			}
			if snapshot := upstreamUsageTestBillingSnapshot(t, a); snapshot == before {
				t.Fatal("billing snapshot unexpectedly did not include raw inserted fixtures")
			}
		})
	}
}

func assertUpstreamUsageResponseForTest(t *testing.T, list struct {
	Sections map[string][]map[string]any `json:"sections"`
	Revision string                      `json:"revision"`
}, revision string, response upstreamUsageTestResponse, raw []byte, start, end time.Time) {
	t.Helper()
	if response.Revision != revision || response.Partial {
		t.Fatalf("revision/partial = %q/%v, want %q/false", response.Revision, response.Partial, revision)
	}
	startAt, errStart := parseQueryTime(response.Start)
	endAt, errEnd := parseQueryTime(response.End)
	if errStart != nil || errEnd != nil || !startAt.Equal(start) || !endAt.Equal(end) {
		t.Fatalf("response range = %q..%q (%v/%v), want %s..%s", response.Start, response.End, errStart, errEnd, start, end)
	}
	for _, secret := range []string{
		"compat-secret-one", "compat-secret-two", "compat-secret-three", "codex-secret-a", "claude-secret",
		"test-management-key", "idx-compat-one", "idx-codex-a",
	} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("upstream usage response leaked %q: %s", secret, raw)
		}
	}
	if len(response.Sections) != len(upstreamSectionNames) {
		t.Fatalf("section count = %d, want %d", len(response.Sections), len(upstreamSectionNames))
	}
	for _, section := range upstreamSectionNames {
		rows, ok := response.Sections[section]
		if !ok {
			t.Fatalf("missing section %s in response", section)
		}
		if len(rows) != len(list.Sections[section]) {
			t.Fatalf("%s row count = %d, want %d", section, len(rows), len(list.Sections[section]))
		}
	}
	compat := response.Sections["openai-compatibility"]
	assertUpstreamUsageRow(t, compat[0], 3, 1, 300, 150, 20, 5, 450, 0.65, 1, false)
	assertUpstreamUsageRow(t, compat[1], 1, 0, 10, 5, 0, 0, 15, 1.0, 0, false)
	codex := response.Sections["codex-api-key"]
	assertUpstreamUsageRow(t, codex[0], 2, 0, 111, 54, 0, 0, 165, 0.55, 0, false)
	assertUpstreamUsageRow(t, codex[1], 1, 1, 20, 5, 0, 0, 25, 0.10, 0, false)
	assertUpstreamUsageRow(t, codex[2], 0, 0, 0, 0, 0, 0, 0, 0, 0, false)
	assertUpstreamUsageRow(t, response.Sections["claude-api-key"][0], 0, 0, 0, 0, 0, 0, 0, 0, 0, false)

	compatModels := upstreamUsageTestModelMap(compat[0].Models)
	if model := compatModels["model-one"]; model.Records != 2 || model.TotalTokens != 450 || math.Abs(model.BaseCostUSD-0.65) > 1e-9 {
		t.Fatalf("compat model-one = %+v, want 2/450/0.65", model)
	}
	if model := compatModels["model-two"]; model.Records != 1 || model.UnpricedRecords != 1 || model.BaseCostUSD != 0 {
		t.Fatalf("compat model-two = %+v, want unpriced record", model)
	}
	assertUpstreamUsageTrendsMatchRow(t, compat[0])
	assertUpstreamUsageTrendsMatchRow(t, compat[1])
	assertUpstreamUsageTrendsMatchRow(t, codex[0])
	assertUpstreamUsageTrendsMatchRow(t, codex[1])
}

func TestUpstreamUsageCombinesRollupAndPartialHourBoundaries(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			a, h, admin, revision := newUpstreamUsageTestEnvironment(t, engine, upstreamUsageTestFixture())
			hour := time.Now().In(appTimeLocation).Add(-4 * time.Hour).Truncate(time.Hour)
			start := hour.Add(15 * time.Minute)
			end := hour.Add(2*time.Hour + 45*time.Minute)

			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: hour.Add(10 * time.Minute), Dedupe: "partial-before-start", Provider: "openai-compatible-team-relay",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-compat-one", Source: "compat-secret-one",
				InputTokens: 1000, TotalTokens: 1000, BaseCostUSD: 10, CostUSD: 10,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: hour.Add(20 * time.Minute), Dedupe: "partial-first-in", Provider: "openai-compatible-team-relay",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-compat-one", Source: "compat-secret-one",
				InputTokens: 100, OutputTokens: 20, CachedTokens: 7, TotalTokens: 120, BaseCostUSD: 0.25, CostUSD: 0.25,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: hour.Add(50 * time.Minute), Dedupe: "partial-first-second", Provider: "openai-compatible-team-relay",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-compat-two", Source: "compat-secret-two",
				InputTokens: 50, OutputTokens: 10, TotalTokens: 60, BaseCostUSD: 0.15, CostUSD: 0.15,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: hour.Add(time.Hour + 10*time.Minute), Dedupe: "full-hour-first", Provider: "codex",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-codex-a", Source: "codex-secret-a",
				InputTokens: 200, OutputTokens: 40, CachedTokens: 30, ReasoningTokens: 9, TotalTokens: 240,
				BaseCostUSD: 0.30, CostUSD: 0.30,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: hour.Add(time.Hour + 50*time.Minute), Dedupe: "full-hour-second", Provider: "codex",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-codex-a", Source: "codex-secret-a",
				InputTokens: 60, OutputTokens: 20, CachedTokens: 11, TotalTokens: 80,
				BaseCostUSD: 0.20, CostUSD: 0.20,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: hour.Add(2*time.Hour + 15*time.Minute), Dedupe: "partial-last-first", Provider: "claude",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-claude", Source: "claude-secret",
				InputTokens: 40, OutputTokens: 10, TotalTokens: 50, BaseCostUSD: 0.40, CostUSD: 0.40,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: hour.Add(2*time.Hour + 40*time.Minute), Dedupe: "partial-last-second", Provider: "claude",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-claude", Source: "claude-secret",
				InputTokens: 20, OutputTokens: 5, TotalTokens: 25, BaseCostUSD: 0.10, CostUSD: 0.10,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: end, Dedupe: "partial-at-end", Provider: "claude",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-claude", Source: "claude-secret",
				InputTokens: 500, TotalTokens: 500, BaseCostUSD: 5, CostUSD: 5,
			})

			raw, _ := getUpstreamUsageForTest(t, h, admin, start, end)
			if raw.Revision != revision {
				t.Fatalf("revision = %q, want %q", raw.Revision, revision)
			}
			processed := rollUpstreamUsageForTest(t, a)
			if processed == 0 {
				t.Fatal("rollup processed no complete-hour usage")
			}
			var cached int
			fullHour := hour.Add(time.Hour)
			if err := a.db.QueryRow(`SELECT COALESCE(SUM(cached_tokens), 0) FROM upstream_usage_hourly WHERE bucket_start = ?`, dbTime(fullHour)).Scan(&cached); err != nil {
				t.Fatalf("sum rolled cached tokens: %v", err)
			}
			if cached != 41 {
				t.Fatalf("rolled cached tokens = %d, want 41", cached)
			}
			rolled, rawBody := getUpstreamUsageForTest(t, h, admin, start, end)
			if !reflect.DeepEqual(raw, rolled) {
				t.Fatalf("partial-hour rollup changed totals: raw=%+v rolled=%+v body=%s", raw, rolled, rawBody)
			}
			assertUpstreamUsageRow(t, rolled.Sections["openai-compatibility"][0], 2, 0, 150, 30, 7, 0, 180, 0.40, 0, false)
			assertUpstreamUsageRow(t, rolled.Sections["codex-api-key"][0], 2, 0, 260, 60, 41, 9, 320, 0.50, 0, false)
			assertUpstreamUsageRow(t, rolled.Sections["claude-api-key"][0], 2, 0, 60, 15, 0, 0, 75, 0.50, 0, false)
		})
	}
}

func newLegacyUpstreamUsageTestEnvironment(t *testing.T, engine string, config map[string]any) (*App, http.Handler, []*http.Cookie) {
	t.Helper()
	if engine == "postgres" {
		t.Setenv("CPA_HELPER_DATABASE_URL", isolatedPostgres(t))
	}
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v0/management/config" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-management-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(config); err != nil {
			t.Errorf("encode legacy config: %v", err)
		}
	}))
	t.Cleanup(core.Close)
	a := newQuotaTestApp(t)
	h := a.Routes()
	admin := requestJSONForPricingTest(t, h, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)
	requestJSONForPricingTest(t, h, http.MethodPut, "/api/settings", map[string]any{
		"cliaproxy_url": core.URL, "management_key": "test-management-key", "collector_enabled": false,
	}, admin, nil)
	return a, h, admin
}

func TestUpstreamUsageLegacySourceKeyFallbackAndAmbiguity(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			a, h, admin := newLegacyUpstreamUsageTestEnvironment(t, engine, map[string]any{
				"codex-api-key": []any{
					map[string]any{"api-key": "legacy-unique-key", "prefix": "unique"},
					map[string]any{"api-key": "legacy-duplicate-key", "prefix": "duplicate-a"},
					map[string]any{"api-key": "legacy-duplicate-key", "prefix": "duplicate-b"},
				},
			})
			start := time.Now().In(appTimeLocation).Add(-2 * time.Hour).Truncate(time.Hour)
			end := start.Add(time.Hour)
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: start.Add(10 * time.Minute), Dedupe: "legacy-unique-apikey", Provider: "codex",
				Model: "model-one", Auth: "apikey", Source: "legacy-unique-key",
				InputTokens: 10, OutputTokens: 5, TotalTokens: 15, BaseCostUSD: 0.10, CostUSD: 0.10,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: start.Add(20 * time.Minute), Dedupe: "legacy-unique-api-key-variant", Provider: "codex",
				Model: "model-one", Auth: "api_key", Source: "legacy-unique-key",
				InputTokens: 20, OutputTokens: 10, TotalTokens: 30, BaseCostUSD: 0.20, CostUSD: 0.60, QuotaMultiplier: 3,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: start.Add(30 * time.Minute), Dedupe: "legacy-oauth-isolation", Provider: "codex",
				Model: "model-one", Auth: "oauth", Source: "legacy-unique-key",
				InputTokens: 900, TotalTokens: 900, BaseCostUSD: 9, CostUSD: 9,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: start.Add(40 * time.Minute), Dedupe: "legacy-duplicate", Provider: "codex",
				Model: "model-one", Auth: "apikey", Source: "legacy-duplicate-key",
				InputTokens: 50, OutputTokens: 10, TotalTokens: 60, BaseCostUSD: 0.50, CostUSD: 0.50,
			})

			response, raw := getUpstreamUsageForTest(t, h, admin, start, end)
			if response.Revision == "" {
				t.Fatal("legacy upstream usage response has an empty revision")
			}
			if rawCount := strings.Count(string(raw), "legacy-"); rawCount != 0 {
				t.Fatalf("legacy upstream usage leaked a source key: %s", raw)
			}
			rows := response.Sections["codex-api-key"]
			if len(rows) != 3 {
				t.Fatalf("codex-api-key rows = %d, want 3", len(rows))
			}
			assertUpstreamUsageRow(t, rows[0], 2, 0, 30, 15, 0, 0, 45, 0.30, 0, false)
			assertUpstreamUsageRow(t, rows[1], 0, 0, 0, 0, 0, 0, 0, 0, 0, true)
			assertUpstreamUsageRow(t, rows[2], 0, 0, 0, 0, 0, 0, 0, 0, 0, true)
		})
	}
}

func TestUpstreamUsageMarksDuplicateAuthIndexAmbiguous(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			a, h, admin, _ := newUpstreamUsageTestEnvironment(t, engine, map[string]any{
				"codex": []any{
					map[string]any{
						"name": "duplicate-a", "base-url": "https://duplicate.example.test/v1",
						"keys": []any{map[string]any{"api-key": "duplicate-secret", "auth_index": "idx-duplicate"}},
					},
					map[string]any{
						"name": "duplicate-b", "base-url": "https://duplicate.example.test/v1",
						"keys": []any{map[string]any{"api-key": "duplicate-secret", "auth_index": "idx-duplicate"}},
					},
					map[string]any{
						"name": "unique", "base-url": "https://unique.example.test/v1",
						"keys": []any{map[string]any{"api-key": "unique-secret", "auth_index": "idx-unique"}},
					},
				},
			})
			start := time.Now().In(appTimeLocation).Add(-2 * time.Hour).Truncate(time.Hour)
			end := start.Add(time.Hour)
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: start.Add(10 * time.Minute), Dedupe: "duplicate-auth-index", Provider: "codex",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-duplicate", Source: "duplicate-secret",
				InputTokens: 100, OutputTokens: 20, TotalTokens: 120, BaseCostUSD: 1.20, CostUSD: 1.20,
			})
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: start.Add(20 * time.Minute), Dedupe: "unique-auth-index", Provider: "codex",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-unique", Source: "unique-secret",
				InputTokens: 10, OutputTokens: 5, TotalTokens: 15, BaseCostUSD: 0.10, CostUSD: 0.10,
			})

			response, _ := getUpstreamUsageForTest(t, h, admin, start, end)
			rows := response.Sections["codex-api-key"]
			if len(rows) != 3 {
				t.Fatalf("codex-api-key rows = %d, want 3", len(rows))
			}
			assertUpstreamUsageRow(t, rows[0], 0, 0, 0, 0, 0, 0, 0, 0, 0, true)
			assertUpstreamUsageRow(t, rows[1], 0, 0, 0, 0, 0, 0, 0, 0, 0, true)
			assertUpstreamUsageRow(t, rows[2], 1, 0, 10, 5, 0, 0, 15, 0.10, 0, false)
		})
	}
}

func TestUpstreamUsageMarksRangeOutsideRetentionPartial(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			a, h, admin, _ := newUpstreamUsageTestEnvironment(t, engine, upstreamUsageTestFixture())
			requestJSONForPricingTest(t, h, http.MethodPut, "/api/settings", map[string]any{
				"usage_detail_retention_days": 31,
			}, admin, nil)
			now := time.Now().In(appTimeLocation)
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{
				Timestamp: now.Add(-2 * time.Hour), Dedupe: "retention-recent", Provider: "openai-compatible-team-relay",
				Model: "model-one", Auth: "apikey", AuthIndex: "idx-compat-one", Source: "compat-secret-one",
				InputTokens: 40, OutputTokens: 10, TotalTokens: 50, BaseCostUSD: 0.25, CostUSD: 0.25,
			})

			partialRange, _ := getUpstreamUsageForTest(t, h, admin, now.AddDate(0, 0, -40), now)
			if !partialRange.Partial {
				t.Fatalf("range starting before retention was not marked partial: %+v", partialRange)
			}
			assertUpstreamUsageRow(t, partialRange.Sections["openai-compatibility"][0], 1, 0, 40, 10, 0, 0, 50, 0.25, 0, false)

			retainedRange, _ := getUpstreamUsageForTest(t, h, admin, now.AddDate(0, 0, -5), now)
			if retainedRange.Partial {
				t.Fatalf("range inside retention was unexpectedly partial: %+v", retainedRange)
			}
			assertUpstreamUsageRow(t, retainedRange.Sections["openai-compatibility"][0], 1, 0, 40, 10, 0, 0, 50, 0.25, 0, false)
		})
	}
}

func TestUpstreamUsageSurvivesDisableAndReenable(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			groups := upstreamUsageTestFixture()
			a, h, admin, _ := newUpstreamUsageTestEnvironment(t, engine, groups)
			start := time.Now().In(appTimeLocation).Truncate(time.Hour).Add(-3 * time.Hour)
			const provider = "openai-compatible-team relay"
			for i, seed := range []upstreamUsageTestSeed{
				{Provider: provider, Auth: "api_key", AuthIndex: "idx-compat-one", Source: "compat-secret-one"},
				{Provider: provider, Auth: "apikey", AuthIndex: "idx-compat-two", Source: "compat-secret-two", Failed: true},
				{Provider: "codex", Auth: "api-key", AuthIndex: "idx-codex-a", Source: "codex-secret-a"},
				{Provider: provider, Auth: "oauth", AuthIndex: "oauth-account", Source: "compat-secret-one"},
				{Provider: "other", Auth: "apikey", AuthIndex: "foreign-index", Source: "compat-secret-one"},
				{Provider: provider, Auth: "apikey", AuthIndex: "removed-index", Source: "removed-key"},
			} {
				seed.Timestamp = start.Add(time.Duration(i+1) * time.Minute)
				seed.Dedupe = seed.AuthIndex
				seed.Model = "sample"
				seed.InputTokens = 11
				seed.TotalTokens = 11
				seed.BaseCostUSD = .25
				insertUpstreamUsageForTest(t, a, seed)
			}
			readRows := func() map[string][]upstreamUsageTestRow {
				got, _ := getUpstreamUsageForTest(t, h, admin, start, start.Add(time.Hour))
				return got.Sections
			}
			before := readRows()
			assertUpstreamUsageRow(t, before["openai-compatibility"][0], 2, 1, 22, 0, 0, 0, 22, .5, 0, false)
			assertUpstreamUsageRow(t, before["codex-api-key"][0], 1, 0, 11, 0, 0, 0, 11, .25, 0, false)
			compat := groups["openai-compatibility"].([]any)[0].(map[string]any)
			codex := groups["codex"].([]any)[0].(map[string]any)["keys"].([]any)[0].(map[string]any)
			compat["disabled"] = true
			codex["excluded-models"] = []string{"*"}
			keys := []map[string]any{codex}
			for _, key := range compat["keys"].([]any) {
				keys = append(keys, key.(map[string]any))
			}
			indexes := make([]any, len(keys))
			for i, key := range keys {
				indexes[i] = key["auth_index"]
				delete(key, "auth_index")
			}
			check := func(stage string) {
				t.Helper()
				got := readRows()
				if !reflect.DeepEqual(before, got) {
					t.Errorf("%s: compat=%+v codex=%+v", stage, got["openai-compatibility"][0], got["codex-api-key"][0])
				}
			}
			check("disabled raw")
			if rollUpstreamUsageForTest(t, a) == 0 {
				t.Fatal("no records rolled up")
			}
			check("disabled hourly")
			for i, key := range keys {
				key["auth_index"] = indexes[i]
			}
			delete(compat, "disabled")
			delete(codex, "excluded-models")
			check("enabled again")
		})
	}
}

func TestUpstreamUsageDisabledSourceIsolation(t *testing.T) {
	const section = "codex-api-key"
	shared := "shared-api-key"
	c := newUpstreamUsageCatalog(upstreamSectionsSnapshot{Sections: map[string][]any{
		section: {
			map[string]any{"api-key": shared, "excluded-models": []any{"*"}},
			map[string]any{"api-key": shared, "auth-index": "current"},
		},
		"openai-compatibility": {map[string]any{"name": "keyless", "disabled": true}},
	}})
	sample := upstreamUsageSample{authIndex: "previous", auth: "apikey", provider: "codex", sourceKey: *usageSourceKey(&shared)}
	if c.resolveUsage(sample) != nil || !c.rows[section][0].Ambiguous || c.rows[section][1].Ambiguous {
		t.Fatal("shared source was not isolated")
	}
	sample.authIndex = "current"
	if got := c.resolveUsage(sample); got == nil || got.row != &c.rows[section][1] {
		t.Fatal("known index did not win")
	}
	sample.provider = "openai-compatible-keyless"
	sample.authIndex = "old-keyless"
	sample.sourceKey = ""
	if c.resolveUsage(sample) == nil || c.resolve(sample) != nil {
		t.Fatal("keyless group fallback must be reporting only")
	}
	sample.auth = "oauth"
	if c.resolveUsage(sample) != nil {
		t.Fatal("assigned OAuth usage to a keyless group")
	}
}
