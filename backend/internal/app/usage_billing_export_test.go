package app

import (
	"context"
	"fmt"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func TestUsageBillingExportMatchesDashboard(t *testing.T) {
	a := newQuotaTestApp(t)
	handler := a.Routes()
	admin := requestJSONForPricingTest(t, handler, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)
	start := time.Now().In(appTimeLocation).AddDate(0, 0, -2).Truncate(time.Hour)
	end := start.Add(3 * time.Hour)
	for i := range 55 {
		seedQuotaTestUser(t, a, fmt.Sprintf("user-%02d", i))
	}
	var selected int
	if err := a.db.QueryRow("SELECT id FROM users WHERE username='user-00'").Scan(&selected); err != nil {
		t.Fatal(err)
	}
	// User-editable text must remain text, never an executable spreadsheet formula.
	nickname := `=HYPERLINK("https://example.com", "用户")`
	if _, err := a.db.Exec("UPDATE users SET nickname=? WHERE id=?", nickname, selected); err != nil {
		t.Fatal(err)
	}
	seedQuotaTestPrice(t, a, "openai", "test-model", 999999)
	insert := func(name string, offset int, cost float64, failed, unpriced bool) {
		t.Helper()
		_, err := a.db.Exec(`INSERT INTO usage_records (created_at, timestamp, usage_username,
			provider, model, endpoint, failed, total_tokens, cost_usd, unpriced, dedupe_key, raw_json)
			VALUES (?, ?, ?, 'openai', 'test-model', '/v1/responses', ?, 1234567, ?, ?, ?, '{}')`,
			dbTime(start), dbTime(start.Add(time.Duration(offset)*time.Minute)), name, failed, cost, unpriced, fmt.Sprintf("%s-%d", name, offset))
		if err != nil {
			t.Fatal(err)
		}
	}
	insert("user-00", -1, 999, false, false)
	insert("user-00", 15, 12.34567891, false, false)
	insert("user-00", 20, 0, true, true)
	insert("former-user", 25, 0.00000013, false, false)
	insert("user-02", 26, 0.00004, false, false) // Only the USD amount rounds to zero.
	insert("user-03", 27, 0.00005, false, false) // Rounds up at the four-decimal boundary.
	insert("", 30, 1, false, false)
	insert("user-00", 180, 999, false, false)
	if _, err := a.rollupUsageBatch(context.Background(), usageRollupBatchSize); err != nil {
		t.Fatal(err)
	}
	insert("user-01", 75, 2.5, false, false) // Unaggregated tail.

	quote := &exchangeRate{
		USDCNY:      7.12345678,
		PublishedAt: time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC),
		FetchedAt:   time.Date(2026, 12, 15, 2, 59, 0, 0, time.UTC),
	}
	for _, tc := range []struct {
		name, language, extra string
		rate                  *exchangeRate
	}{
		{"all", "zh", "", quote},
		{"filtered", "en", fmt.Sprintf("&user_id=%d&provider=ignored&model=test-model&endpoint=%%2Fv1%%2Fresponses&failed=false", selected), quote},
		{"zero-cost", "zh", "&failed=true", quote},
		{"no-rate", "zh", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a.exchangeRate.Store(tc.rate)
			query := "?scope=admin&start=" + url.QueryEscape(usageAPITime(start)) + "&end=" + url.QueryEscape(usageAPITime(end)) + tc.extra
			var bill usageBillingResponse
			requestJSONForPricingTest(t, handler, http.MethodGet, "/api/usage/billing"+query, nil, admin, &bill)
			request := httptest.NewRequest(http.MethodGet, "/api/usage/billing/export"+query+"&lang="+tc.language+"&page=2&page_size=1", nil)
			for _, cookie := range admin {
				request.AddCookie(cookie)
			}
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusOK || recorder.Header().Get("Content-Type") != billingWorkbookContentType {
				t.Fatalf("export status=%d headers=%v body=%s", recorder.Code, recorder.Header(), recorder.Body.String())
			}
			media, params, err := mime.ParseMediaType(recorder.Header().Get("Content-Disposition"))
			if err != nil || media != "attachment" || !strings.HasSuffix(params["filename"], ".xlsx") || recorder.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatalf("export download headers=%v err=%v", recorder.Header(), err)
			}
			book, err := excelize.OpenReader(recorder.Body)
			if err != nil {
				t.Fatal(err)
			}
			defer book.Close()
			sheet := book.GetSheetList()[0]
			if (tc.language == "en" && sheet != "Cost Accounting") || (tc.language == "zh" && sheet != "费用核算") {
				t.Fatalf("unexpected localized sheet name: %s", sheet)
			}
			get := func(cell string) string {
				t.Helper()
				value, err := book.GetCellValue(sheet, cell, excelize.Options{RawCellValue: true})
				if err != nil {
					t.Fatal(err)
				}
				return value
			}
			assertNumber := func(cell string, want float64) {
				t.Helper()
				// Excelize writes numbers with either the default cell type or explicit n.
				kind, err := book.GetCellType(sheet, cell)
				if err != nil || (kind != excelize.CellTypeUnset && kind != excelize.CellTypeNumber) {
					t.Fatalf("%s is not a numeric cell: type=%v err=%v", cell, kind, err)
				}
				got, err := strconv.ParseFloat(get(cell), 64)
				if err != nil || got != want {
					t.Fatalf("%s numeric value=%v err=%v want=%v", cell, got, err, want)
				}
			}
			assertAmount := func(cell string, want float64) {
				t.Helper()
				assertNumber(cell, want)
				// Excelize does not evaluate conditional number formats. Check
				// the actual format saved in the XLSX, including the zero case.
				styleID, err := book.GetCellStyle(sheet, cell)
				if err != nil {
					t.Fatal(err)
				}
				style, err := book.GetStyle(styleID)
				if err != nil {
					t.Fatal(err)
				}
				const format = `[>=0.00005]#,##0.0000;[>0]"<0.0001";#,##0.0000`
				if style.CustomNumFmt == nil {
					t.Fatalf("%s: missing amount format", cell)
				}
				if *style.CustomNumFmt != format {
					t.Fatalf("%s: format=%q want=%q", cell, *style.CustomNumFmt, format)
				}
			}
			assertCNY := func(cell string, usd float64) {
				t.Helper()
				if tc.rate != nil {
					assertAmount(cell, usd*tc.rate.USDCNY)
				} else if got := get(cell); got != "" {
					t.Fatalf("unavailable rate: %s=%q want blank", cell, got)
				}
			}
			source := "中国银行 · 美元中行折算价（人民币元/100 美元）"
			if tc.language == "en" {
				source = "Bank of China · BOC conversion rate (CNY per 100 USD)"
			}
			if get("A7") != source || !strings.Contains(get("I8"), "CNY") {
				t.Fatalf("incorrect rate source or currency: %s, %s", get("A7"), get("I8"))
			}
			if tc.rate != nil {
				assertAmount("C7", 100*tc.rate.USDCNY)
				if get("E7") != "2026-12-15 09:00:00" || get("H7") != "2026-12-15 10:59:00" {
					t.Fatalf("wrong quote times: published=%s fetched=%s", get("E7"), get("H7"))
				}
			} else if get("C7") != "" || get("E7") != "" || get("H7") != "" {
				t.Fatal("missing quote must not produce a rate or timestamps")
			}
			assertAmount("B5", bill.Summary.CostUSD)
			assertCNY("B6", bill.Summary.CostUSD)
			assertNumber("D5", float64(bill.Summary.Records))
			assertNumber("F5", float64(bill.Summary.TotalTokens))
			assertNumber("H5", float64(len(bill.Items)))
			if !strings.Contains(get("B2"), start.Format("2006-01-02 15:04:05")) || !strings.Contains(get("B2"), end.Format("2006-01-02 15:04:05")) {
				t.Fatalf("wrong export period: %s", get("B2"))
			}
			if tc.name == "all" && len(bill.Items) != 58 {
				t.Fatalf("missing zero-usage/orphan users or export paginated: %d", len(bill.Items))
			}
			if tc.name == "filtered" && (len(bill.Items) != 1 || !strings.Contains(get("B3"), "test-model") || !strings.Contains(get("B3"), "Success")) {
				t.Fatalf("filters missing: %s, %d items", get("B3"), len(bill.Items))
			}
			for i, item := range bill.Items {
				row := i + 9
				assertAmount(fmt.Sprintf("F%d", row), item.CostUSD)
				assertCNY(fmt.Sprintf("I%d", row), item.CostUSD)
				if get(fmt.Sprintf("B%d", row)) != item.Username {
					t.Fatalf("row %d has wrong username", row)
				}
				label := get(fmt.Sprintf("A%d", row))
				if label == "" || (item.Label != "" && label != item.Label) {
					t.Fatalf("row %d has wrong label: %q", row, label)
				}
				formula, err := book.GetCellFormula(sheet, fmt.Sprintf("A%d", row))
				if err != nil || formula != "" {
					t.Fatalf("nickname was interpreted as formula: %q %v", formula, err)
				}
				share := 0.0
				if bill.Summary.CostUSD > 0 {
					share = item.CostUSD / bill.Summary.CostUSD
				}
				for column, value := range map[string]float64{
					"C": float64(item.Records), "D": float64(item.FailedRecords), "E": float64(item.TotalTokens),
					"G": share, "H": float64(item.UnpricedRecords),
				} {
					assertNumber(fmt.Sprintf("%s%d", column, row), value)
				}
			}
			last := len(bill.Items) + 9
			assertCNY(fmt.Sprintf("I%d", last), bill.Summary.CostUSD)
			assertAmount(fmt.Sprintf("F%d", last), bill.Summary.CostUSD)
			assertNumber(fmt.Sprintf("C%d", last), float64(bill.Summary.Records))
			assertNumber(fmt.Sprintf("H%d", last), float64(bill.Summary.UnpricedRecords))
			rows, err := book.GetRows(sheet)
			if err != nil || len(rows) != last {
				t.Fatalf("unexpected row count: %d want %d err=%v", len(rows), last, err)
			}
		})
	}
}

func TestBillingWorkbookEmpty(t *testing.T) {
	for _, english := range []bool{false, true} {
		bill := usageBillingResponse{Start: "2026-10-16T00:00:00+08:00", End: "2026-10-17T00:00:00+08:00"}
		buffer, err := billingWorkbook(bill, UsageFilters{}, english, time.Date(2026, 10, 17, 1, 2, 3, 0, time.UTC), exchangeRate{})
		if err != nil {
			t.Fatal(err)
		}
		book, err := excelize.OpenReader(buffer)
		if err != nil {
			t.Fatal(err)
		}
		defer book.Close()
		sheet := book.GetSheetList()[0]
		rows, err := book.GetRows(sheet)
		if err != nil || len(rows) != 9 {
			t.Fatalf("empty workbook rows=%d err=%v", len(rows), err)
		}
		value, _ := book.GetCellValue(sheet, "B4")
		if value != "2026-10-17 09:02:03" {
			t.Fatalf("export time not in Beijing: %s", value)
		}
		share, _ := book.GetCellValue(sheet, "G9", excelize.Options{RawCellValue: true})
		if share != "0" {
			t.Fatalf("empty bill share=%s", share)
		}
	}
}
