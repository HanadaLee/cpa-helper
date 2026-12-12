package app

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestUsageRepricingAtomic(t *testing.T) {
	a := newQuotaTestApp(t)
	ctx := context.Background()
	admin := &AuthUser{ID: 3, Username: "reviewer", IsAdmin: true}
	id := seedQuotaTestUser(t, a, "payer")
	seedQuotaTestAPIKey(t, a, id, "sk-atomic")
	limit := 1.5
	if _, err := a.updateUserQuota(ctx, id, userQuotaPayload{WeeklyQuotaUSD: &limit}); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		`{"model":"preview-image","api_key":"sk-atomic","request_id":"one"}`,
		`{"model":"preview-image","api_key":"sk-atomic","request_id":"two"}`,
		`{"model":"preview-image","request_id":"anonymous"}`,
	} {
		if _, _, err := a.saveUsageMessage(ctx, []byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
	seedQuotaTestRequestPrice(t, a, "test", "preview-image", 0.5)
	filters := UsageFilters{}
	preview := func() []string {
		p, err := a.repriceUsage(ctx, admin, filters, nil)
		if err != nil || len(p.Items) != 2 || p.Items[1].DeductedUSD != 0 || p.Items[1].CostUSD == 0 {
			t.Fatalf("preview: %+v %v", p, err)
		}
		return []string{p.Items[0].Revision, p.Items[1].Revision}
	}
	revs := preview()
	if _, err := a.db.Exec(`UPDATE model_prices SET request_usd=1`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.repriceUsage(ctx, admin, filters, revs); err == nil {
		t.Fatal("accepted stale price")
	}
	revs = preview()
	if _, err := a.repriceUsage(ctx, admin, filters, revs); err == nil {
		t.Fatal("accepted partial payment")
	}
	user, err := a.getUser(ctx, id)
	if err != nil || user.QuotaWeekUsedUSD != 0 || user.QuotaUnpricedRecords != 2 {
		t.Fatalf("partial write %v", err)
	}
	seedQuotaCard(t, a, id, "credit", 1, nil)
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { _, err := a.repriceUsage(ctx, admin, filters, revs); results <- err }()
	}
	first, second := <-results, <-results
	if (first == nil) == (second == nil) {
		t.Fatalf("concurrent: %v / %v", first, second)
	}
	user, err = a.getUser(ctx, id)
	if err != nil || user.QuotaWeekUsedUSD != 1.5 || user.QuotaCardsRemainingUSD != 0.5 || user.QuotaUnpricedRecords != 0 {
		t.Fatalf("incorrect final debit %v", err)
	}
	var n int
	if err = a.db.QueryRow(`SELECT COUNT(*) FROM usage_repricing_audit`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("expected three audit rows: %d %v", n, err)
	}
}

func TestUsageRepricing(t *testing.T) {
	a := newQuotaTestApp(t)
	ctx := context.Background()
	admin := &AuthUser{ID: 50, Username: "reviewer", IsAdmin: true}
	userID := seedQuotaTestUser(t, a, "payer")
	seedQuotaTestAPIKey(t, a, userID, "sk-reprice")
	limit := 10.0
	if _, err := a.updateUserQuota(ctx, userID, userQuotaPayload{DailyQuotaUSD: &limit, WeeklyQuotaUSD: &limit}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(appTimeLocation)
	start, end := now.Truncate(time.Hour), now.Truncate(time.Hour).Add(time.Hour)
	dayEnd, _ := quotaPeriodEnds(now)
	early := now.Add(dayEnd.Sub(now) / 2)
	cardID := seedQuotaCard(t, a, userID, "credit", 0.25, &early)
	seedQuotaTestPrice(t, a, "openai", "free", 0)
	put := func(id, model string, failed bool) UsageRecord {
		raw := fmt.Sprintf(`{"timestamp":%q,"api_key":"sk-reprice","model":%q,"provider":"openai","source":"one@example.test","request_id":%q,"input_tokens":500000,"failed":%t}`, dbTime(now), model, id, failed)
		r, created, err := a.saveUsageMessage(ctx, []byte(raw))
		if err != nil || !created {
			t.Fatalf("usage: %v %v", created, err)
		}
		return r
	}
	first := put("1", "late", false)
	free := put("2", "free", false)
	failed := put("3", "late", true)
	if _, err := a.rollupUsageBatch(ctx, 20); err != nil {
		t.Fatal(err)
	}
	second := put("4", "late", false)
	other := put("5", "another", false)
	accounts := keeperRollupTestAccounts(now)
	if _, err := preparedKeeperWindows(a, accounts, now); err != nil {
		t.Fatal(err)
	}
	filters := UsageFilters{Start: &start, End: &end, UserID: &userID}
	before, err := a.repriceUsage(ctx, admin, filters, nil)
	if err != nil || len(before.Items) != 0 {
		t.Fatalf("before pricing: %+v %v", before, err)
	}
	seedQuotaTestPrice(t, a, "openai", "late", 1)
	seedQuotaTestPrice(t, a, "openai", "another", 2)
	if _, err := a.db.Exec(`UPDATE model_prices SET input_usd_per_million=5 WHERE model='free'`); err != nil {
		t.Fatal(err)
	}
	preview, err := a.repriceUsage(ctx, admin, filters, nil)
	if err != nil || len(preview.Items) != 2 || preview.Items[0].CostUSD != 1 || preview.Items[0].DeductedUSD != 1 || preview.Items[0].Records != 2 {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	user, _ := a.getUser(ctx, userID)
	if user.QuotaDayUsedUSD != 0 || user.QuotaCardsRemainingUSD != 0.25 {
		t.Fatalf("preview charged quota")
	}
	revisions := []string{preview.Items[0].Revision}
	if _, err := a.repriceUsage(ctx, admin, filters, revisions); err != nil {
		t.Fatal(err)
	}
	if _, err := a.repriceUsage(ctx, admin, filters, revisions); err == nil {
		t.Fatal("replayed a confirmed debit")
	}
	for _, original := range []UsageRecord{first, second, free, failed, other} {
		got, err := a.getUsageRecord(ctx, original.ID)
		if err != nil {
			t.Fatal(err)
		}
		if original.ID == first.ID || original.ID == second.ID {
			if got.Unpriced || got.CostUSD != 0.5 {
				t.Fatalf("did not settle %d: %v", got.ID, got.CostUSD)
			}
		} else if got.Unpriced != original.Unpriced || got.CostUSD != 0 {
			t.Fatalf("changed excluded row %d", original.ID)
		}
	}
	user, _ = a.getUser(ctx, userID)
	if user.QuotaDayUsedUSD != 0.75 || user.QuotaWeekUsedUSD != 0.75 || user.QuotaUnpricedRecords != 2 {
		t.Fatalf("quota %.8f %.8f %d", user.QuotaDayUsedUSD, user.QuotaWeekUsedUSD, user.QuotaUnpricedRecords)
	}
	var count int
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM usage_repricing_audit WHERE admin_username='reviewer' AND charge_id IS NOT NULL AND deducted_usd=0.5`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("audit %d %v", count, err)
	}
	if err := a.db.QueryRow(`SELECT COUNT(*) FROM quota_card_deductions WHERE card_id=? AND amount_usd=0.25`, cardID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("card %d %v", count, err)
	}
	for i := 0; i < 2; i++ {
		bill, err := a.buildUsageBilling(ctx, filters)
		if err != nil || bill.Summary.CostUSD != 1 || bill.Summary.UnpricedRecords != 2 || bill.Summary.Records != 5 {
			t.Fatalf("bill: %+v %v", bill.Summary, err)
		}
		if _, err := a.rollupUsageBatch(ctx, 20); err != nil {
			t.Fatal(err)
		}
	}
	if cached, _ := a.readKeeperWindowRollup(ctx, "test", accounts, now, true); cached["one"].Primary != nil || cached["two"].Primary == nil {
		t.Fatal("stale window served or other window invalidated")
	}
	updated, err := preparedKeeperWindows(a, accounts, now)
	if err != nil || updated["one"].Primary.EstimatedCostUSD != 1 {
		t.Fatalf("credential rollup: %+v %v", updated["one"].Primary, err)
	}
	// A metered detail without its original debit must never become cost-only.
	pendingID := seedQuotaTestUser(t, a, "pending")
	seedQuotaTestAPIKey(t, a, pendingID, "sk-pending")
	if _, err := a.updateUserQuota(ctx, pendingID, userQuotaPayload{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.saveUsageMessage(ctx, []byte(`{"api_key":"sk-pending","model":"missing-ledger","input_tokens":100000}`)); err != nil {
		t.Fatal(err)
	}
	seedQuotaTestPrice(t, a, "test", "missing-ledger", 1)
	if _, err := a.updateUserQuota(ctx, pendingID, userQuotaPayload{DailyQuotaUSD: &limit}); err != nil {
		t.Fatal(err)
	}
	p, err := a.repriceUsage(ctx, admin, UsageFilters{UserID: &pendingID}, nil)
	if err != nil || len(p.Items) != 0 {
		t.Fatalf("missing original charge: %+v %v", p, err)
	}
}
