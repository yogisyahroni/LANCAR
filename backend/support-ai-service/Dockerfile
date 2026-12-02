# ============================================================
# Support AI Service — Multi-Stage Dockerfile
# Samakan pola merchant-service: mirror GCR + non-root + healthcheck.
# ============================================================

FROM mirror.gcr.io/golang:1.26.11-alpine AS builder

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app/support-ai-service

COPY support-ai-service/go.mod support-ai-service/go.sum ./
RUN go mod download

COPY support-ai-service/ .

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build \
    -ldflags="-s -w -extldflags '-static'" \
    -trimpath \
    -o /bin/support-ai-service \
    ./cmd/api

FROM mirror.gcr.io/alpine:3.22

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S appuser && adduser -S -G appuser appuser

WORKDIR /app
COPY --from=builder /bin/support-ai-service ./support-ai-service
RUN chmod 755 ./support-ai-service

USER appuser

EXPOSE 8086

HEALTHCHECK --interval=10s --timeout=5s --start-period=15s --retries=3 \
    CMD wget -qO- http://localhost:8086/health || exit 1

ENTRYPOINT ["./support-ai-service"]
