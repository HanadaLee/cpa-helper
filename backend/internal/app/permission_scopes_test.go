package app_test

import (
	"fmt"
	"net/http"
	"testing"

	backendApp "cpa-helper/backend/internal/app"
)

func TestGranularPermissionsAcrossPlatformCapabilities(t *testing.T) {
	t.Setenv("CPA_HELPER_DATA_DIR", t.TempDir())
	app, err := backendApp.New()
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	handler := app.Routes()
	adminCookies := requestJSON(t, handler, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)

	createUserWithPermissions := func(username string, permissions []string) []*http.Cookie {
		t.Helper()
		var tag struct {
			Item userTagPermissionView `json:"item"`
		}
		requestJSON(t, handler, http.MethodPost, "/api/access/user-tags", map[string]any{
			"name": username + "-tag", "description": "", "user_ids": []int{},
		}, adminCookies, &tag)
		if len(permissions) > 0 {
			requestJSON(t, handler, http.MethodPost, "/api/access/policies", map[string]any{
				"name": username + "-policy", "description": "", "effect": "allow", "enabled": true,
				"user_tag_ids": []int{int(tag.Item.ID)}, "resource_tag_ids": []int{}, "permissions": permissions,
			}, adminCookies, nil)
		}
		requestJSON(t, handler, http.MethodPost, "/api/users", map[string]any{
			"username": username, "password": username + "-password", "nickname": username,
			"tag_ids": []int{int(tag.Item.ID)},
		}, adminCookies, nil)
		return requestJSON(t, handler, http.MethodPost, "/api/auth/login", map[string]any{
			"username": username, "password": username + "-password",
		}, nil, nil)
	}

	expect := func(cookies []*http.Cookie, method, path string, body any, status int) {
		t.Helper()
		requestJSONExpectStatus(t, handler, method, path, body, cookies, status)
	}

	modelView := createUserWithPermissions("model-view", []string{"models.view"})
	expect(modelView, http.MethodGet, "/api/model-prices", nil, http.StatusOK)
	expect(modelView, http.MethodDelete, "/api/model-prices/999999", nil, http.StatusForbidden)
	expect(modelView, http.MethodGet, "/api/model-prices/sync/models-dev", nil, http.StatusForbidden)
	expect(modelView, http.MethodGet, "/api/model-prices/999999/quota-multiplier", nil, http.StatusForbidden)

	modelManager := createUserWithPermissions("model-manager", []string{"models.manage"})
	expect(modelManager, http.MethodGet, "/api/model-prices", nil, http.StatusOK)
	expect(modelManager, http.MethodDelete, "/api/model-prices/999999", nil, http.StatusNotFound)
	expect(modelManager, http.MethodGet, "/api/model-prices/sync/models-dev", nil, http.StatusForbidden)
	expect(modelManager, http.MethodGet, "/api/model-prices/999999/quota-multiplier", nil, http.StatusForbidden)

	modelSync := createUserWithPermissions("model-sync", []string{"models.sync.manage"})
	expect(modelSync, http.MethodGet, "/api/model-prices", nil, http.StatusOK)
	expect(modelSync, http.MethodDelete, "/api/model-prices/999999", nil, http.StatusForbidden)
	expect(modelSync, http.MethodGet, "/api/model-prices/sync/models-dev", nil, http.StatusMethodNotAllowed)
	expect(modelSync, http.MethodDelete, "/api/model-prices/sync-proxy", nil, http.StatusMethodNotAllowed)
	expect(modelSync, http.MethodDelete, "/api/model-prices/holiday-calendar/settings", nil, http.StatusMethodNotAllowed)
	expect(modelSync, http.MethodGet, "/api/model-prices/999999/quota-multiplier", nil, http.StatusForbidden)

	modelReprice := createUserWithPermissions("model-reprice", []string{"models.repricing.manage"})
	expect(modelReprice, http.MethodGet, "/api/model-prices", nil, http.StatusOK)
	expect(modelReprice, http.MethodGet, "/api/model-prices/999999/quota-multiplier", nil, http.StatusNotFound)
	expect(modelReprice, http.MethodDelete, "/api/model-prices/999999", nil, http.StatusForbidden)

	billingReprice := createUserWithPermissions("billing-reprice", []string{"insights.billing.reprice"})
	expect(billingReprice, http.MethodGet, "/api/usage/billing?scope=admin", nil, http.StatusOK)
	expect(billingReprice, http.MethodGet, "/api/usage/billing/reprice?scope=admin&start=2026-12-16T00:00:00%2B08:00&end=2026-12-17T00:00:00%2B08:00", nil, http.StatusOK)
	expect(billingReprice, http.MethodDelete, "/api/model-prices/999999", nil, http.StatusForbidden)

	upstreamView := createUserWithPermissions("upstream-view", []string{"upstreams.view"})
	expect(upstreamView, http.MethodGet, "/api/access/resources", nil, http.StatusOK)
	expect(upstreamView, http.MethodPut, "/api/upstreams/codex-api-key", map[string]any{}, http.StatusForbidden)
	expect(upstreamView, http.MethodPatch, "/api/upstreams/codex-api-key", map[string]any{}, http.StatusForbidden)
	expect(upstreamView, http.MethodPost, "/api/upstreams/models", map[string]any{}, http.StatusForbidden)

	upstreamManager := createUserWithPermissions("upstream-manager", []string{"upstreams.manage"})
	expect(upstreamManager, http.MethodGet, "/api/access/resource-tags", nil, http.StatusOK)
	expect(upstreamManager, http.MethodPut, "/api/upstreams/codex-api-key", map[string]any{}, http.StatusUnprocessableEntity)
	expect(upstreamManager, http.MethodPatch, "/api/upstreams/codex-api-key", map[string]any{}, http.StatusUnprocessableEntity)
	expect(upstreamManager, http.MethodPost, "/api/upstreams/models", map[string]any{}, http.StatusUnprocessableEntity)

	settingsManager := createUserWithPermissions("settings-manager", []string{"settings.manage"})
	expect(settingsManager, http.MethodGet, "/api/settings", nil, http.StatusOK)
	expect(settingsManager, http.MethodGet, "/api/cpamc/config", nil, http.StatusOK)
	expect(settingsManager, http.MethodGet, "/api/settings/tutorials", nil, http.StatusForbidden)
	expect(settingsManager, http.MethodDelete, "/api/settings/cpa-config", nil, http.StatusForbidden)
	expect(settingsManager, http.MethodDelete, "/api/settings/cpa-flow-control", nil, http.StatusForbidden)

	cpaConfigManager := createUserWithPermissions("cpa-config-manager", []string{"cpa.config.manage"})
	expect(cpaConfigManager, http.MethodDelete, "/api/settings/cpa-config", nil, http.StatusMethodNotAllowed)
	expect(cpaConfigManager, http.MethodGet, "/api/settings", nil, http.StatusForbidden)
	expect(cpaConfigManager, http.MethodGet, "/api/cpamc/config", nil, http.StatusForbidden)
	expect(cpaConfigManager, http.MethodDelete, "/api/settings/cpa-flow-control", nil, http.StatusForbidden)

	flowControlManager := createUserWithPermissions("flow-control-manager", []string{"cpa.flow_control.manage"})
	expect(flowControlManager, http.MethodDelete, "/api/settings/cpa-flow-control", nil, http.StatusMethodNotAllowed)
	expect(flowControlManager, http.MethodGet, "/api/settings", nil, http.StatusForbidden)
	expect(flowControlManager, http.MethodDelete, "/api/settings/cpa-config", nil, http.StatusForbidden)

	tutorialManager := createUserWithPermissions("tutorial-manager", []string{"tutorials.manage"})
	expect(tutorialManager, http.MethodGet, "/api/settings/tutorials", nil, http.StatusOK)
	expect(tutorialManager, http.MethodGet, "/api/settings", nil, http.StatusForbidden)

	credentialView := createUserWithPermissions("credential-view", []string{"credentials.view"})
	expect(credentialView, http.MethodGet, "/api/codex-keeper/settings", nil, http.StatusOK)
	expect(credentialView, http.MethodPost, "/api/codex-keeper/logs/clear", nil, http.StatusForbidden)
	expect(credentialView, http.MethodPost, "/api/codex-keeper/accounts/example/disable", nil, http.StatusForbidden)

	credentialManager := createUserWithPermissions("credential-manager", []string{"credentials.manage"})
	expect(credentialManager, http.MethodGet, "/api/codex-keeper/settings", nil, http.StatusOK)
	expect(credentialManager, http.MethodPost, "/api/codex-keeper/logs/clear", nil, http.StatusForbidden)

	credentialInspector := createUserWithPermissions("credential-inspector", []string{"credentials.inspection.manage"})
	expect(credentialInspector, http.MethodGet, "/api/codex-keeper/settings", nil, http.StatusOK)
	expect(credentialInspector, http.MethodPost, "/api/codex-keeper/logs/clear", nil, http.StatusOK)

	proxyView := createUserWithPermissions("proxy-view", []string{"proxies.view"})
	expect(proxyView, http.MethodGet, "/api/proxies", nil, http.StatusOK)
	expect(proxyView, http.MethodPost, "/api/proxies", map[string]any{"name": "blocked", "url": "http://127.0.0.1:18080"}, http.StatusForbidden)
	expect(proxyView, http.MethodPut, "/api/proxies/999999", map[string]any{"name": "blocked", "url": "http://127.0.0.1:18080"}, http.StatusForbidden)

	proxyUser := createUserWithPermissions("proxy-user", []string{"proxies.use"})
	expect(proxyUser, http.MethodGet, "/api/proxies", nil, http.StatusOK)
	expect(proxyUser, http.MethodPost, "/api/proxies", map[string]any{"name": "form-created", "url": "http://127.0.0.1:18080"}, http.StatusNoContent)
	expect(proxyUser, http.MethodPut, "/api/proxies/999999", map[string]any{"name": "blocked", "url": "http://127.0.0.1:18080"}, http.StatusForbidden)

	proxyManager := createUserWithPermissions("proxy-manager", []string{"proxies.manage"})
	expect(proxyManager, http.MethodGet, "/api/proxies", nil, http.StatusOK)
	expect(proxyManager, http.MethodPost, "/api/proxies", map[string]any{"name": "managed", "url": "http://127.0.0.1:18081"}, http.StatusNoContent)
	expect(proxyManager, http.MethodPut, "/api/proxies/999999", map[string]any{"name": "managed", "url": "http://127.0.0.1:18081"}, http.StatusNotFound)

	ordinary := createUserWithPermissions("ordinary", []string{})
	for _, path := range []string{"/api/settings", "/api/cpamc/config", "/api/model-prices", "/api/upstreams", "/api/proxies", "/api/access/user-tags"} {
		t.Run(fmt.Sprintf("ordinary denied %s", path), func(t *testing.T) {
			requestJSONExpectStatus(t, handler, http.MethodGet, path, nil, ordinary, http.StatusForbidden)
		})
	}
}
