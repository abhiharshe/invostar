package auth_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/auth"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/jwt"
	"github.com/invostar/invostar/pkg/mailer"
)

type fakeQueue struct {
	mu   sync.Mutex
	msgs []mailer.Message
	orgs []uuid.UUID
}

func (f *fakeQueue) Enqueue(_ context.Context, orgID uuid.UUID, _ string, m mailer.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.msgs = append(f.msgs, m)
	f.orgs = append(f.orgs, orgID)
	return nil
}

func TestForgotPasswordQueuesMailWithoutRevealingAccount(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool) // creates user cashier+<code>@test.local
	known := strings.ToLower("cashier+" + org.Code + "@test.local")

	q := &fakeQueue{}
	h := auth.NewHandler(pool, nil, jwt.New(jwt.Config{Secret: "test-secret-at-least-32-characters-long!", AccessTTL: time.Minute})).
		WithMailer(q, "https://app.example.com/")
	router := h.Routes()

	post := func(email string) (int, string) {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("POST", "/forgot-password", bytes.NewBufferString(`{"email":"`+email+`"}`)))
		return rec.Code, rec.Body.String()
	}

	codeKnown, bodyKnown := post(strings.ToUpper(known)) // lookup is case-insensitive
	codeUnknown, bodyUnknown := post("nobody-" + uuid.NewString() + "@test.local")

	if codeKnown != http.StatusOK || codeUnknown != http.StatusOK {
		t.Fatalf("status known=%d unknown=%d", codeKnown, codeUnknown)
	}
	if bodyKnown != bodyUnknown {
		t.Fatalf("responses differ:\nknown:   %s\nunknown: %s", bodyKnown, bodyUnknown)
	}
	if strings.Contains(bodyKnown, "token") {
		t.Fatalf("response leaks a token: %s", bodyKnown)
	}
	if len(q.msgs) != 1 {
		t.Fatalf("queued %d mails, want exactly 1", len(q.msgs))
	}
	m := q.msgs[0]
	if q.orgs[0] != org.ID || len(m.To) != 1 || m.To[0] != known {
		t.Fatalf("wrong mail: org=%v want %v to=%q want %q", q.orgs[0], org.ID, m.To, known)
	}
	if !strings.Contains(m.Text, "https://app.example.com/reset-password?token=") {
		t.Fatalf("mail lacks reset link: %s", m.Text)
	}
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM password_resets WHERE organization_id=$1`, org.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("password_resets rows=%d err=%v", n, err)
	}
	// A wrong organization code must not match the account.
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("POST", "/forgot-password", bytes.NewBufferString(`{"email":"`+known+`","organization_code":"NOPE-XX"}`)))
	if rec.Code != http.StatusOK || len(q.msgs) != 1 {
		t.Fatalf("wrong org code: status=%d queued=%d", rec.Code, len(q.msgs))
	}
}
