package settings_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/invostar/invostar/internal/settings"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/invostar/invostar/pkg/crypto"
)

// Postgres tests for secret system settings. Run only when DATABASE_URL is set; fail (not skip)
// when it is set but unusable. Each test uses throwaway organizations deleted on cleanup.

type secretFixture struct {
	pool *pgxpool.Pool
}

func newSecretFixture(t *testing.T) *secretFixture {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set: skipping Postgres secret-settings test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("DATABASE_URL set but unreachable: %v", err)
	}
	c, err := crypto.New(bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatal(err)
	}
	settings.SetCipher(c)
	t.Cleanup(func() { settings.SetCipher(nil) })
	return &secretFixture{pool: pool}
}

func (f *secretFixture) newOrg(t *testing.T) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	err := f.pool.QueryRow(context.Background(), `INSERT INTO organizations (name, code) VALUES ('Secret Test Org', $1) RETURNING id`, "ST-"+uuid.NewString()).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.pool.Exec(context.Background(), `DELETE FROM organizations WHERE id=$1`, id) })
	return id
}

func (f *secretFixture) router(org uuid.UUID) http.Handler {
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := authctx.WithIdentity(r.Context(), authctx.Identity{OrganizationID: org, UserID: uuid.New(), IsSuperadmin: true})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	return settings.NewHandler(f.pool, mw).Routes()
}

func do(t *testing.T, h http.Handler, method, url, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

type listedSetting struct {
	Key      string          `json:"setting_key"`
	Value    json.RawMessage `json:"setting_value"`
	IsSecret bool            `json:"is_secret"`
	HasValue bool            `json:"has_value"`
}

func listSettings(t *testing.T, h http.Handler) (map[string]listedSetting, string) {
	t.Helper()
	rec := do(t, h, "GET", "/system", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /system = %d %s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data []listedSetting `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	m := map[string]listedSetting{}
	for _, s := range env.Data {
		m[s.Key] = s
	}
	return m, rec.Body.String()
}

func TestSecretSettingEncryptedMaskedAndRoundTrip(t *testing.T) {
	f := newSecretFixture(t)
	org := f.newOrg(t)
	h := f.router(org)
	ctx := context.Background()

	rec := do(t, h, "PUT", "/system", `{
		"storage.secret_key": {"value": "s3cr3t-value", "category": "storage"},
		"storage.bucket":     {"value": "my-bucket", "category": "storage"}
	}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body.String())
	}

	// Stored value in the DB column is ciphertext and flagged secret.
	var stored string
	var isSecret bool
	if err := f.pool.QueryRow(ctx, `SELECT setting_value #>> '{}', is_secret FROM system_settings WHERE organization_id=$1 AND setting_key='storage.secret_key'`, org).Scan(&stored, &isSecret); err != nil {
		t.Fatal(err)
	}
	if !crypto.IsEncrypted(stored) || strings.Contains(stored, "s3cr3t-value") {
		t.Fatalf("stored value not encrypted: %q", stored)
	}
	if !isSecret {
		t.Fatal("is_secret not set")
	}
	// Non-secret key stays plain.
	var plain string
	_ = f.pool.QueryRow(ctx, `SELECT setting_value #>> '{}' FROM system_settings WHERE organization_id=$1 AND setting_key='storage.bucket'`, org).Scan(&plain)
	if plain != "my-bucket" {
		t.Fatalf("non-secret setting altered: %q", plain)
	}

	// API read returns the mask, never the value or ciphertext.
	got, body := listSettings(t, h)
	if strings.Contains(body, "s3cr3t-value") || strings.Contains(body, "enc:v1:") {
		t.Fatalf("response leaks secret: %s", body)
	}
	s := got["storage.secret_key"]
	var shown string
	_ = json.Unmarshal(s.Value, &shown)
	if shown != settings.SecretMask || !s.IsSecret || !s.HasValue {
		t.Fatalf("unexpected secret listing: %+v", s)
	}
	if string(got["storage.bucket"].Value) != `"my-bucket"` {
		t.Fatalf("non-secret listing wrong: %s", got["storage.bucket"].Value)
	}

	// Server-side round trip.
	pt, err := settings.GetSecret(ctx, f.pool, org, "storage.secret_key")
	if err != nil || pt != "s3cr3t-value" {
		t.Fatalf("GetSecret = %q, %v", pt, err)
	}

	// Re-saving with the mask keeps the stored secret (and other keys still update).
	rec = do(t, h, "PUT", "/system", `{"storage.secret_key":{"value":"`+settings.SecretMask+`"},"storage.bucket":{"value":"other"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("masked PUT = %d %s", rec.Code, rec.Body.String())
	}
	pt, _ = settings.GetSecret(ctx, f.pool, org, "storage.secret_key")
	if pt != "s3cr3t-value" {
		t.Fatalf("masked re-save clobbered the secret: %q", pt)
	}
	var onlyMask int
	rec = do(t, h, "PUT", "/system", `{"storage.secret_key":{"value":"`+settings.SecretMask+`"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("mask-only PUT = %d %s", rec.Code, rec.Body.String())
	}
	_ = f.pool.QueryRow(ctx, `SELECT count(*) FROM system_settings WHERE organization_id=$1 AND setting_key='storage.secret_key'`, org).Scan(&onlyMask)
	if onlyMask != 1 {
		t.Fatalf("rows = %d", onlyMask)
	}

	// Changing it re-encrypts with a fresh ciphertext.
	rec = do(t, h, "PUT", "/system", `{"storage.secret_key":{"value":"new-value"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d", rec.Code)
	}
	pt, _ = settings.GetSecret(ctx, f.pool, org, "storage.secret_key")
	if pt != "new-value" {
		t.Fatalf("update not applied: %q", pt)
	}

	// Clearing with an empty string reports has_value=false.
	do(t, h, "PUT", "/system", `{"storage.secret_key":{"value":""}}`)
	got, _ = listSettings(t, h)
	if got["storage.secret_key"].HasValue {
		t.Fatal("cleared secret still reports has_value")
	}
}

func TestSecretFlaggedByDatabaseRowIsEncrypted(t *testing.T) {
	f := newSecretFixture(t)
	org := f.newOrg(t)
	h := f.router(org)
	ctx := context.Background()

	// A row an operator pre-flagged is_secret (custom key) is treated as secret too.
	_, err := f.pool.Exec(ctx, `INSERT INTO system_settings (organization_id, setting_key, setting_value, data_type, category, is_secret) VALUES ($1,'integrations.custom_token','""'::jsonb,'string','integrations',TRUE)`, org)
	if err != nil {
		t.Fatal(err)
	}
	if rec := do(t, h, "PUT", "/system", `{"integrations.custom_token":{"value":"tok-123"}}`); rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body.String())
	}
	var stored string
	_ = f.pool.QueryRow(ctx, `SELECT setting_value #>> '{}' FROM system_settings WHERE organization_id=$1 AND setting_key='integrations.custom_token'`, org).Scan(&stored)
	if !crypto.IsEncrypted(stored) {
		t.Fatalf("flagged secret stored in clear: %q", stored)
	}
	if pt, _ := settings.GetSecret(ctx, f.pool, org, "integrations.custom_token"); pt != "tok-123" {
		t.Fatalf("GetSecret = %q", pt)
	}
}

func TestSecretNotVisibleToOtherOrganization(t *testing.T) {
	f := newSecretFixture(t)
	orgA, orgB := f.newOrg(t), f.newOrg(t)
	ctx := context.Background()

	if rec := do(t, f.router(orgA), "PUT", "/system", `{"storage.access_key":{"value":"AKIA-A-ONLY"}}`); rec.Code != http.StatusOK {
		t.Fatalf("PUT = %d", rec.Code)
	}
	got, body := listSettings(t, f.router(orgB))
	if _, ok := got["storage.access_key"]; ok || strings.Contains(body, "AKIA") {
		t.Fatalf("org B sees org A secret: %s", body)
	}
	if _, err := settings.GetSecret(ctx, f.pool, orgB, "storage.access_key"); err != settings.ErrSettingNotFound {
		t.Fatalf("org B GetSecret err = %v, want ErrSettingNotFound", err)
	}
	if pt, err := settings.GetSecret(ctx, f.pool, orgA, "storage.access_key"); err != nil || pt != "AKIA-A-ONLY" {
		t.Fatalf("org A GetSecret = %q, %v", pt, err)
	}
}

func TestSecretWriteFailsClearlyWithoutKey(t *testing.T) {
	f := newSecretFixture(t)
	org := f.newOrg(t)
	settings.SetCipher(nil)
	t.Setenv("APP_KEY", "")
	rec := do(t, f.router(org), "PUT", "/system", `{"storage.secret_key":{"value":"x"}}`)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "SECRETS_UNAVAILABLE") {
		t.Fatalf("PUT without key = %d %s", rec.Code, rec.Body.String())
	}
	var n int
	_ = f.pool.QueryRow(context.Background(), `SELECT count(*) FROM system_settings WHERE organization_id=$1`, org).Scan(&n)
	if n != 0 {
		t.Fatalf("a row was written without a key: %d", n)
	}
	// Non-string secret rejected.
	settings.SetCipher(nil)
	t.Setenv("APP_KEY", "dGVzdGtleXRlc3RrZXl0ZXN0a2V5dGVzdGtleXRlc3Q=")
	rec = do(t, f.router(org), "PUT", "/system", `{"storage.secret_key":{"value":123}}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("non-string secret = %d", rec.Code)
	}
}
