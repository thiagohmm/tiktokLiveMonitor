# Treinar os modelos com perguntas fixadas do banco de produção

## Context

O banco de produção (VPS, `tiktok_live_monitor`) tem **1.450 comentários fixados** (`pinned_comments`),
dos quais **731 parecem pergunta** — validação humana de que eram perguntas/pedidos reais. Hoje:

- O **Random Forest de correlação** (`backend/internal/correlationrf/`, 22 features) aprende só com
  feedback do operador: **122 amostras / 9 grupos** em 2 orgs — o modelo efetivo é o seed canônico.
- O **classificador de perguntas** (`ml/question/` + `backend/internal/questionclassifier/`) tem
  inferência Go pronta (softmax linear, n-grams hash 4096) mas **nenhum modelo embarcado nem
  integrado**. O gate de "pergunta" hoje é regex (`looksLikeQuestion`,
  `backend/internal/monitor/helpers.go:114`), que alimenta o `questionBuffer` → correlação
  Presente↔Pergunta **e** o sorteio de pergunta (`/api/questions/random`).

O plano transforma isso num roadmap em 6 fases: dataset de 20 mil exemplos → treino/validação com
metas → integração Go com `go:embed` → RF 22→26 features (probabilidades do classificador) →
shadow mode em produção. Backfill dos pins fixados entra como fonte de rótulos reais no caminho.

## Decisões confirmadas

| Decisão | Escolha |
|---|---|
| Alvos | RF de correlação **e** classificador de perguntas |
| Pins | Só os que parecem pergunta (~731) |
| Janela RF (backfill) | Gerar nas duas (runtime 3 min vs alargada 15 min), comparar métricas, aplicar a melhor |
| Execução do backfill | Local via túnel SSH para o Postgres do VPS |
| Dataset | 20.000 exemplos sintéticos (5.000 por classe, com erros de português/abreviações/gírias/sem pontuação) + mensagens reais anonimizadas para validar |
| Treino | Local no Mac mini M4 Pro (sem GPU); fallback CNN pequena se o linear não bater as metas |
| Metas de produção | Precisão perguntas ≥ 95%, Recall ≥ 90%, F1 macro ≥ 90%, latência < 1 ms/msg, memória < 5 MB |
| Integração | Pesos via `go:embed`; regex atual mantida como fallback |
| RF | 22 → 26 features (+4 probabilidades), `FeatureVersion` 1 → 2, modelos antigos preservados |
| Produção | Shadow mode primeiro (classifica sem interferir), comparar, só então ativar |

## Pipeline existente (reuso)

- Features RF: `correlationrf.ExtractGroupFeatures` (`backend/internal/correlationrf/features.go`) e
  regex de intenção (`reInterrogativeStart/Phrase`, `reRequestImperative`, `reGiftMetaChatter`) —
  reutilizadas como heurísticas de pseudo-rotulagem e de geração do dataset.
- Persistência RF: INSERT idempotente direto em `correlation_samples` com
  `ON CONFLICT (org_id, group_id, candidate_slot) DO NOTHING` (mesma constraint da tabela),
  `source="pinned-backfill"`, vetores zero-PII. **Nenhum DELETE**: reexecuções não duplicam nem
  apagam dados existentes (decisão do usuário: nunca remover dados).
- Retreino RF: `AppController.RetrainOrgCorrelationModel`
  (`backend/internal/controller/correlations.go`) — treina sobre todos os `correlation_samples` da org
  (peso 2,5) + âncoras seed (0,25), promotion gate, persistência em `correlation_models`, consolidação
  automática na hidratação (`EnsureOrgCorrelationModel`).
- Isolamento por versão já existe: `correlation_samples.feature_version` +
  `ListCorrelationSamples(orgID, featureVersion, …)` — samples v1 ficam isolados automaticamente no v2.
- Classificador: `ml/question/train.py` (softmax linear, saída `{"version":1,"weights","bias"}` já
  compatível com `questionclassifier.Load`) e `backend/internal/questionclassifier/classifier.go`
  (inferência pura, `Predict(text) [4]float64` em ordem question/request/statement/noise).
- Gate atual de perguntas: `looksLikeQuestion` (`monitor/helpers.go`) em `events.go:156` (alimenta
  `questionBuffer`) e sorteio em `controller/app.go:342` (`GetRandomFollowerQuestion`).
- Padrão CLI one-off: `backend/cmd/import-identities` (`database.OpenFromEnv()`).
- Métricas RF pós-deploy: `ml/export_correlation_metrics.py`.

## Fases

### Fase 0 — Backfill dos pins fixados no RF de correlação (v1, valor imediato)

**Novo** `backend/cmd/backfill-pinned-correlation/main.go` (roda local via túnel SSH; branch de
trabalho: **`lite-sem-ia`**). Execução padronizada pelo script **`deploy/train-correlation.sh`**
(conecta no VPS → abre túnel para o Postgres do container → roda o comando localmente):

```sh
./deploy/train-correlation.sh compare              # métricas das duas janelas (nada gravado)
./deploy/train-correlation.sh apply runtime|wide   # grava amostras (idempotente, sem DELETE)
./deploy/train-correlation.sh restart-backend      # retreino na hidratação do modelo
```

1. Pins que parecem pergunta → tempo real do comentário = cópia em `user_messages` (mesmo
   `uniqueId` + texto folded, a até 2 h do ts do pin — os dois timestamps divergem nos dois
   sentidos, p50 ≈ 76 s; sem cópia, usa o ts do próprio pin). Âncora = presente-alvo do mesmo
   `uniqueId` em `target_gift_history` mais próxima desse tempo
   (runtime: [coment−3min, coment+10s]; wide: [coment−15min, coment+5min]; `Diamonds` via `gifts`
   do mesmo doador em ±2 min, senão pula).
2. Candidatos = `user_messages` da mesma `live_name` na janela [âncora−3min, âncora+10s] (runtime)
   ou [âncora−15min, âncora+5min] (wide); doadores primeiro (cap 8) + outros até 14; timestamps
   ascendentes; cópia do pin = `label 1` (funde `is_follower` do pin), demais `label 0`;
   pin sem cópia entra como candidato próprio se a janela permitir; `ExtractGroupFeatures`;
   `group_id="pinned-<id>"`.
3. `--compare` (default): treina em memória as duas janelas e imprime top1/brier por org — nada
   gravado. `--apply --window <vencedora>` grava com `source="pinned-backfill"` via INSERT
   idempotente (**sem DELETE, sem pruning**).
4. Restart do backend no VPS (`train-correlation.sh restart-backend`) → consolidação retreina as
   orgs; verificar com `export_correlation_metrics.py` e `GET /api/correlations/model`.

Os samples nascem em `FeatureVersion=1` (constante compilada). Na Fase 4 (v2) o mesmo comando é
**re-executado**: re-extrai tudo do banco com as 26 features — o aprendizado dos pins migra junto.

### Fase 1 — Dataset de 20.000 exemplos (5.000 × 4 classes)

**Novo** `ml/question/datasets/` (raw exports no `.gitignore`; dataset final anonimizado versionado):

1. **Extração real (anonimizada)** via túnel: `user_messages` (45.415) + pins-pergunta (731) —
   remover `uniqueId`/nicknames; dedupe por texto; exportar `ml/question/datasets/raw_messages.jsonl`.
2. **Geração sintética** (eu, o agente, em lotes): ~5.000 por classe no estilo de chat de live TikTok
   PT-BR — erros de português, abreviações ("pq", "vc", "td"), gírias, ausência de pontuação, emojis.
   Semente de variação: mensagens reais (perturbações de typo/abreviação) + exemplos novos.
3. **Validação com reais**: subconjunto de mensagens reais anonimizadas rotulado manualmente
   (revisão sua) vira o conjunto de **validação session-independente** (lives inteiras no teste,
   nunca buckets de hash).
4. Formato: `ml/question/datasets/pinned-v1.jsonl` com `{"text":…, "label":"question|request|statement|noise"}`.

### Fase 2 — Treinar e validar (Mac mini M4 Pro, sem GPU)

1. Baseline: `python3 ml/question/train.py` no dataset sintético (numpy, CPU).
2. Avaliação no holdout real: precisão/recall/F1 por classe + latência/memória.
3. **Metas (gate para produção):** precisão perguntas ≥ 95%, recall ≥ 90%, F1 macro ≥ 90%,
   < 1 ms por mensagem, < 5 MB adicionais.
4. Se o linear não atingir: **CNN pequena** (1D conv sobre embeddings de character n-gram, com export
   JSON próprio) mantendo inferência **pura Go** (restrição do `questionclassifier`: zero dependências);
   benchmark Go (`testing.B` + medição de heap) para latência/memória.

### Fase 3 — Integração ao backend Go

1. `backend/internal/questionclassifier/model.json` embarcado com `//go:embed` (primeiro `go:embed`
   do backend); `Load` no boot; se ausente/inválido → **regex fallback** (`looksLikeQuestion`).
2. `monitor`: gate do `questionBuffer` passa a usar `P(question)` do modelo (com fallback regex);
   probabilidades disponíveis no payload de correlação.
3. Sorteio (`GetRandomFollowerQuestion`) e RF consomem as probabilidades (Fase 4).
4. Flag de operação: `QUESTION_CLASSIFIER=off|shadow|on` (default `shadow` na Fase 5).

### Fase 4 — Random Forest 22 → 26 features (FeatureVersion 2)

1. `correlationrf` importa `questionclassifier` (sem ciclo): `ExtractGroupFeatures` acrescenta
   `p_question, p_request, p_statement, p_noise` → `NumFeatures=26`, `FeatureVersion=2`.
   Modelo embarcado é injetado no pacote (nil → probabilidades neutras 0,25 para compat de testes).
2. **Seed retreinado** para 26 features (`seed.go` inalterado na lógica — extrator novo já basta).
3. **Preservar modelos antigos** (migração idempotente em `database/postgres.go`):
   `correlation_models` hoje tem PK só em `org_id` — migrar para PK `(org_id, feature_version)`
   (tabela nova + copy + swap); `SaveCorrelationModel` com `ON CONFLICT (org_id, feature_version)`.
   Samples v1 permanecem em `correlation_samples` (isolados pelo filtro de versão — já implementado).
4. Re-executar `cmd/backfill-pinned-correlation --apply` (gera samples v2 dos pins) + feedbacks v1
   ficam preservados; orgs retreinam no v2 quando `groupCount(v2) > trainedGroups(v2)`.
5. Durante a transição, orgs com poucos samples v2 usam o seed v2 (promotion gate existente evita
   promotar modelo ruim) — nada de dados é apagado.

### Fase 5 — Shadow mode em produção

1. Deploy com `QUESTION_CLASSIFIER=shadow`: modelo classifica **todas** as mensagens; decisões atuais
   (regex) permanecem as que valem.
2. Telemetria: log estruturado por divergência (texto sem PII além do comentário já logado hoje;
   classe regex vs classe modelo + probabilidades) + contadores agregados por hora num endpoint
   interno/debug (sem schema novo).
3. Comparar por alguns dias de lives reais; só então `QUESTION_CLASSIFIER=on` (e depois remover
   shadow). Rollback = voltar a flag para `shadow`/`off` (fallback regex automático).

## Files to modify

- `backend/cmd/backfill-pinned-correlation/main.go` + teste (novo) — Fase 0
- `deploy/train-correlation.sh` (novo) — Fase 0: SSH → túnel → banco → treino
- `ml/question/datasets/` + `ml/question/build_pinned_dataset.py` (novos) — Fase 1
- `ml/question/train.py` (possível ajuste de split/avaliação) + `ml/question/model.json` ou CNN
  export — Fase 2
- `backend/internal/questionclassifier/` (embed + load + API de probabilidades) — Fase 3
- `backend/internal/monitor/` (`events.go`, `helpers.go`, `correlation.go`) — gate por modelo + shadow — Fases 3/5
- `backend/internal/correlationrf/features.go`, `seed.go` (26 features, version 2) — Fase 4
- `backend/internal/database/postgres.go`, `correlations.go` (PK composta + upsert por versão) — Fase 4
- `.gitignore` (exports raw) — Fase 1

## Steps

- [x] 1. Túnel SSH + `DATABASE_URL` local validado
- [x] 2. Fase 0: implementar backfill, teste unitário, `--compare`, `--apply` na janela vencedora,
      restart + verificação (`export_correlation_metrics.py`, badge "Floresta treinada")
- [ ] 3. Fase 1: exportar+anonimizar reais; gerar 20k sintéticos; validação manual com você;
      dataset final JSONL
- [ ] 4. Fase 2: treinar linear; avaliar no holdout real contra as metas; CNN se necessário
- [ ] 5. Fase 3: embed + integração do gate + fallback regex + flag `QUESTION_CLASSIFIER`
- [ ] 6. Fase 4: 26 features + FeatureVersion 2 + seed v2 + migração PK composta + re-backfill v2
- [ ] 7. Fase 5: deploy shadow; acompanhar divergências; ativar após validação
- [ ] 8. Push final + deploy de produção seguindo `PRODUCAO.md` (backup Postgres antes)

## Verification

- Fase 0: dry-run relata grupos/pulados; pós-apply `SELECT source, COUNT(*) FROM correlation_samples
  GROUP BY source`; `top1_accuracy` em `correlation_models`.
- Fase 2: relatório de precisão/recall/F1 por classe no holdout real + benchmark Go de latência
  (< 1 ms) e heap (< 5 MB) — metas do usuário como critério de aceite.
- Fase 3: testes Go do gate (modelo presente/ausente → fallback); `go build`, `go vet`, suítes
  backend e frontend verdes.
- Fase 4: `FeatureVersion=2` isolado — modelo v1 preservado em `correlation_models` (duas linhas por
  org durante transição); seed v2 promueve; backfill v2 gravado.
- Fase 5: logs de divergência fluem sem alterar decisões; painel continua com regex; ativar só após
  comparação aprovada.
- Rollback geral: flags `QUESTION_CLASSIFIER`; amostras do backfill **nunca são apagadas** — se
  precisar reverter, restaure o backup pré-deploy do VPS (a gravação é idempotente e os samples
  v1 ficam isolados por `feature_version`); modelos v1 intactos na tabela migrada; backups
  pré-deploy no VPS.