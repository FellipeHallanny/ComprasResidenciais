# ComprasResidenciais (Pechincha)

Household purchase tracker: NFC-e receipts, pantry, price analytics, shared-expense settlement (Pix).

## Stack
- `backend/`: Go 1.27, Gin, PostgreSQL 16 + pgvector, Gemini (vision/audio/embeddings), Telegram bot, MCP server (`cmd/mcp`), Swagger via swag. Deployed on Fly.io (`fly.toml`) with Supabase Postgres.
- `frontend/`: Svelte 5 (runes) + Vite + Tailwind 4, TypeScript. Deployed on Cloudflare Pages.
- `mobile/`: Expo Router (React Native) + NativeWind, TypeScript.
- Root `docker-compose.yml`: postgres + optional `monitoring` profile (Prometheus, Grafana, Jaeger): `docker compose --profile monitoring up -d`.

## Architecture (backend, hexagonal)
- `internal/core/domain` entities and pure rules; `internal/core/ports` interfaces; `internal/core/services` use cases.
- `internal/adapters/`: `handlers/{http,mcp,telegram}`, `repositories/postgres`, `ai/gemini`, `cep/viacep`, `cnpj/opencnpj`, `sefaz`.
- Config from env vars in `internal/config` (see README "Configuration"); local env in `backend/.env` (copy from `.env.example`).
- Frontend and mobile duplicate some helpers (CEP/CNPJ masks, NFC-e parsing, QR code, dates): when changing one, check the other.

## Run locally
- DB: `docker compose up -d postgres` (repo root).
- Backend (from `backend/`): `go run cmd/server/main.go` → `http://localhost:8080`, Swagger at `/swagger/index.html`.
- Frontend (from `frontend/`): `npm install`, `npm run dev` (proxies `/api` to :8080); `npm run dev:https -- --host` for phone camera testing.
- Mobile (from `mobile/`): `npm start` (Expo).

## Checks
- Backend (from `backend/`): `go vet ./...` and `go test ./...`. The postgres integration test only runs with `TEST_DATABASE_URL` set, e.g. `docker run --rm -d -p 55432:5432 -e POSTGRES_PASSWORD=it -e POSTGRES_DB=it pgvector/pgvector:pg16` and `TEST_DATABASE_URL=postgres://postgres:it@localhost:55432/it?sslmode=disable`.
- After changing HTTP handlers or their swag comments, regenerate docs: `swag init -g cmd/server/main.go -o docs` (in `backend/`).
- Frontend (from `frontend/`): `npx svelte-check --tsconfig ./tsconfig.app.json` (or `npm run check`, which also type-checks the node config).
- Mobile (from `mobile/`): `npx tsc --noEmit` and `npm test` (node test runner on `services/__tests__`).

## Rules
- There is no endpoint that wipes the database (the old `/admin/reset-database` was removed). Never truncate or reset the real database; for tests use a throwaway container.
- Schema changes go in `RunAutoMigrations` (`backend/internal/adapters/repositories/postgres/postgres_repos.go`), applied on startup. Ignore the root `migrations/` folder: it only holds an empty leftover directory.
- Never reuse the prod Telegram bot token locally: two processes on one token get 409 errors and lose messages.
- Svelte code uses Svelte 5 runes (`$state`, `$derived`, `$props`), not Svelte 4 stores/slots; see `skill-svelte5.md`.
- Production pending items are tracked in `docs/pendencias-producao.md`.
- Files use CRLF; `gofmt -l` flags them only for that, git normalizes it. Python is not installed on this machine.

## Agent skills

### Issue tracker

Issues and specs live in GitHub Issues (`gh` CLI); external PRs are not a triage surface. See `docs/agents/issue-tracker.md`.

### Triage labels

Default labels: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.
