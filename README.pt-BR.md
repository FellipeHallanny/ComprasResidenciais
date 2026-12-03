<div align="center">
  <img src="frontend/public/favicon.svg" width="80" height="80" alt="Logotipo do Pechincha: sacola de compras verde sorridente com selo âmbar de economia" />

  # Pechincha

  **Plataforma inteligente de compras domésticas, normalização de preços e economia real para o seu lar.**

  [![Go 1.27](https://img.shields.io/badge/Go-1.27-00ADD8?style=flat-square&logo=go)](https://golang.org)
  [![Svelte 5](https://img.shields.io/badge/Svelte-5-FF3E00?style=flat-square&logo=svelte)](https://svelte.dev)
  [![PostgreSQL 16+ com pgvector](https://img.shields.io/badge/PostgreSQL-16%2B_pgvector-4169E1?style=flat-square&logo=postgresql)](https://www.postgresql.org/)
  [![Model Context Protocol (MCP) Habilitado](https://img.shields.io/badge/MCP-Habilitado-9B51E0?style=flat-square)](https://modelcontextprotocol.io/)
  [![Tailwind CSS v4](https://img.shields.io/badge/TailwindCSS-v4-06B6D4?style=flat-square&logo=tailwindcss)](https://tailwindcss.com)
  [![OpenTelemetry Habilitado](https://img.shields.io/badge/OpenTelemetry-Habilitado-F5A800?style=flat-square&logo=opentelemetry)](https://opentelemetry.io/)
  [![Métricas Prometheus](https://img.shields.io/badge/Prometheus-Métricas-E6522C?style=flat-square&logo=prometheus)](https://prometheus.io/)

  [English](README.md) • [Português (Brasil)](README.pt-BR.md)

  <p>
    <a href="#visão-geral">Visão Geral</a> •
    <a href="#principais-funcionalidades">Principais Funcionalidades</a> •
    <a href="#arquitetura">Arquitetura</a> •
    <a href="#stack-tecnológica">Stack Tecnológica</a> •
    <a href="#primeiros-passos">Primeiros Passos</a> •
    <a href="#interfaces-e-integrações">Interfaces e Integrações</a> •
    <a href="#referência-da-api">Referência da API</a> •
    <a href="#configuração">Configuração</a>
  </p>
</div>

---

## Visão Geral

Nas compras cotidianas de uma residência com múltiplos moradores, suprimentos e mantimentos são adquiridos em diferentes estabelecimentos: supermercados, atacarejos, feiras livres, padarias e farmácias. Aplicativos comuns de controle financeiro limitam-se a registrar montantes consolidados, sem detalhamento no nível de item e sem consideração pelas variações de embalagem.

O **Pechincha** resolve esse gargalo automatizando a captura de cupons e faturas, normalizando os preços em grandezas-base padronizadas (R$/kg, R$/L ou R$/unidade). Isso entrega inteligência real de mercado para a casa:

- **Comparação Real por Custo Unitário**: Identifique qual mercado oferece determinado produto com o menor custo normalizado, sem ser induzido ao engano pela diferença entre pacotes de 1 kg, sacos de 5 kg ou fardos promocionais.
- **Detecção de Oscilação Temporal**: Monitore a oscilação de valores ao longo do mês (dias 1–7, 8–14, 15–21, 22–31) para planejar o melhor momento de compra.
- **Captura Multicanal**: Registre notas fiscais pelo painel web, pela câmera do smartphone via QR code, por áudios e fotos no Telegram ou via agentes autônomos de IA no protocolo MCP.
- **Atribuição Justa de Despesas**: Acompanhe o percentual de gastos por morador, preservando o histórico integral via bloqueio suave (*soft-delete*).

---

## Principais Funcionalidades

- **Captura Multimodal com IA**: Extração de dados a partir de fotos, PDFs e mensagens de voz utilizando o Google Gemini (`gemini-3.8-flash`) diretamente em rascunhos auditáveis.
- **Normalização de Preço Unitário**: Conversão automática de embalagens distintas para grandezas-base (R$/kg, R$/L, R$/unidade), viabilizando comparações justas entre marcas e tamanhos.
- **Agrupamento Semântico (pgvector)**: Classifica descrições brutas de cupom (ex: `"ARROZ TP1 5KG"`) no produto canônico correspondente (`"Arroz Branco"`) via embeddings de 768 dimensões com busca aproximada HNSW por distância de cosseno.
- **Análise Temporal de Tendências**: Acompanha médias de preços divididas em 4 períodos mensais (dias 1–7, 8–14, 15–21, 22–31) para identificar ciclos de inflação e melhores janelas de abastecimento.
- **Motor de Oportunidades por Loja**: Aponta o estabelecimento campeão de economia e o percentual de variação entre o menor e o maior preço histórico para cada item.
- **Otimizador de Lista de Compras**: Agrupa itens pendentes por estabelecimento para reduzir deslocamentos e permite o envio da lista formatada por e-mail.
- **Leitura Direta de QR Code NFC-e**: Escaneie cupons fiscais via câmera do celular (`html5-qrcode`) ou consulte a chave de acesso de 44 dígitos na SEFAZ.
- **Suporte Nativo a Agentes (MCP)**: Servidor STDIO no Model Context Protocol para que agentes autônomos (Claude Desktop, Cursor) consultem preços e registrem compras via linguagem natural.
- **Bot Interativo do Telegram**: Assistente dedicado para envio imediato de fotos de cupom, faturas em PDF, áudios de voz e chaves de acesso diretamente pelo celular.
- **Observabilidade Completa**: Métricas Prometheus (`/metrics`), rastreamento distribuído OpenTelemetry (Jaeger), painéis pré-provisionados no Grafana e rotas de profiling em Go com `pprof`.

---

## Arquitetura

O backend adota estritamente a **Arquitetura Hexagonal** (Ports and Adapters), isolando as regras centrais de negócio de detalhes de persistência, frameworks e protocolos de rede.

```mermaid
flowchart TD
    subgraph DrivingAdapters["Adaptadores Primários (Entrada)"]
        HTTP["Handler REST Gin\n(/api/v1/...)"]
        MCP["Servidor MCP (STDIO)\n(mark3labs/mcp-go)"]
        TG["Bot do Telegram\n(go-telegram-bot-api)"]
        SWAG["Swagger / OpenAPI\n(/swagger/index.html)"]
    end

    subgraph CoreDomain["Núcleo de Domínio & Serviços"]
        PUC["PurchaseService"]
        AUC["AnalyticsService"]
        UUC["UserService"]
        AUC2["AuthService"]
    end

    subgraph DrivenAdapters["Adaptadores Secundários (Saída)"]
        PG["PostgreSQL 16 + pgvector\n(pgx/v5 & Índice HNSW)"]
        GEM["Google Gemini\n(Visão, Voz & Embeddings)"]
        SFZ["Adaptador Fiscal SEFAZ\n(Stub mTLS)"]
    end

    HTTP --> PUC & AUC & UUC & AUC2
    MCP --> PUC & AUC & UUC
    TG --> PUC & AUC & UUC
    SWAG -.-> HTTP
    PUC & AUC & UUC & AUC2 --> PG
    PUC --> GEM
    PUC --> SFZ
```

### Estrutura de Diretórios

```
ComprasResidenciais/
├── backend/
│   ├── cmd/
│   │   ├── server/               # Ponto de entrada do servidor HTTP REST Gin
│   │   └── mcp/                  # Ponto de entrada do servidor MCP STDIO
│   ├── internal/
│   │   ├── core/
│   │   │   ├── domain/           # Entidades, views e objetos de valor
│   │   │   ├── ports/            # Contratos de interfaces primárias e secundárias
│   │   │   └── services/         # Casos de uso e cálculos de normalização de preços
│   │   ├── adapters/
│   │   │   ├── handlers/         # Controladores HTTP (Gin), MCP e Telegram
│   │   │   ├── repositories/     # Repositórios PostgreSQL com consultas pgvector
│   │   │   ├── ai/               # Adaptador multimodal e embeddings do Gemini
│   │   │   └── sefaz/            # Adaptador de comunicação fiscal com a SEFAZ
│   │   ├── observability/        # slog, Prometheus, tracing OTel e pprof
│   │   └── config/               # Carregamento de ambiente e variáveis de configuração
│   └── migrations/               # Esquema PostgreSQL e migrações do índice HNSW
├── frontend/
│   ├── src/
│   │   ├── components/           # Componentes Svelte 5 (Runes e snippets)
│   │   ├── lib/                  # Cliente HTTP tipado e abstração da API
│   │   └── types.ts              # Definições de tipos do domínio em TypeScript
│   ├── public/                   # Favicon e assets estáticos
│   └── vite.config.ts            # Configuração do Vite com proxy reverso da API
├── monitoring/
│   ├── prometheus/               # Configuração de coleta do Prometheus e alertas
│   └── grafana/                  # Fontes de dados e painéis provisionados
└── docker-compose.yml            # Banco PostgreSQL com pgvector + stack de monitoramento
```

---

## Stack Tecnológica

| Camada | Tecnologias |
| :--- | :--- |
| **Backend Core** | Go 1.27, Arquitetura Hexagonal, `gin-gonic/gin`, `jackc/pgx/v5` |
| **Protocolo de Agentes** | `mark3labs/mcp-go` (transporte via STDIO) |
| **Banco de Dados** | PostgreSQL 16 com extensão `pgvector` (Índice HNSW por Cosseno) |
| **IA / Machine Learning** | Google Gemini (`gemini-3.8-flash`, `text-embedding-004`) |
| **Integração de Mensageria** | Telegram Bot API (`go-telegram-bot-api/v5`) |
| **Frontend Framework** | Svelte 5 (Runes: `$state`, `$derived`, `$props`, `$effect`), TypeScript |
| **Interface e Estilização** | Tailwind CSS v4, Lucide Svelte, Leaflet, `html5-qrcode` |
| **Observabilidade** | OpenTelemetry Go SDK, Prometheus, Grafana, Jaeger, Go `pprof` |
| **Documentação e Segurança** | Swagger / OpenAPI (`swaggo`), autenticação JWT, limitadores de taxa por IP |

---

## Primeiros Passos

### Pré-requisitos

Certifique-se de possuir instalado no ambiente:
- [Go 1.27+](https://golang.org/dl/)
- [Node.js 20+](https://nodejs.org/) e npm
- [Docker e Docker Compose](https://www.docker.com/)
- (Opcional) [Chave de API do Google Gemini](https://aistudio.google.com/) para extração multimodal e busca vetorial

---

### Passo 1: Iniciar o Banco de Dados

Suba a instância do PostgreSQL 16 com a extensão `pgvector`:

```bash
docker compose up -d postgres
```

> [!NOTE]
> As migrações do banco (criação de tabelas, índices HNSW e restrições) são executadas automaticamente na inicialização do backend.

---

### Passo 2: Configurar Variáveis de Ambiente

Crie o arquivo de configuração `.env` dentro da pasta `backend`:

```bash
cp backend/.env.example backend/.env
```

Edite o arquivo `backend/.env`:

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
> Caso a variável `GEMINI_API_KEY` não seja fornecida, o cadastro manual de compras, catálogo de produtos e análise de oscilação continuam funcionando normalmente. Os recursos de visão computacional, extração de voz e busca vetorial operarão em modo de contingência.

---

### Passo 3: Executar o Servidor Backend

```bash
cd backend
go run cmd/server/main.go
```

A API REST estará disponível em `http://localhost:8080`.
- Documentação interativa Swagger: `http://localhost:8080/swagger/index.html`
- Métricas Prometheus: `http://localhost:8080/metrics`

---

### Passo 4: Executar a Aplicação Frontend

Em um novo terminal:

```bash
cd frontend
npm install
npm run dev
```

Acesse `http://localhost:5173` no seu navegador. O servidor de desenvolvimento Vite faz proxy automático de todas as chamadas `/api` para a API Go na porta `8080`.

> [!TIP]
> Para testar o leitor de QR Code pela câmera do smartphone na sua rede local, execute:
> ```bash
> npm run dev:https -- --host
> ```
> Navegadores mobile modernos exigem contexto HTTPS seguro para conceder permissão de acesso à câmera.

---

## Interfaces e Integrações

### Model Context Protocol (MCP)

O projeto possui um servidor MCP nativo via STDIO, viabilizando que clientes de IA (como Claude Desktop ou Cursor) acessem o histórico de compras, comparem preços e cadastrem novos registros autonomamente.

#### Conectando no Claude Desktop

Adicione a entrada ao seu arquivo `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "compras-residenciais": {
      "command": "C:/Projetos/Go/ComprasResidenciais/backend/bin/mcp.exe",
      "env": {
        "DATABASE_URL": "postgres://postgres:postgrespassword@localhost:5432/compras_residenciais?sslmode=disable",
        "GEMINI_API_KEY": "sua_chave_gemini_aqui"
      }
    }
  }
}
```

> [!TIP]
> Você também pode executar o servidor MCP diretamente com Go sem compilar o binário previamente:
> ```json
> "command": "go",
> "args": ["run", "C:/Projetos/Go/ComprasResidenciais/backend/cmd/mcp/main.go"]
> ```

#### Ferramentas MCP Disponíveis

| Ferramenta | Descrição |
| :--- | :--- |
| `parse_receipt_image` | Analisa imagem/PDF em base64 e gera rascunho com preços unitários normalizados. |
| `compare_item_prices` | Localiza o mercado com menor preço unitário e o histórico do produto canônico. |
| `get_monthly_price_trends` | Retorna a oscilação de preço médio ao longo dos 4 períodos do mês. |
| `confirm_purchase` | Confirma a compra em rascunho associando o morador comprador. |
| `list_household_users` | Lista todos os moradores cadastrados na residência. |
| `delete_household_user` | Remove ou bloqueia o morador preservando compras vinculadas. |
| `get_global_monthly_summary` | Retorna o total gasto no mês, a partilha por morador e os mercados mais visitados. |
| `create_manual_purchase` | Registra uma compra com múltiplos itens de forma direta. |

---

### Bot do Telegram

O bot nativo do Telegram permite registrar compras diretamente pelo aplicativo de mensagens no smartphone:

1. Obtenha o token com o [@BotFather](https://t.me/BotFather) e defina `TELEGRAM_BOT_TOKEN` no `backend/.env`.
2. Inicie o backend.
3. No painel web, acesse a aba **Moradores** e clique em **Conectar Telegram** no seu usuário para gerar o código de 6 dígitos.
4. No Telegram, abra a conversa com seu bot e envie:
   ```text
   /vincular 123456
   ```
5. A partir de então, envie diretamente:
   - **Fotos**: Fotografe qualquer cupom ou nota fiscal.
   - **PDFs**: Encaminhe cupons fiscais eletrônicos.
   - **Áudios de Voz**: Diga o que comprou (*"Comprei 2 quilos de carne por 50 reais"*).
   - **Chaves de Acesso**: Cole a chave de 44 dígitos da NFC-e.

---

### Stack de Observabilidade

O projeto inclui serviços de monitoramento pré-configurados com Prometheus, Jaeger e Grafana.

Inicie os contêineres de monitoramento:

```bash
docker compose --profile monitoring up -d
```

| Serviço | URL | Credenciais Padrão | Descrição |
| :--- | :--- | :--- | :--- |
| **Grafana** | `http://localhost:3000` | Administrador Anônimo | Painel com tráfego HTTP, latências e pool de conexões do banco |
| **Prometheus** | `http://localhost:9090` | Nenhuma | Coleta `/metrics` a cada 5s com regras de alertas |
| **Jaeger UI** | `http://localhost:16686` | Nenhuma | Visualização detalhada do trace distribuído OpenTelemetry |
| **Profiling pprof** | `http://localhost:8080/debug/pprof` | `admin` / `admin123` | Diagnóstico de CPU, heap, goroutines e alocações do runtime Go |

---

## Referência da API

A API REST opera no prefixo `/api/v1`. A documentação interativa Swagger está disponível em:
`http://localhost:8080/swagger/index.html` (ou via redirecionamento em `/docs`).

### Principais Rotas

| Categoria | Método e Caminho | Descrição |
| :--- | :--- | :--- |
| **Sistema** | `GET /api/v1/health` | Status operacional do serviço e timestamp atual |
| **Autenticação** | `POST /api/v1/auth/login` | Autentica morador e emite token JWT |
| | `POST /api/v1/auth/setup-admin` | Cadastra o primeiro administrador do sistema |
| | `GET /api/v1/auth/me` | Retorna o perfil do morador autenticado |
| **Moradores** | `GET /api/v1/users` | Lista moradores cadastrados |
| | `POST /api/v1/users` | Cadastra novo morador |
| | `POST /api/v1/users/:id/telegram-token` | Gera código temporário para vínculo com Telegram |
| | `DELETE /api/v1/users/:id` | Remove ou bloqueia morador (Requer Admin) |
| **Estabelecimentos** | `GET /api/v1/stores` | Lista estabelecimentos com geolocalização |
| | `POST /api/v1/stores` | Cadastra novo estabelecimento |
| **Compras** | `GET /api/v1/purchases` | Lista compras com itens e paginação |
| | `POST /api/v1/purchases/upload` | Envia imagem/PDF para processamento com IA |
| | `POST /api/v1/purchases/sefaz` | Consulta compra por chave fiscal de 44 dígitos |
| | `POST /api/v1/purchases/manual` | Cadastra compra manual |
| | `PUT /api/v1/purchases/:id` | Edita dados gerais e itens da compra (Requer Admin) |
| | `PUT /api/v1/purchases/:id/confirm` | Confirma rascunho e associa morador |
| | `DELETE /api/v1/purchases/:id` | Exclui registro de compra (Requer Admin) |
| **Analytics** | `GET /api/v1/analytics/search-products?q={query}` | Busca semântica de produtos no catálogo |
| | `GET /api/v1/analytics/price-comparison/:productId` | Comparativo de preços unitários entre mercados |
| | `GET /api/v1/analytics/price-oscillation/:productId` | Curva de oscilação do produto nas 4 semanas do mês |
| | `GET /api/v1/analytics/summary` | Resumo financeiro consolidado do mês atual |
| **Lista de Compras** | `POST /api/v1/shopping-list/send-email` | Dispara lista otimizada por e-mail |

---

## Configuração

A aplicação é configurada por variáveis de ambiente:

| Variável | Padrão | Descrição |
| :--- | :--- | :--- |
| `PORT` | `8080` | Porta do servidor HTTP Gin. |
| `DATABASE_URL` | `postgres://postgres:postgrespassword@localhost:5432/compras_residenciais?sslmode=disable` | String de conexão com o PostgreSQL. |
| `JWT_SECRET` | _(gerado aleatoriamente em dev)_ | Chave secreta de assinatura JWT (mínimo de 32 caracteres em produção). |
| `GEMINI_API_KEY` | _(vazio)_ | Chave da API Google Gemini para visão, voz e busca vetorial. |
| `GEMINI_MODEL` | `gemini-3.8-flash` | Modelo do Gemini para tarefas multimodais. |
| `TELEGRAM_BOT_TOKEN` | _(vazio)_ | Token do bot para integração opcional com o Telegram. |
| `LOG_LEVEL` | `INFO` (`DEBUG` em dev) | Nível de detalhamento do log (`DEBUG`, `INFO`, `WARN`, `ERROR`). |
| `LOG_FORMAT` | `text` (`json` em prod) | Formato de saída do log (`text` ou `json`). |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `localhost:4317` | Endpoint gRPC OTLP para exportação de traces ao Jaeger. |
| `OTEL_TRACE_SAMPLE_RATE` | `1.0` (`0.2` em prod) | Taxa de amostragem de traces (`0.0` a `1.0`). |
| `PPROF_ENABLED` | `true` (em dev) | Habilita rotas de diagnóstico do runtime `/debug/pprof`. |
| `PPROF_USER` | `admin` | Usuário para autenticação HTTP Basic no pprof. |
| `PPROF_PASSWORD` | `admin123` | Senha para autenticação HTTP Basic no pprof. |
| `SEFAZ_CERT_PATH` | _(vazio)_ | Caminho opcional do arquivo de certificado digital A1 PKCS#12. |
| `SEFAZ_CERT_PASSWORD` | _(vazio)_ | Senha opcional do certificado digital A1. |
