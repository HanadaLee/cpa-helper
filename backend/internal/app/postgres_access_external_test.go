package app_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	"cpa-helper/backend/internal/platform/database"
)

func isolatedAccessPostgres(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("CPA_HELPER_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("set CPA_HELPER_TEST_POSTGRES_URL (test role needs CREATEDB)")
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := database.OpenPostgres(dsn, 4)
	if err != nil {
		t.Fatal(err)
	}
	suffix := make([]byte, 12)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	name := "cpa_access_test_" + hex.EncodeToString(suffix)
	if _, err := admin.ExecContext(context.Background(), "CREATE DATABASE "+name+" TEMPLATE template0 ENCODING 'UTF8' LC_COLLATE 'C' LC_CTYPE 'C'"); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		defer admin.Close()
		if _, err := admin.ExecContext(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("cleanup %s: %v", name, err)
		}
	})
	parsed.Path = "/" + name
	return parsed.String()
}

func TestPostgresAccessControlParity(t *testing.T) {
	cases := []struct {
		name string
		run  func(*testing.T)
	}{
		{"allow-deny-intersection", TestAccessTagsAllowDenyAndIntersectionRules},
		{"delete-referenced-tags", TestAccessDeleteReferencedTags},
		{"upload-oauth", TestAccessUploadAndOAuthUseResourceTags},
		{"manual-deny-disable", TestAccessDenyOverridesManualAndDisableRevokes},
		{"legacy-reject", TestAccessRejectsLegacyGroupPayloadsAndEmptyPolicies},
		{"upstream-delete", TestDeletingTaggedUpstreamReleasesMembershipAndAllowlist},
		{"credential-delete", TestDeletingTaggedCredentialReleasesMembershipAndAllowlist},
		{"upstream-failure", TestFailedTaggedUpstreamDeleteRestoresMembershipAndAllowlist},
		{"deny-only", TestAccessAdminOnlyValidationAndDenyOnlyRevocation},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("CPA_HELPER_DATABASE_URL", isolatedAccessPostgres(t))
			test.run(t)
		})
	}
}
