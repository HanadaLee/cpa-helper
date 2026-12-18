package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestRemoveResourceGroupAllowlistRulesPreservesEmptyDenyAllArrays(t *testing.T) {
	revision := `"` + strings.Repeat("a", 64) + `"`
	ref := strings.Repeat("1", 64)
	var putBody map[string]any
	cpa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v8/management/config/access/resource-allowlists" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("ETag", revision)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"auth-files": map[string]any{
					"target.json":   []string{ref},
					"deny-all.json": []string{},
				},
				"upstream-api-keys": map[string]any{
					"empty-upstream": []string{},
				},
			})
		case http.MethodPut:
			if got := r.Header.Get("If-Match"); got != revision {
				t.Errorf("If-Match = %q, want %q", got, revision)
			}
			if err := json.NewDecoder(r.Body).Decode(&putBody); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		default:
			http.Error(w, "method", http.StatusMethodNotAllowed)
		}
	}))
	defer cpa.Close()

	t.Setenv("CPA_HELPER_DATA_DIR", t.TempDir())
	app, err := New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	defer app.Close()
	configureKeeperTestCPA(t, app, cpa.URL, nil)
	cfg, err := app.loadConfig(context.Background())
	if err != nil {
		t.Fatalf("loadConfig failed: %v", err)
	}

	removed, err := app.removeResourceGroupAllowlistRules(context.Background(), cfg, []string{"target.json"}, nil)
	if err != nil {
		t.Fatalf("removeResourceGroupAllowlistRules failed: %v", err)
	}
	if !reflect.DeepEqual(removed.AuthFiles["target.json"], []string{ref}) {
		t.Fatalf("removed rules = %#v", removed)
	}
	authFiles, ok := putBody["auth-files"].(map[string]any)
	if !ok {
		t.Fatalf("PUT auth-files = %#v", putBody["auth-files"])
	}
	if _, exists := authFiles["target.json"]; exists {
		t.Fatalf("target rule was not removed: %#v", authFiles)
	}
	denied, ok := authFiles["deny-all.json"].([]any)
	if !ok || len(denied) != 0 {
		t.Fatalf("empty auth-file rule became %#v, want []", authFiles["deny-all.json"])
	}
	upstreamRules, ok := putBody["upstream-api-keys"].(map[string]any)
	if !ok {
		t.Fatalf("PUT upstream-api-keys = %#v", putBody["upstream-api-keys"])
	}
	upstreamDenied, ok := upstreamRules["empty-upstream"].([]any)
	if !ok || len(upstreamDenied) != 0 {
		t.Fatalf("empty upstream rule became %#v, want []", upstreamRules["empty-upstream"])
	}
}

func TestRestoreResourceGroupAllowlistRulesPreservesEmptyDenyAllArrays(t *testing.T) {
	revision := `"` + strings.Repeat("b", 64) + `"`
	var putBody resourceAllowlistRules
	cpa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v8/management/config/access/resource-allowlists" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("ETag", revision)
			_, _ = w.Write([]byte(`{}`))
		case http.MethodPut:
			if err := json.NewDecoder(r.Body).Decode(&putBody); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		default:
			http.Error(w, "method", http.StatusMethodNotAllowed)
		}
	}))
	defer cpa.Close()

	t.Setenv("CPA_HELPER_DATA_DIR", t.TempDir())
	app, err := New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	defer app.Close()
	configureKeeperTestCPA(t, app, cpa.URL, nil)
	cfg, err := app.loadConfig(context.Background())
	if err != nil {
		t.Fatalf("loadConfig failed: %v", err)
	}

	removed := resourceAllowlistRules{
		AuthFiles: map[string][]string{
			"deny-all.json": {},
		},
	}
	if err := app.restoreResourceGroupAllowlistRules(context.Background(), cfg, removed); err != nil {
		t.Fatalf("restoreResourceGroupAllowlistRules failed: %v", err)
	}
	refs, exists := putBody.AuthFiles["deny-all.json"]
	if !exists || refs == nil || len(refs) != 0 {
		t.Fatalf("restored empty rule = %#v, want non-nil empty slice", refs)
	}
}

func TestKeeperHTTPErrorIncludesCoreValidationMessage(t *testing.T) {
	err := keeperHTTPError(http.StatusUnprocessableEntity, []byte(`{"error":"invalid_config","message":"access.resource-allowlists.auth-files requires a list of key references"}`))
	want := "CLIProxyAPI 管理请求失败：HTTP 422：access.resource-allowlists.auth-files requires a list of key references"
	if err == nil || err.Error() != want {
		t.Fatalf("keeperHTTPError() = %v, want %q", err, want)
	}
}
