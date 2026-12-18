package app

import (
	"sort"
	"testing"
)

func TestPermissionCatalogCoversEveryPlatformCapability(t *testing.T) {
	expected := []string{
		"access.policies.manage",
		"access.quotas.manage",
		"access.resource_tags.manage",
		"access.user_tags.manage",
		"access.users.manage",
		"access.users.view",
		"cpa.config.manage",
		"cpa.flow_control.manage",
		"credentials.inspection.manage",
		"credentials.manage",
		"credentials.view",
		"insights.billing.read",
		"insights.billing.reprice",
		"insights.records.read",
		"insights.usage.read",
		"models.manage",
		"models.repricing.manage",
		"models.sync.manage",
		"models.view",
		"proxies.manage",
		"proxies.use",
		"proxies.view",
		"settings.manage",
		"tutorials.manage",
		"upstreams.manage",
		"upstreams.view",
	}
	allowedGroups := map[string]bool{
		"insights": true, "credentials": true, "access": true, "resources": true, "system": true,
	}
	definitions := accessPermissionDefinitions()
	seenKeys := map[string]bool{}
	seenLabels := map[string]bool{}
	actual := make([]string, 0, len(definitions))
	for _, definition := range definitions {
		if definition.Key == "" || definition.Label == "" || definition.LabelEN == "" ||
			definition.Description == "" || definition.DescriptionEN == "" {
			t.Fatalf("incomplete permission definition: %+v", definition)
		}
		if !allowedGroups[definition.Group] {
			t.Fatalf("permission %q has unknown group %q", definition.Key, definition.Group)
		}
		if seenKeys[definition.Key] {
			t.Fatalf("duplicate permission key %q", definition.Key)
		}
		if seenLabels[definition.Label] {
			t.Fatalf("duplicate permission label %q", definition.Label)
		}
		seenKeys[definition.Key] = true
		seenLabels[definition.Label] = true
		actual = append(actual, definition.Key)
	}
	sort.Strings(expected)
	sort.Strings(actual)
	if len(actual) != len(expected) {
		t.Fatalf("permission catalog has %d entries, want %d: %v", len(actual), len(expected), actual)
	}
	for index := range expected {
		if actual[index] != expected[index] {
			t.Fatalf("permission catalog = %v, want %v", actual, expected)
		}
	}
}

func TestPermissionImplicationsStayWithinCapabilityScopes(t *testing.T) {
	viewsFor := map[string][]string{
		permissionCredentialsManage:          {permissionCredentialsView},
		permissionCredentialInspectionManage: {permissionCredentialsView},
		permissionUsersManage:                {permissionUsersView},
		permissionQuotasManage:               {permissionUsersView},
		permissionUserTagsManage:             {permissionUsersView},
		permissionModelsManage:               {permissionModelsView},
		permissionModelsSyncManage:           {permissionModelsView},
		permissionModelsRepricingManage:      {permissionModelsView},
		permissionUpstreamsManage:            {permissionUpstreamsView},
		permissionProxiesManage:              {permissionProxiesView},
		permissionInsightsBillingReprice:     {permissionInsightsBillingRead},
	}
	for _, granted := range accessPermissionDefinitions() {
		expected := map[string]bool{granted.Key: true}
		for _, implied := range viewsFor[granted.Key] {
			expected[implied] = true
		}
		for _, requested := range accessPermissionDefinitions() {
			got := permissionImplies(granted.Key, requested.Key)
			if got != expected[requested.Key] {
				t.Fatalf("permissionImplies(%q, %q) = %v, want %v", granted.Key, requested.Key, got, expected[requested.Key])
			}
		}
	}
}

func TestCredentialOperatorPermissionSet(t *testing.T) {
	got := append([]string(nil), credentialOperatorPermissionKeys()...)
	want := []string{
		permissionCredentialsView,
		permissionCredentialsManage,
		permissionCredentialInspectionManage,
		permissionProxiesUse,
		permissionInsightsUsageRead,
		permissionInsightsBillingRead,
		permissionInsightsRecordsRead,
	}
	sort.Strings(got)
	sort.Strings(want)
	if len(got) != len(want) {
		t.Fatalf("credential operator permissions = %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("credential operator permissions = %v, want %v", got, want)
		}
	}
}

func TestKeeperEndpointPermissionMapping(t *testing.T) {
	cases := []struct {
		name     string
		parts    []string
		method   string
		expected string
	}{
		{"status", []string{"status"}, "GET", permissionCredentialsView},
		{"accounts", []string{"accounts"}, "GET", permissionCredentialsView},
		{"settings read", []string{"settings"}, "GET", permissionCredentialsView},
		{"settings write", []string{"settings"}, "PUT", permissionCredentialInspectionManage},
		{"schedule preview", []string{"schedule", "preview"}, "POST", permissionCredentialInspectionManage},
		{"run once", []string{"run-once"}, "POST", permissionCredentialInspectionManage},
		{"start", []string{"start"}, "POST", permissionCredentialInspectionManage},
		{"stop", []string{"stop"}, "POST", permissionCredentialInspectionManage},
		{"clear logs", []string{"logs", "clear"}, "POST", permissionCredentialInspectionManage},
		{"auth file upload", []string{"auth-files"}, "POST", permissionCredentialsManage},
		{"auth file detail", []string{"auth-files", "example.json"}, "GET", permissionCredentialsView},
		{"auth file models", []string{"auth-files", "example.json", "models"}, "GET", permissionCredentialsView},
		{"auth file edit", []string{"auth-files", "example.json"}, "PATCH", permissionCredentialsManage},
		{"account disable", []string{"accounts", "example", "disable"}, "POST", permissionCredentialsManage},
		{"reset credit consume", []string{"accounts", "example", "reset-credits", "consume"}, "POST", permissionCredentialsManage},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := keeperEndpointPermission(testCase.parts, testCase.method)
			if got != testCase.expected {
				t.Fatalf("keeperEndpointPermission(%v, %s) = %q, want %q", testCase.parts, testCase.method, got, testCase.expected)
			}
		})
	}
}
