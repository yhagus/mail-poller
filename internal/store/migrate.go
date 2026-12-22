package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"strings"
)

// migrationFiles holds one SQL file per schema version, named NNNN_what.sql and
// numbered from 0001 without gaps. A released file never changes: add a new one.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

// migrate applies the migrations the data file doesn't have yet. They apply
// together or not at all. SQLite's user_version records the schema version.
func migrate(ctx context.Context, db *sql.DB) error {
	files, err := fs.ReadDir(migrationFiles, "migrations") // Sorted by name.
	if err != nil {
		return err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() // A no-op after Commit.

	var current int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&current); err != nil {
		return err
	}
	if current > len(files) {
		return fmt.Errorf("schema version %d is newer than this program supports (%d)", current, len(files))
	}

	for i, file := range files {
		version := i + 1
		if !strings.HasPrefix(file.Name(), fmt.Sprintf("%04d_", version)) {
			return fmt.Errorf("migration %s is out of sequence, want number %04d", file.Name(), version)
		}
		if version <= current {
			continue
		}
		statements, err := fs.ReadFile(migrationFiles, "migrations/"+file.Name())
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(statements)); err != nil {
			return fmt.Errorf("apply %s: %w", file.Name(), err)
		}
	}

	// PRAGMA takes no parameters.
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", len(files))); err != nil {
		return err
	}
	return tx.Commit()
}
