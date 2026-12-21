package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRecentRequestBucketsFromAnyAndMerge(t *testing.T) {
	raw := []any{
		map[string]any{"time": "10:00-10:10", "success": float64(2), "failed": float64(1)},
		map[string]any{"time": "10:10-10:20", "success": "3", "failed": 0},
	}
	buckets := recentRequestBucketsFromAny(raw)
	if len(buckets) != 2 || buckets[0].Success != 2 || buckets[0].Failed != 1 || buckets[1].Success != 3 {
		t.Fatalf("parsed buckets = %+v", buckets)
	}
	if empty := recentRequestBucketsFromAny(nil); empty == nil || len(empty) != 0 {
		t.Fatalf("missing buckets = %#v, want non-nil empty slice", empty)
	}

	merged := mergeRecentRequestBuckets(buckets, []recentRequestBucket{
		{Time: "10:00-10:10", Success: 4, Failed: 5},
		{Time: "10:10-10:20", Success: 6, Failed: 7},
	})
	if len(merged) != 2 || merged[0].Success != 6 || merged[0].Failed != 6 || merged[1].Success != 9 || merged[1].Failed != 7 {
		t.Fatalf("merged buckets = %+v", merged)
	}
}

func TestKeeperAccountResponsesIncludeRecentRequests(t *testing.T) {
	responses := (&App{}).keeperAccountResponses([]keeperAccount{
		{
			Name: "active.json",
			RecentRequests: []recentRequestBucket{
				{Time: "10:00-10:10", Success: 8, Failed: 2},
			},
		},
		{Name: "empty.json"},
	}, nil)
	if len(responses) != 2 || len(responses[0].RecentRequests) != 1 || responses[0].RecentRequests[0].Success != 8 {
		t.Fatalf("account responses = %+v", responses)
	}
	payload, err := json.Marshal(responses[1])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(payload), `"recent_requests":[]`) {
		t.Fatalf("missing recent_requests was not serialized as []: %s", payload)
	}
}

func TestBuildUpstreamRecentRequestsMatchesKeysAndMergesCompatibleKeys(t *testing.T) {
	snapshot := upstreamSectionsSnapshot{Sections: map[string][]any{
		"codex-api-key": {
			map[string]any{"api-key": "codex-key", "base-url": "https://codex.example.test/v1"},
			map[string]any{"api-key": "unmatched-key", "base-url": "https://codex.example.test/v1"},
		},
		"openai-compatibility": {
			map[string]any{
				"name":     "VAST",
				"base-url": "https://vast.example.test/v1",
				"api-key-entries": []any{
					map[string]any{"api-key": "vast-first"},
					map[string]any{"api-key": "vast-second"},
				},
			},
		},
	}}
	usage := map[string]map[string]upstreamAPIKeyUsageEntry{
		"codex": {
			"https://codex.example.test/v1|codex-key": {
				RecentRequests: []recentRequestBucket{
					{Time: "10:00-10:10", Success: 2, Failed: 1},
					{Time: "10:10-10:20", Success: 3, Failed: 0},
				},
			},
			"https://other.example.test/v1|codex-key": {
				RecentRequests: []recentRequestBucket{{Time: "10:00-10:10", Success: 99, Failed: 99}},
			},
		},
		"vast": {
			"https://vast.example.test/v1|vast-first": {
				RecentRequests: []recentRequestBucket{
					{Time: "10:00-10:10", Success: 4, Failed: 0},
					{Time: "10:10-10:20", Success: 1, Failed: 1},
				},
			},
			"https://vast.example.test/v1|vast-second": {
				RecentRequests: []recentRequestBucket{
					{Time: "10:00-10:10", Success: 5, Failed: 2},
					{Time: "10:10-10:20", Success: 7, Failed: 0},
				},
			},
		},
	}

	result := buildUpstreamRecentRequests(snapshot, usage)
	codex := result["codex-api-key"]
	if len(codex) != 2 || len(codex[0]) != 2 || codex[0][0].Success != 2 || codex[0][1].Success != 3 {
		t.Fatalf("codex recent requests = %+v", codex)
	}
	if codex[1] == nil || len(codex[1]) != 0 {
		t.Fatalf("unmatched recent requests = %#v, want []", codex[1])
	}
	if result["gemini-api-key"] == nil {
		t.Fatal("empty sections must still be present")
	}
	compat := result["openai-compatibility"]
	if len(compat) != 1 || len(compat[0]) != 2 || compat[0][0].Success != 9 || compat[0][0].Failed != 2 || compat[0][1].Success != 8 || compat[0][1].Failed != 1 {
		t.Fatalf("merged compatible recent requests = %+v", compat)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"codex-key", "vast-first", "vast-second"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("upstream recent request response leaked API key %q: %s", secret, encoded)
		}
	}
}

func TestLoadUpstreamRecentRequestsDegradesWhenCoreRouteIsMissing(t *testing.T) {
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer core.Close()
	cfg := AppConfig{
		Collector:   CollectorConfig{CLIProxyURL: core.URL, ManagementKey: "test-key"},
		CodexKeeper: KeeperConfig{CPATimeoutSeconds: 1, MaxRetries: 0},
	}
	snapshot := upstreamSectionsSnapshot{Sections: map[string][]any{
		"codex-api-key": {map[string]any{"api-key": "configured-key"}},
	}}
	result := (&App{}).loadUpstreamRecentRequests(context.Background(), cfg, snapshot)
	if rows := result["codex-api-key"]; len(rows) != 1 || rows[0] == nil || len(rows[0]) != 0 {
		t.Fatalf("degraded recent requests = %#v", rows)
	}
}
