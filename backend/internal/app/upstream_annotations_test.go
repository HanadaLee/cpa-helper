package app_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestUpstreamAnnotations(t *testing.T) {
	rev := `"` + strings.Repeat("b", 64) + `"`
	groups := []map[string]any{{"name": "shared", "base-url": "https://example.invalid", "keys": []any{map[string]any{"api-key": "first", "credential-id": "stable"}, map[string]any{"api-key": "second"}}}}
	puts := 0
	h, cookies := cpaManagementTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", rev)
		switch {
		case r.URL.Path == "/v8/management/config/api-keys" && r.Method == "GET":
			writeTestJSON(t, w, map[string]any{"codex": groups, "openai-compatibility": []any{map[string]any{"name": "wire", "base-url": "https://example.invalid", "keys": []any{map[string]any{"api-key": "a"}, map[string]any{"api-key": "b"}}}}})
		case r.URL.Path == "/v8/management/config/api-keys/codex" && r.Method == "PUT":
			puts++
			if err := json.NewDecoder(r.Body).Decode(&groups); err != nil {
				t.Error(err)
			}
			data, _ := json.Marshal(groups)
			if strings.Contains(string(data), "_helper") || strings.Contains(string(data), "private") {
				t.Error("metadata leaked to Core")
			}
			writeTestJSON(t, w, map[string]any{"ok": true})
		default:
			http.NotFound(w, r)
		}
	}))
	type item = map[string]any
	const section = "codex-api-key"
	const path = "/api/upstreams/" + section
	list := func() []item {
		var resp struct {
			Sections map[string][]item `json:"sections"`
			Revision string            `json:"revision"`
		}
		requestJSON(t, h, "GET", "/api/upstreams", nil, cookies, &resp)
		if resp.Revision != rev {
			t.Fatal("revision changed")
		}
		return resp.Sections[section]
	}
	empty := item{"display_name": "", "remark": ""}
	v := item{"display_name": "东京", "remark": "private\nnotes"}
	edit := item{"index": 0, "revision": rev, "previous": empty, "value": v}
	requestJSON(t, h, "PATCH", path, edit, cookies, nil)
	requestJSONExpectStatus(t, h, "PATCH", path, edit, cookies, 409)
	requestJSON(t, h, "PATCH", "/api/upstreams/openai-compatibility", edit, cookies, nil)
	var resp struct {
		Items []item `json:"items"`
	}
	requestJSON(t, h, "GET", "/api/upstreams/openai-compatibility", nil, cookies, &resp)
	if resp.Items[0]["name"] != "wire" || resp.Items[0]["_helper"].(item)["display_name"] != "东京" {
		t.Fatal("provider identity changed")
	}
	for _, invalid := range []item{{"display_name": "a\nb"}, {"display_name": strings.Repeat("名", 129)}, {"remark": strings.Repeat("注", 1001)}} {
		requestJSONExpectStatus(t, h, "PATCH", path, item{"revision": rev, "index": 0, "previous": v, "value": invalid}, cookies, http.StatusUnprocessableEntity)
	}
	edit["revision"] = "old"
	requestJSONExpectStatus(t, h, "PATCH", path, edit, cookies, 409)
	if puts != 0 {
		t.Fatal("display-only update wrote to Core")
	}
	keys := groups[0]["keys"].([]any)
	keys[0], keys[1] = keys[1], keys[0]
	rows := list()
	if rows[0]["_helper"] != nil || rows[1]["_helper"].(item)["remark"] != v["remark"] {
		t.Fatal("annotation lost after reorder")
	}
	duplicate := item{"api_version": 8, "revision": rev, "items": []item{rows[0], rows[0]}}
	rows[0]["_helper_edit"] = item{"display_name": "  backup  ", "remark": "private"}
	requestJSONExpectStatus(t, h, "PUT", path, duplicate, cookies, http.StatusConflict)
	rows[0]["priority"] = 5
	put := func(rows []item) {
		requestJSON(t, h, "PUT", path, item{"api_version": 8, "revision": rev, "items": rows}, cookies, nil)
	}
	put(rows)
	rows = list()
	if puts != 1 || rows[0]["_helper"].(item)["display_name"] != "backup" || rows[1]["_helper"].(item)["display_name"] != "东京" {
		t.Fatal("combined update lost labels")
	}
	requestJSON(t, h, "PATCH", path, item{"revision": rev, "index": 1, "previous": v, "value": empty}, cookies, nil)
	if list()[1]["_helper"] != nil {
		t.Fatal("clear failed")
	}
	put(rows[1:])
	groups[0]["keys"] = keys
	if list()[0]["_helper"] != nil {
		t.Fatal("deleted annotation resurfaced")
	}
}

func TestLegacyUpstreamAnnotations(t *testing.T) {
	var writes int
	h, cookies := cpaManagementTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			writes++
		}
		if r.URL.Path != "/v0/management/config" {
			http.NotFound(w, r)
			return
		}
		writeTestJSON(t, w, map[string]any{"gemini-api-key": []any{map[string]any{"api-key": "gemini", "prefix": "stable"}}})
	}))
	var list struct {
		Sections map[string][]map[string]any `json:"sections"`
		Revision string                      `json:"revision"`
	}
	requestJSON(t, h, "GET", "/api/upstreams", nil, cookies, &list)
	rev := list.Revision
	requestJSON(t, h, "PATCH", "/api/upstreams/gemini-api-key", map[string]any{"revision": rev, "index": 0, "previous": map[string]string{}, "value": map[string]string{"display_name": "Gemini 2"}}, cookies, nil)
	requestJSON(t, h, "GET", "/api/upstreams", nil, cookies, &list)
	row := list.Sections["gemini-api-key"][0]
	if list.Revision != rev || row["prefix"] != "stable" || row["_helper"] == nil || writes != 0 {
		t.Fatal("legacy labels changed config")
	}
}

func TestPostgresUpstreamAnnotations(t *testing.T) {
	t.Setenv("CPA_HELPER_DATABASE_URL", isolatedAccessPostgres(t))
	TestUpstreamAnnotations(t)
}
