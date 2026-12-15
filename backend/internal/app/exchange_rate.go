package app

import (
	"context"
	"fmt"
	"log"
	"math"
	"net/http"
	"time"
)

// Display/export only; usage pricing and quota accounting stay in USD.
type exchangeRate struct {
	USDCNY      float64
	PublishedAt time.Time
	FetchedAt   time.Time
}

func (a *App) currentExchangeRate() exchangeRate {
	if rate := a.exchangeRate.Load(); rate != nil {
		return *rate
	}
	return exchangeRate{}
}

func (a *App) handleExchangeRate(w http.ResponseWriter, r *http.Request) error {
	if err := requireMethod(r, http.MethodGet); err != nil {
		return err
	}
	if _, err := a.currentUser(r.Context(), r); err != nil {
		return err
	}
	rate := a.currentExchangeRate()
	var usdCNY *float64
	if rate.USDCNY > 0 {
		usdCNY = &rate.USDCNY
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"usd_cny": usdCNY, "published_at": rate.PublishedAt, "fetched_at": rate.FetchedAt,
	})
	return nil
}

func (a *App) loadExchangeRate(ctx context.Context) error {
	var rate exchangeRate
	var published, fetched string
	if err := a.db.QueryRowContext(ctx, `SELECT usd_cny, published_at, fetched_at FROM exchange_rate WHERE id = 1`).
		Scan(&rate.USDCNY, &published, &fetched); err != nil {
		return err
	}
	if rate.USDCNY == 0 && published == "" && fetched == "" {
		return nil
	}
	rate.PublishedAt, _ = parseDBTime(published)
	rate.FetchedAt, _ = parseDBTime(fetched)
	if rate.USDCNY <= 0 || math.IsNaN(rate.USDCNY) || math.IsInf(rate.USDCNY, 0) || rate.PublishedAt.IsZero() || rate.FetchedAt.IsZero() {
		return fmt.Errorf("invalid persisted exchange rate")
	}
	a.exchangeRate.Store(&rate)
	return nil
}

const exchangeRateRetry = time.Hour

type exchangeRateFetcher func(context.Context) (exchangeRate, error)

func (a *App) startExchangeRateSync(parent context.Context, fetch exchangeRateFetcher) {
	ctx, cancel := context.WithCancel(parent)
	a.exchangeRateCancel = cancel
	a.exchangeRateDone = make(chan struct{})
	go func() {
		defer close(a.exchangeRateDone)
		for ctx.Err() == nil {
			next, err := a.refreshExchangeRate(ctx, time.Now(), fetch)
			if err != nil && ctx.Err() == nil {
				log.Printf("exchange rate refresh failed: %v", err)
				next = time.Now().Add(exchangeRateRetry)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Until(next)):
			}
		}
	}()
}

func (a *App) refreshExchangeRate(ctx context.Context, now time.Time, fetch exchangeRateFetcher) (time.Time, error) {
	now = now.In(appTimeLocation)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, appTimeLocation)
	// Catch up immediately on startup. For continuous operation use the morning
	// quote rather than fetching yesterday's closing quote at midnight.
	next := today.AddDate(0, 0, 1).Add(10 * time.Hour)
	if !a.currentExchangeRate().FetchedAt.Before(today) {
		return next, nil
	}

	// Claim the attempt before network I/O, without holding a transaction. A
	// failed attempt throttles other processes and restarts, not just this loop.
	attempt := apiDateTime(now)
	res, err := a.db.ExecContext(ctx, `UPDATE exchange_rate SET attempted_at = ?
		WHERE id = 1 AND fetched_at < ? AND attempted_at <= ?`, attempt, apiDateTime(today), apiDateTime(now.Add(-exchangeRateRetry)))
	if err != nil {
		return time.Time{}, err
	}
	claimed, err := res.RowsAffected()
	if err != nil {
		return time.Time{}, err
	}
	if claimed == 0 {
		if err := a.loadExchangeRate(ctx); err != nil {
			return time.Time{}, err
		}
		if a.currentExchangeRate().FetchedAt.Before(today) {
			// Another worker may still be fetching. Recheck locally, not over HTTP.
			return now.Add(5 * time.Minute), nil
		}
		return next, nil
	}
	rate, err := fetch(ctx)
	if err != nil {
		return time.Time{}, err
	}
	if rate.PublishedAt.Before(a.currentExchangeRate().PublishedAt) {
		return time.Time{}, fmt.Errorf("BOC returned an older publication")
	}
	res, err = a.db.ExecContext(ctx, `UPDATE exchange_rate SET usd_cny = ?, published_at = ?, fetched_at = ?, attempted_at = ''
		WHERE id = 1 AND attempted_at = ?`, rate.USDCNY, apiDateTime(rate.PublishedAt), apiDateTime(rate.FetchedAt), attempt)
	if err != nil {
		return time.Time{}, err
	}
	if saved, err := res.RowsAffected(); err != nil || saved != 1 {
		return time.Time{}, fmt.Errorf("exchange rate not saved: rows=%d, err=%v", saved, err)
	}
	a.exchangeRate.Store(&rate)
	return next, nil
}
