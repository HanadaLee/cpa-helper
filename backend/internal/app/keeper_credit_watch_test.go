package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func creditItem(id, status string, exp time.Time) map[string]any {
	return map[string]any{"id": id, "status": status, "expires_at": exp.Format(time.RFC3339Nano)}
}

func TestKeeperDueCreditBoundaries(t *testing.T) {
	now := time.Now().UTC()
	lead := time.Hour
	items := []any{creditItem("late", "available", now.Add(lead+time.Second)), creditItem("expired", "available", now), creditItem("used", "redeemed", now.Add(time.Second)), creditItem("", "available", now.Add(time.Second)), creditItem("unknown", "", now.Add(time.Second)), map[string]any{"id": "permanent", "status": "available"}}
	b := map[string]any{"credits": items}
	if id, next := keeperDueCredit(b, now, lead); id != "" || !next.Equal(now.Add(time.Second)) {
		t.Fatalf("not due: %s %v", id, next)
	}
	b["credits"] = append(items, creditItem("at", "available", now.Add(lead)))
	if id, until := keeperDueCredit(b, now, lead); id != "at" || !until.Equal(now.Add(lead)) {
		t.Fatalf("boundary: %s %v", id, until)
	}
	if id, _ := keeperDueCredit(b, now, 0); id != "" {
		t.Fatal("redemption while disabled")
	}
	b["available_count"] = 0
	if id, _ := keeperDueCredit(b, now, lead); id != "" {
		t.Fatal("empty balance")
	}
}

func TestKeeperAutoResetCreditByID(t *testing.T) {
	a := newQuotaTestApp(t)
	a.keeper = NewKeeperRunner(a)
	ctx := context.Background()
	now := time.Now().UTC()
	var calls []map[string]string
	queries := 0
	code := "reset"
	replaceOnRecheck := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v0/management/api-call" || r.Header.Get("Authorization") != "Bearer test-management-key" {
			t.Errorf("unexpected management request")
			w.WriteHeader(400)
			return
		}
		var q struct {
			Method, URL, Data string
			Index             string `json:"auth_index"`
		}
		if json.NewDecoder(r.Body).Decode(&q) != nil || q.Index != "idx" {
			t.Error("wrong credential")
			return
		}
		var body any
		switch {
		case q.Method == "GET" && q.URL == keeperResetCreditsURL:
			queries++
			items := []any{creditItem("later", "available", now.Add(7*24*time.Hour))}
			if !replaceOnRecheck || queries%2 == 1 {
				items = append(items, creditItem("due", "available", now.Add(time.Hour)))
			}
			body = map[string]any{"credits": items, "available_count": len(items)}
		case q.Method == "POST" && q.URL == keeperResetCreditsConsumeURL:
			var p map[string]string
			_ = json.Unmarshal([]byte(q.Data), &p)
			calls = append(calls, p)
			body = map[string]any{"code": code}
		default:
			t.Error("unexpected upstream target")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status_code": 200, "body": body})
	}))
	defer srv.Close()
	configureKeeperTestCPA(t, a, srv.URL, func(c *AppConfig) { c.CodexKeeper.ResetCreditLeadMinutes = 60 })
	cfg, err := a.loadConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	item := map[string]any{"auth_index": "idx"}
	run := func() error { _, e := a.inspectKeeperCredit(ctx, cfg, "sample", item, time.Hour); return e }
	if err := run(); err != nil {
		t.Fatal(err)
	}
	code = "already_redeemed"
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[0]["credit_id"] != "due" || calls[1]["credit_id"] != "due" || len(calls[0]["redeem_request_id"]) != 36 || calls[0]["redeem_request_id"] != calls[1]["redeem_request_id"] {
		t.Fatalf("unexpected POSTs %v", calls)
	}
	replaceOnRecheck = true
	if err := run(); err != nil || len(calls) != 2 {
		t.Fatalf("stale inventory: %v, calls %d", err, len(calls))
	}
	replaceOnRecheck = false
	code = "unknown"
	if err := run(); err == nil {
		t.Fatal("unknown receipt reported as confirmed")
	}
}
