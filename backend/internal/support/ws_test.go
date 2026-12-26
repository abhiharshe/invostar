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

	// The handler registers each client just after the handshake.
	registered := func() bool {
		h.hub.mu.RLock()
		defer h.hub.mu.RUnlock()
		return len(h.hub.clients[orgA]) == 1 && len(h.hub.clients[orgB]) == 1
	}
	for deadline := time.Now().Add(2 * time.Second); !registered(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("clients were not registered")
		}
	}

	// Broadcast a ticket:status:changed to orgA; A receives it, B times out.
	tkID := uuid.New()
	h.hub.Broadcast(t.Context(), WSEvent{
		Type:           "ticket:status:changed",
		OrganizationID: orgA,
		TicketID:       &tkID,
		Payload:        map[string]any{"id": tkID, "status": "resolved"},
	})

	ev, err := readEv(connA)
	if err != nil || ev.Type != "ticket:status:changed" {
		t.Fatalf("expected ticket:status:changed on A, got %+v err=%v", ev, err)
	}

	_ = connB.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	if _, _, err := connB.ReadMessage(); err == nil {
		t.Errorf("orgB should not receive orgA events")
	}
}
