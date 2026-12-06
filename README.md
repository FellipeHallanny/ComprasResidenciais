<div align="center">
  <img src="frontend/public/favicon.svg" width="80" height="80" alt="Pechincha brand mark: green smiling shopping bag with an amber plus badge" />

  # Pechincha

  **Intelligent grocery tracking, unit price normalization, smart pantry forecasting, and household expense splitting.**

  [![Go 1.27](https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go)](https://golang.org)
  [![Svelte 5](https://img.shields.io/badge/Svelte-5-FF3E00?style=flat-square&logo=svelte)](https://svelte.dev)
  [![Expo SDK 58](https://img.shields.io/badge/Expo-SDK_58-000020?style=flat-square&logo=expo)](https://expo.dev)
  [![PostgreSQL 16+ with pgvector](https://img.shields.io/badge/PostgreSQL-16%2B_pgvector-4169E1?style=flat-square&logo=postgresql)](https://www.postgresql.org/)
  [![Model Context Protocol (MCP) Enabled](https://img.shields.io/badge/MCP-Enabled-9B51E0?style=flat-square)](https://modelcontextprotocol.io/)
  [![OpenTelemetry Enabled](https://img.shields.io/badge/OpenTelemetry-Enabled-F5A800?style=flat-square&logo=opentelemetry)](https://opentelemetry.io/)

  [English](README.md) • [Português (Brasil)](README.pt-BR.md)

  <p>
    <a href="#overview">Overview</a> •
    <a href="#applications">Applications</a> •
    <a href="#key-features">Key Features</a> •
    <a href="#architecture">Architecture</a> •
    <a href="#tech-stack">Tech Stack</a> •
    <a href="#getting-started">Getting Started</a> •
    <a href="#integration-surfaces">Integration Surfaces</a> •
    <a href="#api-reference">API Reference</a> •
    <a href="#deployment">Deployment</a> •
    <a href="#configuration">Configuration</a>
  </p>
</div>

---

## Overview

In multi-person households, groceries and supplies are routinely purchased across supermarkets, wholesalers, bakeries, and pharmacies. Standard budgeting apps only record lump sums, ignoring item-level pricing, package size variances, inventory depletion, and fair cost sharing.

**Pechincha** solves this end-to-end by automating receipt capture across web, mobile, Telegram, and AI agents, standardizing item pricing into normalized metrics (`R$/kg`, `R$/L`, `R$/unit`), forecasting household pantry depletion, and settling shared expenses via Pix:

- **True Unit Cost Comparison**: Compare normalized prices across stores regardless of package size (1 kg vs. 5 kg vs. multi-pack), accounting for item and receipt discounts.
- **Price Oscillation Detection**: Track price shifts across 4 monthly cycles (days 1–7, 8–14, 15–21, 22–31) to find the best buying windows.
- **Smart Pantry Predictor**: Estimate remaining days for monitored household staples and dispatch proactive replenishment alerts via Telegram.
- **Household Split & Pix Settlement**: Calculate net balances with configurable split weights and settle debts using EMVCo/BACEN Pix QR Codes (*Pix Copia e Cola*).
- **Multi-Channel Capture**: Log receipts via the web dashboard, native mobile app (offline-capable shopping list, camera scanner, voice notes), Telegram bot, or MCP-enabled AI agents.

---

## Applications

This monorepo contains three applications sharing a single REST API and domain model:

| Application | Stack | Documentation |
| :--- | :--- | :--- |
| **[Backend](backend/)** | Go 1.27, Gin, PostgreSQL 16 + `pgvector`, Gemini AI, MCP, Telegram Bot | [backend/README.md](backend/README.md) |
| **[Frontend Web](frontend/)** | Svelte 5 (Runes), TypeScript, Tailwind CSS v4, Vite 8, Leaflet | [frontend/README.md](frontend/README.md) |
| **[Mobile App](mobile/)** | React Native, Expo SDK 58, Expo Router, NativeWind | [mobile/README.md](mobile/README.md) |

---

## Key Features

- **Multimodal AI Ingestion**: Parse receipt photos, PDFs, and voice audio notes using Google Gemini (`gemini-3.8-flash` with automatic model fallback) into editable purchase drafts.
- **Unit Price Normalization & Discounts**: Convert package sizes into baseline metrics (`R$/kg`, `R$/L`, `R$/unit`) while factoring in item-level and receipt-level discounts.
- **Semantic Product Deduplication (`pgvector`)**: Map raw invoice labels (e.g., `"ARROZ TP1 5KG"`) to canonical catalog products (`"Arroz Branco"`) using 768-dimensional `gemini-embedding-001` vectors and HNSW cosine similarity.
- **Smart Pantry Predictor**: Compute average consumption intervals per canonical product, classify items as `IN_STOCK`, `RUNNING_LOW`, or `OUT_OF_STOCK`, support manual overrides, and trigger periodic Telegram alerts every 4 hours.
- **Household Expense Splitting & Pix**: Track shared vs. personal purchases (`is_shared`), configure resident split weights (`split_weight`), compute minimum-transfer settlements, generate standard EMVCo/BACEN Pix BR Codes and SVG QR codes, and log completed transfers.
- **Temporal Price Trends & Opportunity Engine**: Analyze 4 monthly price windows and highlight the best retailer and historical savings percentage per product.
- **Smart Shopping List (Offline-First on Mobile)**: Group needed items by cheapest store using live catalog prices and pantry alerts, with local caching on mobile for grocery-aisle usage without signal.
- **Live NFC-e QR Scanning & SEFAZ Integration**: Scan Brazilian NFC-e QR codes with IBGE + Mod-11 validation on web (`html5-qrcode`) and mobile (`expo-camera`), with duplicate fiscal key protection.
- **Automatic Store Enrichment (CNPJ & CEP)**: Look up business registration via OpenCNPJ and addresses via ViaCEP, paired with Leaflet geolocation picking on web.
- **Agent-Ready MCP Server & Telegram Bot**: Native STDIO Model Context Protocol server for AI assistants and an interactive Telegram bot supporting photos, PDFs, voice notes, 44-digit keys, `/resumo`, and `/rateio` (Pix).
- **Production Observability & Hardening**: Prometheus metrics (`/metrics`), OpenTelemetry tracing (Jaeger), Grafana dashboards, Basic-Auth-protected `pprof`, business timezone alignment (`APP_TIMEZONE`), IP rate limiting, strict CORS, and security headers.

---

## Architecture

The backend enforces **Hexagonal Architecture** (Ports and Adapters), isolating core domain rules from HTTP frameworks, databases, and third-party APIs.

```mermaid
flowchart TD
    subgraph Clients["Clients & Driving Adapters"]
        WEB["Web App\n(Svelte 5 SPA)"]
        MOB["Mobile App\n(Expo / React Native)"]
        HTTP["Gin REST API\n(/api/v1/...)"]
        MCP["MCP Server (STDIO)\n(mark3labs/mcp-go)"]
        TG["Telegram Bot\n(Long Polling + Alerts)"]
    end

    subgraph CoreDomain["Core Domain & Services"]
        PUC["PurchaseService"]
        AUC["AnalyticsService"]
        PAN["PantryService\n(+ 4h Alert Scheduler)"]
        SET["SettlementService\n(+ Pix BR Code)"]
        UUC["UserService & AuthService"]
    end

    subgraph DrivenAdapters["Driven Adapters"]
        PG["PostgreSQL 16 + pgvector\n(pgx/v5 & HNSW Index)"]
        GEM["Google Gemini\n(Vision, Audio & Embeddings)"]
        EXT["SEFAZ / OpenCNPJ / ViaCEP"]
    end

    WEB & MOB --> HTTP
    HTTP --> PUC & AUC & PAN & SET & UUC
    MCP --> PUC & AUC & UUC
    TG --> PUC & AUC & PAN & SET & UUC
    PUC & AUC & PAN & SET & UUC --> PG
    PUC & AUC --> GEM
    PUC & HTTP --> EXT
```

### Directory Structure

```text
ComprasResidenciais/
├── backend/                      # Go 1.27 REST API, MCP server, Telegram bot & Fly.io config
│   ├── cmd/
│   │   ├── server/               # Gin REST HTTP server + background schedulers
│   │   └── mcp/                  # STDIO Model Context Protocol server
│   ├── internal/
│   │   ├── core/                 # Domain entities, timezone rules, ports & services
│   │   ├── adapters/             # HTTP, MCP, Telegram, Postgres, Gemini, SEFAZ, OpenCNPJ, ViaCEP
│   │   ├── observability/        # slog, Prometheus, OpenTelemetry tracing & pprof
│   │   └── config/               # Environment loading & validation
│   ├── Dockerfile                # Multi-stage distroless production image
│   └── fly.toml                  # Fly.io deployment configuration
├── frontend/                     # Svelte 5 web dashboard (Cloudflare Pages ready)
│   ├── src/
│   │   ├── components/           # Dashboard, Purchases, Pantry, Shopping List, Settlement, Stores
│   │   └── lib/                  # Typed API client, auth store, NFC-e, CNPJ/CEP, QR & date utils
│   └── public/                   # Brand favicon, OG image, robots.txt & sitemap.xml
├── mobile/                       # React Native + Expo SDK 58 native Android/iOS app
│   ├── app/                      # Expo Router tabs (Compras, Lista, Escanear, Despensa, Divisão) & modals
│   ├── components/               # Auth screen & server URL modal
│   ├── contexts/                 # JWT session context
│   └── services/                 # API client, offline cache, NFC-e, Pix QR & unit tests
├── monitoring/                   # Prometheus scrape/alert configs & provisioned Grafana dashboards
└── docker-compose.yml            # PostgreSQL 16 (pgvector) + optional observability stack
```

---

## Tech Stack

| Layer | Technologies |
| :--- | :--- |
| **Backend Core** | Go 1.27, Hexagonal Architecture, `gin-gonic/gin`, `jackc/pgx/v5` |
| **Database & Vector Search** | PostgreSQL 16, `pgvector` extension (768-dim HNSW Cosine Index) |
| **AI / Machine Learning** | Google Gemini (`gemini-3.8-flash`, `gemini-embedding-001`) |
| **External Integrations** | `mark3labs/mcp-go` (STDIO), Telegram Bot API, SEFAZ NFC-e, OpenCNPJ, ViaCEP |
| **Web Frontend** | Svelte 5 (Runes), TypeScript ~6.0, Tailwind CSS v4, Vite 8, Leaflet, `html5-qrcode`, `qrcode` |
| **Mobile App** | React Native 0.88, Expo SDK 58, Expo Router, NativeWind, `expo-camera`, `expo-audio`, `expo-secure-store` |
| **Observability** | OpenTelemetry Go SDK, Prometheus, Grafana, Jaeger, `log/slog`, Go `pprof` |
| **Docs & Security** | Swagger / OpenAPI (`swaggo`), JWT auth, strict CORS, IP rate limiting, security headers |

---

## Getting Started

### Prerequisites

- [Go 1.27+](https://golang.org/dl/)
- [Node.js 20+](https://nodejs.org/) and npm
- [Docker & Docker Compose](https://www.docker.com/)
- (Optional) [Google Gemini API Key](https://aistudio.google.com/) for receipt OCR, audio parsing, and semantic embeddings

### Step 1: Start the Database

Launch PostgreSQL 16 with `pgvector`:

```bash
docker compose up -d postgres
```

> [!NOTE]
> Schema tables, constraints, and HNSW vector indexes are applied automatically via `RunAutoMigrations` on backend startup.

### Step 2: Configure Environment Variables

```bash
cp backend/.env.example backend/.env
```

Minimal local `backend/.env`:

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
> Without `GEMINI_API_KEY`, manual purchases, pantry forecasting, expense splitting, catalog search, and pricing analytics remain fully functional while multimodal extraction and semantic embeddings run in fallback mode.

### Step 3: Run the Backend Server

```bash
cd backend
go run cmd/server/main.go
```

The REST API listens on `http://localhost:8080`:
- Swagger UI: `http://localhost:8080/swagger/index.html` (or `/docs`)
- Prometheus metrics: `http://localhost:8080/metrics`

### Step 4: Run the Web Frontend

```bash
cd frontend
npm install
npm run dev
```

Open `http://localhost:5173`. Vite proxies all `/api` requests to `http://127.0.0.1:8080` automatically.

> [!TIP]
> To test camera-based NFC-e QR scanning from a phone on your local Wi-Fi, run `npm run dev:https -- --host` so mobile browsers grant camera permissions over HTTPS.

### Step 5: Run the Mobile App (Optional)

```bash
cd mobile
npm install
npx expo start
```

Scan the terminal QR code with **Expo Go** or press `a` / `i` for Android/iOS emulators. See [mobile/README.md](mobile/README.md) for API URL discovery and EAS builds.

---

## Integration Surfaces

### Model Context Protocol (MCP)

Pechincha includes a native STDIO MCP server (`backend/cmd/mcp`) so AI clients (Claude Desktop, Cursor) can query normalized prices, parse receipts, and register purchases.

Add to your `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "pechincha": {
      "command": "go",
      "args": ["run", "C:/Projetos/Go/ComprasResidenciais/backend/cmd/mcp/main.go"],
      "env": {
        "DATABASE_URL": "postgres://postgres:postgrespassword@localhost:5432/compras_residenciais?sslmode=disable",
        "GEMINI_API_KEY": "your_gemini_api_key_here"
      }
    }
  }
}
```

| Tool | Description |
| :--- | :--- |
| `parse_receipt_image` | Parses a base64 receipt image/PDF (up to 10 MB) into an itemized draft with normalized prices. |
| `compare_item_prices` | Retrieves the cheapest store and historical unit pricing for a canonical product. |
| `get_monthly_price_trends` | Returns average price oscillation across 4 monthly cycles (days 1–7, 8–14, 15–21, 22–31). |
| `confirm_purchase` | Confirms a draft purchase and assigns it to a household resident. |
| `list_household_users` | Lists all registered household residents. |
| `delete_household_user` | Deletes or soft-blocks a resident while preserving purchase history. |
| `get_global_monthly_summary` | Returns current month spending, per-resident share, and top stores. |
| `create_manual_purchase` | Directly records a multi-item purchase. |

### Telegram Bot

1. Create a bot via [@BotFather](https://t.me/BotFather) and set `TELEGRAM_BOT_TOKEN` in `backend/.env`.
2. In the web UI under **Racha da Casa** (Residents), click **Conectar Telegram** to generate an 8-character pairing code.
3. Send `/vincular <CODE>` (e.g., `/vincular K7QX2M4D`) to your bot.

Supported interactions:
- **Receipt Capture**: Send receipt photos, PDFs, voice notes (*"Comprei 2 quilos de carne por 50 reais"*), or 44-digit NFC-e access keys, then confirm drafts via inline buttons.
- **Commands**: `/status` (linked profile), `/resumo` (monthly spend & top stores), `/rateio` / `/pix` / `/splitwise` (household balance & Pix suggestions), `/ajuda`.
- **Proactive Alerts**: Automatic notifications when monitored pantry items are running low or out of stock.

> [!WARNING]
> Never reuse the same `TELEGRAM_BOT_TOKEN` across local development and production simultaneously. Telegram long-polling rejects concurrent consumers with HTTP 409 conflicts.

### Observability Stack

Start Prometheus, Jaeger, and Grafana locally:

```bash
docker compose --profile monitoring up -d
```

| Service | URL | Notes |
| :--- | :--- | :--- |
| **Grafana** | `http://localhost:3000` | Anonymous Admin with pre-provisioned HTTP, latency, and DB pool dashboards |
| **Prometheus** | `http://localhost:9090` | Scrapes `/metrics` every 5s with alert rules |
| **Jaeger UI** | `http://localhost:16686` | OpenTelemetry distributed trace visualization |
| **Go `pprof`** | `http://localhost:8080/debug/pprof/` | Protected via HTTP Basic Auth; requires `PPROF_PASSWORD` to be explicitly set |

---

## API Reference

The REST API is mounted under `/api/v1` with interactive Swagger docs at `/swagger/index.html`.

| Category | Method & Path | Description |
| :--- | :--- | :--- |
| **System** | `GET /api/v1/health` | Operational health status and timestamp |
| **Auth** | `POST /api/v1/auth/login` | Authenticate resident and issue JWT (rate-limited) |
| | `POST /api/v1/auth/setup-admin` | Bootstrap initial household administrator (rate-limited) |
| | `GET /api/v1/auth/status` | Check whether an initial administrator exists |
| | `GET /api/v1/auth/me` | Fetch authenticated user profile |
| **Users** | `GET /api/v1/users` · `POST /api/v1/users` | List or create household residents |
| | `PUT /api/v1/users/:id` · `DELETE /api/v1/users/:id` | Update resident or delete/soft-block (Admin for delete) |
| | `POST /api/v1/users/:id/telegram-token` · `DELETE /api/v1/users/:id/telegram` | Generate 8-char Telegram link code or unlink chat |
| | `PATCH /api/v1/users/:id/split-config` | Update resident Pix key and expense split weight |
| **Stores** | `GET /api/v1/stores` · `POST /api/v1/stores` | List or register stores |
| | `PUT /api/v1/stores/:id` · `DELETE /api/v1/stores/:id` | Update or remove store |
| | `GET /api/v1/cnpj/:cnpj` · `GET /api/v1/cep/:cep` | Look up Brazilian CNPJ (OpenCNPJ) and CEP (ViaCEP) |
| **Purchases** | `GET /api/v1/purchases` · `GET /api/v1/purchases/:id` | List or inspect purchases with itemized breakdowns |
| | `POST /api/v1/purchases/upload` | Upload receipt photo/PDF/audio for AI extraction (rate-limited) |
| | `POST /api/v1/purchases/sefaz` · `POST /api/v1/purchases/manual` | Ingest 44-digit NFC-e fiscal key or create manual purchase |
| | `PUT /api/v1/purchases/:id/confirm` · `PATCH /api/v1/purchases/:id/shared` | Confirm draft or toggle shared-expense flag (`is_shared`) |
| | `PUT /api/v1/purchases/:id` · `DELETE /api/v1/purchases/:id` | Edit or delete purchase (Admin) |
| | `DELETE /api/v1/purchases/:id/items/:itemId` | Remove individual purchase item (Admin) |
| **Analytics** | `GET /api/v1/analytics/search-products?q={query}` | Semantic product search across canonical catalog |
| | `GET /api/v1/analytics/catalog-prices` | Catalog items with best normalized unit prices |
| | `GET /api/v1/analytics/price-comparison/:productId` | Cross-store normalized unit price comparison |
| | `GET /api/v1/analytics/price-oscillation/:productId` | Monthly 4-cycle price oscillation curve |
| | `GET /api/v1/analytics/summary` | Global monthly spending, resident breakdown, and top stores |
| **Pantry** | `GET /api/v1/pantry` | List pantry items with depletion forecasts and status |
| | `PATCH /api/v1/pantry/:id/status` · `PATCH /api/v1/pantry/:id/monitor` | Override pantry status or toggle monitoring |
| | `POST /api/v1/pantry/recalculate` | Trigger on-demand consumption cycle recalculation |
| **Settlement** | `GET /api/v1/settlements/balance` | Household split balance, suggested transfers, and Pix BR Codes |
| | `GET /api/v1/settlements/transfers` · `POST /api/v1/settlements/transfers` | List or record settlement payments between residents |

---

## Deployment

Pechincha is pre-configured for cloud production deployment:

- **Backend (Fly.io)**: Built via multi-stage distroless [backend/Dockerfile](backend/Dockerfile) and deployed with [backend/fly.toml](backend/fly.toml) in region `sjc` (always-on single machine for Telegram long-polling and the in-memory pantry scheduler).
- **Database (Supabase)**: Managed PostgreSQL 16 with `pgvector` in `us-west-2`, connected via `DATABASE_URL`.
- **Frontend (Cloudflare Pages)**: Static Svelte 5 bundle pointed at the Fly.io backend via `VITE_API_URL`, with `CORS_ALLOWED_ORIGINS` whitelisting the Pages domain.
- **Mobile (EAS Build)**: Native Android/iOS builds via Expo Application Services configured against the production API URL.

---

## Configuration

| Variable | Default | Description |
| :--- | :--- | :--- |
| `PORT` | `8080` | HTTP port for the Gin REST server. |
| `DATABASE_URL` | _(required)_ | PostgreSQL connection string (`pgvector` enabled). |
| `JWT_SECRET` | _(ephemeral in dev)_ | JWT signing secret (required in `GIN_MODE=release`; 32+ chars recommended). |
| `CORS_ALLOWED_ORIGINS` | `localhost:5173,3000,8080` | Comma-separated list of allowed CORS origins. |
| `APP_TIMEZONE` | `America/Sao_Paulo` | IANA business timezone for monthly analytics and receipt date parsing. |
| `GEMINI_API_KEY` | _(empty)_ | Google Gemini API key for multimodal extraction and embeddings. |
| `GEMINI_MODEL` | `gemini-3.8-flash` | Primary Gemini model (falls back automatically on transient errors). |
| `TELEGRAM_BOT_TOKEN` | _(empty)_ | Bot token for optional Telegram integration. |
| `SEFAZ_CERT_PATH` | _(empty)_ | Optional path to A1 PKCS#12 certificate for SEFAZ mTLS. |
| `SEFAZ_CERT_PASSWORD` | _(empty)_ | Optional password for A1 certificate. |
| `LOG_LEVEL` | `DEBUG` (dev) / `INFO` (prod) | Structured log verbosity (`DEBUG`, `INFO`, `WARN`, `ERROR`). |
| `LOG_FORMAT` | `text` (dev) / `json` (prod) | Structured log output format (`text` or `json`). |
| `OTEL_SERVICE_NAME` | `compras-residenciais` | OpenTelemetry service identifier. |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | _(empty)_ | OTLP gRPC endpoint (e.g., `localhost:4317`) to enable trace export. |
| `OTEL_EXPORTER_OTLP_INSECURE` | `true` | Disable TLS for local/internal OTLP exporters. |
| `OTEL_TRACE_SAMPLE_RATE` | `1.0` (dev) / `0.2` (prod) | Trace sampling ratio (`0.0` to `1.0`). |
| `PPROF_ENABLED` | `true` (dev) / `false` (prod) | Enables `/debug/pprof` routes only when `PPROF_PASSWORD` is also set. |
| `PPROF_USER` | `admin` | HTTP Basic Auth username for `pprof`. |
| `PPROF_PASSWORD` | _(empty)_ | Required password to activate `/debug/pprof` routes. |
| `VITE_API_URL` | `/api/v1` | _(Frontend)_ Base API URL for cross-origin production builds. |
| `EXPO_PUBLIC_API_URL` | _(auto-detected in dev)_ | _(Mobile)_ Default API URL override for Expo builds. |
