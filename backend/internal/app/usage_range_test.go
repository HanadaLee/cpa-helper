package app_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	backendApp "cpa-helper/backend/internal/app"
)

func TestUsageEndpointsRejectFutureStartAndReversedRanges(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("CPA_HELPER_DATA_DIR", dataDir)
	app, err := backendApp.New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	defer app.Close()
	handler := app.Routes()
	cookies := requestJSON(t, handler, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)

	now := time.Now()
	futureStart := now.Add(time.Hour).UTC().Format(time.RFC3339)
	futureEnd := now.Add(2 * time.Hour).UTC().Format(time.RFC3339)
	reversedStart := now.Add(-time.Hour).UTC().Format(time.RFC3339)
	reversedEnd := now.Add(-2 * time.Hour).UTC().Format(time.RFC3339)
	bases := []string{
		"/api/usage/summary?scope=admin",
		"/api/usage/trends?scope=admin",
		"/api/usage/rankings?scope=admin&group_by=user",
		"/api/usage/distributions?scope=admin",
		"/api/usage/observability?scope=admin",
		"/api/usage/overview?scope=admin&include_options=false",
		"/api/usage/records?scope=admin",
		"/api/usage/options?scope=admin",
		"/api/usage/billing?scope=admin",
		"/api/usage/billing/export?scope=admin",
		"/api/usage/billing/reprice?scope=admin",
	}
	withRange := func(base, start, end string) string {
		separator := "?"
		if strings.Contains(base, "?") {
			separator = "&"
		}
		return base + separator + "start=" + url.QueryEscape(start) + "&end=" + url.QueryEscape(end)
	}
	for _, base := range bases {
		t.Run(strings.TrimPrefix(strings.Split(base, "?")[0], "/api/usage/"), func(t *testing.T) {
			requestJSONExpectStatus(t, handler, http.MethodGet, withRange(base, futureStart, futureEnd), nil, cookies, http.StatusUnprocessableEntity)
			requestJSONExpectStatus(t, handler, http.MethodGet, withRange(base, reversedStart, reversedEnd), nil, cookies, http.StatusUnprocessableEntity)
		})
	}
}

func TestUsageSummaryClampsFutureEndToCurrentTime(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("CPA_HELPER_DATA_DIR", dataDir)
	app, err := backendApp.New()
	if err != nil {
		t.Fatalf("New() failed: %v", err)
	}
	defer app.Close()
	handler := app.Routes()
	cookies := requestJSON(t, handler, http.MethodPost, "/api/auth/setup", map[string]any{
		"username": "admin", "password": "test-password", "nickname": "Admin",
	}, nil, nil)

	now := time.Now()
	start := now.Add(-2 * time.Hour).Truncate(time.Second).UTC().Format(time.RFC3339)
	futureEnd := now.Add(24 * time.Hour).UTC().Format(time.RFC3339)
	path := "/api/usage/summary?scope=admin&start=" + url.QueryEscape(start) + "&end=" + url.QueryEscape(futureEnd)
	var summary usageSummaryResponse
	requestJSON(t, handler, http.MethodGet, path, nil, cookies, &summary)
	gotEnd, err := time.Parse(time.RFC3339, summary.End)
	if err != nil {
		t.Fatalf("parse summary end %q: %v", summary.End, err)
	}
	if gotEnd.After(time.Now()) || gotEnd.Before(now.Add(-time.Second)) {
		t.Fatalf("summary end = %v, want clamped to current time", gotEnd)
	}
}
