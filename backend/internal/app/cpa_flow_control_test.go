package app_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	backendApp "cpa-helper/backend/internal/app"
)

func TestCPAFlowControlStatusAndPreviewProxy(t *testing.T) {
	var previewBody map[string]any
	cpa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-management-key" {
			http.Error(w, "missing authorization", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v0/management/flow-control":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"schema-version":     3,
				"supported":          true,
				"configured-enabled": false,
				"configured-policy": map[string]any{
					"version": 3,
					"enabled": false,
					"rules":   []any{},
				},
				"keys":     []map[string]any{{"ref": "key-ref", "label": "API Key 1"}},
				"accounts": []map[string]any{{"ref": "account-ref", "label": "codex-a.json", "provider": "codex"}},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v0/management/flow-control/preview":
			if err := json.NewDecoder(r.Body).Decode(&previewBody); err != nil {
				http.Error(w, "invalid body", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"schema-version": 3,
				"results":        []map[string]any{{"allowed": true}},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v0/management/flow-control/migration-preview":
			_ = json.NewEncoder(w).Encode(map[string]any{"ready": true, "issues": []any{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer cpa.Close()

	t.Setenv("CPA_HELPER_DATA_DIR", t.TempDir())
	app, err := backendApp.New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	defer app.Close()

	handler := app.Routes()
	adminCookies := requestJSON(t, handler, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)
	requestJSON(t, handler, http.MethodPut, "/api/settings", map[string]any{
		"cliaproxy_url": cpa.URL, "management_key": "test-management-key",
	}, adminCookies, nil)

	var status map[string]any
	requestJSON(t, handler, http.MethodGet, "/api/settings/cpa-flow-control", nil, adminCookies, &status)
	if status["schema-version"] != float64(3) || status["supported"] != true {
		t.Fatalf("flow control status = %#v", status)
	}
	if _, ok := status["configured-policy"]; !ok {
		t.Fatalf("flow control status missing configured-policy: %#v", status)
	}

	previewPayload := map[string]any{
		"config":  map[string]any{"version": 3, "enabled": false, "rules": []any{}},
		"targets": []map[string]any{{"stage": "attempt", "model": "gpt-6"}},
	}
	var preview map[string]any
	requestJSON(t, handler, http.MethodPost, "/api/settings/cpa-flow-control/preview", previewPayload, adminCookies, &preview)
	if preview["schema-version"] != float64(3) {
		t.Fatalf("preview response = %#v", preview)
	}
	if _, ok := previewBody["targets"]; !ok {
		t.Fatalf("preview body was not forwarded: %#v", previewBody)
	}
	var migration map[string]any
	requestJSON(t, handler, http.MethodPost, "/api/settings/cpa-flow-control/migration-preview", map[string]any{"version": 2}, adminCookies, &migration)
	if migration["ready"] != true {
		t.Fatalf("migration preview response = %#v", migration)
	}
}

func TestCPAFlowControlAdminOnlyAndUnsupportedCore(t *testing.T) {
	cpa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer cpa.Close()
	t.Setenv("CPA_HELPER_DATA_DIR", t.TempDir())
	app, err := backendApp.New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	defer app.Close()
	handler := app.Routes()
	adminCookies := requestJSON(t, handler, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)
	requestJSON(t, handler, http.MethodPut, "/api/settings", map[string]any{
		"cliaproxy_url": cpa.URL, "management_key": "test-management-key",
	}, adminCookies, nil)
	requestJSON(t, handler, http.MethodPost, "/api/users", map[string]any{
		"username": "member", "password": "member-password", "nickname": "Member", "is_admin": false,
	}, adminCookies, nil)
	memberCookies := requestJSON(t, handler, http.MethodPost, "/api/auth/login", map[string]any{
		"username": "member", "password": "member-password",
	}, nil, nil)

	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/settings/cpa-flow-control", nil, memberCookies, http.StatusForbidden)

	var unsupported map[string]any
	requestJSON(t, handler, http.MethodGet, "/api/settings/cpa-flow-control", nil, adminCookies, &unsupported)
	if unsupported["supported"] != false {
		t.Fatalf("unsupported flow control response = %#v", unsupported)
	}
	requestJSONExpectStatus(t, handler, http.MethodPost, "/api/settings/cpa-flow-control/preview", map[string]any{"targets": []any{}}, adminCookies, http.StatusNotFound)
}

func TestCPAFlowControlPreviewSurfacesCoreValidationError(t *testing.T) {
	cpa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"flow-control: rule 1 needs a unique id"}`)
	}))
	defer cpa.Close()
	t.Setenv("CPA_HELPER_DATA_DIR", t.TempDir())
	app, err := backendApp.New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	defer app.Close()
	handler := app.Routes()
	adminCookies := requestJSON(t, handler, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)
	requestJSON(t, handler, http.MethodPut, "/api/settings", map[string]any{
		"cliaproxy_url": cpa.URL, "management_key": "test-management-key",
	}, adminCookies, nil)

	request := httptest.NewRequest(http.MethodPost, "/api/settings/cpa-flow-control/preview", strings.NewReader(`{"config":{"enabled":true},"targets":[{"stage":"attempt"}]}`))
	request.Header.Set("Content-Type", "application/json")
	for _, cookie := range adminCookies {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("preview status = %d, want %d: %s", recorder.Code, http.StatusUnprocessableEntity, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "rule 1 needs a unique id") {
		t.Fatalf("validation response = %s", recorder.Body.String())
	}
}

func TestCPAFlowControlPolicyReadAndIsolatedUpdate(t *testing.T) {
	revision := `"` + strings.Repeat("a", 64) + `"`
	rawPolicy := map[string]any{
		"version":     3,
		"enabled":     false,
		"custom-note": "keep-me",
		"rules":       []any{},
	}
	policyExists := true
	staleRevision := false
	var receivedIfMatch string
	var receivedPolicy map[string]any
	cpa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-management-key" {
			http.Error(w, "missing authorization", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v0/management/flow-control":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"schema-version":     3,
				"supported":          true,
				"configured-enabled": false,
				"configured-policy": map[string]any{
					"version": 3,
					"enabled": false,
					"note":    "typed-status-drops-custom-note",
					"rules":   []any{},
				},
				"policy": map[string]any{"version": 3, "enabled": false, "rules": []any{}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v8/management/config/flow-control":
			if !policyExists {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("ETag", revision)
			_ = json.NewEncoder(w).Encode(rawPolicy)
		case r.Method == http.MethodGet && r.URL.Path == "/v8/management/config.yaml":
			w.Header().Set("ETag", revision)
			_, _ = io.WriteString(w, "server:\n  port: 18316\n")
		case r.Method == http.MethodPut && r.URL.Path == "/v8/management/config/flow-control":
			receivedIfMatch = r.Header.Get("If-Match")
			if staleRevision {
				http.Error(w, `{"error":"stale_revision"}`, http.StatusPreconditionFailed)
				return
			}
			if err := json.NewDecoder(r.Body).Decode(&receivedPolicy); err != nil {
				http.Error(w, `{"error":"invalid_body"}`, http.StatusBadRequest)
				return
			}
			_, _ = io.WriteString(w, `{}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer cpa.Close()

	t.Setenv("CPA_HELPER_DATA_DIR", t.TempDir())
	app, err := backendApp.New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	defer app.Close()
	handler := app.Routes()
	adminCookies := requestJSON(t, handler, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)
	requestJSON(t, handler, http.MethodPut, "/api/settings", map[string]any{
		"cliaproxy_url": cpa.URL, "management_key": "test-management-key",
	}, adminCookies, nil)

	var tag struct {
		Item userTagPermissionView `json:"item"`
	}
	requestJSON(t, handler, http.MethodPost, "/api/access/user-tags", map[string]any{
		"name": "流控管理员", "description": "", "user_ids": []int{},
	}, adminCookies, &tag)
	requestJSON(t, handler, http.MethodPost, "/api/access/policies", map[string]any{
		"name": "流控管理员权限", "description": "", "effect": "allow", "enabled": true,
		"user_tag_ids": []int{int(tag.Item.ID)}, "resource_tag_ids": []int{}, "permissions": []string{"cpa.flow_control.manage"},
	}, adminCookies, nil)
	requestJSON(t, handler, http.MethodPost, "/api/users", map[string]any{
		"username": "flow-operator", "password": "flow-operator-password", "nickname": "Flow Operator", "tag_ids": []int{int(tag.Item.ID)},
	}, adminCookies, nil)
	operatorCookies := requestJSON(t, handler, http.MethodPost, "/api/auth/login", map[string]any{
		"username": "flow-operator", "password": "flow-operator-password",
	}, nil, nil)

	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/settings", nil, operatorCookies, http.StatusForbidden)
	requestJSONExpectStatus(t, handler, http.MethodGet, "/api/settings/cpa-config", nil, operatorCookies, http.StatusForbidden)

	var status struct {
		Supported        bool           `json:"supported"`
		WriteSupported   bool           `json:"write-supported"`
		PolicyRevision   string         `json:"policy_revision"`
		ConfiguredPolicy map[string]any `json:"configured-policy"`
	}
	requestJSON(t, handler, http.MethodGet, "/api/settings/cpa-flow-control", nil, operatorCookies, &status)
	if !status.Supported || !status.WriteSupported || status.PolicyRevision != revision || status.ConfiguredPolicy["custom-note"] != "keep-me" {
		t.Fatalf("flow control draft status = %+v", status)
	}

	savedPolicy := map[string]any{
		"version": 3, "enabled": true, "custom-note": "keep-me",
		"rules": []map[string]any{{"id": "caller-limit", "stage": "attempt", "scope": "global", "max-concurrent": 2}},
	}
	requestJSON(t, handler, http.MethodPut, "/api/settings/cpa-flow-control", map[string]any{
		"policy": savedPolicy, "revision": revision,
	}, operatorCookies, nil)
	if receivedIfMatch != revision || receivedPolicy["enabled"] != true || receivedPolicy["custom-note"] != "keep-me" {
		t.Fatalf("isolated flow control update = If-Match %q policy %#v", receivedIfMatch, receivedPolicy)
	}

	policyExists = false
	requestJSON(t, handler, http.MethodGet, "/api/settings/cpa-flow-control", nil, operatorCookies, &status)
	if !status.WriteSupported || status.PolicyRevision != revision || status.ConfiguredPolicy["custom-note"] != "keep-me" {
		t.Fatalf("flow control fallback draft status = %+v", status)
	}

	staleRevision = true
	requestJSONExpectStatus(t, handler, http.MethodPut, "/api/settings/cpa-flow-control", map[string]any{
		"policy": savedPolicy, "revision": revision,
	}, operatorCookies, http.StatusConflict)
	requestJSONExpectStatus(t, handler, http.MethodPut, "/api/settings/cpa-flow-control", map[string]any{
		"policy": savedPolicy,
	}, operatorCookies, http.StatusConflict)
}
