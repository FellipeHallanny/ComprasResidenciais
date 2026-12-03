<div align="center">
  <img src="../frontend/public/favicon.svg" width="64" height="64" alt="Pechincha Backend brand mark: green smiling shopping bag with an amber plus badge" />

  # Pechincha — Backend

  **High-performance Go 1.27 REST & MCP backend powered by Hexagonal Architecture, pgvector, and Gemini AI.**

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
    <a href="#database--vector-indexing">Database & Vector Search</a> •
    <a href="#observability">Observability</a> •
    <a href="#telegram-bot">Telegram Bot</a> •
    <a href="#testing">Testing</a>
  </p>
</div>

---

## Overview

The backend is built with **Go 1.27** following **Hexagonal Architecture** (Ports and Adapters). It provides the core business logic, price normalization algorithms, vector search integration, multimodal AI processing, fiscal communication, and observability instrumentation.

It exposes two distinct primary interfaces (driving adapters):
1. **Gin REST API**: HTTP server serving endpoints under `/api/v1` for the web dashboard, Swagger docs, Prometheus metrics, and pprof profiling.
2. **Model Context Protocol (MCP) Server**: STDIO server built with `mark3labs/mcp-go` enabling LLM agents to inspect data and record purchases autonomously.

---

## Architecture

The codebase strictly decouples business domain models and use cases from database implementations, external APIs, and transport protocols:

- **Core Domain (`internal/core/domain`)**: Pure Go structs and value objects without third-party framework dependencies.
- **Ports (`internal/core/ports`)**: Interface contracts defining inbound capabilities (services) and outbound dependencies (repositories, AI parsers, fiscal adapters).
- **Services (`internal/core/services`)**: Business use cases including unit price normalization, product deduplication, and monthly price oscillation calculations.
- **Adapters (`internal/adapters`)**: Concrete implementations of ports:
  - `handlers/http`: Gin REST API controllers with IP rate limiters and JWT middleware.
  - `handlers/mcp`: STDIO MCP tool registrations.
  - `handlers/telegram`: Background long-polling Telegram bot.
  - `repositories/postgres`: PostgreSQL repository implementations leveraging `jackc/pgx/v5` and `pgvector`.
  - `ai/gemini`: Google Gemini multimodal client for vision, audio, and embeddings.
  - `sefaz`: Brazilian SEFAZ fiscal webservice stub for NFC-e retrieval.

---

## Directory Structure

```
backend/
├── cmd/
│   ├── server/                   # Gin REST HTTP server entrypoint
│   └── mcp/                      # STDIO Model Context Protocol server entrypoint
├── internal/
│   ├── core/
│   │   ├── domain/               # Core entities (Purchase, Item, Store, User)
│   │   ├── ports/                # Inbound and outbound interface definitions
│   │   └── services/             # Application services (Purchase, Analytics, User, Auth)
│   ├── adapters/
│   │   ├── handlers/
│   │   │   ├── http/             # Gin REST endpoints, middlewares, and rate limiters
│   │   │   ├── mcp/              # MCP tool definitions and STDIO dispatcher
│   │   │   └── telegram/         # Telegram bot handler with audio/photo capture
│   │   ├── repositories/
│   │   │   └── postgres/         # Database persistence with pgvector HNSW queries
│   │   ├── ai/
│   │   │   └── gemini/           # Gemini vision, voice audio, and text embeddings
│   │   └── sefaz/                # NFC-e fiscal webservice client stub
│   ├── observability/            # Unified slog, Prometheus, OTel tracing, and pprof
│   └── config/                   # Environment loading with godotenv and validation
├── migrations/                   # Schema DDL and vector index creation scripts
├── go.mod                        # Go module definition (Go 1.27)
└── .env.example                  # Environment variable reference
```

---

## Entrypoints

### 1. HTTP REST Server (`cmd/server/main.go`)

Starts the Gin web server on the configured `PORT` (default `8080`):

```bash
cd backend
go run cmd/server/main.go
```

Key features initialized on startup:
- Structured logging with `log/slog` (JSON format in production, formatted text in development).
- PostgreSQL connection pool with automated `pgvector` type registration and startup migrations.
- OpenTelemetry distributed tracing exporter (OTLP gRPC).
- Prometheus metrics endpoint on `/metrics`.
- Interactive Swagger documentation at `/swagger/index.html` (or `/docs`).
- Optional background Telegram bot if `TELEGRAM_BOT_TOKEN` is configured.
- Graceful shutdown on `SIGINT` / `SIGTERM` with in-flight request draining.

### 2. Model Context Protocol Server (`cmd/mcp/main.go`)

Runs the STDIO server for local agent integration:

```bash
cd backend
go run cmd/mcp/main.go
```

Or build a standalone binary:

```bash
go build -o bin/mcp.exe ./cmd/mcp
```

---

## Database & Vector Search

The application uses PostgreSQL 16 with the `pgvector` extension to power semantic deduplication:

- **Embeddings**: Generated using Google Gemini `text-embedding-004` (768 dimensions).
- **HNSW Index**: Built with cosine distance operator (`<=>`) for sub-millisecond approximate nearest neighbor searches:
  ```sql
  CREATE INDEX IF NOT EXISTS idx_canonical_products_embedding
  ON canonical_products
  USING hnsw (embedding vector_cosine_ops);
  ```
- **Connection Pool**: Powered by `jackc/pgx/v5/pgxpool` with automated type registration, idle connection recycling, and health checks.

---

## Observability

The `internal/observability` package unifies the four pillars of operational observability:

1. **Structured Logging (`slog`)**: Correlates logs with active OpenTelemetry trace IDs and span IDs.
2. **Prometheus Metrics**: Exposes HTTP request rates, status codes, latency histograms, and live database connection pool gauges at `/metrics`.
3. **OpenTelemetry Distributed Tracing**: Exports traces via OTLP gRPC (`OTEL_EXPORTER_OTLP_ENDPOINT`) to Jaeger.
4. **Runtime Profiling (`pprof`)**: Serves memory heap, CPU profiles, goroutine stacks, and allocation stats at `/debug/pprof/` (protected with Basic Auth in non-development modes).

---

## Telegram Bot

The background bot handler in `internal/adapters/handlers/telegram` runs alongside the REST server when `TELEGRAM_BOT_TOKEN` is provided:

- Handles user pairing via 6-digit codes generated from the web UI (`/vincular <codigo>`).
- Accepts raw images and converts them to purchase drafts using Gemini Vision.
- Accepts voice messages (`audio/ogg`, `audio/mpeg`) and processes audio descriptions into purchase items.
- Parses Brazilian 44-digit NFC-e access keys.
- Implements resilient long-polling with exponential backoff and custom timeouts.

---

## Testing

Run unit tests for core services and calculation algorithms:

```bash
cd backend
go test -v ./internal/core/services/...
```

Run tests with race condition detection:

```bash
go test -race ./internal/...
```
