package mailer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Outbox statuses.
const (
	StatusPending = "pending"
	StatusSending = "sending"
	StatusSent    = "sent"
	StatusFailed  = "failed"
)

// Queue is what request handlers depend on, so they can be tested with a fake.
type Queue interface {
	Enqueue(ctx context.Context, orgID uuid.UUID, kind string, msg Message) error
}

// Execer is satisfied by *pgxpool.Pool and pgx.Tx, so a mail can be queued inside the
// caller's transaction.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Enqueue inserts one outbox row per recipient. It never sends.
func Enqueue(ctx context.Context, q Execer, orgID uuid.UUID, kind string, msg Message) error {
	if orgID == uuid.Nil {
		return errors.New("mailer: organization id is required")
	}
	if len(msg.To) == 0 {
		return errors.New("mailer: no recipients")
	}
	for _, to := range msg.To {
		if _, err := q.Exec(ctx, `
			INSERT INTO email_outbox (organization_id, kind, to_address, subject, body_text, body_html)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			orgID, kind, strings.TrimSpace(to), msg.Subject, msg.Text, msg.HTML); err != nil {
			return fmt.Errorf("mailer: enqueue: %w", err)
		}
	}
	return nil
}

// PoolQueue is a Queue backed by a pool.
type PoolQueue struct{ Pool *pgxpool.Pool }

// Enqueue implements Queue.
func (p PoolQueue) Enqueue(ctx context.Context, orgID uuid.UUID, kind string, msg Message) error {
	return Enqueue(ctx, p.Pool, orgID, kind, msg)
}

// WorkerConfig tunes the outbox worker. Zero values take the defaults.
type WorkerConfig struct {
	PollInterval time.Duration // default 5s
	BatchSize    int           // default 10
	Lease        time.Duration // a 'sending' row older than this is reclaimed; default 5m
	BaseBackoff  time.Duration // first retry delay; default 30s, doubling, capped at 1h
	SendTimeout  time.Duration // per message; default 30s
}

func (c *WorkerConfig) defaults() {
	if c.PollInterval <= 0 {
		c.PollInterval = 5 * time.Second
	}
	if c.BatchSize <= 0 {
		c.BatchSize = 10
	}
	if c.Lease <= 0 {
		c.Lease = 5 * time.Minute
	}
	if c.BaseBackoff <= 0 {
		c.BaseBackoff = 30 * time.Second
	}
	if c.SendTimeout <= 0 {
		c.SendTimeout = 30 * time.Second
	}
}

// Worker drains email_outbox. Run several (or several gateways): claims use SKIP LOCKED.
type Worker struct {
	pool   *pgxpool.Pool
	sender Sender
	cfg    WorkerConfig
}

// NewWorker builds a Worker.
func NewWorker(pool *pgxpool.Pool, sender Sender, cfg WorkerConfig) *Worker {
	cfg.defaults()
	return &Worker{pool: pool, sender: sender, cfg: cfg}
}

type job struct {
	id          uuid.UUID
	to          string
	subject     string
	text, html  string
	attempts    int
	maxAttempts int
}

// Run polls until ctx is cancelled. A batch in flight when ctx is cancelled is finished
// (sends use their own timeout), so shutdown never strands a row in 'sending' for long.
func (w *Worker) Run(ctx context.Context) {
	t := time.NewTicker(w.cfg.PollInterval)
	defer t.Stop()
	for {
		for ctx.Err() == nil {
			n, err := w.RunOnce(ctx)
			if err != nil {
				slog.Error("mailer: outbox poll failed", slog.String("error", err.Error()))
				break
			}
			if n < w.cfg.BatchSize {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// RunOnce claims and processes up to one batch and returns how many rows it claimed.
func (w *Worker) RunOnce(ctx context.Context) (int, error) {
	jobs, err := w.claim(ctx)
	if err != nil {
		return 0, err
	}
	for _, j := range jobs {
		w.process(j)
	}
	return len(jobs), nil
}

// claim atomically moves due rows to 'sending' and bumps their attempt counter.
func (w *Worker) claim(ctx context.Context) ([]job, error) {
	rows, err := w.pool.Query(ctx, `
		UPDATE email_outbox SET status = 'sending', locked_at = NOW(), attempts = attempts + 1
		WHERE id IN (
			SELECT id FROM email_outbox
			WHERE (status = 'pending' AND next_attempt_at <= NOW())
			   OR (status = 'sending' AND locked_at < NOW() - make_interval(secs => $2))
			ORDER BY next_attempt_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		RETURNING id, to_address, subject, body_text, body_html, attempts, max_attempts`,
		w.cfg.BatchSize, w.cfg.Lease.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.id, &j.to, &j.subject, &j.text, &j.html, &j.attempts, &j.maxAttempts); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (w *Worker) backoff(attempts int) time.Duration {
	d := w.cfg.BaseBackoff
	for i := 1; i < attempts && d < time.Hour; i++ {
		d *= 2
	}
	if d > time.Hour {
		d = time.Hour
	}
	return d
}

func (w *Worker) process(j job) {
	// Detached from the run context on purpose: finish what was claimed during shutdown.
	sendCtx, cancel := context.WithTimeout(context.Background(), w.cfg.SendTimeout)
	defer cancel()
	sendErr := w.sender.Send(sendCtx, Message{To: []string{j.to}, Subject: j.subject, Text: j.text, HTML: j.html})

	dbCtx, dbCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer dbCancel()
	var err error
	switch {
	case sendErr == nil:
		// Blank the body: it may hold a one-time reset link.
		_, err = w.pool.Exec(dbCtx, `
			UPDATE email_outbox SET status = 'sent', sent_at = NOW(), locked_at = NULL, last_error = NULL,
			       body_text = '', body_html = '' WHERE id = $1`, j.id)
	case j.attempts >= j.maxAttempts:
		_, err = w.pool.Exec(dbCtx, `
			UPDATE email_outbox SET status = 'failed', locked_at = NULL, last_error = $2,
			       body_text = '', body_html = '' WHERE id = $1`, j.id, truncate(sendErr.Error(), 500))
		slog.Error("mailer: giving up on email", slog.String("id", j.id.String()), slog.String("error", sendErr.Error()))
	default:
		next := time.Now().Add(w.backoff(j.attempts))
		_, err = w.pool.Exec(dbCtx, `
			UPDATE email_outbox SET status = 'pending', locked_at = NULL, last_error = $2, next_attempt_at = $3
			WHERE id = $1`, j.id, truncate(sendErr.Error(), 500), next)
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		slog.Error("mailer: updating outbox row failed", slog.String("id", j.id.String()), slog.String("error", err.Error()))
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
