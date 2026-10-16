package logger

import (
	"context"
	"io"
	"log/slog"
	"os"
)

type contextKey string

const (
	TraceIDKey contextKey = "trace_id"
	OrgIDKey   contextKey = "org_id"
	UserIDKey  contextKey = "user_id"
)

// ContextHandler wraps an slog.Handler to automatically attach trace and tenant context attributes.
type ContextHandler struct {
	slog.Handler
}

// Handle extracts context keys and injects them into the record before passing to the underlying handler.
func (h *ContextHandler) Handle(ctx context.Context, r slog.Record) error {
	if ctx != nil {
		if traceID, ok := ctx.Value(TraceIDKey).(string); ok && traceID != "" {
			r.AddAttrs(slog.String("trace_id", traceID))
		}
		if orgID, ok := ctx.Value(OrgIDKey).(string); ok && orgID != "" {
			r.AddAttrs(slog.String("org_id", orgID))
		}
		if userID, ok := ctx.Value(UserIDKey).(string); ok && userID != "" {
			r.AddAttrs(slog.String("user_id", userID))
		}
	}
	return h.Handler.Handle(ctx, r)
}

// Config defines options for creating a structured logger.
type Config struct {
	Environment string    // "development", "staging", "production"
	Level       slog.Level
	Output      io.Writer // Defaults to os.Stdout if nil
}

// New creates and configures a structured logger with context propagation.
func New(cfg Config) *slog.Logger {
	out := cfg.Output
	if out == nil {
		out = os.Stdout
	}

	opts := &slog.HandlerOptions{
		Level: cfg.Level,
	}

	var baseHandler slog.Handler
	if cfg.Environment == "development" {
		baseHandler = slog.NewTextHandler(out, opts)
	} else {
		baseHandler = slog.NewJSONHandler(out, opts)
	}

	handler := &ContextHandler{Handler: baseHandler}
	return slog.New(handler)
}

// WithTraceID returns a new context with the provided trace correlation ID.
func WithTraceID(ctx context.Context, traceID string) context.Context {
	return context.WithValue(ctx, TraceIDKey, traceID)
}

// TraceIDFromContext retrieves the trace ID from the context if present.
func TraceIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if traceID, ok := ctx.Value(TraceIDKey).(string); ok {
		return traceID
	}
	return ""
}

// WithAuditAttrs helper to build audit log attribute sets.
func WithAuditAttrs(action, resourceType, resourceID string) []slog.Attr {
	return []slog.Attr{
		slog.Bool("audit", true),
		slog.String("audit_action", action),
		slog.String("audit_resource_type", resourceType),
		slog.String("audit_resource_id", resourceID),
	}
}

