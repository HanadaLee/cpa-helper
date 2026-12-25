package app

import (
	"encoding/json"
	"math"
	"strings"
)

// Keep Core's accounting evidence separately from the historical token columns.
// Ingestion and explicitly requested settlement share the same pricing rules.
type cpaTokenBreakdown struct {
	SchemaVersion      int    `json:"schema_version"`
	Quality            string `json:"quality"`
	TotalTokens        int64  `json:"total_tokens"`
	UnclassifiedTokens int64  `json:"unclassified_tokens"`
	Input              struct {
		TotalTokens      int64 `json:"total_tokens"`
		UncachedTokens   int64 `json:"uncached_tokens"`
		CacheReadTokens  int64 `json:"cache_read_tokens"`
		CacheWriteTokens int64 `json:"cache_write_tokens"`
	} `json:"input"`
	Output struct {
		TotalTokens        int64 `json:"total_tokens"`
		NonReasoningTokens int64 `json:"non_reasoning_tokens"`
		ReasoningTokens    int64 `json:"reasoning_tokens"`
	} `json:"output"`
}

func cpaTokenSum(values ...int64) (int64, bool) {
	var sum int64
	for _, value := range values {
		if value < 0 || value > math.MaxInt64-sum {
			return 0, false
		}
		sum += value
	}
	return sum, true
}

func (b cpaTokenBreakdown) complete() bool {
	if b.SchemaVersion != 2 || b.Quality != "complete" || b.UnclassifiedTokens != 0 {
		return false
	}
	input, inputOK := cpaTokenSum(b.Input.UncachedTokens, b.Input.CacheReadTokens, b.Input.CacheWriteTokens)
	output, outputOK := cpaTokenSum(b.Output.NonReasoningTokens, b.Output.ReasoningTokens)
	total, totalOK := cpaTokenSum(input, output)
	return inputOK && outputOK && totalOK && input == b.Input.TotalTokens && output == b.Output.TotalTokens && total == b.TotalTokens
}

var cpaUsageMetadataKeys = []string{
	"accounting_version", "token_breakdown", "executor_type", "upstream_model", "response_model",
	"outbound_service_tier", "response_service_tier", "effective_service_tier", "response_cyber_program",
	"execution", "execution_id", "diagnostics_id", "diagnostics_instance_id", "trace_id", "session_id", "parent_session_id", "node_kind", "is_fork", "is_compaction",
	"timing_version", "ttfb_ms", "ttfa_ms", "output_timing", "stream", "fail", "speed", "inference_geo",
	"size_version", "client_request_bytes", "client_request_encoding", "upstream_transport",
	"upstream_request_bytes", "upstream_request_wire_bytes", "upstream_request_encoding", "upstream_response_bytes",
	"cache_details", "cache_observation", "web_search_requests", "image_count", "requested_image_details", "image_details",
	"media_counts", "tool_usage_details", "iterations", "cost_details",
}

func cpaUsageMetadataJSON(value any, incoming bool) string {
	root, ok := value.(map[string]any)
	if !ok {
		return "{}"
	}
	metadata := make(map[string]any)
	for _, key := range cpaUsageMetadataKeys {
		if value, exists := root[key]; exists {
			metadata[key] = value
		}
	}
	// Record the v2 pricing decision at ingestion, never when reading an old bill.
	// Keep the actual upstream evidence intact, including non-Ultrafast downgrades.
	if incoming {
		text := func(key string) string { s, _ := root[key].(string); return strings.ToLower(strings.TrimSpace(s)) }
		request := text("request_service_tier")
		if request == "" {
			request = text("service_tier")
		}
		if request == "ultrafast" {
			metadata["helper_billing_tier"] = "ultrafast"
		} else if text("effective_service_tier") == "ultrafast" || (text("effective_service_tier") == "" && (text("response_service_tier") == "ultrafast" || text("outbound_service_tier") == "ultrafast")) {
			// Legacy effective-only UF is not evidence of caller intent in Core v2.
			metadata["helper_billing_tier"] = "standard"
			for _, evidence := range []string{text("response_service_tier"), text("outbound_service_tier"), request} {
				if evidence != "" {
					if isFastServiceTier(&evidence) {
						metadata["helper_billing_tier"] = "priority"
					}
					break
				}
			}
		}
	}
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return "{}"
	}
	// Do not duplicate arbitrarily large per-iteration details in the hot table.
	// The complete original event remains in raw_json.
	if len(encoded) > 128<<10 {
		for _, key := range []string{"iterations", "tool_usage_details", "output_timing", "cost_details", "image_details", "requested_image_details", "cache_observation"} {
			delete(metadata, key)
		}
		encoded, _ = json.Marshal(metadata)
	}
	return string(encoded)
}

func cpaMetadata(record UsageRecord) map[string]json.RawMessage {
	var result map[string]json.RawMessage
	if record.CPAMetadataJSON != "" && record.CPAMetadataJSON != "{}" {
		_ = json.Unmarshal([]byte(record.CPAMetadataJSON), &result)
	} else if record.RawJSON != "" {
		// Read-only detail fallback for retained historical events; no repricing.
		var root any
		if json.Unmarshal([]byte(record.RawJSON), &root) == nil {
			_ = json.Unmarshal([]byte(cpaUsageMetadataJSON(root, false)), &result)
		}
	}
	return result
}

// A price split never replaces the original accounting evidence in the record.
type cpaPriceSplit struct {
	input, uncached, cacheRead, cacheWrite, output int64
}

func (s *cpaPriceSplit) hasUsage() bool {
	return s != nil && (s.input > 0 || s.output > 0 || s.cacheRead > 0 || s.cacheWrite > 0)
}

func cpaPricingTokens(record UsageRecord) (*cpaPriceSplit, bool) {
	metadata := cpaMetadata(record)
	raw, present := metadata["token_breakdown"]
	var version int
	if value, exists := metadata["accounting_version"]; exists {
		if json.Unmarshal(value, &version) != nil || version != 2 {
			return nil, true
		}
	}
	if !present {
		return nil, version != 0
	}
	var breakdown cpaTokenBreakdown
	if json.Unmarshal(raw, &breakdown) != nil || breakdown.SchemaVersion != 2 {
		return nil, true
	}
	if breakdown.Quality == "inconsistent" {
		return cpamcPriceSplit(record), true
	}
	if !breakdown.complete() {
		return nil, true
	}
	return &cpaPriceSplit{
		input: breakdown.Input.TotalTokens, uncached: breakdown.Input.UncachedTokens,
		cacheRead: breakdown.Input.CacheReadTokens, cacheWrite: breakdown.Input.CacheWriteTokens,
		output: breakdown.Output.TotalTokens,
	}, true
}

// CPAMC subtracts both cache categories from the prompt and charges the
// reported output once. Reasoning is not an additional output charge.
func cpamcPriceSplit(record UsageRecord) *cpaPriceSplit {
	input := nonNegativeTokens(record.InputTokens)
	output := nonNegativeTokens(record.OutputTokens)
	read := nonNegativeTokens(record.CacheReadTokens)
	write := nonNegativeTokens(record.CacheCreationTokens)
	if read == 0 && record.CachedTokens > 0 && !hasExplicitCacheRead(record.RawJSON) {
		read = record.CachedTokens
	}
	split := &cpaPriceSplit{
		input:      int64(input),
		uncached:   int64(max(0, input-min(read, input)-write)),
		cacheRead:  int64(read),
		cacheWrite: int64(write),
		output:     int64(output),
	}
	if !split.hasUsage() {
		// A total alone cannot identify a rate.
		return nil
	}
	return split
}

// Stored numeric columns alone cannot distinguish a missing cache read from
// an explicit zero. Only inspect the raw counters, never token_breakdown.
func hasExplicitCacheRead(raw string) bool {
	var event map[string]any
	if raw == "" || json.Unmarshal([]byte(raw), &event) != nil {
		return false
	}
	tokens, _ := event["tokens"].(map[string]any)
	for _, fields := range []map[string]any{tokens, event} {
		for _, name := range []string{"cache_read_tokens", "cache_read_input_tokens"} {
			if n := toFloat(fields[name]); n != nil && !math.IsNaN(*n) && !math.IsInf(*n, 0) {
				return true
			}
		}
	}
	return false
}

func cpaServiceTier(record UsageRecord) (tier, evidence string) {
	metadata := cpaMetadata(record)
	for _, item := range []struct{ key, evidence string }{{"effective_service_tier", "effective"}, {"response_service_tier", "response"}, {"outbound_service_tier", "outbound"}} {
		var value string
		if raw, ok := metadata[item.key]; ok && json.Unmarshal(raw, &value) == nil && strings.TrimSpace(value) != "" {
			return strings.ToLower(strings.TrimSpace(value)), item.evidence
		}
	}
	if record.RequestServiceTier != nil {
		return strings.ToLower(strings.TrimSpace(*record.RequestServiceTier)), "request"
	}
	return "", "assumed"
}

func cpaBillingTier(record UsageRecord, fallback string) string {
	var tier string
	if strings.Contains(record.CPAMetadataJSON, `"helper_billing_tier"`) && json.Unmarshal(cpaMetadata(record)["helper_billing_tier"], &tier) == nil && tier != "" {
		return tier
	}
	return fallback
}

func cpaUsageDetails(record UsageRecord, redaction usageRedactionOptions) map[string]any {
	metadata := cpaMetadata(record)
	if len(metadata) == 0 {
		return nil
	}
	encoded, _ := json.Marshal(metadata)
	redacted := redactedRawJSON(string(encoded), usageRecordAuth(record), redaction)
	result, _ := redacted.(map[string]any)
	return result
}
