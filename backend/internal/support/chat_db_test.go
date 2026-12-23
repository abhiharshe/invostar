package support

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/authctx"
)

func callAsUser(t *testing.T, router http.Handler, orgID, userID uuid.UUID, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req = req.WithContext(authctx.WithIdentity(req.Context(), authctx.Identity{
		IsSuperadmin: true, OrganizationID: orgID, UserID: userID,
	}))
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	return rr
}

func newOrgUser(t *testing.T, pool interface {
	QueryRow(context.Context, string, ...any) interface{ Scan(...any) error }
}, orgID uuid.UUID, email, fullName string) uuid.UUID {
	t.Helper()
	return uuid.Nil
}

func TestChatChannelsDMsUnreadAndAttachments(t *testing.T) {
	pool := testdb.NewPool(t)
	orgA := testdb.NewOrg(t, pool)
	orgB := testdb.NewOrg(t, pool)
	router := NewHandler(pool).Routes()
	ctx := context.Background()

	var userB, userC uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (organization_id, email, password_hash, full_name, is_active)
		VALUES ($1, 'bob@test.local', 'hash', 'Bob Staff', TRUE)
		RETURNING id
	`, orgA.ID).Scan(&userB); err != nil {
		t.Fatalf("creating userB: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (organization_id, email, password_hash, full_name, is_active)
		VALUES ($1, 'carol@test.local', 'hash', 'Carol Staff', TRUE)
		RETURNING id
	`, orgA.ID).Scan(&userC); err != nil {
		t.Fatalf("creating userC: %v", err)
	}

	// 1. Create a public department channel.
	rr := callAsUser(t, router, orgA.ID, orgA.UserID, http.MethodPost, "/channels", map[string]any{
		"name":         "#warehouse-ops",
		"channel_type": "department",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create dept channel: %d %s", rr.Code, rr.Body.String())
	}

	// 2. Create a 1-on-1 DM between orgA.UserID and userB.
	rr = callAsUser(t, router, orgA.ID, orgA.UserID, http.MethodPost, "/channels", map[string]any{
		"channel_type":   "direct",
		"target_user_id": userB,
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create DM: %d %s", rr.Code, rr.Body.String())
	}
	var dmRes struct {
		Data ChatChannel `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &dmRes)
	dmID := dmRes.Data.ID.String()
	if !dmRes.Data.IsPrivate || dmRes.Data.ChannelType != ChannelDirect {
		t.Fatalf("expected private direct channel, got %+v", dmRes.Data)
	}

	// Calling CreateChannel again for the same DM pair reuses the existing channel (200).
	rr = callAsUser(t, router, orgA.ID, userB, http.MethodPost, "/channels", map[string]any{
		"channel_type":   "direct",
		"target_user_id": orgA.UserID,
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("reuse DM: want 200, got %d %s", rr.Code, rr.Body.String())
	}

	// 3. Carol (3rd user) cannot see or read the private DM.
	rr = callAsUser(t, router, orgA.ID, userC, http.MethodGet, "/channels", nil)
	var carolChannels struct {
		Data []ChatChannel `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &carolChannels)
	if len(carolChannels.Data) != 1 || carolChannels.Data[0].Name != "#warehouse-ops" {
		t.Errorf("carol should only see public channel, got %+v", carolChannels.Data)
	}
	if rr := callAsUser(t, router, orgA.ID, userC, http.MethodGet, "/channels/"+dmID+"/messages", nil); rr.Code != http.StatusNotFound {
		t.Errorf("carol reading private DM: want 404, got %d", rr.Code)
	}

	// 4. Cross-tenant user cannot read the DM.
	if rr := callAsUser(t, router, orgB.ID, orgB.UserID, http.MethodGet, "/channels/"+dmID+"/messages", nil); rr.Code != http.StatusNotFound {
		t.Errorf("cross-tenant DM read: want 404, got %d", rr.Code)
	}

	// 5. User B sends a message with attachments to the DM.
	rr = callAsUser(t, router, orgA.ID, userB, http.MethodPost, "/channels/"+dmID+"/messages", map[string]any{
		"message_text": "Please check attached invoice",
		"attachments": []map[string]any{
			{"name": "inv-100.pdf", "url": "https://cdn.example.com/inv-100.pdf", "mime_type": "application/pdf", "size_bytes": 2048},
		},
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("send DM message: %d %s", rr.Code, rr.Body.String())
	}

	// 6. User A sees unread_count == 1 on the DM; after MarkChannelRead, unread_count == 0.
	rr = callAsUser(t, router, orgA.ID, orgA.UserID, http.MethodGet, "/channels", nil)
	var aChannels struct {
		Data []ChatChannel `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &aChannels)
	var foundDM *ChatChannel
	for i := range aChannels.Data {
		if aChannels.Data[i].ID.String() == dmID {
			foundDM = &aChannels.Data[i]
		}
	}
	if foundDM == nil || foundDM.UnreadCount != 1 {
		t.Fatalf("expected DM unread_count=1 for user A, got %+v", foundDM)
	}

	if rr := callAsUser(t, router, orgA.ID, orgA.UserID, http.MethodPost, "/channels/"+dmID+"/read", nil); rr.Code != http.StatusOK {
		t.Fatalf("mark channel read: %d %s", rr.Code, rr.Body.String())
	}

	rr = callAsUser(t, router, orgA.ID, orgA.UserID, http.MethodGet, "/channels", nil)
	_ = json.Unmarshal(rr.Body.Bytes(), &aChannels)
	for i := range aChannels.Data {
		if aChannels.Data[i].ID.String() == dmID && aChannels.Data[i].UnreadCount != 0 {
			t.Errorf("expected DM unread_count=0 after read, got %d", aChannels.Data[i].UnreadCount)
		}
	}

	// 7. Verify attachments persisted and returned by GetChannelMessages.
	rr = callAsUser(t, router, orgA.ID, orgA.UserID, http.MethodGet, "/channels/"+dmID+"/messages", nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("get DM messages: %d %s", rr.Code, rr.Body.String())
	}
	var msgs struct {
		Data []ChatMessage `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &msgs)
	if len(msgs.Data) != 1 || len(msgs.Data[0].Attachments) != 1 || msgs.Data[0].Attachments[0].Name != "inv-100.pdf" {
		t.Errorf("expected 1 message with attachment, got %+v", msgs.Data)
	}

	// 8. Transaction thread reuse: two calls with same (reference_type, reference_id) return the same channel.
	invID := uuid.New()
	rr = callAsUser(t, router, orgA.ID, orgA.UserID, http.MethodPost, "/channels", map[string]any{
		"channel_type":   "transaction",
		"reference_type": "invoice",
		"reference_id":   invID,
		"name":           "Thread: INV-100",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("create transaction thread: %d %s", rr.Code, rr.Body.String())
	}
	var txCh1 struct {
		Data ChatChannel `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &txCh1)

	rr = callAsUser(t, router, orgA.ID, userB, http.MethodPost, "/channels", map[string]any{
		"channel_type":   "transaction",
		"reference_type": "invoice",
		"reference_id":   invID,
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("reuse transaction thread: want 200, got %d %s", rr.Code, rr.Body.String())
	}
	var txCh2 struct {
		Data ChatChannel `json:"data"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &txCh2)
	if txCh2.Data.ID != txCh1.Data.ID {
		t.Errorf("expected reused thread ID %s, got %s", txCh1.Data.ID, txCh2.Data.ID)
	}
}
