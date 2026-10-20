package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func main() {
	var (
		tier        string
		mode        string
		databaseURL string
		seedsPath   string
	)

	flag.StringVar(&tier, "tier", "", "Seed tier to execute: 'system', 'essential', or 'demo'")
	flag.StringVar(&mode, "mode", "", "Alias for --tier or reset action: 'system', 'essential', 'demo', 'reset-factory'")
	flag.StringVar(&databaseURL, "database", os.Getenv("DATABASE_URL"), "PostgreSQL connection string")
	flag.StringVar(&seedsPath, "seeds-path", "seeds", "Path to SQL seed files directory")
	flag.Parse()

	// Normalize tier from mode if provided
	targetTier := tier
	if targetTier == "" {
		targetTier = mode
	}

	if targetTier == "" {
		printUsage()
		return
	}

	switch strings.ToLower(targetTier) {
	case "system", "tier1":
		executeSeed(seedsPath, "01_system_seed.sql", "Tier 1: Master System Registry", databaseURL)
	case "essential", "tier2":
		executeSeed(seedsPath, "02_essential_seed.sql", "Tier 2: Essential Organization Onboarding", databaseURL)
	case "demo", "tier3":
		executeSeed(seedsPath, "03_demo_retail_catalog.sql", "Tier 3: Demo Retail & Wholesale Catalog", databaseURL)
	default:
		fmt.Printf("Unknown seed tier/mode: '%s'\n\n", targetTier)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("Invostar Database Seeder Utility")
	fmt.Println("Usage: go run cmd/seed/main.go --tier=<tier> [options]")
	fmt.Println("\nAvailable Tiers:")
	fmt.Println("  --tier=system      Seed Tier 1: System permissions and immutable registry")
	fmt.Println("  --tier=essential   Seed Tier 2: Organization, Branch, Warehouse, Roles, and SuperAdmin")
	fmt.Println("  --tier=demo        Seed Tier 3: Demo Retail Catalog, variants, barcodes, and customers")
	fmt.Println("\nOptions:")
	fmt.Println("  --database         PostgreSQL connection URL (default $DATABASE_URL)")
	fmt.Println("  --seeds-path       Path to seeds directory (default 'seeds')")
}

func executeSeed(seedsDir, filename, title, dbURL string) {
	fullPath := filepath.Join(seedsDir, filename)
	data, err := os.ReadFile(fullPath)
	if err != nil {
		fmt.Printf("❌ Failed to read seed file '%s': %v\n", fullPath, err)
		os.Exit(1)
	}

	fmt.Printf("\n🌱 Preparing [%s]\n", title)
	fmt.Printf("   File:      %s (%d bytes)\n", fullPath, len(data))

	if dbURL == "" {
		fmt.Println("   Database:  [DATABASE_URL not set — file verified and ready for execution]")
		return
	}

	masked := maskDatabaseURL(dbURL)
	fmt.Printf("   Database:  %s\n", masked)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	conn, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		fmt.Printf("❌ Failed to connect to database: %v\n", err)
		os.Exit(1)
	}
	defer conn.Close(ctx)

	tx, err := conn.Begin(ctx)
	if err != nil {
		fmt.Printf("❌ Failed to start transaction: %v\n", err)
		os.Exit(1)
	}

	if _, err := tx.Exec(ctx, string(data)); err != nil {
		_ = tx.Rollback(ctx)
		fmt.Printf("❌ Failed to execute seed '%s': %v\n", filename, err)
		os.Exit(1)
	}

	if err := tx.Commit(ctx); err != nil {
		fmt.Printf("❌ Failed to commit seed transaction: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("   ✅ Seed '%s' executed successfully!\n", title)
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

