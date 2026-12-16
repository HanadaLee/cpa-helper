package app_test

import (
	"math"
	"net/http"
	"net/url"
	"testing"
	"time"

	backendApp "cpa-helper/backend/internal/app"
)

type observabilityPercentileSummary struct {
	P50         *float64 `json:"p50"`
	P90         *float64 `json:"p90"`
	P95         *float64 `json:"p95"`
	P99         *float64 `json:"p99"`
	Average     *float64 `json:"average"`
	SampleCount int      `json:"sample_count"`
}

type observabilityResponse struct {
	Timings struct {
		Latency      observabilityPercentileSummary `json:"latency"`
		TTFT         observabilityPercentileSummary `json:"ttft"`
		TTFA         observabilityPercentileSummary `json:"ttfa"`
		FirstContent observabilityPercentileSummary `json:"first_content"`
	} `json:"timings"`
	Histogram struct {
		EdgesMS     []int64 `json:"edges_ms"`
		Counts      []int   `json:"counts"`
		SampleCount int     `json:"sample_count"`
	} `json:"histogram"`
	Cache struct {
		Requests             int      `json:"requests"`
		CachedRequests       int      `json:"cached_requests"`
		CacheHitRequestRatio *float64 `json:"cache_hit_request_ratio"`
		InputTokens          int64    `json:"input_tokens"`
		CacheReadTokens      int64    `json:"cache_read_tokens"`
		CacheWriteTokens     int64    `json:"cache_write_tokens"`
		CacheReadRate        *float64 `json:"cache_read_rate"`
	} `json:"cache"`
	RequestSize *struct {
		Edges             []int64 `json:"edges"`
		Requests          []int   `json:"requests"`
		Failures          []int   `json:"failures"`
		WebsocketRequests []int   `json:"websocket_requests"`
		WebsocketFailures []int   `json:"websocket_failures"`
		SampleCount       int     `json:"sample_count"`
		Unmeasured        int     `json:"unmeasured"`
	} `json:"request_size"`
	Hour struct {
		Latency struct {
			Times        []int64    `json:"times"`
			SampleCounts []int      `json:"sample_counts"`
			P50          []*float64 `json:"p50"`
		} `json:"latency"`
		Throughput []struct {
			TimestampMS       int64   `json:"timestamp_ms"`
			OutputTokens      int64   `json:"output_tokens"`
			DecodeDurationMS  float64 `json:"decode_duration_ms"`
			OutputSamples     int     `json:"output_samples"`
			AverageTokens     int64   `json:"average_tokens"`
			AverageDurationMS float64 `json:"average_duration_ms"`
			AverageSamples    int     `json:"average_samples"`
			VisibleTokens     int64   `json:"visible_tokens"`
			VisibleDurationMS float64 `json:"visible_duration_ms"`
			VisibleSamples    int     `json:"visible_samples"`
		} `json:"throughput"`
		Cache []struct {
			TimestampMS      int64    `json:"timestamp_ms"`
			Requests         int      `json:"requests"`
			CachedRequests   int      `json:"cached_requests"`
			InputTokens      int64    `json:"input_tokens"`
			CacheReadTokens  int64    `json:"cache_read_tokens"`
			CacheWriteTokens int64    `json:"cache_write_tokens"`
			CacheRate        *float64 `json:"cache_rate"`
		} `json:"cache"`
	} `json:"hour"`
}

type observabilitySeed struct {
	Timestamp           string
	LatencyMS           float64
	Failed              bool
	InputTokens         int64
	OutputTokens        int64
	CachedTokens        int64
	CacheReadTokens     int64
	CacheCreationTokens int64
	ReasoningTokens     int64
	TotalTokens         int64
	MetadataJSON        string
	DedupeKey           string
}

func seedObservabilityRecord(t *testing.T, dataDir string, seed observabilitySeed) {
	t.Helper()
	timestamp, err := time.Parse(time.RFC3339Nano, seed.Timestamp)
	if err != nil {
		t.Fatalf("invalid fixture timestamp %q: %v", seed.Timestamp, err)
	}
	stored := timestamp.In(time.FixedZone("Asia/Shanghai", 8*60*60)).Format("2006-01-02T15:04:05.999999-07:00")
	db := openUsageTestDB(t, dataDir)
	defer db.Close()
	_, err = db.Exec(`
		INSERT INTO usage_records (
			created_at, timestamp, usage_username, source_key, request_id, latency_ms, failed,
			input_tokens, output_tokens, cached_tokens, cache_read_tokens, cache_creation_tokens,
			reasoning_tokens, total_tokens, dedupe_key, raw_json, cpa_metadata_json
		) VALUES (?, ?, 'admin', 'observability', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '{}', ?)
	`, stored, stored, seed.DedupeKey, seed.LatencyMS, seed.Failed, seed.InputTokens, seed.OutputTokens,
		seed.CachedTokens, seed.CacheReadTokens, seed.CacheCreationTokens, seed.ReasoningTokens,
		seed.TotalTokens, seed.DedupeKey, seed.MetadataJSON)
	if err != nil {
		t.Fatalf("seed observability record: %v", err)
	}
}

func TestUsageObservabilityAggregatesPerformanceAndReliabilityMetrics(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("CPA_HELPER_DATA_DIR", dataDir)
	app, err := backendApp.New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	defer app.Close()
	handler := app.Routes()
	cookies := requestJSON(t, handler, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)

	seedObservabilityRecord(t, dataDir, observabilitySeed{
		Timestamp: "2026-05-16T10:05:00+08:00", LatencyMS: 1000, InputTokens: 200, OutputTokens: 100,
		CacheReadTokens: 50, CacheCreationTokens: 20, ReasoningTokens: 20, TotalTokens: 300, DedupeKey: "obs-a",
		MetadataJSON: `{"timing_version":1,"ttfb_ms":200,"ttft_ms":300,"ttfa_ms":500,"output_timing":{"version":1,"streamed":true,"duration_ms":600},"size_version":1,"upstream_request_bytes":70000,"upstream_transport":"http"}`,
	})
	seedObservabilityRecord(t, dataDir, observabilitySeed{
		Timestamp: "2026-05-16T10:35:00+08:00", LatencyMS: 2000, InputTokens: 100, OutputTokens: 200,
		CacheCreationTokens: 10, TotalTokens: 300, DedupeKey: "obs-b",
		MetadataJSON: `{"timing_version":1,"ttfb_ms":500,"ttft_ms":700,"ttfa_ms":900,"output_timing":{"version":1,"streamed":true,"duration_ms":1000},"size_version":1,"upstream_request_bytes":300000,"upstream_transport":"websocket","token_breakdown":{"schema_version":2,"quality":"complete","total_tokens":300,"unclassified_tokens":0,"input":{"total_tokens":100,"uncached_tokens":90,"cache_read_tokens":0,"cache_write_tokens":10},"output":{"total_tokens":200,"non_reasoning_tokens":200,"reasoning_tokens":0}}}`,
	})
	seedObservabilityRecord(t, dataDir, observabilitySeed{
		Timestamp: "2026-05-16T11:05:00+08:00", LatencyMS: 4000, Failed: true, InputTokens: 50, OutputTokens: 10,
		CachedTokens: 25, CacheReadTokens: 25, TotalTokens: 60, DedupeKey: "obs-c",
		MetadataJSON: `{"size_version":1,"upstream_request_bytes":800000,"upstream_transport":"websocket"}`,
	})
	seedObservabilityRecord(t, dataDir, observabilitySeed{
		Timestamp: "2026-05-16T11:15:00+08:00", LatencyMS: 500, InputTokens: 50, OutputTokens: 50,
		CacheReadTokens: 25, TotalTokens: 100, DedupeKey: "obs-d",
		MetadataJSON: `{"ttfb_ms":100,"size_version":1,"upstream_request_bytes":1000,"upstream_transport":"http"}`,
	})

	query := url.Values{
		"scope": {"admin"},
		"start": {"2026-05-16T10:00:00+08:00"},
		"end":   {"2026-05-16T12:00:00+08:00"},
	}
	var response observabilityResponse
	requestJSON(t, handler, http.MethodGet, "/api/usage/observability?"+query.Encode(), nil, cookies, &response)

	if response.Timings.Latency.SampleCount != 3 || !almost(response.Timings.Latency.P50, 1000) ||
		!almost(response.Timings.Latency.P95, 2000) || !almost(response.Timings.Latency.Average, 3500.0/3.0) {
		t.Fatalf("latency summary = %#v", response.Timings.Latency)
	}
	if response.Timings.TTFT.SampleCount != 2 || !almost(response.Timings.TTFT.P50, 300) ||
		!almost(response.Timings.FirstContent.P95, 700) {
		t.Fatalf("semantic timing summaries = ttft:%#v first:%#v", response.Timings.TTFT, response.Timings.FirstContent)
	}
	if response.Histogram.SampleCount != 3 || len(response.Histogram.Counts) != 6 ||
		response.Histogram.Counts[0] != 1 || response.Histogram.Counts[1] != 2 {
		t.Fatalf("latency histogram = %#v", response.Histogram)
	}
	if response.Cache.Requests != 4 || response.Cache.CachedRequests != 3 ||
		response.Cache.InputTokens != 400 || response.Cache.CacheReadTokens != 100 || response.Cache.CacheWriteTokens != 30 ||
		!almost(response.Cache.CacheHitRequestRatio, 0.75) || !almost(response.Cache.CacheReadRate, 0.25) {
		t.Fatalf("cache summary = %#v", response.Cache)
	}
	if response.RequestSize == nil || response.RequestSize.SampleCount != 4 || response.RequestSize.Unmeasured != 0 ||
		response.RequestSize.Requests[0] != 1 || response.RequestSize.Requests[1] != 1 ||
		response.RequestSize.Requests[2] != 1 || response.RequestSize.Requests[4] != 1 ||
		response.RequestSize.WebsocketRequests[2] != 1 || response.RequestSize.Failures[4] != 1 ||
		response.RequestSize.WebsocketFailures[4] != 1 {
		t.Fatalf("request size distribution = %#v", response.RequestSize)
	}
	if len(response.Hour.Latency.Times) != 2 || response.Hour.Latency.SampleCounts[0] != 2 || response.Hour.Latency.SampleCounts[1] != 1 {
		t.Fatalf("hourly latency series = %#v", response.Hour.Latency)
	}
	if len(response.Hour.Throughput) != 2 || response.Hour.Throughput[0].OutputTokens != 300 ||
		!near(response.Hour.Throughput[0].DecodeDurationMS, 1600) || response.Hour.Throughput[0].OutputSamples != 2 ||
		response.Hour.Throughput[1].OutputTokens != 50 || !near(response.Hour.Throughput[1].DecodeDurationMS, 400) ||
		response.Hour.Throughput[1].OutputSamples != 1 || response.Hour.Throughput[1].AverageTokens != 60 ||
		!near(response.Hour.Throughput[1].AverageDurationMS, 4500) {
		t.Fatalf("hourly throughput series = %#v", response.Hour.Throughput)
	}
	if len(response.Hour.Cache) != 2 || response.Hour.Cache[0].Requests != 2 || response.Hour.Cache[0].CachedRequests != 1 ||
		response.Hour.Cache[1].Requests != 2 || response.Hour.Cache[1].CachedRequests != 2 || !almost(response.Hour.Cache[1].CacheRate, 0.5) {
		t.Fatalf("hourly cache series = %#v", response.Hour.Cache)
	}
}

func TestUsageObservabilityHandlesTTFAWithoutTTFT(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("CPA_HELPER_DATA_DIR", dataDir)
	app, err := backendApp.New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	defer app.Close()
	handler := app.Routes()
	cookies := requestJSON(t, handler, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)

	seedObservabilityRecord(t, dataDir, observabilitySeed{
		Timestamp: "2026-05-16T12:10:00+08:00", LatencyMS: 1500, InputTokens: 200, OutputTokens: 100,
		TotalTokens: 300, DedupeKey: "obs-ttfa-only",
		MetadataJSON: `{"timing_version":1,"ttfb_ms":200,"ttfa_ms":700}`,
	})
	query := url.Values{
		"scope": {"admin"},
		"start": {"2026-05-16T12:00:00+08:00"},
		"end":   {"2026-05-16T13:00:00+08:00"},
	}
	var response observabilityResponse
	requestJSON(t, handler, http.MethodGet, "/api/usage/observability?"+query.Encode(), nil, cookies, &response)
	if response.Timings.TTFT.SampleCount != 0 || response.Timings.TTFA.SampleCount != 1 ||
		!almost(response.Timings.TTFA.P50, 700) || response.Timings.FirstContent.SampleCount != 1 ||
		!almost(response.Timings.FirstContent.P50, 700) {
		t.Fatalf("ttfa-only semantic timing = ttft:%#v ttfa:%#v first:%#v",
			response.Timings.TTFT, response.Timings.TTFA, response.Timings.FirstContent)
	}
}

func TestUsageObservabilityExcludesRecordsBeyondCurrentTime(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("CPA_HELPER_DATA_DIR", dataDir)
	app, err := backendApp.New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	defer app.Close()
	handler := app.Routes()
	cookies := requestJSON(t, handler, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)

	now := time.Now()
	seedObservabilityRecord(t, dataDir, observabilitySeed{
		Timestamp: now.Add(time.Hour).Format(time.RFC3339Nano), LatencyMS: 1000, InputTokens: 100,
		OutputTokens: 50, TotalTokens: 150, DedupeKey: "obs-future",
		MetadataJSON: `{"size_version":1,"upstream_request_bytes":2048}`,
	})
	query := url.Values{
		"scope": {"admin"},
		"start": {now.Add(-time.Hour).Format(time.RFC3339Nano)},
		"end":   {now.Add(2 * time.Hour).Format(time.RFC3339Nano)},
	}
	var response observabilityResponse
	requestJSON(t, handler, http.MethodGet, "/api/usage/observability?"+query.Encode(), nil, cookies, &response)
	if response.Histogram.SampleCount != 0 || response.Timings.Latency.SampleCount != 0 || response.RequestSize != nil {
		t.Fatalf("future observability data leaked into response: histogram=%d latency=%d request_size=%#v",
			response.Histogram.SampleCount, response.Timings.Latency.SampleCount, response.RequestSize)
	}
}

func TestUsageOverviewRealtimeTrafficUsesThreeHourTenMinuteBuckets(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("CPA_HELPER_DATA_DIR", dataDir)
	app, err := backendApp.New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	defer app.Close()
	handler := app.Routes()
	cookies := requestJSON(t, handler, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)

	now := time.Now().UTC()
	for index, seed := range []struct {
		offset time.Duration
		failed bool
	}{
		{5 * time.Minute, false},
		{15 * time.Minute, true},
		{2 * time.Hour, false},
		{4 * time.Hour, false},
	} {
		seedObservabilityRecord(t, dataDir, observabilitySeed{
			Timestamp: now.Add(-seed.offset).Format(time.RFC3339Nano),
			LatencyMS: 100, Failed: seed.failed, InputTokens: 10, OutputTokens: 5, TotalTokens: 15,
			MetadataJSON: `{}`, DedupeKey: "realtime-" + time.Duration(index).String(),
		})
	}

	query := url.Values{
		"scope":           {"admin"},
		"include_options": {"false"},
		"start":           {now.Add(-48 * time.Hour).Format(time.RFC3339Nano)},
		"end":             {now.Add(-47 * time.Hour).Format(time.RFC3339Nano)},
	}
	var response struct {
		RealtimeTrends []struct {
			Bucket        string `json:"bucket"`
			Records       int    `json:"records"`
			FailedRecords int    `json:"failed_records"`
		} `json:"realtime_trends"`
	}
	requestJSON(t, handler, http.MethodGet, "/api/usage/overview?"+query.Encode(), nil, cookies, &response)
	if len(response.RealtimeTrends) != 18 {
		t.Fatalf("realtime bucket count = %d, want 18", len(response.RealtimeTrends))
	}
	total, failed := 0, 0
	for _, item := range response.RealtimeTrends {
		total += item.Records
		failed += item.FailedRecords
	}
	if total != 3 || failed != 1 {
		t.Fatalf("realtime totals = %d/%d, want 3/1", total, failed)
	}
}

func almost(value *float64, want float64) bool {
	return value != nil && math.Abs(*value-want) < 1e-6
}

func near(value, want float64) bool {
	return math.Abs(value-want) < 1e-6
}
