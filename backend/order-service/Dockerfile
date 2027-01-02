# ============================================================
# Order Service — Multi-Stage Dockerfile (Hardened)
# ============================================================

# Stage 1: Builder
FROM mirror.gcr.io/golang:1.26.12-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /app/order-service

# Copy dependency files first
COPY order-service/go.mod order-service/go.sum ./
# Shared local modules are checked-in source (no ziphash); copied from the
# backend-root build context the service `replace` directives point at.
COPY pkg/logger /app/pkg/logger
COPY pkg/sentry /app/pkg/sentry
# pkg/testdb is required by the test fixtures and recorded in go.mod, so the
# replace target must exist before `go mod download` resolves the module graph.
COPY pkg/testdb /app/pkg/testdb
# Scenario tests use pkg/actors; the replace target must exist for module graph resolution.
COPY pkg/actors /app/pkg/actors
RUN go mod download

# Copy source
COPY order-service/ .

# Build
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build \
    -ldflags="-s -w -extldflags '-static'" \
    -trimpath \
    -o /bin/order-service \
    ./cmd/api

# Stage 2: Final
FROM mirror.gcr.io/alpine:3.22

# Security patch: upgrade all packages to get latest CVE fixes (CVE-2025-4544 libcrypto)
RUN apk upgrade --no-cache

RUN apk --no-cache add ca-certificates tzdata && \
    addgroup -S appgroup && \
    adduser -S appuser -G appgroup && \
    mkdir -p /app && chown appuser:appgroup /app

WORKDIR /app

# Copy binary from builder
COPY --from=builder /bin/order-service ./order-service

# Set proper permissions
RUN chmod 755 ./order-service

# Run as non-root
USER appuser

# Expose port
EXPOSE 8083

# Health check
HEALTHCHECK --interval=10s --timeout=5s --start-period=15s --retries=3 \
    CMD wget -qO- http://localhost:8083/health || exit 1

ENTRYPOINT ["./order-service"]
