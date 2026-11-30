// Package testdb is the shared Postgres test harness for integration tests.
//
// Rules it enforces so that a plain `go test ./...` can never hurt a developer database:
//   - DATABASE_URL unset: the test is skipped, with a message naming DATABASE_URL.
//   - DATABASE_URL set but not local, or pointing at the developer database (db_invostar):
//     the test fails (it never skips and never runs). The dev database can be allowed
//     explicitly with INVOSTAR_TEST_ALLOW_DEV_DB=1.
//   - DATABASE_URL set but unreachable: the test fails (never skips).
//   - Tests get their own throwaway organization, and everything that organization owns is
//     deleted on cleanup, with a leftover check that fails the test if anything remains.
//
// The package is not a _test file so any package's tests can import it.
package testdb

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// EnvURL is the environment variable holding the test database URL.
	EnvURL = "DATABASE_URL"
	// EnvAllowDev, when "1", lets tests run against the developer database.
	EnvAllowDev = "INVOSTAR_TEST_ALLOW_DEV_DB"
	// DevDatabase is the developer's live database name that is refused by default.
	DevDatabase = "db_invostar"
)

// checkURL validates a database URL for test use and returns it unchanged when acceptable.
func checkURL(raw string, allowDev bool) (string, error) {
	cfg, err := pgx.ParseConfig(raw)
	if err != nil {
		return "", fmt.Errorf("%s is not a valid Postgres URL: %w", EnvURL, err)
	}
	hosts := []string{cfg.Host}
	for _, fb := range cfg.Fallbacks {
		hosts = append(hosts, fb.Host)
	}
	for _, h := range hosts {
		if !isLocalHost(h) {
			return "", fmt.Errorf("refusing to run tests against non-local host %q: tests may only use localhost, 127.0.0.1, ::1 or a unix socket", h)
		}
	}
	if cfg.Database == DevDatabase && !allowDev {
		return "", fmt.Errorf("refusing to run tests against the developer database %q: use a scratch database (see `make test-backend-db`) or set %s=1 to override", DevDatabase, EnvAllowDev)
	}
	return raw, nil
}

func isLocalHost(h string) bool {
	if h == "" {
		return false
	}
	if strings.HasPrefix(h, "/") { // unix socket directory
		return true
	}
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// URL returns the validated test database URL. It skips the test when DATABASE_URL is unset and
// fails it when the URL is invalid, non-local or points at the developer database.
func URL(t testing.TB) string {
	t.Helper()
	raw := os.Getenv(EnvURL)
	if raw == "" {
		t.Skip(EnvURL + " not set: skipping Postgres integration test (point DATABASE_URL at a local scratch database, e.g. `make test-backend-db`)")
	}
	u, err := checkURL(raw, os.Getenv(EnvAllowDev) == "1")
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// NewPool returns a connection pool for the test database, closed on cleanup. It fails the test
// if the database is unreachable.
func NewPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	url := URL(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("%s is set but the pool could not be created: %v", EnvURL, err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("%s is set but the database is unreachable: %v", EnvURL, err)
	}
	return pool
}

// NewTx returns a transaction that is rolled back on cleanup, and a throwaway organization
// created inside it. Nothing is ever committed. Use it for service code that takes a pgx.Tx;
// handlers that open their own transactions on a pool need NewOrg instead.
func NewTx(t testing.TB) (pgx.Tx, Org) {
	t.Helper()
	pool := NewPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return tx, createOrg(t, tx)
}
