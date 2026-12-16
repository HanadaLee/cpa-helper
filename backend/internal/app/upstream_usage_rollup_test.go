package app

import (
	"context"
	"testing"
	"time"
)

func TestUpstreamRollupResumeAndConcurrency(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			if engine == "postgres" {
				t.Setenv("CPA_HELPER_DATABASE_URL", isolatedPostgres(t))
			}
			a := newQuotaTestApp(t)
			ctx := context.Background()
			at := time.Now().In(appTimeLocation).Truncate(time.Hour)
			for _, name := range []string{"a", "b", "c"} {
				insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{Timestamp: at, Dedupe: name, Auth: "apikey", AuthIndex: "idx", TotalTokens: 42, BaseCostUSD: 1.25})
			}
			insertUpstreamUsageForTest(t, a, upstreamUsageTestSeed{Timestamp: at, Dedupe: "oauth", Auth: "oauth", AuthIndex: "idx", TotalTokens: 999})
			if n, err := a.rollupUpstreamUsageBatch(ctx, 1); err != nil || n != 1 {
				t.Fatalf("first batch: %d %v", n, err)
			}
			// Simulate a failing write between the additive upsert and the cursor update.
			if engine == "sqlite" {
				if _, err := a.db.Exec(`CREATE TRIGGER block_progress BEFORE UPDATE ON upstream_usage_state BEGIN SELECT RAISE(ABORT, 'test conflict'); END`); err != nil {
					t.Fatal(err)
				}
				if _, err := a.rollupUpstreamUsageBatch(ctx, 10); err == nil {
					t.Fatal("failed checkpoint unexpectedly committed")
				}
				if _, err := a.db.Exec(`DROP TRIGGER block_progress`); err != nil {
					t.Fatal(err)
				}
			}
			results := make(chan error, 2)
			for range 2 {
				go func() { results <- a.runUpstreamUsageRollup(ctx) }()
			}
			for range 2 {
				if err := <-results; err != nil {
					t.Error(err)
				}
			}
			if n, err := a.rollupUpstreamUsageBatch(ctx, 10); err != nil || n != 0 {
				t.Fatalf("replayed batch: %d %v", n, err)
			}
			var hours, records, tokens int
			var cost float64
			if err := a.db.QueryRow(`SELECT COUNT(*), SUM(record_count), SUM(total_tokens), SUM(base_cost_usd) FROM upstream_usage_hourly`).Scan(&hours, &records, &tokens, &cost); err != nil || hours != 1 || records != 3 || tokens != 126 || cost != 3.75 {
				t.Fatalf("upstream totals: hours=%d records=%d tokens=%d cost=%v err=%v", hours, records, tokens, cost, err)
			}
		})
	}
}
