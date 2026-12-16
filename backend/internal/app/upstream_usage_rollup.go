package app

import (
	"context"
	"time"

	"cpa-helper/backend/internal/platform/database"
)

// Keep attribution independent of the mutable upstream list. Only the hashed
// source key, never the original source or the configured API key, is needed.
type upstreamHourKey struct {
	bucket, provider, auth, authIndex, sourceKey, model string
}

func (a *App) runUpstreamUsageRollup(parent context.Context) error {
	ctx, cancel := context.WithTimeout(parent, keeperWindowRollupBudget)
	defer cancel()
	for ctx.Err() == nil {
		n, err := a.rollupUpstreamUsageBatch(ctx, keeperWindowRollupBatch)
		if ctx.Err() != nil {
			// The next tick resumes from the last fully committed batch.
			return nil
		}
		if err != nil || n < keeperWindowRollupBatch {
			return err
		}
	}
	return nil
}

func lockUpstreamUsageState(ctx context.Context, tx *database.Tx) (int64, error) {
	var watermark int64
	err := tx.QueryRowContext(ctx, `SELECT last_rolled_usage_id FROM upstream_usage_state WHERE id = 1`+tx.ForUpdate()).Scan(&watermark)
	return watermark, err
}

// The collector serializes ID allocation and commit. The independent checkpoint
// serializes these additive updates with other workers, repricing and cleanup.
func (a *App) rollupUpstreamUsageBatch(ctx context.Context, limit int) (int, error) {
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	lastID, err := lockUpstreamUsageState(ctx, tx)
	if err != nil {
		return 0, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+upstreamUsageRawColumns+` FROM usage_records WHERE id > ? ORDER BY id LIMIT ?`, lastID, limit)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	hours := make(map[upstreamHourKey]upstreamUsageRow)
	count := 0
	for rows.Next() {
		id, sample, err := scanUpstreamUsageSample(rows)
		if err != nil {
			return 0, err
		}
		lastID = id
		count++
		if isOAuthUpstreamAuth(sample.auth) {
			continue
		}
		key := upstreamHourKey{dbTime(sample.timestamp.In(appTimeLocation).Truncate(time.Hour)), sample.provider, sample.auth, sample.authIndex, sample.sourceKey, sample.model}
		total := hours[key]
		total.mergeTotals(sample.metrics)
		hours[key] = total
	}
	if err := rows.Err(); err != nil || count == 0 {
		return 0, err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO upstream_usage_hourly
		(bucket_start, provider, auth, auth_index, source_key, model, record_count, failed_count,
		input_tokens, output_tokens, cached_tokens, reasoning_tokens, total_tokens, base_cost_usd, unpriced_records)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (bucket_start, provider, auth, auth_index, source_key, model) DO UPDATE SET
		record_count = upstream_usage_hourly.record_count + excluded.record_count,
		failed_count = upstream_usage_hourly.failed_count + excluded.failed_count,
		input_tokens = upstream_usage_hourly.input_tokens + excluded.input_tokens,
		output_tokens = upstream_usage_hourly.output_tokens + excluded.output_tokens,
		cached_tokens = upstream_usage_hourly.cached_tokens + excluded.cached_tokens,
		reasoning_tokens = upstream_usage_hourly.reasoning_tokens + excluded.reasoning_tokens,
		total_tokens = upstream_usage_hourly.total_tokens + excluded.total_tokens,
		base_cost_usd = ROUND(upstream_usage_hourly.base_cost_usd + excluded.base_cost_usd, 8),
		unpriced_records = upstream_usage_hourly.unpriced_records + excluded.unpriced_records`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	for k, m := range hours {
		if _, err := stmt.ExecContext(ctx, k.bucket, k.provider, k.auth, k.authIndex, k.sourceKey, k.model,
			m.Records, m.FailedRecords, m.InputTokens, m.OutputTokens, m.CachedTokens, m.ReasoningTokens,
			m.TotalTokens, m.BaseCostUSD, m.UnpricedRecords); err != nil {
			return 0, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE upstream_usage_state SET last_rolled_usage_id = ? WHERE id = 1`, lastID); err != nil {
		return 0, err
	}
	return count, tx.Commit()
}
