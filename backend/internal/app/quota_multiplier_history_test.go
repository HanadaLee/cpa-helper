package app

import (
	"context"
	"testing"
	"time"
)

func TestQuotaMultiplierHistoryCardAndUnlimitedSQLitePostgres(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			if engine == "postgres" {
				t.Setenv("CPA_HELPER_DATABASE_URL", isolatedPostgres(t))
			} else {
				t.Setenv("CPA_HELPER_DATABASE_URL", "")
			}
			a := newQuotaTestApp(t)
			ctx := context.Background()
			userID := seedQuotaTestUser(t, a, "multiplier-card")
			daily, weekly := 0.0, 0.0
			if _, err := a.updateUserQuota(ctx, userID, userQuotaPayload{DailyQuotaUSD: &daily, WeeklyQuotaUSD: &weekly}); err != nil {
				t.Fatal(err)
			}
			seedQuotaTestAPIKey(t, a, userID, "sk-multiplier-card")
			cardID := seedQuotaCard(t, a, userID, "credit", 2, nil)
			seedQuotaTestPrice(t, a, "openai", "multiplier-history", 1)
			var priceID int
			if err := a.db.QueryRow(`SELECT id FROM model_prices WHERE provider = 'openai' AND model = 'multiplier-history'`).Scan(&priceID); err != nil {
				t.Fatal(err)
			}
			cardRecord, _, err := a.saveUsageMessage(ctx, []byte(`{"api_key":"sk-multiplier-card","provider":"openai","model":"multiplier-history","input_tokens":1000000,"request_id":"card"}`))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := a.rollupUsageBatch(ctx, 20); err != nil {
				t.Fatal(err)
			}
			seedQuotaTestUser(t, a, "multiplier-unlimited")
			insertQuotaMultiplierRecord(t, a, "multiplier-unlimited", "multiplier-history", "unlimited", 3)
			if _, err := a.db.Exec(`UPDATE model_prices SET quota_multiplier = ?, updated_at = ? WHERE id = ?`, 2, dbTime(time.Now()), priceID); err != nil {
				t.Fatal(err)
			}
			preview, err := a.previewQuotaMultiplierHistory(ctx, 77, priceID)
			if err != nil {
				t.Fatal(err)
			}
			if preview.Model != "multiplier-history" || preview.Multiplier != 2 || preview.Records != 2 ||
				preview.OldCostUSD != 4 || preview.NewCostUSD != 8 || preview.DebitUSD != 1 || preview.RefundUSD != 0 || preview.Revision == "" {
				t.Fatalf("unexpected preview: %+v", preview)
			}
			confirmed, err := a.confirmQuotaMultiplierHistory(ctx, 77, priceID, preview.Revision)
			if err != nil {
				t.Fatal(err)
			}
			if confirmed != preview {
				t.Fatalf("confirmation changed preview: preview=%+v confirmed=%+v", preview, confirmed)
			}
			var cost, base, snapshot float64
			if err := a.db.QueryRow(`SELECT cost_usd, base_cost_usd, quota_multiplier FROM usage_records WHERE id = ?`, cardRecord.ID).Scan(&cost, &base, &snapshot); err != nil {
				t.Fatal(err)
			}
			if cost != 2 || base != 1 || snapshot != 2 {
				t.Fatalf("stored card record=%v/%v/%v", cost, base, snapshot)
			}
			if err := a.db.QueryRow(`SELECT cost_usd FROM usage_records WHERE dedupe_key = 'unlimited'`).Scan(&cost); err != nil {
				t.Fatal(err)
			}
			if cost != 6 {
				t.Fatalf("unlimited record cost=%v", cost)
			}
			var used, charge, deduction, rollupCost float64
			if err := a.db.QueryRow(`SELECT used_usd FROM quota_cards WHERE id = ?`, cardID).Scan(&used); err != nil {
				t.Fatal(err)
			}
			if err := a.db.QueryRow(`SELECT amount_usd FROM user_quota_charges WHERE usage_record_id = ?`, cardRecord.ID).Scan(&charge); err != nil {
				t.Fatal(err)
			}
			if err := a.db.QueryRow(`SELECT amount_usd FROM quota_card_deductions WHERE card_id = ?`, cardID).Scan(&deduction); err != nil {
				t.Fatal(err)
			}
			if err := a.db.QueryRow(`SELECT cost_usd FROM usage_hourly_rollups WHERE model = 'multiplier-history'`).Scan(&rollupCost); err != nil {
				t.Fatal(err)
			}
			if used != 2 || charge != 2 || deduction != 2 || rollupCost != 2 {
				t.Fatalf("quota sync used=%v charge=%v deduction=%v rollup=%v", used, charge, deduction, rollupCost)
			}
			if replay, err := a.confirmQuotaMultiplierHistory(ctx, 77, priceID, preview.Revision); err != nil || replay.DebitUSD != 0 || replay.RefundUSD != 0 {
				t.Fatalf("idempotent replay=%+v err=%v", replay, err)
			}

			if _, err := a.db.Exec(`UPDATE quota_cards SET expires_at = ? WHERE id = ?`, dbTime(time.Now().Add(-time.Hour)), cardID); err != nil {
				t.Fatal(err)
			}
			if _, err := a.db.Exec(`UPDATE model_prices SET quota_multiplier = ?, updated_at = ? WHERE id = ?`, 0, dbTime(time.Now()), priceID); err != nil {
				t.Fatal(err)
			}
			refundPreview, err := a.previewQuotaMultiplierHistory(ctx, 77, priceID)
			if err != nil {
				t.Fatal(err)
			}
			if refundPreview.Records != 2 || refundPreview.OldCostUSD != 8 || refundPreview.NewCostUSD != 0 || refundPreview.DebitUSD != 0 || refundPreview.RefundUSD != 0 {
				t.Fatalf("unexpected refund preview: %+v", refundPreview)
			}
			if _, err := a.confirmQuotaMultiplierHistory(ctx, 77, priceID, refundPreview.Revision); err != nil {
				t.Fatal(err)
			}
			if err := a.db.QueryRow(`SELECT used_usd FROM quota_cards WHERE id = ?`, cardID).Scan(&used); err != nil {
				t.Fatal(err)
			}
			if used != 0 {
				t.Fatalf("expired card ledger was not reversed internally: used=%v", used)
			}
			var refundedCharge, refundedCards float64
			if err := a.db.QueryRow(`SELECT amount_usd, cards_deducted_usd FROM user_quota_charges WHERE usage_record_id = ?`, cardRecord.ID).
				Scan(&refundedCharge, &refundedCards); err != nil {
				t.Fatal(err)
			}
			if refundedCharge != 0 || refundedCards != 0 {
				t.Fatalf("expired card charge was not reversed: amount=%v cards=%v", refundedCharge, refundedCards)
			}
			if err := a.db.QueryRow(`SELECT COALESCE(SUM(amount_usd), 0) FROM quota_card_deductions WHERE charge_id IN (
				SELECT id FROM user_quota_charges WHERE usage_record_id = ?)`, cardRecord.ID).Scan(&deduction); err != nil {
				t.Fatal(err)
			}
			if deduction != 0 {
				t.Fatalf("expired card deduction ledger was not reversed: %v", deduction)
			}
			status, err := a.userQuotaStatus(ctx, userID)
			if err != nil {
				t.Fatal(err)
			}
			if status.CardsRemainingUSD != 0 {
				t.Fatalf("expired card was revived: %+v", status)
			}
		})
	}
}

func TestQuotaMultiplierHistoryDoesNotTouchCurrentQuotaAfterReset(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			if engine == "postgres" {
				t.Setenv("CPA_HELPER_DATABASE_URL", isolatedPostgres(t))
			} else {
				t.Setenv("CPA_HELPER_DATABASE_URL", "")
			}
			a := newQuotaTestApp(t)
			ctx := context.Background()
			userID := seedQuotaTestUser(t, a, "multiplier-reset")
			daily, weekly := 2.0, 2.0
			if _, err := a.updateUserQuota(ctx, userID, userQuotaPayload{DailyQuotaUSD: &daily, WeeklyQuotaUSD: &weekly}); err != nil {
				t.Fatal(err)
			}
			seedQuotaTestPrice(t, a, "openai", "multiplier-reset", 1)
			var priceID int
			if err := a.db.QueryRow(`SELECT id FROM model_prices WHERE model = 'multiplier-reset'`).Scan(&priceID); err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			insertQuotaMultiplierRecord(t, a, "multiplier-reset", "multiplier-reset", "reset-record", 0.5)
			var recordID int
			if err := a.db.QueryRow(`SELECT id FROM usage_records WHERE dedupe_key = 'reset-record'`).Scan(&recordID); err != nil {
				t.Fatal(err)
			}
			day, week := quotaDay(now), quotaWeek(now)
			_, err := a.db.InsertContext(ctx, `INSERT INTO user_quota_charges
			(usage_record_id, usage_dedupe_key, usage_timestamp, user_id, usage_username, amount_usd,
			daily_deducted_usd, weekly_deducted_usd, limit_deducted_usd, cards_deducted_usd, uncovered_usd,
			quota_day, quota_week, quota_month, created_at)
			VALUES (?, 'reset-record', ?, ?, 'multiplier-reset', 0.5, 0.5, 0.5, 0.5, 0, 0, ?, ?, '', ?)`,
				recordID, dbTime(now.Add(-time.Minute)), userID, day, week, dbTime(now.Add(-time.Minute)))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := a.db.Exec(`UPDATE users SET quota_day_used_usd = 0.5, quota_week_used_usd = 0.5 WHERE id = ?`, userID); err != nil {
				t.Fatal(err)
			}
			if _, err := a.db.Exec(`INSERT INTO quota_resets(user_id, actor_id, daily_used_usd, weekly_used_usd, quota_day, quota_week, created_at)
			VALUES (?, ?, 0.5, 0.5, ?, ?, ?)`, userID, userID, day, week, dbTime(now)); err != nil {
				t.Fatal(err)
			}
			if _, err := a.db.Exec(`UPDATE model_prices SET quota_multiplier = ?, updated_at = ? WHERE id = ?`, 2, dbTime(now), priceID); err != nil {
				t.Fatal(err)
			}
			preview, err := a.previewQuotaMultiplierHistory(ctx, 77, priceID)
			if err != nil || preview.DebitUSD != 0 {
				t.Fatalf("preview=%+v err=%v", preview, err)
			}
			if _, err := a.confirmQuotaMultiplierHistory(ctx, 77, priceID, preview.Revision); err != nil {
				t.Fatal(err)
			}
			var used float64
			if err := a.db.QueryRow(`SELECT quota_day_used_usd FROM users WHERE id = ?`, userID).Scan(&used); err != nil {
				t.Fatal(err)
			}
			if used != 0.5 {
				t.Fatalf("current quota was changed despite reset: %v", used)
			}
			if _, err := a.db.Exec(`UPDATE model_prices SET quota_multiplier = ?, updated_at = ? WHERE id = ?`, 0, dbTime(time.Now()), priceID); err != nil {
				t.Fatal(err)
			}
			refund, err := a.previewQuotaMultiplierHistory(ctx, 77, priceID)
			if err != nil || refund.RefundUSD != 0 {
				t.Fatalf("refund preview=%+v err=%v", refund, err)
			}
		})
	}
}

func insertQuotaMultiplierRecord(t *testing.T, a *App, username, model, dedupe string, cost float64) {
	t.Helper()
	if _, err := a.db.Exec(`INSERT INTO usage_records
		(created_at, timestamp, usage_username, provider, model, failed, total_tokens, cost_usd, unpriced, dedupe_key, raw_json)
		VALUES (?, ?, ?, 'openai', ?, 0, 1, ?, 0, ?, '{}')`, dbTime(time.Now()), dbTime(time.Now()), username, model, cost, dedupe); err != nil {
		t.Fatal(err)
	}
}
