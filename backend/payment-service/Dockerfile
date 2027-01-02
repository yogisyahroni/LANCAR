# ============================================================
# Payment Service — Multi-Stage Dockerfile (Hardened)
# ============================================================

# Stage 1: Builder
FROM mirror.gcr.io/golang:1.26.12-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /app/payment-service

# Copy dependency files first (better layer caching)
COPY payment-service/go.mod payment-service/go.sum ./
# Shared local modules are checked-in source (no ziphash); copied from the
# backend-root build context the service `replace` directives point at.
COPY pkg/logger /app/pkg/logger
COPY pkg/sentry /app/pkg/sentry
COPY pkg/resilience /app/pkg/resilience
# Scenario tests use pkg/actors; the replace target must exist for module graph resolution.
COPY pkg/actors /app/pkg/actors
RUN go mod download

# Copy source
COPY payment-service/ .

# Build: CGO disabled, stripped binary (-s -w = no debug info, smaller size)
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build \
    -ldflags="-s -w -extldflags '-static'" \
    -trimpath \
    -o /bin/payment-service \
    ./cmd/api/main.go

# Stage 2: Final (minimal attack surface)
FROM mirror.gcr.io/alpine:3.22

# Security patch: upgrade all packages to get latest CVE fixes (CVE-2025-4544 libcrypto)
RUN apk upgrade --no-cache

# Security: add ca-certs + timezone data
RUN apk --no-cache add ca-certificates tzdata && \
    # Create non-root user
    addgroup -S appgroup && \
    adduser -S appuser -G appgroup && \
    # Create app directory
    mkdir -p /app && chown appuser:appgroup /app

WORKDIR /app

# Copy binary from builder
COPY --from=builder /bin/payment-service ./payment-service

# Set proper permissions
RUN chmod 755 ./payment-service

# Run as non-root
USER appuser

# Expose port
EXPOSE 8084

# Health check
HEALTHCHECK --interval=10s --timeout=5s --start-period=15s --retries=3 \
    CMD wget -qO- http://localhost:8084/health || exit 1

ENTRYPOINT ["./payment-service"]
