# Multi-stage build: API Go do TikTok Live Monitor (lite, sem IA)
# Multi-arch: linux/amd64 (servidores) e linux/arm64 (Raspberry Pi 4 64-bit, Mac Apple Silicon).
#
# A UI está separada em /frontend (nginx do VPS) e consome esta API via
# /api/* e /events.
#
#   Build nativo (na Pi, no Mac, ou num servidor):
#       docker build .                (ou: docker compose build)
#
#   Cross-build (ex.: montar no Mac/PC p/ transferir à Pi):
#       docker buildx build --platform linux/arm64 -t tiktok-live-monitor .
#       docker save tiktok-live-monitor | ssh pi 'docker load'
#
#   Dica para Pi 4: --build-arg SKIP_TESTS=1 deixa o build mais rápido.

ARG TARGETPLATFORM
# Versao de patch fixada: builds reprodutiveis e sem risco de o mesmo
# Dockerfile resolver para uma toolchain com CVEs conhecidas.
FROM --platform=$TARGETPLATFORM golang:1.26.8-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Etapa de testes; pula com --build-arg SKIP_TESTS=1 (recomendado na Pi 4).
# Os testes que tocam o banco exigem TEST_DATABASE_URL (PostgreSQL descartável).
ARG SKIP_TESTS=0
RUN if [ "$SKIP_TESTS" = "1" ]; then echo "SKIP_TESTS=1: pulando testes"; \
    else go test ./internal/... -count=1 -timeout 120s; fi

# Sem CGO desde a migração para PostgreSQL (pgx puro Go): binários estáticos e stripped.
RUN CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /tiktok-live-monitor . \
    && CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /import-identities ./cmd/import-identities

# Stage 2: Minimal Alpine runtime (multi-arch). Sem Python/llama/GGUF: apenas a
# API Go + a bridge Node (tiktok-live-connector).
# tesseract-ocr (+por) faz o OCR dos comprovantes JPG da Fila PIX via exec.
FROM --platform=$TARGETPLATFORM node:22-alpine

RUN apk add --no-cache \
        ca-certificates \
        curl \
        tesseract-ocr \
        tesseract-ocr-data-por

WORKDIR /app

COPY --from=builder /tiktok-live-monitor /app/tiktok-live-monitor
COPY --from=builder /import-identities /app/import-identities
COPY internal/monitor/bridge.js internal/monitor/connection-error.js internal/monitor/follower.js internal/monitor/gifts.js ./internal/monitor/
COPY package.json package-lock.json ./
COPY patches/ ./patches/

RUN mkdir -p data \
    && npm ci --omit=dev --no-audit --no-fund \
    && rm -rf /root/.npm /tmp/*

ENV HOST=0.0.0.0
ENV PORT=3001

EXPOSE 3001

HEALTHCHECK --interval=30s --timeout=10s --start-period=30s --retries=5 \
    CMD curl -sf "http://127.0.0.1:${PORT:-3001}/api/readiness" || exit 1

ENTRYPOINT ["/app/tiktok-live-monitor"]
