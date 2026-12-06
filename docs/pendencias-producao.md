# Pendências para produção

Itens adiados durante o deploy (Fly.io `sjc` + Cloudflare Pages + Supabase `us-west-2`). Marcar `[x]` ao concluir.

## Backend (Fly.io)

- [x] **Bot do Telegram**: produção usa `@pechincha_prod_bot`, token próprio em `fly secrets` (não reusar o token de dev: dois processos com o mesmo token geram erro 409 e perda de mensagens).
- [x] **Conta Fly em trial**: a máquina era parada após 5 min ("Trial machine stopping"). Forma de pagamento adicionada; a máquina agora roda contínua (API e bot).
- [x] **CORS**: `CORS_ALLOWED_ORIGINS=https://pechincha-as2.pages.dev` (o nome `pechincha.pages.dev` já era de outra conta). Se um dia usar domínio próprio, incluí-lo aqui com `fly secrets set`.

## Frontend (Cloudflare Pages)

- Projeto `pechincha` ligado ao GitHub: cada push na `master` publica sozinho (mesmo commits só de backend disparam build). Previews desligados, porque o CORS só libera o domínio de produção.
- [ ] **Domínio próprio (opcional)**: hoje é `pechincha-as2.pages.dev`. Se adicionar um domínio, atualizar o CORS no Fly.
- [ ] **Metadados apontam para `https://pechincha.app`**: `frontend/index.html` (canonical, `og:url`, `og:image`), `public/robots.txt` e `public/sitemap.xml`. Trocar pelo domínio real (ou um próprio). Para uso privado do casal, considerar `Disallow: /` no `robots.txt`.
- [ ] **Certificado SEFAZ (A1)**: não configurado. Quando houver, subir como segredo em arquivo (`[[files]]` com `secret_name` no `fly.toml`) e definir `SEFAZ_CERT_PATH` / `SEFAZ_CERT_PASSWORD`.
- [x] **Monitoramento**: `.github/workflows/uptime.yml` checa API, banco (via `/auth/status`) e frontend a cada 15 min; falha gera e-mail do GitHub. Limites: o GitHub desativa workflows agendados após 60 dias sem atividade no repo (reativar em Actions) e o cron pode atrasar. Se incomodar, migrar para UptimeRobot/Better Stack.
- [x] **Script de backup**: `scripts/backup-db.ps1` faz `pg_dump` do schema `public` via Docker e salva em `~\Backups\pechincha` (fora do repo, que é público). Restauração testada em Postgres descartável.
- [ ] **Agendar o backup**: hoje é manual. Rodar `.\scripts\backup-db.ps1` uma vez por mês, ou criar uma tarefa mensal no Agendador de Tarefas do Windows. O Docker precisa estar aberto na hora.
- [ ] **Rotação de backups**: o script não apaga dumps antigos (cada um tem ~150 KB hoje).

## App mobile (Expo) — Fase 5 adiada

- [ ] **Publicar o app para produção**: adiado porque o app precisa de vários ajustes antes. Quando retomar: `eas.json` e `expo-updates` já estão configurados; falta `eas init` + `eas update:configure` (conta Expo) e `eas build -p android --profile preview`. Para testar antes disso, a tela de URL customizada do app (`storage.getCustomApiUrl`) já aceita a URL do Fly. Apps nativos não enviam `Origin`, então o CORS não deve bloquear.

## Banco (Supabase)

- [ ] **Limpeza apontada pelo advisor** (impacto nulo com o volume atual): índice duplicado em `purchase_items` (`idx_purchase_items_purchase_id` e `purchase_items_purchase_id_idx`), 4 FKs sem índice, políticas RLS com `auth.<função>()` reavaliada por linha. Fazer via `RunAutoMigrations`.
- [ ] **Dados de dev e produção no mesmo banco**: o backend local e o de produção usam o mesmo projeto Supabase. Avaliar um projeto separado para dev.

## Observações

- Produção usa um `JWT_SECRET` próprio: tokens emitidos pelo backend local não valem em produção (é preciso logar de novo).
