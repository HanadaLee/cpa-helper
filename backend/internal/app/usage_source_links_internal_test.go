package app

import (
	"context"
	"testing"
	"time"
)

func TestUpstreamUsageSourceKeyOnlyForUniqueAPIKey(t *testing.T) {
	snapshot := upstreamSectionsSnapshot{Sections: map[string][]any{
		"codex-api-key": {
			map[string]any{"api-key": "unique-upstream-key", "base-url": "https://one.example.test"},
			map[string]any{"keys": []any{
				map[string]any{"api-key": "shared-key-a"},
				map[string]any{"api-key": "shared-key-b"},
			}},
			map[string]any{"base-url": "https://no-key.example.test"},
		},
		"openai-compatibility": {
			map[string]any{"name": "compat", "api-key-entries": []any{
				map[string]any{"api-key": "compat-key"},
			}},
			map[string]any{"name": "compat-many", "api-key-entries": []any{
				map[string]any{"api-key": "compat-a"},
				map[string]any{"api-key": "compat-b"},
			}},
		},
	}}
	catalog := newUpstreamUsageCatalog(snapshot)

	codexRows := catalog.rows["codex-api-key"]
	if len(codexRows) != 3 {
		t.Fatalf("codex rows = %d, want 3", len(codexRows))
	}
	wantUnique := *usageSourceKey(stringPtrForSourceTest("unique-upstream-key"))
	if codexRows[0].SourceKey != wantUnique {
		t.Fatalf("unique source_key = %q, want %q", codexRows[0].SourceKey, wantUnique)
	}
	if codexRows[1].SourceKey != "" {
		t.Fatalf("multi-key source_key = %q, want empty", codexRows[1].SourceKey)
	}
	if codexRows[2].SourceKey != "" {
		t.Fatalf("missing-key source_key = %q, want empty", codexRows[2].SourceKey)
	}

	compatRows := catalog.rows["openai-compatibility"]
	if len(compatRows) != 2 {
		t.Fatalf("openai-compatible rows = %d, want 2", len(compatRows))
	}
	wantCompat := *usageSourceKey(stringPtrForSourceTest("compat-key"))
	if compatRows[0].SourceKey != wantCompat {
		t.Fatalf("compatibility source_key = %q, want %q", compatRows[0].SourceKey, wantCompat)
	}
	if compatRows[1].SourceKey != "" {
		t.Fatalf("multi compatibility source_key = %q, want empty", compatRows[1].SourceKey)
	}
}

func TestKeeperUsageSourceKeysRequiresUniqueExistingHash(t *testing.T) {
	t.Setenv("CPA_HELPER_DATA_DIR", t.TempDir())
	app, err := NewWithOptions(context.Background(), NewOptions{Migrate: true})
	if err != nil {
		t.Fatalf("NewWithOptions: %v", err)
	}
	defer app.Close()

	uniqueSource := "codex-unique@example.com"
	sharedSource := "shared@example.com"
	multiPrimary := "multi-name"
	multiSecondary := "multi@example.com"
	for index, source := range []string{uniqueSource, sharedSource, multiPrimary, multiSecondary} {
		hash := *usageSourceKey(&source)
		now := dbTime(time.Now().In(appTimeLocation))
		if _, err := app.db.Exec(`
			INSERT INTO usage_records (
				created_at, timestamp, source, source_key, dedupe_key, raw_json
			) VALUES (?, ?, ?, ?, ?, '{}')
		`, now, now, source, hash, "source-link-"+source); err != nil {
			t.Fatalf("insert usage record %d: %v", index, err)
		}
	}

	accounts := []keeperAccount{
		{Name: "codex-unique@example.com.json", Email: stringPtrForSourceTest(uniqueSource)},
		{Name: "shared-a", Email: stringPtrForSourceTest(sharedSource)},
		{Name: "shared-b", Email: stringPtrForSourceTest(sharedSource)},
		{Name: multiPrimary, Email: stringPtrForSourceTest(multiSecondary)},
		{Name: "missing", Email: stringPtrForSourceTest("missing@example.com")},
	}
	got, err := app.keeperUsageSourceKeys(context.Background(), accounts)
	if err != nil {
		t.Fatalf("keeperUsageSourceKeys: %v", err)
	}

	if got["codex-unique@example.com.json"] != *usageSourceKey(&uniqueSource) {
		t.Fatalf("unique credential source_key = %q, want %q", got["codex-unique@example.com.json"], *usageSourceKey(&uniqueSource))
	}
	if value, ok := got["shared-a"]; ok {
		t.Fatalf("shared credential A resolved to %q", value)
	}
	if value, ok := got["shared-b"]; ok {
		t.Fatalf("shared credential B resolved to %q", value)
	}
	if value, ok := got["multi-name"]; ok {
		t.Fatalf("multi-source credential resolved to %q", value)
	}
	if value, ok := got["missing"]; ok {
		t.Fatalf("unused candidate resolved to %q", value)
	}
}

func stringPtrForSourceTest(value string) *string {
	return &value
}
