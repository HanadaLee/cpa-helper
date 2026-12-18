package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
)

const (
	usageObservabilityCacheTTL  = 30 * time.Second
	usageAnalyticsMaxPadBuckets = 24*90 + 1
	usageObservabilityGrainHour = "hour"
	usageObservabilityGrainDay  = "day"
	usageObservabilityTimingV1  = 1
	usageObservabilitySizeV1    = 1
	usageObservabilityWebsocket = "websocket"
)

var usageLatencyHistogramEdgesMS = []int64{0, 1_000, 2_500, 5_000, 10_000, 30_000}

var usageRequestSizeEdges = []int64{
	0,
	64 * 1024,
	256 * 1024,
	512 * 1024,
	768 * 1024,
	1024 * 1024,
	2 * 1024 * 1024,
}

type usagePercentileSummary struct {
	P50         *float64 `json:"p50"`
	P90         *float64 `json:"p90"`
	P95         *float64 `json:"p95"`
	P99         *float64 `json:"p99"`
	Average     *float64 `json:"average"`
	SampleCount int      `json:"sample_count"`
}

type usageLatencyHistogram struct {
	EdgesMS     []int64 `json:"edges_ms"`
	Counts      []int   `json:"counts"`
	SampleCount int     `json:"sample_count"`
}

type usageTimingSummaries struct {
	Latency      usagePercentileSummary `json:"latency"`
	TTFT         usagePercentileSummary `json:"ttft"`
	TTFA         usagePercentileSummary `json:"ttfa"`
	FirstContent usagePercentileSummary `json:"first_content"`
}

type usageLatencySeries struct {
	Times        []int64    `json:"times"`
	SampleCounts []int      `json:"sample_counts"`
	P50          []*float64 `json:"p50"`
	P95          []*float64 `json:"p95"`
	P99          []*float64 `json:"p99"`
	Average      []*float64 `json:"average"`
}

type usageThroughputPoint struct {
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
}

type usageCacheTrendPoint struct {
	TimestampMS      int64    `json:"timestamp_ms"`
	Requests         int      `json:"requests"`
	CachedRequests   int      `json:"cached_requests"`
	InputTokens      int64    `json:"input_tokens"`
	CacheReadTokens  int64    `json:"cache_read_tokens"`
	CacheWriteTokens int64    `json:"cache_write_tokens"`
	CacheRate        *float64 `json:"cache_rate"`
}

type usageCacheSummary struct {
	Requests             int      `json:"requests"`
	CachedRequests       int      `json:"cached_requests"`
	CacheHitRequestRatio *float64 `json:"cache_hit_request_ratio"`
	InputTokens          int64    `json:"input_tokens"`
	CacheReadTokens      int64    `json:"cache_read_tokens"`
	CacheWriteTokens     int64    `json:"cache_write_tokens"`
	CacheReadRate        *float64 `json:"cache_read_rate"`
}

type usageRequestSizeDistribution struct {
	Edges             []int64 `json:"edges"`
	Requests          []int   `json:"requests"`
	Failures          []int   `json:"failures"`
	WebsocketRequests []int   `json:"websocket_requests"`
	WebsocketFailures []int   `json:"websocket_failures"`
	SampleCount       int     `json:"sample_count"`
	Unmeasured        int     `json:"unmeasured"`
}

type usageObservabilityGrain struct {
	Latency    usageLatencySeries     `json:"latency"`
	Throughput []usageThroughputPoint `json:"throughput"`
	Cache      []usageCacheTrendPoint `json:"cache"`
}

type usageObservabilityResponse struct {
	Start       string                        `json:"start"`
	End         string                        `json:"end"`
	Timings     usageTimingSummaries          `json:"timings"`
	Histogram   usageLatencyHistogram         `json:"histogram"`
	Cache       usageCacheSummary             `json:"cache"`
	RequestSize *usageRequestSizeDistribution `json:"request_size,omitempty"`
	Hour        usageObservabilityGrain       `json:"hour"`
	Day         usageObservabilityGrain       `json:"day"`
}

type usageObservabilityRow struct {
	timestamp           time.Time
	latencyMS           *float64
	failed              bool
	inputTokens         int64
	outputTokens        int64
	cachedTokens        int64
	cacheReadTokens     int64
	cacheCreationTokens int64
	reasoningTokens     int64
	totalTokens         int64
}

type usageObservabilityMetadata struct {
	TimingVersion            int             `json:"timing_version"`
	TTFBMS                   *float64        `json:"ttfb_ms"`
	TTFTMS                   *float64        `json:"ttft_ms"`
	TTFAMS                   *float64        `json:"ttfa_ms"`
	OutputTiming             json.RawMessage `json:"output_timing"`
	SizeVersion              int             `json:"size_version"`
	UpstreamTransport        string          `json:"upstream_transport"`
	UpstreamRequestBytes     int64           `json:"upstream_request_bytes"`
	UpstreamRequestWireBytes int64           `json:"upstream_request_wire_bytes"`
	TokenBreakdown           json.RawMessage `json:"token_breakdown"`
}

type usageObservabilityAccumulator struct {
	latencyAll     []float64
	ttftAll        []float64
	ttfaAll        []float64
	firstAll       []float64
	hourLatency    map[time.Time][]float64
	dayLatency     map[time.Time][]float64
	observedHour   map[time.Time]struct{}
	observedDay    map[time.Time]struct{}
	hourThroughput map[time.Time]*usageThroughputPoint
	dayThroughput  map[time.Time]*usageThroughputPoint
	hourCache      map[time.Time]*usageCacheTrendPoint
	dayCache       map[time.Time]*usageCacheTrendPoint
	cache          usageCacheSummary
	histogram      usageLatencyHistogram
	requestSize    usageRequestSizeDistribution
}

func (a *App) usageObservability(w http.ResponseWriter, r *http.Request, filters UsageFilters, user *AuthUser) error {
	scope := accessScope(user, filters.Scope)
	normalized, err := normalizedUsageFilters(filters)
	if err != nil {
		return err
	}
	scoped, err := a.scopedFilters(r.Context(), normalized, scope)
	if err != nil {
		return err
	}
	response, err := a.cachedUsageObservability(r.Context(), usageObservabilityCacheKey(scope, scoped), func(ctx context.Context) (usageObservabilityResponse, error) {
		return a.loadUsageObservability(ctx, scoped)
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, response)
	return nil
}

func usageObservabilityCacheKey(scope usageAccessScope, filters UsageFilters) string {
	value := func(input *string) string {
		if input == nil {
			return ""
		}
		return *input
	}
	timeValue := func(input *time.Time) string {
		if input == nil {
			return ""
		}
		return input.Format(time.RFC3339Nano)
	}
	userID := 0
	if filters.UserID != nil {
		userID = *filters.UserID
	}
	return fmt.Sprintf(
		"admin=%t|scope_user=%d|username=%s|filter_user=%d|start=%s|end=%s|key=%s|user_tag=%d|resource_tag=%d|model=%s|source=%s|endpoint=%s|failed=%v|request=%s",
		scope.IsAdmin, scope.UserID, scope.Username, userID, timeValue(filters.Start), timeValue(filters.End),
		value(filters.APIKeyDescription), usageOptionalInt(filters.UserTagID), usageOptionalInt(filters.ResourceTagID), value(filters.Model), strings.Join(effectiveUsageSourceKeys(filters), ","),
		value(filters.Endpoint), filters.Failed, value(filters.RequestID),
	)
}

func newUsageObservabilityAccumulator() *usageObservabilityAccumulator {
	edges := append([]int64(nil), usageLatencyHistogramEdgesMS...)
	requestEdges := append([]int64(nil), usageRequestSizeEdges...)
	return &usageObservabilityAccumulator{
		hourLatency:    map[time.Time][]float64{},
		dayLatency:     map[time.Time][]float64{},
		observedHour:   map[time.Time]struct{}{},
		observedDay:    map[time.Time]struct{}{},
		hourThroughput: map[time.Time]*usageThroughputPoint{},
		dayThroughput:  map[time.Time]*usageThroughputPoint{},
		hourCache:      map[time.Time]*usageCacheTrendPoint{},
		dayCache:       map[time.Time]*usageCacheTrendPoint{},
		histogram: usageLatencyHistogram{
			EdgesMS: edges,
			Counts:  make([]int, len(edges)),
		},
		requestSize: usageRequestSizeDistribution{
			Edges:             requestEdges,
			Requests:          make([]int, len(requestEdges)),
			Failures:          make([]int, len(requestEdges)),
			WebsocketRequests: make([]int, len(requestEdges)),
			WebsocketFailures: make([]int, len(requestEdges)),
		},
	}
}

func (a *App) loadUsageObservability(ctx context.Context, filters UsageFilters) (usageObservabilityResponse, error) {
	now := time.Now()
	start := now.In(appTimeLocation).Add(-24 * time.Hour)
	end := now.In(appTimeLocation)
	if filters.Start != nil {
		start = *filters.Start
	}
	if filters.End != nil {
		end = *filters.End
	}
	if end.After(now) {
		end = now
	}
	effectiveFilters := filters
	effectiveFilters.Start = &start
	effectiveFilters.End = &end
	where, args := usageWhere(effectiveFilters)
	rows, err := a.db.QueryContext(ctx, `
		SELECT CAST(timestamp AS TEXT), latency_ms, failed, input_tokens, output_tokens, cached_tokens,
		       cache_read_tokens, cache_creation_tokens, reasoning_tokens, total_tokens,
		       COALESCE(cpa_metadata_json, ''),
		       CASE WHEN COALESCE(cpa_metadata_json, '') = '' THEN COALESCE(raw_json, '') ELSE '' END
		FROM usage_records `+where, args...)
	if err != nil {
		return usageObservabilityResponse{}, err
	}
	defer rows.Close()

	acc := newUsageObservabilityAccumulator()
	for rows.Next() {
		var timestamp, metadataJSON, rawFallback string
		var latency sql.NullFloat64
		var failed bool
		var inputTokens, outputTokens, cachedTokens, cacheReadTokens, cacheCreationTokens, reasoningTokens, totalTokens int64
		if err := rows.Scan(
			&timestamp, &latency, &failed, &inputTokens, &outputTokens, &cachedTokens,
			&cacheReadTokens, &cacheCreationTokens, &reasoningTokens, &totalTokens,
			&metadataJSON, &rawFallback,
		); err != nil {
			return usageObservabilityResponse{}, err
		}
		parsed, ok := parseDBTime(timestamp)
		if !ok {
			continue
		}
		row := usageObservabilityRow{
			timestamp:           parsed,
			latencyMS:           nonNegativeFloatPtr(latency),
			failed:              failed,
			inputTokens:         nonNegativeInt64(inputTokens),
			outputTokens:        nonNegativeInt64(outputTokens),
			cachedTokens:        nonNegativeInt64(cachedTokens),
			cacheReadTokens:     nonNegativeInt64(cacheReadTokens),
			cacheCreationTokens: nonNegativeInt64(cacheCreationTokens),
			reasoningTokens:     nonNegativeInt64(reasoningTokens),
			totalTokens:         nonNegativeInt64(totalTokens),
		}
		metadata := parseUsageObservabilityMetadata(metadataJSON, rawFallback)
		acc.add(row, metadata)
	}
	if err := rows.Err(); err != nil {
		return usageObservabilityResponse{}, err
	}
	return acc.response(start, end), nil
}

func (a *usageObservabilityAccumulator) add(row usageObservabilityRow, metadata usageObservabilityMetadata) {
	hourBucket := floorUsageObservabilityTime(row.timestamp, usageObservabilityGrainHour)
	dayBucket := floorUsageObservabilityTime(row.timestamp, usageObservabilityGrainDay)
	a.observedHour[hourBucket] = struct{}{}
	a.observedDay[dayBucket] = struct{}{}

	ttfb := nonNegativeFloatValue(metadata.TTFBMS)
	ttft := validUsageSemanticTiming(metadata.TimingVersion, metadata.TTFTMS, row.latencyMS, ttfb)
	ttfa := validUsageSemanticTiming(metadata.TimingVersion, metadata.TTFAMS, row.latencyMS, ttfb)

	if !row.failed && row.latencyMS != nil {
		latency := *row.latencyMS
		a.latencyAll = append(a.latencyAll, latency)
		a.hourLatency[hourBucket] = append(a.hourLatency[hourBucket], latency)
		a.dayLatency[dayBucket] = append(a.dayLatency[dayBucket], latency)
		index := usageHistogramBucket(latency)
		a.histogram.Counts[index]++
		a.histogram.SampleCount++
		if ttft != nil {
			a.ttftAll = append(a.ttftAll, *ttft)
		}
		if ttfa != nil {
			a.ttfaAll = append(a.ttfaAll, *ttfa)
		}
		if ttft != nil || ttfa != nil {
			var first float64
			if ttft != nil {
				first = *ttft
			}
			if ttfa != nil && (ttft == nil || *ttfa < first) {
				first = *ttfa
			}
			a.firstAll = append(a.firstAll, first)
		}
	}

	a.addThroughput(row, metadata, hourBucket, dayBucket, ttfb)
	a.addCache(row, hourBucket, dayBucket)
	a.addRequestSize(row, metadata)
}

func (a *usageObservabilityAccumulator) addThroughput(row usageObservabilityRow, metadata usageObservabilityMetadata, hourBucket, dayBucket time.Time, ttfb *float64) {
	if row.latencyMS == nil || *row.latencyMS < 0 {
		return
	}
	output, reasoning, ok := metadata.performanceTokens(row)
	if !ok {
		return
	}
	hourPoint := a.hourThroughput[hourBucket]
	if hourPoint == nil {
		hourPoint = &usageThroughputPoint{TimestampMS: hourBucket.UnixMilli()}
		a.hourThroughput[hourBucket] = hourPoint
	}
	dayPoint := a.dayThroughput[dayBucket]
	if dayPoint == nil {
		dayPoint = &usageThroughputPoint{TimestampMS: dayBucket.UnixMilli()}
		a.dayThroughput[dayBucket] = dayPoint
	}
	if output <= 0 || *row.latencyMS <= 0 {
		return
	}
	for _, point := range []*usageThroughputPoint{hourPoint, dayPoint} {
		point.AverageTokens += output
		point.AverageDurationMS += *row.latencyMS
		point.AverageSamples++
		if duration := usageDecodeDuration(*row.latencyMS, ttfb, metadata.OutputTiming); duration != nil {
			point.OutputTokens += output
			point.DecodeDurationMS += *duration
			point.OutputSamples++
		}
		if reasoning <= output {
			point.VisibleTokens += output - reasoning
			point.VisibleDurationMS += *row.latencyMS
			point.VisibleSamples++
		}
	}
}

func (a *usageObservabilityAccumulator) addCache(row usageObservabilityRow, hourBucket, dayBucket time.Time) {
	a.cache.Requests++
	if row.cacheReadTokens > 0 || row.cachedTokens > 0 {
		a.cache.CachedRequests++
	}
	inputTokens := row.inputTokens
	cacheRead := row.cacheReadTokens
	if cacheRead == 0 {
		cacheRead = row.cachedTokens
	}
	a.cache.InputTokens += inputTokens
	a.cache.CacheReadTokens += cacheRead
	a.cache.CacheWriteTokens += row.cacheCreationTokens

	for _, item := range []struct {
		bucket time.Time
		points map[time.Time]*usageCacheTrendPoint
	}{
		{hourBucket, a.hourCache},
		{dayBucket, a.dayCache},
	} {
		point := item.points[item.bucket]
		if point == nil {
			point = &usageCacheTrendPoint{TimestampMS: item.bucket.UnixMilli()}
			item.points[item.bucket] = point
		}
		point.Requests++
		if cacheRead > 0 {
			point.CachedRequests++
		}
		point.InputTokens += inputTokens
		point.CacheReadTokens += cacheRead
		point.CacheWriteTokens += row.cacheCreationTokens
	}
}

func (a *usageObservabilityAccumulator) addRequestSize(row usageObservabilityRow, metadata usageObservabilityMetadata) {
	bytesValue := int64(0)
	if metadata.UpstreamRequestBytes > 0 {
		bytesValue = metadata.UpstreamRequestBytes
	} else if metadata.UpstreamRequestWireBytes > 0 {
		bytesValue = metadata.UpstreamRequestWireBytes
	}
	if metadata.SizeVersion != usageObservabilitySizeV1 || bytesValue <= 0 {
		a.requestSize.Unmeasured++
		return
	}
	index := usageRequestSizeBucket(bytesValue)
	a.requestSize.SampleCount++
	a.requestSize.Requests[index]++
	if strings.EqualFold(strings.TrimSpace(metadata.UpstreamTransport), usageObservabilityWebsocket) {
		a.requestSize.WebsocketRequests[index]++
	}
	if row.failed {
		a.requestSize.Failures[index]++
		if strings.EqualFold(strings.TrimSpace(metadata.UpstreamTransport), usageObservabilityWebsocket) {
			a.requestSize.WebsocketFailures[index]++
		}
	}
}

func (a *usageObservabilityAccumulator) response(start, end time.Time) usageObservabilityResponse {
	hourTimes := usageObservabilityBucketTimes(start, end, usageObservabilityGrainHour, a.observedHour)
	dayTimes := usageObservabilityBucketTimes(start, end, usageObservabilityGrainDay, a.observedDay)
	response := usageObservabilityResponse{
		Start: usageAPITime(start),
		End:   usageAPITime(end),
		Timings: usageTimingSummaries{
			Latency:      summarizeUsagePercentiles(a.latencyAll),
			TTFT:         summarizeUsagePercentiles(a.ttftAll),
			TTFA:         summarizeUsagePercentiles(a.ttfaAll),
			FirstContent: summarizeUsagePercentiles(a.firstAll),
		},
		Histogram: a.histogram,
		Cache:     a.cache,
		Hour: usageObservabilityGrain{
			Latency:    buildUsageLatencySeries(a.hourLatency, hourTimes),
			Throughput: buildUsageThroughputSeries(a.hourThroughput, hourTimes),
			Cache:      buildUsageCacheSeries(a.hourCache, hourTimes),
		},
		Day: usageObservabilityGrain{
			Latency:    buildUsageLatencySeries(a.dayLatency, dayTimes),
			Throughput: buildUsageThroughputSeries(a.dayThroughput, dayTimes),
			Cache:      buildUsageCacheSeries(a.dayCache, dayTimes),
		},
	}
	response.Cache.CacheHitRequestRatio = ratioFloat64(float64(response.Cache.CachedRequests), float64(response.Cache.Requests))
	response.Cache.CacheReadRate = ratioFloat64(float64(response.Cache.CacheReadTokens), float64(response.Cache.InputTokens))
	response.Histogram.EdgesMS = append([]int64(nil), usageLatencyHistogramEdgesMS...)
	if a.requestSize.SampleCount > 0 {
		distribution := a.requestSize
		response.RequestSize = &distribution
	}
	return response
}

func parseUsageObservabilityMetadata(metadataJSON, rawFallback string) usageObservabilityMetadata {
	var metadata usageObservabilityMetadata
	if strings.TrimSpace(metadataJSON) != "" {
		_ = json.Unmarshal([]byte(metadataJSON), &metadata)
		return metadata
	}
	if strings.TrimSpace(rawFallback) == "" {
		return metadata
	}
	var root any
	if json.Unmarshal([]byte(rawFallback), &root) != nil {
		return metadata
	}
	compact := cpaUsageMetadataJSON(root, false)
	_ = json.Unmarshal([]byte(compact), &metadata)
	return metadata
}

func (metadata usageObservabilityMetadata) performanceTokens(row usageObservabilityRow) (int64, int64, bool) {
	if len(bytes.TrimSpace(metadata.TokenBreakdown)) > 0 {
		if bytes.Equal(bytes.TrimSpace(metadata.TokenBreakdown), []byte("null")) {
			return 0, 0, false
		}
		var breakdown cpaTokenBreakdown
		if json.Unmarshal(metadata.TokenBreakdown, &breakdown) != nil || !breakdown.complete() || !usageTokenAccountingMatches(breakdown, row) {
			return 0, 0, false
		}
		return breakdown.Output.TotalTokens, breakdown.Output.ReasoningTokens, true
	}
	return row.outputTokens, row.reasoningTokens, true
}

func usageTokenAccountingMatches(breakdown cpaTokenBreakdown, row usageObservabilityRow) bool {
	if breakdown.TotalTokens != row.totalTokens {
		return false
	}
	cacheRead := row.cacheReadTokens
	if cacheRead == 0 {
		cacheRead = row.cachedTokens
	}
	if breakdown.Input.TotalTokens != row.inputTokens ||
		breakdown.Input.CacheReadTokens != cacheRead ||
		breakdown.Input.CacheWriteTokens != row.cacheCreationTokens ||
		breakdown.Output.ReasoningTokens != row.reasoningTokens {
		return false
	}
	return row.outputTokens == breakdown.Output.TotalTokens || row.outputTokens == breakdown.Output.NonReasoningTokens
}

func usageDecodeDuration(latency float64, ttfb *float64, raw json.RawMessage) *float64 {
	raw = bytes.TrimSpace(raw)
	if len(raw) > 0 {
		if bytes.Equal(raw, []byte("null")) {
			return nil
		}
		var timing struct {
			Version    *int     `json:"version"`
			Streamed   *bool    `json:"streamed"`
			DurationMS *float64 `json:"duration_ms"`
		}
		if json.Unmarshal(raw, &timing) != nil ||
			timing.Version == nil || *timing.Version != 1 ||
			timing.Streamed == nil || !*timing.Streamed ||
			timing.DurationMS == nil || math.IsNaN(*timing.DurationMS) || math.IsInf(*timing.DurationMS, 0) ||
			*timing.DurationMS <= 0 || ttfb == nil || *ttfb > latency || *timing.DurationMS > latency-*ttfb {
			return nil
		}
		return timing.DurationMS
	}
	if ttfb == nil || *ttfb < 0 || latency <= *ttfb {
		return nil
	}
	duration := latency - *ttfb
	return &duration
}

func validUsageSemanticTiming(version int, timing, latency, ttfb *float64) *float64 {
	if version != usageObservabilityTimingV1 || timing == nil || latency == nil || ttfb == nil {
		return nil
	}
	value := *timing
	if math.IsNaN(value) || math.IsInf(value, 0) || value < *ttfb || value > *latency {
		return nil
	}
	return &value
}

func nonNegativeFloatPtr(value sql.NullFloat64) *float64 {
	if !value.Valid || math.IsNaN(value.Float64) || math.IsInf(value.Float64, 0) || value.Float64 < 0 {
		return nil
	}
	result := value.Float64
	return &result
}

func nonNegativeFloatValue(value *float64) *float64 {
	if value == nil || math.IsNaN(*value) || math.IsInf(*value, 0) || *value < 0 {
		return nil
	}
	result := *value
	return &result
}

func nonNegativeInt64(value int64) int64 {
	if value < 0 {
		return 0
	}
	return value
}

func ratioFloat64(numerator, denominator float64) *float64 {
	if denominator <= 0 || math.IsNaN(numerator) || math.IsNaN(denominator) {
		return nil
	}
	value := numerator / denominator
	return &value
}

func floorUsageObservabilityTime(value time.Time, grain string) time.Time {
	local := value.In(appTimeLocation)
	if grain == usageObservabilityGrainDay {
		return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, appTimeLocation)
	}
	return time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), 0, 0, 0, appTimeLocation)
}

func nextUsageObservabilityBucket(value time.Time, grain string) time.Time {
	if grain == usageObservabilityGrainDay {
		return value.AddDate(0, 0, 1)
	}
	return value.Add(time.Hour)
}

func usageObservabilityBucketTimes(start, end time.Time, grain string, observed map[time.Time]struct{}) []time.Time {
	if !end.After(start) {
		return []time.Time{}
	}
	first := floorUsageObservabilityTime(start, grain)
	last := floorUsageObservabilityTime(end.Add(-time.Nanosecond), grain)
	times := make([]time.Time, 0)
	for cursor := first; !cursor.After(last); cursor = nextUsageObservabilityBucket(cursor, grain) {
		times = append(times, cursor)
		if len(times) > usageAnalyticsMaxPadBuckets {
			break
		}
	}
	if len(times) > usageAnalyticsMaxPadBuckets {
		times = times[:0]
		for bucket := range observed {
			times = append(times, bucket)
		}
		sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	}
	return times
}

func buildUsageLatencySeries(samples map[time.Time][]float64, times []time.Time) usageLatencySeries {
	series := usageLatencySeries{
		Times:        make([]int64, len(times)),
		SampleCounts: make([]int, len(times)),
		P50:          make([]*float64, len(times)),
		P95:          make([]*float64, len(times)),
		P99:          make([]*float64, len(times)),
		Average:      make([]*float64, len(times)),
	}
	for index, bucket := range times {
		summary := summarizeUsagePercentiles(samples[bucket])
		series.Times[index] = bucket.UnixMilli()
		series.SampleCounts[index] = summary.SampleCount
		series.P50[index] = summary.P50
		series.P95[index] = summary.P95
		series.P99[index] = summary.P99
		series.Average[index] = summary.Average
	}
	return series
}

func buildUsageThroughputSeries(points map[time.Time]*usageThroughputPoint, times []time.Time) []usageThroughputPoint {
	result := make([]usageThroughputPoint, 0, len(times))
	for _, bucket := range times {
		if point := points[bucket]; point != nil {
			copyPoint := *point
			copyPoint.TimestampMS = bucket.UnixMilli()
			result = append(result, copyPoint)
			continue
		}
		result = append(result, usageThroughputPoint{TimestampMS: bucket.UnixMilli()})
	}
	return result
}

func buildUsageCacheSeries(points map[time.Time]*usageCacheTrendPoint, times []time.Time) []usageCacheTrendPoint {
	result := make([]usageCacheTrendPoint, 0, len(times))
	for _, bucket := range times {
		base := usageCacheTrendPoint{TimestampMS: bucket.UnixMilli()}
		if point := points[bucket]; point != nil {
			base = *point
			base.TimestampMS = bucket.UnixMilli()
		}
		base.CacheRate = ratioFloat64(float64(base.CacheReadTokens), float64(base.InputTokens))
		result = append(result, base)
	}
	return result
}

func usageHistogramBucket(value float64) int {
	for index := len(usageLatencyHistogramEdgesMS) - 1; index >= 0; index-- {
		if value >= float64(usageLatencyHistogramEdgesMS[index]) {
			return index
		}
	}
	return 0
}

func usageRequestSizeBucket(value int64) int {
	for index := len(usageRequestSizeEdges) - 1; index >= 0; index-- {
		if value >= usageRequestSizeEdges[index] {
			return index
		}
	}
	return 0
}

func summarizeUsagePercentiles(samples []float64) usagePercentileSummary {
	if len(samples) == 0 {
		return usagePercentileSummary{}
	}
	sort.Float64s(samples)
	total := 0.0
	for _, sample := range samples {
		total += sample
	}
	average := total / float64(len(samples))
	return usagePercentileSummary{
		P50:         usagePercentile(samples, 50),
		P90:         usagePercentile(samples, 90),
		P95:         usagePercentile(samples, 95),
		P99:         usagePercentile(samples, 99),
		Average:     &average,
		SampleCount: len(samples),
	}
}

func usagePercentile(sorted []float64, rank float64) *float64 {
	if len(sorted) == 0 || rank <= 0 || rank > 100 {
		return nil
	}
	index := int(math.Ceil((rank/100)*float64(len(sorted)))) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(sorted) {
		index = len(sorted) - 1
	}
	value := sorted[index]
	return &value
}
