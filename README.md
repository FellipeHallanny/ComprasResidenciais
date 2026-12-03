<div align="center">
  <img src="frontend/public/favicon.svg" width="80" height="80" alt="Pechincha brand mark: green smiling shopping bag with an amber plus badge" />

  # Pechincha

  **Intelligent grocery tracking, unit price normalization, and household shopping intelligence.**

  [![Go 1.27](https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go)](https://golang.org)
  [![Svelte 5](https://img.shields.io/badge/Svelte-5-FF3E00?style=flat-square&logo=svelte)](https://svelte.dev)
  [![PostgreSQL 16+ with pgvector](https://img.shields.io/badge/PostgreSQL-16%2B_pgvector-4169E1?style=flat-square&logo=postgresql)](https://www.postgresql.org/)
  [![Model Context Protocol (MCP) Enabled](https://img.shields.io/badge/MCP-Enabled-9B51E0?style=flat-square)](https://modelcontextprotocol.io/)
  [![Tailwind CSS v4](https://img.shields.io/badge/TailwindCSS-v4-06B6D4?style=flat-square&logo=tailwindcss)](https://tailwindcss.com)
  [![OpenTelemetry Enabled](https://img.shields.io/badge/OpenTelemetry-Enabled-F5A800?style=flat-square&logo=opentelemetry)](https://opentelemetry.io/)
  [![Prometheus Metrics](https://img.shields.io/badge/Prometheus-Metrics-E6522C?style=flat-square&logo=prometheus)](https://prometheus.io/)

  [English](README.md) • [Português (Brasil)](README.pt-BR.md)

  <p>
    <a href="#overview">Overview</a> •
    <a href="#key-features">Key Features</a> •
    <a href="#architecture">Architecture</a> •
    <a href="#tech-stack">Tech Stack</a> •
    <a href="#getting-started">Getting Started</a> •
    <a href="#integration-surfaces">Integration Surfaces</a> •
    <a href="#api-reference">API Reference</a> •
    <a href="#configuration">Configuration</a>
  </p>
</div>

---

## Overview

In multi-person households, groceries and supplies are routinely purchased across different supermarkets, wholesalers, bakeries, and pharmacies. Standard personal budgeting apps only record lump sums, ignoring item-level details and package variances.

**Pechincha** solves this problem by automating receipt capture and standardizing item pricing into normalized metrics (e.g., R$/kg, R$/L, or R$/unit). This unlocks actionable market intelligence for households:

- **True Unit Cost Comparison**: Determine which store offers a product at the lowest normalized price, regardless of whether it was packaged in a 1 kg bag, a 5 kg sack, or a multi-pack.
- **Price Oscillation Detection**: Track price shifts across calendar periods (days 1–7, 8–14, 15–21, 22–31) to identify optimal purchasing windows.
- **Multi-Channel Capture**: Ingest receipts via web upload, mobile camera QR scanning, Telegram bot (photos, PDFs, voice notes), or AI agents via the Model Context Protocol (MCP).
- **Expense Attribution**: Track spending distribution among residents while preserving historical analytics through soft-deletion.

---

## Key Features

- **Multimodal AI Ingestion**: Parse photos, PDFs, and voice audio notes using Google Gemini (`gemini-3.8-flash`) into an editable purchase draft.
- **Unit Price Normalization**: Automatically converts distinct package sizes into baseline metrics (R$/kg, R$/L, R$/unit) for direct price comparison.
- **Semantic Product Deduplication (pgvector)**: Groups store-specific raw invoice labels (e.g., `"ARROZ TP1 5KG"`) into canonical catalog items (`"Arroz Branco"`) using 768-dimensional embeddings and HNSW cosine similarity.
- **Temporal Price Trend Analysis**: Monitors price variations across 4 monthly cycles (days 1–7, 8–14, 15–21, 22–31) to surface seasonal and monthly inflation patterns.
- **Store Opportunity Engine**: Calculates historical savings percentages and recommends which retailer offers the best deal for any tracked product.
- **Smart Shopping List Optimizer**: Generates store-grouped shopping lists to reduce unnecessary trips and dispatches itemized summaries via email.
- **Live NFC-e QR Scanning**: Scan fiscal receipt QR codes directly using the mobile camera (`html5-qrcode`) or query 44-digit SEFAZ keys.
- **Agent-Ready Model Context Protocol (MCP)**: Native STDIO MCP server allowing LLMs (Claude Desktop, Cursor) to inspect pricing data and create purchases autonomously.
- **Interactive Telegram Bot**: Dedicated background bot allowing residents to upload receipt photos, PDFs, voice recordings, and access codes on the go.
- **Production Observability**: Built-in Prometheus metrics (`/metrics`), OpenTelemetry distributed tracing (Jaeger), pre-provisioned Grafana dashboards, and Go `pprof` profiling endpoints.

---

## Architecture

The backend implements **Hexagonal Architecture** (Ports and Adapters), keeping the core domain logic isolated from external frameworks, storage layers, and network protocols.

```mermaid
flowchart TD
    subgraph DrivingAdapters["Driving Adapters (Primary)"]
        HTTP["Gin REST Handler\n(/api/v1/...)"]
        MCP["MCP Server (STDIO)\n(mark3labs/mcp-go)"]
        TG["Telegram Bot Handler\n(go-telegram-bot-api)"]
        SWAG["Swagger / OpenAPI\n(/swagger/index.html)"]
    end

    subgraph CoreDomain["Core Domain & Services (Hexagon)"]
        PUC["PurchaseService"]
        AUC["AnalyticsService"]
        UUC["UserService"]
        AUC2["AuthService"]
    end

    subgraph DrivenAdapters["Driven Adapters (Secondary)"]
        PG["PostgreSQL 16 + pgvector\n(pgx/v5 & HNSW Index)"]
        GEM["Google Gemini\n(Vision, Audio & Embeddings)"]
        SFZ["SEFAZ Fiscal Adapter\n(mTLS Stub)"]
    end

    HTTP --> PUC & AUC & UUC & AUC2
    MCP --> PUC & AUC & UUC
    TG --> PUC & AUC & UUC
    SWAG -.-> HTTP
    PUC & AUC & UUC & AUC2 --> PG
    PUC --> GEM
    PUC --> SFZ
```

### Directory Structure

```
ComprasResidenciais/
├── backend/
│   ├── cmd/
│   │   ├── server/               # Gin REST HTTP server entrypoint
│   │   └── mcp/                  # STDIO MCP Server entrypoint
│   ├── internal/
│   │   ├── core/
│   │   │   ├── domain/           # Entities, value objects, and views
│   │   │   ├── ports/            # Inbound & outbound interface contracts
│   │   │   └── services/         # Business use cases & normalization calculations
│   │   ├── adapters/
│   │   │   ├── handlers/         # HTTP (Gin), MCP, and Telegram controllers
│   │   │   ├── repositories/     # PostgreSQL storage & pgvector queries
│   │   │   ├── ai/               # Google Gemini multimodal & embeddings adapter
│   │   │   └── sefaz/            # Fiscal invoice communication adapter
│   │   ├── observability/        # slog, Prometheus, OTel tracing, and pprof
│   │   └── config/               # Environment & configuration loading
│   └── migrations/               # PostgreSQL schema & HNSW vector migrations
├── frontend/
│   ├── src/
│   │   ├── components/           # Svelte 5 components (Runes & snippets)
│   │   ├── lib/                  # Typed HTTP client & API abstraction
│   │   └── types.ts              # TypeScript domain types
│   ├── public/                   # Static icons and assets
│   └── vite.config.ts            # Vite configuration with API reverse proxy
├── monitoring/
│   ├── prometheus/               # Prometheus scrape config and alerting rules
│   └── grafana/                  # Provisioned data sources and dashboards
└── docker-compose.yml            # PostgreSQL with pgvector + optional monitoring stack
```

---

## Tech Stack

| Layer | Technologies |
| :--- | :--- |
| **Backend Core** | Go 1.27, Hexagonal Architecture, `gin-gonic/gin`, `jackc/pgx/v5` |
| **Agent Protocol** | `mark3labs/mcp-go` (STDIO transport) |
| **Database & Search** | PostgreSQL 16, `pgvector` extension (HNSW Cosine Index) |
| **AI / Machine Learning** | Google Gemini (`gemini-3.8-flash`, `text-embedding-004`) |
| **Bot Integration** | Telegram Bot API (`go-telegram-bot-api/v5`) |
| **Frontend Framework** | Svelte 5 (Runes: `$state`, `$derived`, `$props`, `$effect`), TypeScript |
| **Styling & UI** | Tailwind CSS v4, Lucide Svelte, Leaflet, `html5-qrcode` |
| **Observability** | OpenTelemetry Go SDK, Prometheus, Grafana, Jaeger, Go `pprof` |
| **API Docs & Security** | Swagger / OpenAPI (`swaggo`), JWT authentication, IP rate limiting |

---

## Getting Started

### Prerequisites

Ensure the following tools are installed on your machine:
- [Go 1.27+](https://golang.org/dl/)
- [Node.js 20+](https://nodejs.org/) and npm
- [Docker & Docker Compose](https://www.docker.com/)
- (Optional) [Google Gemini API Key](https://aistudio.google.com/) for OCR, audio understanding, and vector search

---

### Step 1: Start the Database

Launch PostgreSQL 16 with the `pgvector` extension enabled:

```bash
docker compose up -d postgres
```

> [!NOTE]
> Database migrations (including tables, constraints, and HNSW vector index definitions) are applied automatically on backend startup.

---

### Step 2: Configure Environment Variables

Create your environment file inside the `backend` directory:

```bash
cp backend/.env.example backend/.env
```

Edit `backend/.env` with your settings:

```env
PORT=8080
DATABASE_URL=postgres://postgres:postgrespassword@localhost:5432/compras_residenciais?sslmode=disable
JWT_SECRET=your-secure-random-jwt-secret-with-at-least-32-chars
GEMINI_API_KEY=your_gemini_api_key_here
GEMINI_MODEL=gemini-3.8-flash

# Optional Telegram Bot
TELEGRAM_BOT_TOKEN=
```

> [!TIP]
> If `GEMINI_API_KEY` is omitted, manual purchase recording, catalog search, and pricing analytics remain fully functional. AI vision, audio parsing, and semantic embeddings will operate in fallback mode.

---

### Step 3: Run the Backend Server

```bash
cd backend
go run cmd/server/main.go
```

The REST API will start on `http://localhost:8080`.
- Swagger interactive documentation: `http://localhost:8080/swagger/index.html`
- Prometheus metrics: `http://localhost:8080/metrics`

---

### Step 4: Run the Frontend Application

In a separate terminal:

```bash
cd frontend
npm install
npm run dev
```

Open `http://localhost:5173` in your browser. The Vite development server automatically proxies all `/api` requests to the Go backend on port `8080`.

> [!TIP]
> To test camera-based QR code scanning from a mobile phone on your local Wi-Fi, run:
> ```bash
> npm run dev:https -- --host
> ```
> Modern mobile browsers require a secure HTTPS context to grant camera hardware permissions.

---

## Integration Surfaces

### Model Context Protocol (MCP)

The project includes a native STDIO Model Context Protocol server. This allows AI desktop clients (such as Claude Desktop or Cursor) to query price records, extract receipts, and confirm purchases on your behalf.

#### Connecting Claude Desktop

Add the server entry to your `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "compras-residenciais": {
      "command": "C:/Projetos/Go/ComprasResidenciais/backend/bin/mcp.exe",
      "env": {
        "DATABASE_URL": "postgres://postgres:postgrespassword@localhost:5432/compras_residenciais?sslmode=disable",
        "GEMINI_API_KEY": "your_gemini_api_key_here"
      }
    }
  }
}
```

> [!TIP]
> You can also run the MCP server directly using Go without compiling a binary:
> ```json
> "command": "go",
> "args": ["run", "C:/Projetos/Go/ComprasResidenciais/backend/cmd/mcp/main.go"]
> ```

#### Available MCP Tools

| Tool | Description |
| :--- | :--- |
| `parse_receipt_image` | Parses a base64 receipt image/PDF into an itemized draft purchase with normalized prices. |
| `compare_item_prices` | Retrieves the cheapest store and historical unit pricing for a canonical product. |
| `get_monthly_price_trends` | Returns price oscillation averages across month periods (days 1–7, 8–14, 15–21, 22–31). |
| `confirm_purchase` | Confirms a draft purchase and binds it to a specific household resident. |
| `list_household_users` | Retrieves all registered residents in the household. |
| `delete_household_user` | Soft-blocks or removes a resident depending on historical purchase records. |
| `get_global_monthly_summary` | Returns monthly expenditures, resident spending shares, and top visited stores. |
| `create_manual_purchase` | Directly registers a multi-item purchase. |

---

### Telegram Bot

The built-in Telegram Bot allows household members to log purchases directly from mobile messaging:

1. Obtain a bot token from [@BotFather](https://t.me/BotFather) and set `TELEGRAM_BOT_TOKEN` in `backend/.env`.
2. Start the backend server.
3. Open the web UI, navigate to **Moradores**, and click **Conectar Telegram** on your profile to generate a 6-digit link code.
4. Open your bot on Telegram and send:
   ```text
   /vincular 123456
   ```
5. You can now send:
   - **Photos**: Take a picture of any physical receipt.
   - **PDFs**: Forward electronic receipt files.
   - **Voice Notes**: Speak your purchase (*"Comprei 2 quilos de carne por 50 reais"*).
   - **Fiscal Keys**: Paste a 44-digit NFC-e access key.

---

### Observability Stack

The repository includes a ready-to-run monitoring stack with Prometheus, Jaeger, and Grafana.

Start the monitoring services:

```bash
docker compose --profile monitoring up -d
```

| Service | URL | Default Credentials | Description |
| :--- | :--- | :--- | :--- |
| **Grafana** | `http://localhost:3000` | Anonymous Admin | Pre-configured dashboard for HTTP traffic, latency, and DB pool |
| **Prometheus** | `http://localhost:9090` | None | Scrapes `/metrics` every 5 seconds with alert definitions |
| **Jaeger UI** | `http://localhost:16686` | None | OpenTelemetry distributed trace waterfall visualization |
| **pprof Profiling** | `http://localhost:8080/debug/pprof` | `admin` / `admin123` | Go runtime CPU, heap, goroutine, and alloc profiles |

---

## API Reference

The backend provides a RESTful HTTP API under `/api/v1`. The interactive Swagger specification is served at:
`http://localhost:8080/swagger/index.html` (or redirected from `/docs`).

### Core Endpoints

| Category | Method & Path | Description |
| :--- | :--- | :--- |
| **System** | `GET /api/v1/health` | Service health status and current timestamp |
| **Auth** | `POST /api/v1/auth/login` | Authenticate resident and receive JWT token |
| | `POST /api/v1/auth/setup-admin` | Register initial household administrator |
| | `GET /api/v1/auth/me` | Fetch authenticated user profile |
| **Users** | `GET /api/v1/users` | List active household residents |
| | `POST /api/v1/users` | Create new resident |
| | `POST /api/v1/users/:id/telegram-token` | Generate 6-digit Telegram linking code |
| | `DELETE /api/v1/users/:id` | Delete or soft-block resident (Admin) |
| **Stores** | `GET /api/v1/stores` | List registered stores with geolocation |
| | `POST /api/v1/stores` | Create a new store record |
| **Purchases** | `GET /api/v1/purchases` | List purchases with item breakdowns and pagination |
| | `POST /api/v1/purchases/upload` | Upload receipt image/PDF for AI extraction |
| | `POST /api/v1/purchases/sefaz` | Ingest purchase by 44-digit fiscal key |
| | `POST /api/v1/purchases/manual` | Record a manual purchase |
| | `PUT /api/v1/purchases/:id` | Update purchase header and items (Admin) |
| | `PUT /api/v1/purchases/:id/confirm` | Confirm draft purchase and assign resident |
| | `DELETE /api/v1/purchases/:id` | Delete purchase record (Admin) |
| **Analytics** | `GET /api/v1/analytics/search-products?q={query}` | Semantic search across canonical products |
| | `GET /api/v1/analytics/price-comparison/:productId` | Cross-store normalized unit price comparison |
| | `GET /api/v1/analytics/price-oscillation/:productId` | Month-period price oscillation curve |
| | `GET /api/v1/analytics/summary` | Global monthly expenditures and store shares |
| **Shopping** | `POST /api/v1/shopping-list/send-email` | Send optimized shopping list by email |

---

## Configuration

The application is configured through environment variables:

| Variable | Default | Description |
| :--- | :--- | :--- |
| `PORT` | `8080` | Port for the Gin REST HTTP server. |
| `DATABASE_URL` | `postgres://postgres:postgrespassword@localhost:5432/compras_residenciais?sslmode=disable` | PostgreSQL connection string. |
| `JWT_SECRET` | _(auto-generated in dev)_ | Secret key for JWT signing (minimum 32 characters in production). |
| `GEMINI_API_KEY` | _(empty)_ | Google Gemini API key for vision, audio, and embeddings. |
| `GEMINI_MODEL` | `gemini-3.8-flash` | Gemini model used for multimodal extraction. |
| `TELEGRAM_BOT_TOKEN` | _(empty)_ | Token for optional Telegram bot integration. |
| `LOG_LEVEL` | `INFO` (`DEBUG` in dev) | Logging verbosity (`DEBUG`, `INFO`, `WARN`, `ERROR`). |
| `LOG_FORMAT` | `text` (`json` in prod) | Output log formatting (`text` or `json`). |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `localhost:4317` | OTLP gRPC endpoint for distributed tracing. |
| `OTEL_TRACE_SAMPLE_RATE` | `1.0` (`0.2` in prod) | Trace sampling ratio (`0.0` to `1.0`). |
| `PPROF_ENABLED` | `true` (in dev) | Enables `/debug/pprof` runtime diagnostic routes. |
| `PPROF_USER` | `admin` | HTTP Basic Auth user for pprof routes. |
| `PPROF_PASSWORD` | `admin123` | HTTP Basic Auth password for pprof routes. |
| `SEFAZ_CERT_PATH` | _(empty)_ | Optional path to A1 PKCS#12 certificate file. |
| `SEFAZ_CERT_PASSWORD` | _(empty)_ | Optional password for A1 certificate. |
