<div align="center">
  <img src="frontend/public/favicon.svg" width="80" height="80" alt="Logotipo do Pechincha: sacola de compras verde sorridente com selo âmbar de economia" />

  # Pechincha

  **Plataforma inteligente de compras domésticas, normalização de preços, despensa preditiva e rateio com Pix.**

  [![Go 1.27](https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go)](https://golang.org)
  [![Svelte 5](https://img.shields.io/badge/Svelte-5-FF3E00?style=flat-square&logo=svelte)](https://svelte.dev)
  [![Expo SDK 58](https://img.shields.io/badge/Expo-SDK_58-000020?style=flat-square&logo=expo)](https://expo.dev)
  [![PostgreSQL 16+ com pgvector](https://img.shields.io/badge/PostgreSQL-16%2B_pgvector-4169E1?style=flat-square&logo=postgresql)](https://www.postgresql.org/)
  [![Model Context Protocol (MCP) Habilitado](https://img.shields.io/badge/MCP-Habilitado-9B51E0?style=flat-square)](https://modelcontextprotocol.io/)
  [![OpenTelemetry Habilitado](https://img.shields.io/badge/OpenTelemetry-Habilitado-F5A800?style=flat-square&logo=opentelemetry)](https://opentelemetry.io/)

  [English](README.md) • [Português (Brasil)](README.pt-BR.md)

  <p>
    <a href="#visão-geral">Visão Geral</a> •
    <a href="#aplicações">Aplicações</a> •
    <a href="#principais-funcionalidades">Principais Funcionalidades</a> •
    <a href="#arquitetura">Arquitetura</a> •
    <a href="#stack-tecnológica">Stack Tecnológica</a> •
    <a href="#primeiros-passos">Primeiros Passos</a> •
    <a href="#interfaces-e-integrações">Interfaces e Integrações</a> •
    <a href="#referência-da-api">Referência da API</a> •
    <a href="#deploy">Deploy</a> •
    <a href="#configuração">Configuração</a>
  </p>
</div>

---

## Visão Geral

Em residências com múltiplos moradores, mantimentos e suprimentos são comprados em diferentes supermercados, atacarejos, padarias e farmácias. Aplicativos financeiros tradicionais registram apenas valores consolidados, ignorando preços por item, variações de embalagem, previsão de estoque e divisão justa das despesas.

O **Pechincha** resolve esse ciclo de ponta a ponta automatizando a captura de notas fiscais na web, no aplicativo mobile, no Telegram e via agentes de IA, padronizando preços em grandezas normalizadas (`R$/kg`, `R$/L`, `R$/unidade`), prevendo a reposição da despensa e conciliando o rateio da casa via Pix:

- **Comparação Real por Custo Unitário**: Compare o menor preço normalizado entre estabelecimentos independentemente da embalagem (1 kg vs. 5 kg vs. fardo), já descontando abatimentos por item e no cupom.
- **Detecção de Oscilação Temporal**: Acompanhe a variação de preços em 4 janelas mensais (dias 1–7, 8–14, 15–21, 22–31) para planejar o melhor momento de compra.
- **Despensa Inteligente**: Estime os dias restantes dos itens monitorados da casa e receba alertas preventivos de reposição no Telegram.
- **Racha da Casa & Acertos Pix**: Calcule saldos líquidos com pesos de rateio configuráveis e quite diferenças com QR Code Pix no padrão EMVCo/BACEN (*Pix Copia e Cola*).
- **Captura Multicanal**: Registre compras pelo painel web, aplicativo mobile nativo (com lista offline, scanner de câmera e gravação de voz), bot do Telegram ou agentes de IA via MCP.

---

## Aplicações

Este monorepo reúne três aplicações integradas à mesma API REST e modelo de domínio:

| Aplicação | Stack | Documentação |
| :--- | :--- | :--- |
| **[Backend](backend/)** | Go 1.27, Gin, PostgreSQL 16 + `pgvector`, Gemini AI, MCP, Bot Telegram | [backend/README.md](backend/README.md) |
| **[Frontend Web](frontend/)** | Svelte 5 (Runes), TypeScript, Tailwind CSS v4, Vite 8, Leaflet | [frontend/README.md](frontend/README.md) |
| **[App Mobile](mobile/)** | React Native, Expo SDK 58, Expo Router, NativeWind | [mobile/README.md](mobile/README.md) |

---

## Principais Funcionalidades

- **Captura Multimodal com IA**: Extração de fotos de cupons, PDFs e áudios de voz utilizando Google Gemini (`gemini-3.8-flash` com cadeia automática de fallback) em rascunhos revisáveis.
- **Normalização de Preço Unitário e Descontos**: Conversão de embalagens distintas para métricas-base (`R$/kg`, `R$/L`, `R$/unidade`) considerando descontos por item e no total da nota.
- **Deduplicação Semântica (`pgvector`)**: Agrupamento de descrições brutas de cupom (ex.: `"ARROZ TP1 5KG"`) em produtos canônicos (`"Arroz Branco"`) via embeddings de 768 dimensões (`gemini-embedding-001`) e índice HNSW por distância de cosseno.
- **Despensa Inteligente (Pantry Predictor)**: Cálculo do ciclo médio de consumo por produto, classificação em `IN_STOCK`, `RUNNING_LOW` ou `OUT_OF_STOCK`, ajuste manual de status e agendador a cada 4 horas com alertas no Telegram.
- **Rateio Financeiro Doméstico e Pix**: Marcação de compras compartilhadas ou individuais (`is_shared`), pesos de divisão por morador (`split_weight`), cálculo mínimo de transferências, geração de BR Code EMVCo/BACEN e QR Code Pix em SVG, além de histórico de quitações.
- **Tendências Temporais e Motor de Oportunidades**: Curva de oscilação em 4 períodos mensais e destaque do estabelecimento mais econômico e percentual histórico de economia.
- **Lista de Compras Inteligente (Offline-First no Mobile)**: Agrupamento por estabelecimento mais barato integrado ao catálogo real e aos alertas da despensa, com cache local no celular para uso sem sinal no supermercado.
- **Scanner de QR Code NFC-e e SEFAZ**: Leitura direta pela câmera na web (`html5-qrcode`) e no mobile (`expo-camera`) com validação IBGE + módulo 11 e proteção contra duplicidade de chave fiscal.
- **Cadastro Assistido de Lojas (CNPJ e CEP)**: Consulta automática de CNPJ (OpenCNPJ) e CEP (ViaCEP), combinada com seleção de localização em mapa Leaflet na web.
- **Servidor MCP e Bot do Telegram**: Servidor STDIO nativo para assistentes de IA e bot interativo no Telegram com suporte a fotos, PDFs, áudios, chaves de 44 dígitos, `/resumo`, `/rateio` (Pix) e botões inline de confirmação.
- **Observabilidade e Segurança de Produção**: Métricas Prometheus (`/metrics`), tracing OpenTelemetry (Jaeger), dashboards Grafana, `pprof` protegido por Basic Auth, fuso horário de negócio (`APP_TIMEZONE`), rate limiting por IP, CORS estrito e cabeçalhos de segurança.

---

## Arquitetura

O backend implementa **Arquitetura Hexagonal** (Ports and Adapters), isolando as regras centrais de negócio de frameworks HTTP, bancos de dados e APIs externas.

```mermaid
flowchart TD
    subgraph Clients["Clientes & Adaptadores Primários"]
        WEB["Web App\n(Svelte 5 SPA)"]
        MOB["App Mobile\n(Expo / React Native)"]
        HTTP["API REST Gin\n(/api/v1/...)"]
        MCP["Servidor MCP (STDIO)\n(mark3labs/mcp-go)"]
        TG["Bot do Telegram\n(Long Polling + Alertas)"]
    end

    subgraph CoreDomain["Núcleo de Domínio & Serviços"]
        PUC["PurchaseService"]
        AUC["AnalyticsService"]
        PAN["PantryService\n(+ Scheduler 4h)"]
        SET["SettlementService\n(+ BR Code Pix)"]
        UUC["UserService & AuthService"]
    end

    subgraph DrivenAdapters["Adaptadores Secundários"]
        PG["PostgreSQL 16 + pgvector\n(pgx/v5 & Índice HNSW)"]
        GEM["Google Gemini\n(Visão, Áudio & Embeddings)"]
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

### Estrutura de Diretórios

```text
ComprasResidenciais/
├── backend/                      # API REST Go 1.27, servidor MCP, bot Telegram e config Fly.io
│   ├── cmd/
│   │   ├── server/               # Servidor HTTP Gin + agendadores em segundo plano
│   │   └── mcp/                  # Servidor STDIO Model Context Protocol
│   ├── internal/
│   │   ├── core/                 # Entidades, regras de timezone, portas e serviços
│   │   ├── adapters/             # HTTP, MCP, Telegram, Postgres, Gemini, SEFAZ, OpenCNPJ, ViaCEP
│   │   ├── observability/        # slog, Prometheus, tracing OpenTelemetry e pprof
│   │   └── config/               # Carregamento e validação de variáveis de ambiente
│   ├── Dockerfile                # Imagem distroless multi-stage para produção
│   └── fly.toml                  # Configuração de deploy no Fly.io
├── frontend/                     # Painel web Svelte 5 (pronto para Cloudflare Pages)
│   ├── src/
│   │   ├── components/           # Preços, Compras, Despensa, Lista, Racha/Pix e Lojas
│   │   └── lib/                  # Cliente API tipado, auth, NFC-e, CNPJ/CEP, QR Code e datas
│   └── public/                   # Favicon, imagem Open Graph, robots.txt e sitemap.xml
├── mobile/                       # App nativo Android/iOS com React Native + Expo SDK 58
│   ├── app/                      # Abas Expo Router (Compras, Lista, Escanear, Despensa, Divisão) e modais
│   ├── components/               # Tela de autenticação e modal de URL do servidor
│   ├── contexts/                 # Contexto de sessão JWT
│   └── services/                 # Cliente API, cache offline, NFC-e, QR Pix e testes unitários
├── monitoring/                   # Configurações Prometheus/alertas e dashboards Grafana provisionados
└── docker-compose.yml            # PostgreSQL 16 (pgvector) + stack opcional de observabilidade
```

---

## Stack Tecnológica

| Camada | Tecnologias |
| :--- | :--- |
| **Backend Core** | Go 1.27, Arquitetura Hexagonal, `gin-gonic/gin`, `jackc/pgx/v5` |
| **Banco e Busca Vetorial** | PostgreSQL 16, extensão `pgvector` (Índice HNSW por Cosseno, 768 dims) |
| **IA / Machine Learning** | Google Gemini (`gemini-3.8-flash`, `gemini-embedding-001`) |
| **Integrações Externas** | `mark3labs/mcp-go` (STDIO), Telegram Bot API, SEFAZ NFC-e, OpenCNPJ, ViaCEP |
| **Frontend Web** | Svelte 5 (Runes), TypeScript ~6.0, Tailwind CSS v4, Vite 8, Leaflet, `html5-qrcode`, `qrcode` |
| **App Mobile** | React Native 0.88, Expo SDK 58, Expo Router, NativeWind, `expo-camera`, `expo-audio`, `expo-secure-store` |
| **Observabilidade** | OpenTelemetry Go SDK, Prometheus, Grafana, Jaeger, `log/slog`, Go `pprof` |
| **Documentação e Segurança** | Swagger / OpenAPI (`swaggo`), autenticação JWT, CORS estrito, rate limiting por IP, security headers |

---

## Primeiros Passos

### Pré-requisitos

- [Go 1.27+](https://golang.org/dl/)
- [Node.js 20+](https://nodejs.org/) e npm
- [Docker e Docker Compose](https://www.docker.com/)
- (Opcional) [Chave de API do Google Gemini](https://aistudio.google.com/) para OCR de cupons, extração de áudio e busca semântica

### Passo 1: Iniciar o Banco de Dados

Suba o PostgreSQL 16 com `pgvector`:

```bash
docker compose up -d postgres
```

> [!NOTE]
> As tabelas, restrições e índices vetoriais HNSW são aplicados automaticamente via `RunAutoMigrations` na inicialização do backend.

### Passo 2: Configurar Variáveis de Ambiente

```bash
cp backend/.env.example backend/.env
```

Configuração mínima local em `backend/.env`:

```env
PORT=8080
DATABASE_URL=postgres://postgres:postgrespassword@localhost:5432/compras_residenciais?sslmode=disable
JWT_SECRET=defina-uma-chave-secreta-com-pelo-menos-32-caracteres
GEMINI_API_KEY=sua_chave_gemini_aqui
GEMINI_MODEL=gemini-3.8-flash

# Bot do Telegram (Opcional)
TELEGRAM_BOT_TOKEN=
```

> [!TIP]
> Sem `GEMINI_API_KEY`, o cadastro manual de compras, despensa inteligente, rateio/Pix, busca no catálogo e análise de preços continuam operando normalmente enquanto visão, voz e embeddings ficam em modo de contingência.

### Passo 3: Executar o Servidor Backend

```bash
cd backend
go run cmd/server/main.go
```

A API REST fica disponível em `http://localhost:8080`:
- Swagger UI: `http://localhost:8080/swagger/index.html` (ou `/docs`)
- Métricas Prometheus: `http://localhost:8080/metrics`

### Passo 4: Executar o Frontend Web

```bash
cd frontend
npm install
npm run dev
```

Acesse `http://localhost:5173`. O Vite redireciona automaticamente todas as chamadas `/api` para `http://127.0.0.1:8080`.

> [!TIP]
> Para testar o leitor de QR Code pela câmera do celular na rede local, execute `npm run dev:https -- --host`, pois navegadores mobile exigem HTTPS para liberar a câmera.

### Passo 5: Executar o App Mobile (Opcional)

```bash
cd mobile
npm install
npx expo start
```

Escaneie o QR Code no terminal com o **Expo Go** ou pressione `a` / `i` para emuladores Android/iOS. Consulte [mobile/README.md](mobile/README.md) para detalhes de URL da API e builds EAS.

---

## Interfaces e Integrações

### Model Context Protocol (MCP)

O Pechincha inclui um servidor MCP nativo via STDIO (`backend/cmd/mcp`) para que clientes de IA (Claude Desktop, Cursor) consultem preços normalizados, extraiam notas fiscais e registrem compras.

Adicione ao `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "pechincha": {
      "command": "go",
      "args": ["run", "C:/Projetos/Go/ComprasResidenciais/backend/cmd/mcp/main.go"],
      "env": {
        "DATABASE_URL": "postgres://postgres:postgrespassword@localhost:5432/compras_residenciais?sslmode=disable",
        "GEMINI_API_KEY": "sua_chave_gemini_aqui"
      }
    }
  }
}
```

| Ferramenta | Descrição |
| :--- | :--- |
| `parse_receipt_image` | Analisa imagem/PDF em base64 (até 10 MB) e gera rascunho com preços unitários normalizados. |
| `compare_item_prices` | Localiza o mercado mais barato e o histórico de preço unitário de um produto canônico. |
| `get_monthly_price_trends` | Retorna a oscilação de preço médio nos 4 ciclos do mês (dias 1–7, 8–14, 15–21, 22–31). |
| `confirm_purchase` | Confirma uma compra em rascunho associando o morador comprador. |
| `list_household_users` | Lista todos os moradores cadastrados na residência. |
| `delete_household_user` | Remove ou bloqueia o morador preservando o histórico de compras. |
| `get_global_monthly_summary` | Retorna gastos do mês atual, partilha por morador e mercados mais visitados. |
| `create_manual_purchase` | Registra diretamente uma compra com múltiplos itens. |

### Bot do Telegram

1. Crie um bot no [@BotFather](https://t.me/BotFather) e defina `TELEGRAM_BOT_TOKEN` em `backend/.env`.
2. No painel web, abra **Racha da Casa** (Moradores) e clique em **Conectar Telegram** para gerar o código de 8 caracteres.
3. Envie `/vincular <CODIGO>` (ex.: `/vincular K7QX2M4D`) para o seu bot.

Interações suportadas:
- **Captura de Compras**: Envie fotos de cupons, PDFs, áudios de voz (*"Comprei 2 quilos de carne por 50 reais"*) ou chaves de acesso NFC-e de 44 dígitos, com revisão e confirmação por botões inline.
- **Comandos**: `/status` (perfil vinculado), `/resumo` (gastos do mês e top mercados), `/rateio` / `/pix` / `/splitwise` (balanço da casa e sugestões Pix), `/ajuda`.
- **Alertas Proativos**: Notificações automáticas quando itens monitorados da despensa entram em nível baixo ou acabam.

> [!WARNING]
> Nunca reutilize o mesmo `TELEGRAM_BOT_TOKEN` em desenvolvimento local e produção ao mesmo tempo. O long-polling do Telegram rejeita consumidores concorrentes com erro HTTP 409.

### Stack de Observabilidade

Suba Prometheus, Jaeger e Grafana localmente:

```bash
docker compose --profile monitoring up -d
```

| Serviço | URL | Observações |
| :--- | :--- | :--- |
| **Grafana** | `http://localhost:3000` | Administrador anônimo com painéis pré-provisionados de HTTP, latência e pool do banco |
| **Prometheus** | `http://localhost:9090` | Coleta `/metrics` a cada 5s com regras de alertas |
| **Jaeger UI** | `http://localhost:16686` | Visualização de traces distribuídos OpenTelemetry |
| **Go `pprof`** | `http://localhost:8080/debug/pprof/` | Protegido por HTTP Basic Auth; só é ativado com `PPROF_PASSWORD` definido |

---

## Referência da API

A API REST opera em `/api/v1` com documentação interativa Swagger em `/swagger/index.html`.

| Categoria | Método e Caminho | Descrição |
| :--- | :--- | :--- |
| **Sistema** | `GET /api/v1/health` | Status operacional do serviço e timestamp atual |
| **Autenticação** | `POST /api/v1/auth/login` | Autentica morador e emite JWT (com rate limit) |
| | `POST /api/v1/auth/setup-admin` | Cadastra o primeiro administrador do sistema (com rate limit) |
| | `GET /api/v1/auth/status` | Verifica se já existe administrador cadastrado |
| | `GET /api/v1/auth/me` | Retorna o perfil do morador autenticado |
| **Moradores** | `GET /api/v1/users` · `POST /api/v1/users` | Lista ou cadastra moradores |
| | `PUT /api/v1/users/:id` · `DELETE /api/v1/users/:id` | Atualiza morador ou remove/bloqueia (Admin para exclusão) |
| | `POST /api/v1/users/:id/telegram-token` · `DELETE /api/v1/users/:id/telegram` | Gera código de 8 caracteres ou desvincula Telegram |
| | `PATCH /api/v1/users/:id/split-config` | Configura chave Pix e peso de rateio do morador |
| **Estabelecimentos** | `GET /api/v1/stores` · `POST /api/v1/stores` | Lista ou cadastra estabelecimentos |
| | `PUT /api/v1/stores/:id` · `DELETE /api/v1/stores/:id` | Edita ou exclui estabelecimento |
| | `GET /api/v1/cnpj/:cnpj` · `GET /api/v1/cep/:cep` | Consulta dados de CNPJ (OpenCNPJ) e CEP (ViaCEP) |
| **Compras** | `GET /api/v1/purchases` · `GET /api/v1/purchases/:id` | Lista ou detalha compras com seus itens |
| | `POST /api/v1/purchases/upload` | Envia foto/PDF/áudio para extração por IA (com rate limit) |
| | `POST /api/v1/purchases/sefaz` · `POST /api/v1/purchases/manual` | Processa chave fiscal de 44 dígitos ou registra compra manual |
| | `PUT /api/v1/purchases/:id/confirm` · `PATCH /api/v1/purchases/:id/shared` | Confirma rascunho ou alterna participação no rateio (`is_shared`) |
| | `PUT /api/v1/purchases/:id` · `DELETE /api/v1/purchases/:id` | Edita ou exclui compra (Admin) |
| | `DELETE /api/v1/purchases/:id/items/:itemId` | Remove um item específico da compra (Admin) |
| **Analytics** | `GET /api/v1/analytics/search-products?q={query}` | Busca semântica de produtos no catálogo canônico |
| | `GET /api/v1/analytics/catalog-prices` | Catálogo com melhores preços unitários normalizados |
| | `GET /api/v1/analytics/price-comparison/:productId` | Comparativo de preços unitários entre estabelecimentos |
| | `GET /api/v1/analytics/price-oscillation/:productId` | Curva de oscilação nos 4 ciclos do mês |
| | `GET /api/v1/analytics/summary` | Resumo mensal consolidado, divisão por morador e top mercados |
| **Despensa** | `GET /api/v1/pantry` | Lista itens da despensa com previsão de dias restantes e status |
| | `PATCH /api/v1/pantry/:id/status` · `PATCH /api/v1/pantry/:id/monitor` | Ajusta status manualmente ou alterna monitoramento |
| | `POST /api/v1/pantry/recalculate` | Recalcula ciclos de consumo sob demanda |
| **Rateio & Pix** | `GET /api/v1/settlements/balance` | Saldo líquido da casa, transferências sugeridas e BR Codes Pix |
| | `GET /api/v1/settlements/transfers` · `POST /api/v1/settlements/transfers` | Lista ou registra quitações entre moradores |

---

## Deploy

O Pechincha está preparado para publicação em nuvem:

- **Backend (Fly.io)**: Imagem distroless multi-stage em [backend/Dockerfile](backend/Dockerfile) e configuração [backend/fly.toml](backend/fly.toml) na região `sjc` (instância única sempre ativa para o long-polling do Telegram e o scheduler da despensa).
- **Banco de Dados (Supabase)**: PostgreSQL 16 gerenciado com `pgvector` em `us-west-2`, conectado via `DATABASE_URL`.
- **Frontend (Cloudflare Pages)**: Bundle estático Svelte 5 apontando para a API via `VITE_API_URL`, com o domínio autorizado em `CORS_ALLOWED_ORIGINS`.
- **Mobile (EAS Build)**: Compilação Android/iOS via Expo Application Services apontando para a URL da API em produção.

---

## Configuração

| Variável | Padrão | Descrição |
| :--- | :--- | :--- |
| `PORT` | `8080` | Porta HTTP do servidor REST Gin. |
| `DATABASE_URL` | _(obrigatória)_ | String de conexão PostgreSQL com `pgvector` habilitado. |
| `JWT_SECRET` | _(efêmero em dev)_ | Chave de assinatura JWT (obrigatória com `GIN_MODE=release`; mínimo recomendado de 32 caracteres). |
| `CORS_ALLOWED_ORIGINS` | `localhost:5173,3000,8080` | Lista separada por vírgula de origens permitidas no CORS. |
| `APP_TIMEZONE` | `America/Sao_Paulo` | Fuso horário IANA de negócio para métricas mensais e datas de cupons. |
| `GEMINI_API_KEY` | _(vazio)_ | Chave da API Google Gemini para visão, voz e embeddings. |
| `GEMINI_MODEL` | `gemini-3.8-flash` | Modelo Gemini primário (com fallback automático em erros transitórios). |
| `TELEGRAM_BOT_TOKEN` | _(vazio)_ | Token opcional do bot do Telegram. |
| `SEFAZ_CERT_PATH` | _(vazio)_ | Caminho opcional do certificado digital A1 PKCS#12 para mTLS SEFAZ. |
| `SEFAZ_CERT_PASSWORD` | _(vazio)_ | Senha opcional do certificado A1. |
| `LOG_LEVEL` | `DEBUG` (dev) / `INFO` (prod) | Nível de log estruturado (`DEBUG`, `INFO`, `WARN`, `ERROR`). |
| `LOG_FORMAT` | `text` (dev) / `json` (prod) | Formato de saída do log (`text` ou `json`). |
| `OTEL_SERVICE_NAME` | `compras-residenciais` | Nome do serviço no OpenTelemetry. |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | _(vazio)_ | Endpoint gRPC OTLP (ex.: `localhost:4317`) para exportação de traces. |
| `OTEL_EXPORTER_OTLP_INSECURE` | `true` | Desativa TLS em exportadores OTLP locais/internos. |
| `OTEL_TRACE_SAMPLE_RATE` | `1.0` (dev) / `0.2` (prod) | Taxa de amostragem de traces (`0.0` a `1.0`). |
| `PPROF_ENABLED` | `true` (dev) / `false` (prod) | Habilita `/debug/pprof` apenas quando `PPROF_PASSWORD` também está definido. |
| `PPROF_USER` | `admin` | Usuário HTTP Basic Auth do `pprof`. |
| `PPROF_PASSWORD` | _(vazio)_ | Senha obrigatória para ativar as rotas `/debug/pprof`. |
| `VITE_API_URL` | `/api/v1` | _(Frontend)_ URL base da API em builds de produção cross-origin. |
| `EXPO_PUBLIC_API_URL` | _(autodetectada em dev)_ | _(Mobile)_ Override da URL da API em builds Expo. |
