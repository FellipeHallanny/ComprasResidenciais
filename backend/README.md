<div align="center">
  <img src="../frontend/public/favicon.svg" width="64" height="64" alt="Pechincha Backend brand mark: green smiling shopping bag with an amber plus badge" />

  # Pechincha — Backend

  **Go 1.27 REST, MCP, and Telegram backend built with Hexagonal Architecture, PostgreSQL + pgvector, and Gemini AI.**

  [![Go 1.27](https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go)](https://golang.org)
  [![Gin Framework v1.12](https://img.shields.io/badge/Gin-v1.12-008ECF?style=flat-square&logo=go)](https://gin-gonic.com/)
  [![PostgreSQL 16+ with pgvector](https://img.shields.io/badge/PostgreSQL-16%2B_pgvector-4169E1?style=flat-square&logo=postgresql)](https://www.postgresql.org/)
  [![Model Context Protocol MCP-Go v1.5](https://img.shields.io/badge/MCP-Go_v1.5-9B51E0?style=flat-square)](https://modelcontextprotocol.io/)
  [![OpenTelemetry Enabled](https://img.shields.io/badge/OpenTelemetry-Enabled-F5A800?style=flat-square&logo=opentelemetry)](https://opentelemetry.io/)

  <p>
    <a href="#overview">Overview</a> •
    <a href="#architecture">Architecture</a> •
    <a href="#directory-structure">Directory Structure</a> •
    <a href="#entrypoints">Entrypoints</a> •
    <a href="#database--vector-search">Database & Vector Search</a> •
    <a href="#security--timezone">Security & Timezone</a> •
    <a href="#telegram-bot">Telegram Bot</a> •
    <a href="#observability">Observability</a> •
    <a href="#deployment">Deployment</a> •
    <a href="#testing">Testing</a>
  </p>
</div>

---

## Overview

The backend is written in **Go 1.27** using **Hexagonal Architecture** (Ports and Adapters). It encapsulates unit price normalization, item and receipt discount calculation, semantic product deduplication, smart pantry forecasting, household expense splitting with EMVCo/BACEN Pix BR Codes, multimodal AI ingestion, and fiscal/address lookups.

It exposes three driving interfaces:
1. **Gin REST API (`/api/v1`)**: Serves the Svelte web dashboard and Expo mobile app, alongside Swagger docs (`/swagger/index.html`), Prometheus metrics (`/metrics`), and `pprof`.
2. **Model Context Protocol (MCP) Server**: STDIO server powered by `mark3labs/mcp-go` enabling AI agents to query pricing intelligence and record purchases.
3. **Telegram Bot**: Background long-polling assistant supporting multimodal receipt ingestion, interactive draft confirmation, spending/settlement commands, and proactive pantry replenishment alerts.

---

## Architecture

Business logic is isolated from HTTP transport, database drivers, and external APIs:

- **Core Domain (`internal/core/domain`)**: Entities (`Purchase`, `PurchaseItem`, `CanonicalProduct`, `Store`, `User`, `PantryItem`, `SettlementTransfer`), value objects, and business timezone helpers (`timezone.go` with embedded `time/tzdata`).
- **Ports (`internal/core/ports`)**: Inbound service contracts and outbound repository/client interfaces.
- **Services (`internal/core/services`)**:
  - `PurchaseService`: Multimodal receipt/audio ingestion, discount-aware unit price normalization, duplicate fiscal key handling, and semantic catalog matching.
  - `AnalyticsService`: Cross-store unit price comparison, 4-cycle monthly price oscillation, catalog pricing, and global monthly summaries (with in-memory embedding/user caching).
  - `PantryService`: Consumption cycle calculation, depletion forecasting (`IN_STOCK`, `RUNNING_LOW`, `OUT_OF_STOCK`), manual status overrides, and 4-hour proactive alert scheduling.
  - `SettlementService` & `brcode.go`: Shared expense net balance (`is_shared`, resident `split_weight`), minimum-transfer settlement suggestions, and EMVCo/BACEN Pix BR Code (*Pix Copia e Cola*) payload generation.
  - `AuthService` & `UserService`: JWT authentication, initial admin bootstrap, role enforcement, soft-blocking, and Telegram account linking.
- **Adapters (`internal/adapters`)**:
  - `handlers/http`: Gin REST controllers, JWT/Admin/self-or-admin middlewares, IP rate limiters, strict CORS, and security headers.
  - `handlers/mcp`: 8 STDIO MCP tools.
  - `handlers/telegram`: Long-polling bot with inline confirmation callbacks and alert dispatch.
  - `repositories/postgres`: `pgx/v5` repositories, `RunAutoMigrations`, and `pgvector` HNSW queries.
  - `ai/gemini`: Google Gemini multimodal vision/PDF/audio adapter (with automatic model fallback chain) and `gemini-embedding-001` vector client.
  - `sefaz`: Brazilian SEFAZ NFC-e fiscal webservice adapter (optional A1 mTLS certificate).
  - `cnpj/opencnpj` & `cep/viacep`: Brazilian business (CNPJ) and postal code (CEP) lookup clients with validators.

---

## Directory Structure

```text
backend/
├── cmd/
│   ├── server/                   # Gin REST server, Telegram bot & pantry scheduler entrypoint
│   └── mcp/                      # STDIO Model Context Protocol server entrypoint
├── docs/                         # Generated Swagger / OpenAPI specification
├── internal/
│   ├── core/
│   │   ├── domain/               # Entities, settlement/CNPJ/CEP models & timezone rules
│   │   ├── ports/                # Inbound and outbound interface contracts
│   │   └── services/             # Purchase, Analytics, Pantry, Settlement/BRCode, Auth & User services
│   ├── adapters/
│   │   ├── handlers/
│   │   │   ├── http/             # Gin routes, DTOs, authz, CORS, rate limiters & handler tests
│   │   │   ├── mcp/              # MCP tool definitions and STDIO dispatcher
│   │   │   └── telegram/         # Telegram bot handler (capture, /resumo, /rateio, pantry alerts)
│   │   ├── repositories/
│   │   │   └── postgres/         # Repositories, RunAutoMigrations & integration tests
│   │   ├── ai/gemini/            # Gemini multimodal extraction, fallback chain & 768-dim embeddings
│   │   ├── cnpj/opencnpj/        # OpenCNPJ lookup client & CNPJ validator
│   │   ├── cep/viacep/           # ViaCEP lookup client & CEP validator
│   │   └── sefaz/                # NFC-e fiscal webservice adapter
│   ├── observability/            # slog, Prometheus metrics, OTel tracing & Basic-Auth pprof
│   └── config/                   # Environment loading (.env + system env) & validation
├── Dockerfile                    # Multi-stage distroless production container
├── fly.toml                      # Fly.io deployment configuration (sjc region)
├── go.mod                        # Go 1.27 module definition
└── .env.example                  # Environment variable reference
```

---

## Entrypoints

### 1. HTTP REST Server (`cmd/server/main.go`)

```bash
cd backend
go run cmd/server/main.go
```

Startup lifecycle:
- Initializes `log/slog`, Prometheus metrics (`/metrics`), OpenTelemetry OTLP tracer, and optional `pprof`.
- Connects `pgxpool` with automatic `pgvector` codec registration (`AfterConnect`) and runs `RunAutoMigrations`.
- Starts the background Telegram bot (when `TELEGRAM_BOT_TOKEN` is set) and a 4-hour pantry alert scheduler.
- Serves the REST API on `PORT` (default `8080`), Swagger UI at `/swagger/index.html` (redirected from `/docs`), and JSON 404 responses for unmapped paths.
- Handles `SIGINT` / `SIGTERM` with a 30-second graceful shutdown window.

> [!NOTE]
> After updating HTTP handlers or Swagger annotations, regenerate the OpenAPI spec from `backend/`:
> ```bash
> swag init -g cmd/server/main.go -o docs
> ```

### 2. Model Context Protocol Server (`cmd/mcp/main.go`)

```bash
cd backend
go run cmd/mcp/main.go
```

Or compile a standalone binary:

```bash
go build -o bin/mcp.exe ./cmd/mcp
```

---

## Database & Vector Search

PostgreSQL 16 with `pgvector` powers canonical product deduplication and semantic search:

- **Embeddings**: 768-dimensional vectors generated via Google Gemini `gemini-embedding-001` (`SEMANTIC_SIMILARITY`).
- **HNSW Index**: Cosine distance (`<=>`) index on `canonical_products.embedding` for fast nearest-neighbor lookups.
- **Schema Management**: All tables, columns, and indexes are created idempotently in `RunAutoMigrations` (`internal/adapters/repositories/postgres/postgres_repos.go`); there is no separate migrations directory.
- **Connection Pool**: `pgxpool` (`MinConns: 5`, `MaxConns: 25`) with periodic health checks, idle recycling, and live Prometheus pool gauges.

---

## Security & Timezone

- **Authentication & Authorization**: JWT signing requires `JWT_SECRET` in `GIN_MODE=release` (32+ characters recommended; ephemeral random secret in dev). Destructive/admin routes enforce `RequireAdminMiddleware`, while resident profile updates restrict non-admins to their own account.
- **Abuse & Header Hardening**: Per-IP token-bucket rate limiters guard `/auth/login`, `/auth/setup-admin`, and `/purchases/upload`. `SetTrustedProxies(nil)` prevents `X-Forwarded-For` spoofing, `CORSMiddleware` enforces `CORS_ALLOWED_ORIGINS`, and `SecurityHeadersMiddleware` sets CSP, `X-Frame-Options: DENY`, `X-Content-Type-Options`, and HSTS over HTTPS.
- **Business Timezone (`APP_TIMEZONE`)**: Defaults to `America/Sao_Paulo` using embedded `time/tzdata`. Monthly analytics use semi-open bounds `[start, nextMonth)`, Gemini receipt/audio dates are parsed in the business timezone, and legacy UTC-midnight timestamps are normalized safely.

---

## Telegram Bot

When `TELEGRAM_BOT_TOKEN` is configured, `internal/adapters/handlers/telegram` runs alongside the HTTP server:

- **Account Linking**: Pairs Telegram chats via 8-character codes generated from the web UI (`/vincular <CODE>`).
- **Multimodal Capture**: Processes receipt photos, PDFs, voice/audio notes (`audio/ogg`, `audio/mpeg`), and 44-digit NFC-e fiscal keys into drafts confirmed via inline keyboard buttons.
- **Financial Commands**: `/status`, `/resumo` (monthly spend & top stores), `/rateio` (aliases: `/pix`, `/splitwise` for household balance & Pix transfers), and `/ajuda`.
- **Proactive Pantry Alerts**: Dispatches low-stock and out-of-stock notifications from `PantryService`.

> [!WARNING]
> Use separate bot tokens for development and production. Running two instances with the same token triggers Telegram HTTP 409 conflicts and dropped updates.

---

## Observability

The `internal/observability` package integrates all four observability signals:

1. **Structured Logging (`log/slog`)**: Emits `text` in dev and `json` in production, enriched with active OpenTelemetry trace and span IDs.
2. **Prometheus Metrics (`/metrics`)**: Exposes HTTP request counts, latency histograms, error counters, and `pgxpool` connection stats.
3. **OpenTelemetry Tracing**: Exports distributed traces over OTLP gRPC (`OTEL_EXPORTER_OTLP_ENDPOINT`) with configurable sampling (`OTEL_TRACE_SAMPLE_RATE`).
4. **Runtime Profiling (`/debug/pprof/`)**: Protected with HTTP Basic Auth and disabled by default unless `PPROF_PASSWORD` is explicitly configured (preventing accidental exposure of secrets in heap dumps).

---

## Deployment

The backend ships with a multi-stage distroless [Dockerfile](Dockerfile) (`gcr.io/distroless/static-debian12:nonroot`, `CGO_ENABLED=0`) and [fly.toml](fly.toml) configured for **Fly.io**:

- **Region**: `sjc` (low latency to Supabase PostgreSQL in `us-west-2`).
- **Runtime**: Single always-on machine (`min_machines_running = 1`, `auto_stop_machines = "off"`) required for Telegram long-polling and the 4-hour pantry alert scheduler.
- **Health Check**: `GET /api/v1/health` every 30 seconds.

---

## Testing

Run static analysis and unit tests from `backend/`:

```bash
go vet ./...
go test -race ./...
```

### PostgreSQL Integration Tests

Integration tests in `internal/adapters/repositories/postgres` run only when `TEST_DATABASE_URL` is set. Use a throwaway `pgvector` container instead of a shared database:

```bash
docker run --rm -d --name pechincha-test-db -p 55432:5432 \
  -e POSTGRES_PASSWORD=it -e POSTGRES_DB=it pgvector/pgvector:pg16

TEST_DATABASE_URL="postgres://postgres:it@localhost:55432/it?sslmode=disable" \
  go test -v ./internal/adapters/repositories/postgres/...
```
