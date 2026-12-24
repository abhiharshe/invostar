package support

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/testdb"
)

func TestPrivateChannelEventsReachOnlyMembers(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	h := NewHandler(pool)
	router := h.Routes()
	user := func(email string) (id uuid.UUID) {
		if err := pool.QueryRow(context.Background(), `INSERT INTO users (organization_id,email,password_hash,full_name,is_active)
			VALUES ($1,$2,'h',$2,TRUE) RETURNING id`, org.ID, email).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	bob, carol := user("bob@ws.local"), user("carol@ws.local")
	connect := func(id uuid.UUID) *wsClient {
		c := &wsClient{orgID: org.ID, userID: id, send: make(chan []byte, 8)}
		h.hub.register(c)
		return c
	}
	bobWS, carolWS := connect(bob), connect(carol)

	create := func(body map[string]any) (int, string) {
		rr := callAsUser(t, router, org.ID, org.UserID, http.MethodPost, "/channels", body)
		var res struct{ Data ChatChannel }
		_ = json.Unmarshal(rr.Body.Bytes(), &res)
		return rr.Code, res.Data.ID.String()
	}
	_, dm := create(map[string]any{"channel_type": "direct", "target_user_id": bob})
	_, public := create(map[string]any{"channel_type": "department", "name": "ops"})

	say := func(channel string) {
		callAsUser(t, router, org.ID, org.UserID, http.MethodPost, "/channels/"+channel+"/messages", map[string]any{"message_text": "hello"})
	}
	say(dm)
	if len(bobWS.send) != 1 || len(carolWS.send) != 0 {
		t.Errorf("direct message: bob got %d, carol got %d; want 1 and 0", len(bobWS.send), len(carolWS.send))
	}
	say(public)
	if len(bobWS.send) != 2 || len(carolWS.send) != 1 {
		t.Errorf("public message: bob got %d, carol got %d; want 2 and 1", len(bobWS.send), len(carolWS.send))
	}

	// A DM is exactly two people.
	if code, _ := create(map[string]any{"channel_type": "direct", "target_user_id": bob, "member_ids": []uuid.UUID{carol}}); code != http.StatusBadRequest {
		t.Errorf("direct with extra members: %d, want 400", code)
	}
	if code, _ := create(map[string]any{"channel_type": "direct", "target_user_id": org.UserID}); code != http.StatusBadRequest {
		t.Errorf("direct with yourself: %d, want 400", code)
	}
}
