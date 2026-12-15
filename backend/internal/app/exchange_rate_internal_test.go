package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Reduced from the raw BOC priceTable markup, before its date-splitting script.
const bocPageFixture = `<table><tr><td>美元</td><td>999</td></tr></table>
<table cellpadding="0" align="left" cellspacing="0" width="100%" id="priceTable">
<thead><tr>
<th>货币名称</th><th>现汇买入价</th><th>现钞买入价</th><th>现汇卖出价</th>
<th>现钞卖出价</th><th>中行折算价</th><th>发布日期</th><th>发布时间</th>
</tr></thead>
<tr data-currency='澳大利亚元'>
<td>澳大利亚元</td><td>1</td><td>2</td><td>3</td><td>4</td><td>5</td>
<td class="pjrq">2026/12/15 09:53:18</td><td>09:53:18</td></tr>
<tr data-currency='美元'>
<td>美元</td><td>668.12</td><td>668.12</td><td>670.93</td><td>670.93</td>
<td>670.66</td><td class="pjrq">2026/12/15 09:53:19</td><td>09:53:19</td>
</tr></table>`

func TestBOCExchangeRate(t *testing.T) {
	for _, page := range []string{
		bocPageFixture,
		strings.Replace(bocPageFixture, "2026/12/15 09:53:19", "2026.12.15", 1),
		strings.NewReplacer("2026/12/15 09:53:19", "2026-12-15", "<td>670.66</td>", "<td>&nbsp;<span>670.66</span></td>").Replace(bocPageFixture),
	} {
		rate, err := parseBOCExchangeRate([]byte(page))
		if err != nil || rate.USDCNY != 6.7066 || rate.PublishedAt.Format(time.RFC3339) != "2026-12-15T09:53:19+08:00" {
			t.Fatalf("USD conversion quote: %+v, %v", rate, err)
		}
	}
	for _, invalid := range []string{"", "0", "-67", "NaN", "Inf", "--", "1e9", "670.66%"} {
		if _, err := parseBOCExchangeRate([]byte(strings.Replace(bocPageFixture, "670.66", invalid, 1))); err == nil {
			t.Errorf("accepted price %q", invalid)
		}
	}
	for _, missing := range []string{"中行折算价", "2026/12/15 09:53:19", "<td>美元</td>", "<td>670.66</td>"} {
		if _, err := parseBOCExchangeRate([]byte(strings.ReplaceAll(bocPageFixture, missing, "--"))); err == nil {
			t.Errorf("accepted page missing %s", missing)
		}
	}
}

func TestBOCExchangeRateHTTP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/error":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "/oversized":
			io.WriteString(w, strings.Repeat(" ", 2<<20))
		case "/invalid":
			io.WriteString(w, "not the exchange rate page")
			return
		}
		io.WriteString(w, bocPageFixture)
	}))
	defer server.Close()
	rate, err := fetchBOCPage(t.Context(), server.Client(), server.URL)
	if err != nil || rate.USDCNY != 6.7066 || rate.FetchedAt.IsZero() {
		t.Fatalf("valid page: %+v %v", rate, err)
	}
	for _, path := range []string{"/error", "/oversized", "/invalid"} {
		if _, err := fetchBOCPage(t.Context(), server.Client(), server.URL+path); err == nil {
			t.Errorf("accepted %s response", path)
		}
	}
}

func TestExchangeRateDailyRefresh(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		t.Run(engine, func(t *testing.T) {
			if engine == "postgres" {
				t.Setenv("CPA_HELPER_DATABASE_URL", isolatedPostgres(t))
			}
			ctx := t.Context()
			a := newQuotaTestApp(t)
			reopen := func() *App {
				t.Helper()
				reader, err := NewWithOptions(ctx, NewOptions{RequireReady: true})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(reader.Close)
				return reader
			}
			first := time.Date(2026, 12, 15, 23, 50, 0, 0, appTimeLocation)
			want := exchangeRate{USDCNY: 6.7066, PublishedAt: first.Add(-time.Hour), FetchedAt: first}
			calls := 0
			fetch := func(context.Context) (exchangeRate, error) {
				calls++
				return want, nil
			}
			peer := reopen()
			next, err := a.refreshExchangeRate(ctx, first.UTC(), func(ctx context.Context) (exchangeRate, error) {
				// Simulate a second instance starting while the first HTTP request is in flight.
				if _, err := peer.refreshExchangeRate(ctx, first, fetch); err != nil || calls != 0 || peer.currentExchangeRate().USDCNY != 0 {
					t.Fatalf("duplicate in-flight request: calls=%d %v", calls, err)
				}
				return fetch(ctx)
			})
			if err != nil || calls != 1 || a.currentExchangeRate() != want || next.Format(time.RFC3339) != "2026-12-16T10:00:00+08:00" {
				t.Fatalf("initial fetch: %+v %s calls=%d %v", a.currentExchangeRate(), next, calls, err)
			}
			if _, err := peer.refreshExchangeRate(ctx, first.Add(time.Minute), fetch); err != nil || calls != 1 || peer.currentExchangeRate() != want {
				t.Fatalf("peer fetched again or missed committed rate: %+v calls=%d %v", peer.currentExchangeRate(), calls, err)
			}
			peer.Close()
			a.Close()
			a = reopen()
			if a.currentExchangeRate() != want {
				t.Fatalf("restart lost quote: %+v", a.currentExchangeRate())
			}
			if _, err := a.refreshExchangeRate(ctx, first.Add(9*time.Minute).UTC(), fetch); err != nil || calls != 1 {
				t.Fatalf("same Beijing day: calls=%d %v", calls, err)
			}
			// Next Beijing day, still the same UTC day. A failure must not
			// change the quote or allow a restart to bypass retry throttling.
			midnight := first.Add(10 * time.Minute).UTC()
			_, err = a.refreshExchangeRate(ctx, midnight, func(context.Context) (exchangeRate, error) {
				calls++
				return exchangeRate{}, errors.New("source offline")
			})
			if err == nil || calls != 2 || a.currentExchangeRate() != want {
				t.Fatalf("failed refresh: %+v calls=%d %v", a.currentExchangeRate(), calls, err)
			}
			a.Close()
			a = reopen()
			if _, err := a.refreshExchangeRate(ctx, midnight.Add(30*time.Minute), fetch); err != nil || calls != 2 || a.currentExchangeRate() != want {
				t.Fatalf("restart during backoff: %+v calls=%d %v", a.currentExchangeRate(), calls, err)
			}
			want.USDCNY = 6.71
			want.FetchedAt = midnight.Add(exchangeRateRetry).In(appTimeLocation)
			if _, err := a.refreshExchangeRate(ctx, want.FetchedAt, fetch); err != nil || calls != 3 || a.currentExchangeRate() != want {
				t.Fatalf("retry: %+v calls=%d %v", a.currentExchangeRate(), calls, err)
			}
			later := want.FetchedAt.AddDate(0, 0, 1)
			_, err = a.refreshExchangeRate(ctx, later, func(context.Context) (exchangeRate, error) {
				return exchangeRate{USDCNY: 6.5, PublishedAt: want.PublishedAt.Add(-time.Minute), FetchedAt: later}, nil
			})
			if err == nil || a.currentExchangeRate() != want || reopen().currentExchangeRate() != want {
				t.Fatalf("older publication replaced last known rate: %+v %v", a.currentExchangeRate(), err)
			}
		})
	}
}

func TestExchangeRateAsyncStartupAndCancellation(t *testing.T) {
	a := newQuotaTestApp(t)
	started := make(chan struct{})
	a.startExchangeRateSync(t.Context(), func(ctx context.Context) (exchangeRate, error) {
		close(started)
		<-ctx.Done()
		return exchangeRate{}, ctx.Err()
	})
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("first fetch was not started")
	}
	if got := a.currentExchangeRate(); got != (exchangeRate{}) {
		t.Fatalf("unexpected quote before first fetch: %+v", got)
	}
	a.Close()
}

func TestExchangeRateEndpoint(t *testing.T) {
	a := newQuotaTestApp(t)
	const path = "/api/exchange-rate"
	if rec := oidcTestRequest(t, a, "GET", path, nil, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d %s", rec.Code, rec.Body.String())
	}
	cfg, err := a.loadConfig(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var sessions [][]*http.Cookie
	for _, role := range []string{"member", "admin"} {
		id := seedQuotaTestUser(t, a, role)
		if role == "admin" {
			if _, err := a.db.Exec(`UPDATE users SET is_admin = 1 WHERE id = ?`, id); err != nil {
				t.Fatal(err)
			}
		}
		w := httptest.NewRecorder()
		if err := setSessionCookie(w, id, cfg.SessionSecret); err != nil {
			t.Fatal(err)
		}
		sessions = append(sessions, w.Result().Cookies())
	}
	check := func(want map[string]any) {
		t.Helper()
		for _, cookies := range sessions {
			rec := oidcTestRequest(t, a, "GET", path, nil, cookies)
			var got map[string]any
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("response: %d %s, want %v", rec.Code, rec.Body.String(), want)
			}
		}
	}
	check(map[string]any{"usd_cny": nil, "published_at": nil, "fetched_at": nil})
	now := time.Date(2026, 12, 15, 2, 0, 0, 0, time.UTC)
	a.exchangeRate.Store(&exchangeRate{USDCNY: 6.7066, PublishedAt: now.Add(-time.Minute), FetchedAt: now})
	check(map[string]any{"usd_cny": 6.7066, "published_at": "2026-12-15T09:59:00+08:00", "fetched_at": "2026-12-15T10:00:00+08:00"})
	if rec := oidcTestRequest(t, a, "POST", path, nil, sessions[0]); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: %d %s", rec.Code, rec.Body.String())
	}
}
