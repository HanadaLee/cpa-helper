package app

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

func preparedKeeperWindows(a *App, accounts []keeperAccount, now time.Time) (map[string]keeperQuotaWindowUsagePair, error) {
	ctx := context.Background()
	plan := newKeeperWindowPlan("test", accounts, now)
	for {
		complete, err := a.advanceKeeperWindowRollup(ctx, plan, keeperWindowRollupBatch)
		if err != nil {
			return nil, err
		}
		if complete {
			usages, _ := a.readKeeperWindowRollup(ctx, "test", accounts, now, true)
			return usages, nil
		}
	}
}

func keeperRollupTestAccounts(now time.Time) []keeperAccount {
	return []keeperAccount{
		{Name: "one", Email: stringPtr("one@example.test"), PrimaryResetAt: timePtrValue(now.Add(time.Hour)), PrimaryWindowSeconds: intPtrValue(7200)},
		{Name: "two", Email: stringPtr("two@example.test"), PrimaryResetAt: timePtrValue(now.Add(time.Hour)), PrimaryWindowSeconds: intPtrValue(7200)},
	}
}

func TestKeeperWindowRollupIncludesDisabledAccountLastStaleWindow(t *testing.T) {
	a := newQuotaTestApp(t)
	now := time.Date(2026, 12, 11, 11, 40, 28, 0, appTimeLocation)
	resetAt := now.Add(-time.Hour)
	accounts := []keeperAccount{{
		Name:                 "disabled",
		Email:                stringPtr("disabled@example.test"),
		Disabled:             true,
		PrimaryUsedPercent:   intPtrValue(40),
		PrimaryResetAt:       timePtrValue(resetAt),
		PrimaryWindowSeconds: intPtrValue(7200),
	}}
	insertKeeperWindowUsageRecord(t, a, keeperWindowUsageSeed{
		Dedupe:       "disabled-last-window",
		Timestamp:    resetAt.Add(-30 * time.Minute),
		Source:       "disabled@example.test",
		InputTokens:  10,
		OutputTokens: 20,
	})

	usages, err := preparedKeeperWindows(a, accounts, now)
	if err != nil {
		t.Fatalf("prepare disabled account window: %v", err)
	}
	primary := usages["disabled"].Primary
	if primary == nil {
		t.Fatal("disabled account window usage = nil, want last saved window")
	}
	if primary.Records != 1 || primary.TotalTokens != 30 {
		t.Fatalf("disabled account window usage = %+v, want one 30-token record", *primary)
	}
	if !primary.WindowStart.Equal(resetAt.Add(-2*time.Hour)) || !primary.WindowEnd.Equal(resetAt) || primary.WindowSeconds != 7200 {
		t.Fatalf("disabled account window bounds = [%s, %s) / %ds, want last saved bounds", primary.WindowStart, primary.WindowEnd, primary.WindowSeconds)
	}
	if !primary.Stale {
		t.Fatal("disabled account stale window = false, want true after reset time")
	}
}

func TestKeeperWindowRollupPersistsLateTailAndPreservesOtherWindow(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			if engine == "postgres" {
				t.Setenv("CPA_HELPER_DATABASE_URL", isolatedPostgres(t))
			}
			a := newQuotaTestApp(t)
			ctx := context.Background()
			now := time.Date(2026, 12, 11, 11, 40, 28, 0, appTimeLocation)
			accounts := keeperRollupTestAccounts(now)
			put := func(id, source string, at time.Time, n int) {
				insertKeeperWindowUsageRecord(t, a, keeperWindowUsageSeed{Dedupe: id, Timestamp: at, Source: source, InputTokens: n})
			}
			put("one-first", "one@example.test", now.Add(-20*time.Minute), 12)
			put("two-first", "two@example.test", now.Add(-10*time.Minute), 24)
			if u, status := a.readKeeperWindowRollup(ctx, "test", accounts, now, true); !status.Pending || len(u) != 0 {
				t.Fatalf("cold page must not scan history: %+v, %+v", u, status)
			}
			plan := newKeeperWindowPlan("test", accounts, now)
			if done, err := a.advanceKeeperWindowRollup(ctx, plan, 1); done || err != nil {
				t.Fatalf("first backfill batch: %t %v", done, err)
			}
			if u, status := a.readKeeperWindowRollup(ctx, "test", accounts, now, true); !status.Pending || len(u) != 0 {
				t.Fatalf("partial backfill must not look complete: %+v, %+v", u, status)
			}
			if _, err := preparedKeeperWindows(a, accounts, now); err != nil {
				t.Fatal(err)
			}
			put("late-earlier-than-first", "one@example.test", now.Add(-time.Hour), 7)
			put("exact-end", "one@example.test", now.Add(time.Hour), 333)
			if u, s := a.readKeeperWindowRollup(ctx, "test", accounts, now, true); s.Pending || u["one"].Primary.TotalTokens != 19 || u["one"].Primary.Records != 2 {
				t.Fatalf("late-tail tally: %+v %+v", u["one"].Primary, s)
			}
			// Disallow tail reads, as on a stale credential list. This read can
			// only return the previously committed foreground calculation, even
			// from a freshly opened application with no warm in-memory state.
			reader, err := NewWithOptions(ctx, NewOptions{RequireReady: true})
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			if u, s := reader.readKeeperWindowRollup(ctx, "test", accounts, now, false); !s.Pending || u["one"].Primary.TotalTokens != 19 {
				t.Fatalf("foreground result not persisted: %+v %+v", u["one"].Primary, s)
			}
			if u, err := preparedKeeperWindows(a, accounts, now); err != nil || u["one"].Primary.TotalTokens != 19 {
				t.Fatalf("background double-counted foreground data: %+v %v", u, err)
			}
			accounts[0].PrimaryResetAt = timePtrValue(now.Add(2 * time.Hour))
			if u, s := a.readKeeperWindowRollup(ctx, "test", accounts, now, true); !s.Pending || u["one"].Primary != nil || u["two"].Primary.TotalTokens != 24 {
				t.Fatalf("changed bounds must not reuse old counts or hide unchanged windows: %+v %+v", u, s)
			}
			if u, err := preparedKeeperWindows(a, accounts, now); err != nil || u["one"].Primary.TotalTokens != 333 || u["two"].Primary.TotalTokens != 24 {
				t.Fatalf("new window crossing an exact bound: %+v %v", u, err)
			}
		})
	}
}

func TestKeeperWindowRollupDoesNotSilentlyReplaceCorruptCheckpoint(t *testing.T) {
	a := newQuotaTestApp(t)
	ctx := context.Background()
	now := time.Now()
	accounts := keeperRollupTestAccounts(now)
	if _, err := a.db.Exec(`UPDATE keeper_window_rollup_state SET snapshot = '{' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, status := a.readKeeperWindowRollup(ctx, "test", accounts, now, true); !status.Pending {
		t.Fatalf("unreadable checkpoint should not look current: %+v", status)
	}
	if _, err := a.advanceKeeperWindowRollup(ctx, newKeeperWindowPlan("test", accounts, now), 1000); err == nil {
		t.Fatal("corrupt checkpoint was not reported")
	}
	var value string
	if err := a.db.QueryRow(`SELECT snapshot FROM keeper_window_rollup_state WHERE id = 1`).Scan(&value); err != nil || value != "{" {
		t.Fatalf("corrupt checkpoint silently overwritten: %q %v", value, err)
	}
}

func TestKeeperWindowRollupTailCapAndCAS(t *testing.T) {
	a := newQuotaTestApp(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 11, 11, 40, 28, 0, appTimeLocation)
	accounts := keeperRollupTestAccounts(now)
	if _, err := preparedKeeperWindows(a, accounts, now); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec(`INSERT INTO usage_records (created_at, timestamp, dedupe_key, source_account, total_tokens, raw_json)
		WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM n WHERE x<?)
		SELECT ?, ?, 'tail-' || CAST(x AS TEXT), 'one@example.test', 1, '{}' FROM n`, keeperWindowTailLimit+1, dbTime(now), dbTime(now)); err != nil {
		t.Fatal(err)
	}
	if u, s := a.readKeeperWindowRollup(ctx, "test", accounts, now, true); !s.Pending || s.UpdatedAt == nil || u["one"].Primary.Records != 0 {
		t.Fatalf("oversize tail must return the last available result, not a partial subtotal: %+v %+v", u["one"].Primary, s)
	}
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	state, old, err := loadKeeperWindowRollup(ctx, tx)
	tx.Rollback()
	if err != nil {
		t.Fatal(err)
	}
	if u, err := preparedKeeperWindows(a, accounts, now); err != nil || u["one"].Primary.Records != keeperWindowTailLimit+1 {
		t.Fatalf("worker did not catch up: %+v %v", u, err)
	}
	if wrote, err := a.saveKeeperWindowRollup(ctx, old, state); wrote || err != nil {
		t.Fatalf("stale writer can overwrite the committed result: wrote=%t err=%v", wrote, err)
	}
}
