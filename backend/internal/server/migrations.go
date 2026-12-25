package server

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"slices"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Файлы идут в алфавитном порядке: 001, 002, ... Все изменения и
// отметки об их применении фиксируем в одной транзакции.
func migrate(ctx context.Context, db *sql.DB, driver string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migrations: %w", err)
	}
	defer rollback(tx)
	if driver == "pgx" {
		// Два экземпляра приложения не должны одновременно обновлять схему.
		if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(7285401)"); err != nil {
			return fmt.Errorf("migration lock: %w", err)
		}
	}
	const versions = `CREATE TABLE IF NOT EXISTS schema_migrations (
 name TEXT PRIMARY KEY, applied_at TEXT NOT NULL
 )`
	if _, err = tx.ExecContext(ctx, versions); err != nil {
		return fmt.Errorf("versions: %w", err)
	}
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("migration list: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if err = applyMigration(ctx, tx, entry.Name()); err != nil {
			return fmt.Errorf("migration %s: %w", entry.Name(), err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit migrations: %w", err)
	}
	return nil
}

func applyMigration(ctx context.Context, tx *sql.Tx, name string) error {
	var done bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE name=$1)", name).Scan(&done); err != nil {
		return fmt.Errorf("version: %w", err)
	}
	if done {
		return nil
	}

	// До введения миграций duration мог уже появиться в работающем клубе.
	if name == "002_duration.sql" {
		ok, err := hasDuration(ctx, tx)
		if err != nil {
			return err
		}
		done = ok
	}
	if !done {
		script, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			return fmt.Errorf("read: %w", err)
		}
		if _, err = tx.ExecContext(ctx, string(script)); err != nil {
			return fmt.Errorf("execute: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations(name,applied_at) VALUES($1,$2)", name, now().Format(stamp)); err != nil {
		return fmt.Errorf("save migration: %w", err)
	}
	return nil
}

func hasDuration(ctx context.Context, tx *sql.Tx) (bool, error) {
	rows, err := tx.QueryContext(ctx, "SELECT * FROM classes LIMIT 0")
	if err != nil {
		return false, fmt.Errorf("read classes: %w", err)
	}
	defer closeRows(rows)
	columns, err := rows.Columns()
	if err != nil {
		return false, fmt.Errorf("columns: %w", err)
	}
	return slices.Contains(columns, "duration"), nil
}
