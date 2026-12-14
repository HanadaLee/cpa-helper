package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProxyLatencyUsesConfiguredTargetThroughProxy(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !r.URL.IsAbs() {
			t.Errorf("proxy request is not forwarded in absolute form: %s", r.URL.String())
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer proxy.Close()

	original := proxyLatencyTargetURL
	proxyLatencyTargetURL = target.URL
	defer func() { proxyLatencyTargetURL = original }()

	latency, err := testProxyLatency(context.Background(), proxy.URL)
	if err != nil || latency < 0 {
		t.Fatalf("latency test = %d ms, %v", latency, err)
	}
	if _, err := testProxyLatency(context.Background(), "not-a-proxy"); err == nil {
		t.Fatal("invalid proxy passed latency test")
	}
}
