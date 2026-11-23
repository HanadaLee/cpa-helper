package migrations

import (
	"context"
	"database/sql"
	"fmt"

	"cpa-helper/backend/internal/identity"
	"github.com/pressly/goose/v3"
)

const UsernameKeyVersion int64 = 202611230001

func init() {
	goose.AddMigrationContext(func(ctx context.Context, tx *sql.Tx) error { return migrateUsernameKey(ctx, tx, false) }, downSQLiteUsernameKey)
}

// PostgreSQLGoMigrations registers only migrations explicitly written for PostgreSQL.
func PostgreSQLGoMigrations() []*goose.Migration {
	return []*goose.Migration{goose.NewGoMigration(UsernameKeyVersion, &goose.GoFunc{RunTx: func(ctx context.Context, tx *sql.Tx) error { return migrateUsernameKey(ctx, tx, true) }}, &goose.GoFunc{RunTx: downUsernameKey})}
}

func migrateUsernameKey(ctx context.Context, tx *sql.Tx, postgres bool) error {
	// Acquire the table/write lock before checking names. Any error rolls back the DDL.
	if _, err := tx.ExecContext(ctx, "ALTER TABLE users ADD COLUMN username_key TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT id, username FROM users ORDER BY id")
	if err != nil {
		return err
	}
	defer rows.Close()
	keys := make(map[string]int64)
	for rows.Next() {
		var id int64
		var name string
		if err = rows.Scan(&id, &name); err != nil {
			return err
		}
		k := identity.UsernameKey(name)
		if k == "" {
			return fmt.Errorf("user ID %d has an empty login name; correct it before migration", id)
		}
		if prior, ok := keys[k]; ok {
			return fmt.Errorf("case-insensitive username collision between user IDs %d and %d; resolve the names before retrying (accounts were not merged)", prior, id)
		}
		keys[k] = id
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if err = rows.Close(); err != nil {
		return err
	}
	for k, id := range keys {
		if _, err = tx.ExecContext(ctx, "UPDATE users SET username_key=$1 WHERE id=$2", k, id); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "CREATE UNIQUE INDEX users_username_key_unique ON users(username_key)"); err != nil {
		return err
	}
	if postgres {
		_, err = tx.ExecContext(ctx, "ALTER TABLE users ALTER COLUMN username_key DROP DEFAULT, ADD CONSTRAINT users_username_key_nonempty CHECK (username_key <> '')")
		return err
	}
	for _, event := range []string{"INSERT", "UPDATE"} {
		if _, err = tx.ExecContext(ctx, "CREATE TRIGGER users_username_key_"+event+" BEFORE "+event+" ON users WHEN NEW.username_key = '' BEGIN SELECT RAISE(ABORT,'empty username_key'); END"); err != nil {
			return err
		}
	}
	return nil
}

func downSQLiteUsernameKey(ctx context.Context, tx *sql.Tx) error {
	for _, name := range []string{"users_username_key_INSERT", "users_username_key_UPDATE"} {
		if _, err := tx.ExecContext(ctx, "DROP TRIGGER "+name); err != nil {
			return err
		}
	}
	return downUsernameKey(ctx, tx)
}

func downUsernameKey(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, "DROP INDEX users_username_key_unique")
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "ALTER TABLE users DROP COLUMN username_key")
	return err
}
