package app_test

import (
	backendApp "cpa-helper/backend/internal/app"
	"net/http"
	"testing"
)

func TestCaseInsensitiveLocalLoginAndUniqueness(t *testing.T) {
	t.Setenv("CPA_HELPER_DATA_DIR", t.TempDir())
	a, err := backendApp.New()
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	h := a.Routes()
	const original = "HaNadA"
	const pass = "CaseSensitivePassword!"
	admin := requestJSON(t, h, "POST", "/api/auth/setup", map[string]string{"username": original, "password": pass, "nickname": "admin"}, nil, nil)
	for _, s := range []string{"hanada", "HANADA", " HaNaDa "} {
		var u struct {
			Username string
			ID       int
		}
		requestJSON(t, h, "POST", "/api/auth/login", map[string]string{"username": s, "password": pass}, nil, &u)
		if u.Username != original || u.ID != 1 {
			t.Fatalf("login %q returned %+v", s, u)
		}
	}
	requestJSONExpectStatus(t, h, "POST", "/api/auth/login", map[string]string{"username": "hanada", "password": "casesensitivepassword!"}, nil, http.StatusUnauthorized)
	requestJSONExpectStatus(t, h, "POST", "/api/users", map[string]string{"username": "Hanada", "nickname": "duplicate", "password": pass}, admin, http.StatusConflict)
	requestJSON(t, h, "POST", "/api/users", map[string]string{"username": "Straße", "nickname": "member", "password": pass}, admin, nil)
	var u struct{ Username string }
	requestJSON(t, h, "POST", "/api/auth/login", map[string]string{"username": "STRASSE", "password": pass}, nil, &u)
	if u.Username != "Straße" {
		t.Fatalf("original name lost: %q", u.Username)
	}
}
