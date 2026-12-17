package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

type usageTagFixture struct {
	app                    *App
	handler                http.Handler
	cookies                []*http.Cookie
	start, end             time.Time
	vipTag, partner, auths int64
}

type usageTagSummary struct {
	TotalRecords     int     `json:"total_records"`
	TotalTokens      int     `json:"total_tokens"`
	EstimatedCostUSD float64 `json:"estimated_cost_usd"`
}

type usageTagOptions struct {
	Providers []string `json:"providers"`
	UserTags  []struct {
		Name string `json:"name"`
	} `json:"user_tags"`
	ResourceTags []struct {
		Name string `json:"name"`
	} `json:"resource_tags"`
}

func newUsageTagFixture(t *testing.T) usageTagFixture {
	t.Helper()
	if os.Getenv("CPA_HELPER_TEST_POSTGRES_URL") != "" {
		t.Setenv("CPA_HELPER_DATABASE_URL", isolatedPostgres(t))
	}
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v8/management/config/api-keys" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("ETag", `"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"`)
		_, _ = w.Write([]byte(`{"codex":[{"name":"team","base-url":"https://upstream.example/v1","keys":[{"api-key":"upstream-secret-one","credential-id":"up-1","auth_index":"idx-up-1"}]},{"name":"shared-key","base-url":"https://shared.example/v1","keys":[{"api-key":"upstream-secret-one","credential-id":"up-2","auth_index":"idx-up-2"}]}]}`))
	}))
	t.Cleanup(core.Close)
	a := newQuotaTestApp(t)
	h := a.Routes()
	cookies := requestJSONForPricingTest(t, h, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)
	requestJSONForPricingTest(t, h, http.MethodPut, "/api/settings", map[string]any{
		"cliaproxy_url": core.URL, "management_key": "test-management-key",
	}, cookies, nil)
	alice := seedQuotaTestUser(t, a, "alice")
	seedQuotaTestUser(t, a, "bob")
	seedQuotaTestUser(t, a, "charlie")
	now := dbTime(time.Now())
	insertID := func(query string, args ...any) int64 {
		t.Helper()
		result, err := a.db.InsertContext(context.Background(), query, args...)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := result.LastInsertId()
		return id
	}
	vip := insertID(`INSERT INTO user_tags(name, description, created_at, updated_at) VALUES ('VIP','',?,?)`, now, now)
	if _, err := a.db.Exec(`INSERT INTO user_tag_members(tag_id, user_id) VALUES (?,?)`, vip, alice); err != nil {
		t.Fatal(err)
	}
	partner := insertID(`INSERT INTO resource_tags(name, description, created_at, updated_at) VALUES ('Partner','',?,?)`, now, now)
	if _, err := a.db.Exec(`INSERT INTO resource_tag_upstreams(tag_id, credential_id, fingerprint) VALUES (?,'up-1','fp-1')`, partner); err != nil {
		t.Fatal(err)
	}
	auths := insertID(`INSERT INTO resource_tags(name, description, created_at, updated_at) VALUES ('Accounts','',?,?)`, now, now)
	if _, err := a.db.Exec(`INSERT INTO resource_tag_auth_files(tag_id, auth_file) VALUES (?,'fixture.json')`, auths); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec(`INSERT INTO codex_keeper_auth_states(auth_name,email,auth_index,created_at,updated_at) VALUES ('fixture.json','alice@example.test','hash-alice',?,?)`, now, now); err != nil {
		t.Fatal(err)
	}
	start := time.Now().In(appTimeLocation).AddDate(0, 0, -2).Truncate(time.Hour)
	end := start.Add(3 * time.Hour)
	insertUsage := func(username, source, authIndex string, minute int, cost float64, provider, model string, failed bool) {
		t.Helper()
		key := usageSourceKey(&source)
		if _, err := a.db.Exec(`INSERT INTO usage_records(created_at,timestamp,usage_username,api_key_description,provider,model,endpoint,source,source_key,auth, auth_index,failed,total_tokens,cost_usd,dedupe_key,raw_json)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,10,?,?, '{}')`, dbTime(start), dbTime(start.Add(time.Duration(minute)*time.Minute)), username, "Key", provider, model, "/v1/responses", source, key, "api_key", authIndex, failed, cost, fmt.Sprintf("%s-%d", username, minute)); err != nil {
			t.Fatal(err)
		}
	}
	insertUsage("alice", "upstream-secret-one", "", 10, 1, "openai", "m1", false)
	insertUsage("alice", "other-key", "hash-alice", 20, 2, "relay", "m2", true)
	insertUsage("bob", "upstream-secret-one", "", 30, 4, "relay", "m1", false)
	insertUsage("charlie", "third-key", "", 40, 8, "openai", "m2", false)
	insertUsage("alice", "upstream-secret-one", "", 190, 100, "openai", "m1", false)
	return usageTagFixture{app: a, handler: h, cookies: cookies, start: start, end: end, vipTag: vip, partner: partner, auths: auths}
}

func (f usageTagFixture) path(endpoint string, filters ...string) string {
	query := "scope=admin&start=" + url.QueryEscape(usageAPITime(f.start)) + "&end=" + url.QueryEscape(usageAPITime(f.end))
	for _, filter := range filters {
		query += "&" + filter
	}
	return "/api/usage/" + endpoint + "?" + query
}

func (f usageTagFixture) summary(t *testing.T, filters ...string) usageTagSummary {
	t.Helper()
	var result usageTagSummary
	requestJSONForPricingTest(t, f.handler, http.MethodGet, f.path("summary", filters...), nil, f.cookies, &result)
	return result
}

func TestUsageAnalyticsBillingAndRecordsFilterByTags(t *testing.T) {
	f := newUsageTagFixture(t)
	userTag := fmt.Sprintf("user_tag_id=%d", f.vipTag)
	resourceTag := fmt.Sprintf("resource_tag_id=%d", f.partner)
	authTag := fmt.Sprintf("resource_tag_id=%d", f.auths)

	for _, tc := range []struct {
		name, filters string
		records       int
		cost          float64
		active, items int
	}{
		{"all-provider-ignored", "provider=claude", 4, 15, 3, 4},
		{"user-tag", userTag, 2, 3, 1, 1},
		{"upstream-tag", resourceTag, 2, 5, 2, 4},
		{"auth-tag", authTag, 1, 2, 1, 4},
		{"both-intersect", userTag + "&" + authTag, 1, 2, 1, 1},
		{"tag-and-model", userTag + "&model=m1", 1, 1, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			summary := f.summary(t, tc.filters)
			if summary.TotalRecords != tc.records || summary.TotalTokens != tc.records*10 {
				t.Fatalf("summary = %+v, want %d records", summary, tc.records)
			}
			var records struct {
				Total int              `json:"total"`
				Items []map[string]any `json:"items"`
			}
			requestJSONForPricingTest(t, f.handler, http.MethodGet, f.path("records", tc.filters), nil, f.cookies, &records)
			if records.Total != tc.records || len(records.Items) != tc.records {
				t.Fatalf("records total=%d items=%d, want %d", records.Total, len(records.Items), tc.records)
			}
			var bill usageBillingResponse
			requestJSONForPricingTest(t, f.handler, http.MethodGet, f.path("billing", tc.filters), nil, f.cookies, &bill)
			if bill.Summary.Records != tc.records || bill.Summary.CostUSD != tc.cost {
				t.Fatalf("bill summary=%+v, want %d/$%v", bill.Summary, tc.records, tc.cost)
			}
			if bill.ActiveUsers != tc.active || len(bill.Items) != tc.items {
				t.Fatalf("bill active/items=%d/%d, want %d/%d", bill.ActiveUsers, len(bill.Items), tc.active, tc.items)
			}
		})
	}
}

func TestUsageTagsAfterRollupAndOptionContract(t *testing.T) {
	f := newUsageTagFixture(t)
	userTag := fmt.Sprintf("user_tag_id=%d", f.vipTag)
	partner := fmt.Sprintf("resource_tag_id=%d", f.partner)
	authTag := fmt.Sprintf("resource_tag_id=%d", f.auths)
	before := f.summary(t, userTag, partner)
	if _, err := f.app.rollupUsageBatch(context.Background(), usageRollupBatchSize); err != nil {
		t.Fatal(err)
	}
	after := f.summary(t, userTag, partner)
	if after.TotalRecords != before.TotalRecords || after.TotalTokens != before.TotalTokens || after.EstimatedCostUSD != before.EstimatedCostUSD {
		t.Fatalf("rollups changed tag totals: before=%+v after=%+v", before, after)
	}
	// A pure upstream tag can use rollups; an auth-file tag must read the
	// retained details because a hashed auth index is not a rollup dimension.
	if got := f.summary(t, partner); got.TotalRecords != 2 {
		t.Fatalf("upstream tag after rollups = %+v", got)
	}
	if got := f.summary(t, authTag); got.TotalRecords != 1 {
		t.Fatalf("auth-file tag after rollups = %+v", got)
	}
	var overview struct {
		Summary usageTagSummary `json:"summary"`
	}
	combined := fmt.Sprintf("user_tag_id=%d&resource_tag_id=%d", f.vipTag, f.partner)
	requestJSONForPricingTest(t, f.handler, http.MethodGet, f.path("overview", combined), nil, f.cookies, &overview)
	if overview.Summary.TotalRecords != 1 || overview.Summary.EstimatedCostUSD != 1 {
		t.Fatalf("overview tag filter = %+v", overview.Summary)
	}
	var observability usageObservabilityResponse
	requestJSONForPricingTest(t, f.handler, http.MethodGet, f.path("observability", combined), nil, f.cookies, &observability)
	if observability.Cache.Requests != 1 {
		t.Fatalf("observability tag filter requests=%d, want 1", observability.Cache.Requests)
	}
	var options usageTagOptions
	requestJSONForPricingTest(t, f.handler, http.MethodGet, f.path("options"), nil, f.cookies, &options)
	if options.Providers != nil || len(options.UserTags) != 1 || options.UserTags[0].Name != "VIP" || len(options.ResourceTags) != 2 {
		t.Fatalf("tag options = %+v", options)
	}
	invalid := url.QueryEscape("9999")
	for _, query := range []string{"/api/usage/summary?scope=admin&user_tag_id=" + invalid, "/api/usage/records?scope=admin&resource_tag_id=" + invalid} {
		request := httptest.NewRequest(http.MethodGet, query, nil)
		for _, cookie := range f.cookies {
			request.AddCookie(cookie)
		}
		recorder := httptest.NewRecorder()
		f.handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid tag %s status=%d body=%s", query, recorder.Code, recorder.Body.String())
		}
	}
	var ignored map[string]any
	// Provider is intentionally not a usage filter option or query field.
	requestJSONForPricingTest(t, f.handler, http.MethodGet, f.path("summary", "provider=missing"), nil, f.cookies, &ignored)
	if ignored["total_records"].(float64) != 4 {
		t.Fatalf("provider query still filtered: %v", ignored)
	}
}

func TestUsageAccountScopeIgnoresAdminTagFilters(t *testing.T) {
	f := newUsageTagFixture(t)
	requestJSONForPricingTest(t, f.handler, http.MethodPost, "/api/users", map[string]any{
		"username": "viewer", "password": "viewer-password", "nickname": "Viewer", "is_admin": false,
	}, f.cookies, nil)
	viewerCookies := requestJSONForPricingTest(t, f.handler, http.MethodPost, "/api/auth/login", map[string]any{
		"username": "viewer", "password": "viewer-password",
	}, nil, nil)
	query := "?scope=account&user_tag_id=9999&resource_tag_id=9999&start=" + url.QueryEscape(usageAPITime(f.start)) + "&end=" + url.QueryEscape(usageAPITime(f.end))
	var summary usageTagSummary
	requestJSONForPricingTest(t, f.handler, http.MethodGet, "/api/usage/summary"+query, nil, viewerCookies, &summary)
	if summary.TotalRecords != 0 {
		t.Fatalf("account summary = %+v, want zero records", summary)
	}
	var records struct {
		Total int              `json:"total"`
		Items []map[string]any `json:"items"`
	}
	requestJSONForPricingTest(t, f.handler, http.MethodGet, "/api/usage/records"+query, nil, viewerCookies, &records)
	if records.Total != 0 || len(records.Items) != 0 {
		t.Fatalf("account records = %+v, want zero records", records)
	}
	var options usageTagOptions
	requestJSONForPricingTest(t, f.handler, http.MethodGet, "/api/usage/options"+query, nil, viewerCookies, &options)
	if len(options.UserTags) != 0 || len(options.ResourceTags) != 0 || options.Providers != nil {
		t.Fatalf("account options exposed admin filters: %+v", options)
	}
}

func TestUsageResourceTagUsesAuthIndexBeforeSharedKeyFallback(t *testing.T) {
	f := newUsageTagFixture(t)
	insert := func(username, auth, authIndex, dedupe string, minute int, cost float64, provider string) {
		t.Helper()
		source := "upstream-secret-one"
		key := usageSourceKey(&source)
		if _, err := f.app.db.Exec(`INSERT INTO usage_records(created_at,timestamp,usage_username,api_key_description,provider,model,endpoint,source,source_key,auth,auth_index,failed,total_tokens,cost_usd,dedupe_key,raw_json)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,10,?,?, '{}')`, dbTime(f.start), dbTime(f.start.Add(time.Duration(minute)*time.Minute)), username, "Key", provider, "m1", "/v1/responses", source, key, auth, authIndex, false, cost, dedupe); err != nil {
			t.Fatal(err)
		}
	}
	insert("alice", "apikey", "idx-up-1", "shared-key-indexed", 5, 1, "codex")
	insert("bob", "apikey", "idx-up-2", "shared-key-other-index", 6, 2, "codex-other")
	insert("charlie", "", "", "shared-key-legacy", 7, 4, "codex")
	insert("bob", "oauth", "", "shared-key-oauth-collision", 8, 8, "codex")

	resourceTag := fmt.Sprintf("resource_tag_id=%d", f.partner)
	summary := f.summary(t, resourceTag)
	if summary.TotalRecords != 4 || summary.TotalTokens != 40 || summary.EstimatedCostUSD != 10 {
		t.Fatalf("shared-key resource tag summary = %+v, want 4 records / 40 tokens / $10", summary)
	}
	if _, err := f.app.rollupUsageBatch(context.Background(), usageRollupBatchSize); err != nil {
		t.Fatal(err)
	}
	rolled := f.summary(t, resourceTag)
	if rolled != summary {
		t.Fatalf("shared-key resource tag changed after rollup: before=%+v after=%+v", summary, rolled)
	}
	var records struct {
		Total int `json:"total"`
	}
	requestJSONForPricingTest(t, f.handler, http.MethodGet, f.path("records", resourceTag), nil, f.cookies, &records)
	if records.Total != 4 {
		t.Fatalf("shared-key resource tag records = %d, want 4", records.Total)
	}
}

func TestUsageBillingExportIncludesTagFilters(t *testing.T) {
	f := newUsageTagFixture(t)
	query := f.path("billing/export",
		fmt.Sprintf("user_tag_id=%d", f.vipTag),
		fmt.Sprintf("resource_tag_id=%d", f.partner),
		"lang=en",
	)
	request := httptest.NewRequest(http.MethodGet, query, nil)
	for _, cookie := range f.cookies {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("billing export status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	book, err := excelize.OpenReader(recorder.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	filters, err := book.GetCellValue(book.GetSheetList()[0], "B3", excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(filters, "User tag: VIP") || !strings.Contains(filters, "Resource tag: Partner") {
		t.Fatalf("billing export filters = %q, want tag filters", filters)
	}
}
