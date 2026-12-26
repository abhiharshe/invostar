# ==============================================================================
# Invostar Backend — Multi-Stage Production Dockerfile
# ==============================================================================

# Build Stage
FROM golang:alpine AS builder

# Install build dependencies
RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /src

# Cache dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy backend source code
COPY . .

# Compile Gateway binary with optimizations and stripped debug info
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-w -s" \
    -o /app/bin/gateway ./cmd/gateway

# Compile Seed tool
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-w -s" \
    -o /app/bin/seed ./cmd/seed

# Compile Migrate tool
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-w -s" \
    -o /app/bin/migrate ./cmd/migrate

# Compile CLI tool
RUN CGO_ENABLED=0 GOOS=linux go build \
    -ldflags="-w -s" \
    -o /app/bin/invostar-cli ./cmd/invostar-cli

# ==============================================================================
# Final Minimal Runtime Stage
# ==============================================================================
FROM alpine:3.23

# Install runtime dependencies (curl is required for docker healthchecks; pg_dump takes the
# database backup and must be at least as new as the PostgreSQL server)
RUN apk add --no-cache ca-certificates tzdata curl bash postgresql18-client

# Create non-root unprivileged service user
RUN addgroup -g 10001 -S invostar && \
    adduser -u 10001 -S invostar -G invostar

WORKDIR /app

# Copy binaries and migration scripts
COPY --from=builder /app/bin/ /app/bin/
COPY --from=builder /src/migrations /app/migrations
COPY --from=builder /src/seeds /app/seeds

# Set ownership to unprivileged user
RUN chown -R invostar:invostar /app

USER invostar:invostar

EXPOSE 8080

HEALTHCHECK --interval=10s --timeout=5s --retries=3 --start-period=5s \
    CMD curl -f http://localhost:8080/health || exit 1

ENTRYPOINT ["/app/bin/gateway"]
