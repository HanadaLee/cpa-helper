package app_test

import (
	"net/http"
	"testing"
)

func TestKeeperAccountsIncludeRecentRequestHealth(t *testing.T) {
	h, cookies := cpaManagementTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v8/management/credentials" && r.Method == http.MethodGet:
			writeTestJSON(t, w, map[string]any{"items": []any{map[string]any{
				"name":     "codex-health.json",
				"type":     "codex",
				"email":    "health@example.test",
				"success":  2,
				"failed":   1,
				"disabled": false,
				"recent_requests": []any{
					map[string]any{"time": "10:00-10:10", "success": 2, "failed": 1},
				},
			}}})
		default:
			http.NotFound(w, r)
		}
	}))

	var response struct {
		Items []struct {
			Name           string `json:"name"`
			RecentRequests []struct {
				Time    string `json:"time"`
				Success int64  `json:"success"`
				Failed  int64  `json:"failed"`
			} `json:"recent_requests"`
		} `json:"items"`
	}
	requestJSON(t, h, http.MethodGet, "/api/codex-keeper/accounts", nil, cookies, &response)
	if len(response.Items) != 1 || len(response.Items[0].RecentRequests) != 1 {
		t.Fatalf("keeper account recent requests = %+v", response.Items)
	}
	bucket := response.Items[0].RecentRequests[0]
	if response.Items[0].Name != "codex-health.json" || bucket.Time != "10:00-10:10" || bucket.Success != 2 || bucket.Failed != 1 {
		t.Fatalf("keeper account recent request bucket = %+v", response.Items[0])
	}
}
