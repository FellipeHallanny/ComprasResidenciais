# Plano: várias casas (multi-household)

Escrito em 2026-12-20, a partir do código em `master` (`580af935`). Objetivo: permitir que outras casas usem o Pechincha sem enxergar os dados umas das outras, como pré-requisito da publicação do app (ver `docs/relatorio-evolucao-plataforma.md`, seção 9).

## 1. Onde o código assume uma casa só

| Ponto | Evidência | Risco se abrir hoje |
|---|---|---|
| Não existe a entidade casa | `RunAutoMigrations` (`backend/internal/adapters/repositories/postgres/postgres_repos.go:42`) | Todos os usuários caem no mesmo "lar". |
| Repositórios listam tudo | `ListPurchases`, `GetCatalogWithPrices`, `GetGlobalSummary`, `ListAllViews`, `GetCumulativeData`, `userRepo.ListAll`, ... | Uma casa vê compras, despensa e saldo da outra. |
| Busca por id sem dono | `GetPurchaseByID`, `pantryRepo.GetByID`, `userRepo.GetByID` | IDOR: quem tiver o UUID lê ou edita dado alheio. |
| Despensa única por produto | `CONSTRAINT uq_pantry_canonical_product UNIQUE (canonical_product_id)` (`postgres_repos.go:136`) | Duas casas não conseguem monitorar o mesmo produto. |
| Alerta da despensa vai para todos | `SendPantryAlert` chama `userService.ListUsers` (`backend/internal/adapters/handlers/telegram/bot.go:789`) | Alerta da casa A chega no Telegram da casa B. |
| Saldo do rateio é global | `GetHouseholdBalance()` sem parâmetro (`handler.go`, `bot.go:347`) | Rateio mistura casas. |
| Cadastro só do primeiro admin | `SetupInitialAdmin` recusa se já existe admin (`backend/internal/core/services/auth_service.go:110`) | Não há como uma casa nova se cadastrar. |
| Lojas editáveis por qualquer admin | `PUT/DELETE /stores/:id` com `RequireAdminMiddleware` (`handler.go`) | Admin de uma casa altera ou apaga loja usada por outras. |
| MCP sem escopo | `backend/internal/adapters/handlers/mcp/mcp_server.go` (ex.: `delete_household_user`) | Ferramentas agem sobre todas as casas. |

## 2. Decisões de modelo (recomendadas)

1. **Um usuário pertence a uma casa** (`household_users.household_id NOT NULL`). Decidido: quem participar de outra casa faz outro cadastro, com outro e-mail. Não haverá tabela N:N. O e-mail continua único globalmente, porque o login é por e-mail.
2. **Tabelas com dono:** `household_users`, `purchases`, `pantry_items`, `settlement_transfers` e `stores` ganham `household_id`. `purchase_items` herda via `purchases`, e `telegram_link_tokens` via usuário.
3. **Lojas por casa:** decidido que só o admin da casa edita lojas. Por isso cada casa tem as próprias lojas (`stores.household_id`), e o admin edita e apaga só as dela. `FindOrCreateByName` passa a procurar dentro da casa. O que identifica a mesma loja entre casas é o CNPJ, usado só na agregação regional (decisão 9).
4. **Produtos compartilhados:** `canonical_products` continua global, porque o matching por embedding melhora com mais dados. As telas de catálogo, preços e categorias mostram só o que a casa comprou (join com `purchases.household_id`). Risco conhecido: o nome de um produto digitado à mão entra no catálogo global; por isso, nunca mostrar a uma casa um produto que ela não comprou.
5. **Escopo explícito nos repositórios:** os métodos de tabelas com dono recebem `householdID uuid.UUID` como parâmetro, em vez de ler do `context`. Assim o compilador aponta cada chamador esquecido. Busca por id filtra `AND household_id = $n` e devolve "não encontrado" quando o dono é outro.
6. **De onde vem a casa:** `domain.User` ganha `HouseholdID`. O `ValidateToken` já carrega o usuário do banco (com cache), então o handler usa `GetCurrentUser(c).HouseholdID`. O JWT não muda, e não é preciso deslogar ninguém.
7. **Unicidades por casa:** despensa vira `UNIQUE (household_id, canonical_product_id)`, e a chave fiscal (quick win Q2 do relatório) vira `UNIQUE (household_id, fiscal_key) WHERE fiscal_key <> ''`.
8. **Entrada só por convite, com e-mail verificado:** decidido. Não existe cadastro aberto. Uma tabela `invites` (`token_hash`, `email`, `household_id` opcional, `role`, `expires_at`, `used_at`, `created_by`) atende os dois casos:
   - **Casa nova:** convite sem `household_id`, emitido só pelo administrador da plataforma (lista de e-mails em `PLATFORM_ADMIN_EMAILS`). Quem aceita vira admin da casa nova.
   - **Membro novo:** convite com `household_id`, emitido pelo admin da casa. Substitui o `POST /users` com senha definida pelo admin.
   O link do convite vai por e-mail. Clicar nele e definir a senha já prova que o e-mail é da pessoa, então o convite também é a verificação (`household_users.email_verified_at`). O token é aleatório, guardado só como hash, de uso único e com validade de 7 dias. Os usuários atuais recebem `email_verified_at` preenchido no backfill.
   [FATO] Hoje o backend não envia e-mail nenhum: é preciso escolher um provedor (ver pergunta 1).
9. **Preço médio regional (futuro):** decidido que vale, por região. Preparação barata agora: guardar `cnpj`, `city` e `uf` na loja. A UF já vem nos 2 primeiros dígitos da chave da NFC-e, e a cidade vem da consulta de CNPJ (`opencnpj`) que já existe. A agregação agrupa por produto canônico + cidade e só mostra uma média quando houver compras de pelo menos 3 casas diferentes, para que não dê para deduzir o que uma casa específica pagou.
10. **Sem RLS na v1:** o backend conecta com um papel que ignora RLS, e aplicar `SET LOCAL` por transação no pool é uma mudança grande. A proteção fica nos repositórios mais os testes de isolamento. RLS pode virar uma segunda camada depois.
11. **Migração sem tabela de versão:** o backfill pode ser idempotente, como o resto do `RunAutoMigrations`:
   ```sql
   CREATE TABLE IF NOT EXISTS households (id UUID PRIMARY KEY DEFAULT gen_random_uuid(), name VARCHAR(255) NOT NULL, created_at TIMESTAMPTZ DEFAULT CURRENT_TIMESTAMP);
   INSERT INTO households (id, name) VALUES ('<uuid fixo da casa legada>', 'Casa') ON CONFLICT (id) DO NOTHING;
   ALTER TABLE purchases ADD COLUMN IF NOT EXISTS household_id UUID REFERENCES households(id);
   UPDATE purchases SET household_id = '<uuid fixo>' WHERE household_id IS NULL;
   ALTER TABLE purchases ALTER COLUMN household_id SET NOT NULL;
   CREATE INDEX IF NOT EXISTS purchases_household_purchased_at_idx ON purchases (household_id, purchased_at DESC);
   -- o mesmo para household_users, pantry_items, settlement_transfers
   ```
   Para todas as casas novas, a casa legada é só mais uma, e os dados do casal continuam onde estão.

### Pessoas, saída e rateio (termos em `GLOSSARY.md`)

12. **Morador sem acesso:** o admin cadastra um morador só pelo nome; o convite é opcional. Convidar quem já é morador liga o acesso ao mesmo registro.
13. **Operador:** é o "administrador da plataforma" das decisões acima. Não vê os dados de outras casas.
14. **Retirada de acesso e saída são ações separadas**, e `is_blocked` deixa de existir. Sem acesso, o morador continua no rateio; a saída encerra a permanência e o acesso.
15. **Saída:** permitida com saldo pendente, após aviso com o valor; acertos podem ser registrados depois. O e-mail é liberado e o nome fica no histórico. Quem volta é o mesmo morador, num novo período.
16. **Último admin:** só sai depois de promover outro morador com acesso. Se ninguém mais tiver acesso, a casa é arquivada, sem apagar dados.
17. **Rateio pela data da compra** (`docs/adr/0001-rateio-pela-data-da-compra.md`), com o peso vigente nela. O admin escolhe a data de entrada e de mudança de peso (hoje por padrão). Peso zero significa que não divide.
18. **Casos de borda:** compra anterior a todas as entradas é dividida entre os primeiros moradores; compra anterior à entrada de quem pagou é sugerida como não compartilhada, com confirmação.
19. **Migração sem mudar saldo:** moradores atuais contam desde o início com o peso atual (peso `<= 0` vira 1, como o código já trata); os bloqueados entram como quem já saiu.
20. **Sempre alguém para dividir:** a casa não pode ficar sem nenhum morador com peso maior que zero numa data. Mudar um peso para zero ou registrar uma saída que deixaria a casa assim é recusado, para a divisão nunca ter divisor zero.

## 3. Fases (um PR por fase)

### PR 1: schema e backfill (sem mudança de comportamento)
- `households`, colunas `household_id` (inclusive em `stores`), backfill, `NOT NULL`, índices compostos e troca das unicidades (despensa e chave fiscal), tudo em `RunAutoMigrations`. As lojas atuais vão para a casa legada.
- `household_users.email_verified_at` (preenchido para quem já existe) e colunas `city`/`uf` em `stores` (podem ficar vazias por enquanto).
- `domain.User.HouseholdID` e leitura dele em `scanUserRow`.
- Antes do deploy: `.\scripts\backup-db.ps1`. Testar o backfill no contêiner descartável com um dump restaurado.
- Esforço: P/M.

### PR 2: escopo nos repositórios, serviços e HTTP
- Parâmetro `householdID` em todos os métodos de tabelas com dono (lista da seção 1) e nos ports correspondentes (`backend/internal/core/ports/ports.go`).
- Serviços repassam o valor. Handlers tiram de `GetCurrentUser(c)`.
- `canActOn` (`middleware.go:94`) também exige a mesma casa.
- Catálogo, categorias, resumo e comparação de preço filtram pelas compras da casa.
- Lojas: `PUT/DELETE /stores/:id` continuam com `RequireAdminMiddleware`, mas agora só alcançam lojas da casa do admin. `GET /stores` lista só as da casa.
- Teste de integração (contêiner descartável): duas casas com dados próprios. Para cada rota de listagem e de busca por id, verificar que a casa A não vê nem altera nada da casa B.
- Esforço: G. É o PR principal, e o de maior risco.

### PR 3: canais e rotinas em segundo plano
- Telegram: o usuário vem do `chat_id`, e a casa vem do usuário. `SendPantryAlert` envia só aos usuários da casa do alerta, e `ListItemsPendingAlert` passa a devolver `household_id`.
- Recálculo da despensa e ticker de alertas (`backend/cmd/server/main.go:200`) percorrem casa por casa.
- MCP: variável `MCP_HOUSEHOLD_ID` obrigatória. Todas as ferramentas usam essa casa.
- Testes: `bot_test.go` e `pantry_service_test.go` com duas casas.
- Esforço: M.

### PR 4: rateio por data, saída e retirada de acesso
- Períodos de permanência e histórico de pesos por morador em `RunAutoMigrations`, com o backfill da decisão 19.
- `settlement_service.go`: dividir cada compra entre os moradores da data dela (decisões 17 e 18).
- Saída, retirada de acesso, último admin e casa arquivada no lugar do bloqueio (decisões 14 a 16).
- Web e mobile: datas de entrada e de peso, aviso de saldo na saída e sugestão de "não compartilhada".
- Testes: saldos iguais antes e depois do backfill; entrada, saída e volta no meio do histórico; peso zero; compra anterior a todas as entradas; recusa de peso zero ou saída que deixe a casa sem quem divida (decisão 20).
- Esforço: M/G.

### PR 5: convites e verificação de e-mail
- Porta `EmailSender` em `ports.go` e adaptador Resend em `internal/adapters/email/resend` (HTTP puro). Em dev, sem `RESEND_API_KEY`, um adaptador que só registra o link no log.
- Tabela `invites` e rotas:
  - `POST /invites` (admin da casa convida membro; administrador da plataforma convida casa nova)
  - `GET /invites/:token` (mostra para qual casa é o convite)
  - `POST /invites/:token/accept` (nome + senha; cria o usuário e, se for casa nova, a casa, tudo em uma transação; rate limit como o login)
- `setup-admin` sai. `POST /users` continua criando morador sem acesso (decisão 12), mas deixa de aceitar senha definida pelo admin.
- Login recusa usuário com `email_verified_at` vazio (não deve acontecer, mas fecha a porta).
- Recuperação de senha pelo mesmo mecanismo de token por e-mail, já que agora existe envio.
- Frontend (`LoginView.svelte`, `HouseholdUsers.svelte`) e mobile (`AuthScreen`): tela de aceitar convite, tela de convidar membro e nome da casa no cabeçalho. O link do convite abre a web; o app mobile só faz login.
- Testes: token expirado, token reutilizado, convite de outra casa, e-mail já cadastrado.
- Esforço: M/G.

### PR 6 (futuro): preço médio regional
- Preencher `city`/`uf` da loja na criação (UF pela chave da NFC-e, cidade pela consulta de CNPJ) e um backfill para as lojas que já têm CNPJ.
- Endpoint de preço regional por produto canônico + cidade, mostrado só com 3 ou mais casas diferentes no período. Se a cidade não chegar a 3 casas, usa a UF com a mesma regra; se nem a UF chegar, não mostra nada.
- Esforço: M.

### Depois (fora deste plano)
- LGPD: exportar e excluir todos os dados de uma casa.
- Cota de uso do Gemini por casa (depende da métrica de tokens).
- Banco de dev separado do de produção.
- Lista de compras compartilhada, já criada com `household_id`.

## 4. Critérios de pronto
- Nenhuma consulta a tabela com dono sem `household_id` (conferir com grep em `backend/internal/adapters/repositories/postgres`).
- Teste de isolamento entre duas casas cobrindo todas as rotas protegidas, Telegram e MCP.
- Os dados do casal continuam visíveis e iguais depois do deploy do PR 1.
- `go vet ./...`, `go test ./...` e o teste de integração passam; swag regenerado após o PR 2, o PR 4 e o PR 5.

## 5. Decisões do dono (2026-12-20)
1. Um usuário pertence a uma casa só; quem participar de outra casa faz outro cadastro, com outro e-mail.
2. Entrada só por convite, com verificação de e-mail.
3. Só o admin da casa edita lojas (por isso as lojas passaram a ser por casa).
4. Preço médio anônimo entre casas: sim, por região.

5. Provedor de e-mail: **Resend**. O adaptador faz um `POST https://api.resend.com/emails` com `Authorization: Bearer $RESEND_API_KEY` via `net/http`, sem SDK novo. Configuração: `RESEND_API_KEY` e `EMAIL_FROM` em `fly secrets`. Antes de mandar convites reais é preciso um domínio próprio verificado no Resend (registros DNS), porque o remetente de teste do Resend só entrega para o e-mail da própria conta. Isso fecha junto com a pendência de domínio em `docs/pendencias-producao.md`.
6. Região do preço médio: **cidade**, caindo para a **UF** quando a cidade não tiver casas suficientes (menos de 3).

## 6. Perguntas em aberto
- Escolher o domínio próprio, pré-requisito do PR 5.
