package app

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	backendMigrations "cpa-helper/backend/migrations"
	_ "modernc.org/sqlite"
)

func TestUsageRepricingZeroMultiplierSettlesPositiveBaseAndSkipsZeroBase(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			if dialect == "postgres" {
				t.Setenv("CPA_HELPER_DATABASE_URL", isolatedPostgres(t))
			} else {
				t.Setenv("CPA_HELPER_DATABASE_URL", "")
			}
			a := newQuotaTestApp(t)
			ctx := context.Background()
			admin := &AuthUser{ID: 77, Username: "audit-reviewer", IsAdmin: true}
			userID := seedQuotaTestUser(t, a, "zero-price-user")
			seedQuotaTestAPIKey(t, a, userID, "sk-zero-price")
			limit := 10.0
			if _, err := a.updateUserQuota(ctx, userID, userQuotaPayload{DailyQuotaUSD: &limit, WeeklyQuotaUSD: &limit}); err != nil {
				t.Fatal(err)
			}
			positive, created, err := a.saveUsageMessage(ctx, []byte(`{"api_key":"sk-zero-price","model":"positive-base","input_tokens":500000,"request_id":"positive"}`))
			if err != nil || !created || !positive.Unpriced {
				t.Fatalf("save positive-base unpriced record: created=%v record=%+v err=%v", created, positive, err)
			}
			zeroBase, created, err := a.saveUsageMessage(ctx, []byte(`{"api_key":"sk-zero-price","model":"zero-base","input_tokens":500000,"request_id":"zero"}`))
			if err != nil || !created || !zeroBase.Unpriced {
				t.Fatalf("save zero-base unpriced record: created=%v record=%+v err=%v", created, zeroBase, err)
			}
			now := dbTime(time.Now())
			if _, err := a.db.Exec(`INSERT INTO model_prices (
				provider, model, input_usd_per_million, output_usd_per_million,
				cache_read_usd_per_million, cache_creation_usd_per_million,
				quota_multiplier, request_usd, updated_at
			) VALUES ('test', 'positive-base', 100, 0, 0, 0, 0, 1, ?)`, now); err != nil {
				t.Fatal(err)
			}
			if _, err := a.db.Exec(`INSERT INTO model_prices (
				provider, model, input_usd_per_million, output_usd_per_million,
				cache_read_usd_per_million, cache_creation_usd_per_million,
				quota_multiplier, request_usd, updated_at
			) VALUES ('test', 'zero-base', 0, 0, 0, 0, 5, 0, ?)`, now); err != nil {
				t.Fatal(err)
			}

			if n, err := a.rollupUpstreamUsageBatch(ctx, 10); err != nil || n != 2 {
				t.Fatalf("roll up unpriced records: n=%d err=%v", n, err)
			}
			preview, err := a.repriceUsage(ctx, admin, UsageFilters{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(preview.Items) != 1 || preview.Items[0].Records != 1 || preview.Items[0].CostUSD != 0 || preview.Skipped != 1 {
				t.Fatalf("preview = %+v; want one zero-cost positive-base record and one skipped zero-base record", preview)
			}
			if _, err := a.repriceUsage(ctx, admin, UsageFilters{}, []string{preview.Items[0].Revision}); err != nil {
				t.Fatal(err)
			}

			var upstreamCost float64
			var unpriced int
			if err := a.db.QueryRow(`SELECT SUM(base_cost_usd), SUM(unpriced_records) FROM upstream_usage_hourly`).Scan(&upstreamCost, &unpriced); err != nil || upstreamCost != 50 || unpriced != 1 {
				t.Fatalf("repriced upstream summary = %v/%d, want 50/1, err=%v", upstreamCost, unpriced, err)
			}
			settled, err := a.getUsageRecord(ctx, positive.ID)
			if err != nil {
				t.Fatal(err)
			}
			if settled.Unpriced || settled.CostUSD != 0 || settled.BaseCostUSD != 50 || settled.QuotaMultiplier != 0 {
				t.Fatalf("settled positive-base record = %+v; want unpriced=false cost=0 base=50 multiplier=0", settled)
			}
			skipped, err := a.getUsageRecord(ctx, zeroBase.ID)
			if err != nil {
				t.Fatal(err)
			}
			if !skipped.Unpriced || skipped.CostUSD != 0 || skipped.BaseCostUSD != 0 {
				t.Fatalf("zero-base record changed: %+v", skipped)
			}

			var auditCost, auditBase, auditMultiplier float64
			if err := a.db.QueryRow(`SELECT cost_usd, base_cost_usd, quota_multiplier FROM usage_repricing_audit WHERE usage_dedupe_key = ?`, positive.DedupeKey).
				Scan(&auditCost, &auditBase, &auditMultiplier); err != nil {
				t.Fatal(err)
			}
			if auditCost != 0 || auditBase != 50 || auditMultiplier != 0 {
				t.Fatalf("audit = cost:%v base:%v multiplier:%v; want 0/50/0", auditCost, auditBase, auditMultiplier)
			}
			var auditCount int
			if err := a.db.QueryRow(`SELECT COUNT(*) FROM usage_repricing_audit WHERE usage_dedupe_key = ?`, zeroBase.DedupeKey).Scan(&auditCount); err != nil || auditCount != 0 {
				t.Fatalf("zero-base audit count = %d, err=%v", auditCount, err)
			}
			user, err := a.getUser(ctx, userID)
			if err != nil || user.QuotaUnpricedRecords != 1 || user.QuotaDayUsedUSD != 0 || user.QuotaWeekUsedUSD != 0 {
				t.Fatalf("quota after zero-cost settlement = %+v, err=%v", user, err)
			}
		})
	}
}

func TestUsageRepricingRevisionBindsOriginalCostAndMultiplier(t *testing.T) {
	a := newQuotaTestApp(t)
	ctx := context.Background()
	admin := &AuthUser{ID: 78, Username: "fingerprint-reviewer", IsAdmin: true}
	userID := seedQuotaTestUser(t, a, "fingerprint-user")
	seedQuotaTestAPIKey(t, a, userID, "sk-fingerprint")
	limit := 10.0
	if _, err := a.updateUserQuota(ctx, userID, userQuotaPayload{DailyQuotaUSD: &limit}); err != nil {
		t.Fatal(err)
	}
	record, created, err := a.saveUsageMessage(ctx, []byte(`{"api_key":"sk-fingerprint","model":"fingerprint-model","input_tokens":500000,"request_id":"fingerprint"}`))
	if err != nil || !created || !record.Unpriced {
		t.Fatalf("save unpriced record: created=%v record=%+v err=%v", created, record, err)
	}
	const fixedUpdate = "2026-12-15 01:02:03"
	if _, err := a.db.Exec(`INSERT INTO model_prices (
		provider, model, input_usd_per_million, output_usd_per_million,
		cache_read_usd_per_million, cache_creation_usd_per_million,
		quota_multiplier, updated_at
	) VALUES ('test', 'fingerprint-model', 100, 0, 0, 0, 0, ?)`, fixedUpdate); err != nil {
		t.Fatal(err)
	}
	revision := func() (string, repricingPreview) {
		t.Helper()
		p, err := a.repriceUsage(ctx, admin, UsageFilters{}, nil)
		if err != nil || len(p.Items) != 1 || p.Items[0].Revision == "" {
			t.Fatalf("preview = %+v, err=%v", p, err)
		}
		return p.Items[0].Revision, p
	}
	baseZeroMultiplier, before := revision()
	if before.Items[0].CostUSD != 0 {
		t.Fatalf("zero-multiplier cost = %v", before.Items[0].CostUSD)
	}
	if _, err := a.db.Exec(`UPDATE model_prices SET input_usd_per_million = 200 WHERE model = 'fingerprint-model'`); err != nil {
		t.Fatal(err)
	}
	changedBase, _ := revision()
	if changedBase == baseZeroMultiplier {
		t.Fatal("revision did not bind original cost while the price row timestamp stayed fixed")
	}
	if _, err := a.db.Exec(`UPDATE model_prices SET input_usd_per_million = 100, quota_multiplier = 2 WHERE model = 'fingerprint-model'`); err != nil {
		t.Fatal(err)
	}
	changedMultiplier, _ := revision()
	if changedMultiplier == baseZeroMultiplier || changedMultiplier == changedBase {
		t.Fatal("revision did not bind quota multiplier while the price row timestamp stayed fixed")
	}
	if _, err := a.repriceUsage(ctx, admin, UsageFilters{}, []string{baseZeroMultiplier}); err == nil {
		t.Fatal("accepted preview revision after original cost and multiplier changed")
	}
	current, err := a.getUsageRecord(ctx, record.ID)
	if err != nil || !current.Unpriced || current.CostUSD != 0 {
		t.Fatalf("stale confirmation changed record: %+v, err=%v", current, err)
	}
}

func TestUsageRepricingAuditMigrationPreservesLegacyRows(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "repricing-audit-migration.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, statement := range []string{
		`CREATE TABLE model_prices (id INTEGER PRIMARY KEY)`,
		`CREATE TABLE usage_records (id INTEGER PRIMARY KEY)`,
		`CREATE TABLE usage_repricing_audit (
			usage_dedupe_key TEXT PRIMARY KEY NOT NULL,
			usage_record_id INTEGER NOT NULL,
			usage_timestamp TEXT NOT NULL,
			usage_username TEXT NOT NULL,
			model TEXT NOT NULL,
			price_id INTEGER NOT NULL,
			charge_id INTEGER,
			cost_usd REAL NOT NULL CHECK (cost_usd > 0),
			deducted_usd REAL NOT NULL CHECK (deducted_usd >= 0),
			admin_id INTEGER NOT NULL,
			admin_username TEXT NOT NULL,
			revision TEXT NOT NULL,
			confirmed_at TEXT NOT NULL
		)`,
		`INSERT INTO usage_repricing_audit (
			usage_dedupe_key, usage_record_id, usage_timestamp, usage_username, model, price_id,
			charge_id, cost_usd, deducted_usd, admin_id, admin_username, revision, confirmed_at
		) VALUES ('legacy-dedupe', 9, '2026-12-01 00:00:00', 'legacy-user', 'legacy-model', 2,
			3, 1.25, 1.25, 4, 'legacy-admin', 'legacy-revision', '2026-12-01 00:00:01')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("prepare legacy schema: %v\n%s", err, statement)
		}
	}
	raw, err := backendMigrations.FS.ReadFile("202612150005_quota_multiplier.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, _, ok := strings.Cut(string(raw), "-- +goose Down")
	if !ok {
		t.Fatal("missing Down marker in quota multiplier migration")
	}
	up = strings.Replace(up, "-- +goose Up", "", 1)
	for _, statement := range strings.Split(up, ";") {
		statement = strings.TrimSpace(statement)
		if statement == "" {
			continue
		}
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("apply quota multiplier migration: %v\n%s", err, statement)
		}
	}
	var cost, base, multiplier float64
	if err := db.QueryRow(`SELECT cost_usd, base_cost_usd, quota_multiplier FROM usage_repricing_audit WHERE usage_dedupe_key = 'legacy-dedupe'`).
		Scan(&cost, &base, &multiplier); err != nil {
		t.Fatal(err)
	}
	if cost != 1.25 || base != 1.25 || multiplier != 1 {
		t.Fatalf("legacy audit = cost:%v base:%v multiplier:%v; want 1.25/1.25/1", cost, base, multiplier)
	}
	if _, err := db.Exec(`INSERT INTO usage_repricing_audit (
		usage_dedupe_key, usage_record_id, usage_timestamp, usage_username, model, price_id,
		charge_id, cost_usd, base_cost_usd, quota_multiplier, deducted_usd, admin_id, admin_username,
		revision, confirmed_at
	) VALUES ('free-dedupe', 10, '2026-12-02 00:00:00', 'free-user', 'free-model', 2,
		NULL, 0, 5, 0, 0, 4, 'free-admin', 'free-revision', '2026-12-02 00:00:01')`); err != nil {
		t.Fatalf("insert zero-billed audit after migration: %v", err)
	}

	for _, path := range []string{"postgres/202612150005_quota_multiplier.sql", "postgres-import/202612150005_baseline.sql"} {
		raw, err := backendMigrations.PostgresFS.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for _, fragment := range []string{
			"CHECK (cost_usd >= 0)",
			"ADD COLUMN base_cost_usd NUMERIC",
			"UPDATE usage_repricing_audit SET base_cost_usd = cost_usd",
			"ADD COLUMN quota_multiplier NUMERIC NOT NULL DEFAULT 1",
		} {
			if !strings.Contains(text, fragment) {
				t.Errorf("%s missing %q", path, fragment)
			}
		}
	}

	_, down, ok := strings.Cut(string(raw), "-- +goose Down")
	if !ok {
		t.Fatal("missing Down section in quota multiplier migration")
	}
	for _, statement := range strings.Split(down, ";") {
		statement = strings.TrimSpace(statement)
		if statement == "" {
			continue
		}
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("rollback quota multiplier migration: %v\n%s", err, statement)
		}
	}
	var auditRows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM usage_repricing_audit`).Scan(&auditRows); err != nil || auditRows != 2 {
		t.Fatalf("rollback retained %d audit rows, err=%v; want 2", auditRows, err)
	}
}
