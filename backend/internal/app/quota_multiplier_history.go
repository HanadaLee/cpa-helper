package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"cpa-helper/backend/internal/platform/database"
)

type quotaMultiplierHistoryResult struct {
	Model      string  `json:"model"`
	Multiplier float64 `json:"multiplier"`
	Records    int     `json:"records"`
	OldCostUSD float64 `json:"old_cost_usd"`
	NewCostUSD float64 `json:"new_cost_usd"`
	DebitUSD   float64 `json:"debit_usd"`
	RefundUSD  float64 `json:"refund_usd"`
	Revision   string  `json:"revision"`
}

type quotaMultiplierHistoryPayload struct {
	Revision string `json:"revision"`
}

type quotaMultiplierPrice struct {
	ID         int
	Provider   string
	Model      string
	Multiplier float64
	UpdatedAt  string
}

type quotaMultiplierCharge struct {
	ID         int64
	Amount     float64
	Daily      float64
	Weekly     float64
	Limit      float64
	Cards      float64
	Uncovered  float64
	QuotaDay   string
	QuotaWeek  string
	CreatedAt  time.Time
	HasCreated bool
	ResetAfter bool
}

type quotaMultiplierUserState struct {
	ID       int
	Daily    *float64
	Weekly   *float64
	Day      string
	Week     string
	DayUsed  float64
	WeekUsed float64
	Dirty    bool
}

type quotaMultiplierCardState struct {
	ID          int
	UserID      int
	Kind        string
	Amount      float64
	Used        float64
	ExpiresAt   *time.Time
	ActivatedAt *time.Time
	RevokedAt   *time.Time
	Original    float64
}

type quotaMultiplierLine struct {
	record        UsageRecord
	key           usageRollupKey
	baseCost      float64
	basePresent   bool
	snapshot      float64
	oldCost       float64
	newCost       float64
	userID        int
	user          *quotaMultiplierUserState
	charge        quotaMultiplierCharge
	oldCharge     quotaMultiplierCharge
	hasCharge     bool
	deductions    map[int]float64
	oldDeductions map[int]float64
	debit         float64
	refund        float64
}

type quotaMultiplierHistoryPlan struct {
	result         quotaMultiplierHistoryResult
	price          quotaMultiplierPrice
	lines          []quotaMultiplierLine
	users          map[int]*quotaMultiplierUserState
	cards          map[int]*quotaMultiplierCardState
	cardUsers      map[int][]int
	cardDeductions map[int64]map[int]float64
}

func (a *App) handleQuotaMultiplierHistory(w http.ResponseWriter, r *http.Request, id int) error {
	admin, err := a.permissionUser(r.Context(), r, permissionModelsRepricingManage)
	if err != nil {
		return err
	}
	if id < 1 {
		return validationError("价格 ID 无效")
	}
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		result, err := a.previewQuotaMultiplierHistory(r.Context(), admin.ID, id)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, result)
		return nil
	case http.MethodPost:
		var payload quotaMultiplierHistoryPayload
		if err := decodeJSON(r, &payload); err != nil {
			return err
		}
		payload.Revision = strings.TrimSpace(payload.Revision)
		if payload.Revision == "" {
			return validationError("请先预览并确认当前倍率")
		}
		result, err := a.confirmQuotaMultiplierHistory(r.Context(), admin.ID, id, payload.Revision)
		if err != nil {
			return err
		}
		writeJSON(w, http.StatusOK, result)
		return nil
	default:
		return methodNotAllowed()
	}
}

func (a *App) previewQuotaMultiplierHistory(ctx context.Context, adminID, priceID int) (quotaMultiplierHistoryResult, error) {
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return quotaMultiplierHistoryResult{}, err
	}
	defer tx.Rollback()
	plan, err := a.planQuotaMultiplierHistory(ctx, tx, adminID, priceID, time.Now())
	if err != nil {
		return quotaMultiplierHistoryResult{}, err
	}
	return plan.result, nil
}

func (a *App) confirmQuotaMultiplierHistory(ctx context.Context, adminID, priceID int, revision string) (quotaMultiplierHistoryResult, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return quotaMultiplierHistoryResult{}, err
	}
	defer tx.Rollback()

	if tx.ForUpdate() != "" {
		if _, err := tx.ExecContext(ctx, `LOCK TABLE model_prices IN SHARE MODE`); err != nil {
			return quotaMultiplierHistoryResult{}, err
		}
		if err := tx.QueryRowContext(ctx, `SELECT id FROM model_prices WHERE id = ? FOR UPDATE`, priceID).Scan(&priceID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return quotaMultiplierHistoryResult{}, notFoundError("模型价格不存在")
			}
			return quotaMultiplierHistoryResult{}, err
		}
	}
	// The audit row is the idempotency fence. It is checked after the price
	// table lock, so concurrent confirmations for one price serialize here.
	var result quotaMultiplierHistoryResult
	err = tx.QueryRowContext(ctx, `SELECT model, multiplier, records, old_cost_usd, new_cost_usd
		FROM quota_multiplier_audit WHERE price_id = ? AND revision = ? AND admin_id = ? ORDER BY id DESC LIMIT 1`, priceID, revision, adminID).
		Scan(&result.Model, &result.Multiplier, &result.Records, &result.OldCostUSD, &result.NewCostUSD)
	if err == nil {
		result.Revision = revision
		return result, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return quotaMultiplierHistoryResult{}, err
	}

	// Lock owners in ordinary quota mutation order without building a second
	// in-memory copy of the entire request history. SQLite uses one writer.
	if tx.ForUpdate() != "" {
		if _, err := tx.ExecContext(ctx, `SELECT id FROM users WHERE id IN (
			SELECT q.user_id FROM usage_records u
			JOIN user_quota_charges q ON q.usage_record_id = u.id
			JOIN model_prices p ON p.id = ?
			WHERE lower(trim(u.model)) = lower(trim(p.model)) AND u.unpriced = 0
			  AND u.quota_multiplier <> p.quota_multiplier
		) ORDER BY id FOR UPDATE`, priceID); err != nil {
			return quotaMultiplierHistoryResult{}, err
		}
	}
	var watermark int
	if err := tx.QueryRowContext(ctx, `SELECT last_rolled_usage_id FROM usage_rollup_state WHERE id = 1`+tx.ForUpdate()).Scan(&watermark); err != nil {
		return quotaMultiplierHistoryResult{}, err
	}
	plan, err := a.planQuotaMultiplierHistory(ctx, tx, adminID, priceID, time.Now())
	if err != nil {
		return quotaMultiplierHistoryResult{}, err
	}
	if plan.result.Records == 0 || plan.result.Revision != revision {
		return quotaMultiplierHistoryResult{}, conflictError("倍率、用量或配额已变化，请刷新预览")
	}
	if err := applyQuotaMultiplierHistoryPlan(ctx, tx, &plan, watermark, adminID, time.Now()); err != nil {
		return quotaMultiplierHistoryResult{}, err
	}
	if err := insertQuotaMultiplierAudit(ctx, tx, plan.result, priceID, adminID); err != nil {
		return quotaMultiplierHistoryResult{}, err
	}
	// Credential windows use the unchanged base cost. Their persisted totals
	// may include requests past retention and must not be discarded here.
	if err := tx.Commit(); err != nil {
		return quotaMultiplierHistoryResult{}, err
	}

	a.invalidateUsageOptions()
	a.invalidateUsagePrices()
	for id := range plan.users {
		if _, err := a.userQuotaStatus(ctx, id); err != nil {
			log.Printf("quota multiplier history: reconcile quota for user %d: %v", id, err)
		}
	}
	return plan.result, nil
}

func (a *App) planQuotaMultiplierHistory(ctx context.Context, tx *database.Tx, adminID, priceID int, now time.Time) (quotaMultiplierHistoryPlan, error) {
	plan := quotaMultiplierHistoryPlan{
		users:          map[int]*quotaMultiplierUserState{},
		cards:          map[int]*quotaMultiplierCardState{},
		cardUsers:      map[int][]int{},
		cardDeductions: map[int64]map[int]float64{},
	}
	var err error
	plan.price, err = readQuotaMultiplierPrice(ctx, tx, priceID)
	if err != nil {
		return plan, err
	}
	if math.IsNaN(plan.price.Multiplier) || math.IsInf(plan.price.Multiplier, 0) || plan.price.Multiplier < 0 {
		return plan, fmt.Errorf("model_prices.quota_multiplier 无效")
	}
	prices, err := readPriceMap(ctx, tx)
	if err != nil {
		return plan, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT u.id, u.dedupe_key, CAST(u.timestamp AS TEXT), u.usage_username,
		       u.api_key_description, u.provider, u.model, u.source_key, u.source, u.auth, u.endpoint,
		       u.failed, u.cost_usd, u.base_cost_usd, COALESCE(u.quota_multiplier, 1),
		       q.id, q.user_id, q.amount_usd, q.daily_deducted_usd, q.weekly_deducted_usd,
		       q.limit_deducted_usd, q.cards_deducted_usd, q.uncovered_usd, q.quota_day, q.quota_week,
		       CAST(q.created_at AS TEXT),
		       owner.id, owner.quota_daily_usd, owner.quota_weekly_usd, owner.quota_day,
		       owner.quota_week, owner.quota_day_used_usd, owner.quota_week_used_usd,
		       CASE WHEN q.id IS NOT NULL AND EXISTS (
		           SELECT 1 FROM quota_resets reset_log
		           WHERE reset_log.user_id = q.user_id AND reset_log.created_at > q.created_at
		       ) THEN 1 ELSE 0 END
		FROM usage_records u
		LEFT JOIN users owner ON owner.username = u.usage_username
		LEFT JOIN user_quota_charges q ON q.usage_record_id = u.id AND q.user_id = owner.id
		WHERE lower(trim(u.model)) = lower(trim(?))
		  -- A failed token request may be billable. Failed per-call requests have zero base cost.
		  AND u.unpriced = 0 AND COALESCE(u.base_cost_usd, u.cost_usd) > 0
		  AND u.quota_multiplier <> ?
		ORDER BY u.id`, plan.price.Model, plan.price.Multiplier)
	if err != nil {
		return plan, err
	}
	defer rows.Close()
	for rows.Next() {
		line, user, err := scanQuotaMultiplierLine(rows, plan.price, prices)
		if err != nil {
			return plan, err
		}
		if line == nil {
			continue
		}
		if user != nil {
			if user.Daily != nil || user.Weekly != nil {
				if !line.hasCharge {
					// A metered detail without its original ledger is not safe
					// to turn into a cost-only correction.
					continue
				}
			}
			if existing, ok := plan.users[user.ID]; ok {
				user = existing
			} else {
				plan.users[user.ID] = user
			}
			line.user = user
			line.userID = user.ID
		}
		if !line.basePresent {
			line.baseCost = line.oldCost
		}
		line.newCost = mathRound(line.baseCost*plan.price.Multiplier, 8)
		if !finiteNonNegative(line.newCost) {
			return plan, validationError("倍率计算结果超出范围")
		}
		plan.lines = append(plan.lines, *line)
	}
	if err := rows.Err(); err != nil {
		return plan, err
	}
	if err := loadQuotaMultiplierCards(ctx, tx, &plan, now); err != nil {
		return plan, err
	}
	if err := loadQuotaMultiplierCardDeductions(ctx, tx, &plan); err != nil {
		return plan, err
	}
	for i := range plan.lines {
		line := &plan.lines[i]
		if values, ok := plan.cardDeductions[line.charge.ID]; ok {
			line.deductions = cloneFloatMap(values)
			line.oldDeductions = values
		}
	}
	plan.result.Model = plan.price.Model
	plan.result.Multiplier = plan.price.Multiplier
	plan.result.Records = len(plan.lines)
	for _, line := range plan.lines {
		plan.result.OldCostUSD = mathRound(plan.result.OldCostUSD+line.oldCost, 8)
		plan.result.NewCostUSD = mathRound(plan.result.NewCostUSD+line.newCost, 8)
	}
	plan.result.Revision = quotaMultiplierHistoryRevision(plan, adminID, now)
	applyQuotaMultiplierSimulation(&plan, now)
	for _, line := range plan.lines {
		plan.result.DebitUSD = mathRound(plan.result.DebitUSD+line.debit, 8)
		plan.result.RefundUSD = mathRound(plan.result.RefundUSD+line.refund, 8)
	}
	for _, line := range plan.lines {
		if len(line.deductions) > 0 {
			plan.cardDeductions[line.charge.ID] = line.deductions
		}
	}
	return plan, nil
}

func readQuotaMultiplierPrice(ctx context.Context, tx *database.Tx, priceID int) (quotaMultiplierPrice, error) {
	var price quotaMultiplierPrice
	query := `SELECT id, provider, model, quota_multiplier, CAST(updated_at AS TEXT) FROM model_prices WHERE id = ?`
	if err := tx.QueryRowContext(ctx, query, priceID).Scan(&price.ID, &price.Provider, &price.Model, &price.Multiplier, &price.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return quotaMultiplierPrice{}, notFoundError("模型价格不存在")
		}
		return quotaMultiplierPrice{}, err
	}
	return price, nil
}

func scanQuotaMultiplierLine(scanner interface{ Scan(...any) error }, price quotaMultiplierPrice, prices map[[2]string]ModelPrice) (*quotaMultiplierLine, *quotaMultiplierUserState, error) {
	var line quotaMultiplierLine
	var timestamp string
	var username, description, provider, model, sourceKey, source, auth, endpoint sql.NullString
	var baseCost, snapshot sql.NullFloat64
	var chargeID, chargeUserID sql.NullInt64
	var chargeAmount, chargeDaily, chargeWeekly, chargeLimit, chargeCards, chargeUncovered sql.NullFloat64
	var chargeDay, chargeWeek, chargeCreated sql.NullString
	var ownerID sql.NullInt64
	var ownerDaily, ownerWeekly sql.NullFloat64
	var ownerDay, ownerWeek sql.NullString
	var ownerDayUsed, ownerWeekUsed sql.NullFloat64
	var resetAfter int
	if err := scanner.Scan(&line.record.ID, &line.record.DedupeKey, &timestamp, &username, &description, &provider, &model,
		&sourceKey, &source, &auth, &endpoint, &line.record.Failed, &line.record.CostUSD, &baseCost, &snapshot,
		&chargeID, &chargeUserID, &chargeAmount, &chargeDaily, &chargeWeekly, &chargeLimit, &chargeCards, &chargeUncovered,
		&chargeDay, &chargeWeek, &chargeCreated, &ownerID, &ownerDaily, &ownerWeekly, &ownerDay, &ownerWeek,
		&ownerDayUsed, &ownerWeekUsed, &resetAfter); err != nil {
		return nil, nil, err
	}
	var ok bool
	line.record.Timestamp, ok = parseDBTime(timestamp)
	if !ok {
		return nil, nil, fmt.Errorf("usage record %d has invalid timestamp %q", line.record.ID, timestamp)
	}
	line.record.UsageUsername = nullableString(username)
	line.record.APIKeyDescription = nullableString(description)
	line.record.Provider = nullableString(provider)
	line.record.Model = nullableString(model)
	line.record.Source = nullableString(source)
	line.record.Auth = nullableString(auth)
	line.record.Endpoint = nullableString(endpoint)
	line.record.CostStored = true
	line.record.Unpriced = false
	line.oldCost = mathRound(line.record.CostUSD, 8)
	line.basePresent = baseCost.Valid
	if baseCost.Valid {
		line.baseCost = mathRound(baseCost.Float64, 8)
	}
	line.snapshot = snapshot.Float64
	if line.record.Model == nil || strings.TrimSpace(*line.record.Model) == "" {
		return nil, nil, nil
	}
	matched := findMatchingPrice(prices, line.record.Model)
	if matched == nil || matched.ID != price.ID {
		return nil, nil, nil
	}
	line.key = rollupKeyForUsage(line.record, username, description, provider, model, sourceKey, source, auth, endpoint)
	if chargeID.Valid {
		line.hasCharge = true
		line.charge.ID = chargeID.Int64
		line.charge.Amount = chargeAmount.Float64
		line.charge.Daily = chargeDaily.Float64
		line.charge.Weekly = chargeWeekly.Float64
		line.charge.Limit = chargeLimit.Float64
		if line.charge.Limit == 0 {
			line.charge.Limit = mathRound(maxQuotaAmount(line.charge.Daily, line.charge.Weekly), 8)
		}
		line.charge.Cards = chargeCards.Float64
		line.charge.Uncovered = chargeUncovered.Float64
		line.charge.QuotaDay = chargeDay.String
		line.charge.QuotaWeek = chargeWeek.String
		if parsed, valid := parseDBTime(chargeCreated.String); valid {
			line.charge.CreatedAt, line.charge.HasCreated = parsed, true
		}
		line.charge.ResetAfter = resetAfter != 0
		line.oldCharge = line.charge
	}
	var user *quotaMultiplierUserState
	if ownerID.Valid {
		user = &quotaMultiplierUserState{ID: int(ownerID.Int64), Day: ownerDay.String, Week: ownerWeek.String}
		user.Daily = nullableFloat(ownerDaily)
		user.Weekly = nullableFloat(ownerWeekly)
		if ownerDayUsed.Valid {
			user.DayUsed = ownerDayUsed.Float64
		}
		if ownerWeekUsed.Valid {
			user.WeekUsed = ownerWeekUsed.Float64
		}
	}
	return &line, user, nil
}

func loadQuotaMultiplierCards(ctx context.Context, tx *database.Tx, plan *quotaMultiplierHistoryPlan, now time.Time) error {
	ids := make([]int, 0, len(plan.users))
	for id := range plan.users {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for start := 0; start < len(ids); start += 500 {
		end := minInt(start+500, len(ids))
		placeholders := strings.TrimSuffix(strings.Repeat("?,", end-start), ",")
		args := make([]any, 0, end-start)
		for _, id := range ids[start:end] {
			args = append(args, id)
		}
		rows, err := tx.QueryContext(ctx, `SELECT id, user_id, kind, amount_usd, used_usd,
			CAST(expires_at AS TEXT), CAST(activated_at AS TEXT), CAST(revoked_at AS TEXT)
			FROM quota_cards WHERE user_id IN (`+placeholders+`) ORDER BY user_id, id`, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var card quotaMultiplierCardState
			var expires, activated, revoked sql.NullString
			if err := rows.Scan(&card.ID, &card.UserID, &card.Kind, &card.Amount, &card.Used, &expires, &activated, &revoked); err != nil {
				rows.Close()
				return err
			}
			card.ExpiresAt = timePtr(expires)
			card.ActivatedAt = timePtr(activated)
			card.RevokedAt = timePtr(revoked)
			card.Original = card.Used
			plan.cards[card.ID] = &card
			plan.cardUsers[card.UserID] = append(plan.cardUsers[card.UserID], card.ID)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}
	for userID := range plan.cardUsers {
		sort.SliceStable(plan.cardUsers[userID], func(i, j int) bool {
			left, right := plan.cards[plan.cardUsers[userID][i]], plan.cards[plan.cardUsers[userID][j]]
			return quotaMultiplierCardBefore(left, right)
		})
	}
	return nil
}

func loadQuotaMultiplierCardDeductions(ctx context.Context, tx *database.Tx, plan *quotaMultiplierHistoryPlan) error {
	chargeIDs := make([]int64, 0)
	seen := map[int64]bool{}
	for _, line := range plan.lines {
		if line.hasCharge && !seen[line.charge.ID] {
			seen[line.charge.ID] = true
			chargeIDs = append(chargeIDs, line.charge.ID)
		}
	}
	for start := 0; start < len(chargeIDs); start += 500 {
		end := minInt(start+500, len(chargeIDs))
		placeholders := strings.TrimSuffix(strings.Repeat("?,", end-start), ",")
		args := make([]any, 0, end-start)
		for _, id := range chargeIDs[start:end] {
			args = append(args, id)
		}
		rows, err := tx.QueryContext(ctx, `SELECT charge_id, card_id, amount_usd FROM quota_card_deductions
			WHERE charge_id IN (`+placeholders+`) ORDER BY charge_id, card_id`, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var chargeID int64
			var cardID int
			var amount float64
			if err := rows.Scan(&chargeID, &cardID, &amount); err != nil {
				rows.Close()
				return err
			}
			if plan.cardDeductions[chargeID] == nil {
				plan.cardDeductions[chargeID] = map[int]float64{}
			}
			plan.cardDeductions[chargeID][cardID] = amount
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}
	return nil
}

func applyQuotaMultiplierSimulation(plan *quotaMultiplierHistoryPlan, now time.Time) {
	for i := range plan.lines {
		line := &plan.lines[i]
		if line.user == nil {
			continue
		}
		if !line.hasCharge || quotaIsUnlimitedMultiplierUser(line.user) {
			continue
		}
		applyQuotaMultiplierDelta(line, plan, now)
	}
}

func applyQuotaMultiplierDelta(line *quotaMultiplierLine, plan *quotaMultiplierHistoryPlan, now time.Time) {
	delta := mathRound(line.newCost-line.oldCharge.Amount, 8)
	if math.Abs(delta) < 0.000000005 {
		line.charge.Amount = line.newCost
		return
	}
	user := quotaMultiplierEffectiveUser(line.user, now)
	day := !line.charge.ResetAfter && line.charge.QuotaDay == user.Day
	week := !line.charge.ResetAfter && line.charge.QuotaWeek == user.Week
	limits := UserRecord{QuotaDayUsedUSD: user.DayUsed, QuotaWeekUsedUSD: user.WeekUsed}
	if day {
		limits.QuotaDailyUSD = user.Daily
	}
	if week {
		limits.QuotaWeeklyUSD = user.Weekly
	}
	active := !quotaIsUnlimited(limits)
	expiry := quotaLimitExpiry(limits, now)
	// The same expiry order as ordinary charges, reversed for refunds. Zero
	// denotes the shared limit bucket; real card IDs are positive.
	cards := plan.cardUsers[user.ID]
	pos := sort.Search(len(cards), func(i int) bool {
		expires := plan.cards[cards[i]].ExpiresAt
		return expires == nil || !expires.Before(expiry)
	})
	bucket := func(i int) int {
		if i == pos {
			return 0
		}
		if i > pos {
			i--
		}
		return cards[i]
	}
	adjustLimit := func(amount float64) {
		line.charge.Limit = mathRound(line.charge.Limit+amount, 8)
		line.charge.Daily, line.charge.Weekly = line.charge.Limit, line.charge.Limit
		if !active || amount == 0 {
			return
		}
		if day {
			user.DayUsed = mathRound(maxQuotaAmount(user.DayUsed+amount, 0), 8)
		}
		if week {
			user.WeekUsed = mathRound(maxQuotaAmount(user.WeekUsed+amount, 0), 8)
		}
		user.Dirty = true
		*line.user = user
	}
	if delta > 0 {
		remaining := delta
		cardAdded := 0.0
		for i := 0; active && remaining > 0 && i <= len(cards); i++ {
			cardID := bucket(i)
			if cardID == 0 {
				added := minQuotaAmount(remaining, quotaLimitsRemaining(limits))
				adjustLimit(added)
				remaining = mathRound(remaining-added, 8)
				line.debit = mathRound(line.debit+added, 8)
				continue
			}
			card := plan.cards[cardID]
			if !quotaMultiplierCardAvailable(card, now) {
				continue
			}
			added := minQuotaAmount(remaining, maxQuotaAmount(card.Amount-card.Used, 0))
			if added <= 0 {
				continue
			}
			card.Used = mathRound(card.Used+added, 8)
			if line.deductions == nil {
				line.deductions = make(map[int]float64)
			}
			line.deductions[card.ID] = mathRound(line.deductions[card.ID]+added, 8)
			cardAdded = mathRound(cardAdded+added, 8)
			remaining = mathRound(remaining-added, 8)
			line.debit = mathRound(line.debit+added, 8)
		}
		line.charge.Cards = mathRound(line.charge.Cards+cardAdded, 8)
		line.charge.Uncovered = mathRound(line.charge.Uncovered+remaining, 8)
		line.charge.Amount = line.newCost
		return
	}

	need := mathRound(-delta, 8)
	// Never credit funds that were not deducted in the first place.
	uncoveredReturned := minQuotaAmount(need, line.charge.Uncovered)
	line.charge.Uncovered = mathRound(line.charge.Uncovered-uncoveredReturned, 8)
	need = mathRound(need-uncoveredReturned, 8)
	for i := len(cards); i >= 0 && need > 0; i-- {
		cardID := bucket(i)
		if cardID == 0 {
			returned := minQuotaAmount(need, line.charge.Limit)
			adjustLimit(-returned)
			if active {
				line.refund = mathRound(line.refund+returned, 8)
			}
			need = mathRound(need-returned, 8)
			continue
		}
		amount := line.deductions[cardID]
		if amount <= 0 {
			continue
		}
		card := plan.cards[cardID]
		if card == nil {
			continue
		}
		returned := minQuotaAmount(need, amount)
		card.Used = mathRound(maxQuotaAmount(card.Used-returned, 0), 8)
		line.deductions[cardID] = mathRound(amount-returned, 8)
		line.charge.Cards = mathRound(maxQuotaAmount(line.charge.Cards-returned, 0), 8)
		need = mathRound(need-returned, 8)
		if quotaMultiplierCardAvailable(card, now) {
			line.refund = mathRound(line.refund+returned, 8)
		}
	}
	if need > 0 {
		// Legacy ledgers can have a component sum lower than amount_usd. Keep
		// the new amount authoritative without inventing a quota refund.
		line.charge.Uncovered = 0
		line.charge.Limit = mathRound(maxQuotaAmount(line.newCost-line.charge.Cards, 0), 8)
		line.charge.Daily, line.charge.Weekly = line.charge.Limit, line.charge.Limit
	}
	line.charge.Amount = line.newCost
}

func applyQuotaMultiplierHistoryPlan(ctx context.Context, tx *database.Tx, plan *quotaMultiplierHistoryPlan, watermark, adminID int, now time.Time) error {
	for i := range plan.lines {
		line := &plan.lines[i]
		base := line.baseCost
		if !line.basePresent {
			base = line.oldCost
		}
		if err := requireRepricingUpdate(tx.ExecContext(ctx, `UPDATE usage_records
			SET base_cost_usd = COALESCE(base_cost_usd, ?), cost_usd = ?, quota_multiplier = ?
			WHERE id = ? AND dedupe_key = ? AND unpriced = 0
			  AND cost_usd = ? AND COALESCE(quota_multiplier, 1) = ?
			  AND (base_cost_usd IS NULL OR base_cost_usd = ?)`, base, line.newCost, plan.price.Multiplier,
			line.record.ID, line.record.DedupeKey, line.oldCost, line.snapshot, line.baseCost)); err != nil {
			return err
		}
		if int64(line.record.ID) <= int64(watermark) {
			if err := requireRepricingUpdate(tx.ExecContext(ctx, `UPDATE usage_hourly_rollups
				SET cost_usd = ROUND(cost_usd + ?, 8), updated_at = ?
				WHERE bucket_start = ? AND usage_username = ? AND api_key_description = ? AND provider = ?
				  AND model = ? AND source_key = ? AND source = ? AND auth = ? AND endpoint = ? AND failed = ?`,
				mathRound(line.newCost-line.oldCost, 8), dbTime(now), line.key.bucketStart, line.key.usageUsername,
				line.key.apiKeyDescription, line.key.provider, line.key.model, line.key.sourceKey, line.key.source,
				line.key.auth, line.key.endpoint, line.key.failed)); err != nil {
				return err
			}
		}
		if line.hasCharge {
			if err := requireRepricingUpdate(tx.ExecContext(ctx, `UPDATE user_quota_charges SET amount_usd = ?,
				daily_deducted_usd = ?, weekly_deducted_usd = ?, limit_deducted_usd = ?,
				cards_deducted_usd = ?, uncovered_usd = ?
				WHERE id = ? AND usage_record_id = ? AND user_id = ? AND amount_usd = ?
				  AND daily_deducted_usd = ? AND weekly_deducted_usd = ? AND limit_deducted_usd = ?
				  AND cards_deducted_usd = ? AND uncovered_usd = ?`,
				line.charge.Amount, line.charge.Daily, line.charge.Weekly, line.charge.Limit,
				line.charge.Cards, line.charge.Uncovered, line.charge.ID, line.record.ID, line.userID,
				line.oldCharge.Amount, line.oldCharge.Daily, line.oldCharge.Weekly, line.oldCharge.Limit,
				line.oldCharge.Cards, line.oldCharge.Uncovered)); err != nil {
				return err
			}
		}
	}
	for _, user := range plan.users {
		if !user.Dirty {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET quota_day = ?, quota_day_used_usd = ?,
			quota_week = ?, quota_week_used_usd = ?, updated_at = ? WHERE id = ?`, user.Day,
			mathRound(user.DayUsed, 8), user.Week, mathRound(user.WeekUsed, 8), dbTime(now), user.ID); err != nil {
			return err
		}
	}
	for _, card := range plan.cards {
		if math.Abs(card.Used-card.Original) < 0.000000005 {
			continue
		}
		if err := requireRepricingUpdate(tx.ExecContext(ctx, `UPDATE quota_cards SET used_usd = ?, updated_at = ?
			WHERE id = ? AND used_usd = ?`, mathRound(card.Used, 8), dbTime(now), card.ID, card.Original)); err != nil {
			return err
		}
	}
	for chargeID, deductions := range plan.cardDeductions {
		for cardID, amount := range deductions {
			if amount <= 0.000000005 {
				if _, err := tx.ExecContext(ctx, `DELETE FROM quota_card_deductions WHERE charge_id = ? AND card_id = ?`, chargeID, cardID); err != nil {
					return err
				}
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO quota_card_deductions(card_id, charge_id, amount_usd, created_at)
				VALUES (?, ?, ?, ?) ON CONFLICT(card_id, charge_id) DO UPDATE SET amount_usd = excluded.amount_usd`,
				cardID, chargeID, mathRound(amount, 8), dbTime(now)); err != nil {
				return err
			}
		}
	}
	return nil
}

func insertQuotaMultiplierAudit(ctx context.Context, tx *database.Tx, result quotaMultiplierHistoryResult, priceID, adminID int) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO quota_multiplier_audit
		(price_id, model, multiplier, records, old_cost_usd, new_cost_usd, admin_id, revision, confirmed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, priceID, result.Model, result.Multiplier, result.Records,
		result.OldCostUSD, result.NewCostUSD, adminID, result.Revision, dbTime(time.Now()))
	return err
}

func quotaMultiplierHistoryRevision(plan quotaMultiplierHistoryPlan, adminID int, now time.Time) string {
	h := sha256.New()
	write := func(parts ...string) {
		for _, part := range parts {
			fmt.Fprintf(h, "%d:%s|", len(part), part)
		}
		_, _ = h.Write([]byte{'\n'})
	}
	write("admin", strconv.Itoa(adminID), "price", strconv.Itoa(plan.price.ID), plan.price.Provider, plan.price.Model,
		floatString(plan.price.Multiplier), plan.price.UpdatedAt, quotaDay(now), quotaWeek(now))
	for _, line := range plan.lines {
		base := "NULL"
		if line.basePresent {
			base = floatString(line.baseCost)
		}
		write("record", strconv.Itoa(line.record.ID), line.record.DedupeKey, dbTime(line.record.Timestamp),
			floatString(line.oldCost), base, floatString(line.snapshot), strconv.FormatInt(line.charge.ID, 10),
			floatString(line.oldCharge.Amount), floatString(line.oldCharge.Limit), floatString(line.oldCharge.Cards),
			floatString(line.oldCharge.Uncovered), line.oldCharge.QuotaDay, line.oldCharge.QuotaWeek,
			strconv.FormatBool(line.oldCharge.ResetAfter))
		cardIDs := make([]int, 0, len(line.oldDeductions))
		for cardID := range line.oldDeductions {
			cardIDs = append(cardIDs, cardID)
		}
		sort.Ints(cardIDs)
		for _, cardID := range cardIDs {
			write("deduction", strconv.FormatInt(line.charge.ID, 10), strconv.Itoa(cardID), floatString(line.oldDeductions[cardID]))
		}
	}
	userIDs := make([]int, 0, len(plan.users))
	for id := range plan.users {
		userIDs = append(userIDs, id)
	}
	sort.Ints(userIDs)
	for _, id := range userIDs {
		user := plan.users[id]
		write("user", strconv.Itoa(id), floatPtrString(user.Daily), floatPtrString(user.Weekly), user.Day, user.Week,
			floatString(user.DayUsed), floatString(user.WeekUsed))
	}
	cardIDs := make([]int, 0, len(plan.cards))
	for id := range plan.cards {
		cardIDs = append(cardIDs, id)
	}
	sort.Ints(cardIDs)
	for _, id := range cardIDs {
		card := plan.cards[id]
		write("card", strconv.Itoa(id), strconv.Itoa(card.UserID), card.Kind, floatString(card.Amount),
			strconv.FormatBool(card.ExpiresAt != nil && !card.ExpiresAt.After(now)),
			floatString(card.Used), timePtrString(card.ExpiresAt), timePtrString(card.ActivatedAt), timePtrString(card.RevokedAt))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func quotaMultiplierEffectiveUser(user *quotaMultiplierUserState, now time.Time) quotaMultiplierUserState {
	effective := *user
	if effective.Day != quotaDay(now) {
		effective.Day = quotaDay(now)
		effective.DayUsed = 0
	}
	if effective.Week != quotaWeek(now) {
		effective.Week = quotaWeek(now)
		effective.WeekUsed = 0
	}
	return effective
}

func quotaIsUnlimitedMultiplierUser(user *quotaMultiplierUserState) bool {
	return user == nil || (user.Daily == nil && user.Weekly == nil)
}

func quotaMultiplierCardAvailable(card *quotaMultiplierCardState, now time.Time) bool {
	return card != nil && card.Kind == "credit" && card.ActivatedAt != nil && card.RevokedAt == nil &&
		(card.ExpiresAt == nil || card.ExpiresAt.After(now)) && card.Amount > card.Used
}

func quotaMultiplierCardBefore(left, right *quotaMultiplierCardState) bool {
	if left.ExpiresAt == nil && right.ExpiresAt != nil {
		return false
	}
	if left.ExpiresAt != nil && right.ExpiresAt == nil {
		return true
	}
	if left.ExpiresAt != nil && right.ExpiresAt != nil && !left.ExpiresAt.Equal(*right.ExpiresAt) {
		return left.ExpiresAt.Before(*right.ExpiresAt)
	}
	return left.ID < right.ID
}

func cloneFloatMap(source map[int]float64) map[int]float64 {
	result := make(map[int]float64, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func floatString(value float64) string {
	return strconv.FormatFloat(value, 'g', -1, 64)
}

func floatPtrString(value *float64) string {
	if value == nil {
		return "NULL"
	}
	return floatString(*value)
}

func timePtrString(value *time.Time) string {
	if value == nil {
		return "NULL"
	}
	return dbTime(*value)
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}
