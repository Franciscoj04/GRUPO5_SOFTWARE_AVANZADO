package migrate

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func Apply(ctx context.Context, db *sql.DB, directory string) error {
	files, err := os.ReadDir(directory)
	if err != nil {
		return fmt.Errorf("leyendo migraciones %s: %w", directory, err)
	}
	var names []string
	for _, file := range files {
		if !file.IsDir() && strings.HasSuffix(file.Name(), ".sql") {
			names = append(names, file.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		raw, err := os.ReadFile(filepath.Join(directory, name))
		if err != nil {
			return fmt.Errorf("leyendo migración %s: %w", name, err)
		}
		if err := applyOne(ctx, db, name, string(raw)); err != nil {
			return err
		}
	}
	return nil
}

func applyOne(ctx context.Context, db *sql.DB, name, script string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("iniciando migración %s: %w", name, err)
	}
	defer tx.Rollback()
	var lockAcquired bool
	if err := tx.QueryRowContext(ctx,
		`SELECT true FROM (SELECT pg_advisory_xact_lock(78120462)) AS migration_lock`).Scan(&lockAcquired); err != nil {
		return fmt.Errorf("bloqueando migración %s: %w", name, err)
	}
	if _, err := tx.ExecContext(ctx, `CREATE SCHEMA IF NOT EXISTS inventory`); err != nil {
		return fmt.Errorf("creando esquema de Inventario: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS inventory.schema_migrations (
			name TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`); err != nil {
		return fmt.Errorf("preparando registro de migraciones: %w", err)
	}
	var applied bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM inventory.schema_migrations WHERE name = $1)`, name).Scan(&applied); err != nil {
		return fmt.Errorf("consultando migración %s: %w", name, err)
	}
	if applied {
		return tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, script); err != nil {
		return fmt.Errorf("ejecutando migración %s: %w", name, err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO inventory.schema_migrations (name) VALUES ($1)`, name); err != nil {
		return fmt.Errorf("registrando migración %s: %w", name, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("confirmando migración %s: %w", name, err)
	}
	return nil
}
