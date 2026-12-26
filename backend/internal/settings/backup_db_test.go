package settings

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
)

// scratchDB creates an empty database next to the test database, so the organization count is
// under this test's control. It returns the new database's URL.
func scratchDB(t *testing.T) string {
	t.Helper()
	admin := testdb.NewPool(t)
	name := "invostar_backup_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	if _, err := admin.Exec(context.Background(), "CREATE DATABASE "+name); err != nil {
		t.Fatalf("creating scratch database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("dropping scratch database: %v", err)
		}
	})
	u, err := url.Parse(testdb.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	return u.String()
}

func openDB(t *testing.T, dsn string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestDatabaseBackupPostgres(t *testing.T) {
	for _, tool := range []string{"pg_dump", "pg_restore"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " not installed: skipping backup test")
		}
	}
	ctx := context.Background()
	dsn := scratchDB(t)
	pool := openDB(t, dsn)

	files, err := filepath.Glob("../../migrations/*.up.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("migrations: %v (%d files)", err, len(files))
	}
	sort.Strings(files)
	for _, f := range files {
		sql, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("applying %s: %v", f, err)
		}
	}

	var org, admin, clerk uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO organizations (name, code) VALUES ('Backup Org', 'BK') RETURNING id`).Scan(&org); err != nil {
		t.Fatal(err)
	}
	for _, u := range []struct {
		id    *uuid.UUID
		email string
		super bool
	}{{&admin, "admin@example.test", true}, {&clerk, "clerk@example.test", false}} {
		if err := pool.QueryRow(ctx, `INSERT INTO users (organization_id, email, password_hash, full_name, is_superadmin, is_active)
			VALUES ($1, $2, 'x', 'T', $3, TRUE) RETURNING id`, org, u.email, u.super).Scan(u.id); err != nil {
			t.Fatal(err)
		}
	}

	h := NewHandler(pool, nil)
	call := func(method string, id authctx.Identity) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/database/backup", nil)
		req = req.WithContext(authctx.WithIdentity(req.Context(), id))
		rr := httptest.NewRecorder()
		h.Routes().ServeHTTP(rr, req)
		return rr
	}
	super := authctx.Identity{OrganizationID: org, UserID: admin, IsSuperadmin: true}

	for name, id := range map[string]authctx.Identity{
		"ordinary user":                         {OrganizationID: org, UserID: clerk, Permissions: []string{"settings:general:manage"}},
		"token claims superadmin, row does not": {OrganizationID: org, UserID: clerk, IsSuperadmin: true},
		"superadmin of another organization":    {OrganizationID: uuid.New(), UserID: admin, IsSuperadmin: true},
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			if rr := call(method, id); rr.Code != http.StatusForbidden {
				t.Fatalf("%s %s: want 403, got %d %s", name, method, rr.Code, rr.Body.String())
			}
		}
	}

	rr := call(http.MethodPost, super)
	if rr.Code != http.StatusOK {
		t.Fatalf("backup: want 200, got %d %s", rr.Code, rr.Body.String())
	}
	if !strings.HasPrefix(rr.Body.String(), "PGDMP") {
		t.Fatalf("not a custom-format dump: %q", rr.Body.String()[:20])
	}
	if cd := rr.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment") || !strings.Contains(cd, ".dump") {
		t.Fatalf("Content-Disposition = %q", cd)
	}
	var audited int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM audit_logs WHERE action = 'database.backup' AND actor_user_id = $1`, admin).Scan(&audited); err != nil || audited != 1 {
		t.Fatalf("audit rows = %d (%v)", audited, err)
	}

	// The download must actually restore.
	dump := filepath.Join(t.TempDir(), "b.dump")
	if err := os.WriteFile(dump, rr.Body.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	restored := scratchDB(t)
	if out, err := exec.Command("pg_restore", "--no-owner", "--exit-on-error", "--dbname="+restored, dump).CombinedOutput(); err != nil {
		t.Fatalf("pg_restore: %v: %s", err, out)
	}
	var name string
	if err := openDB(t, restored).QueryRow(ctx, `SELECT name FROM organizations WHERE id = $1`, org).Scan(&name); err != nil || name != "Backup Org" {
		t.Fatalf("restored organization = %q (%v)", name, err)
	}

	// A second organization makes the full backup unavailable.
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (name, code) VALUES ('Other', 'OT')`); err != nil {
		t.Fatal(err)
	}
	if rr := call(http.MethodPost, super); rr.Code != http.StatusConflict || !strings.Contains(rr.Body.String(), "BACKUP_UNAVAILABLE") {
		t.Fatalf("two organizations: want 409, got %d %s", rr.Code, rr.Body.String())
	}
	var env struct {
		Data backupStatus `json:"data"`
	}
	if err := json.Unmarshal(call(http.MethodGet, super).Body.Bytes(), &env); err != nil || env.Data.Available || env.Data.Reason == "" {
		t.Fatalf("status with two organizations = %+v (%v)", env.Data, err)
	}
}
