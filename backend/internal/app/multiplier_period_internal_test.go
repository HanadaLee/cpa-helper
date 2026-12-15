package app

import (
	"context"
	"math"
	"testing"
	"time"
)

// These tests use a fixed Wednesday so the card, reset and daily-boundary
// assertions are independent of when the suite runs.
func multiplierHistoryEdgeNow() time.Time {
	return time.Date(2026, time.December, 16, 10, 0, 0, 0, appTimeLocation)
}

func runMultiplierHistoryEdgeEngines(t *testing.T, test func(*testing.T, *App)) {
	t.Helper()
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			if engine == "postgres" {
				t.Setenv("CPA_HELPER_DATABASE_URL", isolatedPostgres(t))
			} else {
				t.Setenv("CPA_HELPER_DATABASE_URL", "")
			}
			test(t, newQuotaTestApp(t))
		})
	}
}

func setMultiplierHistoryEdgeUserQuota(t *testing.T, a *App, userID int, daily, weekly, dayUsed, weekUsed float64, day, week string) {
	t.Helper()
	if _, err := a.db.Exec(`UPDATE users SET quota_daily_usd = ?, quota_weekly_usd = ?,
		quota_day = ?, quota_day_used_usd = ?, quota_week = ?, quota_week_used_usd = ? WHERE id = ?`,
		daily, weekly, day, dayUsed, week, weekUsed, userID); err != nil {
		t.Fatal(err)
	}
}

func seedMultiplierHistoryEdgePrice(t *testing.T, a *App, model string, multiplier float64) int {
	t.Helper()
	if _, err := a.db.Exec(`INSERT INTO model_prices (
		provider, model, input_usd_per_million, output_usd_per_million,
		cache_read_usd_per_million, cache_creation_usd_per_million, quota_multiplier, updated_at
	) VALUES ('openai', ?, 1, 0, 0, 0, ?, ?)`, model, multiplier, dbTime(multiplierHistoryEdgeNow())); err != nil {
		t.Fatal(err)
	}
	var id int
	if err := a.db.QueryRow(`SELECT id FROM model_prices WHERE model = ?`, model).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func setMultiplierHistoryEdgePriceMultiplier(t *testing.T, a *App, priceID int, multiplier float64, at time.Time) {
	t.Helper()
	if _, err := a.db.Exec(`UPDATE model_prices SET quota_multiplier = ?, updated_at = ? WHERE id = ?`, multiplier, dbTime(at), priceID); err != nil {
		t.Fatal(err)
	}
}

func seedMultiplierHistoryEdgeCard(t *testing.T, a *App, userID int, amount, used float64, expires *time.Time, activated, createdAt time.Time) int {
	t.Helper()
	result, err := a.db.InsertContext(context.Background(), `INSERT INTO quota_cards (
		user_id, kind, name, amount_usd, used_usd, expires_at, activated_at, created_at, updated_at
	) VALUES (?, 'credit', 'edge card', ?, ?, ?, ?, ?, ?)`, userID, amount, used,
		dbTimePtr(expires), dbTime(activated), dbTime(createdAt), dbTime(createdAt))
	if err != nil {
		t.Fatal(err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return int(id)
}

type multiplierHistoryEdgeCharge struct {
	dedupe          string
	model           string
	username        string
	createdAt       time.Time
	amount          float64
	daily           float64
	weekly          float64
	limit           float64
	cards           float64
	uncovered       float64
	day             string
	week            string
	cardAllocations map[int]float64
}

func seedMultiplierHistoryEdgeCharge(t *testing.T, a *App, userID int, spec multiplierHistoryEdgeCharge) (int, int) {
	t.Helper()
	createdAt := dbTime(spec.createdAt)
	usage, err := a.db.InsertContext(context.Background(), `INSERT INTO usage_records (
		created_at, timestamp, usage_username, provider, model, failed, input_tokens, total_tokens,
		cost_usd, base_cost_usd, quota_multiplier, unpriced, dedupe_key, raw_json
	) VALUES (?, ?, ?, 'openai', ?, 0, 1000000, 1000000, ?, ?, 1, 0, ?, '{}')`,
		createdAt, createdAt, spec.username, spec.model, spec.amount, spec.amount, spec.dedupe)
	if err != nil {
		t.Fatal(err)
	}
	recordID, err := usage.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	charge, err := a.db.InsertContext(context.Background(), `INSERT INTO user_quota_charges (
		usage_record_id, usage_dedupe_key, usage_timestamp, user_id, usage_username, amount_usd,
		daily_deducted_usd, weekly_deducted_usd, limit_deducted_usd, cards_deducted_usd,
		uncovered_usd, unpriced, quota_day, quota_week, quota_month, created_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, '', ?)`,
		recordID, spec.dedupe, createdAt, userID, spec.username, spec.amount,
		spec.daily, spec.weekly, spec.limit, spec.cards, spec.uncovered, spec.day, spec.week, createdAt)
	if err != nil {
		t.Fatal(err)
	}
	chargeID, err := charge.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	for cardID, amount := range spec.cardAllocations {
		if _, err := a.db.InsertContext(context.Background(), `INSERT INTO quota_card_deductions
			(card_id, charge_id, amount_usd, created_at) VALUES (?, ?, ?, ?)`,
			cardID, chargeID, amount, createdAt); err != nil {
			t.Fatal(err)
		}
	}
	return int(recordID), int(chargeID)
}

func applyMultiplierHistoryEdgeAt(t *testing.T, a *App, priceID int, now time.Time) (quotaMultiplierHistoryResult, error) {
	t.Helper()
	ctx := context.Background()
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return quotaMultiplierHistoryResult{}, err
	}
	defer tx.Rollback()
	var watermark int
	if err := tx.QueryRowContext(ctx, `SELECT last_rolled_usage_id FROM usage_rollup_state WHERE id = 1`+tx.ForUpdate()).Scan(&watermark); err != nil {
		return quotaMultiplierHistoryResult{}, err
	}
	plan, err := a.planQuotaMultiplierHistory(ctx, tx, 77, priceID, now)
	if err != nil {
		return quotaMultiplierHistoryResult{}, err
	}
	if err := applyQuotaMultiplierHistoryPlan(ctx, tx, &plan, watermark, 77, now); err != nil {
		return quotaMultiplierHistoryResult{}, err
	}
	if err := insertQuotaMultiplierAudit(ctx, tx, plan.result, priceID, 77); err != nil {
		return quotaMultiplierHistoryResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return quotaMultiplierHistoryResult{}, err
	}
	return plan.result, nil
}

type multiplierHistoryEdgeChargeRow struct {
	amount, daily, weekly, limit, cards, uncovered float64
}

func readMultiplierHistoryEdgeCharge(t *testing.T, a *App, chargeID int) multiplierHistoryEdgeChargeRow {
	t.Helper()
	var row multiplierHistoryEdgeChargeRow
	if err := a.db.QueryRow(`SELECT amount_usd, daily_deducted_usd, weekly_deducted_usd,
		limit_deducted_usd, cards_deducted_usd, uncovered_usd FROM user_quota_charges WHERE id = ?`, chargeID).
		Scan(&row.amount, &row.daily, &row.weekly, &row.limit, &row.cards, &row.uncovered); err != nil {
		t.Fatal(err)
	}
	return row
}

func readMultiplierHistoryEdgeUserUsed(t *testing.T, a *App, userID int) (float64, float64) {
	t.Helper()
	var dayUsed, weekUsed float64
	if err := a.db.QueryRow(`SELECT quota_day_used_usd, quota_week_used_usd FROM users WHERE id = ?`, userID).
		Scan(&dayUsed, &weekUsed); err != nil {
		t.Fatal(err)
	}
	return dayUsed, weekUsed
}

func readMultiplierHistoryEdgeCard(t *testing.T, a *App, cardID int) float64 {
	t.Helper()
	var used float64
	if err := a.db.QueryRow(`SELECT used_usd FROM quota_cards WHERE id = ?`, cardID).Scan(&used); err != nil {
		t.Fatal(err)
	}
	return used
}

func readMultiplierHistoryEdgeCardDeduction(t *testing.T, a *App, cardID, chargeID int) float64 {
	t.Helper()
	var amount float64
	if err := a.db.QueryRow(`SELECT COALESCE(SUM(amount_usd), 0) FROM quota_card_deductions
		WHERE card_id = ? AND charge_id = ?`, cardID, chargeID).Scan(&amount); err != nil {
		t.Fatal(err)
	}
	return amount
}

func requireMultiplierHistoryEdgeAmount(t *testing.T, label string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 0.00000001 {
		t.Errorf("%s = %.8f, want %.8f", label, got, want)
	}
}

func TestQuotaMultiplierHistoryDebitsEarlierExpiringCardBeforeLimit(t *testing.T) {
	runMultiplierHistoryEdgeEngines(t, func(t *testing.T, a *App) {
		now := multiplierHistoryEdgeNow()
		day, week := quotaDay(now), quotaWeek(now)
		userID := seedQuotaTestUser(t, a, "edge-card-priority")
		setMultiplierHistoryEdgeUserQuota(t, a, userID, 10, 10, 1, 1, day, week)
		model := "edge-card-priority-model"
		priceID := seedMultiplierHistoryEdgePrice(t, a, model, 1)
		_, chargeID := seedMultiplierHistoryEdgeCharge(t, a, userID, multiplierHistoryEdgeCharge{
			dedupe: "edge-card-priority-charge", model: model, username: "edge-card-priority",
			createdAt: now.Add(-time.Minute), amount: 1, daily: 1, weekly: 1, limit: 1, day: day, week: week,
		})

		cardExpiry := now.Add(time.Hour)
		dayEnd, _ := quotaPeriodEnds(now)
		if !cardExpiry.Before(dayEnd) {
			t.Fatalf("card expiry %v must precede daily limit expiry %v", cardExpiry, dayEnd)
		}
		cardID := seedMultiplierHistoryEdgeCard(t, a, userID, 2, 0, &cardExpiry, now.Add(-time.Hour), now.Add(-2*time.Hour))
		setMultiplierHistoryEdgePriceMultiplier(t, a, priceID, 2, now)

		result, err := applyMultiplierHistoryEdgeAt(t, a, priceID, now)
		if err != nil {
			t.Fatal(err)
		}
		requireMultiplierHistoryEdgeAmount(t, "new cost", result.NewCostUSD, 2)
		requireMultiplierHistoryEdgeAmount(t, "debit", result.DebitUSD, 1)
		requireMultiplierHistoryEdgeAmount(t, "refund", result.RefundUSD, 0)

		charge := readMultiplierHistoryEdgeCharge(t, a, chargeID)
		requireMultiplierHistoryEdgeAmount(t, "charge amount", charge.amount, 2)
		requireMultiplierHistoryEdgeAmount(t, "charge limit", charge.limit, 1)
		requireMultiplierHistoryEdgeAmount(t, "charge cards", charge.cards, 1)
		requireMultiplierHistoryEdgeAmount(t, "charge uncovered", charge.uncovered, 0)
		requireMultiplierHistoryEdgeAmount(t, "card used", readMultiplierHistoryEdgeCard(t, a, cardID), 1)
		requireMultiplierHistoryEdgeAmount(t, "card deduction", readMultiplierHistoryEdgeCardDeduction(t, a, cardID, chargeID), 1)
		dayUsed, weekUsed := readMultiplierHistoryEdgeUserUsed(t, a, userID)
		requireMultiplierHistoryEdgeAmount(t, "daily used", dayUsed, 1)
		requireMultiplierHistoryEdgeAmount(t, "weekly used", weekUsed, 1)
	})
}

func TestQuotaMultiplierHistoryRefundClearsUncoveredBeforePaidResources(t *testing.T) {
	runMultiplierHistoryEdgeEngines(t, func(t *testing.T, a *App) {
		now := multiplierHistoryEdgeNow()
		day, week := quotaDay(now), quotaWeek(now)
		userID := seedQuotaTestUser(t, a, "edge-uncovered-refund")
		setMultiplierHistoryEdgeUserQuota(t, a, userID, 1, 1, 1, 1, day, week)
		model := "edge-uncovered-refund-model"
		priceID := seedMultiplierHistoryEdgePrice(t, a, model, 1)
		cardExpiry := now.Add(time.Hour)
		cardID := seedMultiplierHistoryEdgeCard(t, a, userID, 1, 1, &cardExpiry, now.Add(-2*time.Hour), now.Add(-3*time.Hour))
		_, chargeID := seedMultiplierHistoryEdgeCharge(t, a, userID, multiplierHistoryEdgeCharge{
			dedupe: "edge-uncovered-refund-charge", model: model, username: "edge-uncovered-refund",
			createdAt: now.Add(-time.Minute), amount: 3, daily: 1, weekly: 1, limit: 1, cards: 1, uncovered: 1,
			day: day, week: week, cardAllocations: map[int]float64{cardID: 1},
		})

		// A reduction exactly equal to the old uncovered amount must not refund
		// a card or daily/weekly quota.
		setMultiplierHistoryEdgePriceMultiplier(t, a, priceID, 2.0/3.0, now)
		first, err := applyMultiplierHistoryEdgeAt(t, a, priceID, now)
		if err != nil {
			t.Fatal(err)
		}
		requireMultiplierHistoryEdgeAmount(t, "first new cost", first.NewCostUSD, 2)
		requireMultiplierHistoryEdgeAmount(t, "first refund", first.RefundUSD, 0)
		charge := readMultiplierHistoryEdgeCharge(t, a, chargeID)
		requireMultiplierHistoryEdgeAmount(t, "first amount", charge.amount, 2)
		requireMultiplierHistoryEdgeAmount(t, "first uncovered", charge.uncovered, 0)
		requireMultiplierHistoryEdgeAmount(t, "first limit", charge.limit, 1)
		requireMultiplierHistoryEdgeAmount(t, "first cards", charge.cards, 1)
		requireMultiplierHistoryEdgeAmount(t, "first card used", readMultiplierHistoryEdgeCard(t, a, cardID), 1)
		requireMultiplierHistoryEdgeAmount(t, "first card deduction", readMultiplierHistoryEdgeCardDeduction(t, a, cardID, chargeID), 1)
		dayUsed, weekUsed := readMultiplierHistoryEdgeUserUsed(t, a, userID)
		requireMultiplierHistoryEdgeAmount(t, "first daily used", dayUsed, 1)
		requireMultiplierHistoryEdgeAmount(t, "first weekly used", weekUsed, 1)

		// The next reduction must come from the paid limit/card components and
		// keep the component ledger and running totals in sync.
		setMultiplierHistoryEdgePriceMultiplier(t, a, priceID, 0.5/3.0, now)
		second, err := applyMultiplierHistoryEdgeAt(t, a, priceID, now)
		if err != nil {
			t.Fatal(err)
		}
		requireMultiplierHistoryEdgeAmount(t, "second new cost", second.NewCostUSD, 0.5)
		requireMultiplierHistoryEdgeAmount(t, "second refund", second.RefundUSD, 1.5)
		charge = readMultiplierHistoryEdgeCharge(t, a, chargeID)
		requireMultiplierHistoryEdgeAmount(t, "second amount", charge.amount, 0.5)
		requireMultiplierHistoryEdgeAmount(t, "second uncovered", charge.uncovered, 0)
		requireMultiplierHistoryEdgeAmount(t, "second component sum", charge.limit+charge.cards, 0.5)
		requireMultiplierHistoryEdgeAmount(t, "second card used", readMultiplierHistoryEdgeCard(t, a, cardID), charge.cards)
		requireMultiplierHistoryEdgeAmount(t, "second card deduction", readMultiplierHistoryEdgeCardDeduction(t, a, cardID, chargeID), charge.cards)
		dayUsed, weekUsed = readMultiplierHistoryEdgeUserUsed(t, a, userID)
		requireMultiplierHistoryEdgeAmount(t, "second daily used", dayUsed, charge.limit)
		requireMultiplierHistoryEdgeAmount(t, "second weekly used", weekUsed, charge.limit)
	})
}

func TestQuotaMultiplierHistoryRefundsLimitAfterClearingUncovered(t *testing.T) {
	runMultiplierHistoryEdgeEngines(t, func(t *testing.T, a *App) {
		now := multiplierHistoryEdgeNow()
		day, week := quotaDay(now), quotaWeek(now)
		userID := seedQuotaTestUser(t, a, "edge-limit-refund")
		setMultiplierHistoryEdgeUserQuota(t, a, userID, 1, 1, 1, 1, day, week)
		model := "edge-limit-refund-model"
		priceID := seedMultiplierHistoryEdgePrice(t, a, model, 1)
		_, chargeID := seedMultiplierHistoryEdgeCharge(t, a, userID, multiplierHistoryEdgeCharge{
			dedupe: "edge-limit-refund-charge", model: model, username: "edge-limit-refund",
			createdAt: now.Add(-time.Minute), amount: 2, daily: 1, weekly: 1, limit: 1, uncovered: 1,
			day: day, week: week,
		})

		setMultiplierHistoryEdgePriceMultiplier(t, a, priceID, 0.5, now)
		result, err := applyMultiplierHistoryEdgeAt(t, a, priceID, now)
		if err != nil {
			t.Fatal(err)
		}
		requireMultiplierHistoryEdgeAmount(t, "new cost", result.NewCostUSD, 1)
		requireMultiplierHistoryEdgeAmount(t, "refund", result.RefundUSD, 0)
		charge := readMultiplierHistoryEdgeCharge(t, a, chargeID)
		requireMultiplierHistoryEdgeAmount(t, "amount", charge.amount, 1)
		requireMultiplierHistoryEdgeAmount(t, "uncovered", charge.uncovered, 0)
		requireMultiplierHistoryEdgeAmount(t, "limit", charge.limit, 1)
		dayUsed, weekUsed := readMultiplierHistoryEdgeUserUsed(t, a, userID)
		requireMultiplierHistoryEdgeAmount(t, "daily used", dayUsed, 1)
		requireMultiplierHistoryEdgeAmount(t, "weekly used", weekUsed, 1)

		setMultiplierHistoryEdgePriceMultiplier(t, a, priceID, 0, now)
		result, err = applyMultiplierHistoryEdgeAt(t, a, priceID, now)
		if err != nil {
			t.Fatal(err)
		}
		requireMultiplierHistoryEdgeAmount(t, "final cost", result.NewCostUSD, 0)
		requireMultiplierHistoryEdgeAmount(t, "final refund", result.RefundUSD, 1)
		charge = readMultiplierHistoryEdgeCharge(t, a, chargeID)
		requireMultiplierHistoryEdgeAmount(t, "final amount", charge.amount, 0)
		requireMultiplierHistoryEdgeAmount(t, "final limit", charge.limit, 0)
		requireMultiplierHistoryEdgeAmount(t, "final uncovered", charge.uncovered, 0)
		dayUsed, weekUsed = readMultiplierHistoryEdgeUserUsed(t, a, userID)
		requireMultiplierHistoryEdgeAmount(t, "final daily used", dayUsed, 0)
		requireMultiplierHistoryEdgeAmount(t, "final weekly used", weekUsed, 0)
	})
}

func TestQuotaMultiplierHistoryAfterResetDoesNotConsumeCurrentQuotaOrNewCard(t *testing.T) {
	runMultiplierHistoryEdgeEngines(t, func(t *testing.T, a *App) {
		now := multiplierHistoryEdgeNow()
		day, week := quotaDay(now), quotaWeek(now)
		userID := seedQuotaTestUser(t, a, "edge-reset-history")
		setMultiplierHistoryEdgeUserQuota(t, a, userID, 10, 10, 0, 0, day, week)
		model := "edge-reset-history-model"
		priceID := seedMultiplierHistoryEdgePrice(t, a, model, 1)
		chargeCreated := now.Add(-time.Hour)
		_, chargeID := seedMultiplierHistoryEdgeCharge(t, a, userID, multiplierHistoryEdgeCharge{
			dedupe: "edge-reset-history-charge", model: model, username: "edge-reset-history",
			createdAt: chargeCreated, amount: 1, daily: 1, weekly: 1, limit: 1, day: day, week: week,
		})
		resetAt := now.Add(-10 * time.Minute)
		if _, err := a.db.Exec(`INSERT INTO quota_resets
			(user_id, actor_id, daily_used_usd, weekly_used_usd, quota_day, quota_week, created_at)
			VALUES (?, ?, 1, 1, ?, ?, ?)`, userID, userID, day, week, dbTime(resetAt)); err != nil {
			t.Fatal(err)
		}
		// The card was issued after the reset and must not absorb a historical
		// adjustment to a charge that predates the reset.
		newCardID := seedMultiplierHistoryEdgeCard(t, a, userID, 5, 0, nil, resetAt.Add(time.Second), resetAt.Add(2*time.Second))
		setMultiplierHistoryEdgePriceMultiplier(t, a, priceID, 2, now)

		result, err := applyMultiplierHistoryEdgeAt(t, a, priceID, now)
		if err != nil {
			t.Fatal(err)
		}
		requireMultiplierHistoryEdgeAmount(t, "new cost", result.NewCostUSD, 2)
		requireMultiplierHistoryEdgeAmount(t, "debit", result.DebitUSD, 0)
		requireMultiplierHistoryEdgeAmount(t, "refund", result.RefundUSD, 0)
		charge := readMultiplierHistoryEdgeCharge(t, a, chargeID)
		requireMultiplierHistoryEdgeAmount(t, "amount", charge.amount, 2)
		requireMultiplierHistoryEdgeAmount(t, "limit", charge.limit, 1)
		requireMultiplierHistoryEdgeAmount(t, "cards", charge.cards, 0)
		requireMultiplierHistoryEdgeAmount(t, "uncovered", charge.uncovered, 1)
		requireMultiplierHistoryEdgeAmount(t, "new card used", readMultiplierHistoryEdgeCard(t, a, newCardID), 0)
		dayUsed, weekUsed := readMultiplierHistoryEdgeUserUsed(t, a, userID)
		requireMultiplierHistoryEdgeAmount(t, "daily used", dayUsed, 0)
		requireMultiplierHistoryEdgeAmount(t, "weekly used", weekUsed, 0)
	})
}

func TestQuotaMultiplierHistoryYesterdaySameWeekAdjustsWeeklyOnly(t *testing.T) {
	runMultiplierHistoryEdgeEngines(t, func(t *testing.T, a *App) {
		now := multiplierHistoryEdgeNow()
		yesterday := now.AddDate(0, 0, -1)
		if quotaWeek(now) != quotaWeek(yesterday) {
			t.Fatalf("fixture must stay within one quota week: now=%s yesterday=%s", quotaWeek(now), quotaWeek(yesterday))
		}
		day, week := quotaDay(now), quotaWeek(now)
		userID := seedQuotaTestUser(t, a, "edge-yesterday-week")
		// Today's daily counter has already rolled over, while this week's
		// counter still contains yesterday's limit charge.
		setMultiplierHistoryEdgeUserQuota(t, a, userID, 10, 10, 0, 1, day, week)
		model := "edge-yesterday-week-model"
		priceID := seedMultiplierHistoryEdgePrice(t, a, model, 1)
		_, chargeID := seedMultiplierHistoryEdgeCharge(t, a, userID, multiplierHistoryEdgeCharge{
			dedupe: "edge-yesterday-week-charge", model: model, username: "edge-yesterday-week",
			createdAt: yesterday.Add(2 * time.Hour), amount: 1, daily: 1, weekly: 1, limit: 1,
			day: quotaDay(yesterday), week: week,
		})

		setMultiplierHistoryEdgePriceMultiplier(t, a, priceID, 2, now)
		increased, err := applyMultiplierHistoryEdgeAt(t, a, priceID, now)
		if err != nil {
			t.Fatal(err)
		}
		requireMultiplierHistoryEdgeAmount(t, "increase debit", increased.DebitUSD, 1)
		requireMultiplierHistoryEdgeAmount(t, "increase refund", increased.RefundUSD, 0)
		charge := readMultiplierHistoryEdgeCharge(t, a, chargeID)
		requireMultiplierHistoryEdgeAmount(t, "increase amount", charge.amount, 2)
		requireMultiplierHistoryEdgeAmount(t, "increase limit", charge.limit, 2)
		requireMultiplierHistoryEdgeAmount(t, "increase uncovered", charge.uncovered, 0)
		dayUsed, weekUsed := readMultiplierHistoryEdgeUserUsed(t, a, userID)
		requireMultiplierHistoryEdgeAmount(t, "increase daily used", dayUsed, 0)
		requireMultiplierHistoryEdgeAmount(t, "increase weekly used", weekUsed, 2)

		// A subsequent reduction has the same period split: refund this week,
		// never today's already-reset daily counter.
		setMultiplierHistoryEdgePriceMultiplier(t, a, priceID, 0.5, now)
		decreased, err := applyMultiplierHistoryEdgeAt(t, a, priceID, now)
		if err != nil {
			t.Fatal(err)
		}
		requireMultiplierHistoryEdgeAmount(t, "decrease refund", decreased.RefundUSD, 1.5)
		charge = readMultiplierHistoryEdgeCharge(t, a, chargeID)
		requireMultiplierHistoryEdgeAmount(t, "decrease amount", charge.amount, 0.5)
		requireMultiplierHistoryEdgeAmount(t, "decrease limit", charge.limit, 0.5)
		requireMultiplierHistoryEdgeAmount(t, "decrease uncovered", charge.uncovered, 0)
		dayUsed, weekUsed = readMultiplierHistoryEdgeUserUsed(t, a, userID)
		requireMultiplierHistoryEdgeAmount(t, "decrease daily used", dayUsed, 0)
		requireMultiplierHistoryEdgeAmount(t, "decrease weekly used", weekUsed, 0.5)
	})
}
