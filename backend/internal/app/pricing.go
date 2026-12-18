package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"cpa-helper/backend/internal/platform/database"
)

const defaultModelsDevPricingURL = "https://models.dev/api.json"
const modelBillingUnitToken = "token"
const modelBillingUnitRequest = "request"

type ModelPrice struct {
	ID                                        int        `json:"id"`
	Provider                                  string     `json:"provider"`
	Model                                     string     `json:"model"`
	InputUSDPerMillion                        float64    `json:"input_usd_per_million"`
	OutputUSDPerMillion                       float64    `json:"output_usd_per_million"`
	CacheReadUSDPerMillion                    float64    `json:"cache_read_usd_per_million"`
	CacheCreationUSDPerMillion                float64    `json:"cache_creation_usd_per_million"`
	RequestUSD                                *float64   `json:"request_usd"`
	QuotaMultiplier                           *float64   `json:"quota_multiplier"`
	FastEnabled                               bool       `json:"fast_enabled"`
	UltraFastEnabled                          bool       `json:"ultrafast_enabled"`
	FastMultiplier                            float64    `json:"fast_multiplier"`
	UltraFastMultiplier                       float64    `json:"ultrafast_multiplier"`
	LongContextEnabled                        bool       `json:"long_context_enabled"`
	LongContextThresholdTokens                int        `json:"long_context_threshold_tokens"`
	LongContextInputUSDPerMillion             float64    `json:"long_context_input_usd_per_million"`
	LongContextOutputUSDPerMillion            float64    `json:"long_context_output_usd_per_million"`
	LongContextCacheReadUSDPerMillion         float64    `json:"long_context_cache_read_usd_per_million"`
	LongContextCacheCreationUSDPerMillion     float64    `json:"long_context_cache_creation_usd_per_million"`
	LongContextFastUnsupported                bool       `json:"long_context_fast_unsupported"`
	LongContextUltraFastUnsupported           bool       `json:"long_context_ultrafast_unsupported"`
	OffPeakEnabled                            bool       `json:"off_peak_enabled"`
	PeakInputUSDPerMillion                    float64    `json:"peak_input_usd_per_million"`
	PeakOutputUSDPerMillion                   float64    `json:"peak_output_usd_per_million"`
	PeakCacheReadUSDPerMillion                float64    `json:"peak_cache_read_usd_per_million"`
	PeakCacheCreationUSDPerMillion            float64    `json:"peak_cache_creation_usd_per_million"`
	PeakRequestUSD                            *float64   `json:"peak_request_usd"`
	LongContextPeakInputUSDPerMillion         float64    `json:"long_context_peak_input_usd_per_million"`
	LongContextPeakOutputUSDPerMillion        float64    `json:"long_context_peak_output_usd_per_million"`
	LongContextPeakCacheReadUSDPerMillion     float64    `json:"long_context_peak_cache_read_usd_per_million"`
	LongContextPeakCacheCreationUSDPerMillion float64    `json:"long_context_peak_cache_creation_usd_per_million"`
	BillingUnit                               string     `json:"billing_unit"`
	Source                                    string     `json:"source"`
	SourceModel                               *string    `json:"source_model"`
	AutoSynced                                bool       `json:"auto_synced"`
	LastSyncedAt                              *time.Time `json:"last_synced_at"`
	UpdatedAt                                 time.Time  `json:"updated_at"`
	calendar                                  *pricingCalendar
}

type modelPricePayload struct {
	Provider                                  string   `json:"provider"`
	Model                                     string   `json:"model"`
	InputUSDPerMillion                        float64  `json:"input_usd_per_million"`
	OutputUSDPerMillion                       float64  `json:"output_usd_per_million"`
	CacheReadUSDPerMillion                    float64  `json:"cache_read_usd_per_million"`
	CacheCreationUSDPerMillion                float64  `json:"cache_creation_usd_per_million"`
	RequestUSD                                *float64 `json:"request_usd"`
	QuotaMultiplier                           *float64 `json:"quota_multiplier"`
	FastEnabled                               bool     `json:"fast_enabled"`
	UltraFastEnabled                          bool     `json:"ultrafast_enabled"`
	FastMultiplier                            *float64 `json:"fast_multiplier"`
	UltraFastMultiplier                       *float64 `json:"ultrafast_multiplier"`
	LongContextEnabled                        bool     `json:"long_context_enabled"`
	LongContextThresholdTokens                int      `json:"long_context_threshold_tokens"`
	LongContextInputUSDPerMillion             float64  `json:"long_context_input_usd_per_million"`
	LongContextOutputUSDPerMillion            float64  `json:"long_context_output_usd_per_million"`
	LongContextCacheReadUSDPerMillion         float64  `json:"long_context_cache_read_usd_per_million"`
	LongContextCacheCreationUSDPerMillion     float64  `json:"long_context_cache_creation_usd_per_million"`
	LongContextFastUnsupported                bool     `json:"long_context_fast_unsupported"`
	LongContextUltraFastUnsupported           bool     `json:"long_context_ultrafast_unsupported"`
	OffPeakEnabled                            bool     `json:"off_peak_enabled"`
	PeakInputUSDPerMillion                    float64  `json:"peak_input_usd_per_million"`
	PeakOutputUSDPerMillion                   float64  `json:"peak_output_usd_per_million"`
	PeakCacheReadUSDPerMillion                float64  `json:"peak_cache_read_usd_per_million"`
	PeakCacheCreationUSDPerMillion            float64  `json:"peak_cache_creation_usd_per_million"`
	PeakRequestUSD                            *float64 `json:"peak_request_usd"`
	LongContextPeakInputUSDPerMillion         float64  `json:"long_context_peak_input_usd_per_million"`
	LongContextPeakOutputUSDPerMillion        float64  `json:"long_context_peak_output_usd_per_million"`
	LongContextPeakCacheReadUSDPerMillion     float64  `json:"long_context_peak_cache_read_usd_per_million"`
	LongContextPeakCacheCreationUSDPerMillion float64  `json:"long_context_peak_cache_creation_usd_per_million"`
}

type modelPriceSyncRequest struct {
	SourceURL *string `json:"source_url"`
}

type pricingSyncProxySettingsPayload struct {
	Enabled  *bool   `json:"enabled"`
	ProxyURL *string `json:"proxy_url"`
}

type ModelPriceCatalogItem struct {
	ID                string                 `json:"id"`
	Name              string                 `json:"name"`
	Object            *string                `json:"object"`
	Owner             *string                `json:"owner"`
	Created           *int                   `json:"created"`
	Metadata          map[string]any         `json:"metadata"`
	SuggestedProvider string                 `json:"suggested_provider"`
	Price             *ModelPrice            `json:"price"`
	Sources           []AvailableModelSource `json:"sources"`
}

type ModelPriceCatalogResponse struct {
	HasAPIKeys           bool                     `json:"has_api_keys"`
	APIKeyCount          int                      `json:"api_key_count"`
	QueryableAPIKeyCount int                      `json:"queryable_api_key_count"`
	Models               []ModelPriceCatalogItem  `json:"models"`
	Errors               []AvailableModelKeyError `json:"errors"`
	PricedModels         int                      `json:"priced_models"`
	UnpricedModels       int                      `json:"unpriced_models"`
}

type modelCatalogAPIKey struct {
	UserAPIKey
	UserLabel   string
	QuotaPaused bool
}

func (a *App) handleModelPrices(w http.ResponseWriter, r *http.Request) error {
	switch r.Method {
	case http.MethodGet:
		if _, err := a.permissionUser(r.Context(), r, permissionModelsView); err != nil {
			return err
		}
		prices, err := a.listPrices(r.Context())
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, prices)
		return nil
	case http.MethodPost:
		if _, err := a.permissionUser(r.Context(), r, permissionModelsManage); err != nil {
			return err
		}
		if strings.HasSuffix(r.URL.Path, "/sync/models-dev") {
			return a.handleSyncModelsDevPrices(w, r)
		}
		var payload modelPricePayload
		if err := decodeJSON(r, &payload); err != nil {
			return err
		}
		price, err := a.createPrice(r.Context(), payload)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusCreated, price)
		return nil
	default:
		return methodNotAllowed()
	}
}

func (a *App) handleModelPriceByPath(w http.ResponseWriter, r *http.Request) error {
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/model-prices/"), "/")
	if path == "sync/models-dev" {
		if _, err := a.permissionUser(r.Context(), r, permissionModelsSyncManage); err != nil {
			return err
		}
		if err := requireMethod(r, http.MethodPost); err != nil {
			return err
		}
		return a.handleSyncModelsDevPrices(w, r)
	}
	if path == "sync-proxy" {
		requiredPermission := permissionModelsSyncManage
		if r.Method == http.MethodGet {
			requiredPermission = permissionModelsView
		}
		if _, err := a.permissionUser(r.Context(), r, requiredPermission); err != nil {
			return err
		}
		return a.handlePricingSyncProxySettings(w, r)
	}
	if path == "holiday-calendar" {
		if _, err := a.permissionUser(r.Context(), r, permissionModelsView); err != nil {
			return err
		}
		return a.handlePricingHolidayCalendar(w, r)
	}
	if path == "holiday-calendar/sync" {
		if _, err := a.permissionUser(r.Context(), r, permissionModelsSyncManage); err != nil {
			return err
		}
		return a.handlePricingHolidayCalendarSync(w, r)
	}
	if path == "holiday-calendar/settings" {
		if _, err := a.permissionUser(r.Context(), r, permissionModelsSyncManage); err != nil {
			return err
		}
		return a.handlePricingCalendarSettings(w, r)
	}
	if path == "catalog" {
		if _, err := a.permissionUser(r.Context(), r, permissionModelsView); err != nil {
			return err
		}
		if err := requireMethod(r, http.MethodGet); err != nil {
			return err
		}
		response, err := a.modelPriceCatalog(r.Context())
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, response)
		return nil
	}
	pathParts := strings.Split(path, "/")
	if len(pathParts) == 2 && pathParts[1] == "quota-multiplier" {
		id, err := parseIntPath(pathParts[0])
		if err != nil {
			return err
		}
		return a.handleQuotaMultiplierHistory(w, r, id)
	}
	if _, err := a.permissionUser(r.Context(), r, permissionModelsManage); err != nil {
		return err
	}
	idText := path
	id, err := parseIntPath(idText)
	if err != nil {
		return err
	}
	switch r.Method {
	case http.MethodPut:
		var payload modelPricePayload
		if err := decodeJSON(r, &payload); err != nil {
			return err
		}
		price, err := a.updatePrice(r.Context(), id, payload)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, price)
		return nil
	case http.MethodDelete:
		if err := a.deletePrice(r.Context(), id); err != nil {
			return err
		}
		writeNoContent(w)
		return nil
	default:
		return methodNotAllowed()
	}
}

func (a *App) handlePricingSyncProxySettings(w http.ResponseWriter, r *http.Request) error {
	switch r.Method {
	case http.MethodGet:
		cfg, err := a.loadConfig(r.Context())
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, pricingSyncProxySettingsResponse(cfg.PricingSyncProxy))
		return nil
	case http.MethodPut:
		var payload pricingSyncProxySettingsPayload
		if err := decodeJSON(r, &payload); err != nil {
			return err
		}
		cfg, err := a.loadConfig(r.Context())
		if err != nil {
			return err
		}
		next := cfg.PricingSyncProxy
		if payload.Enabled != nil {
			next.Enabled = *payload.Enabled
		}
		if payload.ProxyURL != nil {
			next.ProxyURL = strings.TrimSpace(*payload.ProxyURL)
		}
		normalized, err := normalizePricingSyncProxyConfig(next)
		if err != nil {
			return err
		}
		cfg.PricingSyncProxy = normalized
		if err := a.saveConfig(r.Context(), cfg); err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, pricingSyncProxySettingsResponse(cfg.PricingSyncProxy))
		return nil
	default:
		return methodNotAllowed()
	}
}

func pricingSyncProxySettingsResponse(cfg PricingSyncProxyConfig) map[string]any {
	return map[string]any{
		"enabled":   cfg.Enabled,
		"proxy_url": cfg.ProxyURL,
	}
}

func validatePricePayload(payload modelPricePayload) (modelPricePayload, error) {
	payload.Provider = strings.TrimSpace(payload.Provider)
	payload.Model = strings.TrimSpace(payload.Model)
	if payload.Provider == "" || payload.Model == "" {
		return payload, validationError("provider/model 不能为空")
	}
	if payload.QuotaMultiplier != nil && !finiteNonNegative(*payload.QuotaMultiplier) {
		return payload, validationError("用户配额倍率必须是有限非负数")
	}
	if !finiteNonNegative(payload.InputUSDPerMillion) ||
		!finiteNonNegative(payload.OutputUSDPerMillion) ||
		!finiteNonNegative(payload.CacheReadUSDPerMillion) ||
		!finiteNonNegative(payload.CacheCreationUSDPerMillion) ||
		(payload.RequestUSD != nil && !finiteNonNegative(*payload.RequestUSD)) {
		return payload, validationError("价格不能为负数")
	}
	if payload.FastMultiplier != nil && !finitePositive(*payload.FastMultiplier) {
		return payload, validationError("FAST 倍率必须大于 0")
	}
	if !payload.FastEnabled {
		one := 1.0
		payload.FastMultiplier = &one
	}
	if !payload.FastEnabled || !payload.LongContextEnabled {
		payload.LongContextFastUnsupported = false
	}
	if payload.UltraFastMultiplier != nil && !finitePositive(*payload.UltraFastMultiplier) {
		return payload, validationError("ULTRAFAST 倍率必须大于 0")
	}
	if !payload.UltraFastEnabled {
		one := 1.0
		payload.UltraFastMultiplier = &one
	}
	if !payload.UltraFastEnabled || !payload.LongContextEnabled {
		payload.LongContextUltraFastUnsupported = false
	}
	if payload.LongContextThresholdTokens < 0 ||
		!finiteNonNegative(payload.LongContextInputUSDPerMillion) ||
		!finiteNonNegative(payload.LongContextOutputUSDPerMillion) ||
		!finiteNonNegative(payload.LongContextCacheReadUSDPerMillion) ||
		!finiteNonNegative(payload.LongContextCacheCreationUSDPerMillion) {
		return payload, validationError("长上下文阈值和价格不能为负数")
	}
	if payload.LongContextEnabled {
		if billingUnitForModel(payload.Model) == modelBillingUnitRequest {
			return payload, validationError("按次计费模型不支持长上下文费率")
		}
		if payload.LongContextThresholdTokens <= 0 {
			return payload, validationError("开启长上下文费率后 Token 阈值必须大于 0")
		}
	}
	if !finiteNonNegative(payload.PeakInputUSDPerMillion) ||
		!finiteNonNegative(payload.PeakOutputUSDPerMillion) ||
		!finiteNonNegative(payload.PeakCacheReadUSDPerMillion) ||
		!finiteNonNegative(payload.PeakCacheCreationUSDPerMillion) ||
		(payload.PeakRequestUSD != nil && !finiteNonNegative(*payload.PeakRequestUSD)) ||
		!finiteNonNegative(payload.LongContextPeakInputUSDPerMillion) ||
		!finiteNonNegative(payload.LongContextPeakOutputUSDPerMillion) ||
		!finiteNonNegative(payload.LongContextPeakCacheReadUSDPerMillion) ||
		!finiteNonNegative(payload.LongContextPeakCacheCreationUSDPerMillion) {
		return payload, validationError("高峰时段价格不能为负数")
	}
	if payload.OffPeakEnabled && billingUnitForModel(payload.Model) == modelBillingUnitRequest {
		if payload.RequestUSD == nil || payload.PeakRequestUSD == nil {
			return payload, validationError("按次计费模型必须设置高峰和空闲时段每次价格")
		}
	}
	return payload, nil
}

func (a *App) listPrices(ctx context.Context) ([]ModelPrice, error) {
	return readPrices(ctx, a.db)
}

func readPrices(ctx context.Context, db usageAggregateQueryer) ([]ModelPrice, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, provider, model, input_usd_per_million, output_usd_per_million,
		       cache_read_usd_per_million, cache_creation_usd_per_million, request_usd, quota_multiplier, fast_enabled, fast_multiplier, ultrafast_enabled, ultrafast_multiplier, long_context_ultrafast_unsupported,
		       long_context_enabled, long_context_threshold_tokens,
		       long_context_input_usd_per_million, long_context_output_usd_per_million,
		       long_context_cache_read_usd_per_million, long_context_cache_creation_usd_per_million,
		       long_context_fast_unsupported,
		       off_peak_enabled, peak_input_usd_per_million, peak_output_usd_per_million,
		       peak_cache_read_usd_per_million, peak_cache_creation_usd_per_million, peak_request_usd,
		       long_context_peak_input_usd_per_million, long_context_peak_output_usd_per_million,
		       long_context_peak_cache_read_usd_per_million, long_context_peak_cache_creation_usd_per_million,
		       source, source_model, auto_synced, CAST(last_synced_at AS TEXT), CAST(updated_at AS TEXT)
		FROM model_prices
		ORDER BY auto_synced ASC, lower(provider), lower(model)
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPrices(rows)
}

func (a *App) priceMap(ctx context.Context) (map[[2]string]ModelPrice, error) {
	return a.cachedPriceMap(ctx)
}

func (a *App) loadPriceMap(ctx context.Context) (map[[2]string]ModelPrice, error) {
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	return readPriceMap(ctx, tx)
}

func readPriceMap(ctx context.Context, tx *database.Tx) (map[[2]string]ModelPrice, error) {
	prices, err := readPrices(ctx, tx)
	if err != nil {
		return nil, err
	}
	calendar, err := readPricingCalendar(ctx, tx)
	if err != nil {
		return nil, err
	}
	for index := range prices {
		prices[index].calendar = calendar
	}
	return pricesByKey(prices), nil
}

func (a *App) modelPriceCatalog(ctx context.Context) (ModelPriceCatalogResponse, error) {
	bindings, err := a.modelCatalogAPIKeys(ctx)
	if err != nil {
		return ModelPriceCatalogResponse{}, err
	}
	response := ModelPriceCatalogResponse{
		HasAPIKeys:  len(bindings) > 0,
		APIKeyCount: len(bindings),
		Models:      []ModelPriceCatalogItem{},
		Errors:      []AvailableModelKeyError{},
	}
	queryable := make([]modelCatalogAPIKey, 0, len(bindings))
	for _, binding := range bindings {
		if !binding.Disabled && !binding.QuotaPaused && binding.APIKey != nil && strings.TrimSpace(*binding.APIKey) != "" {
			queryable = append(queryable, binding)
		}
	}
	response.QueryableAPIKeyCount = len(queryable)
	if len(queryable) == 0 {
		return response, nil
	}
	cfg, err := a.loadConfig(ctx)
	if err != nil {
		return ModelPriceCatalogResponse{}, err
	}
	prices, err := a.listPrices(ctx)
	if err != nil {
		return ModelPriceCatalogResponse{}, err
	}
	priceLookup := pricesByKey(prices)
	modelsByID := map[string]AvailableModelItem{}
	for _, binding := range queryable {
		source := catalogAvailableModelSource(binding)
		models, err := fetchAvailableModelItems(ctx, cfg, *binding.APIKey)
		if err != nil {
			response.Errors = append(response.Errors, AvailableModelKeyError{
				APIKeyHash:    source.APIKeyHash,
				APIKeyPreview: source.APIKeyPreview,
				Description:   source.Description,
				Message:       err.Error(),
			})
			continue
		}
		for _, raw := range models {
			model := parseAvailableModel(raw, source)
			if model == nil {
				continue
			}
			existing, ok := modelsByID[model.ID]
			if !ok {
				modelsByID[model.ID] = *model
				continue
			}
			mergeAvailableModel(&existing, *model)
			modelsByID[model.ID] = existing
		}
	}
	for _, model := range modelsByID {
		suggestedProvider := suggestedPriceProvider(model)
		price := findCatalogPrice(priceLookup, model.ID)
		item := ModelPriceCatalogItem{
			ID:                model.ID,
			Name:              model.Name,
			Object:            model.Object,
			Owner:             model.Owner,
			Created:           model.Created,
			Metadata:          model.Metadata,
			SuggestedProvider: suggestedProvider,
			Price:             price,
			Sources:           model.Sources,
		}
		if item.Metadata == nil {
			item.Metadata = map[string]any{}
		}
		if !modelPriceReadyForBilling(item.Price, item.ID) {
			response.UnpricedModels++
		} else {
			response.PricedModels++
		}
		response.Models = append(response.Models, item)
	}
	sort.Slice(response.Models, func(i, j int) bool {
		left, right := response.Models[i], response.Models[j]
		if (left.Price == nil) != (right.Price == nil) {
			return left.Price == nil
		}
		return strings.ToLower(left.ID) < strings.ToLower(right.ID)
	})
	return response, nil
}

func (a *App) modelCatalogAPIKeys(ctx context.Context) ([]modelCatalogAPIKey, error) {
	rows, err := a.db.QueryContext(ctx, `
		SELECT k.api_key_hash, k.user_id, k.api_key, k.description, k.disabled,
		       CAST(k.created_at AS TEXT), CAST(k.updated_at AS TEXT),
		       u.username, u.nickname, u.quota_paused_at IS NOT NULL
		FROM user_api_keys k
		INNER JOIN users u ON u.id = k.user_id
		WHERE u.disabled_at IS NULL
		ORDER BY lower(u.username), lower(k.description), k.api_key_hash
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []modelCatalogAPIKey
	for rows.Next() {
		var item modelCatalogAPIKey
		var apiKey, createdAt, updatedAt, username, nickname sql.NullString
		if err := rows.Scan(&item.APIKeyHash, &item.UserID, &apiKey, &item.Description, &item.Disabled, &createdAt, &updatedAt, &username, &nickname, &item.QuotaPaused); err != nil {
			return nil, err
		}
		item.APIKey = nullableString(apiKey)
		item.CreatedAt = timePtr(createdAt)
		item.UpdatedAt = timePtr(updatedAt)
		item.UserLabel = userLabelFromParts(username, nickname)
		result = append(result, item)
	}
	return result, rows.Err()
}

func pricesByKey(prices []ModelPrice) map[[2]string]ModelPrice {
	result := make(map[[2]string]ModelPrice, len(prices)*2)
	for _, price := range prices {
		result[priceKey(price.Provider, price.Model)] = price
		modelKey := modelPriceKey(price.Model)
		if existing, ok := result[modelKey]; !ok || preferModelPrice(price, existing) {
			result[modelKey] = price
		}
	}
	return result
}

// preferModelPrice resolves legacy duplicate provider/model entries without
// involving the provider in billing. Explicit manual prices take precedence;
// otherwise the most recently updated entry wins.
func preferModelPrice(candidate, existing ModelPrice) bool {
	if candidate.AutoSynced != existing.AutoSynced {
		return !candidate.AutoSynced
	}
	if !candidate.UpdatedAt.Equal(existing.UpdatedAt) {
		return candidate.UpdatedAt.After(existing.UpdatedAt)
	}
	return candidate.ID > existing.ID
}

func catalogAvailableModelSource(binding modelCatalogAPIKey) AvailableModelSource {
	source := availableModelSource(binding.UserAPIKey)
	userID := binding.UserID
	source.UserID = &userID
	source.UserLabel = binding.UserLabel
	return source
}

func userLabelFromParts(username, nickname sql.NullString) string {
	label := strings.TrimSpace(nickname.String)
	if label == "" {
		label = strings.TrimSpace(username.String)
	}
	if label == "" {
		label = "未知用户"
	}
	return label
}

func suggestedPriceProvider(model AvailableModelItem) string {
	if model.Owner != nil {
		if owner := strings.TrimSpace(*model.Owner); owner != "" {
			return owner
		}
	}
	if idx := strings.Index(model.ID, "/"); idx > 0 {
		return strings.TrimSpace(model.ID[:idx])
	}
	return ""
}

func findCatalogPrice(prices map[[2]string]ModelPrice, modelID string) *ModelPrice {
	modelCandidates := catalogModelCandidates(modelID)
	for _, candidate := range modelCandidates {
		if price := findMatchingPrice(prices, &candidate); price != nil {
			return price
		}
	}
	return nil
}

func catalogModelCandidates(modelID string) []string {
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return nil
	}
	candidates := []string{modelID}
	if idx := strings.Index(modelID, "/"); idx > 0 && idx < len(modelID)-1 {
		candidates = append(candidates, strings.TrimSpace(modelID[idx+1:]))
	}
	return candidates
}

func scanPrices(rows *sql.Rows) ([]ModelPrice, error) {
	var prices []ModelPrice
	for rows.Next() {
		var price ModelPrice
		var sourceModel, lastSynced, updatedAt sql.NullString
		var requestUSD, quotaMultiplier sql.NullFloat64
		var peakRequestUSD sql.NullFloat64
		if err := rows.Scan(&price.ID, &price.Provider, &price.Model, &price.InputUSDPerMillion, &price.OutputUSDPerMillion, &price.CacheReadUSDPerMillion, &price.CacheCreationUSDPerMillion, &requestUSD, &quotaMultiplier, &price.FastEnabled, &price.FastMultiplier, &price.UltraFastEnabled, &price.UltraFastMultiplier, &price.LongContextUltraFastUnsupported, &price.LongContextEnabled, &price.LongContextThresholdTokens, &price.LongContextInputUSDPerMillion, &price.LongContextOutputUSDPerMillion, &price.LongContextCacheReadUSDPerMillion, &price.LongContextCacheCreationUSDPerMillion, &price.LongContextFastUnsupported, &price.OffPeakEnabled, &price.PeakInputUSDPerMillion, &price.PeakOutputUSDPerMillion, &price.PeakCacheReadUSDPerMillion, &price.PeakCacheCreationUSDPerMillion, &peakRequestUSD, &price.LongContextPeakInputUSDPerMillion, &price.LongContextPeakOutputUSDPerMillion, &price.LongContextPeakCacheReadUSDPerMillion, &price.LongContextPeakCacheCreationUSDPerMillion, &price.Source, &sourceModel, &price.AutoSynced, &lastSynced, &updatedAt); err != nil {
			return nil, err
		}
		if requestUSD.Valid {
			price.RequestUSD = &requestUSD.Float64
		}
		if quotaMultiplier.Valid {
			price.QuotaMultiplier = &quotaMultiplier.Float64
		} else {
			one := 1.0
			price.QuotaMultiplier = &one
		}
		if peakRequestUSD.Valid {
			price.PeakRequestUSD = &peakRequestUSD.Float64
		}
		price.BillingUnit = billingUnitForModel(price.Model)
		price.SourceModel = nullableString(sourceModel)
		price.LastSyncedAt = timePtr(lastSynced)
		if parsed, ok := parseDBTime(updatedAt.String); ok {
			price.UpdatedAt = parsed
		}
		prices = append(prices, price)
	}
	return prices, rows.Err()
}

func (a *App) createPrice(ctx context.Context, payload modelPricePayload) (ModelPrice, error) {
	payload, err := validatePricePayload(payload)
	if err != nil {
		return ModelPrice{}, err
	}
	if payload.FastMultiplier == nil {
		defaultMultiplier := 1.0
		payload.FastMultiplier = &defaultMultiplier
	}
	if payload.UltraFastMultiplier == nil {
		one := 1.0
		payload.UltraFastMultiplier = &one
	}
	if payload.QuotaMultiplier == nil {
		one := 1.0
		payload.QuotaMultiplier = &one
	}
	now := dbTime(time.Now())
	result, err := a.db.InsertContext(ctx, `
		INSERT INTO model_prices (
			provider, model, input_usd_per_million, output_usd_per_million,
			cache_read_usd_per_million, cache_creation_usd_per_million, request_usd, quota_multiplier, fast_enabled, fast_multiplier, ultrafast_enabled, ultrafast_multiplier, long_context_ultrafast_unsupported,
			long_context_enabled, long_context_threshold_tokens,
			long_context_input_usd_per_million, long_context_output_usd_per_million,
			long_context_cache_read_usd_per_million, long_context_cache_creation_usd_per_million,
			long_context_fast_unsupported,
			off_peak_enabled, peak_input_usd_per_million, peak_output_usd_per_million,
			peak_cache_read_usd_per_million, peak_cache_creation_usd_per_million, peak_request_usd,
			long_context_peak_input_usd_per_million, long_context_peak_output_usd_per_million,
			long_context_peak_cache_read_usd_per_million, long_context_peak_cache_creation_usd_per_million,
			source, source_model, auto_synced, last_synced_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'manual', NULL, 0, NULL, ?)
	`, payload.Provider, payload.Model, payload.InputUSDPerMillion, payload.OutputUSDPerMillion, payload.CacheReadUSDPerMillion, payload.CacheCreationUSDPerMillion, nullableFloatArg(payload.RequestUSD), *payload.QuotaMultiplier, payload.FastEnabled, *payload.FastMultiplier, payload.UltraFastEnabled, *payload.UltraFastMultiplier, payload.LongContextUltraFastUnsupported, payload.LongContextEnabled, payload.LongContextThresholdTokens, payload.LongContextInputUSDPerMillion, payload.LongContextOutputUSDPerMillion, payload.LongContextCacheReadUSDPerMillion, payload.LongContextCacheCreationUSDPerMillion, payload.LongContextFastUnsupported, payload.OffPeakEnabled, payload.PeakInputUSDPerMillion, payload.PeakOutputUSDPerMillion, payload.PeakCacheReadUSDPerMillion, payload.PeakCacheCreationUSDPerMillion, nullableFloatArg(payload.PeakRequestUSD), payload.LongContextPeakInputUSDPerMillion, payload.LongContextPeakOutputUSDPerMillion, payload.LongContextPeakCacheReadUSDPerMillion, payload.LongContextPeakCacheCreationUSDPerMillion, now)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ModelPrice{}, conflictError("该 provider/model 价格已存在")
		}
		return ModelPrice{}, err
	}
	id, _ := result.LastInsertId()
	a.invalidateUsagePrices()
	return a.getPrice(ctx, int(id))
}

func (a *App) updatePrice(ctx context.Context, id int, payload modelPricePayload) (ModelPrice, error) {
	payload, err := validatePricePayload(payload)
	if err != nil {
		return ModelPrice{}, err
	}
	existing, err := a.getPrice(ctx, id)
	if err != nil {
		return ModelPrice{}, err
	}
	if payload.FastMultiplier == nil {
		payload.FastMultiplier = &existing.FastMultiplier
	}
	if payload.UltraFastMultiplier == nil {
		payload.UltraFastMultiplier = &existing.UltraFastMultiplier
	}
	if payload.QuotaMultiplier == nil {
		payload.QuotaMultiplier = existing.QuotaMultiplier
		if payload.QuotaMultiplier == nil {
			one := 1.0
			payload.QuotaMultiplier = &one
		}
	}
	if existing.AutoSynced && pricesEqual(existing, payload) {
		result, err := a.db.ExecContext(ctx, `
			UPDATE model_prices
			SET quota_multiplier = ?, fast_enabled = ?, fast_multiplier = ?, ultrafast_enabled = ?, ultrafast_multiplier = ?, long_context_ultrafast_unsupported = ?, long_context_enabled = ?, long_context_threshold_tokens = ?,
			    long_context_input_usd_per_million = ?, long_context_output_usd_per_million = ?,
			    long_context_cache_read_usd_per_million = ?, long_context_cache_creation_usd_per_million = ?,
			    long_context_fast_unsupported = ?, off_peak_enabled = ?,
			    peak_input_usd_per_million = ?, peak_output_usd_per_million = ?,
			    peak_cache_read_usd_per_million = ?, peak_cache_creation_usd_per_million = ?,
			    peak_request_usd = ?,
			    long_context_peak_input_usd_per_million = ?, long_context_peak_output_usd_per_million = ?,
			    long_context_peak_cache_read_usd_per_million = ?, long_context_peak_cache_creation_usd_per_million = ?,
			    updated_at = ?
			WHERE id = ?
		`, *payload.QuotaMultiplier, payload.FastEnabled, *payload.FastMultiplier, payload.UltraFastEnabled, *payload.UltraFastMultiplier, payload.LongContextUltraFastUnsupported, payload.LongContextEnabled, payload.LongContextThresholdTokens, payload.LongContextInputUSDPerMillion, payload.LongContextOutputUSDPerMillion, payload.LongContextCacheReadUSDPerMillion, payload.LongContextCacheCreationUSDPerMillion, payload.LongContextFastUnsupported, payload.OffPeakEnabled, payload.PeakInputUSDPerMillion, payload.PeakOutputUSDPerMillion, payload.PeakCacheReadUSDPerMillion, payload.PeakCacheCreationUSDPerMillion, nullableFloatArg(payload.PeakRequestUSD), payload.LongContextPeakInputUSDPerMillion, payload.LongContextPeakOutputUSDPerMillion, payload.LongContextPeakCacheReadUSDPerMillion, payload.LongContextPeakCacheCreationUSDPerMillion, dbTime(time.Now()), id)
		if err != nil {
			return ModelPrice{}, err
		}
		affected, _ := result.RowsAffected()
		if affected == 0 {
			return ModelPrice{}, notFoundError("模型价格不存在")
		}
		a.invalidateUsagePrices()
		return a.getPrice(ctx, id)
	}
	result, err := a.db.ExecContext(ctx, `
		UPDATE model_prices
		SET provider = ?, model = ?, input_usd_per_million = ?, output_usd_per_million = ?,
		    cache_read_usd_per_million = ?, cache_creation_usd_per_million = ?,
		    request_usd = ?, quota_multiplier = ?, fast_enabled = ?, fast_multiplier = ?, ultrafast_enabled = ?, ultrafast_multiplier = ?, long_context_ultrafast_unsupported = ?, long_context_enabled = ?, long_context_threshold_tokens = ?,
		    long_context_input_usd_per_million = ?, long_context_output_usd_per_million = ?,
		    long_context_cache_read_usd_per_million = ?, long_context_cache_creation_usd_per_million = ?,
		    long_context_fast_unsupported = ?, off_peak_enabled = ?,
		    peak_input_usd_per_million = ?, peak_output_usd_per_million = ?,
		    peak_cache_read_usd_per_million = ?, peak_cache_creation_usd_per_million = ?,
		    peak_request_usd = ?,
		    long_context_peak_input_usd_per_million = ?, long_context_peak_output_usd_per_million = ?,
		    long_context_peak_cache_read_usd_per_million = ?, long_context_peak_cache_creation_usd_per_million = ?,
		    source = 'manual',
		    source_model = NULL, auto_synced = 0, last_synced_at = NULL, updated_at = ?
		WHERE id = ?
	`, payload.Provider, payload.Model, payload.InputUSDPerMillion, payload.OutputUSDPerMillion, payload.CacheReadUSDPerMillion, payload.CacheCreationUSDPerMillion, nullableFloatArg(payload.RequestUSD), *payload.QuotaMultiplier, payload.FastEnabled, *payload.FastMultiplier, payload.UltraFastEnabled, *payload.UltraFastMultiplier, payload.LongContextUltraFastUnsupported, payload.LongContextEnabled, payload.LongContextThresholdTokens, payload.LongContextInputUSDPerMillion, payload.LongContextOutputUSDPerMillion, payload.LongContextCacheReadUSDPerMillion, payload.LongContextCacheCreationUSDPerMillion, payload.LongContextFastUnsupported, payload.OffPeakEnabled, payload.PeakInputUSDPerMillion, payload.PeakOutputUSDPerMillion, payload.PeakCacheReadUSDPerMillion, payload.PeakCacheCreationUSDPerMillion, nullableFloatArg(payload.PeakRequestUSD), payload.LongContextPeakInputUSDPerMillion, payload.LongContextPeakOutputUSDPerMillion, payload.LongContextPeakCacheReadUSDPerMillion, payload.LongContextPeakCacheCreationUSDPerMillion, dbTime(time.Now()), id)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ModelPrice{}, conflictError("该 provider/model 价格已存在")
		}
		return ModelPrice{}, err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return ModelPrice{}, notFoundError("模型价格不存在")
	}
	a.invalidateUsagePrices()
	return a.getPrice(ctx, id)
}

func (a *App) deletePrice(ctx context.Context, id int) error {
	result, err := a.db.ExecContext(ctx, `DELETE FROM model_prices WHERE id = ?`, id)
	if err != nil {
		return err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return notFoundError("模型价格不存在")
	}
	a.invalidateUsagePrices()
	return nil
}

func (a *App) getPrice(ctx context.Context, id int) (ModelPrice, error) {
	rows, err := a.db.QueryContext(ctx, `
		SELECT id, provider, model, input_usd_per_million, output_usd_per_million,
		       cache_read_usd_per_million, cache_creation_usd_per_million, request_usd, quota_multiplier, fast_enabled, fast_multiplier, ultrafast_enabled, ultrafast_multiplier, long_context_ultrafast_unsupported,
		       long_context_enabled, long_context_threshold_tokens,
		       long_context_input_usd_per_million, long_context_output_usd_per_million,
		       long_context_cache_read_usd_per_million, long_context_cache_creation_usd_per_million,
		       long_context_fast_unsupported,
		       off_peak_enabled, peak_input_usd_per_million, peak_output_usd_per_million,
		       peak_cache_read_usd_per_million, peak_cache_creation_usd_per_million, peak_request_usd,
		       long_context_peak_input_usd_per_million, long_context_peak_output_usd_per_million,
		       long_context_peak_cache_read_usd_per_million, long_context_peak_cache_creation_usd_per_million,
		       source, source_model, auto_synced, CAST(last_synced_at AS TEXT), CAST(updated_at AS TEXT)
		FROM model_prices WHERE id = ?
	`, id)
	if err != nil {
		return ModelPrice{}, err
	}
	defer rows.Close()
	prices, err := scanPrices(rows)
	if err != nil {
		return ModelPrice{}, err
	}
	if len(prices) == 0 {
		return ModelPrice{}, notFoundError("模型价格不存在")
	}
	return prices[0], nil
}

func (a *App) handleSyncModelsDevPrices(w http.ResponseWriter, r *http.Request) error {
	body := readAllAndRestore(r)
	var payload modelPriceSyncRequest
	if len(strings.TrimSpace(string(body))) > 0 {
		if err := decodeJSON(r, &payload); err != nil {
			return err
		}
	}
	sourceURL := defaultModelsDevPricingURL
	if payload.SourceURL != nil && strings.TrimSpace(*payload.SourceURL) != "" {
		sourceURL = strings.TrimSpace(*payload.SourceURL)
	}
	if err := ensureHTTPSURL(sourceURL); err != nil {
		return err
	}
	cfg, err := a.loadConfig(r.Context())
	if err != nil {
		return err
	}
	client, err := pricingSyncHTTPClient(30*time.Second, cfg.PricingSyncProxy)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, sourceURL, nil)
	if err != nil {
		return validationError("下载 models.dev 价格数据失败")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "CPA-Helper/models.dev-pricing-sync")
	response, err := client.Do(req)
	if err != nil {
		return validationError("下载 models.dev 价格数据失败")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return validationError(fmt.Sprintf("下载 models.dev 价格数据失败：HTTP %d", response.StatusCode))
	}
	const maxCatalogSize = 32 << 20
	rawPayload, err := io.ReadAll(io.LimitReader(response.Body, maxCatalogSize+1))
	if err != nil {
		return validationError("下载 models.dev 价格数据失败")
	}
	if len(rawPayload) > maxCatalogSize {
		return validationError("models.dev 价格数据过大")
	}
	var rawData map[string]any
	if err := json.Unmarshal(rawPayload, &rawData); err != nil {
		return validationError("models.dev 价格数据不是有效 JSON")
	}
	result, err := a.syncModelsDevPrices(r.Context(), sourceURL, rawData)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, result)
	return nil
}

func (a *App) syncModelsDevPrices(ctx context.Context, sourceURL string, rawData map[string]any) (map[string]any, error) {
	now := dbTime(time.Now())
	rows, totalEntries, skippedInvalid, skippedDuplicates := modelsDevPriceRows(rawData)
	if len(rows) == 0 {
		return nil, validationError("models.dev 未返回可用价格，现有价格未修改")
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	preservedByModel, preservedByPriceKey, err := loadSyncedLocalOverrides(ctx, tx)
	if err != nil {
		return nil, err
	}
	manualRows, err := tx.QueryContext(ctx, `SELECT model FROM model_prices WHERE source NOT IN ('litellm', 'models.dev')`)
	if err != nil {
		return nil, err
	}
	manualModels := map[string]bool{}
	for manualRows.Next() {
		var model string
		if err := manualRows.Scan(&model); err != nil {
			manualRows.Close()
			return nil, err
		}
		manualModels[strings.ToLower(strings.TrimSpace(model))] = true
	}
	err = manualRows.Err()
	manualRows.Close()
	if err != nil {
		return nil, err
	}
	inserted, skippedManual := 0, 0
	for _, row := range rows {
		payload := row.payload
		modelKey := strings.ToLower(strings.TrimSpace(payload.Model))
		if manualModels[modelKey] {
			skippedManual++
			continue
		}
		overrides := defaultModelPriceLocalOverrides()
		overrides.LongContextEnabled = payload.LongContextEnabled
		overrides.LongContextThresholdTokens = payload.LongContextThresholdTokens
		overrides.LongContextInputUSDPerMillion = payload.LongContextInputUSDPerMillion
		overrides.LongContextOutputUSDPerMillion = payload.LongContextOutputUSDPerMillion
		overrides.LongContextCacheReadUSDPerMillion = payload.LongContextCacheReadUSDPerMillion
		overrides.LongContextCacheCreationUSDPerMillion = payload.LongContextCacheCreationUSDPerMillion
		if preserved, ok := preservedByPriceKey[priceKey(payload.Provider, payload.Model)]; ok {
			overrides = preserved
		} else if preserved, ok := preservedByModel[modelKey]; ok {
			overrides = preserved
		}
		// Keep prices not covered by the new catalog, including legacy imports.
		// Only a successfully parsed replacement may remove a synced price.
		if _, err := tx.ExecContext(ctx, `DELETE FROM model_prices WHERE source IN ('litellm', 'models.dev') AND lower(trim(model)) = ?`, modelKey); err != nil {
			return nil, err
		}
		result, err := tx.ExecContext(ctx, `
			INSERT INTO model_prices (
				provider, model, input_usd_per_million, output_usd_per_million,
				cache_read_usd_per_million, cache_creation_usd_per_million, request_usd, quota_multiplier, fast_enabled, fast_multiplier, ultrafast_enabled, ultrafast_multiplier, long_context_ultrafast_unsupported,
				long_context_enabled, long_context_threshold_tokens,
				long_context_input_usd_per_million, long_context_output_usd_per_million,
				long_context_cache_read_usd_per_million, long_context_cache_creation_usd_per_million,
				long_context_fast_unsupported,
				off_peak_enabled, peak_input_usd_per_million, peak_output_usd_per_million,
				peak_cache_read_usd_per_million, peak_cache_creation_usd_per_million, peak_request_usd,
				long_context_peak_input_usd_per_million, long_context_peak_output_usd_per_million,
				long_context_peak_cache_read_usd_per_million, long_context_peak_cache_creation_usd_per_million,
				source, source_model, auto_synced, last_synced_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'models.dev', ?, 1, ?, ?) ON CONFLICT DO NOTHING
		`, payload.Provider, payload.Model, payload.InputUSDPerMillion, payload.OutputUSDPerMillion, payload.CacheReadUSDPerMillion, payload.CacheCreationUSDPerMillion, nullableFloatArg(payload.RequestUSD), overrides.QuotaMultiplier, overrides.FastEnabled, overrides.FastMultiplier, overrides.UltraFastEnabled, overrides.UltraFastMultiplier, overrides.LongContextUltraFastUnsupported, overrides.LongContextEnabled, overrides.LongContextThresholdTokens, overrides.LongContextInputUSDPerMillion, overrides.LongContextOutputUSDPerMillion, overrides.LongContextCacheReadUSDPerMillion, overrides.LongContextCacheCreationUSDPerMillion, overrides.LongContextFastUnsupported, overrides.OffPeakEnabled, overrides.PeakInputUSDPerMillion, overrides.PeakOutputUSDPerMillion, overrides.PeakCacheReadUSDPerMillion, overrides.PeakCacheCreationUSDPerMillion, nullableFloatArg(overrides.PeakRequestUSD), overrides.LongContextPeakInputUSDPerMillion, overrides.LongContextPeakOutputUSDPerMillion, overrides.LongContextPeakCacheReadUSDPerMillion, overrides.LongContextPeakCacheCreationUSDPerMillion, row.sourceModel, now, now)
		if err != nil {
			return nil, err
		}
		affected, _ := result.RowsAffected()
		if affected == 0 {
			skippedManual++
			continue
		}
		inserted++
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	committed = true
	a.invalidateUsagePrices()
	return map[string]any{
		"source_url":         sourceURL,
		"total_entries":      totalEntries,
		"imported":           inserted,
		"created":            inserted,
		"updated":            0,
		"unchanged":          0,
		"skipped_manual":     skippedManual,
		"skipped_invalid":    skippedInvalid,
		"skipped_duplicates": skippedDuplicates,
	}, nil
}

type modelPriceLocalOverrides struct {
	QuotaMultiplier                           float64
	FastEnabled                               bool
	UltraFastEnabled                          bool
	FastMultiplier                            float64
	UltraFastMultiplier                       float64
	LongContextEnabled                        bool
	LongContextThresholdTokens                int
	LongContextInputUSDPerMillion             float64
	LongContextOutputUSDPerMillion            float64
	LongContextCacheReadUSDPerMillion         float64
	LongContextCacheCreationUSDPerMillion     float64
	LongContextFastUnsupported                bool
	LongContextUltraFastUnsupported           bool
	OffPeakEnabled                            bool
	PeakInputUSDPerMillion                    float64
	PeakOutputUSDPerMillion                   float64
	PeakCacheReadUSDPerMillion                float64
	PeakCacheCreationUSDPerMillion            float64
	PeakRequestUSD                            *float64
	LongContextPeakInputUSDPerMillion         float64
	LongContextPeakOutputUSDPerMillion        float64
	LongContextPeakCacheReadUSDPerMillion     float64
	LongContextPeakCacheCreationUSDPerMillion float64
}

func defaultModelPriceLocalOverrides() modelPriceLocalOverrides {
	return modelPriceLocalOverrides{QuotaMultiplier: 1, FastMultiplier: 1, UltraFastMultiplier: 1}
}

func loadSyncedLocalOverrides(ctx context.Context, tx *database.Tx) (map[string]modelPriceLocalOverrides, map[[2]string]modelPriceLocalOverrides, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT provider, model, quota_multiplier, fast_enabled, fast_multiplier, ultrafast_enabled, ultrafast_multiplier, long_context_ultrafast_unsupported,
		       long_context_enabled, long_context_threshold_tokens,
		       long_context_input_usd_per_million, long_context_output_usd_per_million,
		       long_context_cache_read_usd_per_million, long_context_cache_creation_usd_per_million,
		       long_context_fast_unsupported,
		       off_peak_enabled, peak_input_usd_per_million, peak_output_usd_per_million,
		       peak_cache_read_usd_per_million, peak_cache_creation_usd_per_million, peak_request_usd,
		       long_context_peak_input_usd_per_million, long_context_peak_output_usd_per_million,
		       long_context_peak_cache_read_usd_per_million, long_context_peak_cache_creation_usd_per_million
		FROM model_prices
		WHERE source IN ('litellm', 'models.dev')
		ORDER BY updated_at, id
	`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	byModel := map[string]modelPriceLocalOverrides{}
	byPriceKey := map[[2]string]modelPriceLocalOverrides{}
	for rows.Next() {
		var provider, model string
		overrides := defaultModelPriceLocalOverrides()
		var peakRequestUSD sql.NullFloat64
		if err := rows.Scan(&provider, &model, &overrides.QuotaMultiplier, &overrides.FastEnabled, &overrides.FastMultiplier, &overrides.UltraFastEnabled, &overrides.UltraFastMultiplier, &overrides.LongContextUltraFastUnsupported, &overrides.LongContextEnabled, &overrides.LongContextThresholdTokens, &overrides.LongContextInputUSDPerMillion, &overrides.LongContextOutputUSDPerMillion, &overrides.LongContextCacheReadUSDPerMillion, &overrides.LongContextCacheCreationUSDPerMillion, &overrides.LongContextFastUnsupported, &overrides.OffPeakEnabled, &overrides.PeakInputUSDPerMillion, &overrides.PeakOutputUSDPerMillion, &overrides.PeakCacheReadUSDPerMillion, &overrides.PeakCacheCreationUSDPerMillion, &peakRequestUSD, &overrides.LongContextPeakInputUSDPerMillion, &overrides.LongContextPeakOutputUSDPerMillion, &overrides.LongContextPeakCacheReadUSDPerMillion, &overrides.LongContextPeakCacheCreationUSDPerMillion); err != nil {
			return nil, nil, err
		}
		if peakRequestUSD.Valid {
			overrides.PeakRequestUSD = &peakRequestUSD.Float64
		}
		overrides.FastMultiplier = normalizedFastMultiplier(overrides.FastMultiplier)
		overrides.UltraFastMultiplier = normalizedFastMultiplier(overrides.UltraFastMultiplier)
		if !finiteNonNegative(overrides.QuotaMultiplier) {
			overrides.QuotaMultiplier = 1
		}
		byModel[strings.ToLower(strings.TrimSpace(model))] = overrides
		byPriceKey[priceKey(provider, model)] = overrides
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return byModel, byPriceKey, nil
}

func numeric(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case int:
		return float64(typed), true
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func mathRound(value float64, places int) float64 {
	factor := 1.0
	for i := 0; i < places; i++ {
		factor *= 10
	}
	if value >= 0 {
		return float64(int64(value*factor+0.5)) / factor
	}
	return float64(int64(value*factor-0.5)) / factor
}

func pricesEqual(item ModelPrice, payload modelPricePayload) bool {
	return item.Provider == payload.Provider &&
		item.Model == payload.Model &&
		item.InputUSDPerMillion == payload.InputUSDPerMillion &&
		item.OutputUSDPerMillion == payload.OutputUSDPerMillion &&
		item.CacheReadUSDPerMillion == payload.CacheReadUSDPerMillion &&
		item.CacheCreationUSDPerMillion == payload.CacheCreationUSDPerMillion &&
		floatPtrEqual(item.RequestUSD, payload.RequestUSD)
}

func priceKey(provider, model string) [2]string {
	return [2]string{strings.ToLower(strings.TrimSpace(provider)), strings.ToLower(strings.TrimSpace(model))}
}

func modelPriceKey(model string) [2]string {
	return [2]string{"", strings.ToLower(strings.TrimSpace(model))}
}

func findMatchingPrice(prices map[[2]string]ModelPrice, model *string) *ModelPrice {
	if model == nil {
		return nil
	}
	modelKey := strings.ToLower(strings.TrimSpace(*model))
	if modelKey == "" {
		return nil
	}
	if price, ok := prices[modelPriceKey(modelKey)]; ok {
		return &price
	}

	// Unit callers may construct a provider-keyed map directly. Keep that path
	// model-only as well, with the same deterministic duplicate resolution.
	var matched *ModelPrice
	for key, price := range prices {
		if key[0] == "" || strings.ToLower(strings.TrimSpace(price.Model)) != modelKey {
			continue
		}
		if matched == nil || preferModelPrice(price, *matched) {
			candidate := price
			matched = &candidate
		}
	}
	return matched
}

func recordCost(record UsageRecord, prices map[[2]string]ModelPrice) (float64, bool) {
	if record.CostStored {
		return mathRound(record.CostUSD, 8), record.Unpriced
	}
	return calculateRecordCost(record, prices)
}

func calculateRecordCost(record UsageRecord, prices map[[2]string]ModelPrice) (float64, bool) {
	_, billed, _, unpriced := calculateRecordPricing(record, prices)
	return billed, unpriced
}

func calculateRecordPricing(record UsageRecord, prices map[[2]string]ModelPrice) (baseCost, billedCost, multiplier float64, unpriced bool) {
	price := findMatchingPrice(prices, record.Model)
	baseCost, unpriced = calculateRecordBaseCost(record, prices)
	if unpriced {
		return 0, 0, quotaMultiplierForPrice(price), true
	}
	multiplier = quotaMultiplierForPrice(price)
	return baseCost, mathRound(baseCost*multiplier, 8), multiplier, false
}

func calculateRecordBaseCost(record UsageRecord, prices map[[2]string]ModelPrice) (float64, bool) {
	price := findMatchingPrice(prices, record.Model)
	if billingUnitForModelPtr(record.Model) == modelBillingUnitRequest {
		if record.Failed {
			return 0, false
		}
		if price == nil || price.RequestUSD == nil {
			return 0, true
		}
		requestUSD := price.RequestUSD
		if usesPeakRates(record, price) && price.PeakRequestUSD != nil {
			requestUSD = price.PeakRequestUSD
		}
		return mathRound(*requestUSD*usageFastMultiplier(record, price), 8), false
	}
	breakdown, reported := cpaAccounting(record)
	if reported && breakdown == nil {
		return 0, true
	}
	if price == nil {
		return 0, usageAggregateTotalTokens(record) > 0 || (breakdown != nil && breakdown.TotalTokens > 0)
	}
	rates := tokenRatesForRecord(record, price)
	if breakdown != nil {
		amount := float64(breakdown.Input.UncachedTokens)*rates.InputUSDPerMillion/1_000_000 +
			float64(breakdown.Input.CacheReadTokens)*rates.CacheReadUSDPerMillion/1_000_000 +
			float64(breakdown.Input.CacheWriteTokens)*rates.CacheCreationUSDPerMillion/1_000_000 +
			float64(breakdown.Output.TotalTokens)*rates.OutputUSDPerMillion/1_000_000
		return mathRound(amount*usageFastMultiplier(record, price), 8), false
	}
	inputTokens := nonNegativeTokens(record.InputTokens)
	outputTokens := nonNegativeTokens(record.OutputTokens)
	amount := 0.0
	if isClaudeProvider(record.Provider) {
		amount = millionTokenCost(inputTokens, rates.InputUSDPerMillion) +
			millionTokenCost(nonNegativeTokens(record.CacheReadTokens), rates.CacheReadUSDPerMillion) +
			millionTokenCost(nonNegativeTokens(record.CacheCreationTokens), rates.CacheCreationUSDPerMillion) +
			millionTokenCost(outputTokens, rates.OutputUSDPerMillion)
	} else {
		cacheRead := boundedTokens(record.CachedTokens, inputTokens)
		normalInput := inputTokens - cacheRead
		amount = millionTokenCost(normalInput, rates.InputUSDPerMillion) +
			millionTokenCost(cacheRead, rates.CacheReadUSDPerMillion) +
			millionTokenCost(outputTokens, rates.OutputUSDPerMillion)
	}
	return mathRound(amount*usageFastMultiplier(record, price), 8), false
}

func quotaMultiplierForPrice(price *ModelPrice) float64 {
	if price == nil || price.QuotaMultiplier == nil || !finiteNonNegative(*price.QuotaMultiplier) {
		return 1
	}
	return *price.QuotaMultiplier
}

type modelTokenRates struct {
	InputUSDPerMillion         float64
	OutputUSDPerMillion        float64
	CacheReadUSDPerMillion     float64
	CacheCreationUSDPerMillion float64
}

func tokenRatesForRecord(record UsageRecord, price *ModelPrice) modelTokenRates {
	longContext := usesLongContextRates(record, price)
	peak := usesPeakRates(record, price)
	rates := modelTokenRates{
		InputUSDPerMillion:         price.InputUSDPerMillion,
		OutputUSDPerMillion:        price.OutputUSDPerMillion,
		CacheReadUSDPerMillion:     price.CacheReadUSDPerMillion,
		CacheCreationUSDPerMillion: price.CacheCreationUSDPerMillion,
	}
	if longContext && peak {
		return modelTokenRates{price.LongContextPeakInputUSDPerMillion, price.LongContextPeakOutputUSDPerMillion, price.LongContextPeakCacheReadUSDPerMillion, price.LongContextPeakCacheCreationUSDPerMillion}
	}
	if peak {
		return modelTokenRates{price.PeakInputUSDPerMillion, price.PeakOutputUSDPerMillion, price.PeakCacheReadUSDPerMillion, price.PeakCacheCreationUSDPerMillion}
	}
	if !longContext {
		return rates
	}
	rates.InputUSDPerMillion = price.LongContextInputUSDPerMillion
	rates.OutputUSDPerMillion = price.LongContextOutputUSDPerMillion
	rates.CacheReadUSDPerMillion = price.LongContextCacheReadUSDPerMillion
	rates.CacheCreationUSDPerMillion = price.LongContextCacheCreationUSDPerMillion
	return rates
}

func usesPeakRates(record UsageRecord, price *ModelPrice) bool {
	return price != nil && price.OffPeakEnabled && price.calendar.isPeak(record.Timestamp)
}

func usesLongContextRates(record UsageRecord, price *ModelPrice) bool {
	return price != nil &&
		price.LongContextEnabled &&
		price.LongContextThresholdTokens > 0 &&
		usagePromptTokens(record) > price.LongContextThresholdTokens
}

// usagePromptTokens returns the full input context used to select the pricing
// tier. OpenAI-style usage normally reports cached tokens as part of input;
// the fallback also handles sources that report cached input separately.
func usagePromptTokens(record UsageRecord) int {
	if breakdown, _ := cpaAccounting(record); breakdown != nil {
		return int(breakdown.Input.TotalTokens)
	}
	inputTokens := nonNegativeTokens(record.InputTokens)
	if isClaudeProvider(record.Provider) {
		return inputTokens + nonNegativeTokens(record.CacheReadTokens) + nonNegativeTokens(record.CacheCreationTokens)
	}
	cacheTokens := nonNegativeTokens(record.CachedTokens)
	if readTokens := nonNegativeTokens(record.CacheReadTokens); readTokens > cacheTokens {
		cacheTokens = readTokens
	}
	cacheTokens += nonNegativeTokens(record.CacheCreationTokens)
	if cacheTokens > inputTokens {
		return inputTokens + cacheTokens
	}
	return inputTokens
}

func usageFastMultiplier(record UsageRecord, price *ModelPrice) float64 {
	tier, _ := cpaServiceTier(record)
	tier = cpaBillingTier(record, tier)
	if tier == "ultrafast" {
		if !price.UltraFastEnabled || (price.LongContextUltraFastUnsupported && usesLongContextRates(record, price)) {
			return 1
		}
		return normalizedFastMultiplier(price.UltraFastMultiplier)
	}
	if !price.FastEnabled || !isFastServiceTier(&tier) {
		return 1
	}
	if price.LongContextFastUnsupported && usesLongContextRates(record, price) {
		return 1
	}
	return normalizedFastMultiplier(price.FastMultiplier)
}

func isFastServiceTier(serviceTier *string) bool {
	if serviceTier == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(*serviceTier)) {
	case "priority", "fast":
		return true
	default:
		return false
	}
}

func normalizedFastMultiplier(value float64) float64 {
	if !finitePositive(value) {
		return 1
	}
	return value
}

func pricingSyncHTTPClient(timeout time.Duration, proxyCfg PricingSyncProxyConfig) (*http.Client, error) {
	client := httpClient(timeout)
	if !proxyCfg.Enabled {
		return client, nil
	}
	normalized, err := normalizePricingSyncProxyConfig(proxyCfg)
	if err != nil {
		return nil, err
	}
	proxyURL, err := url.Parse(normalized.ProxyURL)
	if err != nil {
		return nil, validationError("代理地址必须是有效的 http://、https:// 或 socks5:// 地址")
	}
	transport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return nil, fmt.Errorf("default HTTP transport has unexpected type")
	}
	cloned := transport.Clone()
	cloned.Proxy = http.ProxyURL(proxyURL)
	client.Transport = cloned
	return client, nil
}

func normalizePricingSyncProxyConfig(input PricingSyncProxyConfig) (PricingSyncProxyConfig, error) {
	proxyURL, err := normalizePricingSyncProxyURL(input.ProxyURL)
	if err != nil {
		return PricingSyncProxyConfig{}, err
	}
	if input.Enabled && proxyURL == "" {
		return PricingSyncProxyConfig{}, validationError("启用代理时必须填写代理地址")
	}
	return PricingSyncProxyConfig{Enabled: input.Enabled, ProxyURL: proxyURL}, nil
}

func normalizePricingSyncProxyURL(value string) (string, error) {
	text := strings.TrimSpace(value)
	if text == "" {
		return "", nil
	}
	parsed, err := url.Parse(text)
	if err != nil || parsed.Host == "" || strings.TrimSpace(parsed.Hostname()) == "" {
		return "", validationError("代理地址必须是有效的 http://、https:// 或 socks5:// 地址")
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https", "socks5":
		parsed.Scheme = strings.ToLower(parsed.Scheme)
	case "sock5":
		parsed.Scheme = "socks5"
	default:
		return "", validationError("代理地址必须是有效的 http://、https:// 或 socks5:// 地址")
	}
	return parsed.String(), nil
}

func usageAggregateInputTokens(record UsageRecord) int {
	inputTokens := nonNegativeTokens(record.InputTokens)
	if isClaudeProvider(record.Provider) {
		return inputTokens + nonNegativeTokens(record.CacheReadTokens) + nonNegativeTokens(record.CacheCreationTokens)
	}
	return inputTokens
}

// usageCacheHitTokens returns the tokens served from provider prompt cache.
// Claude-style records report cache reads in cache_read_tokens (kept outside
// input_tokens); everything else reports cached_tokens as a subset of input.
func usageCacheHitTokens(record UsageRecord) int {
	if isClaudeProvider(record.Provider) {
		return nonNegativeTokens(record.CacheReadTokens)
	}
	return nonNegativeTokens(record.CachedTokens)
}

func usageAggregateTotalTokens(record UsageRecord) int {
	if isClaudeProvider(record.Provider) {
		return usageAggregateInputTokens(record) + nonNegativeTokens(record.OutputTokens) + nonNegativeTokens(record.ReasoningTokens)
	}
	return nonNegativeTokens(record.TotalTokens)
}

func isClaudeProvider(provider *string) bool {
	if provider == nil {
		return false
	}
	normalized := strings.ToLower(strings.TrimSpace(*provider))
	return normalized == "claude" || normalized == "anthropic"
}

func boundedTokens(tokens, max int) int {
	tokens = nonNegativeTokens(tokens)
	max = nonNegativeTokens(max)
	if tokens > max {
		return max
	}
	return tokens
}

func nonNegativeTokens(tokens int) int {
	if tokens < 0 {
		return 0
	}
	return tokens
}

func millionTokenCost(tokens int, usdPerMillion float64) float64 {
	return float64(tokens) / 1_000_000 * usdPerMillion
}

func finiteNonNegative(value float64) bool {
	return value >= 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func finitePositive(value float64) bool {
	return value > 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func nullableFloatArg(value *float64) any {
	if value == nil {
		return nil
	}
	return *value
}

func floatPtrEqual(left, right *float64) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func billingUnitForModel(model string) string {
	if strings.Contains(strings.ToLower(strings.TrimSpace(model)), "image") {
		return modelBillingUnitRequest
	}
	return modelBillingUnitToken
}

func billingUnitForModelPtr(model *string) string {
	if model == nil {
		return modelBillingUnitToken
	}
	return billingUnitForModel(*model)
}

func modelPriceReadyForBilling(price *ModelPrice, fallbackModel string) bool {
	if price == nil {
		return false
	}
	model := price.Model
	if strings.TrimSpace(model) == "" {
		model = fallbackModel
	}
	if billingUnitForModel(model) == modelBillingUnitRequest {
		return price.RequestUSD != nil
	}
	return true
}
