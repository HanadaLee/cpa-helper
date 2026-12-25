package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestCPACoreManagedCredentialsDoNotOverwriteLegacyQuotaState(t *testing.T) {
	a := newQuotaTestApp(t)
	index, priority, used, disabled := "fixture-index", 3, 25, true
	if err := a.upsertKeeperState(context.Background(), keeperAccountResult{
		Name: "fixture.json", Result: "healthy", CheckedAt: time.Now(), AuthIndex: &index,
		Priority: &priority, PrimaryUsedPercent: &used, Disabled: &disabled,
	}); err != nil {
		t.Fatal(err)
	}
	result := a.processKeeperAuth(context.Background(), AppConfig{}, map[string]any{
		"name": "fixture.json", "_helper_v8": true, "requires_sign_in": true,
	}, func(string) {}, true)
	if result.Result != "skipped" || result.LatestAction == nil {
		t.Fatal("Core-managed credentials entered legacy inspection")
	}
	var gotIndex string
	var gotPriority int
	var gotUsed int
	var gotDisabled bool
	if err := a.db.QueryRow("SELECT auth_index, priority, primary_used_percent, disabled FROM codex_keeper_auth_states WHERE auth_name=?", "fixture.json").Scan(&gotIndex, &gotPriority, &gotUsed, &gotDisabled); err != nil {
		t.Fatal(err)
	}
	if gotIndex != index || gotPriority != priority || gotUsed != used || gotDisabled != disabled {
		t.Fatal("skipping Core-managed recovery erased cached quota or credential state")
	}
}

func TestCPAUsageMetadataPersistsWithoutChangingHistoricalCharges(t *testing.T) {
	a := newQuotaTestApp(t)
	raw := []byte(`{"api_key":"synthetic-key","provider":"codex","model":"test","request_service_tier":"priority","effective_service_tier":"default","diagnostics_id":"diag-1","diagnostics_instance_id":"core-1","fail":{"status_code":429,"body":"rate limited"},"cache_observation":{"version":1,"read":{"state":"present","value":0},"write":{"state":"absent"}},"execution":{"request_kind":"compaction","client_transport":"websocket","compaction_mode":"cpa","summary_model":"gpt-5-mini","planning_requests":0,"inference_requests":2},"execution_id":"execution-fixture","session_id":"session-fixture","ttfb_ms":5,"tokens":{"input_tokens":10,"output_tokens":2,"total_tokens":12}}`)
	record, created, err := a.saveUsageMessage(context.Background(), raw)
	if err != nil || !created {
		t.Fatalf("save: created=%v err=%v", created, err)
	}
	loaded, err := a.getUsageRecord(context.Background(), record.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.CPAMetadataJSON == "{}" || strings.Contains(loaded.CPAMetadataJSON, "synthetic-key") {
		t.Fatal("metadata missing or copied the API key")
	}
	tier, evidence := cpaServiceTier(loaded)
	if tier != "default" || evidence != "effective" {
		t.Fatalf("tier=%q evidence=%q", tier, evidence)
	}
	detail := cpaUsageDetails(loaded, usageRedactionOptions{})
	obs, _ := json.Marshal(detail["cache_observation"])
	if detail["diagnostics_id"] != "diag-1" || detail["diagnostics_instance_id"] != "core-1" || string(obs) != `{"read":{"state":"present","value":0},"version":1,"write":{"state":"absent"}}` {
		t.Fatalf("missing cache diagnostics: %s", obs)
	}
	if detail["execution_id"] != "execution-fixture" {
		t.Fatal("execution ID not exposed")
	}
	failure, ok := detail["fail"].(map[string]any)
	if !ok || failure["status_code"] != float64(429) {
		t.Fatalf("failure status code not preserved: %#v", detail["fail"])
	}
	execution, ok := detail["execution"].(map[string]any)
	if !ok || execution["request_kind"] != "compaction" || execution["client_transport"] != "websocket" ||
		execution["compaction_mode"] != "cpa" || execution["summary_model"] != "gpt-5-mini" ||
		execution["planning_requests"] != float64(0) || execution["inference_requests"] != float64(2) {
		t.Fatalf("execution evidence not preserved: %#v", detail["execution"])
	}
	if _, err := a.db.Exec(`UPDATE usage_records SET cost_usd=7.25, unpriced=0 WHERE id=?`, record.ID); err != nil {
		t.Fatal(err)
	}
	loaded, err = a.getUsageRecord(context.Background(), record.ID)
	if err != nil {
		t.Fatal(err)
	}
	amount, unpriced := recordCost(loaded, nil)
	if amount != 7.25 || unpriced {
		t.Fatal("stored historical cost was recomputed")
	}
	items, err := a.pagedUsageRecords(context.Background(), UsageFilters{}, 1, 10)
	if err != nil || len(items) != 1 || items[0].CPAMetadataJSON != loaded.CPAMetadataJSON {
		t.Fatalf("paged metadata: count=%d err=%v", len(items), err)
	}
}

func TestUsageFailureStatusCode(t *testing.T) {
	tests := []struct {
		name   string
		record UsageRecord
		want   int
	}{
		{
			name:   "Core metadata failure code",
			record: UsageRecord{Failed: true, CPAMetadataJSON: `{"fail":{"status_code":429}}`, RawJSON: `{}`},
			want:   429,
		},
		{
			name:   "raw failure code when metadata has no failure",
			record: UsageRecord{Failed: true, CPAMetadataJSON: `{"accounting_version":3}`, RawJSON: `{"fail":{"status_code":503}}`},
			want:   503,
		},
		{
			name:   "legacy top-level status code",
			record: UsageRecord{Failed: true, CPAMetadataJSON: `{}`, RawJSON: `{"status_code":"502"}`},
			want:   502,
		},
		{
			name:   "successful status is not a failure code",
			record: UsageRecord{Failed: true, CPAMetadataJSON: `{"fail":{"status_code":200}}`},
		},
		{
			name:   "unparseable status is ignored",
			record: UsageRecord{Failed: true, CPAMetadataJSON: `{"fail":{"status_code":"rate_limited"}}`},
		},
		{
			name:   "successful record has no failure code",
			record: UsageRecord{Failed: false, CPAMetadataJSON: `{"fail":{"status_code":503}}`},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := usageFailureStatusCode(test.record)
			if test.want == 0 {
				if got != nil {
					t.Fatalf("usageFailureStatusCode() = %d, want nil", *got)
				}
				return
			}
			if got == nil || *got != test.want {
				t.Fatalf("usageFailureStatusCode() = %v, want %d", got, test.want)
			}
		})
	}
}

func TestCPAUsageMetadataLeavesLegacyRecordsWithoutExecution(t *testing.T) {
	raw := []byte(`{"provider":"codex","model":"test","tokens":{"input_tokens":10,"output_tokens":2,"total_tokens":12}}`)
	normalized, err := normalizeUsage(raw)
	if err != nil {
		t.Fatal(err)
	}
	var metadata map[string]any
	if err := json.Unmarshal([]byte(normalized.CPAMetadataJSON), &metadata); err != nil {
		t.Fatalf("decode metadata: %v", err)
	}
	if _, exists := metadata["execution"]; exists {
		t.Fatalf("legacy record synthesized execution metadata: %#v", metadata)
	}
	detail := cpaUsageDetails(usageRecordFromNormalized(normalized), usageRedactionOptions{})
	if _, exists := detail["execution"]; exists {
		t.Fatalf("legacy record detail exposed execution metadata: %#v", detail["execution"])
	}
}

func TestCPAUsageUnknownEvidenceDoesNotGuessFastOrTokenFees(t *testing.T) {
	model, requested := "audit-model", "priority"
	price := ModelPrice{Model: model, FastEnabled: true, FastMultiplier: 2, InputUSDPerMillion: 1}
	record := UsageRecord{Model: &model, RequestServiceTier: &requested, InputTokens: 1000000, TotalTokens: 1000000,
		CPAMetadataJSON: `{"effective_service_tier":"future-tier","response_service_tier":"priority"}`}
	if usageFastMultiplier(record, &price) != 1 {
		t.Fatal("unknown authoritative tier fell back to Fast")
	}
	for _, metadata := range []string{
		`{"accounting_version":3}`, `{"accounting_version":2}`, `{"token_breakdown":{"schema_version":2,"quality":"unclassified","total_tokens":1000000}}`,
	} {
		record.CPAMetadataJSON = metadata
		amount, unpriced := calculateRecordCost(record, map[[2]string]ModelPrice{priceKey("openai", model): price})
		if amount != 0 || !unpriced {
			t.Fatalf("unknown accounting was billed: %s => %v/%v", metadata, amount, unpriced)
		}
	}
}

func TestCPAUpstreamPoolRoundTripPreservesPartialKeyOverride(t *testing.T) {
	groups := testNativeGroups(t, `[{"name":"pool","connection-pool":{"enabled":false,"max-idle-conns-per-host":100},"keys":[{"api-key":"fixture","connection-pool":{"max-idle-conns-per-host":2}}]}]`)
	items, err := upstreamV8Items(groups, "codex-api-key")
	if err != nil {
		t.Fatal(err)
	}
	got, err := rebuildUpstreamsV8(groups, items, "codex-api-key")
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(groups)
	after, _ := json.Marshal(got)
	if string(before) != string(after) {
		t.Fatal("unchanged flattened form wrote inherited values as explicit overrides")
	}
}

// Regression coverage for Core 0.2.0 accounting and grouped configuration.
func TestCPAUsageEffectiveServiceTierBilling(t *testing.T) {
	for _, tc := range []struct {
		name, requested, effective string
		want                       float64
	}{
		{"priority_downgraded", "priority", "default", 1},
		{"standard_upgraded", "default", "priority", 2},
		{"caller_requested_ultrafast", " UltraFast ", "standard", 6},
		{"no_caller_ultrafast", "auto", "ultrafast", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload, _ := json.Marshal(map[string]any{
				"provider": "codex", "model": "audit-model", "api_key": "non-secret-audit-fixture",
				"request_service_tier": tc.requested, "response_service_tier": tc.effective,
				"effective_service_tier": tc.effective,
				"tokens":                 map[string]any{"input_tokens": 1000000, "output_tokens": 0, "total_tokens": 1000000},
			})
			normalized, err := normalizeUsage(payload)
			if err != nil {
				t.Fatal(err)
			}
			prices := map[[2]string]ModelPrice{priceKey("openai", "audit-model"): {
				Provider: "openai", Model: "audit-model", InputUSDPerMillion: 1, FastEnabled: true, FastMultiplier: 2, UltraFastEnabled: true, UltraFastMultiplier: 6,
			}}
			got, unpriced := calculateRecordCost(usageRecordFromNormalized(normalized), prices)
			if unpriced || got != tc.want {
				t.Errorf("charge=%v, want=%v using effective tier %q (requested=%q)", got, tc.want, tc.effective, tc.requested)
			}
		})
	}
}

func TestCPAUsageCanonicalReasoningBilling(t *testing.T) {
	for _, provider := range []string{"gemini", "claude"} {
		t.Run(provider, func(t *testing.T) {
			payload, _ := json.Marshal(map[string]any{
				"provider": provider, "model": "audit-model", "api_key": "non-secret-audit-fixture", "accounting_version": 2,
				"tokens": map[string]any{"input_tokens": 100, "output_tokens": 50, "reasoning_tokens": 10, "total_tokens": 160},
				"token_breakdown": map[string]any{
					"schema_version": 2, "quality": "complete", "total_tokens": 160, "unclassified_tokens": 0,
					"input":  map[string]any{"total_tokens": 100, "uncached_tokens": 100, "cache_read_tokens": 0, "cache_write_tokens": 0},
					"output": map[string]any{"total_tokens": 60, "non_reasoning_tokens": 50, "reasoning_tokens": 10},
				},
			})
			normalized, err := normalizeUsage(payload)
			if err != nil {
				t.Fatal(err)
			}
			prices := map[[2]string]ModelPrice{priceKey(provider, "audit-model"): {Provider: provider, Model: "audit-model", OutputUSDPerMillion: 1000000}}
			got, unpriced := calculateRecordCost(usageRecordFromNormalized(normalized), prices)
			if unpriced || got != 60 {
				t.Errorf("output charge=%v, want=60 including canonical reasoning output", got)
			}
		})
	}
}

func TestCPAUpstreamConnectionPoolInheritance(t *testing.T) {
	group := map[string]any{"connection-pool": map[string]any{"enabled": false, "max-idle-conns-per-host": 100}}
	key := map[string]any{"connection-pool": map[string]any{"enabled": nil, "max-idle-conns-per-host": 2}}
	effective := upstreamV8Effective(group, key)
	pool := effective["connection-pool"].(map[string]any)
	if pool["enabled"] != false {
		t.Errorf("effective connection-pool lost group enabled=false: %v", pool)
	}
	if !upstreamSharedField("connection-pool") {
		t.Errorf("connection-pool missing from V8 shared-field list")
	}
}

func TestCPAUsageMetadataRetainsRequestSizeFields(t *testing.T) {
	payload := map[string]any{
		"provider": "codex", "model": "gpt-5", "api_key": "fixture", "latency_ms": 1200,
		"size_version": 1, "client_request_bytes": 900, "client_request_encoding": "gzip",
		"upstream_transport": "websocket", "upstream_request_bytes": 70000,
		"upstream_request_wire_bytes": 65000, "upstream_request_encoding": "zstd", "upstream_response_bytes": 12000,
		"tokens": map[string]any{"input_tokens": 10, "output_tokens": 2, "total_tokens": 12},
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	normalized, err := normalizeUsage(raw)
	if err != nil {
		t.Fatal(err)
	}
	var metadata map[string]any
	if err := json.Unmarshal([]byte(normalized.CPAMetadataJSON), &metadata); err != nil {
		t.Fatalf("decode metadata: %v", err)
	}
	if metadata["size_version"] != float64(1) || metadata["upstream_transport"] != "websocket" ||
		metadata["upstream_request_bytes"] != float64(70000) || metadata["upstream_request_wire_bytes"] != float64(65000) ||
		metadata["upstream_response_bytes"] != float64(12000) {
		t.Fatalf("request size metadata = %#v", metadata)
	}
}

func TestInconsistentCPAMCPrices(t *testing.T) {
	const model = "deepseek-flash"
	price := ModelPrice{Model: model, InputUSDPerMillion: 0.15, OutputUSDPerMillion: 0.6, CacheReadUSDPerMillion: 0.03, CacheCreationUSDPerMillion: 0.2}
	prices := pricesByKey([]ModelPrice{price})
	for _, tc := range []struct {
		name                             string
		input, cached, output, reasoning int
		normal                           int
	}{
		{"underflow-one", 365512, 360960, 32000, 32001, 4552},
		{"underflow-two", 406769, 402432, 32000, 32002, 4337},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := fmt.Sprintf(`{"model":"deepseek-v4.1-flash","alias":"deepseek-flash","accounting_version":2,"tokens":{"input_tokens":%d,"cached_tokens":%d,"output_tokens":%d,"reasoning_tokens":%d,"total_tokens":%d},"token_breakdown":{"schema_version":2,"quality":"inconsistent","input":{"cache_read_tokens":0},"total_tokens":%d,"unclassified_tokens":%d}}`, tc.input, tc.cached, tc.output, tc.reasoning, tc.input+tc.output, tc.input+tc.output, tc.input+tc.output)
			norm, err := normalizeUsage([]byte(payload))
			if err != nil {
				t.Fatal(err)
			}
			record := usageRecordFromNormalized(norm)
			want := mathRound((float64(tc.normal)*.15+float64(tc.cached)*.03+float64(tc.output)*.6)/1e6, 8)
			if got, unpriced := calculateRecordCost(record, prices); unpriced || got != want {
				t.Fatalf("got %v unpriced=%v want %v", got, unpriced, want)
			}
			if _, unpriced := calculateRecordCost(record, nil); !unpriced {
				t.Fatal("missing model price should stay unpriced")
			}
		})
	}
}

func TestInconsistentCPAMCCacheAndTiers(t *testing.T) {
	multiplier := 3.0
	prices := pricesByKey([]ModelPrice{{Model: "test", InputUSDPerMillion: 1, LongContextEnabled: true, LongContextThresholdTokens: 100,
		LongContextInputUSDPerMillion: 2, LongContextCacheReadUSDPerMillion: 1, LongContextCacheCreationUSDPerMillion: 4, LongContextOutputUSDPerMillion: 5,
		FastEnabled: true, FastMultiplier: 2, QuotaMultiplier: &multiplier}})
	for _, tc := range []struct {
		name, read string
		want       int
	}{
		{"missing", "", 70*2 + 20 + 11*4 + 8*5},
		{"zero", `"cache_read_tokens":0,`, 90*2 + 11*4 + 8*5},
		{"explicit", `"cache_read_tokens":7,`, 83*2 + 7 + 11*4 + 8*5},
		{"excess", `"cache_read_tokens":120,`, 120 + 11*4 + 8*5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			norm, err := normalizeUsage([]byte(`{"provider":"claude","model":"test","request_service_tier":"fast","tokens":{` + tc.read + `"cached_tokens":20,"cache_creation_tokens":11,"input_tokens":101,"output_tokens":8,"reasoning_tokens":9},"token_breakdown":{"schema_version":2,"quality":"inconsistent","total_tokens":109,"unclassified_tokens":109}}`))
			if err != nil {
				t.Fatal(err)
			}
			record := usageRecordFromNormalized(norm)
			base, billed, _, unpriced := calculateRecordPricing(record, prices)
			if unpriced || usagePromptTokens(record) != 101 || base != float64(tc.want*2)/1e6 || billed != float64(tc.want*6)/1e6 {
				t.Fatalf("context %d base %v billed %v unpriced=%v", usagePromptTokens(record), base, billed, unpriced)
			}
		})
	}
}

func TestInconsistentCPAMCRequiresUsableCounters(t *testing.T) {
	model := "audit-model"
	prices := pricesByKey([]ModelPrice{{Model: model, InputUSDPerMillion: 1}})
	for _, tc := range []struct {
		metadata string
		input    int
	}{
		{`{"accounting_version":2,"token_breakdown":{"schema_version":2,"quality":"inconsistent","total_tokens":200,"unclassified_tokens":200}}`, 0},
		{`{"accounting_version":3,"token_breakdown":{"schema_version":2,"quality":"inconsistent"}}`, 100},
		{`{"accounting_version":2,"token_breakdown":{"schema_version":3,"quality":"inconsistent"}}`, 100},
		{`{"accounting_version":2,"token_breakdown":{"schema_version":2,"quality":"complete","total_tokens":200}}`, 100},
	} {
		record := UsageRecord{Model: &model, CPAMetadataJSON: tc.metadata, InputTokens: tc.input, TotalTokens: 200}
		if amount, unpriced := calculateRecordCost(record, prices); !unpriced || amount != 0 {
			t.Fatalf("billed invalid accounting: %s => %v", tc.metadata, amount)
		}
	}
}

func TestInconsistentUsageChargesAndRepricing(t *testing.T) {
	a := newQuotaTestApp(t)
	ctx := context.Background()
	userID := seedQuotaTestUser(t, a, "payer")
	seedQuotaTestAPIKey(t, a, userID, "sk-test")
	limit := 10.0
	if _, err := a.updateUserQuota(ctx, userID, userQuotaPayload{WeeklyQuotaUSD: &limit}); err != nil {
		t.Fatal(err)
	}
	event := func(id string) []byte {
		return []byte(fmt.Sprintf(`{"request_id":%q,"api_key":"sk-test","model":"test","accounting_version":2,"tokens":{"input_tokens":1000000,"cached_tokens":800000,"cache_read_tokens":0,"output_tokens":3,"reasoning_tokens":4},"token_breakdown":{"schema_version":2,"quality":"inconsistent","total_tokens":1000003,"unclassified_tokens":1000003}}`, id))
	}
	old, created, err := a.saveUsageMessage(ctx, event("before"))
	if err != nil || !created || !old.Unpriced {
		t.Fatalf("unpriced insert: %v", err)
	}
	seedQuotaTestPrice(t, a, "openai", "test", 1)
	a.invalidateUsagePrices()
	fresh, created, err := a.saveUsageMessage(ctx, event("after"))
	if err != nil || !created || fresh.Unpriced || fresh.CostUSD != 1 || !strings.Contains(fresh.CPAMetadataJSON, "inconsistent") {
		t.Fatalf("fresh cost=%v unpriced=%v err=%v", fresh.CostUSD, fresh.Unpriced, err)
	}
	if _, created, err := a.saveUsageMessage(ctx, event("after")); err != nil || created {
		t.Fatal("duplicate request was not ignored", err)
	}
	admin := &AuthUser{ID: 1, Username: "reviewer", IsAdmin: true}
	preview, err := a.repriceUsage(ctx, admin, UsageFilters{}, nil)
	if err != nil || len(preview.Items) != 1 || preview.Items[0].CostUSD != 1 {
		t.Fatalf("preview %+v %v", preview, err)
	}
	saved, err := a.getUsageRecord(ctx, old.ID)
	if err != nil || !saved.Unpriced || saved.CostUSD != 0 {
		t.Fatal("preview changed stored cost", err)
	}
	user, err := a.getUser(ctx, userID)
	if err != nil || user.QuotaWeekUsedUSD != 1 || user.QuotaUnpricedRecords != 1 {
		t.Fatal("incorrect quota after ingestion and preview", err)
	}
	if _, err := a.repriceUsage(ctx, admin, UsageFilters{}, []string{preview.Items[0].Revision}); err != nil {
		t.Fatal(err)
	}
	user, err = a.getUser(ctx, userID)
	if err != nil || user.QuotaWeekUsedUSD != 2 || user.QuotaUnpricedRecords != 0 {
		t.Fatal("incorrect quota after settlement", err)
	}
}
