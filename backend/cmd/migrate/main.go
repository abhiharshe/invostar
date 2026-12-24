package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Migration struct {
	Version  int64
	Name     string
	UpFile   string
	DownFile string
}

func main() {
	var (
		migrationsPath string
		databaseURL    string
	)

	flag.StringVar(&migrationsPath, "path", "migrations", "Path to migration SQL files")
	flag.StringVar(&databaseURL, "database", os.Getenv("DATABASE_URL"), "Database connection string")
	flag.Parse()

	args := flag.Args()
	if len(args) == 0 {
		printUsage()
		return
	}

	command := args[0]

	switch command {
	case "list":
		listMigrations(migrationsPath)
	case "status":
		statusMigrations(migrationsPath, databaseURL)
	case "up":
		runMigrationsUp(migrationsPath, databaseURL)
	case "down":
		runMigrationsDown(migrationsPath, databaseURL)
	default:
		fmt.Printf("Unknown command: %s\n\n", command)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("Invostar Database Migration Utility")
	fmt.Println("Usage: go run cmd/migrate/main.go [options] <command>")
	fmt.Println("\nCommands:")
	fmt.Println("  up        Apply all pending database schema migrations")
	fmt.Println("  down      Rollback the last applied database migration")
	fmt.Println("  status    Show migration database connection and execution status")
	fmt.Println("  list      List all discovered .up.sql and .down.sql migration files")
	fmt.Println("\nOptions:")
	fmt.Println("  -path     Path to migrations directory (default 'migrations')")
	fmt.Println("  -database Database connection string (default $DATABASE_URL)")
}

func loadMigrations(path string) ([]Migration, error) {
	files, err := os.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("reading migrations directory '%s': %w", path, err)
	}

	mMap := make(map[int64]*Migration)

	for _, f := range files {
		if f.IsDir() {
			continue
		}
		name := f.Name()
		if strings.HasSuffix(name, ".up.sql") {
			base := strings.TrimSuffix(name, ".up.sql")
			parts := strings.SplitN(base, "_", 2)
			v, err := strconv.ParseInt(parts[0], 10, 64)
			if err != nil {
				continue
			}
			migName := ""
			if len(parts) > 1 {
				migName = parts[1]
			}
			if _, ok := mMap[v]; !ok {
				mMap[v] = &Migration{Version: v, Name: migName}
			}
			mMap[v].UpFile = filepath.Join(path, name)
		} else if strings.HasSuffix(name, ".down.sql") {
			base := strings.TrimSuffix(name, ".down.sql")
			parts := strings.SplitN(base, "_", 2)
			v, err := strconv.ParseInt(parts[0], 10, 64)
			if err != nil {
				continue
			}
			if _, ok := mMap[v]; !ok {
				mMap[v] = &Migration{Version: v}
			}
			mMap[v].DownFile = filepath.Join(path, name)
		}
	}

	var result []Migration
	for _, m := range mMap {
		if m.UpFile != "" {
			result = append(result, *m)
		}
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Version < result[j].Version
	})

	return result, nil
}

func connectDB(ctx context.Context, databaseURL string) (*pgx.Conn, error) {
	if databaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is not set")
	}
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("connecting to database: %w", err)
	}
	// Ensure schema_migrations table exists
	_, err = conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version BIGINT PRIMARY KEY,
			dirty BOOLEAN NOT NULL DEFAULT FALSE,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
	`)
	if err != nil {
		conn.Close(ctx)
		return nil, fmt.Errorf("ensuring schema_migrations table: %w", err)
	}
	return conn, nil
}

func getAppliedVersions(ctx context.Context, conn *pgx.Conn) (map[int64]bool, error) {
	rows, err := conn.Query(ctx, "SELECT version FROM schema_migrations WHERE dirty = false")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	applied := make(map[int64]bool)
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		applied[v] = true
	}
	return applied, nil
}

func runMigrationsUp(path, databaseURL string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	migs, err := loadMigrations(path)
	if err != nil {
		fmt.Printf("❌ %v\n", err)
		os.Exit(1)
	}

	conn, err := connectDB(ctx, databaseURL)
	if err != nil {
		fmt.Printf("❌ Database error: %v\n", err)
		os.Exit(1)
	}
	defer conn.Close(ctx)

	applied, err := getAppliedVersions(ctx, conn)
	if err != nil {
		fmt.Printf("❌ Failed to query applied migrations: %v\n", err)
		os.Exit(1)
	}

	appliedCount := 0
	for _, m := range migs {
		if applied[m.Version] {
			continue
		}

		fmt.Printf("==> Applying migration [%06d] %s...\n", m.Version, m.Name)
		content, err := os.ReadFile(m.UpFile)
		if err != nil {
			fmt.Printf("❌ Failed to read migration file %s: %v\n", m.UpFile, err)
			os.Exit(1)
		}

		tx, err := conn.Begin(ctx)
		if err != nil {
			fmt.Printf("❌ Failed to start transaction: %v\n", err)
			os.Exit(1)
		}

		if _, err := tx.Exec(ctx, string(content)); err != nil {
			_ = tx.Rollback(ctx)
			if pgErr, ok := err.(*pgconn.PgError); ok {
				fmt.Printf("❌ Migration [%06d] failed at position %d: %s (Detail: %s, Hint: %s, SQLState: %s)\n", m.Version, pgErr.Position, pgErr.Message, pgErr.Detail, pgErr.Hint, pgErr.SQLState())
				if pgErr.Position > 0 && int(pgErr.Position) <= len(content) {
					start := int(pgErr.Position) - 40
					if start < 0 {
						start = 0
					}
					end := int(pgErr.Position) + 40
					if end > len(content) {
						end = len(content)
					}
					fmt.Printf("   Context: ...%s...\n", string(content[start:end]))
				}
			} else {
				fmt.Printf("❌ Migration [%06d] failed: %v\n", m.Version, err)
			}
			os.Exit(1)
		}

		if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version, dirty, applied_at) VALUES ($1, false, NOW()) ON CONFLICT (version) DO UPDATE SET dirty = false, applied_at = NOW()", m.Version); err != nil {
			_ = tx.Rollback(ctx)
			fmt.Printf("❌ Failed to update schema_migrations: %v\n", err)
			os.Exit(1)
		}

		if err := tx.Commit(ctx); err != nil {
			fmt.Printf("❌ Failed to commit migration: %v\n", err)
			os.Exit(1)
		}

		fmt.Printf("    ✅ Applied successfully\n")
		appliedCount++
	}

	if appliedCount == 0 {
		fmt.Println("✨ Database is already up to date. No pending migrations.")
	} else {
		fmt.Printf("\n🎉 Successfully applied %d migration(s)!\n", appliedCount)
	}
}

func runMigrationsDown(path, databaseURL string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	migs, err := loadMigrations(path)
	if err != nil {
		fmt.Printf("❌ %v\n", err)
		os.Exit(1)
	}

	conn, err := connectDB(ctx, databaseURL)
	if err != nil {
		fmt.Printf("❌ Database error: %v\n", err)
		os.Exit(1)
	}
	defer conn.Close(ctx)

	applied, err := getAppliedVersions(ctx, conn)
	if err != nil {
		fmt.Printf("❌ Failed to query applied migrations: %v\n", err)
		os.Exit(1)
	}

	// Find the highest applied version
	var targetMig *Migration
	for i := len(migs) - 1; i >= 0; i-- {
		if applied[migs[i].Version] {
			targetMig = &migs[i]
			break
		}
	}

	if targetMig == nil {
		fmt.Println("✨ No applied migrations found to rollback.")
		return
	}

	if targetMig.DownFile == "" {
		fmt.Printf("❌ Cannot rollback migration [%06d]: missing down.sql file\n", targetMig.Version)
		os.Exit(1)
	}

	fmt.Printf("==> Rolling back migration [%06d] %s...\n", targetMig.Version, targetMig.Name)
	content, err := os.ReadFile(targetMig.DownFile)
	if err != nil {
		fmt.Printf("❌ Failed to read rollback file: %v\n", err)
		os.Exit(1)
	}

	tx, err := conn.Begin(ctx)
	if err != nil {
		fmt.Printf("❌ Failed to start transaction: %v\n", err)
		os.Exit(1)
	}

	if _, err := tx.Exec(ctx, string(content)); err != nil {
		_ = tx.Rollback(ctx)
		fmt.Printf("❌ Rollback failed: %v\n", err)
		os.Exit(1)
	}

	if _, err := tx.Exec(ctx, "DELETE FROM schema_migrations WHERE version = $1", targetMig.Version); err != nil {
		_ = tx.Rollback(ctx)
		fmt.Printf("❌ Failed to remove version from schema_migrations: %v\n", err)
		os.Exit(1)
	}

	if err := tx.Commit(ctx); err != nil {
		fmt.Printf("❌ Failed to commit rollback: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("    ✅ Rolled back [%06d] successfully\n", targetMig.Version)
}

func statusMigrations(path, databaseURL string) {
	fmt.Printf("Configured Migrations Path: %s\n", path)
	if databaseURL != "" {
		masked := maskDatabaseURL(databaseURL)
		fmt.Printf("Configured Database URL:    %s\n", masked)
	} else {
		fmt.Println("Configured Database URL:    [NOT SET]")
	}

	migs, err := loadMigrations(path)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}

	var applied map[int64]bool
	if databaseURL != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if conn, err := connectDB(ctx, databaseURL); err == nil {
			defer conn.Close(ctx)
			applied, _ = getAppliedVersions(ctx, conn)
		}
	}

	fmt.Printf("\nDiscovered %d migration pair(s) in '%s':\n", len(migs), filepath.Clean(path))
	for i, m := range migs {
		status := "⚪ Pending"
		if applied != nil && applied[m.Version] {
			status = "🟢 Applied"
		}
		downStatus := "✅"
		if m.DownFile == "" {
			downStatus = "❌"
		}
		fmt.Printf("  [%d] %06d_%-30s (Down: %s) [%s]\n", i+1, m.Version, m.Name, downStatus, status)
	}
	fmt.Println()
}

func listMigrations(path string) {
	migs, err := loadMigrations(path)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}
	fmt.Printf("\nDiscovered %d migration pair(s) in '%s':\n", len(migs), filepath.Clean(path))
	for i, m := range migs {
		downStatus := "✅ paired"
		if m.DownFile == "" {
			downStatus = "❌ missing down"
		}
		fmt.Printf("  [%d] %06d_%-30s (%s)\n", i+1, m.Version, m.Name, downStatus)
	}
	fmt.Println()
}

func maskDatabaseURL(url string) string {
	parts := strings.Split(url, "@")
	if len(parts) < 2 {
		return url
	}
	userPassParts := strings.Split(parts[0], ":")
	if len(userPassParts) < 3 {
		return url
	}
	return userPassParts[0] + ":" + userPassParts[1] + ":******@" + parts[1]
}
