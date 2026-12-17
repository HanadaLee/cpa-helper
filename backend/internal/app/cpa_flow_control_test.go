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
