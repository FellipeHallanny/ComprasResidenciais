# Especificação de Design: Despensa Inteligente & Previsão de Reabastecimento (Pantry Predictor)

- **Data:** 2026-11-17
- **Módulo:** 2.1 - Despensa Inteligente & Previsão de Reabastecimento
- **Status:** Especificação Aprovada em Brainstorm
- **Stack:** Go 1.27 (Hexagonal + Cron Worker) | PostgreSQL 16+ (pgvector) | Svelte 5 (Runes) | Telegram Bot API

---

## 1. Visão Geral e Mecanismo de Negócio

A **Despensa Inteligente (Pantry Predictor)** é o módulo de inteligência preditiva do sistema de Compras Residenciais. Em vez de apenas registrar compras passadas (retrovisor), o sistema atua como um assistente proativo que antecipa o momento exato em que os itens de consumo diário da residência estão prestes a acabar.

### 1.1. Principais Benefícios
1. **Fim do "Acabou e ninguém viu":** Elimina o desabastecimento surpresa de itens essenciais (café, arroz, papel higiênico, sabão em pó, pasta de dente).
2. **Reabastecimento Econômico Proativo:** Junto ao alerta de reposição, o sistema já aponta automaticamente qual estabelecimento comercial recente tem o **menor preço histórico por unidade normalizada** (R$/kg, R$/L ou R$/un).
3. **Conversão Imediata em 1 Clique:** Moradores podem adicionar o item diretamente à lista de compras coletiva ou marcar novo status sem fricção (via Web ou Telegram).

---

## 2. O Algoritmo de Previsão de Consumo (Pantry Predictor Engine)

O cálculo de consumo combina a **Taxa Diária de Consumo Normalizada (Burn Rate)** com um **Fallback de Frequência Temporal Pura**.

```
                              ┌────────────────────────────────────────┐
                              │ Nova Compra Confirmada (PurchaseItem) │
                              └───────────────────┬────────────────────┘
                                                  │
                                                  ▼
                                ┌───────────────────────────────────┐
                                │ Possui TotalUnits > 0 consistentes?│
                                └─────────┬───────────────┬─────────┘
                                     SIM  │               │ NÃO
                                          ▼               ▼
                        ┌───────────────────────┐   ┌────────────────────────┐
                        │   Modo 1: Burn Rate   │   │ Modo 2: Intervalo Puro │
                        │  (Volume / Tempo)     │   │     (Dias Corridos)    │
                        └───────────┬───────────┘   └───────────┬────────────┘
                                    │                           │
                                    └─────────────┬─────────────┘
                                                  ▼
                                    ┌───────────────────────────┐
                                    │ Data Prevista de Término  │
                                    │ (predicted_depletion_at)  │
                                    └─────────────┬─────────────┘
                                                  ▼
                        ┌───────────────────────────────────────────────────┐
                        │ Dias Restantes <= alert_threshold_days (ex: 3 dias)│
                        └─────────────────────────┬─────────────────────────┘
                                                  │ SIM
                                                  ▼
                                    ┌───────────────────────────┐
                                    │ Disparo de Notificação    │
                                    │ (Telegram + Web Widget)   │
                                    └───────────────────────────┘
```

### 2.1. Modo 1: Taxa Diária de Consumo Baseada em Volume (Burn Rate)
Aplicado quando os itens possuem medidas normalizadas confiáveis (`kg`, `L`, `unidades contadas`).

$$\text{Taxa Diária de Consumo } (C) = \frac{\sum_{i=1}^{k} \text{TotalUnits}_i}{\text{Data}_{\text{compra}_k} - \text{Data}_{\text{compra}_1}}$$

Onde:
- $\text{TotalUnits}_i$ é a quantidade total normalizada da compra $i$ (ex: $2 \times 500\text{g} = 1.0\text{ kg}$).
- O período total de amostragem considera as compras consecutivas da residência.

A autonomia estimada a partir da compra mais recente ($k$) é:
$$\text{Autonomia (dias)} = \frac{\text{TotalUnits}_k}{C}$$
$$\text{Data Prevista de Término} = \text{Data da Última Compra} + \text{Autonomia (dias)}$$

> **Exemplo Prático:**
> - Compra 1 (01/Out): 1 pacote de Café 500g ($0.5\text{ kg}$).
> - Compra 2 (19/Out): 2 pacotes de Café 500g ($1.0\text{ kg}$) — intervalo de 18 dias.
> - Taxa de consumo calculada: $0.5\text{ kg} / 18\text{ dias} \approx 0.0278\text{ kg/dia}$ (27.8g/dia).
> - Como na Compra 2 foram comprados $1.0\text{ kg}$, a nova previsão de autonomia é:
>   $$1.0\text{ kg} / 0.0278\text{ kg/dia} \approx 36\text{ dias}$$
> - O sistema não avisa com 18 dias, mas sim no 33º dia (3 dias antes dos 36 dias). Isso resolve a falha de modelos simples de intervalo que ignoram compras em maior volume!

### 2.2. Modo 2: Fallback por Intervalo Temporal Médio Ponderado
Aplicado quando o item é vendido por unidade sem gramatura (ex: "Detergente Líquido", "Esponja de Aço") ou quando há inconsistência nas unidades de medida registradas.

$$\bar{T} = \frac{\sum_{j=1}^{m} w_j \cdot \Delta t_j}{\sum w_j}$$
- $\Delta t_j = \text{Data}_j - \text{Data}_{j-1}$ (dias decorridos entre compras consecutivas).
- Ponderação decrescente $w_j$ dá maior peso aos hábitos de consumo mais recentes da residência (ex: peso 3 para última compra, peso 2 para penúltima, peso 1 para as anteriores).

### 2.3. Janela de Alerta Preventivo (Safety Margin)
- **Margem Padrão:** 3 dias antes da data prevista de término ($\text{Dias Restantes} \le 3$).
- **Margem Dinâmica para Ciclos Curtos:** Se o ciclo de reposição for inferior a 7 dias (ex: pão ou leite fresco), a janela ajusta-se para 1 ou 2 dias para evitar alertas prematuros.

---

## 3. Máquina de Estados do Estoque & Ciclo de Vida

```
                      [ Nova Compra Confirmada ]
                                  │
                                  ▼
                        ┌──────────────────┐
        ┌───────────────┤   EM ESTOQUE     │◄──────────────┐
        │               │   (In Stock)     │               │
        │               └─────────┬────────┘               │
        │                         │                        │
        │ Dias Restantes <= 3     │ Morador marca          │ Morador compra
        │ (Automático)            │ "Acabando"             │ e confirma nota
        ▼                         ▼                        │ fiscal
 ┌──────────────┐          ┌──────────────┐                │
 │   ACABANDO   │─────────►│   ACABANDO   │────────────────┤
 │ (Pelo Tempo) │          │  (Override)  │                │
 └──────┬───────┘          └──────┬───────┘                │
        │                         │                        │
        │ Dias Restantes <= 0     │ Morador marca          │
        │ (Automático)            │ "Esgotado"             │
        ▼                         ▼                        │
 ┌──────────────┐          ┌──────────────┐                │
 │   ESGOTADO   │─────────►│   ESGOTADO   │────────────────┘
 │ (Pelo Tempo) │          │  (Override)  │
 └──────────────┘          └──────────────┘
```

### 3.1. Estados Possíveis
1. **`EM_ESTOQUE` (Verde 🟢):** Item abastecido, previsão de duração confortável (> 3 dias).
2. **`ACABANDO` (Amarelo 🟡):** O item atingiu a janela de atenção ($\le 3$ dias) ou foi marcado manualmente por um morador.
3. **`ESGOTADO` (Vermelho 🔴):** O item atingiu a data de término prevista ($\le 0$ dias) ou o morador sinalizou que já acabou.

### 3.2. Aprendizado com Feedback Humano (Active Feedback)
Quando um morador clica manualmente em **"Acabando"** ou **"Esgotado"** antes da previsão do sistema:
- O sistema registra o `manual_override_at`.
- A data real informada pelo morador calibra o modelo, reduzindo o intervalo estimado para as próximas projeções.

---

## 4. Experiência do Usuário (UX/UI & Canais)

### 4.1. Notificação no Telegram Bot
O bot do Telegram dispara uma mensagem rica com inline keyboard interativo:

```text
☕ Atenção: O Café da casa deve acabar em 3 dias.
📊 Consumo médio da casa: 1 pacote a cada 18 dias.
🏪 O Supermercado Atacadão está com o menor preço recente:
   👉 R$ 16,90 (Pct 500g - R$ 33,80/kg)

[ 🛒 Adicionar à Lista ]  [ 🟢 Ainda temos ]  [ 🔴 Já acabou ]
```

**Comportamento dos Botões Inline:**
- **`[ 🛒 Adicionar à Lista ]`:** Insere o produto diretamente na Lista de Compras compartilhada e avisa com feedback: *"Adicionado à lista por @usuario"*.
- **`[ 🟢 Ainda temos ]`:** Prorroga o alerta em +5 dias (útil quando alguém comprou e ainda não lançou a nota, ou consumo desacelerou).
- **`[ 🔴 Já acabou ]`:** Força o status para `ESGOTADO` e já oferece adicionar à lista de compras imediatamente.

### 4.2. Web App Svelte 5: Nova Aba "Despensa" (`activeTab = 'pantry'`)
- **Filtros Rápidos:** `Todos`, `Esgotados (2)`, `Acabando (3)`, `Em Estoque (12)`.
- **Card de Produto na Despensa:**
  - Nome do produto canônico e categoria.
  - Indicador visual em semáforo (badge colorido).
  - Barra de progresso de consumo: `Restam ~3 dias (85% consumido)`.
  - Melhor estabelecimento recente e preço de referência.
  - Botões rápidos com 1 clique:
    - Alternar status: `[ Em Estoque ]` `[ Acabando ]` `[ Esgotado ]`.
    - `[ + Adicionar à Lista ]`.
    - Switch `[ Monitorar / Essencial ]`.

### 4.3. Widget Integrado na "Lista de Compras" e no "Dashboard"
- No topo da tela de Lista de Compras, uma barra inteligente exibe:
  > *"💡 3 itens da despensa estão acabando (Café, Papel Higiênico, Arroz). [ Adicionar todos à Lista ]"*

---

## 5. Modelagem de Dados Relacional (PostgreSQL)

### 5.1. Tabela `pantry_items`
```sql
CREATE TABLE IF NOT EXISTS pantry_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    canonical_product_id UUID NOT NULL REFERENCES canonical_products(id) ON DELETE CASCADE,
    is_monitored BOOLEAN NOT NULL DEFAULT true,
    status VARCHAR(20) NOT NULL DEFAULT 'IN_STOCK', -- 'IN_STOCK', 'RUNNING_LOW', 'OUT_OF_STOCK'
    
    -- Métricas calculadas
    avg_cycle_days NUMERIC(8,2) DEFAULT NULL,
    daily_consumption_rate NUMERIC(10,4) DEFAULT NULL, -- unidades base por dia
    last_purchased_at TIMESTAMPTZ DEFAULT NULL,
    last_purchase_quantity NUMERIC(10,3) DEFAULT NULL,
    predicted_depletion_at TIMESTAMPTZ DEFAULT NULL,
    
    -- Configurações e Notificações
    alert_threshold_days INT NOT NULL DEFAULT 3,
    last_alerted_at TIMESTAMPTZ DEFAULT NULL,
    manual_override_at TIMESTAMPTZ DEFAULT NULL,
    
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    
    CONSTRAINT uq_pantry_canonical_product UNIQUE (canonical_product_id)
);

CREATE INDEX idx_pantry_status ON pantry_items(status);
CREATE INDEX idx_pantry_predicted_depletion ON pantry_items(predicted_depletion_at) WHERE is_monitored = true;
```

---

## 6. Arquitetura em Go (Hexagonal)

### 6.1. Novas Entidades de Domínio (`internal/core/domain`)
- `PantryItemStatus` (`InStock`, `RunningLow`, `OutOfStock`)
- `PantryItem` (estrutura de dados com métodos de domínio como `EvaluateDepletion(now time.Time)`)
- `PantryView` (visão enriquecida com menor preço e dados do estabelecimento)

### 6.2. Portas de Saída (`internal/core/ports/ports.go`)
- `PantryRepository`:
  - `UpsertPantryItem(ctx context.Context, item *domain.PantryItem) error`
  - `GetByCanonicalProductID(ctx context.Context, productID uuid.UUID) (*domain.PantryItem, error)`
  - `ListMonitoredItems(ctx context.Context) ([]domain.PantryItemView, error)`
  - `UpdateStatus(ctx context.Context, productID uuid.UUID, status domain.PantryItemStatus) error`
  - `ListItemsPendingAlert(ctx context.Context, horizonDays int) ([]domain.PantryAlertItem, error)`
  - `MarkAlertSent(ctx context.Context, productID uuid.UUID, alertedAt time.Time) error`

### 6.3. Serviço de Domínio (`internal/core/services/pantry_service.go`)
- `RecalculateProductConsumption(ctx context.Context, canonicalProductID uuid.UUID) error`
  - Disparado automaticamente na confirmação de qualquer compra (`ConfirmPurchase`).
- `CheckAndDispatchPantryAlerts(ctx context.Context) error`
  - Roda em rotina diária no backend (Scheduler / Ticker).
  - Consulta itens prestes a esgotar e envia mensagem via Telegram com botões inline.

### 6.4. Adaptadores Primários (HTTP REST & Telegram)
- **Rotas REST:**
  - `GET /api/v1/pantry` - Lista todos os itens da despensa com status, previsão e melhores preços.
  - `PATCH /api/v1/pantry/:id/status` - Altera status (`IN_STOCK`, `RUNNING_LOW`, `OUT_OF_STOCK`).
  - `PATCH /api/v1/pantry/:id/monitor` - Alterna flag de monitoramento essencial.
  - `POST /api/v1/pantry/:id/add-to-list` - Insere item automaticamente na lista de compras.
- **Telegram Bot Callbacks:**
  - Callbacks `pantry:add:<id>`, `pantry:postpone:<id>`, `pantry:empty:<id>`.

---

## 7. Próximos Passos de Execução

1. **Migration SQL:** Criar a tabela `pantry_items` e popular inicialmente com os produtos canônicos que já possuem compras registradas.
2. **Backend Domain & Repository:** Implementar entidades de domínio, queries no Postgres e o algoritmo de previsão com Burn Rate.
3. **Scheduler Diário:** Configurar worker em Go para rodar a verificação de alertas uma vez ao dia (ex: 08:30 da manhã).
4. **Telegram Adapter:** Adicionar handlers de alerta preventivo e botões de ação inline no bot.
5. **Frontend Svelte 5:** Criar componente `PantryView.svelte`, rota na Navbar e widget de alerta rápido na `ShoppingListView.svelte`.
