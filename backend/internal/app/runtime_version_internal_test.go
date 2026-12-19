package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRuntimeVersionNormalizesBuildVersion(t *testing.T) {
	previous := BuildVersion
	t.Cleanup(func() { BuildVersion = previous })

	if BuildVersion = "v1.2.3"; RuntimeVersion() != "1.2.3" {
		t.Fatalf("RuntimeVersion() = %q, want 1.2.3", RuntimeVersion())
	}
	if BuildVersion = "  V2.0.0 "; RuntimeVersion() != "2.0.0" {
		t.Fatalf("RuntimeVersion() = %q, want 2.0.0", RuntimeVersion())
	}
	if BuildVersion = " "; RuntimeVersion() != "dev" {
		t.Fatalf("RuntimeVersion() = %q, want dev", RuntimeVersion())
	}
}

func TestHealthReportsRuntimeVersionWithoutCaching(t *testing.T) {
	previous := BuildVersion
	t.Cleanup(func() { BuildVersion = previous })
	BuildVersion = "v0.3.23.999"

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	(&App{}).Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	var payload map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode health payload: %v", err)
	}
	if payload["status"] != "ok" || payload["version"] != "0.3.23.999" {
		t.Fatalf("health payload = %#v", payload)
	}
}
