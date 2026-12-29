# ============================================================
# Merchant Service — Multi-Stage Dockerfile (Hardened)
# Ikut pola auth-service (mirror GCR untuk build cepat di Indonesia)
# ============================================================

# Stage 1: Builder
FROM mirror.gcr.io/golang:1.26.12-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /app/merchant-service

# Copy dependency files first (better layer caching)
COPY merchant-service/go.mod merchant-service/go.sum ./
# Shared local modules are checked-in source (no ziphash); copied from the
# backend-root build context the service `replace` directives point at.
COPY pkg/logger /app/pkg/logger
COPY pkg/sentry /app/pkg/sentry
COPY pkg/resilience /app/pkg/resilience
RUN go mod download

# Copy source
COPY merchant-service/ .

# Build: CGO disabled, stripped binary (-s -w = no debug info, smaller size)
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build \
    -ldflags="-s -w -extldflags '-static'" \
    -trimpath \
    -o /bin/merchant-service \
    ./cmd/api/main.go

# Stage 2: Final (minimal attack surface)
FROM mirror.gcr.io/alpine:3.22

# Security patch: upgrade all packages to get latest CVE fixes (same pattern as
# auth-service; the trivy image gate fails on the stale busybox/openssl in the
# base image otherwise)
RUN apk upgrade --no-cache

# Runtime deps: ca-certificates (HTTPS outbound), tzdata (timezones)
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S appuser && adduser -S -G appuser appuser

WORKDIR /app

# Copy binary
COPY --from=builder /bin/merchant-service ./merchant-service

# FB-110: direktori upload foto menu — dibuat & di-own appuser supaya
# volume mount (tembus-merchant-uploads) bisa ditulis oleh non-root.
RUN mkdir -p /app/public/uploads && chown -R appuser:appuser /app/public

# Set proper permissions
RUN chmod 755 ./merchant-service

# Run as non-root
USER appuser

# Expose port
EXPOSE 8085

# Health check
HEALTHCHECK --interval=10s --timeout=5s --start-period=15s --retries=3 \
    CMD wget -qO- http://localhost:8085/health || exit 1

ENTRYPOINT ["./merchant-service"]
