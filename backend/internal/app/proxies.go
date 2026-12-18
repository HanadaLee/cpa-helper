package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type proxyAssociatedResource struct {
	Name   string `json:"name"`
	Detail string `json:"detail"`
}

type proxyServer struct {
	ID        int64                     `json:"id"`
	Name      string                    `json:"name"`
	URL       string                    `json:"url"`
	CreatedAt string                    `json:"created_at"`
	Accounts  []proxyAssociatedResource `json:"accounts"`
	Upstreams []proxyAssociatedResource `json:"upstreams"`
}

type proxyCredentialCache struct {
	mu        sync.Mutex
	signature string
	expires   time.Time
	byName    map[string]string
}

var proxyLatencyTargetURL = "https://www.gstatic.com/generate_204"

const proxyLatencyTimeout = 10 * time.Second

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

func proxyUseRequest(r *http.Request) bool {
	rawID := r.PathValue("id")
	if rawID == "" {
		return r.URL.Path == "/api/proxies" && (r.Method == http.MethodGet || r.Method == http.MethodPost) ||
			r.URL.Path == "/api/proxies/test" && r.Method == http.MethodPost
	}
	return strings.HasSuffix(r.URL.Path, "/test") && r.Method == http.MethodPost
}

func proxyViewRequest(r *http.Request) bool {
	rawID := r.PathValue("id")
	if rawID == "" {
		return r.URL.Path == "/api/proxies/global" && r.Method == http.MethodGet ||
			r.URL.Path == "/api/proxies" && r.Method == http.MethodGet ||
			r.URL.Path == "/api/proxies/test" && r.Method == http.MethodPost
	}
	return strings.HasSuffix(r.URL.Path, "/test") && r.Method == http.MethodPost
}

func (a *App) handleProxies(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	user, err := a.readyUser(ctx, r)
	if err != nil {
		return err
	}
	if !user.HasPermission(permissionProxiesManage) &&
		!(user.HasPermission(permissionProxiesView) && proxyViewRequest(r)) &&
		!(user.HasPermission(permissionProxiesUse) && proxyUseRequest(r)) {
		return forbiddenError(permissionRequiredMessage(permissionProxiesManage))
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path == "/api/proxies/global" {
		return a.handleGlobalProxy(w, r, user)
	}
	if r.URL.Path == "/api/proxies/test" {
		if err := requireMethod(r, http.MethodPost); err != nil {
			return err
		}
		var payload struct {
			URL string `json:"url"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			return validationError("代理参数无效")
		}
		latency, err := testProxyLatency(ctx, strings.TrimSpace(payload.URL))
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]any{"latency_ms": latency, "target": proxyLatencyTargetURL})
		return nil
	}
	rawID := r.PathValue("id")
	id, err := strconv.ParseInt(rawID, 10, 64)
	if rawID != "" && (err != nil || id < 1) {
		return validationError("代理编号无效")
	}
	var item proxyServer
	oldURL := ""
	switch {
	case strings.HasSuffix(r.URL.Path, "/test") && id > 0:
		if err := requireMethod(r, http.MethodPost); err != nil {
			return err
		}
		var rawURL string
		if err := a.db.QueryRowContext(ctx, `SELECT url FROM proxy_servers WHERE id = ?`, id).Scan(&rawURL); err != nil {
			return notFoundError("代理不存在")
		}
		latency, err := testProxyLatency(ctx, rawURL)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]any{"latency_ms": latency, "target": proxyLatencyTargetURL})
		return nil
	case r.Method == http.MethodGet && rawID == "":
		rows, err := a.db.QueryContext(ctx, `SELECT id,name,url,created_at FROM proxy_servers ORDER BY id DESC`)
		if err != nil {
			return err
		}
		defer rows.Close()
		items := []proxyServer{}
		for rows.Next() {
			if err := rows.Scan(&item.ID, &item.Name, &item.URL, &item.CreatedAt); err != nil {
				return err
			}
			item.Accounts = []proxyAssociatedResource{}
			item.Upstreams = []proxyAssociatedResource{}
			items = append(items, item)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		accounts, upstreams := a.collectProxyAssociations(ctx)
		for index := range items {
			url := strings.TrimSpace(items[index].URL)
			if values := accounts[url]; len(values) > 0 {
				items[index].Accounts = values
			}
			if values := upstreams[url]; len(values) > 0 {
				items[index].Upstreams = values
			}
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
		if r.Method == http.MethodPut {
			if err := a.db.QueryRowContext(ctx, `SELECT url FROM proxy_servers WHERE id = ?`, id).Scan(&oldURL); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return notFoundError("代理不存在")
				}
				return err
			}
			if oldURL != item.URL {
				var conflictID int64
				err := a.db.QueryRowContext(ctx, `SELECT id FROM proxy_servers WHERE url = ? AND id <> ?`, item.URL, id).Scan(&conflictID)
				if err == nil {
					return conflictError("该代理地址已存在")
				}
				if !errors.Is(err, sql.ErrNoRows) {
					return err
				}
			}
		}
	case r.Method == http.MethodDelete && id > 0:
		if err := a.db.QueryRowContext(ctx, `SELECT url FROM proxy_servers WHERE id = ?`, id).Scan(&oldURL); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return notFoundError("代理不存在")
			}
			return err
		}
	default:
		return methodNotAllowed()
	}
	if r.Method == http.MethodPut || r.Method == http.MethodDelete {
		nextURL := item.URL
		if r.Method == http.MethodDelete {
			nextURL = ""
		}
		if oldURL != "" && oldURL != nextURL {
			cfg, err := a.loadConfig(ctx)
			if err != nil {
				return err
			}
			if err := a.rewriteProxyReferences(ctx, cfg, oldURL, nextURL); err != nil {
				return err
			}
		}
	}
	now := dbTime(time.Now())
	query := `INSERT INTO proxy_servers(name,url,created_at) VALUES (?,?,?)`
	args := []any{item.Name, item.URL, now}
	if r.Method == http.MethodPut {
		query = `UPDATE proxy_servers SET name=?,url=? WHERE id=?`
		args = []any{item.Name, item.URL, id}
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

func (a *App) handleGlobalProxy(w http.ResponseWriter, r *http.Request, user *AuthUser) error {
	cfg, err := a.loadConfig(r.Context())
	if err != nil {
		return err
	}
	timeout := time.Duration(cfg.CodexKeeper.CPATimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	path := "/v8/management/config/requests/proxy-url"
	switch r.Method {
	case http.MethodGet:
		response, payload, err := a.keeperRawRequest(r.Context(), cfg, http.MethodGet, path, nil, nil, "", timeout, cpaConfigMaxBytes)
		if err != nil {
			return err
		}
		if response != nil && response.StatusCode == http.StatusNotFound {
			return notFoundError("当前 CPA 版本不支持全局代理接口")
		}
		var current string
		if string(payload) != "null" && strings.TrimSpace(string(payload)) != "" {
			if err := json.Unmarshal(payload, &current); err != nil {
				return validationError("CPA 全局代理配置响应格式无效")
			}
		}
		writeJSON(w, http.StatusOK, map[string]string{"url": strings.TrimSpace(current)})
		return nil
	case http.MethodPut:
		if !user.HasPermission(permissionProxiesManage) {
			return forbiddenError(permissionRequiredMessage(permissionProxiesManage))
		}
		var payload struct {
			URL         string  `json:"url"`
			ExpectedURL *string `json:"expected_url"`
		}
		if err := decodeJSON(r, &payload); err != nil {
			return validationError("全局代理参数无效")
		}
		newURL := strings.TrimSpace(payload.URL)
		if newURL != "" && !validProxyServer(newURL) {
			return validationError("代理服务器地址格式无效")
		}
		response, currentPayload, err := a.keeperRawRequest(r.Context(), cfg, http.MethodGet, path, nil, nil, "", timeout, cpaConfigMaxBytes)
		if err != nil {
			return err
		}
		if response != nil && response.StatusCode == http.StatusNotFound {
			return notFoundError("当前 CPA 版本不支持全局代理接口")
		}
		revision := cpaConfigRevisionFromETag(response.Header.Get("ETag"))
		if revision == "" {
			return validationError("CPA V8 配置响应缺少有效版本，请检查 CPA Core 或反向代理配置")
		}
		var current string
		if string(currentPayload) != "null" && strings.TrimSpace(string(currentPayload)) != "" {
			if err := json.Unmarshal(currentPayload, &current); err != nil {
				return validationError("CPA 全局代理配置响应格式无效")
			}
		}
		current = strings.TrimSpace(current)
		if payload.ExpectedURL != nil && current != strings.TrimSpace(*payload.ExpectedURL) {
			return conflictError("全局代理已变化，请重新确认")
		}
		body, _ := json.Marshal(newURL)
		response, _, err = a.keeperRawRequest(r.Context(), cfg, http.MethodPut, path, nil, body, "application/json", timeout, cpaConfigMaxBytes, http.Header{"If-Match": {revision}})
		if response != nil && (response.StatusCode == http.StatusPreconditionFailed || response.StatusCode == http.StatusPreconditionRequired) {
			return conflictError("CPA 配置已被修改，请刷新后重试")
		}
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, map[string]string{"url": newURL})
		return nil
	default:
		return methodNotAllowed()
	}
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
		now := dbTime(time.Now())
		batchArgs := append(append([]any(nil), batch...), now)
		query := `WITH discovered(url) AS (VALUES ` + strings.TrimSuffix(strings.Repeat("(?),", len(batch)), ",") + `)
            INSERT INTO proxy_servers(url, created_at) SELECT url, ? FROM discovered
            WHERE NOT EXISTS (SELECT 1 FROM proxy_servers p WHERE p.url=discovered.url)
            ON CONFLICT(url) DO NOTHING`
		if _, err := a.db.ExecContext(ctx, query, batchArgs...); err != nil {
			log.Print("proxy discovery failed; catalog may be incomplete")
			return
		}
	}
}

func (a *App) collectProxyAssociations(ctx context.Context) (map[string][]proxyAssociatedResource, map[string][]proxyAssociatedResource) {
	accounts := map[string][]proxyAssociatedResource{}
	upstreams := map[string][]proxyAssociatedResource{}
	cfg, err := a.loadConfig(ctx)
	if err != nil {
		return accounts, upstreams
	}
	globalProxy, _ := a.readGlobalProxyReference(ctx, cfg)
	if groups, _, loadErr := a.loadResourceGroupUpstreamConfig(ctx, cfg); loadErr == nil {
		if inventory, inventoryErr := inventoryResourceGroupsUpstreams(groups); inventoryErr == nil {
			seen := map[string]bool{}
			for _, entry := range inventory {
				proxyURL := effectiveProxyBucket(entry.proxyURL, globalProxy)
				if proxyURL == "" {
					continue
				}
				name := entry.GroupName
				if name == "" {
					name = entry.Section
				}
				detailParts := []string{entry.Section}
				if entry.KeyHint != "" {
					detailParts = append(detailParts, entry.KeyHint)
				}
				if entry.CredentialID != "" {
					detailParts = append(detailParts, entry.CredentialID)
				}
				detail := strings.Join(detailParts, " · ")
				key := proxyURL + "\x00" + name + "\x00" + detail
				if seen[key] {
					continue
				}
				seen[key] = true
				upstreams[proxyURL] = append(upstreams[proxyURL], proxyAssociatedResource{Name: name, Detail: detail})
			}
		}
	}
	if files, filesErr := a.listKeeperRemoteAuthFiles(ctx, cfg); filesErr == nil {
		grouped := keeperRemoteAuthFilesByName(files)
		proxyByName := a.proxyCredentialMap(ctx, cfg, files, false)
		for name, file := range grouped {
			proxyURL := effectiveProxyBucket(proxyByName[name], globalProxy)
			if proxyURL == "" {
				continue
			}
			detailParts := []string{}
			if provider := keeperCredentialProvider(file); provider != "" && provider != "unknown" {
				detailParts = append(detailParts, provider)
			}
			if email := keeperString(file["email"]); email != "" {
				detailParts = append(detailParts, email)
			}
			accounts[proxyURL] = append(accounts[proxyURL], proxyAssociatedResource{Name: name, Detail: strings.Join(detailParts, " · ")})
		}
	}
	for key := range accounts {
		sortProxyAssociations(accounts[key])
	}
	for key := range upstreams {
		sortProxyAssociations(upstreams[key])
	}
	return accounts, upstreams
}

func effectiveProxyBucket(explicitProxy, globalProxy string) string {
	explicitProxy = strings.TrimSpace(explicitProxy)
	if strings.EqualFold(explicitProxy, "direct") {
		return ""
	}
	if explicitProxy != "" {
		return explicitProxy
	}
	return strings.TrimSpace(globalProxy)
}

func proxyCredentialListSignature(files []map[string]any) string {
	grouped := keeperRemoteAuthFilesByName(files)
	parts := make([]string, 0, len(grouped))
	for name, file := range grouped {
		updated := keeperString(firstKeeperValue(file["updated_at"], file["modtime"], file["last_refresh"]))
		parts = append(parts, name+"|"+updated+"|"+fmt.Sprint(file["size"]))
	}
	sort.Strings(parts)
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:])
}

func (a *App) invalidateProxyCredentialCache() {
	a.proxyCredentials.mu.Lock()
	a.proxyCredentials.signature = ""
	a.proxyCredentials.expires = time.Time{}
	a.proxyCredentials.byName = nil
	a.proxyCredentials.mu.Unlock()
}

func (a *App) proxyCredentialMap(ctx context.Context, cfg AppConfig, files []map[string]any, force bool) map[string]string {
	signature := proxyCredentialListSignature(files)
	if !force {
		a.proxyCredentials.mu.Lock()
		if a.proxyCredentials.byName != nil && a.proxyCredentials.signature == signature && time.Now().Before(a.proxyCredentials.expires) {
			cached := a.proxyCredentials.byName
			a.proxyCredentials.mu.Unlock()
			return cached
		}
		a.proxyCredentials.mu.Unlock()
	}
	grouped := keeperRemoteAuthFilesByName(files)
	names := make([]string, 0, len(grouped))
	for name := range grouped {
		names = append(names, name)
	}
	sort.Strings(names)

	result := map[string]string{}
	var resultMu sync.Mutex
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for _, name := range names {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(name string) {
			defer wg.Done()
			defer func() { <-sem }()
			payload, err := a.downloadKeeperRemoteAuthFile(ctx, cfg, name)
			if err != nil || len(payload) == 0 {
				return
			}
			var document map[string]any
			if json.Unmarshal(payload, &document) != nil {
				return
			}
			proxyURL := strings.TrimSpace(keeperString(firstKeeperValue(document["proxy_url"], document["proxy-url"])))
			if proxyURL == "" {
				return
			}
			resultMu.Lock()
			result[name] = proxyURL
			resultMu.Unlock()
		}(name)
	}
	wg.Wait()

	a.proxyCredentials.mu.Lock()
	a.proxyCredentials.signature = signature
	a.proxyCredentials.expires = time.Now().Add(30 * time.Second)
	a.proxyCredentials.byName = result
	a.proxyCredentials.mu.Unlock()
	return result
}

func (a *App) readGlobalProxyReference(ctx context.Context, cfg AppConfig) (string, error) {
	timeout := time.Duration(cfg.CodexKeeper.CPATimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	response, payload, err := a.keeperRawRequest(ctx, cfg, http.MethodGet, "/v8/management/config/requests/proxy-url", nil, nil, "", timeout, cpaConfigMaxBytes)
	if response != nil && response.StatusCode == http.StatusNotFound {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if string(payload) == "null" {
		return "", nil
	}
	var current string
	if err := json.Unmarshal(payload, &current); err != nil {
		return "", err
	}
	return strings.TrimSpace(current), nil
}

func sortProxyAssociations(items []proxyAssociatedResource) {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Name == items[j].Name {
			return items[i].Detail < items[j].Detail
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})
}

func testProxyLatency(ctx context.Context, rawURL string) (int64, error) {
	rawURL = strings.TrimSpace(rawURL)
	if !validProxyServer(rawURL) {
		return 0, validationError("请填写有效的 HTTP、HTTPS、SOCKS5 或 SOCKS5H 代理地址")
	}
	proxyURL, err := url.Parse(rawURL)
	if err != nil {
		return 0, validationError("代理地址无效")
	}
	transport := &http.Transport{
		Proxy:                 http.ProxyURL(proxyURL),
		DialContext:           (&net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   8 * time.Second,
		ResponseHeaderTimeout: 8 * time.Second,
		ForceAttemptHTTP2:     true,
		DisableKeepAlives:     true,
	}
	defer transport.CloseIdleConnections()
	requestCtx, cancel := context.WithTimeout(ctx, proxyLatencyTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, proxyLatencyTargetURL, nil)
	if err != nil {
		return 0, validationError("无法创建代理测试请求")
	}
	client := &http.Client{Transport: transport, Timeout: proxyLatencyTimeout}
	started := time.Now()
	response, err := client.Do(request)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return 0, appError("proxy_test_failed", http.StatusBadGateway, "代理延迟测试超时")
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return 0, appError("proxy_test_failed", http.StatusBadGateway, "代理延迟测试超时")
		}
		return 0, appError("proxy_test_failed", http.StatusBadGateway, "代理连接失败，请检查代理地址、认证和网络")
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	_ = response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return 0, appError("proxy_test_failed", http.StatusBadGateway, "代理测试目标返回 HTTP "+strconv.Itoa(response.StatusCode))
	}
	return time.Since(started).Milliseconds(), nil
}

func (a *App) rewriteProxyReferences(ctx context.Context, cfg AppConfig, oldURL, newURL string) error {
	if err := a.rewriteUpstreamProxyReferences(ctx, cfg, oldURL, newURL); err != nil {
		return err
	}
	if err := a.rewriteGlobalProxyReference(ctx, cfg, oldURL, newURL); err != nil {
		return err
	}
	return a.rewriteCredentialProxyReferences(ctx, cfg, oldURL, newURL)
}

func (a *App) rewriteUpstreamProxyReferences(ctx context.Context, cfg AppConfig, oldURL, newURL string) error {
	for attempt := 0; attempt < 3; attempt++ {
		groups, revision, err := a.loadResourceGroupUpstreamConfig(ctx, cfg)
		if err != nil {
			return err
		}
		changed := false
		for _, family := range groups {
			for _, group := range family {
				if strings.TrimSpace(keeperString(group["proxy-url"])) == oldURL {
					group["proxy-url"] = newURL
					changed = true
				}
				for _, key := range inventoryUpstreamKeys(group) {
					if strings.TrimSpace(keeperString(key["proxy-url"])) == oldURL {
						key["proxy-url"] = newURL
						changed = true
					}
				}
			}
		}
		if !changed {
			return nil
		}
		if err := a.putResourceGroupUpstreamConfig(ctx, cfg, groups, revision); err != nil {
			if errors.Is(err, errResourceGroupRevisionConflict) {
				continue
			}
			return err
		}
		return nil
	}
	return conflictError("CPA 上游配置正在被修改，请刷新后重试")
}

func (a *App) rewriteGlobalProxyReference(ctx context.Context, cfg AppConfig, oldURL, newURL string) error {
	timeout := time.Duration(cfg.CodexKeeper.CPATimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	path := "/v8/management/config/requests/proxy-url"
	for attempt := 0; attempt < 3; attempt++ {
		response, payload, err := a.keeperRawRequest(ctx, cfg, http.MethodGet, path, nil, nil, "", timeout, cpaConfigMaxBytes)
		if response != nil && response.StatusCode == http.StatusNotFound {
			return nil
		}
		if err != nil {
			return err
		}
		revision := cpaConfigRevisionFromETag(response.Header.Get("ETag"))
		if revision == "" {
			return validationError("CPA V8 配置响应缺少有效版本，请检查 CPA Core 或反向代理配置")
		}
		var current string
		if string(payload) != "null" {
			if err := json.Unmarshal(payload, &current); err != nil {
				return validationError("CPA 全局代理配置响应格式无效")
			}
		}
		if strings.TrimSpace(current) != oldURL {
			return nil
		}
		body, _ := json.Marshal(newURL)
		response, _, err = a.keeperRawRequest(ctx, cfg, http.MethodPut, path, nil, body, "application/json", timeout, cpaConfigMaxBytes, http.Header{"If-Match": {revision}})
		if response != nil && (response.StatusCode == http.StatusPreconditionFailed || response.StatusCode == http.StatusPreconditionRequired) {
			continue
		}
		return err
	}
	return conflictError("CPA 配置正在被修改，请刷新后重试")
}

func (a *App) rewriteCredentialProxyReferences(ctx context.Context, cfg AppConfig, oldURL, newURL string) error {
	files, err := a.listKeeperRemoteAuthFiles(ctx, cfg)
	if err != nil {
		return err
	}
	grouped := keeperRemoteAuthFilesByName(files)
	proxyByName := a.proxyCredentialMap(ctx, cfg, files, true)
	defer a.invalidateProxyCredentialCache()
	names := make([]string, 0, len(grouped))
	for name := range grouped {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if proxyByName[name] != oldURL {
			continue
		}
		payload := map[string]any{"name": name, "proxy_url": newURL}
		if _, _, err := a.keeperRequest(
			ctx,
			cfg,
			http.MethodPatch,
			"/v0/management/auth-files/fields",
			nil,
			payload,
			time.Duration(cfg.CodexKeeper.CPATimeoutSeconds)*time.Second,
		); err != nil {
			return err
		}
	}
	return nil
}
