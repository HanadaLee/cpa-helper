package app

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

const cpaFlowControlMaxBytes = 4 << 20

func (a *App) handleCPAFlowControl(w http.ResponseWriter, r *http.Request) error {
	if _, err := a.permissionUser(r.Context(), r, permissionSettingsManage); err != nil {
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
		if r.Method != http.MethodGet {
			return methodNotAllowed()
		}
		response, payload, err := a.keeperRawRequest(
			r.Context(), cfg, http.MethodGet, "/v0/management/flow-control",
			nil, nil, "", timeout, cpaFlowControlMaxBytes,
		)
		if response != nil && response.StatusCode == http.StatusNotFound {
			writeJSON(w, http.StatusOK, map[string]any{
				"schema-version": 0,
				"supported":      false,
				"unavailable":    true,
				"legacy-policy":  false,
			})
			return nil
		}
		if err != nil {
			return err
		}
		var value any
		if err := json.Unmarshal(payload, &value); err != nil {
			return validationError("CPA 流控状态响应不是有效 JSON")
		}
		writeJSON(w, http.StatusOK, value)
		return nil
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
