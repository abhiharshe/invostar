package logger_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/invostar/invostar/pkg/logger"
)

func TestLoggerContextPropagation(t *testing.T) {
	buf := new(bytes.Buffer)
	log := logger.New(logger.Config{
		Environment: "production",
		Level:       slog.LevelInfo,
		Output:      buf,
	})

	ctx := context.Background()
	ctx = logger.WithTraceID(ctx, "req-xyz-1234")
	ctx = context.WithValue(ctx, logger.OrgIDKey, "org-uuid-001")
	ctx = context.WithValue(ctx, logger.UserIDKey, "user-uuid-999")

	log.InfoContext(ctx, "cashier opened session", slog.String("register_code", "REG-01"))

	out := buf.String()
	if !strings.Contains(out, "req-xyz-1234") {
		t.Fatalf("expected trace_id in log output, got: %s", out)
	}
	if !strings.Contains(out, "org-uuid-001") {
		t.Fatalf("expected org_id in log output, got: %s", out)
	}
	if !strings.Contains(out, "user-uuid-999") {
		t.Fatalf("expected user_id in log output, got: %s", out)
	}

	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("expected valid JSON log format: %v", err)
	}
	if parsed["msg"] != "cashier opened session" {
		t.Errorf("expected msg 'cashier opened session', got '%v'", parsed["msg"])
	}
}

func TestLoggerDevelopmentFormat(t *testing.T) {
	buf := new(bytes.Buffer)
	log := logger.New(logger.Config{
		Environment: "development",
		Level:       slog.LevelDebug,
		Output:      buf,
	})

	ctx := logger.WithTraceID(context.Background(), "dev-trace-1")
	log.DebugContext(ctx, "testing dev text format")

	out := buf.String()
	if !strings.Contains(out, "dev-trace-1") {
		t.Errorf("expected trace_id in dev log, got: %s", out)
	}
	if !strings.Contains(out, "level=DEBUG") {
		t.Errorf("expected level=DEBUG in text format, got: %s", out)
	}
}

func TestTraceIDFromContext(t *testing.T) {
	ctx := context.Background()
	if got := logger.TraceIDFromContext(ctx); got != "" {
		t.Errorf("expected empty trace id, got %s", got)
	}

	ctx = logger.WithTraceID(ctx, "test-id-123")
	if got := logger.TraceIDFromContext(ctx); got != "test-id-123" {
		t.Errorf("expected 'test-id-123', got '%s'", got)
	}
}

func TestWithAuditAttrs(t *testing.T) {
	attrs := logger.WithAuditAttrs("void_item", "pos_order_item", "item-123")
	if len(attrs) != 4 {
		t.Fatalf("expected 4 attrs, got %d", len(attrs))
	}
	if attrs[0].Key != "audit" || attrs[0].Value.Bool() != true {
		t.Errorf("expected audit=true")
	}
}

