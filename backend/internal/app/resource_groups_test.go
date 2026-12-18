package app_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	backendApp "cpa-helper/backend/internal/app"
)

type rgFakeCore struct {
	mu               sync.Mutex
	revision         int
	groups           map[string][]map[string]any
	rules            map[string]any
	rulesPresent     bool
	files            []map[string]any
	apiKeys          []string
	conflictHook     func(*rgFakeCore)
	allowlistPuts    int
	apiKeyConfigPuts int
	enforceRules     bool
	failConfigPut    bool
	failAllowlistPut bool
}

func newRGFakeCore() *rgFakeCore {
	return &rgFakeCore{
		groups: map[string][]map[string]any{
			"codex": {
				{
					"name":     "team",
					"base-url": "https://upstream.example/v1",
					"keys": []any{
						map[string]any{"api-key": "upstream-secret-one"},
						map[string]any{"api-key": "upstream-secret-two"},
					},
				},
			},
		},
		files: []map[string]any{
			{"name": "fixture.json", "provider": "codex", "email": "fixture@example.invalid", "label": "Fixture"},
			{"name": "other.json", "provider": "codex", "email": "other@example.invalid", "label": "Other"},
		},
	}
}

func (f *rgFakeCore) etagLocked() string {
	return fmt.Sprintf(`"%064x"`, f.revision+1)
}

func (f *rgFakeCore) bumpLocked() {
	f.revision++
}

func (f *rgFakeCore) validateResourceRulesLocked(groups map[string][]map[string]any, rules map[string]any) error {
	if !f.enforceRules || len(rules) == 0 {
		return nil
	}
	credentialIDs := map[string]bool{}
	for _, entries := range groups {
		for _, group := range entries {
			keys := rgStringAnyMaps(group["keys"])
			for _, key := range keys {
				if id := strings.ToLower(strings.TrimSpace(fmt.Sprint(key["credential-id"]))); id != "" && id != "<nil>" {
					credentialIDs[id] = true
				}
			}
		}
	}
	upstreamRules, _ := rules["upstream-api-keys"].(map[string]any)
	for id := range upstreamRules {
		if !credentialIDs[strings.ToLower(id)] {
			return fmt.Errorf("upstream-api-keys references unknown credential-id %s", id)
		}
	}
	if _, ok := rules["auth-files"]; ok {
		existing := map[string]bool{}
		for _, file := range f.files {
			existing[strings.ToLower(fmt.Sprint(file["name"]))] = true
		}
		for name := range rules["auth-files"].(map[string]any) {
			if !existing[strings.ToLower(name)] {
				return fmt.Errorf("auth-files references unknown file %s", name)
			}
		}
	}
	return nil
}

func rgStringAnyMaps(value any) []map[string]any {
	switch typed := value.(type) {
	case []map[string]any:
		return typed
	case []any:
		result := make([]map[string]any, 0, len(typed))
		for _, item := range typed {
			if mapped, ok := item.(map[string]any); ok {
				result = append(result, mapped)
			}
		}
		return result
	default:
		return nil
	}
}

func rgStringSlice(value any) []string {
	switch typed := value.(type) {
	case []string:
		return append([]string(nil), typed...)
	case []any:
		result := make([]string, 0, len(typed))
		for _, item := range typed {
			if text, ok := item.(string); ok {
				result = append(result, text)
			}
		}
		return result
	case nil:
		return []string{}
	default:
		return []string{}
	}
}

func (f *rgFakeCore) refs(section, resource string) ([]string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rules, ok := f.rules[section].(map[string]any)
	if !ok {
		return nil, false
	}
	value, exists := rules[resource]
	if !exists {
		return nil, false
	}
	refs := rgStringSlice(value)
	sort.Strings(refs)
	return refs, true
}

func (f *rgFakeCore) credentialIDs(section string, groupIndex, keyIndex int) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	groups := f.groups[section]
	if groupIndex >= len(groups) {
		return ""
	}
	keys, _ := groups[groupIndex]["keys"].([]any)
	if keyIndex >= len(keys) {
		return ""
	}
	key, _ := keys[keyIndex].(map[string]any)
	return strings.ToLower(strings.TrimSpace(fmt.Sprint(key["credential-id"])))
}

func (f *rgFakeCore) seedManualRules(manualFixture, manualOnly, manualUpstream, manualModel string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rules = map[string]any{
		"auth-files": map[string]any{
			"fixture.json": []any{manualFixture},
			"manual.json":  []any{manualOnly},
		},
		"upstream-api-keys": map[string]any{
			"manual-upstream": []any{manualUpstream},
		},
		"models": map[string]any{
			"private-model": []any{manualModel},
		},
	}
	f.rulesPresent = true
}

func (f *rgFakeCore) addManualRefOnNextAllowlistPut(resource, ref string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.conflictHook = func(core *rgFakeCore) {
		auth := core.rules["auth-files"].(map[string]any)
		refs := rgStringSlice(auth[resource])
		refs = append(refs, ref)
		auth[resource] = refs
	}
}

func (f *rgFakeCore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer test-management-key" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.URL.Path == "/v8/management/config/api-keys" || strings.HasPrefix(r.URL.Path, "/v8/management/config/api-keys/"):
		family := strings.Trim(strings.TrimPrefix(r.URL.Path, "/v8/management/config/api-keys"), "/")
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("ETag", f.etagLocked())
			if family == "" {
				_ = json.NewEncoder(w).Encode(f.groups)
			} else {
				_ = json.NewEncoder(w).Encode(f.groups[family])
			}
		case http.MethodPut:
			if r.Header.Get("If-Match") != f.etagLocked() {
				w.WriteHeader(http.StatusPreconditionFailed)
				_, _ = w.Write([]byte(`{"error":"config_revision_conflict"}`))
				return
			}
			if f.failConfigPut {
				http.Error(w, "injected config validation failure", http.StatusBadRequest)
				return
			}
			var groups map[string][]map[string]any
			if family == "" {
				if err := json.NewDecoder(r.Body).Decode(&groups); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
			} else {
				var entries []map[string]any
				if err := json.NewDecoder(r.Body).Decode(&entries); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				groups = make(map[string][]map[string]any, len(f.groups)+1)
				for key, value := range f.groups {
					groups[key] = value
				}
				groups[family] = entries
			}
			if err := f.validateResourceRulesLocked(groups, f.rules); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			f.apiKeyConfigPuts++
			f.bumpLocked()
			f.groups = groups
			if family == "" {
				_, _ = w.Write([]byte(`{"status":"ok"}`))
			} else {
				w.Header().Set("ETag", f.etagLocked())
				_ = json.NewEncoder(w).Encode(groups[family])
			}
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	case r.URL.Path == "/v8/management/config/access/resource-allowlists":
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("ETag", f.etagLocked())
			if !f.rulesPresent {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"error":"not_found"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(f.rules)
		case http.MethodPut:
			if f.failAllowlistPut {
				http.Error(w, "injected authorization sync failure", http.StatusInternalServerError)
				return
			}
			if r.Header.Get("If-Match") != f.etagLocked() {
				w.WriteHeader(http.StatusPreconditionFailed)
				_, _ = w.Write([]byte(`{"error":"config_revision_conflict"}`))
				return
			}
			var rules map[string]any
			if err := json.NewDecoder(r.Body).Decode(&rules); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			f.allowlistPuts++
			if f.conflictHook != nil {
				hook := f.conflictHook
				f.conflictHook = nil
				hook(f)
				f.bumpLocked()
				w.WriteHeader(http.StatusPreconditionFailed)
				_, _ = w.Write([]byte(`{"error":"config_revision_conflict"}`))
				return
			}
			f.rules = rules
			f.rulesPresent = true
			f.bumpLocked()
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	case r.URL.Path == "/v8/management/credentials":
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"files": f.files})
	case r.URL.Path == "/v0/management/api-keys":
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(f.apiKeys)
		case http.MethodPatch:
			var payload struct {
				New string `json:"new"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			found := false
			for _, key := range f.apiKeys {
				if key == payload.New {
					found = true
					break
				}
			}
			if !found {
				f.apiKeys = append(f.apiKeys, payload.New)
			}
			_ = json.NewEncoder(w).Encode(f.apiKeys)
		case http.MethodPut:
			var keys []string
			if err := json.NewDecoder(r.Body).Decode(&keys); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			f.apiKeys = keys
			_ = json.NewEncoder(w).Encode(f.apiKeys)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	case r.URL.Path == "/v8/management/oauth/auth-url":
		_ = json.NewEncoder(w).Encode(map[string]any{"url": "https://auth.example.invalid/authorize", "state": "synthetic-state"})
	case r.URL.Path == "/v8/management/oauth/status":
		found := false
		for _, file := range f.files {
			if fmt.Sprint(file["name"]) == "oauth-new.json" {
				found = true
				break
			}
		}
		if !found {
			f.files = append(f.files, map[string]any{"name": "oauth-new.json", "provider": "codex", "email": "oauth@example.invalid"})
			f.bumpLocked()
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "auth_id": "oauth-new.json"})
	case r.URL.Path == "/v8/management/oauth/session":
		w.WriteHeader(http.StatusNoContent)
	case r.URL.Path == "/v0/management/auth-files":
		if r.Method == http.MethodDelete {
			name := r.URL.Query().Get("name")
			if err := f.validateResourceRulesLocked(f.groups, f.rules); err != nil {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			filtered := f.files[:0]
			for _, file := range f.files {
				if !strings.EqualFold(fmt.Sprint(file["name"]), name) {
					filtered = append(filtered, file)
				}
			}
			f.files = filtered
			f.bumpLocked()
			_, _ = w.Write([]byte(`{"status":"ok"}`))
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		for _, headers := range r.MultipartForm.File["file"] {
			name := headers.Filename
			exists := false
			for _, file := range f.files {
				if fmt.Sprint(file["name"]) == name {
					exists = true
					break
				}
			}
			if !exists {
				f.files = append(f.files, map[string]any{"name": name, "provider": "codex", "email": "uploaded@example.invalid"})
				f.bumpLocked()
			}
		}
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	default:
		http.NotFound(w, r)
	}
}

func rgCallerScope(apiKey string) string {
	sum := sha256.Sum256([]byte("cli-proxy-api:caller-scope:v1\x00" + strings.TrimSpace(apiKey)))
	return hex.EncodeToString(sum[:])
}

func rgSorted(values ...string) []string {
	result := append([]string(nil), values...)
	sort.Strings(result)
	return result
}

func rgRequireRefs(t *testing.T, core *rgFakeCore, section, resource string, want ...string) {
	t.Helper()
	got, exists := core.refs(section, resource)
	want = rgSorted(want...)
	if !exists || strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("%s/%s refs = %v (exists=%v), want %v", section, resource, got, exists, want)
	}
}

func rgRequireAbsent(t *testing.T, core *rgFakeCore, section, resource string) {
	t.Helper()
	if _, exists := core.refs(section, resource); exists {
		t.Fatalf("%s/%s must not be present", section, resource)
	}
}

type rgUpstreamInventory struct {
	Key          string `json:"key"`
	CredentialID string `json:"credential_id"`
	Fingerprint  string `json:"fingerprint"`
	Section      string `json:"section"`
	GroupIndex   int    `json:"group_index"`
	KeyIndex     int    `json:"key_index"`
	KeyHint      string `json:"key_hint"`
	Assignable   bool   `json:"assignable"`
}

type rgSyncResponse struct {
	LastSuccessAt *string `json:"last_success_at"`
	LastError     string  `json:"last_error"`
	UpdatedAt     *string `json:"updated_at"`
}
type accessResourceTagResponse struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Upstreams []struct {
		CredentialID string `json:"credential_id"`
		Fingerprint  string `json:"fingerprint"`
		Key          string `json:"key"`
	} `json:"upstreams"`
	AuthFiles []string `json:"auth_files"`
}

func rgCreateUser(t *testing.T, h http.Handler, adminCookies []*http.Cookie, username string) (backendApp.UserSummaryResponse, []*http.Cookie) {
	t.Helper()
	var user backendApp.UserSummaryResponse
	requestJSON(t, h, http.MethodPost, "/api/users", map[string]any{
		"username": username, "password": "test-password", "nickname": username, "is_admin": false,
	}, adminCookies, &user)
	requestJSON(t, h, http.MethodPut, fmt.Sprintf("/api/users/%d/quota", user.ID), map[string]any{
		"daily_quota_usd": 1000, "weekly_quota_usd": 1000,
	}, adminCookies, nil)
	return user, rgLogin(t, h, username, "test-password")
}

func rgLogin(t *testing.T, h http.Handler, username, password string) []*http.Cookie {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": username, "password": password})
	request := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("login %s = %d: %s", username, recorder.Code, recorder.Body.String())
	}
	return recorder.Result().Cookies()
}

func rgCreateKey(t *testing.T, h http.Handler, cookies []*http.Cookie, description string) apiKeyCreateResponse {
	t.Helper()
	var key apiKeyCreateResponse
	requestJSON(t, h, http.MethodPost, "/api/api-keys", map[string]any{"description": description}, cookies, &key)
	return key
}

func accessTagID(t *testing.T, response map[string]any) int {
	t.Helper()
	item, ok := response["item"].(map[string]any)
	if !ok {
		t.Fatalf("missing item: %#v", response)
	}
	id, ok := item["id"].(float64)
	if !ok {
		t.Fatalf("missing id: %#v", item)
	}
	return int(id)
}

func TestAccessTagsAllowDenyAndIntersectionRules(t *testing.T) {
	core := newRGFakeCore()
	core.enforceRules = true
	h, adminCookies := cpaManagementTestClient(t, core)
	alice, _ := rgCreateUser(t, h, adminCookies, "alice")
	bob, _ := rgCreateUser(t, h, adminCookies, "bob")
	aliceKey := rgCreateKey(t, h, rgLogin(t, h, "alice", "test-password"), "alice-1")
	bobKey := rgCreateKey(t, h, rgLogin(t, h, "bob", "test-password"), "bob-1")
	aliceScope, bobScope := rgCallerScope(aliceKey.APIKey), rgCallerScope(bobKey.APIKey)

	var resources struct {
		Upstreams []rgUpstreamInventory `json:"upstreams"`
	}
	requestJSON(t, h, http.MethodGet, "/api/access/resources", nil, adminCookies, &resources)
	if len(resources.Upstreams) < 2 {
		t.Fatalf("upstream inventory = %+v", resources.Upstreams)
	}
	requestJSON(t, h, http.MethodPut, "/api/access/users/"+fmt.Sprint(alice.ID), map[string]any{"tag_ids": []int{}}, adminCookies, nil)

	var aliceTag, bobTag, resourceTag map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/user-tags", map[string]any{"name": "VIP", "user_ids": []int{alice.ID}}, adminCookies, &aliceTag)
	requestJSON(t, h, http.MethodPost, "/api/access/user-tags", map[string]any{"name": "Blocked", "user_ids": []int{bob.ID}}, adminCookies, &bobTag)
	requestJSON(t, h, http.MethodPost, "/api/access/resource-tags", map[string]any{"name": "Paid", "upstreams": []string{resources.Upstreams[0].Key}}, adminCookies, &resourceTag)
	aliceTagID, bobTagID, resourceTagID := accessTagID(t, aliceTag), accessTagID(t, bobTag), accessTagID(t, resourceTag)
	requestJSON(t, h, http.MethodGet, "/api/access/resources", nil, adminCookies, &resources)
	credentialID := strings.ToLower(resources.Upstreams[0].CredentialID)
	if credentialID == "" {
		t.Fatal("assigned upstream must receive a stable credential-id")
	}

	// A tagged resource with no allow policy is deny-all, never shared.
	rgRequireRefs(t, core, "upstream-api-keys", credentialID)

	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{
		"name": "Permission only", "effect": "allow", "user_tag_ids": []int{aliceTagID}, "resource_tag_ids": []int{}, "permissions": []string{"insights.usage.read"},
	}, adminCookies, nil)
	rgRequireRefs(t, core, "upstream-api-keys", credentialID)

	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{"name": "Allow VIP", "effect": "allow", "user_tag_ids": []int{aliceTagID}, "resource_tag_ids": []int{resourceTagID}}, adminCookies, nil)
	rgRequireRefs(t, core, "upstream-api-keys", credentialID, aliceScope)

	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{"name": "Deny Blocked", "effect": "deny", "user_tag_ids": []int{bobTagID}, "resource_tag_ids": []int{resourceTagID}}, adminCookies, nil)
	rgRequireRefs(t, core, "upstream-api-keys", credentialID, aliceScope)

	// Adding an unrelated resource tag does not bypass a deny on an existing tag.
	var quarantine map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/resource-tags", map[string]any{"name": "Quarantine", "upstreams": []string{resources.Upstreams[0].Key}}, adminCookies, &quarantine)
	quarantineID := accessTagID(t, quarantine)
	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{"name": "Deny VIP quarantine", "effect": "deny", "user_tag_ids": []int{aliceTagID}, "resource_tag_ids": []int{quarantineID}}, adminCookies, nil)
	rgRequireRefs(t, core, "upstream-api-keys", credentialID)
	rgRequireAbsent(t, core, "upstream-api-keys", "unrelated-upstream")
	_ = bobScope
}

func TestAccessDeleteReferencedTags(t *testing.T) {
	core := newRGFakeCore()
	h, cookies := cpaManagementTestClient(t, core)
	scope := rgCallerScope(rgCreateKey(t, h, cookies, "admin").APIKey)
	create := func(kind string, payload map[string]any) int {
		t.Helper()
		var response map[string]any
		requestJSON(t, h, http.MethodPost, "/api/access/"+kind, payload, cookies, &response)
		return accessTagID(t, response)
	}
	a := create("user-tags", map[string]any{"name": "A", "user_ids": []int{1}})
	b := create("user-tags", map[string]any{"name": "B", "user_ids": []int{1}})
	x := create("resource-tags", map[string]any{"name": "X", "auth_files": []string{"fixture.json"}})
	y := create("resource-tags", map[string]any{"name": "Y", "auth_files": []string{"other.json"}})
	policy := func(name, effect string, enabled bool, users, resources []int) int {
		return create("policies", map[string]any{"name": name, "effect": effect, "enabled": enabled, "user_tag_ids": users, "resource_tag_ids": resources, "permissions": []string{}})
	}
	keep := policy("Keep", "allow", true, []int{a, b}, []int{x, y})
	policy("Deny A", "deny", true, []int{a}, []int{y})
	policy("Disabled X", "allow", false, []int{b}, []int{x})
	mixed := create("policies", map[string]any{
		"name": "Mixed", "effect": "allow", "enabled": true,
		"user_tag_ids": []int{b}, "resource_tag_ids": []int{x}, "permissions": []string{"insights.usage.read"},
	})
	rgRequireRefs(t, core, "auth-files", "other.json")
	requestJSON(t, h, http.MethodDelete, fmt.Sprintf("/api/access/user-tags/%d", a), nil, cookies, nil)
	rgRequireRefs(t, core, "auth-files", "other.json", scope)
	rgRequireRefs(t, core, "auth-files", "fixture.json", scope)
	requestJSON(t, h, http.MethodDelete, fmt.Sprintf("/api/access/resource-tags/%d", x), nil, cookies, nil)
	rgRequireRefs(t, core, "auth-files", "fixture.json")
	rgRequireRefs(t, core, "auth-files", "other.json", scope)
	var response struct {
		Items []struct {
			ID           int      `json:"id"`
			SystemKey    string   `json:"system_key"`
			UserTags     []int    `json:"user_tag_ids"`
			ResourceTags []int    `json:"resource_tag_ids"`
			Permissions  []string `json:"permissions"`
		} `json:"items"`
	}
	requestJSON(t, h, http.MethodGet, "/api/access/policies", nil, cookies, &response)
	regularPolicies := func() []struct {
		ID           int      `json:"id"`
		SystemKey    string   `json:"system_key"`
		UserTags     []int    `json:"user_tag_ids"`
		ResourceTags []int    `json:"resource_tag_ids"`
		Permissions  []string `json:"permissions"`
	} {
		result := []struct {
			ID           int      `json:"id"`
			SystemKey    string   `json:"system_key"`
			UserTags     []int    `json:"user_tag_ids"`
			ResourceTags []int    `json:"resource_tag_ids"`
			Permissions  []string `json:"permissions"`
		}{}
		for _, item := range response.Items {
			if item.SystemKey == "" {
				result = append(result, item)
			}
		}
		return result
	}
	regular := regularPolicies()
	if len(regular) != 2 {
		t.Fatalf("surviving policies = %+v", response.Items)
	}
	foundKeep, foundMixed := false, false
	for _, item := range regular {
		if item.ID == keep && slices.Equal(item.UserTags, []int{b}) && slices.Equal(item.ResourceTags, []int{y}) {
			foundKeep = true
		}
		if item.ID == mixed && slices.Equal(item.UserTags, []int{b}) && len(item.ResourceTags) == 0 && slices.Equal(item.Permissions, []string{"insights.usage.read"}) {
			foundMixed = true
		}
	}
	if !foundKeep || !foundMixed {
		t.Fatalf("resource tag deletion should preserve permission-only policies: %+v", response.Items)
	}
	requestJSON(t, h, http.MethodDelete, fmt.Sprintf("/api/access/user-tags/%d", b), nil, cookies, nil)
	rgRequireRefs(t, core, "auth-files", "other.json")
	requestJSON(t, h, http.MethodGet, "/api/access/policies", nil, cookies, &response)
	if len(regularPolicies()) != 0 {
		t.Fatalf("orphan policies = %+v", response.Items)
	}
	requestJSONExpectStatus(t, h, http.MethodDelete, fmt.Sprintf("/api/access/user-tags/%d", b), nil, cookies, http.StatusNotFound)

	// A temporary Core outage must not undo the local deletion or hide the sync failure.
	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{
		"name": "Reopen other", "effect": "allow", "user_tag_ids": []int{-1}, "resource_tag_ids": []int{y},
	}, cookies, nil)
	rgRequireRefs(t, core, "auth-files", "other.json", scope)
	core.mu.Lock()
	core.failAllowlistPut = true
	core.mu.Unlock()
	var deleted struct {
		Sync struct {
			LastError string `json:"last_error"`
		} `json:"sync"`
	}
	path := fmt.Sprintf("/api/access/resource-tags/%d", y)
	requestJSON(t, h, http.MethodDelete, path, nil, cookies, &deleted)
	if deleted.Sync.LastError == "" {
		t.Fatal("missing Core sync failure after deletion")
	}
	requestJSONExpectStatus(t, h, http.MethodDelete, path, nil, cookies, http.StatusNotFound)
	core.mu.Lock()
	core.failAllowlistPut = false
	core.mu.Unlock()
	requestJSON(t, h, http.MethodPost, "/api/access/sync", nil, cookies, nil)
	rgRequireRefs(t, core, "auth-files", "other.json")
}

func TestAccessUploadAndOAuthUseResourceTags(t *testing.T) {
	core := newRGFakeCore()
	h, adminCookies := cpaManagementTestClient(t, core)
	adminKey := rgCreateKey(t, h, adminCookies, "admin")
	adminScope := rgCallerScope(adminKey.APIKey)
	requestJSON(t, h, http.MethodPut, "/api/access/users/1", map[string]any{"tag_ids": []int{-3}}, adminCookies, nil)
	var userTag map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/user-tags", map[string]any{"name": "Admins", "user_ids": []int{1}}, adminCookies, &userTag)
	var resourceTag map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/resource-tags", map[string]any{"name": "Onboarding"}, adminCookies, &resourceTag)
	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{"name": "Admin access", "effect": "allow", "user_tag_ids": []int{accessTagID(t, userTag)}, "resource_tag_ids": []int{accessTagID(t, resourceTag)}}, adminCookies, nil)

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("tag_ids", fmt.Sprintf(`[%d]`, accessTagID(t, resourceTag)))
	part, _ := writer.CreateFormFile("file", "uploaded.json")
	_, _ = part.Write([]byte(`{"type":"codex","email":"uploaded@example.invalid"}`))
	_ = writer.Close()
	request := httptest.NewRequest(http.MethodPost, "/api/codex-keeper/auth-files", body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	for _, cookie := range adminCookies {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("upload status = %d: %s", recorder.Code, recorder.Body.String())
	}
	rgRequireRefs(t, core, "auth-files", "uploaded.json", adminScope)

	var oauthStart struct {
		URL   string `json:"url"`
		State string `json:"state"`
	}
	var temporary map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/resource-tags", map[string]any{"name": "Temporary"}, adminCookies, &temporary)
	requestJSON(t, h, http.MethodPost, "/api/codex-keeper/oauth/start", map[string]any{"provider": "codex", "tag_ids": []int{accessTagID(t, temporary), accessTagID(t, resourceTag)}}, adminCookies, &oauthStart)
	requestJSON(t, h, http.MethodDelete, fmt.Sprintf("/api/access/resource-tags/%d", accessTagID(t, temporary)), nil, adminCookies, nil)
	var oauthStatus struct {
		Status       string `json:"status"`
		AuthID       string `json:"auth_id"`
		TagSyncError string `json:"tag_sync_error"`
	}
	core.mu.Lock()
	core.failAllowlistPut = true
	core.mu.Unlock()
	requestJSON(t, h, http.MethodGet, "/api/codex-keeper/oauth/status?state="+oauthStart.State, nil, adminCookies, &oauthStatus)
	if oauthStatus.Status != "ok" || oauthStatus.TagSyncError == "" {
		t.Fatalf("oauth status should surface sync failure = %+v", oauthStatus)
	}
	rgRequireAbsent(t, core, "auth-files", "oauth-new.json")
	core.mu.Lock()
	core.failAllowlistPut = false
	core.mu.Unlock()
	oauthStatus = struct {
		Status       string `json:"status"`
		AuthID       string `json:"auth_id"`
		TagSyncError string `json:"tag_sync_error"`
	}{}
	requestJSON(t, h, http.MethodGet, "/api/codex-keeper/oauth/status?state="+oauthStart.State, nil, adminCookies, &oauthStatus)
	if oauthStatus.Status != "ok" || oauthStatus.TagSyncError != "" {
		t.Fatalf("oauth retry status = %+v", oauthStatus)
	}
	rgRequireRefs(t, core, "auth-files", "oauth-new.json", adminScope)
}

func TestAccessDenyOverridesManualAndDisableRevokes(t *testing.T) {
	core := newRGFakeCore()
	h, adminCookies := cpaManagementTestClient(t, core)
	alice, _ := rgCreateUser(t, h, adminCookies, "alice")
	aliceKey := rgCreateKey(t, h, rgLogin(t, h, "alice", "test-password"), "alice")
	aliceScope := rgCallerScope(aliceKey.APIKey)
	manualOnly := strings.Repeat("b", 64)
	core.seedManualRules(aliceScope, manualOnly, "", "")
	var userTag, resourceTag, policy map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/user-tags", map[string]any{"name": "VIP", "user_ids": []int{alice.ID}}, adminCookies, &userTag)
	requestJSON(t, h, http.MethodPost, "/api/access/resource-tags", map[string]any{"name": "Paid", "auth_files": []string{"fixture.json"}}, adminCookies, &resourceTag)
	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{"name": "Allow VIP", "effect": "allow", "user_tag_ids": []int{accessTagID(t, userTag)}, "resource_tag_ids": []int{accessTagID(t, resourceTag)}}, adminCookies, &policy)
	rgRequireRefs(t, core, "auth-files", "fixture.json", aliceScope)
	var deny map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{"name": "Deny VIP", "effect": "deny", "user_tag_ids": []int{accessTagID(t, userTag)}, "resource_tag_ids": []int{accessTagID(t, resourceTag)}}, adminCookies, &deny)
	if deny["item"].(map[string]any)["effect"] != "deny" {
		t.Fatalf("deny policy was not persisted: %#v", deny)
	}
	if fmt.Sprint(deny["item"].(map[string]any)["user_tag_ids"]) != fmt.Sprint([]any{float64(accessTagID(t, userTag))}) || fmt.Sprint(deny["item"].(map[string]any)["resource_tag_ids"]) != fmt.Sprint([]any{float64(accessTagID(t, resourceTag))}) {
		t.Fatalf("deny policy tag bindings were not persisted: %#v", deny)
	}
	rgRequireRefs(t, core, "auth-files", "fixture.json")
	denyID := int(deny["item"].(map[string]any)["id"].(float64))
	requestJSON(t, h, http.MethodDelete, fmt.Sprintf("/api/access/policies/%d", denyID), nil, adminCookies, nil)
	rgRequireRefs(t, core, "auth-files", "fixture.json", aliceScope)
	requestJSON(t, h, http.MethodPost, fmt.Sprintf("/api/users/%d/disable", alice.ID), nil, adminCookies, nil)
	core.mu.Lock()
	for _, apiKey := range core.apiKeys {
		if apiKey == aliceKey.APIKey {
			core.mu.Unlock()
			t.Fatal("disabled user's API key remained active in Core")
		}
	}
	core.mu.Unlock()
	requestJSON(t, h, http.MethodPost, fmt.Sprintf("/api/users/%d/enable", alice.ID), nil, adminCookies, nil)
	rgRequireRefs(t, core, "auth-files", "fixture.json", aliceScope)
	rgRequireRefs(t, core, "auth-files", "manual.json", manualOnly)
	rgRequireRefs(t, core, "auth-files", "other.json")
}

func TestAccessRejectsLegacyGroupPayloadsAndEmptyPolicies(t *testing.T) {
	core := newRGFakeCore()
	h, adminCookies := cpaManagementTestClient(t, core)
	requestJSONExpectStatus(t, h, http.MethodPut, "/api/access/users/1", map[string]any{"group_ids": []int{1}}, adminCookies, http.StatusUnprocessableEntity)
	requestJSONExpectStatus(t, h, http.MethodPut, "/api/access/users/1", map[string]any{}, adminCookies, http.StatusUnprocessableEntity)
	requestJSONExpectStatus(t, h, http.MethodPut, "/api/access/users/1", map[string]any{"tag_ids": []int{0}}, adminCookies, http.StatusUnprocessableEntity)
	requestJSONExpectStatus(t, h, http.MethodPut, "/api/access/users/1", map[string]any{"tag_ids": []int{-1}}, adminCookies, http.StatusUnprocessableEntity)
	requestJSONExpectStatus(t, h, http.MethodPost, "/api/access/policies", map[string]any{"name": "Empty", "effect": "allow"}, adminCookies, http.StatusUnprocessableEntity)
	requestJSONExpectStatus(t, h, http.MethodPost, "/api/codex-keeper/oauth/start", map[string]any{"provider": "codex", "group_ids": []int{1}}, adminCookies, http.StatusUnprocessableEntity)
	var userTag, resourceTag map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/user-tags", map[string]any{"name": "VIP", "user_ids": []int{1}}, adminCookies, &userTag)
	requestJSON(t, h, http.MethodPost, "/api/access/resource-tags", map[string]any{"name": "Paid"}, adminCookies, &resourceTag)
	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{"name": "Keep", "effect": "allow", "user_tag_ids": []int{accessTagID(t, userTag)}, "resource_tag_ids": []int{accessTagID(t, resourceTag)}}, adminCookies, nil)
	requestJSONExpectStatus(t, h, http.MethodPost, "/api/access/policies", map[string]any{"name": "Invalid zero", "effect": "allow", "user_tag_ids": []int{0}, "resource_tag_ids": []int{accessTagID(t, resourceTag)}}, adminCookies, http.StatusUnprocessableEntity)
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("group_ids", "[1]")
	_ = writer.Close()
	uploadRequest := httptest.NewRequest(http.MethodPost, "/api/codex-keeper/auth-files", body)
	uploadRequest.Header.Set("Content-Type", writer.FormDataContentType())
	for _, cookie := range adminCookies {
		uploadRequest.AddCookie(cookie)
	}
	uploadRecorder := httptest.NewRecorder()
	h.ServeHTTP(uploadRecorder, uploadRequest)
	if uploadRecorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("legacy upload group_ids status = %d: %s", uploadRecorder.Code, uploadRecorder.Body.String())
	}
	requestJSON(t, h, http.MethodDelete, fmt.Sprintf("/api/access/resource-tags/%d", accessTagID(t, resourceTag)), nil, adminCookies, nil)
	requestJSON(t, h, http.MethodDelete, fmt.Sprintf("/api/access/user-tags/%d", accessTagID(t, userTag)), nil, adminCookies, nil)
}

func rgAttachUpstreamTag(t *testing.T, h http.Handler, adminCookies []*http.Cookie, userID int, upstreamKey string) (int, string) {
	t.Helper()
	var userTag, resourceTag map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/user-tags", map[string]any{"name": "Upstream VIP", "user_ids": []int{userID}}, adminCookies, &userTag)
	requestJSON(t, h, http.MethodPost, "/api/access/resource-tags", map[string]any{"name": "Upstream resource", "upstreams": []string{upstreamKey}}, adminCookies, &resourceTag)
	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{"name": "Upstream allow", "effect": "allow", "user_tag_ids": []int{accessTagID(t, userTag)}, "resource_tag_ids": []int{accessTagID(t, resourceTag)}}, adminCookies, nil)
	var resources struct {
		Upstreams []rgUpstreamInventory `json:"upstreams"`
	}
	requestJSON(t, h, http.MethodGet, "/api/access/resources", nil, adminCookies, &resources)
	return accessTagID(t, resourceTag), strings.ToLower(resources.Upstreams[0].CredentialID)
}

func TestDeletingTaggedUpstreamReleasesMembershipAndAllowlist(t *testing.T) {
	core := newRGFakeCore()
	core.enforceRules = true
	h, adminCookies := cpaManagementTestClient(t, core)
	alice, aliceCookies := rgCreateUser(t, h, adminCookies, "alice")
	aliceKey := rgCreateKey(t, h, aliceCookies, "alice-1")
	aliceScope := rgCallerScope(aliceKey.APIKey)
	var resources struct {
		Upstreams []rgUpstreamInventory `json:"upstreams"`
	}
	requestJSON(t, h, http.MethodGet, "/api/access/resources", nil, adminCookies, &resources)
	resourceTagID, credentialID := rgAttachUpstreamTag(t, h, adminCookies, alice.ID, resources.Upstreams[0].Key)
	rgRequireRefs(t, core, "upstream-api-keys", credentialID, aliceScope)
	var section struct {
		Items      []map[string]any `json:"items"`
		APIVersion int              `json:"api_version"`
		Revision   string           `json:"revision"`
	}
	requestJSON(t, h, http.MethodGet, "/api/upstreams/codex-api-key", nil, adminCookies, &section)
	remaining := []map[string]any{}
	for _, item := range section.Items {
		if item["api-key"] != "upstream-secret-one" {
			remaining = append(remaining, item)
		}
	}
	requestJSON(t, h, http.MethodPut, "/api/upstreams/codex-api-key", map[string]any{"items": remaining, "api_version": section.APIVersion, "revision": section.Revision}, adminCookies, nil)
	rgRequireAbsent(t, core, "upstream-api-keys", credentialID)
	var tags struct {
		Items []accessResourceTagResponse `json:"items"`
		Sync  rgSyncResponse              `json:"sync"`
	}
	requestJSON(t, h, http.MethodGet, "/api/access/resource-tags", nil, adminCookies, &tags)
	if len(tags.Items) != 3 || tags.Items[2].ID != int64(resourceTagID) || len(tags.Items[2].Upstreams) != 0 || tags.Sync.LastError != "" {
		t.Fatalf("resource tag after upstream delete = %+v", tags)
	}
}

func TestDeletingTaggedCredentialReleasesMembershipAndAllowlist(t *testing.T) {
	core := newRGFakeCore()
	core.enforceRules = true
	h, adminCookies := cpaManagementTestClient(t, core)
	alice, aliceCookies := rgCreateUser(t, h, adminCookies, "alice")
	aliceKey := rgCreateKey(t, h, aliceCookies, "alice-1")
	aliceScope := rgCallerScope(aliceKey.APIKey)
	var userTag, resourceTag map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/user-tags", map[string]any{"name": "Credential VIP", "user_ids": []int{alice.ID}}, adminCookies, &userTag)
	requestJSON(t, h, http.MethodPost, "/api/access/resource-tags", map[string]any{"name": "Credential resource", "auth_files": []string{"fixture.json"}}, adminCookies, &resourceTag)
	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{"name": "Credential allow", "effect": "allow", "user_tag_ids": []int{accessTagID(t, userTag)}, "resource_tag_ids": []int{accessTagID(t, resourceTag)}}, adminCookies, nil)
	rgRequireRefs(t, core, "auth-files", "fixture.json", aliceScope)
	requestJSON(t, h, http.MethodDelete, "/api/codex-keeper/accounts/fixture.json", nil, adminCookies, nil)
	rgRequireAbsent(t, core, "auth-files", "fixture.json")
	var tags struct {
		Items []accessResourceTagResponse `json:"items"`
	}
	requestJSON(t, h, http.MethodGet, "/api/access/resource-tags", nil, adminCookies, &tags)
	if len(tags.Items) != 3 || len(tags.Items[2].AuthFiles) != 0 {
		t.Fatalf("resource tag after credential delete = %+v", tags)
	}
}

func TestFailedTaggedUpstreamDeleteRestoresMembershipAndAllowlist(t *testing.T) {
	core := newRGFakeCore()
	core.enforceRules = true
	h, adminCookies := cpaManagementTestClient(t, core)
	alice, aliceCookies := rgCreateUser(t, h, adminCookies, "alice")
	aliceKey := rgCreateKey(t, h, aliceCookies, "alice-1")
	aliceScope := rgCallerScope(aliceKey.APIKey)
	var resources struct {
		Upstreams []rgUpstreamInventory `json:"upstreams"`
	}
	requestJSON(t, h, http.MethodGet, "/api/access/resources", nil, adminCookies, &resources)
	_, credentialID := rgAttachUpstreamTag(t, h, adminCookies, alice.ID, resources.Upstreams[0].Key)
	rgRequireRefs(t, core, "upstream-api-keys", credentialID, aliceScope)
	var section struct {
		Items      []map[string]any `json:"items"`
		APIVersion int              `json:"api_version"`
		Revision   string           `json:"revision"`
	}
	requestJSON(t, h, http.MethodGet, "/api/upstreams/codex-api-key", nil, adminCookies, &section)
	remaining := []map[string]any{}
	for _, item := range section.Items {
		if item["api-key"] != "upstream-secret-one" {
			remaining = append(remaining, item)
		}
	}
	core.mu.Lock()
	core.failConfigPut = true
	core.mu.Unlock()
	requestJSONExpectStatus(t, h, http.MethodPut, "/api/upstreams/codex-api-key", map[string]any{"items": remaining, "api_version": section.APIVersion, "revision": section.Revision}, adminCookies, http.StatusUnprocessableEntity)
	rgRequireRefs(t, core, "upstream-api-keys", credentialID, aliceScope)
	if got := core.credentialIDs("codex", 0, 0); got != credentialID {
		t.Fatalf("credential after rollback=%q want %q", got, credentialID)
	}
	var tags struct {
		Items []accessResourceTagResponse `json:"items"`
	}
	requestJSON(t, h, http.MethodGet, "/api/access/resource-tags", nil, adminCookies, &tags)
	if len(tags.Items) != 3 || len(tags.Items[2].Upstreams) != 1 || tags.Items[2].Upstreams[0].CredentialID != credentialID {
		t.Fatalf("resource tag after failed delete = %+v", tags)
	}
}

func TestAccessAdminOnlyValidationAndDenyOnlyRevocation(t *testing.T) {
	core := newRGFakeCore()
	h, adminCookies := cpaManagementTestClient(t, core)
	_, memberCookies := rgCreateUser(t, h, adminCookies, "member")
	requestJSONExpectStatus(t, h, http.MethodGet, "/api/access/users", nil, memberCookies, http.StatusForbidden)
	requestJSONExpectStatus(t, h, http.MethodPost, "/api/access/user-tags", map[string]any{"name": "X"}, memberCookies, http.StatusForbidden)
	requestJSONExpectStatus(t, h, http.MethodPost, "/api/access/resource-tags", map[string]any{"name": "X", "auth_files": []string{"../secret.json"}}, adminCookies, http.StatusUnprocessableEntity)
	var userTag, resourceTag map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/user-tags", map[string]any{"name": "Deny subjects", "user_ids": []int{1}}, adminCookies, &userTag)
	requestJSON(t, h, http.MethodPost, "/api/access/resource-tags", map[string]any{"name": "Denied resource", "auth_files": []string{"fixture.json"}}, adminCookies, &resourceTag)
	var deny map[string]any
	requestJSON(t, h, http.MethodPost, "/api/access/policies", map[string]any{"name": "Deny only", "effect": "deny", "user_tag_ids": []int{accessTagID(t, userTag)}, "resource_tag_ids": []int{accessTagID(t, resourceTag)}}, adminCookies, &deny)
	rgRequireRefs(t, core, "auth-files", "fixture.json")
	requestJSON(t, h, http.MethodPost, "/api/access/sync", nil, adminCookies, nil)
	requestJSON(t, h, http.MethodPost, "/api/access/sync", nil, adminCookies, nil)
	rgRequireRefs(t, core, "auth-files", "fixture.json")
	denyID := int(deny["item"].(map[string]any)["id"].(float64))
	requestJSON(t, h, http.MethodDelete, fmt.Sprintf("/api/access/policies/%d", denyID), nil, adminCookies, nil)
	requestJSON(t, h, http.MethodPost, "/api/access/sync", nil, adminCookies, nil)
	rgRequireRefs(t, core, "auth-files", "fixture.json")
}
