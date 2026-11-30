# Especificação de Design: Rateio Financeiro Doméstico ("SplitWise Residencial") & QR Code Pix

- **Data:** 2026-11-23
- **Módulo:** 2.2 - Rateio Financeiro Doméstico & Conciliação Pix
- **Status:** Especificação Aprovada em Brainstorm
- **Stack:** Go 1.27 (Hexagonal) | PostgreSQL 16+ | Svelte 5 (Runes) | Pix BR Code (EMVCo) | Telegram Bot API

---

## 1. Contexto e Motivação (Intent & The Why)

Em uma residência com múltiplos moradores (repúblicas, casais, famílias ou amigos dividindo moradia), as compras cotidianas ocorrem de forma descentralizada:
- O **Morador A** faz a compra de supermercado da semana (R$ 600,00).
- O **Morador B** compra itens de limpeza e farmácia (R$ 200,00).
- O **Morador C** compra pão e café da manhã pontual (R$ 100,00).

Além disso, moradores podem ter acordos de divisão diferenciados (ex: divisão proporcional por renda 60%/40%, ou 1/3 para cada), e muitas vezes compram itens 100% pessoais que não devem ser rateados com os demais.

O **Pechincha** transforma esse histórico em **conciliação financeira instantânea e contínua**:
1. **Compras Pessoais vs Compartilhadas:** Controle explícito via flag `is_shared` (padrão `true`). Compras pessoais não entram no rateio da casa.
2. **Divisão Proporcional Flexível:** Suporte a pesos customizáveis por morador (ex: peso 1.0 para todos = 50%/50%, ou pesos 60/40, 70/30).
3. **Balanço Contínuo Cumulativo (Ledger Contábil):** O saldo rola automaticamente mês a mês. Se uma dívida não for paga em novembro, ela permanece como saldo devedor em dezembro até que ocorra um pagamento registrado.
4. **Minimização de Transferências (Greedy Min-Cash-Flow):** Resolve todas as dívidas entre $N$ moradores com no máximo $N-1$ transferências diretas.
5. **Geração Autônoma de Pix BR Code (EMVCo):** Gera QR Code e Copia e Cola com o valor exato da diferença sem custo de PSP ou intermediários bancários.
6. **Amortização e Quitação em 1 Clique:** Moradores registram a transferência realizada, abatendo o saldo imediatamente no painel e no Telegram.

---

## 2. Mecanismo de Negócio e Modelo Matemático

### 2.1. Divisão Ponderada por Morador (Split Weights)
Cada morador ativo $i \in \{1, \dots, N\}$ possui um peso configurável de rateio $w_i > 0$ (padrão: $w_i = 1.0$ para todos, gerando divisão paritária).

A fração de responsabilidade do morador $i$ sobre qualquer gasto coletivo é:
$$f_i = \frac{w_i}{\sum_{k=1}^N w_k}$$

> **Exemplo com pesos:**
> - Morador A tem peso 60, Morador B tem peso 40:
>   - $f_A = \frac{60}{100} = 0.60$ (60%)
>   - $f_B = \frac{40}{100} = 0.40$ (40%)
> - Em uma compra coletiva de R$ 800,00:
>   - Cota de A: $800 \times 0.60 = \text{R\$} 480,00$
>   - Cota de B: $800 \times 0.40 = \text{R\$} 320,00$

### 2.2. Modelo Contínuo Cumulativo (Ledger de Soma Zero)
O sistema opera como uma conta corrente contínua para cada morador. O saldo líquido acumulado de um morador $i$ em qualquer momento $t$ é determinado por:

$$\text{Saldo}_i(t) = \text{Créditos}_i(t) - \text{Débitos}_i(t)$$

Onde:
1. **Créditos:**
   - Montante de compras compartilhadas pagas pelo morador: $\sum \text{Amount}(\text{compra}_c \text{ onde } \text{payer} = i \land \text{is\_shared} = \text{true})$.
   - Transferências Pix que o morador realizou para outros moradores: $\sum \text{Amount}(\text{transfer}_p \text{ onde } \text{from} = i)$.
2. **Débitos:**
   - Cota de responsabilidade sobre todas as compras compartilhadas da casa: $\sum (f_i \times \text{Amount}(\text{compra}_c))$.
   - Transferências Pix que o morador recebeu de outros moradores: $\sum \text{Amount}(\text{transfer}_p \text{ onde } \text{to} = i)$.

- Se $\text{Saldo}_i > 0$: **Credor** (tem valores a receber da casa).
- Se $\text{Saldo}_i < 0$: **Devedor** (deve transferir para equilibrar).
- Se $\text{Saldo}_i = 0$: **Quitado**.

> **Conservação Contábil:** $\sum_{i=1}^N \text{Saldo}_i(t) = 0$ em qualquer instante.

### 2.3. Algoritmo de Minimização de Transferências (Greedy Min-Cash-Flow)
Para liquidar os saldos vigentes:
1. Identifica-se a lista de Devedores ($\text{Saldo} < 0$) e Credores ($\text{Saldo} > 0$).
2. Emparelha-se o maior devedor $D$ com o maior credor $C$.
3. O valor da transferência proposta é $V = \min(| \text{Saldo}_D |, \text{Saldo}_C)$.
4. Gera-se a sugestão: $D \xrightarrow{\text{Pix } V} C$.
5. Deduz-se $V$ de ambos e repete-se o processo até que todos os saldos fiquem zerados.

---

## 3. Geração de QR Code Pix e Copia e Cola (Padrão EMVCo / BR Code)

A codificação BR Code é realizada em Go puro (`internal/core/services/brcode.go`), sem SDKs bancários externos ou taxas:

### 3.1. Campos TLV (Tag-Length-Value)
- `00` (Payload Format Indicator): `01`
- `26` (Merchant Account Information):
  - Subtag `00` (GUI): `br.gov.bcb.pix`
  - Subtag `01` (Chave Pix do Morador Credor): E-mail, Celular, CPF ou EVP
- `52` (Merchant Category Code): `0000`
- `53` (Transaction Currency): `986` (BRL)
- `54` (Transaction Amount): Valor da transferência com 2 decimais (ex: `200.00`)
- `58` (Country Code): `BR`
- `59` (Merchant Name): Nome do morador credor (sanitizado, ASCII, até 25 caracteres)
- `60` (Merchant City): Cidade (ex: `SAO PAULO`, até 15 caracteres)
- `62` (Additional Data Field): Subtag `05` (TxID): ex: `COMPRAS` ou `***`
- `63` (CRC16): Checksum CCITT (0xFFFF, polinômio 0x1021), 4 caracteres hexadecimais uppercase.

### 3.2. Fluxo de Transferência e Registro
1. O painel web ou o Telegram exibe o balanço e a ação: *"Morador B deve pagar R$ 200,00 para Morador A"*.
2. Morador B copia a chave / código Pix gerado ou lê o QR Code.
3. Após pagar no banco, Morador B (ou A) clica em **"Registrar Pagamento Realizado"**.
4. O sistema insere um registro em `settlement_transfers` com status `CONFIRMED`.
5. O saldo líquido de ambos é recalculado e reflete imediatamente no gráfico.

---

## 4. Modelagem de Dados Relacional (PostgreSQL)

### 4.1. Alterações na tabela `household_users`
```sql
ALTER TABLE household_users 
ADD COLUMN IF NOT EXISTS pix_key VARCHAR(255),
ADD COLUMN IF NOT EXISTS pix_key_type VARCHAR(20) DEFAULT 'CPF', -- 'CPF', 'EMAIL', 'PHONE', 'EVP'
ADD COLUMN IF NOT EXISTS pix_city VARCHAR(100) DEFAULT 'SAO PAULO',
ADD COLUMN IF NOT EXISTS split_weight NUMERIC(5, 2) NOT NULL DEFAULT 1.00;
```

### 4.2. Alteração na tabela `purchases`
```sql
ALTER TABLE purchases 
ADD COLUMN IF NOT EXISTS is_shared BOOLEAN NOT NULL DEFAULT true;

CREATE INDEX IF NOT EXISTS idx_purchases_is_shared ON purchases(is_shared);
```

### 4.3. Nova Tabela: `settlement_transfers` (Registro de Amortizações e Pagamentos)
```sql
CREATE TABLE IF NOT EXISTS settlement_transfers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    from_user_id UUID NOT NULL REFERENCES household_users(id) ON DELETE RESTRICT,
    to_user_id UUID NOT NULL REFERENCES household_users(id) ON DELETE RESTRICT,
    amount NUMERIC(12, 2) NOT NULL CHECK (amount > 0),
    transferred_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    payment_method VARCHAR(30) NOT NULL DEFAULT 'PIX', -- 'PIX', 'DINHEIRO', 'OUTRO'
    tx_id VARCHAR(100),
    notes TEXT,
    created_by_user_id UUID REFERENCES household_users(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_settlement_transfers_users ON settlement_transfers(from_user_id, to_user_id);
CREATE INDEX IF NOT EXISTS idx_settlement_transfers_transferred_at ON settlement_transfers(transferred_at);
```

---

## 5. Arquitetura em Go (Hexagonal)

### 5.1. Novas Entidades e Contratos (`internal/core/domain`)
```go
type SettlementTransfer struct {
    ID              uuid.UUID `json:"id"`
    FromUserID      uuid.UUID `json:"from_user_id"`
    FromUserName    string    `json:"from_user_name"`
    ToUserID        uuid.UUID `json:"to_user_id"`
    ToUserName      string    `json:"to_user_name"`
    Amount          float64   `json:"amount"`
    TransferredAt   time.Time `json:"transferred_at"`
    PaymentMethod   string    `json:"payment_method"`
    TxID            string    `json:"tx_id,omitempty"`
    Notes           string    `json:"notes,omitempty"`
    CreatedAt       time.Time `json:"created_at"`
}

type SuggestedSettlement struct {
    FromUserID   uuid.UUID `json:"from_user_id"`
    FromUserName string    `json:"from_user_name"`
    ToUserID     uuid.UUID `json:"to_user_id"`
    ToUserName   string    `json:"to_user_name"`
    Amount       float64   `json:"amount"`
    PixPayload   string    `json:"pix_payload"`
    PixQRCodeSVG string    `json:"pix_qr_code_svg,omitempty"`
}

type HouseholdBalanceView struct {
    TotalSharedSpent float64               `json:"total_shared_spent"`
    UserBalances     []UserBalanceDetail   `json:"user_balances"`
    SuggestedTransfers []SuggestedSettlement `json:"suggested_transfers"`
    RecentTransfers  []SettlementTransfer  `json:"recent_transfers"`
}

type UserBalanceDetail struct {
    UserID           uuid.UUID `json:"user_id"`
    UserName         string    `json:"user_name"`
    SplitWeight      float64   `json:"split_weight"`
    SharePercentage  float64   `json:"share_percentage"` // ex: 50.0%
    TotalPaid        float64   `json:"total_paid"`        // Compras pagas
    FairShare        float64   `json:"fair_share"`         // Cota justa devida
    NetTransfers     float64   `json:"net_transfers"`      // Pagamentos Pix enviados - recebidos
    CurrentBalance   float64   `json:"current_balance"`   // Saldo líquido (+ a receber / - a pagar)
    PixKey           string    `json:"pix_key,omitempty"`
    PixKeyType       string    `json:"pix_key_type,omitempty"`
}
```

### 5.2. Portas de Saída (`internal/core/ports/ports.go`)
- `SettlementRepository`:
  - `GetCumulativeHouseholdBalance(ctx context.Context) (*domain.HouseholdBalanceView, error)`
  - `CreateTransfer(ctx context.Context, transfer *domain.SettlementTransfer) error`
  - `ListRecentTransfers(ctx context.Context, limit int) ([]domain.SettlementTransfer, error)`
  - `UpdateUserPixAndWeight(ctx context.Context, userID uuid.UUID, pixKey, pixType, city string, weight float64) error`

### 5.3. Endpoints REST da API Gin
- `GET /api/v1/settlements/balance` - Retorna o balanço acumulado da casa, cotas, saldos e sugestões com QR Code Pix.
- `POST /api/v1/settlements/transfers` - Registra um pagamento/transferência realizada entre moradores.
- `GET /api/v1/settlements/transfers` - Histórico de transferências e liquidações.
- `PATCH /api/v1/users/:id/split-config` - Atualiza a chave Pix e peso de rateio do morador.
- `PATCH /api/v1/purchases/:id/shared` - Alterna se uma compra é compartilhada ou pessoal.

### 5.4. Bot do Telegram
- Comando `/rateio`:
  - Exibe o balanço líquido atual da casa.
  - Se houver pendência para o morador vinculado ao Telegram, exibe botão inline: `[ 📱 Pagar via Pix ]`.
  - Ao clicar, o bot gera e envia o QR Code do credor diretamente no chat junto com a string Copia e Cola e o botão `[ ✅ Já Paguei ]`.

---

## 6. Experiência do Usuário (Frontend Svelte 5)

### 6.1. Nova Aba "Rateio & Pix" (`activeTab = 'settlement'`)
1. **Resumo da Residência:**
   - Total em compras compartilhadas.
   - Status da casa: *"Todas as contas equilibradas"* ou *"X transferências pendentes para equilíbrio"*.
2. **Cards de Moradores:**
   - Avatar, nome, percentual de rateio configurado (ex: `50%` ou peso customizado).
   - Indicador de saldo:
     - Card Verde com ícone de recebimento: `A Receber: +R$ 200,00`
     - Card Vermelho com ícone de envio: `A Pagar: -R$ 200,00`
     - Card Neutro: `Equilibrado: R$ 0,00`
3. **Seção de Conciliação e Pagamento Pix:**
   - Card interativo da transferência sugerida: `[Morador B] ─── R$ 200,00 ───► [Morador A]`.
   - QR Code Pix gerado na tela com alta legibilidade.
   - Botão **"Copiar Pix Copia e Cola"** com feedback visual imediato.
   - Botão **"Registrar Pagamento"** (abre modal para confirmar data e observação opcional).
4. **Configuração de Chave Pix e Peso no Perfil do Morador:**
   - No modal de usuários/moradores, campos para:
     - Chave Pix (com máscara para CPF/Telefone se aplicável).
     - Tipo da chave (CPF, E-mail, Celular, EVP).
     - Peso de Rateio (ex: 1.0, 1.5, etc.) com cálculo em tempo real da porcentagem resultante na casa.
5. **Switch no Formulário de Compras:**
   - Toggle switch elegante: `[x] Compra Compartilhada da Casa` (explicação: *"Desative para compras 100% pessoais que não entram no rateio"*).

---

## 7. Próximos Passos de Execução

1. **Migration SQL:**
   - Adicionar colunas `pix_key`, `pix_key_type`, `pix_city`, `split_weight` na tabela `household_users`.
   - Adicionar coluna `is_shared` na tabela `purchases`.
   - Criar tabela `settlement_transfers`.
2. **Backend Go:**
   - Implementar codificador EMVCo BR Code e cálculo de CRC16.
   - Implementar cálculo contábil do balanço cumulativo ponderado e algoritmo Min-Cash-Flow.
   - Registrar rotas REST em `/api/v1/settlements` e comando `/rateio` no bot do Telegram.
3. **Frontend Svelte 5:**
   - Desenvolver visualização `SettlementView.svelte` com cards de moradores, QR Code Pix e modal de quitação.
   - Atualizar tela de edição de moradores (`UsersView.svelte` / modal) para configurar chave Pix e peso.
   - Adicionar toggle `is_shared` nas telas de upload de notas e compra manual.
