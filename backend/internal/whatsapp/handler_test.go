package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/pkg/authctx"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestWhatsAppHandlerMock(t *testing.T) {
	h := NewHandler(nil)
	router := h.Routes()

	// 1. Get templates
	reqTpl := httptest.NewRequest(http.MethodGet, "/templates", nil)
	rrTpl := httptest.NewRecorder()
	router.ServeHTTP(rrTpl, reqTpl)
	if rrTpl.Code != http.StatusOK {
		t.Errorf("expected 200 OK for templates, got %d", rrTpl.Code)
	}

	// 2. Get messages
	reqMsgs := httptest.NewRequest(http.MethodGet, "/messages", nil)
	rrMsgs := httptest.NewRecorder()
	router.ServeHTTP(rrMsgs, reqMsgs)
	if rrMsgs.Code != http.StatusOK {
		t.Errorf("expected 200 OK for messages, got %d", rrMsgs.Code)
	}

	// 3. Send message
	sendReq := SendMessageRequest{
		RecipientPhone: "+15551234567",
		CustomText:     "Test message delivery",
	}
	body, _ := json.Marshal(sendReq)
	reqSend := httptest.NewRequest(http.MethodPost, "/send", bytes.NewReader(body))
	rrSend := httptest.NewRecorder()
	router.ServeHTTP(rrSend, reqSend)
	if rrSend.Code != http.StatusCreated {
		t.Errorf("expected 201 Created for send, got %d: %s", rrSend.Code, rrSend.Body.String())
	}

	// 4. Verify Webhook GET
	reqVerify := httptest.NewRequest(http.MethodGet, "/webhook?hub.mode=subscribe&hub.verify_token=invostar_wa_verify_secret_2026&hub.challenge=test_chall_123", nil)
	rrVerify := httptest.NewRecorder()
	router.ServeHTTP(rrVerify, reqVerify)
	if rrVerify.Code != http.StatusOK || rrVerify.Body.String() != "test_chall_123" {
		t.Errorf("expected 200 OK challenge match, got %d: %s", rrVerify.Code, rrVerify.Body.String())
	}
}

func TestWhatsAppPostgresIntegration(t *testing.T) {
	connStr := os.Getenv("DATABASE_URL")
	if connStr == "" {
		connStr = "postgres://ninethree:@localhost:5432/db_invostar?sslmode=disable"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		t.Skipf("skipping Postgres integration test: pool error: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		t.Skipf("skipping Postgres integration test: ping failed: %v", err)
	}

	var orgID uuid.UUID
	err = pool.QueryRow(ctx, "SELECT id FROM organizations LIMIT 1").Scan(&orgID)
	if err != nil {
		t.Skipf("skipping Postgres integration test: no organizations found: %v", err)
	}

	h := NewHandler(pool)
	router := h.Routes()

	testAuth := authctx.Identity{
		OrganizationID: orgID,
		UserID:         uuid.New(),
	}

	// 1. Send outbound message
	sendReq := SendMessageRequest{
		RecipientPhone: "+15559876543",
		CustomText:     "Integration test message via PostgreSQL",
	}
	body, _ := json.Marshal(sendReq)
	reqSend := httptest.NewRequest(http.MethodPost, "/send", bytes.NewReader(body))
	reqSend = reqSend.WithContext(authctx.WithIdentity(reqSend.Context(), testAuth))
	rrSend := httptest.NewRecorder()
	router.ServeHTTP(rrSend, reqSend)

	if rrSend.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created from send, got %d: %s", rrSend.Code, rrSend.Body.String())
	}

	var resp struct {
		Success bool            `json:"success"`
		Data    WhatsAppMessage `json:"data"`
	}
	_ = json.Unmarshal(rrSend.Body.Bytes(), &resp)
	created := resp.Data

	// 2. Query messages
	reqGet := httptest.NewRequest(http.MethodGet, "/messages", nil)
	reqGet = reqGet.WithContext(authctx.WithIdentity(reqGet.Context(), testAuth))
	rrGet := httptest.NewRecorder()
	router.ServeHTTP(rrGet, reqGet)

	if rrGet.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from get messages, got %d: %s", rrGet.Code, rrGet.Body.String())
	}

	// Verify persistence in DB
	var dbCount int
	err = pool.QueryRow(ctx, "SELECT COUNT(*) FROM whatsapp_messages WHERE id = $1 AND organization_id = $2", created.ID, orgID).Scan(&dbCount)
	if err != nil || dbCount != 1 {
		t.Fatalf("expected message to be stored in PostgreSQL, got count %d, err: %v", dbCount, err)
	}
}
