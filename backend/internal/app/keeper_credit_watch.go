package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
)

const maxCreditLeadMinutes = 7 * 24 * 60

// Select only individually identifiable banked credits. Never fall back to an
// untargeted redemption when the upstream omits the ID or expiration.
func keeperDueCredit(body map[string]any, now time.Time, lead time.Duration) (string, time.Time) {
	if lead <= 0 || keeperResetCreditsAvailableCount(body) == 0 {
		return "", time.Time{}
	}
	var id string
	var earliest time.Time
	for _, c := range keeperResetCreditObjects(body) {
		key := keeperString(c["id"])
		if key == "" || !strings.EqualFold(keeperString(c["status"]), "available") {
			continue
		}
		exp := keeperTimeValue(firstKeeperValue(c["expires_at"], c["expiresAt"]))
		if exp == nil || !exp.After(now) {
			continue
		}
		if id == "" || exp.Before(earliest) || (exp.Equal(earliest) && key < id) {
			earliest, id = *exp, key
		}
	}
	if id == "" {
		return "", time.Time{}
	}
	if earliest.After(now.Add(lead)) {
		return "", earliest.Add(-lead)
	}
	return id, earliest
}

func (a *App) startKeeperCreditWatch(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	a.creditWatchCancel = cancel
	a.creditWatchDone = make(chan struct{})
	go func() {
		defer close(a.creditWatchDone)
		next := map[string]time.Time{}
		priorMinutes := 0 // Do not append a synthetic event on startup when the policy is off.
		tick := time.NewTicker(30 * time.Second)
		defer tick.Stop()
		for {
			cfg, err := a.loadConfig(ctx)
			if err == nil && cfg.CodexKeeper.ResetCreditLeadMinutes != priorMinutes {
				clear(next)
				priorMinutes = cfg.CodexKeeper.ResetCreditLeadMinutes
				a.keeper.log(fmt.Sprintf("Codex 临期重置巡检：提前 %d 分钟（0 为关闭）", priorMinutes))
			}
			if err == nil && priorMinutes > 0 && cfg.Collector.ManagementKey != "" {
				err = a.inspectKeeperCredits(ctx, cfg, next)
			}
			if err != nil && ctx.Err() == nil {
				a.keeper.log("Codex 临期重置巡检未完成，下轮重试")
			}
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
}

func (a *App) inspectKeeperCredits(ctx context.Context, cfg AppConfig, next map[string]time.Time) error {
	files, err := a.listKeeperRemoteAuthFiles(ctx, cfg)
	if err != nil {
		return err
	}
	byName := keeperRemoteAuthFilesByName(files)
	var group errgroup.Group
	group.SetLimit(max(1, min(cfg.CodexKeeper.WorkerThreads, 4)))
	type wake struct {
		name string
		at   time.Time
	}
	wakes := make(chan wake, len(byName))
	for name := range next {
		if _, ok := byName[name]; !ok {
			delete(next, name)
		}
	}
	for name, item := range byName {
		if ctx.Err() != nil {
			break
		}
		if !keeperIsCodexProvider(keeperCredentialProvider(item)) || keeperRemoteAuthIndex(item) == nil || keeperBool(item["disabled"]) || keeperBool(item["requires_sign_in"]) || keeperBool(item["use_siwc"]) || time.Now().Before(next[name]) {
			continue
		}
		// Bound discovery traffic but recheck known expirations as soon as they enter the window.
		lead := time.Duration(cfg.CodexKeeper.ResetCreditLeadMinutes) * time.Minute
		next[name] = time.Now().Add(min(5*time.Minute, lead/2))
		group.Go(func() error {
			when, err := a.inspectKeeperCredit(ctx, cfg, name, item, lead)
			if err != nil && ctx.Err() == nil {
				a.keeper.log(name + ": 临期重置查询或兑换未确认，稍后重新查询")
			}
			wakes <- wake{name, when}
			return nil
		})
	}
	_ = group.Wait()
	close(wakes)
	for w := range wakes {
		if !w.at.IsZero() && w.at.Before(next[w.name]) {
			next[w.name] = w.at
		}
	}
	return ctx.Err()
}

func (a *App) inspectKeeperCredit(ctx context.Context, cfg AppConfig, name string, item map[string]any, lead time.Duration) (time.Time, error) {
	query := func() (map[string]any, error) {
		return a.keeperResetCreditsAPICall(ctx, cfg, item, http.MethodGet, keeperResetCreditsURL, "", "查询重置次数")
	}
	body, err := query()
	if err != nil {
		return time.Time{}, err
	}
	a.storeKeeperResetCredits(name, keeperResetCreditsResponseFromBody(body, time.Now()))
	if key, when := keeperDueCredit(body, time.Now(), lead); key == "" {
		return when, nil
	}
	// A manual redemption may have changed the balance since discovery. Check
	// both the active policy and upstream inventory again under the redemption lock.
	a.keeperRedeemMu.Lock()
	defer a.keeperRedeemMu.Unlock()
	active, err := a.loadConfig(ctx)
	if err != nil {
		return time.Time{}, err
	}
	if active.Collector.CLIProxyURL != cfg.Collector.CLIProxyURL || active.Collector.ManagementKey != cfg.Collector.ManagementKey || active.CodexKeeper.ResetCreditLeadMinutes == 0 {
		return time.Time{}, nil
	}
	body, err = query()
	if err != nil {
		return time.Time{}, err
	}
	key, until := keeperDueCredit(body, time.Now(), time.Duration(active.CodexKeeper.ResetCreditLeadMinutes)*time.Minute)
	if key == "" {
		return until, nil
	}
	// Stable for the same credit across aliases, overlapping replicas and restarts.
	id := uuid.NewSHA1(uuid.NameSpaceURL, []byte(keeperResetCreditsConsumeURL+"#"+key)).String()
	payload, _ := json.Marshal(map[string]string{"redeem_request_id": id, "credit_id": key})
	deadline, cancel := context.WithDeadline(ctx, until)
	defer cancel()
	// Never retry a POST past expiry. A later scan must independently re-query eligibility.
	cfg.CodexKeeper.MaxRetries = 0
	reply, err := a.keeperResetCreditsAPICall(deadline, cfg, item, http.MethodPost, keeperResetCreditsConsumeURL, string(payload), "使用重置次数")
	a.deleteCachedKeeperResetCredits(name)
	if err != nil {
		return time.Time{}, err
	}
	switch code := keeperString(reply["code"]); code {
	case "reset", "already_redeemed":
		a.keeper.log(fmt.Sprintf("%s: 临期重置已确认（%s），最早到期 %s", name, code, until.Format(time.RFC3339)))
	case "nothing_to_reset", "no_credit":
		a.keeper.log(name + ": 上游未扣除重置次数：" + code)
	default:
		return time.Time{}, fmt.Errorf("unexpected redemption receipt")
	}
	return time.Now().Add(30 * time.Second), nil
}
