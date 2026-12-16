package app

import (
	"testing"
	"time"
)

func TestUsageLatencyHistogramUsesMergedAndExtendedBuckets(t *testing.T) {
	wantEdges := []int64{0, 1_000, 2_500, 5_000, 10_000, 30_000}
	if len(usageLatencyHistogramEdgesMS) != len(wantEdges) {
		t.Fatalf("histogram edges = %v, want %v", usageLatencyHistogramEdgesMS, wantEdges)
	}
	for index, edge := range wantEdges {
		if usageLatencyHistogramEdgesMS[index] != edge {
			t.Fatalf("histogram edges = %v, want %v", usageLatencyHistogramEdgesMS, wantEdges)
		}
	}
	cases := []struct {
		latencyMS float64
		want      int
	}{
		{0, 0}, {999.9, 0}, {1_000, 1}, {2_499.9, 1}, {2_500, 2},
		{4_999.9, 2}, {5_000, 3}, {9_999.9, 3}, {10_000, 4}, {29_999.9, 4},
		{30_000, 5}, {120_000, 5},
	}
	for _, tc := range cases {
		if got := usageHistogramBucket(tc.latencyMS); got != tc.want {
			t.Errorf("usageHistogramBucket(%v) = %d, want %d", tc.latencyMS, got, tc.want)
		}
	}
}

func TestNormalizedUsageFiltersCapsEndAtNow(t *testing.T) {
	now := time.Date(2026, 12, 17, 13, 45, 30, 0, appTimeLocation)
	start := time.Date(2026, 12, 17, 0, 0, 0, 0, appTimeLocation)
	future := now.Add(8 * time.Hour)
	got, err := normalizedUsageFiltersAt(UsageFilters{Start: &start, End: &future}, now)
	if err != nil || got.End == nil || !got.End.Equal(now) {
		t.Fatalf("normalized end = %v, want %v", got.End, now)
	}
	if err != nil || got.Start == nil || !got.Start.Equal(start) {
		t.Fatalf("normalized start = %v, want %v", got.Start, start)
	}

	defaulted, err := normalizedUsageFiltersAt(UsageFilters{}, now)
	if err != nil || defaulted.Start == nil || !defaulted.Start.Equal(start) || defaulted.End == nil || !defaulted.End.Equal(now) {
		t.Fatalf("default range = %v - %v, want %v - %v", defaulted.Start, defaulted.End, start, now)
	}

	past := now.Add(-time.Hour)
	unchanged, err := normalizedUsageFiltersAt(UsageFilters{Start: &start, End: &past}, now)
	if err != nil || unchanged.End == nil || !unchanged.End.Equal(past) {
		t.Fatalf("past end changed to %v, want %v", unchanged.End, past)
	}

	futureStart := now.Add(time.Minute)
	if _, err := normalizedUsageFiltersAt(UsageFilters{Start: &futureStart, End: &future}, now); err == nil {
		t.Fatal("future start and end should be rejected instead of producing a reversed range")
	}
	if _, err := normalizedUsageFiltersAt(UsageFilters{Start: &futureStart}, now); err == nil {
		t.Fatal("future start should be rejected")
	}
	reversedStart := now.Add(-time.Hour)
	reversedEnd := now.Add(-2 * time.Hour)
	if _, err := normalizedUsageFiltersAt(UsageFilters{Start: &reversedStart, End: &reversedEnd}, now); err == nil {
		t.Fatal("reversed range should be rejected")
	}
}
