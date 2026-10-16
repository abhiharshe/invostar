package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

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
		fmt.Printf("Configured Migrations Path: %s\n", migrationsPath)
		if databaseURL != "" {
			// Mask password in databaseURL for secure display
			masked := maskDatabaseURL(databaseURL)
			fmt.Printf("Configured Database URL:    %s\n", masked)
		} else {
			fmt.Println("Configured Database URL:    [NOT SET]")
		}
		listMigrations(migrationsPath)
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
	fmt.Println("  list      List all discovered .up.sql and .down.sql migration files")
	fmt.Println("  status    Show migration configuration and catalog status")
	fmt.Println("\nOptions:")
	fmt.Println("  -path     Path to migrations directory (default 'migrations')")
	fmt.Println("  -database Database connection string (default $DATABASE_URL)")
}

func listMigrations(path string) {
	files, err := os.ReadDir(path)
	if err != nil {
		fmt.Printf("Error reading migrations directory '%s': %v\n", path, err)
		return
	}

	var upFiles []string
	var downFiles []string

	for _, f := range files {
		if f.IsDir() {
			continue
		}
		if strings.HasSuffix(f.Name(), ".up.sql") {
			upFiles = append(upFiles, f.Name())
		} else if strings.HasSuffix(f.Name(), ".down.sql") {
			downFiles = append(downFiles, f.Name())
		}
	}

	sort.Strings(upFiles)
	sort.Strings(downFiles)

	fmt.Printf("\nDiscovered %d migration pair(s) in '%s':\n", len(upFiles), filepath.Clean(path))
	for i, up := range upFiles {
		base := strings.TrimSuffix(up, ".up.sql")
		down := base + ".down.sql"
		downFound := "❌ missing down"
		for _, d := range downFiles {
			if d == down {
				downFound = "✅ paired"
				break
			}
		}
		fmt.Printf("  [%d] %-35s (%s)\n", i+1, base, downFound)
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

