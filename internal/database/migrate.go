package database

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const migrationsDir = "migrations"

// Migrate runs all pending up migrations.
func Migrate(ctx context.Context, db *DB) error {
	// Ensure migration tracking table exists
	if err := ensureMigrationsTable(ctx, db); err != nil {
		return err
	}

	applied, err := getAppliedMigrations(ctx, db)
	if err != nil {
		return err
	}

	files, err := filepath.Glob(filepath.Join(migrationsDir, "*.up.sql"))
	if err != nil {
		return fmt.Errorf("scan migrations: %w", err)
	}
	sort.Strings(files)

	for _, f := range files {
		name := filepath.Base(f)
		version := extractVersion(name)
		if applied[version] {
			continue
		}
		sqlBytes, err := os.ReadFile(f)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		if _, err := db.ExecContext(ctx, string(sqlBytes)); err != nil {
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
		if _, err := db.ExecContext(ctx,
			"INSERT INTO schema_migrations (version, name, applied_at) VALUES ($1, $2, NOW())",
			version, name); err != nil {
			return fmt.Errorf("record migration %s: %w", name, err)
		}
		fmt.Printf("  ✓ Applied: %s\n", name)
	}
	return nil
}

// Rollback rolls back the last N migrations.
func Rollback(ctx context.Context, db *DB, steps int) error {
	if steps < 1 {
		steps = 1
	}
	// Get last N applied migrations
	rows, err := db.QueryContext(ctx,
		"SELECT version, name FROM schema_migrations ORDER BY version DESC LIMIT $1", steps)
	if err != nil {
		return err
	}
	defer rows.Close()

	type mig struct {
		version string
		name    string
	}
	var migs []mig
	for rows.Next() {
		var m mig
		if err := rows.Scan(&m.version, &m.name); err != nil {
			return err
		}
		migs = append(migs, m)
	}

	for _, m := range migs {
		downFile := strings.Replace(m.name, ".up.sql", ".down.sql", 1)
		path := filepath.Join(migrationsDir, downFile)
		sqlBytes, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read down migration %s: %w", downFile, err)
		}
		if _, err := db.ExecContext(ctx, string(sqlBytes)); err != nil {
			return fmt.Errorf("rollback %s: %w", m.name, err)
		}
		if _, err := db.ExecContext(ctx, "DELETE FROM schema_migrations WHERE version = $1", m.version); err != nil {
			return err
		}
		fmt.Printf("  ✓ Rolled back: %s\n", m.name)
	}
	return nil
}

// Status prints migration status.
func Status(ctx context.Context, db *DB) error {
	if err := ensureMigrationsTable(ctx, db); err != nil {
		return err
	}
	applied, err := getAppliedMigrations(ctx, db)
	if err != nil {
		return err
	}
	files, _ := filepath.Glob(filepath.Join(migrationsDir, "*.up.sql"))
	sort.Strings(files)

	fmt.Println("Migration status:")
	for _, f := range files {
		name := filepath.Base(f)
		v := extractVersion(name)
		state := "PENDING"
		if applied[v] {
			state = "APPLIED"
		}
		fmt.Printf("  [%s] %s\n", state, name)
	}
	return nil
}

func ensureMigrationsTable(ctx context.Context, db *DB) error {
	_, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`)
	return err
}

func getAppliedMigrations(ctx context.Context, db *DB) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]bool)
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		result[v] = true
	}
	return result, rows.Err()
}

var versionRegex = regexp.MustCompile(`^(\d+)`)

func extractVersion(filename string) string {
	m := versionRegex.FindStringSubmatch(filename)
	if len(m) > 1 {
		return m[1]
	}
	return filename
}
