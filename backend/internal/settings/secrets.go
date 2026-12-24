package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/invostar/invostar/pkg/crypto"
)

// SecretMask is what API reads return in place of a stored secret value. Sending it back
// unchanged on update keeps the stored secret.
const SecretMask = "********"

// ErrSecretsUnavailable means APP_KEY is missing or invalid, so secrets cannot be written or read.
var ErrSecretsUnavailable = errors.New("secret storage unavailable: APP_KEY is missing or invalid")

// ErrSettingNotFound is returned by GetSecret/GetValue when the org has no such setting.
var ErrSettingNotFound = errors.New("setting not found")

// ErrSecretNotString is returned when a secret setting is written with a non-string value.
var ErrSecretNotString = errors.New("secret settings must be strings")

// knownSecretKeys are always stored encrypted, even if the row was created without is_secret.
var knownSecretKeys = map[string]bool{
	"storage.access_key": true,
	"storage.secret_key": true,
}

// Querier is the read subset of pgxpool.Pool / pgx.Tx used by the settings helpers.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

var (
	cipherMu  sync.Mutex
	cipherVal *crypto.Cipher
)

// SetCipher overrides the process-wide cipher (tests, or a gateway that loaded the key itself).
// Passing nil makes the next use re-read APP_KEY.
func SetCipher(c *crypto.Cipher) {
	cipherMu.Lock()
	defer cipherMu.Unlock()
	cipherVal = c
}

func appCipher() (*crypto.Cipher, error) {
	cipherMu.Lock()
	defer cipherMu.Unlock()
	if cipherVal != nil {
		return cipherVal, nil
	}
	c, err := crypto.FromEnv()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSecretsUnavailable, err)
	}
	cipherVal = c
	return c, nil
}

// secretKeySet returns the org-level setting keys already flagged is_secret in the database.
func secretKeySet(ctx context.Context, q Querier, orgID uuid.UUID) (map[string]bool, error) {
	rows, err := q.Query(ctx, `
		SELECT setting_key FROM system_settings
		WHERE organization_id = $1 AND branch_id IS NULL AND register_id IS NULL AND is_secret = TRUE
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	set := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		set[k] = true
	}
	return set, rows.Err()
}

// prepareSecretWrite decides how a submitted value is stored. For non-secret keys it returns the
// value unchanged. For secret keys it returns the encrypted JSON string, or keep=true when the
// client echoed the mask (nothing must be written). An empty string clears the secret.
func prepareSecretWrite(secretKeys map[string]bool, key string, raw json.RawMessage) (stored json.RawMessage, isSecret, keep bool, err error) {
	if !secretKeys[key] && !knownSecretKeys[key] {
		return raw, false, false, nil
	}
	var s string
	if jerr := json.Unmarshal(raw, &s); jerr != nil {
		return nil, true, false, ErrSecretNotString
	}
	if s == SecretMask {
		return nil, true, true, nil
	}
	if s == "" {
		return raw, true, false, nil
	}
	c, err := appCipher()
	if err != nil {
		return nil, true, false, err
	}
	enc, err := c.Encrypt(s)
	if err != nil {
		return nil, true, false, err
	}
	out, err := json.Marshal(enc)
	return out, true, false, err
}

// maskSecretValue is applied to list/get responses. It returns the value to expose and whether a
// value is stored.
func maskSecretValue(isSecret bool, value json.RawMessage) (json.RawMessage, bool) {
	if !isSecret {
		return value, true
	}
	var s string
	if json.Unmarshal(value, &s) != nil || s == "" {
		return json.RawMessage(`""`), false
	}
	return json.RawMessage(`"` + SecretMask + `"`), true
}

// GetValue returns the raw JSON of an organization-level setting.
func GetValue(ctx context.Context, q Querier, orgID uuid.UUID, key string) (json.RawMessage, bool, error) {
	var raw json.RawMessage
	var isSecret bool
	err := q.QueryRow(ctx, `
		SELECT setting_value, is_secret FROM system_settings
		WHERE organization_id = $1 AND setting_key = $2 AND branch_id IS NULL AND register_id IS NULL
	`, orgID, key).Scan(&raw, &isSecret)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return raw, isSecret, nil
}

// GetSecret returns the decrypted plaintext of a secret setting for server-side use only.
// A missing setting yields ErrSettingNotFound; an empty stored value yields "".
// Legacy plaintext values (not enc:v1) are returned as stored.
func GetSecret(ctx context.Context, q Querier, orgID uuid.UUID, key string) (string, error) {
	raw, _, err := GetValue(ctx, q, orgID, key)
	if err != nil {
		return "", err
	}
	if raw == nil {
		return "", ErrSettingNotFound
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", ErrSecretNotString
	}
	if !crypto.IsEncrypted(s) {
		return s, nil
	}
	c, err := appCipher()
	if err != nil {
		return "", err
	}
	plain, err := c.Decrypt(s)
	if err != nil {
		return "", fmt.Errorf("decrypt setting %q: %w", key, err)
	}
	return plain, nil
}
