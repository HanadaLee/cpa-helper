package app

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type proxyServer struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

func validProxyServer(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return false
	}
	if u.Port() != "" {
		port, err := strconv.Atoi(u.Port())
		if err != nil || port < 1 || port > 65535 {
			return false
		}
	}
	switch u.Scheme {
	case "http", "https":
		return true
	case "socks5", "socks5h":
		return u.Port() != ""
	}
	return false
}

func (a *App) handleProxies(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	if _, err := a.adminUser(ctx, r); err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	rawID := r.PathValue("id")
	id, err := strconv.ParseInt(rawID, 10, 64)
	if rawID != "" && (err != nil || id < 1) {
		return validationError("代理编号无效")
	}
	var item proxyServer
	switch {
	case r.Method == http.MethodGet && rawID == "":
		rows, err := a.db.QueryContext(ctx, `SELECT id,name,url FROM proxy_servers ORDER BY id DESC`)
		if err != nil {
			return err
		}
		defer rows.Close()
		items := []proxyServer{}
		for rows.Next() {
			if err := rows.Scan(&item.ID, &item.Name, &item.URL); err != nil {
				return err
			}
			items = append(items, item)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
		return nil
	case r.Method == http.MethodPost && rawID == "", r.Method == http.MethodPut && id > 0:
		if err := decodeJSON(r, &item); err != nil {
			return validationError("代理参数无效")
		}
		item.Name = strings.TrimSpace(item.Name)
		item.URL = strings.TrimSpace(item.URL)
		if !validProxyServer(item.URL) {
			return validationError("请填写有效的 HTTP、HTTPS、SOCKS5 或 SOCKS5H 代理地址")
		}
		if len([]rune(item.Name)) > 128 {
			return validationError("代理名称过长")
		}
	case r.Method == http.MethodDelete && id > 0:
	default:
		return methodNotAllowed()
	}
	query := `INSERT INTO proxy_servers(name,url) VALUES (?,?)`
	args := []any{item.Name, item.URL}
	if r.Method == http.MethodPut {
		query = `UPDATE proxy_servers SET name=?,url=? WHERE id=?`
		args = append(args, id)
	}
	if r.Method == http.MethodDelete {
		query = `DELETE FROM proxy_servers WHERE id=?`
		args = []any{id}
	}
	result, err := a.db.ExecContext(ctx, query, args...)
	if err != nil && isUniqueConstraintError(err) {
		return conflictError("该代理地址已存在")
	}
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return notFoundError("代理不存在")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Only inspect known proxy fields, never arbitrary headers or model metadata.
func (a *App) rememberProxies(ctx context.Context, sources ...any) {
	unique := map[string]bool{}
	var collect func(any)
	collect = func(source any) {
		switch v := source.(type) {
		case string:
			if raw := strings.TrimSpace(v); raw != "" && validProxyServer(raw) {
				unique[raw] = true
			}
		case []map[string]any:
			for _, item := range v {
				collect(item)
			}
		case []any:
			for _, item := range v {
				if row, ok := item.(map[string]any); ok {
					collect(row)
				}
			}
		case map[string]any:
			for _, key := range []string{"proxy-url", "proxy_url"} {
				if raw, ok := v[key].(string); ok {
					collect(raw)
				}
			}
			for _, key := range []string{"keys", "api-key-entries"} {
				if entries, ok := v[key].([]any); ok {
					collect(entries)
				}
			}
		}
	}
	for _, source := range sources {
		collect(source)
	}
	args := make([]any, 0, len(unique))
	for raw := range unique {
		args = append(args, raw)
	}
	for len(args) > 0 {
		batch := args[:min(200, len(args))]
		args = args[len(batch):]
		query := `WITH discovered(url) AS (VALUES ` + strings.TrimSuffix(strings.Repeat("(?),", len(batch)), ",") + `)
            INSERT INTO proxy_servers(url) SELECT url FROM discovered
            WHERE NOT EXISTS (SELECT 1 FROM proxy_servers p WHERE p.url=discovered.url)
            ON CONFLICT(url) DO NOTHING`
		if _, err := a.db.ExecContext(ctx, query, batch...); err != nil {
			log.Print("proxy discovery failed; catalog may be incomplete")
			return
		}
	}
}
