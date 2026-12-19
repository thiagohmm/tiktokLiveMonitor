# Plano: Exclusão automática de lives com mais de 12 horas

## Contexto
Hoje os dados das lives (sessões em `live_sessions` + todas as tabelas com `live_id`)
só são removidos manualmente (`DeleteLiveSession`) ou via UI. O pedido é: **após 12 horas**,
tudo das lives anteriores deve ser deletado automaticamente.

## Decisões (confirmadas com o usuário)
- **Âncora:** `ended_at` — só sessão já encerrada com `ended_at < now() - 12h` é deletada.
  Sessões abertas (`ended_at IS NULL`) nunca são deletadas.
- **Escopo:** a sessão + todas as tabelas com `live_id` (via `liveIDTableNames()`):
  `user_messages`, `gifts`, `shares`, `likes`, `pinned_comments`, `anomaly_logs`,
  `target_gift_history`, `room_like_totals`, `live_minute_metrics`, `live_forecasts`.
  `correlation_samples` (org-scoped, sem live_id, aprendizado contínuo entre lives)
  **permanece** — é deliberadamente fora do escopo.
- **Mecanismo:** worker periódico em background no backend (padrão do
  `auth_maintenance.go`), a cada 1 hora.
- **Config:** env `LIVE_RETENTION_HOURS` (padrão `12`; `0` desliga a purge).

## Approach
1. Novo método no repositório (`backend/internal/database/sessions.go` ou novo arquivo
   `retention.go`): `DeleteStaleSessions(olderThan time.Duration, now time.Time) (int, error)`
   - Query: `SELECT id FROM live_sessions WHERE ended_at IS NOT NULL AND ended_at < now - olderThan`
   - Para cada id, reaproveitar o caminho de `DeleteLiveSession(id)` (mesmos `DELETE`
     por tabela + `live_sessions`, em uma transação por sessão).
   - Retorna número de sessões deletadas (log/contagem).
2. Interfaces: adicionar `DeleteStaleSessions(olderThan time.Duration, now time.Time) (int, error)`
   em `SessionRepository` (`model/repository.go`) e `model.Repository`.
3. Worker no `main.go` (junto com forecast counter/msg cache): ticker a cada 1h chamando
   o método com a duração de `LIVE_RETENTION_HOURS`; log de erro não derruba o processo.
   Padrão de config: `os.Getenv("LIVE_RETENTION_HOURS")`, default 12, `0` = desligado.
4. Não mexer em `DeleteLiveSession` nem na UI/SSE (sessões deletadas simplesmente saem
   da lista — comportamento já existente).

## Files to modify
- `backend/internal/model/repository.go` — interface `SessionRepository` + `Repository`
- `backend/internal/database/sessions.go` (ou novo `retention.go`) — implementação
- `backend/main.go` — wiring do worker
- `backend/internal/database/retention_test.go` (novo) — testes

## Reuse
- `DeleteLiveSession` (lives.go) — mesmo delete por tabela + transação.
- Padrão de worker: `backend/internal/view/auth_maintenance.go` (ticker + cleanup).
- `liveIDTableNames()` (postgres.go) — lista de tabelas a limpar.

## Steps
- [x] 1. `DeleteStaleSessions` no repositório + interface
- [x] 2. Wiring do worker em `main.go` com env `LIVE_RETENTION_HOURS` (padrão 12)
- [x] 3. Testes unitários (sessão antiga deletada; aberta preservada; tabelas limpas;
      `0` desliga)
- [x] 4. `go test ./...` no backend

## Verification
- `go test ./...` no backend (novos testes + anti-drift de liveIDColumns).
- Teste manual: setar `LIVE_RETENTION_HOURS=1`, encerrar uma live, esperar ticker
  (ou reiniciar) e confirmar que a sessão some de `/api/lives` e as tabelas ficam vazias.
