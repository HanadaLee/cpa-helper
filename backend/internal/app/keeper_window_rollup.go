package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"time"

	"cpa-helper/backend/internal/platform/database"
)

const (
	keeperWindowRollupInterval = time.Minute
	keeperWindowRollupBudget   = 10 * time.Second
	keeperWindowRollupBatch    = 1000
	keeperWindowTailLimit      = 5000
	keeperWindowTailBudget     = 2 * time.Second
)

type keeperWindowKey struct {
	name      string
	secondary bool
}

type keeperWindowPlan struct {
	scope   string
	aliases map[string][]string
	sources map[string]string
	windows map[keeperWindowKey]keeperQuotaWindowUsage
}

type keeperWindowRollupEntry struct {
	Through    int64                  `json:"through"`
	BackfillTo int64                  `json:"backfill_to"`
	Usage      keeperQuotaWindowUsage `json:"usage"`
}

type keeperWindowRollup struct {
	Scope     string                             `json:"scope"`
	UpdatedAt time.Time                          `json:"updated_at"`
	Entries   map[string]keeperWindowRollupEntry `json:"entries"`
}

type keeperWindowUsageStatus struct {
	Pending   bool    `json:"pending"`
	UpdatedAt *string `json:"updated_at"`
}

func newKeeperWindowPlan(upstream string, accounts []keeperAccount, now time.Time) keeperWindowPlan {
	p := keeperWindowPlan{aliases: map[string][]string{}, sources: map[string]string{}, windows: map[keeperWindowKey]keeperQuotaWindowUsage{}}
	for _, account := range accounts {
		addKeeperAuthAlias(p.aliases, account.Name, account.Name)
		addKeeperSourceAccountAlias(p.sources, account.Name, account.Name)
		if account.AuthIndex != nil {
			addKeeperAuthAlias(p.aliases, *account.AuthIndex, account.Name)
		}
		if account.Email != nil {
			addKeeperAuthAlias(p.aliases, *account.Email, account.Name)
			addKeeperSourceAccountAlias(p.sources, *account.Email, account.Name)
		}
		if account.Disabled {
			continue
		}
		pair := keeperQuotaWindowPairForAccount(account, now)
		if pair.Primary != nil {
			p.windows[keeperWindowKey{name: account.Name}] = *pair.Primary
		}
		if pair.Secondary != nil {
			p.windows[keeperWindowKey{name: account.Name, secondary: true}] = *pair.Secondary
		}
	}
	for _, names := range p.aliases {
		sort.Strings(names)
	}
	// Rebuild when the authoritative attribution inputs change, but not when
	// quota percentages or window bounds update. Those only replace the affected window.
	encoded, _ := json.Marshal([]any{upstream, p.aliases, p.sources})
	p.scope = fmt.Sprintf("%x", sha256.Sum256(encoded))
	return p
}

func (k keeperWindowKey) storageKey() string {
	if k.secondary {
		return "secondary:" + k.name
	}
	return "primary:" + k.name
}

func (e keeperWindowRollupEntry) matches(w keeperQuotaWindowUsage) bool {
	return e.Usage.WindowStart.Equal(w.WindowStart) && e.Usage.WindowEnd.Equal(w.WindowEnd)
}

func loadKeeperWindowRollup(ctx context.Context, tx *database.Tx) (keeperWindowRollup, string, error) {
	var raw string
	if err := tx.QueryRowContext(ctx, `SELECT snapshot FROM keeper_window_rollup_state WHERE id = 1`).Scan(&raw); err != nil {
		return keeperWindowRollup{}, "", err
	}
	var state keeperWindowRollup
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		return keeperWindowRollup{}, "", fmt.Errorf("decode credential usage checkpoint: %w", err)
	}
	return state, raw, nil
}

func (a *App) saveKeeperWindowRollup(ctx context.Context, expected string, state keeperWindowRollup) (bool, error) {
	data, err := json.Marshal(state)
	if err != nil {
		return false, err
	}
	// Page requests and the periodic worker can compute the same tail. Only
	// publish from the exact persisted base that supplied the counters/cursors.
	res, err := a.db.ExecContext(ctx, `UPDATE keeper_window_rollup_state SET snapshot = ? WHERE id = 1 AND snapshot = ?`, string(data), expected)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// Both rollups start immediately and use the same cadence, but neither one's
// backfill or remote dependencies can delay the other worker's next tick.
func (a *App) startResourceRollups(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	a.resourceRollupCancel = cancel
	run := func(name string, rollup func(context.Context) error) {
		defer a.resourceRollups.Done()
		ticker := time.NewTicker(keeperWindowRollupInterval)
		defer ticker.Stop()
		for {
			if err := rollup(ctx); err != nil && ctx.Err() == nil {
				log.Printf("%s usage rollup: %v", name, err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}
	a.resourceRollups.Add(2)
	go run("credential", a.runKeeperWindowRollup)
	go run("upstream", a.runUpstreamUsageRollup)
}

func (a *App) runKeeperWindowRollup(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, keeperWindowRollupBudget)
	defer cancel()
	// Without local inspection windows there is nothing to aggregate. In
	// particular, do not poll CPA on idle installations solely for this worker.
	var hasWindows int
	if err := a.db.QueryRowContext(ctx, `SELECT CASE WHEN EXISTS(SELECT 1 FROM codex_keeper_auth_states WHERE primary_reset_at IS NOT NULL OR secondary_reset_at IS NOT NULL) THEN 1 ELSE 0 END`).Scan(&hasWindows); err != nil || hasWindows == 0 {
		return err
	}
	cfg, err := a.loadConfig(ctx)
	if err != nil {
		return err
	}
	accounts, degraded, err := a.listKeeperCredentials(ctx, cfg)
	if err != nil || degraded {
		// A local-only list can miss ambiguity in credential aliases. Never
		// use it to replace an authoritative checkpoint.
		return err
	}
	plan := newKeeperWindowPlan(cfg.Collector.CLIProxyURL, accounts, time.Now())
	for ctx.Err() == nil {
		current, err := a.advanceKeeperWindowRollup(ctx, plan, keeperWindowRollupBatch)
		if current || err != nil {
			return err
		}
	}
	return nil
}

func (a *App) advanceKeeperWindowRollup(ctx context.Context, plan keeperWindowPlan, limit int) (bool, error) {
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	state, raw, err := loadKeeperWindowRollup(ctx, tx)
	if err != nil {
		return false, err
	}
	var head int64
	// The collector serializes PostgreSQL ID allocation/commit with the
	// usage_rollup_state lock; no lower ID can appear after this visible head.
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM usage_records`).Scan(&head); err != nil {
		return false, err
	}
	entries := make(map[string]keeperWindowRollupEntry, len(plan.windows))
	active := make(map[keeperWindowKey]keeperWindowRollupEntry, len(plan.windows))
	changed := state.Scope != plan.scope || len(state.Entries) != len(plan.windows)
	for key, window := range plan.windows {
		entry, ok := state.Entries[key.storageKey()]
		if !ok || state.Scope != plan.scope || !entry.matches(window) {
			entry = keeperWindowRollupEntry{BackfillTo: head, Usage: window}
			changed = true
		}
		entries[key.storageKey()] = entry
		if entry.Through < head {
			active[key] = entry
		}
	}
	state.Scope, state.Entries = plan.scope, entries
	through, err := applyKeeperWindowRows(ctx, tx, plan, active, head, limit)
	if err != nil {
		return false, err
	}
	for key, entry := range active {
		entry.Through = max(entry.Through, through)
		state.Entries[key.storageKey()] = entry
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	if !changed && len(active) == 0 {
		return true, nil
	}
	state.UpdatedAt = time.Now()
	wrote, err := a.saveKeeperWindowRollup(ctx, raw, state)
	return wrote && (len(active) == 0 || through == head), err
}

func (a *App) readKeeperWindowRollup(ctx context.Context, upstream string, accounts []keeperAccount, now time.Time, allowTail bool) (map[string]keeperQuotaWindowUsagePair, keeperWindowUsageStatus) {
	plan := newKeeperWindowPlan(upstream, accounts, now)
	if len(plan.windows) == 0 {
		return nil, keeperWindowUsageStatus{}
	}
	ctx, cancel := context.WithTimeout(ctx, keeperWindowTailBudget)
	defer cancel()
	tx, err := a.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, keeperWindowUsageStatus{Pending: true}
	}
	defer tx.Rollback()
	state, raw, err := loadKeeperWindowRollup(ctx, tx)
	if err != nil || state.Scope != plan.scope {
		return nil, keeperWindowUsageStatus{Pending: true}
	}
	ready := make(map[keeperWindowKey]keeperWindowRollupEntry, len(plan.windows))
	for key, window := range plan.windows {
		if entry, ok := state.Entries[key.storageKey()]; ok && entry.matches(window) && entry.Through >= entry.BackfillTo {
			ready[key] = entry
		}
	}
	status := keeperWindowUsageStatus{Pending: len(ready) != len(plan.windows)}
	if len(ready) == 0 {
		return nil, status
	}
	stamp := dbTime(state.UpdatedAt)
	status.UpdatedAt = &stamp
	base := keeperWindowResponses(plan, ready)
	if !allowTail {
		status.Pending = true
		return base, status
	}
	// Probe only IDs: reject an oversized tail before reading any JSON. Count
	// visible rows, not sequence gaps caused by failed transactions.
	var count int
	var head int64
	err = tx.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(id), 0) FROM (
		SELECT id FROM usage_records WHERE id > ? ORDER BY id LIMIT ?
	) AS tail`, keeperWindowFloor(ready), keeperWindowTailLimit+1).Scan(&count, &head)
	if err != nil || count > keeperWindowTailLimit {
		status.Pending = true
		return base, status
	}
	if count == 0 {
		return base, status
	}
	if _, err := applyKeeperWindowRows(ctx, tx, plan, ready, head, keeperWindowTailLimit+1); err != nil || ctx.Err() != nil {
		status.Pending = true
		return base, status
	}
	if err := tx.Commit(); err != nil {
		status.Pending = true
		return base, status
	}
	for key, entry := range ready {
		entry.Through = max(entry.Through, head)
		state.Entries[key.storageKey()] = entry
	}
	state.UpdatedAt = time.Now()
	if _, err := a.saveKeeperWindowRollup(ctx, raw, state); err != nil && ctx.Err() == nil {
		log.Printf("publish credential usage tail: %v", err)
	}
	stamp = dbTime(state.UpdatedAt)
	return keeperWindowResponses(plan, ready), status
}

func keeperWindowResponses(plan keeperWindowPlan, ready map[keeperWindowKey]keeperWindowRollupEntry) map[string]keeperQuotaWindowUsagePair {
	usages := make(map[string]keeperQuotaWindowUsagePair, len(ready))
	for key, entry := range ready {
		usage := entry.Usage
		usage.Stale = plan.windows[key].Stale
		usage.WindowSource = plan.windows[key].WindowSource
		pair := usages[key.name]
		if key.secondary {
			pair.Secondary = &usage
		} else {
			pair.Primary = &usage
		}
		usages[key.name] = pair
	}
	return usages
}

func keeperWindowFloor(entries map[keeperWindowKey]keeperWindowRollupEntry) int64 {
	var floor int64 = -1
	for _, entry := range entries {
		if floor == -1 || entry.Through < floor {
			floor = entry.Through
		}
	}
	return floor
}

func applyKeeperWindowRows(ctx context.Context, tx *database.Tx, plan keeperWindowPlan, entries map[keeperWindowKey]keeperWindowRollupEntry, head int64, limit int) (int64, error) {
	if len(entries) == 0 {
		return head, nil
	}
	var start, end time.Time
	for _, entry := range entries {
		start, end = keeperQuotaWindowBounds(start, end, &entry.Usage)
	}
	sharedSource := 0
	for _, name := range plan.sources {
		if name == "" {
			sharedSource = 1
			break
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, CAST(timestamp AS TEXT), source, source_account, auth_index, provider,
		failed, input_tokens, output_tokens, cached_tokens, cache_read_tokens, cache_creation_tokens, reasoning_tokens, total_tokens,
		COALESCE(base_cost_usd, cost_usd), unpriced,
		CASE WHEN ? = 1 OR source_account IS NULL OR TRIM(source_account) = '' THEN raw_json ELSE '' END
		FROM usage_records WHERE id > ? AND id <= ? AND timestamp >= ? AND timestamp < ? ORDER BY id LIMIT ?`,
		sharedSource, keeperWindowFloor(entries), head, dbTime(start), dbTime(end), limit)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var count int
	var last int64
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		var r UsageRecord
		var timestamp string
		var source, account, index, provider sql.NullString
		if err := rows.Scan(&last, &timestamp, &source, &account, &index, &provider, &r.Failed, &r.InputTokens,
			&r.OutputTokens, &r.CachedTokens, &r.CacheReadTokens, &r.CacheCreationTokens, &r.ReasoningTokens, &r.TotalTokens, &r.BaseCostUSD, &r.Unpriced, &r.RawJSON); err != nil {
			return 0, err
		}
		count++
		r.Timestamp, _ = parseDBTime(timestamp)
		r.Source, r.SourceAccount, r.AuthIndex = nullableString(source), nullableString(account), nullableString(index)
		r.Provider = nullableString(provider)
		r.CostStored = true
		r.BaseCostStored = true
		name, ok := keeperAccountNameForUsageRecord(r, plan.sources, plan.aliases)
		if !ok {
			continue
		}
		for _, secondary := range []bool{false, true} {
			key := keeperWindowKey{name: name, secondary: secondary}
			if entry, ok := entries[key]; ok && last > entry.Through && keeperRecordInQuotaWindow(r, &entry.Usage) {
				addRecordToKeeperQuotaWindowUsage(&entry.Usage, r, nil)
				entries[key] = entry
			}
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if count < limit {
		return head, nil
	}
	return last, nil
}
