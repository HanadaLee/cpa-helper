package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A failed token request can carry real usage, unlike a failed per-call request.
// Exercise the HTTP boundary as well as an existing hourly rollup and its tail.
func TestMultiplierBillingRoundTrip(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			if dialect == "postgres" {
				t.Setenv("CPA_HELPER_DATABASE_URL", isolatedPostgres(t))
			} else {
				t.Setenv("CPA_HELPER_DATABASE_URL", "")
			}
			a := newQuotaTestApp(t)
			h := a.Routes()
			ctx := context.Background()
			admin := requestJSONForPricingTest(t, h, http.MethodPost, "/api/auth/setup", map[string]any{"username": "admin", "password": "test-password", "nickname": "Test"}, nil, nil)
			id := seedQuotaTestUser(t, a, "round-trip")
			seedQuotaTestAPIKey(t, a, id, "sk-round-trip")
			limit := 100.0
			if _, err := a.updateUserQuota(ctx, id, userQuotaPayload{DailyQuotaUSD: &limit, WeeklyQuotaUSD: &limit}); err != nil {
				t.Fatal(err)
			}
			payload := map[string]any{"model": "metered", "provider": "test", "input_usd_per_million": 2.5}
			var price ModelPrice
			requestJSONForPricingTest(t, h, http.MethodPost, "/api/model-prices", payload, admin, &price)
			path := fmt.Sprintf("/api/model-prices/%d", price.ID)
			history := path + "/quota-multiplier"
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				w := httptest.NewRecorder()
				h.ServeHTTP(w, httptest.NewRequest(method, history, nil))
				if w.Code != http.StatusUnauthorized {
					t.Fatalf("anonymous %s: %d", method, w.Code)
				}
			}
			for i := 0; i < 2; i++ {
				raw := fmt.Sprintf(`{"api_key":"sk-round-trip","model":"metered","request_id":"line-%d","input_tokens":500000,"failed":%t}`, i, i == 1)
				r, created, err := a.saveUsageMessage(ctx, []byte(raw))
				if err != nil || !created || r.CostUSD != 1.25 {
					t.Fatalf("created %v cost %v err %v", created, r.CostUSD, err)
				}
				if i == 0 {
					if _, err := a.rollupUsageBatch(ctx, 20); err != nil {
						t.Fatal(err)
					}
				}
			}
			check := func(want float64) {
				t.Helper()
				u, err := a.getUser(ctx, id)
				if err != nil || u.QuotaDayUsedUSD != want || u.QuotaWeekUsedUSD != want {
					t.Fatalf("want %v used, got day %v week %v, err=%v", want, u.QuotaDayUsedUSD, u.QuotaWeekUsedUSD, err)
				}
				var original, billed, rolled float64
				if err := a.db.QueryRow(`SELECT SUM(COALESCE(base_cost_usd,cost_usd)),SUM(cost_usd) FROM usage_records`).Scan(&original, &billed); err != nil {
					t.Fatal(err)
				}
				if err := a.db.QueryRow(`SELECT SUM(cost_usd) FROM usage_hourly_rollups`).Scan(&rolled); err != nil {
					t.Fatal(err)
				}
				if original != 2.5 || billed != want || rolled != want/2 {
					t.Fatalf("want %v billed, got original %v billed %v rolled %v", want, original, billed, rolled)
				}
			}
			last := 2.5
			for _, factor := range []float64{2, 0, 1} {
				payload["input_usd_per_million"] = 50 // never reprice existing usage at today's rate
				payload["quota_multiplier"] = factor
				requestJSONForPricingTest(t, h, http.MethodPut, path, payload, admin, nil)
				var p struct {
					Revision string  `json:"revision"`
					Records  int     `json:"records"`
					New      float64 `json:"new_cost_usd"`
				}
				requestJSONForPricingTest(t, h, http.MethodGet, history, nil, admin, &p)
				check(last)
				if p.Revision == "" || p.Records != 2 || p.New != 2.5*factor {
					t.Fatalf("factor %v unexpected preview %+v", factor, p)
				}
				requestJSONForPricingTest(t, h, http.MethodPost, history, map[string]string{"revision": p.Revision}, admin, nil)
				last = p.New
				check(last)
			}
			payload["quota_multiplier"] = 1.5
			requestJSONForPricingTest(t, h, http.MethodPut, path, payload, admin, nil)
			preview, err := a.previewQuotaMultiplierHistory(ctx, 1, price.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := a.confirmQuotaMultiplierHistory(ctx, 2, price.ID, preview.Revision); err == nil {
				t.Fatal("accepted another administrator's preview")
			}
			results := make(chan error, 2)
			for range 2 {
				go func() { _, err := a.confirmQuotaMultiplierHistory(ctx, 1, price.ID, preview.Revision); results <- err }()
			}
			for range 2 {
				if err := <-results; err != nil {
					t.Fatal(err)
				}
			}
			check(3.75)
			var count int
			if err := a.db.QueryRow(`SELECT COUNT(*) FROM quota_multiplier_audit WHERE revision = ?`, preview.Revision).Scan(&count); err != nil || count != 1 {
				t.Fatalf("audit count %d: %v", count, err)
			}
		})
	}
}
