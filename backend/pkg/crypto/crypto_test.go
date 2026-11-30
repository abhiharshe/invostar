package crypto

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func testCipher(t *testing.T, fill byte) *Cipher {
	t.Helper()
	c, err := New(bytes.Repeat([]byte{fill}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRoundTrip(t *testing.T) {
	c := testCipher(t, 1)
	for _, in := range []string{"hello", "", "unicode ✓ 日本", strings.Repeat("x", 10000)} {
		enc, err := c.Encrypt(in)
		if err != nil {
			t.Fatal(err)
		}
		if !IsEncrypted(enc) {
			t.Fatalf("missing prefix: %q", enc)
		}
		if in != "" && strings.Contains(enc, in) {
			t.Fatal("ciphertext contains plaintext")
		}
		got, err := c.Decrypt(enc)
		if err != nil || got != in {
			t.Fatalf("round trip %q: got %q err %v", in, got, err)
		}
	}
}

func TestNonceUniqueness(t *testing.T) {
	c := testCipher(t, 1)
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		e, _ := c.Encrypt("same")
		if seen[e] {
			t.Fatal("duplicate ciphertext: nonce reused")
		}
		seen[e] = true
	}
}

func TestTamperDetected(t *testing.T) {
	c := testCipher(t, 1)
	enc, _ := c.Encrypt("secret")
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(enc, Prefix))
	raw[len(raw)-1] ^= 0x01
	if _, err := c.Decrypt(Prefix + base64.StdEncoding.EncodeToString(raw)); err != ErrDecrypt {
		t.Fatalf("want ErrDecrypt, got %v", err)
	}
	if _, err := c.Decrypt(Prefix + "!!notbase64"); err != ErrDecrypt {
		t.Fatalf("want ErrDecrypt, got %v", err)
	}
	if _, err := c.Decrypt(Prefix + "AAAA"); err != ErrDecrypt {
		t.Fatalf("short input: want ErrDecrypt, got %v", err)
	}
}

func TestWrongKeyAndPlain(t *testing.T) {
	a, b := testCipher(t, 1), testCipher(t, 2)
	enc, _ := a.Encrypt("secret")
	if _, err := b.Decrypt(enc); err != ErrDecrypt {
		t.Fatalf("want ErrDecrypt, got %v", err)
	}
	if _, err := a.Decrypt("plain"); err != ErrNotEncrypted {
		t.Fatalf("want ErrNotEncrypted, got %v", err)
	}
	if IsEncrypted("plain") {
		t.Fatal("plain flagged encrypted")
	}
}

func TestFromEnv(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("APP_KEY", "")
	if _, err := FromEnv(); err != ErrKeyMissing {
		t.Fatalf("missing key in development must fail, got %v", err)
	}
	t.Setenv("APP_KEY", base64.StdEncoding.EncodeToString([]byte("short")))
	if _, err := FromEnv(); err != ErrKeyInvalid {
		t.Fatalf("short key: got %v", err)
	}
	t.Setenv("APP_KEY", "%%%not-base64")
	if _, err := FromEnv(); err != ErrKeyInvalid {
		t.Fatalf("bad base64: got %v", err)
	}
	t.Setenv("APP_KEY", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	if _, err := FromEnv(); err != nil {
		t.Fatalf("valid key: %v", err)
	}
}
