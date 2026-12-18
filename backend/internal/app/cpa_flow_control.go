package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

const cpaFlowControlMaxBytes = 4 << 20

type cpaFlowControlUpdatePayload struct {
	Policy   json.RawMessage `json:"policy"`
	Revision string          `json:"revision"`
}

func (a *App) handleCPAFlowControl(w http.ResponseWriter, r *http.Request) error {
	if _, err := a.permissionUser(r.Context(), r, permissionFlowControlManage); err != nil {
		return err
	}
	cfg, err := a.loadConfig(r.Context())
	if err != nil {
		return err
	}
	timeout := time.Duration(cfg.CodexKeeper.CPATimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	w.Header().Set("Cache-Control", "no-store")

	path := strings.TrimSuffix(r.URL.Path, "/")
	switch path {
	case "/api/settings/cpa-flow-control":
		switch r.Method {
		case http.MethodGet:
			status, err := a.readCPAFlowControlStatus(r.Context(), cfg, timeout)
			if err != nil {
				return err
			}
			writeJSON(w, http.StatusOK, status)
			return nil
		case http.MethodPut:
			return a.updateCPAFlowControlPolicy(w, r, cfg, timeout)
		default:
			return methodNotAllowed()
		}
	case "/api/settings/cpa-flow-control/preview", "/api/settings/cpa-flow-control/migration-preview":
		if r.Method != http.MethodPost {
			return methodNotAllowed()
		}
		body, err := readLimitedRequestBody(r, cpaFlowControlMaxBytes)
		if err != nil {
			return err
		}
		if len(strings.TrimSpace(string(body))) == 0 {
			return validationError("CPA 流控请求内容不能为空")
		}
		var decoded any
		if err := json.Unmarshal(body, &decoded); err != nil {
			return validationError("CPA 流控请求不是有效 JSON")
		}
		corePath := "/v0/management/flow-control" + strings.TrimPrefix(path, "/api/settings/cpa-flow-control")
		response, payload, err := a.keeperRawRequest(
			r.Context(), cfg, http.MethodPost, corePath,
			nil, body, "application/json", timeout, cpaFlowControlMaxBytes,
		)
		if response != nil && response.StatusCode == http.StatusNotFound {
			return notFoundError("当前 CPA Core 不支持流控配置")
		}
		if err != nil {
			if message := cpaFlowControlErrorMessage(payload); message != "" {
				return validationError("CPA 流控配置校验失败：" + message)
			}
			return err
		}
		var value any
		if err := json.Unmarshal(payload, &value); err != nil {
			return validationError("CPA 流控响应不是有效 JSON")
		}
		writeJSON(w, http.StatusOK, value)
		return nil
	default:
		return notFoundError("CPA 流控接口不存在")
	}
}

func (a *App) readCPAFlowControlStatus(ctx context.Context, cfg AppConfig, timeout time.Duration) (map[string]any, error) {
	response, payload, err := a.keeperRawRequest(
		ctx, cfg, http.MethodGet, "/v0/management/flow-control",
		nil, nil, "", timeout, cpaFlowControlMaxBytes,
	)
	if response != nil && response.StatusCode == http.StatusNotFound {
		return map[string]any{
			"schema-version":  0,
			"supported":       false,
			"unavailable":     true,
			"legacy-policy":   false,
			"write-supported": false,
		}, nil
	}
	if err != nil {
		return nil, err
	}
	var status map[string]any
	if err := json.Unmarshal(payload, &status); err != nil || status == nil {
		return nil, validationError("CPA 流控状态响应不是有效 JSON")
	}
	status["write-supported"] = false
	if status["supported"] != true {
		return status, nil
	}
	// The status API returns a typed view and drops unknown policy fields. Read
	// the exact flow-control mapping and its config revision from the V8 config
	// API so the editor preserves unknown fields and can write with If-Match.
	policy, revision, ok := a.readCPAFlowControlDraft(ctx, cfg, timeout)
	if ok {
		status["configured-policy"] = policy
		status["policy_revision"] = revision
		status["write-supported"] = true
	}
	return status, nil
}

func (a *App) readCPAFlowControlDraft(ctx context.Context, cfg AppConfig, timeout time.Duration) (json.RawMessage, string, bool) {
	response, payload, err := a.keeperRawRequest(
		ctx, cfg, http.MethodGet, "/v8/management/config/flow-control",
		nil, nil, "", timeout, cpaFlowControlMaxBytes,
	)
	if err == nil && response != nil {
		revision := cpaConfigRevisionFromETag(response.Header.Get("ETag"))
		policy := bytes.TrimSpace(payload)
		if revision != "" && isJSONObject(policy) {
			return append(json.RawMessage(nil), policy...), revision, true
		}
	}
	if response == nil || response.StatusCode != http.StatusNotFound {
		return nil, "", false
	}

	// A supported Core can omit flow-control until the first save. Read the
	// V8 YAML endpoint only to obtain the current config revision; the new
	// section starts as an empty object in that case.
	response, payload, err = a.keeperRawRequest(
		ctx, cfg, http.MethodGet, "/v8/management/config.yaml",
		nil, nil, "", timeout, cpaConfigMaxBytes,
	)
	if err != nil || response == nil {
		return nil, "", false
	}
	revision := cpaConfigRevisionFromETag(response.Header.Get("ETag"))
	if revision == "" {
		return nil, "", false
	}
	return json.RawMessage(`{}`), revision, true
}

func (a *App) updateCPAFlowControlPolicy(w http.ResponseWriter, r *http.Request, cfg AppConfig, timeout time.Duration) error {
	body, err := readLimitedRequestBody(r, cpaFlowControlMaxBytes)
	if err != nil {
		return err
	}
	var payload cpaFlowControlUpdatePayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return validationError("流控配置请求不是有效 JSON")
	}
	policy := bytes.TrimSpace(payload.Policy)
	if !isJSONObject(policy) {
		return validationError("流控配置必须是 JSON 对象")
	}
	revision := strings.TrimSpace(payload.Revision)
	if !strongCPAConfigRevision(revision) {
		return conflictError("CPA 配置版本缺失，请重新加载后再保存")
	}
	response, responseBody, err := a.keeperRawRequest(
		r.Context(), cfg, http.MethodPut, "/v8/management/config/flow-control",
		nil, policy, "application/json", timeout, cpaFlowControlMaxBytes,
		http.Header{"If-Match": {revision}},
	)
	if response != nil && response.StatusCode == http.StatusNotFound {
		return notFoundError("当前 CPA Core 不支持独立流控配置接口")
	}
	if response != nil && (response.StatusCode == http.StatusPreconditionFailed || response.StatusCode == http.StatusPreconditionRequired) {
		return conflictError("CPA 配置已被修改，请重新加载后再保存")
	}
	if err != nil {
		if response != nil && (response.StatusCode == http.StatusBadRequest || response.StatusCode == http.StatusUnprocessableEntity) {
			if message := cpaFlowControlErrorMessage(responseBody); message != "" {
				return validationError("CPA 流控配置校验失败：" + message)
			}
		}
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"saved": true})
	return nil
}

func isJSONObject(payload []byte) bool {
	payload = bytes.TrimSpace(payload)
	if len(payload) == 0 || payload[0] != '{' || !json.Valid(payload) {
		return false
	}
	var object map[string]json.RawMessage
	return json.Unmarshal(payload, &object) == nil && object != nil
}

func readLimitedRequestBody(r *http.Request, limit int64) ([]byte, error) {
	defer r.Body.Close()
	body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil || int64(len(body)) > limit {
		return nil, validationError("请求体超过大小限制")
	}
	return body, nil
}

func cpaFlowControlErrorMessage(payload []byte) string {
	var body struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(payload, &body) != nil {
		return trimFlowControlError(string(payload))
	}
	for _, value := range []string{body.Message, body.Error} {
		if trimmed := trimFlowControlError(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func trimFlowControlError(value string) string {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) > 512 {
		trimmed = trimmed[:512]
	}
	return trimmed
}
