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

func TestDeletingGroupedUpstreamReleasesMembershipAndAllowlist(t *testing.T) {
	core := newRGFakeCore()
	core.enforceRules = true
	h, adminCookies := cpaManagementTestClient(t, core)
	alice, aliceCookies := rgCreateUser(t, h, adminCookies, "alice")
	aliceKey := rgCreateKey(t, h, aliceCookies, "alice-1")
	aliceScope := rgCallerScope(aliceKey.APIKey)

	var resources struct {
		Upstreams []rgUpstreamInventory `json:"upstreams"`
	}
	requestJSON(t, h, http.MethodGet, "/api/groups/resources", nil, adminCookies, &resources)
	if len(resources.Upstreams) < 2 {
		t.Fatalf("upstream inventory = %+v", resources.Upstreams)
	}
	credentialID := core.credentialIDs("codex", 0, 0)
	var created rgGroupEnvelope
	requestJSON(t, h, http.MethodPost, "/api/groups", map[string]any{
		"name": "VIP", "description": "", "user_ids": []int{alice.ID},
		"upstreams": []string{resources.Upstreams[0].Key}, "auth_files": []string{},
	}, adminCookies, &created)
	credentialID = core.credentialIDs("codex", 0, 0)
	if credentialID == "" || created.Item.ID == 0 || len(created.Item.Upstreams) != 1 {
		t.Fatalf("created group = %+v, credential = %q", created, credentialID)
	}
	rgRequireRefs(t, core, "upstream-api-keys", credentialID, aliceScope)

	var section struct {
		Items      []map[string]any `json:"items"`
		APIVersion int              `json:"api_version"`
		Revision   string           `json:"revision"`
	}
	requestJSON(t, h, http.MethodGet, "/api/upstreams/codex-api-key", nil, adminCookies, &section)
	if len(section.Items) != 2 || section.APIVersion != 8 {
		t.Fatalf("upstream section = %+v", section)
	}
	remaining := make([]map[string]any, 0, len(section.Items)-1)
	for _, item := range section.Items {
		if item["api-key"] != "upstream-secret-one" {
			remaining = append(remaining, item)
		}
	}

	requestJSON(t, h, http.MethodPut, "/api/upstreams/codex-api-key", map[string]any{
		"items": remaining, "api_version": section.APIVersion, "revision": section.Revision,
	}, adminCookies, nil)

	if credentialID = core.credentialIDs("codex", 0, 1); credentialID != "" {
		t.Fatalf("deleted upstream still has credential id %q", credentialID)
	}
	rgRequireAbsent(t, core, "upstream-api-keys", strings.ToLower(created.Item.Upstreams[0].CredentialID))
	var groups rgGroupList
	requestJSON(t, h, http.MethodGet, "/api/groups", nil, adminCookies, &groups)
	if len(groups.Items) != 1 || len(groups.Items[0].Upstreams) != 0 || groups.Sync.LastError != "" {
		t.Fatalf("group after upstream delete = %+v", groups)
	}
}

func TestDeletingGroupedCredentialReleasesMembershipAndAllowlist(t *testing.T) {
	core := newRGFakeCore()
	core.enforceRules = true
	h, adminCookies := cpaManagementTestClient(t, core)
	alice, aliceCookies := rgCreateUser(t, h, adminCookies, "alice")
	aliceKey := rgCreateKey(t, h, aliceCookies, "alice-1")
	aliceScope := rgCallerScope(aliceKey.APIKey)

	var created rgGroupEnvelope
	requestJSON(t, h, http.MethodPost, "/api/groups", map[string]any{
		"name": "VIP", "description": "", "user_ids": []int{alice.ID},
		"upstreams": []string{}, "auth_files": []string{"fixture.json"},
	}, adminCookies, &created)
	if created.Item.ID == 0 {
		t.Fatalf("created group = %+v", created)
	}
	rgRequireRefs(t, core, "auth-files", "fixture.json", aliceScope)

	requestJSON(t, h, http.MethodDelete, "/api/codex-keeper/accounts/fixture.json", nil, adminCookies, nil)

	rgRequireAbsent(t, core, "auth-files", "fixture.json")
	core.mu.Lock()
	remainingFiles := len(core.files)
	core.mu.Unlock()
	if remainingFiles != 1 {
		t.Fatalf("remaining auth files = %d, want 1", remainingFiles)
	}
	var groups rgGroupList
	requestJSON(t, h, http.MethodGet, "/api/groups", nil, adminCookies, &groups)
	if len(groups.Items) != 1 || len(groups.Items[0].AuthFiles) != 0 || groups.Sync.LastError != "" {
		t.Fatalf("group after credential delete = %+v", groups)
	}
}

func TestFailedGroupedUpstreamDeleteRestoresMembershipAndAllowlist(t *testing.T) {
	core := newRGFakeCore()
	core.enforceRules = true
	h, adminCookies := cpaManagementTestClient(t, core)
	alice, aliceCookies := rgCreateUser(t, h, adminCookies, "alice")
	aliceKey := rgCreateKey(t, h, aliceCookies, "alice-1")
	aliceScope := rgCallerScope(aliceKey.APIKey)

	var resources struct {
		Upstreams []rgUpstreamInventory `json:"upstreams"`
	}
	requestJSON(t, h, http.MethodGet, "/api/groups/resources", nil, adminCookies, &resources)
	var created rgGroupEnvelope
	requestJSON(t, h, http.MethodPost, "/api/groups", map[string]any{
		"name": "VIP", "description": "", "user_ids": []int{alice.ID},
		"upstreams": []string{resources.Upstreams[0].Key}, "auth_files": []string{},
	}, adminCookies, &created)
	credentialID := core.credentialIDs("codex", 0, 0)
	rgRequireRefs(t, core, "upstream-api-keys", credentialID, aliceScope)

	var section struct {
		Items      []map[string]any `json:"items"`
		APIVersion int              `json:"api_version"`
		Revision   string           `json:"revision"`
	}
	requestJSON(t, h, http.MethodGet, "/api/upstreams/codex-api-key", nil, adminCookies, &section)
	remaining := make([]map[string]any, 0, len(section.Items)-1)
	for _, item := range section.Items {
		if item["api-key"] != "upstream-secret-one" {
			remaining = append(remaining, item)
		}
	}
	core.mu.Lock()
	core.failConfigPut = true
	core.mu.Unlock()
	requestJSONExpectStatus(t, h, http.MethodPut, "/api/upstreams/codex-api-key", map[string]any{
		"items": remaining, "api_version": section.APIVersion, "revision": section.Revision,
	}, adminCookies, http.StatusUnprocessableEntity)

	rgRequireRefs(t, core, "upstream-api-keys", credentialID, aliceScope)
	if got := core.credentialIDs("codex", 0, 0); got != credentialID {
		t.Fatalf("upstream credential after rollback = %q, want %q", got, credentialID)
	}
	var groups rgGroupList
	requestJSON(t, h, http.MethodGet, "/api/groups", nil, adminCookies, &groups)
	if len(groups.Items) != 1 || len(groups.Items[0].Upstreams) != 1 || groups.Items[0].Upstreams[0].CredentialID != credentialID {
		t.Fatalf("group after failed upstream delete = %+v", groups)
	}
}

func rgCreateUser(t *testing.T, h http.Handler, adminCookies []*http.Cookie, username string) (backendApp.UserSummaryResponse, []*http.Cookie) {
	t.Helper()
	var user backendApp.UserSummaryResponse
	requestJSON(t, h, http.MethodPost, "/api/users", map[string]any{
		"username": username, "password": "test-password", "nickname": strings.ToUpper(username[:1]) + username[1:], "is_admin": false,
	}, adminCookies, &user)
	requestJSON(t, h, http.MethodPut, fmt.Sprintf("/api/users/%d/quota", user.ID), map[string]any{
		"daily_quota_usd": 1000, "weekly_quota_usd": 1000,
	}, adminCookies, nil)
	loginCookies := requestJSON(t, h, http.MethodPost, "/api/auth/login", map[string]any{
		"username": username, "password": "test-password",
	}, nil, nil)
	return user, loginCookies
}

func rgCreateKey(t *testing.T, h http.Handler, cookies []*http.Cookie, description string) apiKeyCreateResponse {
	t.Helper()
	var key apiKeyCreateResponse
	requestJSON(t, h, http.MethodPost, "/api/api-keys", map[string]any{"description": description}, cookies, &key)
	if key.APIKey == "" || key.APIKeyHash == "" {
		t.Fatalf("empty API key response: %+v", key)
	}
	return key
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

type rgGroupResponse struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	UserIDs   []int    `json:"user_ids"`
	AuthFiles []string `json:"auth_files"`
	Upstreams []struct {
		CredentialID string `json:"credential_id"`
		Fingerprint  string `json:"fingerprint"`
		Key          string `json:"key"`
	} `json:"upstreams"`
}

type rgSyncResponse struct {
	LastError string `json:"last_error"`
}

type rgGroupEnvelope struct {
	Item rgGroupResponse `json:"item"`
	Sync rgSyncResponse  `json:"sync"`
}

type rgGroupList struct {
	Items []rgGroupResponse `json:"items"`
	Sync  rgSyncResponse    `json:"sync"`
}

func TestResourceGroupsAuthorizationSyncLifecycle(t *testing.T) {
	core := newRGFakeCore()
	manualFixture := strings.Repeat("1", 64)
	manualOnly := strings.Repeat("2", 64)
	manualUpstream := strings.Repeat("3", 64)
	manualModel := strings.Repeat("4", 64)
	externalManual := strings.Repeat("5", 64)
	core.seedManualRules(manualFixture, manualOnly, manualUpstream, manualModel)

	h, adminCookies := cpaManagementTestClient(t, core)
	alice, aliceCookies := rgCreateUser(t, h, adminCookies, "alice")
	bob, bobCookies := rgCreateUser(t, h, adminCookies, "bob")
	aliceKey1 := rgCreateKey(t, h, aliceCookies, "alice-1")
	aliceKey2 := rgCreateKey(t, h, aliceCookies, "alice-2")
	bobKey := rgCreateKey(t, h, bobCookies, "bob-1")
	aliceScope1, aliceScope2, bobScope := rgCallerScope(aliceKey1.APIKey), rgCallerScope(aliceKey2.APIKey), rgCallerScope(bobKey.APIKey)

	var resources struct {
		Users       []resourceGroupUserResponse       `json:"users"`
		Upstreams   []rgUpstreamInventory             `json:"upstreams"`
		Credentials []resourceGroupCredentialResponse `json:"credentials"`
		CoreError   string                            `json:"core_error"`
	}
	requestJSON(t, h, http.MethodGet, "/api/groups/resources", nil, adminCookies, &resources)
	if resources.CoreError != "" || len(resources.Users) != 3 || len(resources.Credentials) != 2 || len(resources.Upstreams) != 2 {
		t.Fatalf("resource inventory = %+v", resources)
	}
	if !resources.Upstreams[0].Assignable || resources.Upstreams[0].Key != "fp:"+resources.Upstreams[0].Fingerprint {
		t.Fatalf("first upstream = %+v", resources.Upstreams[0])
	}
	if strings.Contains(resources.Upstreams[0].KeyHint, "upstream-secret-one") || resources.Upstreams[0].KeyHint != "upst••••-one" {
		t.Fatalf("upstream hint leaked or changed: %q", resources.Upstreams[0].KeyHint)
	}

	var created rgGroupEnvelope
	requestJSON(t, h, http.MethodPost, "/api/groups", map[string]any{
		"name": "VIP", "description": "priority users",
		"user_ids": []int{alice.ID}, "upstreams": []string{resources.Upstreams[0].Key}, "auth_files": []string{"fixture.json"},
	}, adminCookies, &created)
	if created.Item.ID == 0 || created.Sync.LastError != "" || len(created.Item.Upstreams) != 1 {
		t.Fatalf("created group = %+v", created)
	}
	vipID := created.Item.ID
	upstreamCredentialID := core.credentialIDs("codex", 0, 0)
	if upstreamCredentialID == "" || upstreamCredentialID != created.Item.Upstreams[0].CredentialID {
		t.Fatalf("generated credential id = %q, group = %+v", upstreamCredentialID, created.Item.Upstreams[0])
	}
	rgRequireRefs(t, core, "auth-files", "fixture.json", manualFixture, aliceScope1, aliceScope2)
	rgRequireRefs(t, core, "upstream-api-keys", upstreamCredentialID, aliceScope1, aliceScope2)
	rgRequireRefs(t, core, "auth-files", "manual.json", manualOnly)
	rgRequireRefs(t, core, "upstream-api-keys", "manual-upstream", manualUpstream)
	rgRequireRefs(t, core, "models", "private-model", manualModel)

	// Every API key owned by a grouped user inherits the same group authorization.
	aliceKey3 := rgCreateKey(t, h, aliceCookies, "alice-3")
	aliceScope3 := rgCallerScope(aliceKey3.APIKey)
	rgRequireRefs(t, core, "auth-files", "fixture.json", manualFixture, aliceScope1, aliceScope2, aliceScope3)
	rgRequireRefs(t, core, "upstream-api-keys", upstreamCredentialID, aliceScope1, aliceScope2, aliceScope3)

	// A user update can maintain group membership too.
	var updatedUser backendApp.UserSummaryResponse
	requestJSON(t, h, http.MethodPut, fmt.Sprintf("/api/users/%d", alice.ID), map[string]any{
		"username": "alice", "nickname": "Alice", "is_admin": false, "group_ids": []int{int(vipID)},
	}, adminCookies, &updatedUser)
	if len(updatedUser.Groups) != 1 || updatedUser.Groups[0].ID != vipID {
		t.Fatalf("updated user groups = %+v", updatedUser.Groups)
	}

	// Bob joining an existing group extends the union of authorized keys.
	requestJSON(t, h, http.MethodPut, fmt.Sprintf("/api/groups/%d", vipID), map[string]any{
		"name": "VIP", "description": "priority users",
		"user_ids": []int{alice.ID, bob.ID}, "upstreams": []string{upstreamCredentialID}, "auth_files": []string{"fixture.json"},
	}, adminCookies, &created)
	rgRequireRefs(t, core, "auth-files", "fixture.json", manualFixture, aliceScope1, aliceScope2, aliceScope3, bobScope)
	rgRequireRefs(t, core, "upstream-api-keys", upstreamCredentialID, aliceScope1, aliceScope2, aliceScope3, bobScope)

	// A group with no users denies every unmanaged resource that it contains.
	secondUpstream := resources.Upstreams[1]
	requestJSON(t, h, http.MethodPost, "/api/groups", map[string]any{
		"name": "DenyAll", "description": "", "user_ids": []int{},
		"upstreams": []string{secondUpstream.Key}, "auth_files": []string{"other.json"},
	}, adminCookies, &created)
	denyGroupID := created.Item.ID
	secondCredentialID := core.credentialIDs("codex", 0, 1)
	rgRequireRefs(t, core, "upstream-api-keys", secondCredentialID)
	rgRequireRefs(t, core, "auth-files", "other.json")

	// Resources may belong to multiple groups; membership is a union.
	requestJSON(t, h, http.MethodPost, "/api/groups", map[string]any{
		"name": "Ops", "description": "", "user_ids": []int{bob.ID},
		"upstreams": []string{secondCredentialID}, "auth_files": []string{"other.json"},
	}, adminCookies, &created)
	opsID := created.Item.ID
	rgRequireRefs(t, core, "upstream-api-keys", secondCredentialID, bobScope)
	rgRequireRefs(t, core, "auth-files", "other.json", bobScope)

	// A concurrent administrator edit causes one retry; the new manual rule is retained.
	core.addManualRefOnNextAllowlistPut("fixture.json", externalManual)
	requestJSON(t, h, http.MethodPut, fmt.Sprintf("/api/groups/%d", vipID), map[string]any{
		"name": "VIP", "description": "priority users",
		"user_ids": []int{alice.ID}, "upstreams": []string{upstreamCredentialID}, "auth_files": []string{"fixture.json"},
	}, adminCookies, &created)
	rgRequireRefs(t, core, "auth-files", "fixture.json", manualFixture, externalManual, aliceScope1, aliceScope2, aliceScope3)
	rgRequireRefs(t, core, "upstream-api-keys", upstreamCredentialID, aliceScope1, aliceScope2, aliceScope3)

	// Removing groups restores manual rules and removes generated deny-all/shared rules.
	for _, groupID := range []int64{vipID, opsID, denyGroupID} {
		requestJSON(t, h, http.MethodDelete, fmt.Sprintf("/api/groups/%d", groupID), nil, adminCookies, nil)
	}
	rgRequireRefs(t, core, "auth-files", "fixture.json", manualFixture, externalManual)
	rgRequireRefs(t, core, "auth-files", "manual.json", manualOnly)
	rgRequireRefs(t, core, "upstream-api-keys", "manual-upstream", manualUpstream)
	rgRequireRefs(t, core, "models", "private-model", manualModel)
	rgRequireAbsent(t, core, "auth-files", "other.json")
	rgRequireAbsent(t, core, "upstream-api-keys", upstreamCredentialID)
	rgRequireAbsent(t, core, "upstream-api-keys", secondCredentialID)

	var remaining rgGroupList
	requestJSON(t, h, http.MethodGet, "/api/groups", nil, adminCookies, &remaining)
	if len(remaining.Items) != 0 || remaining.Sync.LastError != "" {
		t.Fatalf("groups after delete = %+v", remaining)
	}
}

type resourceGroupUserResponse struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
}

type resourceGroupCredentialResponse struct {
	Name     string `json:"name"`
	Key      string `json:"key"`
	Provider string `json:"provider"`
	Email    string `json:"email"`
	Label    string `json:"label"`
}

func TestResourceGroupsAdminOnlyAndGroupIDValidation(t *testing.T) {
	core := newRGFakeCore()
	core.rulesPresent = false
	h, adminCookies := cpaManagementTestClient(t, core)
	_, memberCookies := rgCreateUser(t, h, adminCookies, "member")
	requestJSONExpectStatus(t, h, http.MethodGet, "/api/groups", nil, memberCookies, http.StatusForbidden)
	requestJSONExpectStatus(t, h, http.MethodPost, "/api/groups", map[string]any{"name": "X"}, memberCookies, http.StatusForbidden)
	requestJSONExpectStatus(t, h, http.MethodPost, "/api/groups", map[string]any{"name": "X", "user_ids": []int{99999}}, adminCookies, http.StatusUnprocessableEntity)
	requestJSONExpectStatus(t, h, http.MethodPost, "/api/groups", map[string]any{"name": "X", "auth_files": []string{"../secret.json"}}, adminCookies, http.StatusUnprocessableEntity)
}

func TestResourceGroupsUploadAndOAuthGroupPreselection(t *testing.T) {
	core := newRGFakeCore()
	h, adminCookies := cpaManagementTestClient(t, core)
	adminKey := rgCreateKey(t, h, adminCookies, "admin")
	adminScope := rgCallerScope(adminKey.APIKey)

	var created rgGroupEnvelope
	requestJSON(t, h, http.MethodPost, "/api/groups", map[string]any{
		"name": "Onboarding", "description": "", "user_ids": []int{1}, "upstreams": []string{}, "auth_files": []string{},
	}, adminCookies, &created)
	groupID := created.Item.ID

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("group_ids", fmt.Sprintf(`[%d]`, groupID))
	part, err := writer.CreateFormFile("file", "uploaded.json")
	if err != nil {
		t.Fatal(err)
	}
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
	var uploaded struct {
		Uploaded       int      `json:"uploaded"`
		Files          []string `json:"files"`
		GroupSyncError string   `json:"group_sync_error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}
	if uploaded.Uploaded != 1 || len(uploaded.Files) != 1 || uploaded.GroupSyncError != "" {
		t.Fatalf("upload response = %+v", uploaded)
	}
	rgRequireRefs(t, core, "auth-files", "uploaded.json", adminScope)

	var oauthStart struct {
		URL   string `json:"url"`
		State string `json:"state"`
	}
	requestJSON(t, h, http.MethodPost, "/api/codex-keeper/oauth/start", map[string]any{
		"provider": "codex", "group_ids": []int{int(groupID)},
	}, adminCookies, &oauthStart)
	if oauthStart.URL == "" || oauthStart.State == "" {
		t.Fatalf("oauth start = %+v", oauthStart)
	}
	var oauthStatus struct {
		Status         string `json:"status"`
		AuthID         string `json:"auth_id"`
		GroupSyncError string `json:"group_sync_error"`
	}
	requestJSON(t, h, http.MethodGet, "/api/codex-keeper/oauth/status?state="+oauthStart.State, nil, adminCookies, &oauthStatus)
	if oauthStatus.Status != "ok" || oauthStatus.AuthID != "oauth-new.json" || oauthStatus.GroupSyncError != "" {
		t.Fatalf("oauth status = %+v", oauthStatus)
	}
	rgRequireRefs(t, core, "auth-files", "oauth-new.json", adminScope)
}
