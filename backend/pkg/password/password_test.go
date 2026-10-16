package password_test

import (
	"strings"
	"testing"

	"github.com/invostar/invostar/pkg/password"
)

func TestValidateStrength(t *testing.T) {
	tests := []struct {
		name     string
		password string
		wantErr  error
	}{
		{"Too short", "short", password.ErrPasswordTooShort},
		{"Too long", strings.Repeat("a", 129), password.ErrPasswordTooLong},
		{"Common weak password", "password123", nil}, // length check
		{"Exact weak match", "password", password.ErrPasswordTooWeak},
		{"Exact weak sequence", "12345678", password.ErrPasswordTooWeak},
		{"Strong password", "Invostar@Dev#2026_Secure!", nil},
		{"Passphrase with spaces", "correct horse battery staple 2026", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := password.ValidateStrength(tt.password)
			if tt.wantErr != nil && err != tt.wantErr {
				t.Errorf("ValidateStrength(%s) expected %v, got %v", tt.password, tt.wantErr, err)
			}
			if tt.wantErr == nil && err != nil {
				t.Errorf("ValidateStrength(%s) unexpected error: %v", tt.password, err)
			}
		})
	}
}

func TestArgon2idHashAndVerify(t *testing.T) {
	raw := "SecureCashierPass!2026"

	// Use fast test parameters to speed up test execution
	testParams := &password.Params{
		Memory:      16 * 1024,
		Iterations:  1,
		Parallelism: 2,
		SaltLength:  16,
		KeyLength:   32,
	}

	hash, err := password.Hash(raw, testParams)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("expected $argon2id$ prefix, got: %s", hash)
	}

	// Verify valid password
	valid, err := password.Verify(raw, hash)
	if err != nil {
		t.Fatalf("unexpected verification error: %v", err)
	}
	if !valid {
		t.Errorf("expected password verification to succeed")
	}

	// Verify invalid password
	invalid, err := password.Verify("WrongPassword!2026", hash)
	if err != nil {
		t.Fatalf("unexpected verification error: %v", err)
	}
	if invalid {
		t.Errorf("expected verification of wrong password to fail")
	}
}

func TestVerifyInvalidHashFormat(t *testing.T) {
	_, err := password.Verify("password", "invalid-hash-string")
	if err != password.ErrInvalidHash {
		t.Errorf("expected ErrInvalidHash, got: %v", err)
	}
}

