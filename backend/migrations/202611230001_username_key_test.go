package migrations

import (
	"context"
	"database/sql"
	_ "modernc.org/sqlite"
	"strings"
	"testing"
)

func TestUsernameKeyMigrationAtomicAndPreservesNames(t *testing.T) {
	db, e := sql.Open("sqlite", ":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	_, e = db.Exec("CREATE TABLE users(id INTEGER PRIMARY KEY,username TEXT NOT NULL UNIQUE); INSERT INTO users VALUES (1,'Straße'),(2,'STRASSE')")
	if e != nil {
		t.Fatal(e)
	}
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	e = migrateUsernameKey(ctx, tx, false)
	if e == nil || !strings.Contains(e.Error(), "IDs 1 and 2") {
		t.Fatalf("expected collision diagnostic, got %v", e)
	}
	if e = tx.Rollback(); e != nil {
		t.Fatal(e)
	}
	var n int
	if e = db.QueryRow("SELECT count(*) FROM pragma_table_info('users') WHERE name='username_key'").Scan(&n); e != nil || n != 0 {
		t.Fatalf("partial migration: %d %v", n, e)
	}
	if _, e = db.Exec("UPDATE users SET username='Other' WHERE id=2"); e != nil {
		t.Fatal(e)
	}
	tx, e = db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	if e = migrateUsernameKey(ctx, tx, false); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	var s string
	if e = db.QueryRow("SELECT username FROM users WHERE username_key='strasse'").Scan(&s); e != nil || s != "Straße" {
		t.Fatalf("name=%q err=%v", s, e)
	}
	if _, e = db.Exec("INSERT INTO users VALUES (3,'StrASSe','strasse')"); e == nil {
		t.Fatal("duplicate folded key accepted")
	}
	if _, e = db.Exec("INSERT INTO users (id,username) VALUES (3,'NoKey')"); e == nil {
		t.Fatal("empty lookup key accepted")
	}
	tx, e = db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	if e = downSQLiteUsernameKey(ctx, tx); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
}
