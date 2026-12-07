package whatsapp

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/testdb"
)

// The webhook endpoint is public. These tests prove an inbound message is attributed only to the
// organization that owns the WhatsApp number it was addressed to, never to a default tenant.

func webhookPayload(phoneNumberID, waMessageID, text string) []byte {
	body := map[string]any{
		"object": "whatsapp_business_account",
		"entry": []any{map[string]any{
			"id": "waba",
			"changes": []any{map[string]any{
				"field": "messages",
				"value": map[string]any{
					"messaging_product": "whatsapp",
					"metadata":          map[string]any{"phone_number_id": phoneNumberID, "display_phone_number": "+15550001111"},
					"messages": []any{map[string]any{
						"from": "15559990000", "id": waMessageID, "timestamp": "1700000000",
						"text": map[string]any{"body": text},
					}},
				},
			}},
		}},
	}
	b, _ := json.Marshal(body)
	return b
}

func TestWebhookAttributesMessagesToTheChannelOwner(t *testing.T) {
	pool := testdb.NewPool(t)
	ctx := context.Background()
	orgA := testdb.NewOrg(t, pool)
	orgB := testdb.NewOrg(t, pool)
	h := NewHandler(pool)
	router := h.Routes()

	addChannel := func(org testdb.Org, phoneNumberID string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `
			INSERT INTO whatsapp_channels (organization_id, branch_id, phone_number_id, waba_id, display_phone, access_token)
			VALUES ($1, $2, $3, 'waba', '+15550001111', 'token')`, org.ID, org.BranchID, phoneNumberID); err != nil {
			t.Fatal(err)
		}
	}
	post := func(payload []byte) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewReader(payload)))
		return rr
	}
	stored := func(waID string) (count int, owner uuid.UUID) {
		_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM whatsapp_messages WHERE wa_message_id = $1`, waID).Scan(&count)
		if count == 1 {
			_ = pool.QueryRow(ctx, `SELECT organization_id FROM whatsapp_messages WHERE wa_message_id = $1`, waID).Scan(&owner)
		}
		return
	}
	cleanup := func(waIDs ...string) {
		t.Cleanup(func() {
			for _, id := range waIDs {
				_, _ = pool.Exec(ctx, `DELETE FROM whatsapp_messages WHERE wa_message_id = $1`, id)
			}
		})
	}

	numA, numB, unknown := uuid.NewString(), uuid.NewString(), uuid.NewString()
	addChannel(orgA, numA)
	addChannel(orgB, numB)

	// Migration 000013 enforces unique active phone_number_id across tenants.
	if _, err := pool.Exec(ctx, `
		INSERT INTO whatsapp_channels (organization_id, branch_id, phone_number_id, waba_id, display_phone, access_token)
		VALUES ($1, $2, $3, 'waba', '+15550001111', 'token')`, orgB.ID, orgB.BranchID, numA); err == nil {
		t.Fatal("expected unique index violation when claiming an already-active phone_number_id")
	}

	idA, idB, idUnknown := "wamid."+uuid.NewString(), "wamid."+uuid.NewString(), "wamid."+uuid.NewString()
	cleanup(idA, idB, idUnknown)

	if rr := post(webhookPayload(numA, idA, "for A")); rr.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rr.Code, rr.Body.String())
	}
	if n, owner := stored(idA); n != 1 || owner != orgA.ID {
		t.Fatalf("message to A's number: stored=%d owner=%s, want 1 owned by A", n, owner)
	}
	var branch *uuid.UUID
	_ = pool.QueryRow(ctx, `SELECT branch_id FROM whatsapp_messages WHERE wa_message_id = $1`, idA).Scan(&branch)
	if branch == nil || *branch != orgA.BranchID {
		t.Fatalf("branch = %v, want the channel's branch", branch)
	}

	post(webhookPayload(numB, idB, "for B"))
	if n, owner := stored(idB); n != 1 || owner != orgB.ID {
		t.Fatalf("message to B's number: stored=%d owner=%s, want 1 owned by B", n, owner)
	}

	// Unknown numbers are acknowledged (Meta must not retry) but stored nowhere.
	if rr := post(webhookPayload(unknown, idUnknown, "unknown")); rr.Code != http.StatusOK {
		t.Fatalf("unknown number: status %d, want 200", rr.Code)
	}
	if n, _ := stored(idUnknown); n != 0 {
		t.Fatalf("unknown number: message was stored, want it dropped")
	}
}

func TestWebhookWithoutDatabaseStoresNothing(t *testing.T) {
	h := NewHandler(nil)
	rr := httptest.NewRecorder()
	h.Routes().ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewReader(webhookPayload("1", "wamid.x", "hi"))))
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", rr.Code)
	}
	for _, m := range h.messages {
		if m.WAMessageID == "wamid.x" {
			t.Fatal("anonymous webhook message was attributed to a tenant")
		}
	}
}

func TestProtectedRoutesRejectAnonymousRequests(t *testing.T) {
	router := NewHandler(nil).Routes()
	for _, tc := range []struct{ method, path string }{{http.MethodGet, "/templates"}, {http.MethodGet, "/messages"}, {http.MethodPost, "/send"}} {
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, httptest.NewRequest(tc.method, tc.path, bytes.NewReader([]byte("{}"))))
		if rr.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status %d, want 401", tc.method, tc.path, rr.Code)
		}
	}
}

func TestWebhookSignatureVerification(t *testing.T) {
	const secret = "meta-test-secret"
	router := NewHandler(nil).WithAppSecret(secret).Routes()
	payload := webhookPayload("1", "wamid.sig", "hello")

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	validSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	for _, tc := range []struct {
		name   string
		header string
		want   int
	}{
		{"missing signature", "", http.StatusUnauthorized},
		{"wrong signature", "sha256=deadbeef", http.StatusUnauthorized},
		{"valid signature", validSig, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewReader(payload))
			if tc.header != "" {
				req.Header.Set("X-Hub-Signature-256", tc.header)
			}
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, req)
			if rr.Code != tc.want {
				t.Fatalf("got %d, want %d: %s", rr.Code, tc.want, rr.Body.String())
			}
		})
	}
}
