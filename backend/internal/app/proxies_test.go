package app_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProxyCatalogDiscoveryAndOverrides(t *testing.T) {
	const proxy = "socks5://proxy.example:1080"
	var uploaded map[string]any
	h, cookies := cpaManagementTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v8/management/config/api-keys":
			w.Header().Set("ETag", `"`+strings.Repeat("a", 64)+`"`)
			io.WriteString(w, `{"codex":[{"proxy-url":"https://group.example","keys":[{"proxy-url":"http://key.example","api-key":"example"}]}]}`)
		case "/v8/management/credentials":
			io.WriteString(w, `{"files":[{"name":"a.json","proxy_url":"https://group.example"}]}`)
		case "/v0/management/auth-files/download":
			io.WriteString(w, `{"type":"codex","proxy_url":"https://detail.example"}`)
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
			ID        int
			Name, URL string
		}
	}
	requestJSON(t, h, "GET", "/api/proxies", nil, cookies, &list)
	if len(list.Items) != 5 || list.Items[4].Name != "Main" {
		t.Fatalf("catalog has %d entries, want 5 with original name", len(list.Items))
	}
	path := fmt.Sprintf("/api/proxies/%d", list.Items[4].ID)
	requestJSON(t, h, "PUT", path, map[string]string{"name": "Edited", "url": "http://edited.example"}, cookies, nil)
	requestJSON(t, h, "DELETE", path, nil, cookies, nil)
	requestJSON(t, h, "GET", "/api/proxies", nil, cookies, &list)
	if len(list.Items) != 4 {
		t.Fatal("delete did not remove entry")
	}
}
