package app_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
)

func TestProxyCatalogDiscoveryAndOverrides(t *testing.T) {
	const proxy = "socks5://proxy.example:1080"
	var uploaded map[string]any
	upstreamConfig := map[string]any{
		"codex": []any{
			map[string]any{
				"proxy-url": "https://group.example",
				"keys": []any{
					map[string]any{"api-key": "example", "proxy-url": "http://key.example"},
				},
			},
		},
	}
	authProxy := "https://group.example"
	h, cookies := cpaManagementTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v8/management/config/api-keys":
			w.Header().Set("ETag", `"`+strings.Repeat("a", 64)+`"`)
			if r.Method == http.MethodPut {
				_ = json.NewDecoder(r.Body).Decode(&upstreamConfig)
				io.WriteString(w, `{"status":"ok"}`)
				return
			}
			_ = json.NewEncoder(w).Encode(upstreamConfig)
		case "/v8/management/config/requests/proxy-url":
			w.Header().Set("ETag", `"`+strings.Repeat("a", 64)+`"`)
			if r.Method == http.MethodPut {
				_, _ = io.Copy(io.Discard, r.Body)
				io.WriteString(w, `{}`)
				return
			}
			io.WriteString(w, `""`)
		case "/v8/management/credentials":
			_ = json.NewEncoder(w).Encode(map[string]any{"files": []map[string]any{{"name": "a.json", "proxy_url": authProxy}}})
		case "/v0/management/auth-files/fields":
			var payload map[string]any
			_ = json.NewDecoder(r.Body).Decode(&payload)
			if value, ok := payload["proxy_url"].(string); ok {
				authProxy = value
			}
			io.WriteString(w, `{"status":"ok"}`)
		case "/v0/management/auth-files/download":
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "codex", "name": "a.json", "proxy_url": authProxy})
		case "/v8/management/oauth/auth-url":
			var body map[string]string
			if r.Method != "POST" || strings.Contains(r.URL.RawQuery, "proxy") || json.NewDecoder(r.Body).Decode(&body) != nil || body["proxy_url"] != proxy || r.URL.Query().Get("provider") != "codex" {
				t.Error("expected proxy in V8 POST body only")
			}
			io.WriteString(w, `{"url":"https://example.invalid/auth","state":"test-state"}`)
		case "/v0/management/auth-files":
			f, _, err := r.FormFile("file")
			if err != nil {
				t.Error(err)
				return
			}
			defer f.Close()
			if err := json.NewDecoder(f).Decode(&uploaded); err != nil {
				t.Error(err)
			}
			io.WriteString(w, `{"status":"ok"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/proxies", nil))
	if rec.Code != 401 && rec.Code != 403 {
		t.Fatal("anonymous proxy access")
	}
	requestJSON(t, h, "POST", "/api/proxies", map[string]string{"url": "https://group.example", "name": "Main"}, cookies, nil)
	requestJSON(t, h, "GET", "/api/upstreams", nil, cookies, nil)
	requestJSON(t, h, "GET", "/api/codex-keeper/auth-files/a.json", nil, cookies, nil)
	requestJSON(t, h, "POST", "/api/codex-keeper/oauth/start", map[string]string{"provider": "codex", "proxy_url": proxy}, cookies, nil)
	var b bytes.Buffer
	writer := multipart.NewWriter(&b)
	for key, value := range map[string]string{"proxy_url": "http://upload.example", "note": "new", "priority": "0", "prefix": "team"} {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatal(err)
		}
	}
	part, err := writer.CreateFormFile("file", "a.json")
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(part, `{"type":"codex","proxy-url":"http://old.example","proxy_url":"http://old.example","note":"old","priority":4}`)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/codex-keeper/auth-files", &b)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || uploaded["proxy_url"] != "http://upload.example" || uploaded["proxy-url"] != nil || uploaded["note"] != "new" || uploaded["priority"] != float64(0) || uploaded["prefix"] != "team" {
		t.Fatal("upload overrides not applied")
	}
	var list struct {
		Items []struct {
			ID                  int
			Name, URL           string
			CreatedAt           string `json:"created_at"`
			Accounts, Upstreams []struct {
				Name, Detail string
			}
		}
	}
	requestJSON(t, h, "GET", "/api/proxies", nil, cookies, &list)
	if len(list.Items) != 4 || list.Items[3].Name != "Main" {
		t.Fatalf("catalog has %d entries, want 4 with original name", len(list.Items))
	}
	if list.Items[3].CreatedAt == "" {
		t.Fatal("manual proxy has no creation time")
	}
	foundAccountAssociation := false
	foundUpstreamAssociation := false
	for _, item := range list.Items {
		if len(item.Accounts) > 0 {
			foundAccountAssociation = true
		}
		if len(item.Upstreams) > 0 {
			foundUpstreamAssociation = true
		}
	}
	if !foundAccountAssociation || !foundUpstreamAssociation {
		t.Fatalf("discovered proxy is missing accounts/upstream associations: %+v", list.Items)
	}
	path := fmt.Sprintf("/api/proxies/%d", list.Items[3].ID)
	requestJSON(t, h, "PUT", path, map[string]string{"name": "Edited", "url": "http://edited.example"}, cookies, nil)
	requestJSON(t, h, "DELETE", path, nil, cookies, nil)
	requestJSON(t, h, "GET", "/api/proxies", nil, cookies, &list)
	if len(list.Items) != 3 {
		t.Fatal("delete did not remove entry")
	}
}

func TestProxyEditAndDeleteSynchronizeGlobalUpstreamsAndCredentials(t *testing.T) {
	const oldProxy = "socks5://old.example:1080"
	const newProxy = "socks5://new.example:1080"
	const otherProxy = "http://other.example:8080"
	var mu sync.Mutex
	revision := 1
	groups := map[string][]map[string]any{
		"codex": {{
			"name": "team", "proxy-url": oldProxy,
			"keys": []any{
				map[string]any{"api-key": "first", "proxy-url": oldProxy},
				map[string]any{"api-key": "second", "proxy-url": otherProxy},
			},
		}},
	}
	files := map[string]map[string]any{
		"old.json":      {"name": "old.json", "provider": "codex", "proxy_url": oldProxy},
		"implicit.json": {"name": "implicit.json", "provider": "codex"},
		"other.json":    {"name": "other.json", "provider": "codex", "proxy_url": otherProxy},
	}
	globalProxy := oldProxy
	patches := []map[string]any{}
	etag := func() string {
		return fmt.Sprintf(`"%064x"`, revision)
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer test-management-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v8/management/config/api-keys":
			w.Header().Set("ETag", etag())
			if r.Method == http.MethodGet {
				_ = json.NewEncoder(w).Encode(groups)
				return
			}
			if r.Header.Get("If-Match") != etag() {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			if err := json.NewDecoder(r.Body).Decode(&groups); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			revision++
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case "/v8/management/config/requests/proxy-url":
			w.Header().Set("ETag", etag())
			if r.Method == http.MethodGet {
				_ = json.NewEncoder(w).Encode(globalProxy)
				return
			}
			if r.Header.Get("If-Match") != etag() {
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			if err := json.NewDecoder(r.Body).Decode(&globalProxy); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			revision++
			_, _ = w.Write([]byte(`{}`))
		case "/v8/management/credentials":
			list := make([]map[string]any, 0, len(files))
			names := make([]string, 0, len(files))
			for name := range files {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				// Core's credential list intentionally omits proxy_url; only the raw
				// download endpoint exposes it to management clients.
				list = append(list, map[string]any{"name": name, "provider": "codex"})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"files": list})
		case "/v0/management/auth-files/download":
			name := r.URL.Query().Get("name")
			file := files[name]
			if file == nil {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(file)
		case "/v0/management/auth-files/fields":
			var payload map[string]any
			if r.Method != http.MethodPatch || json.NewDecoder(r.Body).Decode(&payload) != nil {
				http.Error(w, "bad patch", http.StatusBadRequest)
				return
			}
			name, _ := payload["name"].(string)
			proxyURL, _ := payload["proxy_url"].(string)
			file := files[name]
			if file == nil {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			file["proxy_url"] = proxyURL
			delete(file, "proxy-url")
			patches = append(patches, payload)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		default:
			http.NotFound(w, r)
		}
	})

	h, cookies := cpaManagementTestClient(t, handler)
	requestJSON(t, h, http.MethodPost, "/api/proxies", map[string]string{"name": "Old", "url": oldProxy}, cookies, nil)
	var listed struct {
		Items []struct {
			ID int
		}
	}
	requestJSON(t, h, http.MethodGet, "/api/proxies", nil, cookies, &listed)
	if len(listed.Items) == 0 {
		t.Fatal("proxy was not created")
	}
	proxyID := listed.Items[0].ID

	requestJSON(t, h, http.MethodPut, fmt.Sprintf("/api/proxies/%d", proxyID), map[string]string{"name": "New", "url": newProxy}, cookies, nil)
	mu.Lock()
	if globalProxy != newProxy {
		t.Errorf("global proxy = %q, want %q", globalProxy, newProxy)
	}
	codexKeys, _ := groups["codex"][0]["keys"].([]any)
	if groups["codex"][0]["proxy-url"] != newProxy || codexKeys[0].(map[string]any)["proxy-url"] != newProxy || codexKeys[1].(map[string]any)["proxy-url"] != otherProxy {
		t.Errorf("upstream references after edit = %#v", groups)
	}
	if files["old.json"]["proxy_url"] != newProxy || files["other.json"]["proxy_url"] != otherProxy || len(patches) != 1 {
		t.Errorf("credential references after edit = %#v patches=%#v", files, patches)
	}
	mu.Unlock()

	var associations struct {
		Items []struct {
			URL       string `json:"url"`
			Accounts  []any  `json:"accounts"`
			Upstreams []any  `json:"upstreams"`
		} `json:"items"`
	}
	requestJSON(t, h, http.MethodGet, "/api/proxies", nil, cookies, &associations)
	foundNew := false
	for _, item := range associations.Items {
		if item.URL == newProxy {
			foundNew = len(item.Accounts) == 2 && len(item.Upstreams) == 1
		}
	}
	if !foundNew {
		t.Fatalf("updated proxy associations = %+v", associations.Items)
	}

	requestJSON(t, h, http.MethodDelete, fmt.Sprintf("/api/proxies/%d", proxyID), nil, cookies, nil)
	mu.Lock()
	if globalProxy != "" {
		t.Errorf("global proxy after delete = %q, want empty", globalProxy)
	}
	codexKeys, _ = groups["codex"][0]["keys"].([]any)
	if groups["codex"][0]["proxy-url"] != "" || codexKeys[0].(map[string]any)["proxy-url"] != "" || codexKeys[1].(map[string]any)["proxy-url"] != otherProxy {
		t.Errorf("upstream references after delete = %#v", groups)
	}
	if files["old.json"]["proxy_url"] != "" || files["other.json"]["proxy_url"] != otherProxy || len(patches) != 2 {
		t.Errorf("credential references after delete = %#v patches=%#v", files, patches)
	}
	mu.Unlock()

	requestJSON(t, h, http.MethodGet, "/api/proxies", nil, cookies, &associations)
	for _, item := range associations.Items {
		if item.URL == oldProxy || item.URL == newProxy {
			t.Fatalf("deleted proxy still in catalog: %+v", associations.Items)
		}
	}
}
