package app

import (
	"context"
	"testing"
)

func TestUsernameIdentityBindings(t *testing.T) { testUsernameIdentityBindings(t) }
func TestPostgresUsernameIdentityBindings(t *testing.T) {
	t.Setenv("CPA_HELPER_DATABASE_URL", isolatedPostgres(t))
	testUsernameIdentityBindings(t)
}
func testUsernameIdentityBindings(t *testing.T) {
	a := newQuotaTestApp(t)
	ctx := context.Background()
	cfg, e := a.loadConfig(ctx)
	if e != nil {
		t.Fatal(e)
	}
	cfg.OIDC.Issuer = "https://id.example.test"
	cfg.OIDC.AutoCreateUsers = true
	cfg.CAS.AutoCreateUsers = true
	u, e := a.resolveCASUser(ctx, cfg, casProfile{Username: "Straße", DisplayName: "Example"})
	if e != nil {
		t.Fatal(e)
	}
	lookup, _, _, _, e := a.userCredentialsByUsername(ctx, "STRASSE")
	if e != nil || lookup.ID != u.ID || lookup.Username != "Straße" {
		t.Fatalf("casefold lookup: %#v, %v", lookup, e)
	}
	if _, e = a.resolveCASUser(ctx, cfg, casProfile{Username: "STRASSE"}); e == nil {
		t.Fatal("an unverified case-only CAS principal was accepted")
	}
	if _, e = a.resolveOIDCUser(ctx, cfg, "sub-One", casProfile{Username: "STRASSE"}); e == nil {
		t.Fatal("unbound OIDC identity linked by spelling alone")
	}
	bound, e := a.resolveOIDCUser(ctx, cfg, "sub-One", casProfile{Username: "Straße"})
	if e != nil || bound.ID != u.ID {
		t.Fatalf("existing CAS link: %v", e)
	}
	again, e := a.resolveOIDCUser(ctx, cfg, "sub-One", casProfile{Username: "STRASSE"})
	if e != nil || again.ID != u.ID {
		t.Fatalf("bound subject changed account: %v", e)
	}
	if _, e = a.resolveOIDCUser(ctx, cfg, "SUB-ONE", casProfile{Username: "Straße"}); e == nil {
		t.Fatal("distinct OIDC subject was folded")
	}
	// An already active account must still block duplicate local registration, even in another case.
	if e = a.ensureUsernameAvailable(ctx, "strasse", nil); e == nil {
		t.Fatal("duplicate not detected")
	}
}
