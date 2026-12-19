# Plano — Contas restritas da live monitorada ("assistentes da live")

## Objetivo

Permitir que o dono da organização crie até **2 contas por live monitorada**
(por username TikTok) que entram no painel **somente naquela live**, com
permissão **apenas de leitura + "Marcar como Respondido"** (Fila PIX e fila de
presentes alvo). Essas contas **não** podem conectar/monitorar outras lives,
**não** podem criar/operar enquete nem sorteio (veem o estado, sem controles) e
**não** podem alterar configurações, enviar mensagens, priorizar presentes nem
gerenciar a organização.

Decisões confirmadas com o cliente:

| Tema | Decisão |
|---|---|
| Limite "2 contas" | 2 por live monitorada (username) vinculada à conta |
| Criação | O dono cria no painel (nome, e-mail, senha inicial), já vinculada à live |
| "Marcar como respondido" | Fila PIX (`POST /api/pix/tickets/{id}/answer`) **e** presentes alvo (`POST /api/target-gift-history/answer`) |
| Enquete/sorteio | Pode **ler** estado (GET); todos os POST de controle retornam 403 e os botões ficam ocultos |

## Estado atual relevante

- Papéis por organização: apenas `owner` e `operator` (`organization_members.role
  CHECK IN ('owner','operator')` em `backend/internal/database/postgres.go:156`).
  `operator` é hoje "ajudante somente leitura".
- Autorização central em `backend/internal/view/tenant.go`: `tenantMiddleware`
  usa `t.CanManageOrg()` + allowlist `operatorReadPath(method, path)`. Todo
  membro não-dono só passa em GETs de uma lista fechada.
- Tenant resolvido por `tenantResolver.resolve` (`internal/view/tenant.go`) a
  partir de `GetMembership(userID)` (`organization_members`, 1 org por usuário).
- Lives: `organization_allowed_lives(org_id, username, active)` limita os
  usernames que a org pode monitorar (`database/local_identity.go`,
  `teams/administration.go`); `EnforceAllowedLives` derruba monitores fora da
  lista. Estado por org: `controller.GetState(orgID)` devolve a **primeira** live
  monitorada e `GetLiveStates(orgID)` todas (`controller/app.go:160-169`).
- SSE é publicado por **organização** (`view/sse.go:publishSSE`), sem filtro por
  live; `sseClient` guarda `orgID` e `userID`.
- Criação de conta local com Argon2id: `auth.Store.CreateSubscriber`
  (`internal/auth/local_accounts.go`); senha exige 12–128 caracteres
  (`auth/local_store.go:51`). Revogação de sessões em massa existe em
  `auth/local_store.go`.
- Fila PIX é **por organização** (`pix_tickets.org_id`), não por live.
- Botões hoje: `frontend/pix.js:709` (`/api/pix/tickets/{id}/answer`) e
  `frontend/renderer.js:1061` (`/api/target-gift-history/answer`).
- `handleOrgMembers` / `teams.Summary` / `teams.Allocate` tratam
  `organization_members` como equipe (vagas/convites).

## Modelo de dados

1. **Novo papel** `live_assistant` em `organization_members.role`
   (`model.OrgRoleLiveAssistant = "live_assistant"`, incluir em `ValidOrgRole`).
   Migração idempotente no boot (`database/postgres.go`): dropar/re-criar a
   constraint `CHECK (role IN ('owner','operator','live_assistant'))`.
2. **Nova tabela `live_assistants`** (uma linha por conta restrita):
   ```sql
   CREATE TABLE IF NOT EXISTS live_assistants (
     org_id     TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
     user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
     live_name  TEXT NOT NULL,             -- username TikTok normalizado
     slot       SMALLINT NOT NULL CHECK (slot IN (1,2)),
     created_by TEXT NOT NULL,
     created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
     PRIMARY KEY (org_id, live_name, slot),
     UNIQUE (user_id),
     UNIQUE (org_id, user_id)
   );
   ```
   - O `UNIQUE (org_id, live_name, slot)` com `slot IN (1,2)` garante **no
     banco** o máximo de 2 contas por live (mesmo sob concorrência).
   - `ENABLE ROW LEVEL SECURITY` para manter paridade com as demais tabelas
     (lembrando: RLS sem política não é fronteira — isolamento segue na
     aplicação; registrar em `docs/security/RELATORIO.md`).
3. Essas contas **não** ocupam vaga da equipe: não passam por
   `organization_seats`/`organization_invitations` e ficam **fora** das listagens
   de equipe (`ListOrgMembers` filtra `role <> 'live_assistant'`; `teams.Summary`
   e `/api/admin/orgs/{id}/members` idem). Contas restritas não podem ser
   promovidas via `SetRole`/`handleOrgMembersUpdate`.

## Autorização

### Contexto de tenant

- `tenant.Tenant` ganha `LiveScope string` (username da live vinculada) e
  helpers: `IsOwner()`, `IsOperator()`, `IsLiveAssistant()`.
- `tenantResolver.resolve`: ao ler a membership com role `live_assistant`, carrega
  `live_assistants.live_name`; se o vínculo não existir ou a live estiver
  inativa em `organization_allowed_lives`, resolve para `code = "assistant_revoked"`
  (403 com mensagem própria, sem conceder acesso à org).

### Matriz de permissões (substitui `operatorReadPath` por tabela declarativa)

Criar em `view/permissions.go` uma função `authorize(t tenant.Tenant, method, path string) error`
com três perfis. `tenantMiddleware` passa a chamá-la (mantendo `CanManageOrg`
para gestão).

| Rota | owner / admin | operator (ajudante) | live_assistant |
|---|---|---|---|
| `/api/auth/*`, `/api/profile` | ok | ok | ok |
| `GET /events`, `/api/state`, `/api/lives`, `/api/gifts`, `/api/available-gifts`, `/api/target-gift-history`, `/api/pinned-comments`, `/api/ranking`, `/api/sorteio`, `/api/enquete`, `/api/history`, `/api/settings`, `/api/pix/tickets`, `/api/pix/tickets/{id}`, `/api/pix/media/*`, `/api/pix/contacts/*`, `/api/pix/values`, `/api/pix/whatsapp/status`, `/api/org/allowed-lives` | ok | ok | ok, **porém escopado à live** (ver abaixo) e sem dados de WhatsApp/valores? — manter leitura, é somente exibição |
| `POST /api/pix/tickets/{id}/answer` | ok | 403 (hoje) | **ok** |
| `POST /api/target-gift-history/answer` | ok | 403 (hoje) | **ok** |
| `POST /api/monitoring/attach` | ok | 403 | **ok só com `username == LiveScope`** |
| `POST /api/monitoring/beacon-disconnect` | ok | 403 | ok (só desafoga o próprio vínculo) |
| `POST /api/enquete/*`, `POST /api/sorteio/*` | ok | 403 | **403** |
| `POST /api/settings`, `/api/connect`, `/api/disconnect`, `/api/clear-history`, `/api/pix/tickets/{id}/messages`, `/api/pix/tickets/{id}/...` (demais POST), `/api/target-gift-history/priority`, `/api/questions/random` (POST), `/api/correlations/feedback`, `/api/correlations/classifier-shadow`, `/api/org/*` de gestão, `/api/admin/*` | ok | 403 | **403** |
| `POST /api/pix/whatsapp/*` | ok | 403 | 403 |

Regra geral do assistente: **GET da allowlist de observação + exatamente 2 POSTs
de resposta + attach do próprio live**. Qualquer outra coisa → 403 com mensagem
"conta restrita da live: ação não permitida".

### Escopo por live (isolamento dos dados)

- `handleLives`: para `live_assistant` retorna apenas a live do `LiveScope`.
- `handleState`: adicionar `controller.GetStateForLive(orgID, live)`; assistente
  recebe o estado da sua live (não a "primeira live da org"). Dono/operador
  mantêm o comportamento atual.
- `handleHistory`, `handleTargetGiftHistory`, `handlePinnedComments`,
  `handleRanking`, `/api/questions/random`: se `LiveScope != ""`, **forçar**
  `live = LiveScope`; se o request pedir outra live → 403.
- `handleMonitoringAttach` / `handleConnect`: assistente só pode anexar-se à
  live do escopo; qualquer outro username → 403. `handleDisconnect` idem.
- `handleSSE`: `sseClient` ganha `liveScope`; `publishSSE` passa a receber (ou o
  payload passa a carregar) o `live` do evento e só entrega a clientes com
  `liveScope == ""` ou `liveScope == live`. Eventos sem live (ex.: settings,
  fila PIX) seguem apenas para clientes sem escopo, **exceto** os que o
  assistente precisa ver da fila PIX (tickets) — nesses, entregar a todos os
  clientes da org. Revisar cada chamada de `publishSSE` para rotular o live.
- **Trade-off explícito**: a Fila PIX é por organização; o assistente que marca
  um ticket como respondido atua sobre a fila da org (não há vínculo
  ticket↔live). Isso é aceito pelo cliente e deve constar na UI ("você está
  respondendo à fila PIX da organização").

## API do dono (gestão das contas restritas)

Todas exigem `requireOrgManager` (`owner`/admin) e gravam em
`organization_audit_logs` (`live.assistant.created`, `.password`, `.deleted`).

- `GET /api/lives/assistants?live=<username>` → lista as contas da live
  (id, nome, e-mail, slot, criadoEm; nunca senha/hash) e `max: 2`.
- `POST /api/lives/assistants` `{live, displayName, email, password}`
  → valida `live` ∈ `organization_allowed_lives` ativas (e org ≠ legado);
  cria `users` (Argon2id, e-mail único), `organization_members` com role
  `live_assistant`, linha em `live_assistants` no primeiro slot livre, tudo na
  mesma transação com `lockOrg`; se os dois slots estiverem ocupados → 409
  "limite de 2 contas por live atingido".
- `POST /api/lives/assistants/password` `{userId, password}` → redefine senha e
  **revoga todas as sessões** do usuário (e derruba SSE: `kickSSE("", userID)`).
- `DELETE /api/lives/assistants?userId=<id>` (ou `POST .../delete`) → remove
  vínculo + membership + desativa a conta (`users.active=false`) e revoga
  sessões; libera o slot. `invalidate` + `kickSSE`.

Validações: senha 12–128 (regra atual), e-mail válido/único (`ErrDuplicateSignup`
→ 409), `live` normalizada por `NormalizeUsername`, `displayName` limitado.
Sem convite por e-mail (decisão do cliente) — por isso o e-mail é apenas login
(mesmo que sintético) e não há etapa de aceite.

## UI

- `handleAuthMe` (`view/auth_handlers.go`) passa a devolver `role` e
  `liveScope` (e `isOwner`/`canManage`), para o front-end entrar em "modo
  assistente".
- Front-end em modo assistente (`auth.js`/`renderer.js`/`pix.js`/`index.html`):
  - seletor de lives travado na live vinculada (sem botão conectar/desconectar);
  - ocultar/desabilitar: configurar settings, conectar/desconectar live, enviar
    mensagem PIX, priorizar presente alvo, toda a barra de enquete (start/stop/
    reset) e sorteio (start/stop/draw/reset/participantes);
  - manter visíveis: telas de leitura (rankings, comentários fixados, histórico,
    estado de enquete/sorteio em modo texto) e os botões **"Marcar como
    Respondido"** (PIX) e **"Respondido"** (presente alvo);
  - banner "Conta restrita — acesso somente à live @<live>".
- Tela do dono (`frontend/index.html` + `teams-ui.js`/`renderer.js`): seção
  "Contas da live" dentro do contexto de cada live, com até 2 linhas, criar
  (nome, e-mail, senha), redefinir senha e remover; estado de "2 de 2
  utilizadas" desabilita o botão de criar.

## Testes

1. **Matriz de autorização** (`view/tenant_test.go` + novo
   `view/permissions_test.go`): para cada rota relevante × papel
   (owner/operator/live_assistant) verificar 200/403; casos explícitos:
   assistente 403 em `POST /api/enquete/start|stop|reset`,
   `/api/sorteio/start|stop|draw|reset|participants*`, `/api/settings`,
   `/api/connect`, `/api/disconnect`, `/api/pix/tickets/{id}/messages`,
   `/api/target-gift-history/priority`, gestão de org/equipe; 200 em
   `POST /api/pix/tickets/{id}/answer` e
   `POST /api/target-gift-history/answer`.
2. **Escopo por live**: `GET /api/lives` devolve 1 live; `/api/state` da live
   vinculada; `handleHistory?live=outra` → 403; attach em `outra` → 403; SSE
   com `liveScope` não recebe evento de outra live.
3. **Limite de 2 contas** (integração com Postgres): terceira criação → 409;
   criação concorrente de 2 pedidos simultâneos respeita os 2 slots; remover
   libera slot; redefinir senha revoga sessão (token antigo → 401).
4. **Revogação de acesso**: live removida/desativada em
   `organization_allowed_lives` → assistente recebe 403 e SSE é derrubado.
5. **Membro fora da equipe**: `GET /api/org/members`, `/api/org/seats` e
   `teams.Summary` não listam contas restritas; `handleOrgMembersUpdate` não
   promove conta restrita.
6. **Front-end** (`frontend/*.test.mjs`): modo assistente oculta os controles
   proibidos e mantém os dois botões de resposta.
7. **Migração idempotente**: rodar `migratePostgres()` duas vezes com schema já
   existente (papel novo + tabela nova).

Antes do merge, revisar o diff com subagente `reviewer` usando
`deepseek/deepseek-v4-pro` (regra do `AGENTS.md`), com foco em escalação de
privilégio, vazamento cross-live e limitação de contas.

## Ordem de implementação

1. Migração/módulo de dados: `database/postgres.go` (constraint + tabela +
   RLS), `database/local_identity.go` (RLS parity), `model/entities.go`
   (papel/constante).
2. Store dos assistentes (`internal/teams/assistants.go` ou
   `internal/database/live_assistants.go`): Create/List/Delete/ResetPassword/
   ByUser/ForLive com `lockOrg`.
3. Tenant + permissões: `tenant/tenant.go`, `view/tenant.go`,
   `view/permissions.go`.
4. Endpoints do dono (`view/live_assistants.go` + rotas em `server.go`).
5. Escopo por live nas leituras/attach + `controller.GetStateForLive`.
6. SSE com `liveScope` e rótulo de live nos eventos.
7. Filtros de equipe (`ListOrgMembers`, `teams.Summary`,
   `handleAdminOrgMembers`) e `handleAuthMe`.
8. UI (modo assistente + seção "Contas da live").
9. Testes, revisão DeepSeek, atualização de `docs/auth-local.md` (papel
   `live_assistant`, limite 2 por live) e de `AGENTS.md`/`docs/security`.

## Riscos e pontos de atenção

- **Escalada de privilégio**: `SetRole`, `handleOrgMembersUpdate`,
  `handleAdminUsersUpdate` e `teams.Allocate` precisam recusar/ignorar contas
  `live_assistant` para não converter a conta restrita em membro pleno.
- **`tenantExemptAdmin`/`tenantExempt`** não mudam, mas a matriz de permissões
  precisa vir antes de qualquer handler novo.
- **SSE**: `publishSSE` é chamado em muitos pontos; se algum evento não for
  rotulado com a live, o assistente perde o evento (seguro por omissão), mas o
  dono continua recebendo. Revisar para não quebrar UI do assistente (estado da
  live, fila PIX, presentes alvo, enquetes/sorteio em leitura).
- **Legado**: org de legado (`model.DefaultOrgID`) não pode ter contas
  restritas (mesma regra de não aceitar membros).
- **Off-boarding**: remover conta restrita deve também sair das listas de
  `AttachMonitoring` (watchers) e derrubar SSE imediatamente.
- **Limite de monitores**: contas restritas **não** criam monitores (não podem
  conectar lives); apenas assistem à live já monitorada pelo dono/equipe.
