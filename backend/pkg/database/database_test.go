package database_test

import (
	"strings"
	"testing"
	"time"

	"github.com/invostar/invostar/pkg/database"
)

func TestConnectionString(t *testing.T) {
	cfg := database.Config{
		Host:            "127.0.0.1",
		Port:            5432,
		User:            "invostar",
		Password:        "secret",
		Database:        "invostar_db",
		SSLMode:         "disable",
		MaxConns:        50,
		MinConns:        5,
		MaxConnLifetime: time.Hour,
		MaxConnIdleTime: 15 * time.Minute,
	}

	connStr := cfg.ConnectionString()
	expected := "postgres://invostar:secret@127.0.0.1:5432/invostar_db?sslmode=disable"
	if connStr != expected {
		t.Errorf("expected '%s', got '%s'", expected, connStr)
	}

	// Test URL override
	cfgWithURL := database.Config{
		URL: "postgres://custom:pass@remote:5433/mydb?sslmode=require",
	}
	if cfgWithURL.ConnectionString() != "postgres://custom:pass@remote:5433/mydb?sslmode=require" {
		t.Errorf("expected URL override to take precedence")
	}
}

func TestConfigDefaults(t *testing.T) {
	cfg := database.Config{
		Host:     "localhost",
		User:     "user",
		Password: "pw",
		Database: "testdb",
	}

	connStr := cfg.ConnectionString()
	if !strings.Contains(connStr, ":5432/") {
		t.Errorf("expected default port 5432")
	}
	if !strings.Contains(connStr, "sslmode=disable") {
		t.Errorf("expected default sslmode=disable")
	}
}

