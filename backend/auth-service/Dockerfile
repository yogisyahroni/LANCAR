# ============================================================
# Auth Service — Multi-Stage Dockerfile (Hardened)
# ============================================================

# Stage 1: Builder
FROM mirror.gcr.io/golang:1.26.12-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /app/auth-service

# Copy the committed module graph first for caching. Do not run `go mod tidy`
# before source exists: tidy would see no packages and can prune dependencies
# that are required by the source copied in the next layer.
COPY auth-service/go.mod auth-service/go.sum ./
# Shared local modules are checked-in source, so they carry no ziphash and
# `go mod verify` cannot pass for them; they are copied from the same
# backend-root build context the service `replace` directives point at.
COPY pkg/logger /app/pkg/logger
COPY pkg/sentry /app/pkg/sentry
COPY pkg/resilience /app/pkg/resilience
# pkg/testdb is required by the test fixtures and recorded in go.mod, so the
# replace target must exist before `go mod download` resolves the module graph.
COPY pkg/testdb /app/pkg/testdb
RUN go mod download

# Copy source
COPY auth-service/ .

# Build: CGO disabled, stripped binary (-s -w = no debug info, smaller size)
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build \
    -ldflags="-s -w -extldflags '-static'" \
    -trimpath \
    -o /bin/auth-service \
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
COPY --from=builder /bin/auth-service ./auth-service

# Set proper permissions
RUN chmod 755 ./auth-service

# Run as non-root
USER appuser

# Expose port
EXPOSE 8081

# Health check
HEALTHCHECK --interval=10s --timeout=5s --start-period=15s --retries=3 \
    CMD wget -qO- http://localhost:8081/health || exit 1

ENTRYPOINT ["./auth-service"]
