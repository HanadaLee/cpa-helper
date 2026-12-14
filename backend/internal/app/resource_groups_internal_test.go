package app

import (
	"reflect"
	"testing"
)

func TestCPAConfigCallerScopeMatchesCoreIdentity(t *testing.T) {
	// sha256("cli-proxy-api:caller-scope:v1\0smoke-key")
	got := cpaCallerScope("  smoke-key  ")
	want := "f76e0d044339d30bd2b52d4fa649abfdf66c43ca27ca3ce3edab71e4fb6bb252"
	if got != want {
		t.Fatalf("caller scope = %s, want %s", got, want)
	}
}

func TestReconcileResourceGroupRulesPreservesManualAndDenyAll(t *testing.T) {
	manual := "1111111111111111111111111111111111111111111111111111111111111111"
	generated := "2222222222222222222222222222222222222222222222222222222222222222"
	external := "3333333333333333333333333333333333333333333333333333333333333333"

	current := map[string][]string{
		"team.json": {manual},
	}
	desired := map[string][]string{"team.json": {generated}}
	managed := map[string]bool{"team.json": true}

	next, state, changed := reconcileResourceGroupRules(current, desired, managed, nil)
	if !changed || !reflect.DeepEqual(next["team.json"], []string{manual, generated}) {
		t.Fatalf("initial merge = %#v changed=%v", next, changed)
	}
	if !reflect.DeepEqual(state["team.json"].ManualRefs, []string{manual}) || !reflect.DeepEqual(state["team.json"].GeneratedRefs, []string{generated}) {
		t.Fatalf("initial state = %#v", state)
	}

	// A concurrent administrator adds a manual entry. The next reconciliation
	// keeps that entry while regenerating group membership.
	current["team.json"] = []string{manual, generated, external}
	next, state, changed = reconcileResourceGroupRules(current, map[string][]string{"team.json": {}}, managed, state)
	if !changed || !reflect.DeepEqual(next["team.json"], []string{manual, external}) {
		t.Fatalf("deny-all/manual merge = %#v changed=%v", next, changed)
	}

	// Removing the group leaves only the administrator's manual entries.
	next, state, changed = reconcileResourceGroupRules(next, nil, map[string]bool{}, state)
	if changed || !reflect.DeepEqual(next["team.json"], []string{manual, external}) || len(state) != 0 {
		t.Fatalf("unmanaged restore = %#v state=%#v changed=%v", next, state, changed)
	}
}

func TestReconcileResourceGroupRulesEmptyGroupDeniesAll(t *testing.T) {
	next, state, changed := reconcileResourceGroupRules(nil, map[string][]string{"config.json": {}}, map[string]bool{"config.json": true}, nil)
	refs, exists := next["config.json"]
	if !changed || !exists || refs == nil || len(refs) != 0 {
		t.Fatalf("empty group rule = %#v exists=%v changed=%v", refs, exists, changed)
	}
	if len(state["config.json"].GeneratedRefs) != 0 {
		t.Fatalf("empty group generated state = %#v", state)
	}
}
