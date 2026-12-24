package mailer_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invostar/invostar/internal/testdb"
	"github.com/invostar/invostar/pkg/mailer"
	"github.com/jackc/pgx/v5/pgxpool"
)

type fakeSender struct {
	mu    sync.Mutex
	sent  map[string]int
	fail  atomic.Int32 // number of upcoming sends to fail
	calls atomic.Int32
}

func (f *fakeSender) Send(_ context.Context, m mailer.Message) error {
	f.calls.Add(1)
	if f.fail.Add(-1) >= 0 {
		return errors.New("smtp down")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sent == nil {
		f.sent = map[string]int{}
	}
	f.sent[m.To[0]]++
	return nil
}

type rowState struct {
	status   string
	attempts int
	body     string
	lastErr  *string
}

func state(t *testing.T, pool *pgxpool.Pool, orgID uuid.UUID, to string) rowState {
	t.Helper()
	var s rowState
	if err := pool.QueryRow(context.Background(),
		`SELECT status, attempts, body_text, last_error FROM email_outbox WHERE organization_id=$1 AND to_address=$2`,
		orgID, to).Scan(&s.status, &s.attempts, &s.body, &s.lastErr); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestOutboxSendsOnceAndBlanksBody(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	ctx := context.Background()
	if err := (mailer.PoolQueue{Pool: pool}).Enqueue(ctx, org.ID, "test", mailer.Message{To: []string{"a@x.test"}, Subject: "s", Text: "link-secret"}); err != nil {
		t.Fatal(err)
	}
	fs := &fakeSender{}
	w := mailer.NewWorker(pool, fs, mailer.WorkerConfig{BatchSize: 50})
	if _, err := w.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := w.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	st := state(t, pool, org.ID, "a@x.test")
	if st.status != "sent" || st.attempts != 1 || st.body != "" || fs.sent["a@x.test"] != 1 {
		t.Fatalf("state=%+v sent=%v", st, fs.sent)
	}
}

func TestOutboxRetriesWithBackoffThenFails(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	ctx := context.Background()
	if err := mailer.Enqueue(ctx, pool, org.ID, "test", mailer.Message{To: []string{"r@x.test"}, Subject: "s", Text: "b"}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE email_outbox SET max_attempts=2 WHERE organization_id=$1`, org.ID); err != nil {
		t.Fatal(err)
	}
	fs := &fakeSender{}
	fs.fail.Store(100)
	w := mailer.NewWorker(pool, fs, mailer.WorkerConfig{BaseBackoff: time.Hour, BatchSize: 50})

	if _, err := w.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	st := state(t, pool, org.ID, "r@x.test")
	if st.status != "pending" || st.attempts != 1 || st.lastErr == nil {
		t.Fatalf("after 1st failure: %+v", st)
	}
	// Backed off: an immediate poll must not retry it.
	if n, _ := w.RunOnce(ctx); n != 0 {
		t.Fatalf("claimed %d rows before backoff elapsed", n)
	}
	if _, err := pool.Exec(ctx, `UPDATE email_outbox SET next_attempt_at = NOW() - interval '1 second' WHERE organization_id=$1`, org.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	st = state(t, pool, org.ID, "r@x.test")
	if st.status != "failed" || st.attempts != 2 || st.body != "" {
		t.Fatalf("after final failure: %+v", st)
	}
}

func TestOutboxReclaimsStaleLease(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	ctx := context.Background()
	if err := mailer.Enqueue(ctx, pool, org.ID, "test", mailer.Message{To: []string{"s@x.test"}, Subject: "s", Text: "b"}); err != nil {
		t.Fatal(err)
	}
	// A crashed worker left it 'sending' ten minutes ago.
	if _, err := pool.Exec(ctx, `UPDATE email_outbox SET status='sending', attempts=1, locked_at=NOW()-interval '10 minutes' WHERE organization_id=$1`, org.ID); err != nil {
		t.Fatal(err)
	}
	fs := &fakeSender{}
	if _, err := mailer.NewWorker(pool, fs, mailer.WorkerConfig{}).RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if st := state(t, pool, org.ID, "s@x.test"); st.status != "sent" || st.attempts != 2 {
		t.Fatalf("%+v", st)
	}
}

func TestOutboxConcurrentWorkersSendEachMailOnce(t *testing.T) {
	pool := testdb.NewPool(t)
	org := testdb.NewOrg(t, pool)
	ctx := context.Background()
	const n = 40
	addrs := make([]string, n)
	for i := range addrs {
		addrs[i] = uuid.NewString() + "@x.test"
		if err := mailer.Enqueue(ctx, pool, org.ID, "test", mailer.Message{To: []string{addrs[i]}, Subject: "s", Text: "b"}); err != nil {
			t.Fatal(err)
		}
	}
	fs := &fakeSender{}
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := mailer.NewWorker(pool, fs, mailer.WorkerConfig{BatchSize: 5})
			for {
				c, err := w.RunOnce(ctx)
				if err != nil {
					t.Error(err)
					return
				}
				if c == 0 {
					return
				}
			}
		}()
	}
	wg.Wait()
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if len(fs.sent) != n {
		t.Fatalf("sent to %d addresses, want %d", len(fs.sent), n)
	}
	for a, c := range fs.sent {
		if c != 1 {
			t.Fatalf("%s sent %d times", a, c)
		}
	}
}

func TestWorkerRunStopsOnCancel(t *testing.T) {
	pool := testdb.NewPool(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		mailer.NewWorker(pool, &fakeSender{}, mailer.WorkerConfig{PollInterval: 10 * time.Millisecond}).Run(ctx)
		close(done)
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
}
