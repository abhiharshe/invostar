package support

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/invostar/invostar/pkg/authctx"
)

func TestWebSocketHubBroadcastAndTenantIsolation(t *testing.T) {
	orgA := uuid.New()
	orgB := uuid.New()
	userA := uuid.New()
	userB := uuid.New()

	h := NewHandler(nil, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			org := orgA
			usr := userA
			if r.URL.Query().Get("org") == "b" {
				org = orgB
				usr = userB
			}
			next.ServeHTTP(w, r.WithContext(authctx.WithIdentity(r.Context(), authctx.Identity{
				IsSuperadmin: true, OrganizationID: org, UserID: usr,
			})))
		})
	})

	srv := httptest.NewServer(h.Routes())
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	connA, _, err := websocket.DefaultDialer.Dial(wsURL+"?org=a", nil)
	if err != nil {
		t.Fatalf("dial A: %v", err)
	}
	defer connA.Close()

	connB, _, err := websocket.DefaultDialer.Dial(wsURL+"?org=b", nil)
	if err != nil {
		t.Fatalf("dial B: %v", err)
	}
	defer connB.Close()

	readEv := func(c *websocket.Conn) (WSEvent, error) {
		_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, raw, err := c.ReadMessage()
		if err != nil {
			return WSEvent{}, err
		}
		var ev WSEvent
		err = json.Unmarshal(raw, &ev)
		return ev, err
	}

	// Drain initial online presence event on A.
	ev, err := readEv(connA)
	if err != nil || ev.Type != "user:presence:update" {
		t.Fatalf("expected user:presence:update on A, got %+v err=%v", ev, err)
	}
	// Drain initial online presence event on B.
	if _, err := readEv(connB); err != nil {
		t.Fatalf("expected user:presence:update on B: %v", err)
	}

	// Send typing indicator on A; A should receive it, B should not.
	chID := uuid.New()
	if err := connA.WriteJSON(map[string]any{
		"type":       "chat:typing:indicator",
		"channel_id": chID,
		"is_typing":  true,
	}); err != nil {
		t.Fatalf("write typing: %v", err)
	}

	ev, err = readEv(connA)
	if err != nil || ev.Type != "chat:typing:indicator" {
		t.Fatalf("expected chat:typing:indicator on A, got %+v err=%v", ev, err)
	}

	// Broadcast a ticket:status:changed to orgA; A receives it, B times out.
	tkID := uuid.New()
	h.hub.Broadcast(t.Context(), WSEvent{
		Type:           "ticket:status:changed",
		OrganizationID: orgA,
		TicketID:       &tkID,
		Payload:        map[string]any{"id": tkID, "status": "resolved"},
	})

	ev, err = readEv(connA)
	if err != nil || ev.Type != "ticket:status:changed" {
		t.Fatalf("expected ticket:status:changed on A, got %+v err=%v", ev, err)
	}

	_ = connB.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	if _, _, err := connB.ReadMessage(); err == nil {
		t.Errorf("orgB should not receive orgA events")
	}
}
