package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"cpa-helper/backend/internal/platform/database"
)

// Bound the number of ledger mutations per explicit confirmation. Rows that
// still cannot be priced do not take up a slot or starve later requests.
const repricingBatchSize = 500

type repricingLine struct {
	record          UsageRecord
	key             usageRollupKey
	authIndex       string
	priceID, userID int
	chargeID        int64
	deduct          bool
	revision        string
}

type repricingGroup struct {
	Username    string  `json:"username"`
	Model       string  `json:"model"`
	Records     int     `json:"records"`
	CostUSD     float64 `json:"cost_usd"`
	DeductedUSD float64 `json:"deducted_usd"`
	Revision    string  `json:"revision"`
}

type repricingPreview struct {
	Items   []repricingGroup `json:"items"`
	Skipped int              `json:"skipped"`
	More    bool             `json:"more"`
}

type repricingSelection struct {
	Revisions []string `json:"revisions"`
}

func (a *App) handleUsageRepricing(w http.ResponseWriter, r *http.Request, admin *AuthUser, filters UsageFilters) error {
	if !admin.HasPermission(permissionInsightsBillingReprice) || filters.Scope != "admin" {
		return forbiddenError(permissionRequiredMessage(permissionInsightsBillingReprice))
	}
	if filters.Start == nil || filters.End == nil {
		return validationError("请指定补计起止时间")
	}
	normalized, err := normalizedUsageFilters(filters)
	if err != nil {
		return err
	}
	filters = normalized
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		preview, err := a.repriceUsage(r.Context(), admin, filters, nil)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, preview)
	case http.MethodPost:
		var selection repricingSelection
		if err := decodeJSON(r, &selection); err != nil {
			return err
		}
		if len(selection.Revisions) == 0 || len(selection.Revisions) > repricingBatchSize {
			return validationError("请先预览并选择待补计的记录")
		}
		if _, err := a.repriceUsage(r.Context(), admin, filters, selection.Revisions); err != nil {
			return err
		}
		writeNoContent(w)
	default:
		return methodNotAllowed()
	}
	return nil
}

func repricingConflict() error {
	return conflictError("待补计记录、价格或配额已变化，请重新预览")
}

func requireRepricingUpdate(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return repricingConflict()
	}
	return nil
}

func (a *App) repriceUsage(ctx context.Context, admin *AuthUser, filters UsageFilters, revisions []string) (repricingPreview, error) {
	var empty repricingPreview
	var err error
	filters, err = a.resolveUsageTagFilters(ctx, filters)
	if err != nil {
		return empty, err
	}
	previewOnly := revisions == nil
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: previewOnly})
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()
	if filters.UserID != nil {
		var username string
		err := tx.QueryRowContext(ctx, `SELECT username FROM users WHERE id = ?`, *filters.UserID).Scan(&username)
		if errors.Is(err, sql.ErrNoRows) {
			return empty, notFoundError("用户不存在")
		}
		if err != nil {
			return empty, err
		}
		filters.UsageUsername = &username
	}
	if !previewOnly && tx.ForUpdate() != "" {
		// A price/calendar sync must not change the confirmed rates mid-batch.
		if _, err := tx.ExecContext(ctx, `LOCK TABLE model_prices, pricing_calendar_settings, pricing_holiday_years, pricing_holidays IN SHARE MODE`); err != nil {
			return empty, err
		}
	}
	prices, err := readPriceMap(ctx, tx)
	if err != nil {
		return empty, err
	}
	now := time.Now()
	preview, lines, err := planRepricing(ctx, tx, filters, prices, admin.ID, now)
	if err != nil || previewOnly {
		return preview, err
	}
	available := make(map[string]bool)
	for _, item := range preview.Items {
		available[item.Revision] = true
	}
	selected := make(map[string]bool)
	for _, revision := range revisions {
		if !available[revision] || selected[revision] {
			return empty, repricingConflict()
		}
		selected[revision] = true
	}
	ids := map[int]bool{}
	chosen := lines[:0]
	for _, line := range lines {
		if _, ok := selected[line.revision]; !ok {
			continue
		}
		chosen = append(chosen, line)
		if line.userID != 0 {
			ids[line.userID] = true
		}
	}
	if len(chosen) == 0 {
		return empty, repricingConflict()
	}
	var users []int
	for id := range ids {
		users = append(users, id)
	}
	if err := lockQuotaUsers(ctx, tx, users); err != nil {
		return empty, err
	}
	// Serialize with rollup, ingestion and detail retention only for the write phase.
	var watermark int
	if err := tx.QueryRowContext(ctx, `SELECT last_rolled_usage_id FROM usage_rollup_state WHERE id = 1`+tx.ForUpdate()).Scan(&watermark); err != nil {
		return empty, err
	}
	upstreamWatermark, err := lockUpstreamUsageState(ctx, tx)
	if err != nil {
		return empty, err
	}
	for _, line := range chosen {
		if err := settleUsageLine(ctx, tx, line, watermark, admin, now); err != nil {
			return empty, err
		}
		r, k := line.record, line.key
		if int64(r.ID) <= upstreamWatermark && !isOAuthUpstreamAuth(k.auth) {
			// The upstream pays the original cost even when the user multiplier is zero.
			if err := requireRepricingUpdate(tx.ExecContext(ctx, `UPDATE upstream_usage_hourly
				SET base_cost_usd = ROUND(base_cost_usd + ?, 8), unpriced_records = unpriced_records - 1
				WHERE bucket_start = ? AND provider = ? AND auth = ? AND auth_index = ?
				AND source_key = ? AND model = ? AND unpriced_records > 0`,
				r.BaseCostUSD, k.bucketStart, k.provider, k.auth, line.authIndex, k.sourceKey, k.model)); err != nil {
				return empty, err
			}
		}
	}
	if err := invalidateRepricedWindows(ctx, tx, chosen); err != nil {
		return empty, err
	}
	if err := tx.Commit(); err != nil {
		return empty, err
	}
	// Remote key sync is post-commit. A transient CPA failure cannot undo a
	// committed debit or cause a retry to debit it a second time.
	for _, id := range users {
		if _, err := a.userQuotaStatus(ctx, id); err != nil {
			log.Printf("reprice: reconcile quota for user %d: %v", id, err)
		}
	}
	return preview, nil
}

// Rebuild the plan from authoritative records for both GET and POST. The client
// selects fingerprints, never prices, amounts, charge IDs or quota owners.
func planRepricing(ctx context.Context, tx *database.Tx, filters UsageFilters, prices map[[2]string]ModelPrice, adminID int, now time.Time) (repricingPreview, []repricingLine, error) {
	preview := repricingPreview{Items: []repricingGroup{}}
	where, args := usageWhere(filters)
	rows, err := tx.QueryContext(ctx, `SELECT u.id, u.dedupe_key, u.timestamp, u.usage_username, u.api_key_description,
		u.provider, u.model, u.source_key, u.source, u.auth, u.auth_index, u.endpoint, u.request_service_tier,
		u.input_tokens, u.output_tokens, u.cached_tokens, u.cache_read_tokens, u.cache_creation_tokens,
		u.reasoning_tokens, u.total_tokens, u.cpa_metadata_json,
		CASE WHEN u.cpa_metadata_json IN ('', '{}')
		     OR (u.cache_read_tokens = 0 AND u.cached_tokens > 0 AND u.cpa_metadata_json LIKE '%"inconsistent"%')
		     THEN u.raw_json ELSE '' END,
		COALESCE(q.id,0), COALESCE(q.user_id,0),
		CASE WHEN owner.quota_daily_usd IS NOT NULL OR owner.quota_weekly_usd IS NOT NULL THEN 1 ELSE 0 END
		FROM (SELECT * FROM usage_records `+where+` AND unpriced = 1 AND failed = 0 AND cost_usd = 0) u
		LEFT JOIN user_quota_charges q ON q.usage_record_id = u.id
		LEFT JOIN users owner ON owner.id = q.user_id
		WHERE (q.id IS NULL AND NOT EXISTS (
			SELECT 1 FROM users pending WHERE pending.username = u.usage_username
			AND (pending.quota_daily_usd IS NOT NULL OR pending.quota_weekly_usd IS NOT NULL)
		)) OR (q.usage_dedupe_key = u.dedupe_key AND q.unpriced = 1 AND q.amount_usd = 0
		 AND owner.username = u.usage_username
		 AND q.limit_deducted_usd = 0 AND q.cards_deducted_usd = 0 AND q.uncovered_usd = 0)
		ORDER BY u.id`, args...)
	if err != nil {
		return preview, nil, err
	}
	defer rows.Close()
	var lines []repricingLine
	groups := map[[2]string]int{}
	for rows.Next() {
		var line repricingLine
		r := &line.record
		var timestamp string
		var username, description, provider, model, sourceKey, source, auth, authIndex, endpoint, tier sql.NullString
		if err := rows.Scan(&r.ID, &r.DedupeKey, &timestamp, &username, &description, &provider, &model,
			&sourceKey, &source, &auth, &authIndex, &endpoint, &tier, &r.InputTokens, &r.OutputTokens, &r.CachedTokens,
			&r.CacheReadTokens, &r.CacheCreationTokens, &r.ReasoningTokens, &r.TotalTokens, &r.CPAMetadataJSON,
			&r.RawJSON, &line.chargeID, &line.userID, &line.deduct); err != nil {
			return preview, nil, err
		}
		var ok bool
		r.Timestamp, ok = parseDBTime(timestamp)
		r.Model, r.Provider, r.RequestServiceTier = nullableString(model), nullableString(provider), nullableString(tier)
		price, priced := prices[modelPriceKey(model.String)]
		if !ok || !priced || r.DedupeKey == "" {
			preview.Skipped++
			continue
		}
		r.BaseCostUSD, r.CostUSD, r.QuotaMultiplier, r.Unpriced = calculateRecordPricing(*r, prices)
		// A priced-but-zero original request keeps the old skip behavior. A
		// positive original price settles successfully even at a zero multiplier.
		if r.Unpriced || !finitePositive(r.BaseCostUSD) || !finiteNonNegative(r.CostUSD) {
			preview.Skipped++
			continue
		}
		if len(lines) >= repricingBatchSize {
			preview.More = true
			break
		}
		r.CostStored, r.BaseCostStored, r.RawJSON, r.CPAMetadataJSON = true, true, "", ""
		line.priceID = price.ID
		line.authIndex = normalizedRollupDimension(authIndex)
		line.key = rollupKeyForUsage(*r, username, description, provider, model, sourceKey, source, auth, endpoint)
		key := [2]string{line.key.usageUsername, line.key.model}
		index, found := groups[key]
		if !found {
			index = len(preview.Items)
			groups[key] = index
			preview.Items = append(preview.Items, repricingGroup{Username: key[0], Model: key[1]})
		}
		item := &preview.Items[index]
		item.Records++
		item.CostUSD = mathRound(item.CostUSD+r.CostUSD, 8)
		if line.deduct {
			item.DeductedUSD = mathRound(item.DeductedUSD+r.CostUSD, 8)
		}
		// Bind the entire ordered set and its settlement terms to this administrator.
		data, err := json.Marshal([]any{item.Revision, adminID, quotaDay(now), key, r.ID, r.DedupeKey,
			line.userID, line.chargeID, line.deduct, price.ID, price.UpdatedAt,
			r.BaseCostUSD, r.QuotaMultiplier, r.CostUSD})
		if err != nil {
			return preview, nil, err
		}
		item.Revision = fmt.Sprintf("%x", sha256.Sum256(data))
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		return preview, nil, err
	}
	for i := range lines {
		key := lines[i].key
		lines[i].revision = preview.Items[groups[[2]string{key.usageUsername, key.model}]].Revision
	}
	return preview, lines, nil
}

func settleUsageLine(ctx context.Context, tx *database.Tx, line repricingLine, watermark int, admin *AuthUser, now time.Time) error {
	r, k := line.record, line.key
	// Ingestion commits the detail before creating a metered user's charge.
	// Do not convert a concurrent ledger insertion into a cost-only write.
	if line.chargeID == 0 && k.usageUsername != "" {
		var ledger int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_quota_charges WHERE usage_dedupe_key = ?`, r.DedupeKey).Scan(&ledger); err != nil {
			return err
		}
		if ledger != 0 {
			return repricingConflict()
		}
	}
	if err := requireRepricingUpdate(tx.ExecContext(ctx, `UPDATE usage_records SET cost_usd = ?, base_cost_usd = ?, quota_multiplier = ?, unpriced = 0
		WHERE id = ? AND dedupe_key = ? AND failed = 0 AND unpriced = 1 AND cost_usd = 0`,
		r.CostUSD, r.BaseCostUSD, r.QuotaMultiplier, r.ID, r.DedupeKey)); err != nil {
		return err
	}
	if r.ID <= watermark {
		// Adjust the original hour in place; older, already pruned records may
		// share it. Never delete or rebuild accounting aggregates from a subset.
		if err := requireRepricingUpdate(tx.ExecContext(ctx, `UPDATE usage_hourly_rollups
			SET cost_usd = ROUND(cost_usd + ?, 8), unpriced_records = unpriced_records - 1, updated_at = ?
			WHERE bucket_start = ? AND usage_username = ? AND api_key_description = ? AND provider = ?
			AND model = ? AND source_key = ? AND source = ? AND auth = ? AND endpoint = ? AND failed = 0 AND unpriced_records > 0`,
			r.CostUSD, dbTime(now), k.bucketStart, k.usageUsername, k.apiKeyDescription, k.provider, k.model,
			k.sourceKey, k.source, k.auth, k.endpoint)); err != nil {
			return err
		}
	}
	var deducted float64
	if line.chargeID != 0 {
		user, err := scanUser(tx.QueryRowContext(ctx, "SELECT "+userSelectColumns+" FROM users WHERE id = ?", quotaCardProgressMonthStart(now), line.userID))
		if err != nil {
			return err
		}
		if line.deduct == quotaIsUnlimited(user) {
			return repricingConflict()
		}
		if line.deduct {
			deducted = r.CostUSD
			if err := writeQuotaCharge(ctx, tx, quotaPeriodsAt(user, now), r, line.chargeID, now); err != nil {
				return err
			}
		} else {
			if err := requireRepricingUpdate(tx.ExecContext(ctx, `UPDATE user_quota_charges SET unpriced = 0, amount_usd = ?
				WHERE id = ? AND user_id = ? AND usage_record_id = ? AND amount_usd = 0 AND unpriced = 1`,
				r.CostUSD, line.chargeID, line.userID, r.ID)); err != nil {
				return err
			}
			if err := requireRepricingUpdate(tx.ExecContext(ctx, `UPDATE users SET quota_unpriced_records = quota_unpriced_records - 1,
				updated_at = ? WHERE id = ? AND quota_unpriced_records > 0`, dbTime(now), line.userID)); err != nil {
				return err
			}
		}
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO usage_repricing_audit (usage_dedupe_key, usage_record_id, usage_timestamp,
		usage_username, model, price_id, charge_id, cost_usd, base_cost_usd, quota_multiplier,
		deducted_usd, admin_id, admin_username, revision, confirmed_at)
		VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, 0), ?, ?, ?, ?, ?, ?, ?, ?)`, r.DedupeKey, r.ID, dbTime(r.Timestamp), k.usageUsername,
		k.model, line.priceID, line.chargeID, r.CostUSD, r.BaseCostUSD, r.QuotaMultiplier,
		deducted, admin.ID, admin.Username, line.revision, dbTime(now))
	return err
}

func invalidateRepricedWindows(ctx context.Context, tx *database.Tx, lines []repricingLine) error {
	// Compare-and-swap writers must also miss if their in-flight snapshot
	// predates the correction but hasn't reached these IDs yet.
	var raw string
	if err := tx.QueryRowContext(ctx, `SELECT snapshot FROM keeper_window_rollup_state WHERE id = 1`+tx.ForUpdate()).Scan(&raw); err != nil {
		return err
	}
	var state keeperWindowRollup
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		return fmt.Errorf("invalid credential usage checkpoint: %w", err)
	}
	for name, entry := range state.Entries {
		if entry.Usage.UnpricedRecords == 0 {
			continue
		}
		for _, line := range lines {
			if int64(line.record.ID) <= entry.Through && keeperRecordInQuotaWindow(line.record, &entry.Usage) {
				delete(state.Entries, name)
				break
			}
		}
	}
	state.UpdatedAt = time.Now()
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return requireRepricingUpdate(tx.ExecContext(ctx, `UPDATE keeper_window_rollup_state SET snapshot = ? WHERE id = 1 AND snapshot = ?`, string(data), raw))
}
