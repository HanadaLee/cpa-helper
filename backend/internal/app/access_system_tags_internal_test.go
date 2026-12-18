package app

import (
	"context"
	"reflect"
	"sync"
	"testing"
	"time"
)

func deleteSystemAccessTags(t *testing.T, a *App) {
	t.Helper()
	for _, statement := range []string{
		`DELETE FROM user_tags WHERE id < 0`,
		`DELETE FROM resource_tags WHERE id < 0`,
	} {
		if _, err := a.db.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAccessSystemTagBootstrapUpgradeFallbackIsIdempotent(t *testing.T) {
	a := newQuotaTestApp(t)
	ctx := context.Background()
	deleteSystemAccessTags(t, a)
	seedQuotaTestUser(t, a, "legacy-user")

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- a.ensureAccessControlBootstrap(ctx)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	var systemUserTags, systemResourceTags, policies, userLinks, resourceLinks, permissionRows int
	if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_tags WHERE id IN (?, ?, ?, ?)`, accessSystemUserAllTagID, accessSystemUserUngroupedTagID, accessSystemUserAdministratorTagID, accessSystemUserCredentialOperatorTagID).Scan(&systemUserTags); err != nil {
		t.Fatal(err)
	}
	if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM resource_tags WHERE id IN (?, ?)`, accessSystemResourceAllTagID, accessSystemResourceUngroupedTagID).Scan(&systemResourceTags); err != nil {
		t.Fatal(err)
	}
	if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM authorization_policies WHERE lower(name) = lower(?) AND effect = 'allow' AND enabled = 1`, accessFallbackPolicyName).Scan(&policies); err != nil {
		t.Fatal(err)
	}
	if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM authorization_policy_user_tags WHERE user_tag_id = ?`, accessSystemUserAllTagID).Scan(&userLinks); err != nil {
		t.Fatal(err)
	}
	if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM authorization_policy_resource_tags WHERE resource_tag_id = ?`, accessSystemResourceAllTagID).Scan(&resourceLinks); err != nil {
		t.Fatal(err)
	}
	if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_tag_permissions WHERE tag_id IN (?, ?)`, accessSystemUserAdministratorTagID, accessSystemUserCredentialOperatorTagID).Scan(&permissionRows); err != nil {
		t.Fatal(err)
	}
	expectedPermissionRows := 1 + len(credentialOperatorPermissionKeys())
	if systemUserTags != 4 || systemResourceTags != 2 || policies != 1 || userLinks != 1 || resourceLinks != 1 || permissionRows != expectedPermissionRows {
		t.Fatalf("bootstrap rows: userTags=%d resourceTags=%d policies=%d userLinks=%d resourceLinks=%d permissionRows=%d", systemUserTags, systemResourceTags, policies, userLinks, resourceLinks, permissionRows)
	}

	state, err := a.loadAccessState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.UserTags) != 4 || state.UserTags[0].SystemKey != accessSystemAllUsersKey || state.UserTags[1].SystemKey != accessSystemUngroupedUsersKey || state.UserTags[2].SystemKey != accessSystemAdministratorKey || state.UserTags[3].SystemKey != accessSystemCredentialOperatorKey {
		t.Fatalf("user tag order = %+v", state.UserTags)
	}
	if len(state.ResourceTags) != 2 || state.ResourceTags[0].SystemKey != accessSystemAllCredentialsKey || state.ResourceTags[1].SystemKey != accessSystemUngroupedCredentialsKey {
		t.Fatalf("resource tag order = %+v", state.ResourceTags)
	}
}

func TestAccessSystemTagBootstrapKeepsFreshDenyDefaultAndPreservesExistingInstances(t *testing.T) {
	t.Run("fresh-empty-database", func(t *testing.T) {
		a := newQuotaTestApp(t)
		ctx := context.Background()
		seedQuotaTestUser(t, a, "created-after-install")
		if err := a.ensureAccessControlBootstrap(ctx); err != nil {
			t.Fatal(err)
		}
		var policies int
		if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM authorization_policies`).Scan(&policies); err != nil {
			t.Fatal(err)
		}
		if policies != 0 {
			t.Fatalf("fresh database received %d fallback policies", policies)
		}
	})

	t.Run("existing-instance-with-explicit-policy", func(t *testing.T) {
		a := newQuotaTestApp(t)
		ctx := context.Background()
		deleteSystemAccessTags(t, a)
		seedQuotaTestUser(t, a, "configured-user")
		now := dbTime(time.Now())
		if _, err := a.db.ExecContext(ctx, `INSERT INTO user_tags(name, description, created_at, updated_at) VALUES ('Existing users', '', ?, ?)`, now, now); err != nil {
			t.Fatal(err)
		}
		if _, err := a.db.ExecContext(ctx, `INSERT INTO resource_tags(name, description, created_at, updated_at) VALUES ('Existing resources', '', ?, ?)`, now, now); err != nil {
			t.Fatal(err)
		}
		if _, err := a.db.ExecContext(ctx, `INSERT INTO authorization_policies(name, description, effect, enabled, created_at, updated_at) VALUES ('Existing policy', '', 'deny', 1, ?, ?)`, now, now); err != nil {
			t.Fatal(err)
		}
		if err := a.ensureAccessControlBootstrap(ctx); err != nil {
			t.Fatal(err)
		}
		var policies, fallback int
		if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM authorization_policies`).Scan(&policies); err != nil {
			t.Fatal(err)
		}
		if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM authorization_policies WHERE lower(name) = lower(?) AND effect = 'allow' AND enabled = 1`, accessFallbackPolicyName).Scan(&fallback); err != nil {
			t.Fatal(err)
		}
		if policies != 2 || fallback != 1 {
			t.Fatalf("existing policies were not preserved alongside the one-time fallback: policies=%d fallback=%d", policies, fallback)
		}
	})
}

func TestAccessSystemTagEvaluationSemantics(t *testing.T) {
	refs := map[int][]string{
		1: {"1111111111111111111111111111111111111111111111111111111111111111"},
		2: {"2222222222222222222222222222222222222222222222222222222222222222"},
		3: {"3333333333333333333333333333333333333333333333333333333333333333"},
	}
	state := accessState{
		AllUserIDs: []int{1, 2, 3},
		UserTags: []accessUserTag{
			{ID: 7, UserIDs: []int{1, 3}},
			{ID: accessSystemUserAllTagID, IsSystem: true, SystemKey: accessSystemAllUsersKey},
			{ID: accessSystemUserUngroupedTagID, IsSystem: true, SystemKey: accessSystemUngroupedUsersKey},
		},
		Policies: []accessPolicy{
			{Enabled: true, Effect: "allow", UserTagIDs: []int{7}, ResourceTagIDs: []int{10}},
			{Enabled: true, Effect: "allow", UserTagIDs: []int{int(accessSystemUserUngroupedTagID)}, ResourceTagIDs: []int{10}},
			{Enabled: true, Effect: "deny", UserTagIDs: []int{int(accessSystemUserAllTagID)}, ResourceTagIDs: []int{int(accessSystemResourceUngroupedTagID)}},
		},
		RefsByUser: refs,
	}
	groupedResource := accessEffectiveResourceTagIDs(state, []int{10})
	if !reflect.DeepEqual(groupedResource, []int{-1, 10}) {
		t.Fatalf("grouped resource tags = %v", groupedResource)
	}
	ungroupedResource := accessEffectiveResourceTagIDs(state, nil)
	if !reflect.DeepEqual(ungroupedResource, []int{-2, -1}) {
		t.Fatalf("ungrouped resource tags = %v", ungroupedResource)
	}
	allRefs := append(append(append([]string{}, refs[1]...), refs[2]...), refs[3]...)
	if got := accessAllowedRefs(state, groupedResource); !reflect.DeepEqual(got, allRefs) {
		t.Fatalf("grouped allow refs = %v", got)
	}
	if got := accessAllowedRefs(state, ungroupedResource); len(got) != 0 {
		t.Fatalf("ungrouped deny did not win: %v", got)
	}
	state.Policies = []accessPolicy{{Enabled: true, Effect: "allow", UserTagIDs: []int{int(accessSystemUserUngroupedTagID)}, ResourceTagIDs: []int{int(accessSystemResourceAllTagID)}}}
	if got := accessAllowedRefs(state, groupedResource); !reflect.DeepEqual(got, refs[2]) {
		t.Fatalf("ungrouped users refs = %v", got)
	}
	state.Policies = []accessPolicy{{Enabled: true, Effect: "allow", UserTagIDs: []int{int(accessSystemUserAllTagID)}, ResourceTagIDs: []int{int(accessSystemResourceAllTagID)}}}
	all := accessAllowedRefs(state, groupedResource)
	if len(all) != 3 {
		t.Fatalf("all users/credentials refs = %v", all)
	}

	permissionTags := accessState{
		AllUserIDs: []int{1, 2, 3},
		UserTags: []accessUserTag{
			{ID: accessSystemUserAllTagID, IsSystem: true, SystemKey: accessSystemAllUsersKey},
			{ID: accessSystemUserUngroupedTagID, IsSystem: true, SystemKey: accessSystemUngroupedUsersKey},
			{ID: accessSystemUserAdministratorTagID, IsSystem: true, SystemKey: accessSystemAdministratorKey, UserIDs: []int{2}},
			{ID: accessSystemUserCredentialOperatorTagID, IsSystem: true, SystemKey: accessSystemCredentialOperatorKey, UserIDs: []int{3}},
		},
		RefsByUser: refs,
	}
	populateAccessSystemUserMemberships(&permissionTags)
	permissionTags.Policies = []accessPolicy{{Enabled: true, Effect: "allow", UserTagIDs: []int{int(accessSystemUserAdministratorTagID)}, ResourceTagIDs: []int{int(accessSystemResourceAllTagID)}}}
	if got := accessAllowedRefs(permissionTags, groupedResource); !reflect.DeepEqual(got, refs[2]) {
		t.Fatalf("administrator tag refs = %v", got)
	}
	permissionTags.Policies = []accessPolicy{{Enabled: true, Effect: "allow", UserTagIDs: []int{int(accessSystemUserCredentialOperatorTagID)}, ResourceTagIDs: []int{int(accessSystemResourceAllTagID)}}}
	if got := accessAllowedRefs(permissionTags, groupedResource); !reflect.DeepEqual(got, refs[3]) {
		t.Fatalf("credential operator tag refs = %v", got)
	}
	permissionTags.Policies = []accessPolicy{{Enabled: true, Effect: "allow", UserTagIDs: []int{int(accessSystemUserUngroupedTagID)}, ResourceTagIDs: []int{int(accessSystemResourceAllTagID)}}}
	if got := accessAllowedRefs(permissionTags, groupedResource); !reflect.DeepEqual(got, refs[1]) {
		t.Fatalf("ungrouped users with permission tags refs = %v", got)
	}
}
