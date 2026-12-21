package app_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestUpstreamListIncludesRecentRequestHealth(t *testing.T) {
	revision := `"` + strings.Repeat("c", 64) + `"`
	h, cookies := cpaManagementTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v8/management/config/api-keys" && r.Method == http.MethodGet:
			w.Header().Set("ETag", revision)
			writeTestJSON(t, w, map[string]any{
				"codex": []any{map[string]any{
					"name": "production", "base-url": "https://codex.example.test/v1",
					"keys": []any{map[string]any{"api-key": "codex-health-secret"}},
				}},
				"openai-compatibility": []any{map[string]any{
					"name": "VAST", "base-url": "https://vast.example.test/v1",
					"keys": []any{
						map[string]any{"api-key": "vast-health-first"},
						map[string]any{"api-key": "vast-health-second"},
					},
				}},
			})
		case r.URL.Path == "/v0/management/api-key-usage" && r.Method == http.MethodGet:
			writeTestJSON(t, w, map[string]any{
				"codex": map[string]any{
					"https://codex.example.test/v1|codex-health-secret": map[string]any{
						"success": 2, "failed": 1,
						"recent_requests": []any{
							map[string]any{"time": "10:00-10:10", "success": 2, "failed": 1},
						},
					},
				},
				"vast": map[string]any{
					"https://vast.example.test/v1|vast-health-first": map[string]any{
						"success": 1, "failed": 0,
						"recent_requests": []any{
							map[string]any{"time": "10:00-10:10", "success": 1, "failed": 0},
						},
					},
					"https://vast.example.test/v1|vast-health-second": map[string]any{
						"success": 4, "failed": 2,
						"recent_requests": []any{
							map[string]any{"time": "10:00-10:10", "success": 4, "failed": 2},
						},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))

	var response struct {
		RecentRequests map[string][][]struct {
			Time    string `json:"time"`
			Success int64  `json:"success"`
			Failed  int64  `json:"failed"`
		} `json:"recent_requests"`
	}
	requestJSON(t, h, http.MethodGet, "/api/upstreams", nil, cookies, &response)
	codex := response.RecentRequests["codex-api-key"]
	if len(codex) != 1 || len(codex[0]) != 1 || codex[0][0].Success != 2 || codex[0][0].Failed != 1 {
		t.Fatalf("codex recent requests = %+v", codex)
	}
	compat := response.RecentRequests["openai-compatibility"]
	if len(compat) != 1 || len(compat[0]) != 1 || compat[0][0].Success != 5 || compat[0][0].Failed != 2 {
		t.Fatalf("openai-compatible recent requests = %+v", compat)
	}
	if rows := response.RecentRequests["gemini-api-key"]; rows == nil || len(rows) != 0 {
		t.Fatalf("empty section recent requests = %#v, want []", rows)
	}
}
