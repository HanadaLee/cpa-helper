package app

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestResourceGroupDatabaseParity(t *testing.T) {
	a := newQuotaTestApp(t)
	ctx := context.Background()
	now := dbTime(time.Now())
	salt, err := createSalt()
	if err != nil {
		t.Fatal(err)
	}
	result, err := a.db.InsertContext(ctx, `INSERT INTO users(username, username_key, password_hash, password_salt, is_admin, nickname, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, "group-user", usernameKey("group-user"), hashPassword("test-password", salt), salt, false, "Group User", now, now)
	if err != nil {
		t.Fatal(err)
	}
	userID, _ := result.LastInsertId()
	result, err = a.db.InsertContext(ctx, `INSERT INTO resource_groups(name, description, created_at, updated_at) VALUES (?, ?, ?, ?)`, "VIP", "parity", now, now)
	if err != nil {
		t.Fatal(err)
	}
	groupID, _ := result.LastInsertId()
	if _, err := a.db.ExecContext(ctx, `INSERT INTO resource_group_users(group_id, user_id) VALUES (?, ?)`, groupID, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.ExecContext(ctx, `INSERT INTO resource_group_upstreams(group_id, credential_id, fingerprint) VALUES (?, ?, ?)`, groupID, "upstream-one", "fingerprint-one"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.ExecContext(ctx, `INSERT INTO resource_group_auth_files(group_id, auth_file) VALUES (?, ?)`, groupID, "fixture.json"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.ExecContext(ctx, `INSERT INTO resource_group_sync_state(resource_type, resource_name, manual_refs, generated_refs, updated_at) VALUES (?, ?, ?, ?, ?)`, resourceGroupTypeAuthFile, "fixture.json", `["`+strings.Repeat("a", 64)+`"]`, `[]`, now); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.ExecContext(ctx, `INSERT INTO resource_group_sync_meta(id, last_success_at, last_error, updated_at) VALUES (1, ?, '', ?) ON CONFLICT(id) DO UPDATE SET last_success_at = excluded.last_success_at, last_error = '', updated_at = excluded.updated_at`, now, now); err != nil {
		t.Fatal(err)
	}
	snapshot, err := a.loadResourceGroupState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.groups) != 1 || len(snapshot.groups[0].UserIDs) != 1 || len(snapshot.groups[0].Upstreams) != 1 || len(snapshot.groups[0].AuthFiles) != 1 {
		t.Fatalf("group snapshot = %+v", snapshot.groups)
	}
	meta, err := a.resourceGroupSyncMeta(ctx)
	if err != nil || meta.LastSuccessAt == nil || meta.LastError != "" {
		t.Fatalf("sync meta = %+v, %v", meta, err)
	}
	if _, err := a.db.ExecContext(ctx, `DELETE FROM resource_groups WHERE id = ?`, groupID); err != nil {
		t.Fatal(err)
	}
	var users, upstreams, authFiles int
	if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM resource_group_users`).Scan(&users); err != nil {
		t.Fatal(err)
	}
	if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM resource_group_upstreams`).Scan(&upstreams); err != nil {
		t.Fatal(err)
	}
	if err := a.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM resource_group_auth_files`).Scan(&authFiles); err != nil {
		t.Fatal(err)
	}
	if users != 0 || upstreams != 0 || authFiles != 0 {
		t.Fatalf("cascade delete left rows: users=%d upstreams=%d authFiles=%d", users, upstreams, authFiles)
	}
}
