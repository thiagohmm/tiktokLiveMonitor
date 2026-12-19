# Autenticação local e equipes no VPS

Usuários, senhas, sessões e organizações ficam no PostgreSQL
do VPS. SMTP/Resend apenas entrega mensagens. A conta administrativa existente
é importada pelo ID e papel originais; e-mail não concede administração.

## Primeira publicação

Não publique o frontend novo com o backend antigo nem remova credenciais da
origem antes da exportação. A troca de autenticação exige novo login e nova
senha para todos. Atualizações seguintes seguem o deploy normal.

1. Confirme imagem, compose e diretório realmente utilizados pelos containers;
   o diretório de deploy pode estar desatualizado em relação à imagem ativa.
2. Faça backup do PostgreSQL e copie o `.env` antigo para uma pasta privada de
   backup (permissões 700/600). Não imprima seus valores.
3. Exporte os usuários e perfis da origem, sem senhas ou sessões:

   ```sh
   python3 deploy/export-legacy-users.py --source-env backups/auth-before.env --output backups/users.json
   ```

   Esse utilitário é exclusivamente de migração; a aplicação não o utiliza.
   Ele interrompe a exportação se perfis e metadados divergirem em papel/ativação.
4. Gere a nova imagem, que também contém `/app/import-identities`.
5. Coloque a aplicação em manutenção e repita a exportação final para um novo
   arquivo. Não permita alterações administrativas na origem durante a troca.
6. Execute o importador em um container temporário da imagem nova, com o mesmo
   ambiente e rede do backend. Valide primeiro com rollback:

   ```sh
   docker compose -f docker-compose.production.yml run --rm --no-deps \
     -v "$PWD/backups:/migration" --entrypoint /app/import-identities backend \
     --file /migration/users.json
   ```

7. Aplique após resolver inconsistências. Preserve os links num arquivo privado:

   ```sh
   docker compose -f docker-compose.production.yml run --rm --no-deps \
     -v "$PWD/backups:/migration" --entrypoint /app/import-identities backend \
     --file /migration/users.json --apply \
     --activation-links-file /migration/activation-links.tsv
   ```

   O arquivo é criado com modo 600 e não deve ser enviado ao repositório. Abrir
   o link correspondente ao administrador define sua nova senha sem trocar ID
   ou papel. O importador nunca sobrescreve senhas locais já definidas.
8. Suba o backend novo e publique o frontend completo, incluindo `invite.html`,
   `invite.js` e `teams-ui.js`. Valide o login administrativo antes de reabrir.
9. Envie os links aos usuários com uma execução adicional usando `--apply
   --send-activation`, com SMTP/Resend configurado. Cada reenvio invalida o link
   anterior daquele usuário; contas com senha local já definida são ignoradas.
10. Remova `SUPABASE_*` do ambiente da aplicação, preserve o backup e valide
    operação sem acesso à origem. Não há fallback remoto de autenticação.

Mantenha o backup e o projeto antigo por pelo menos sete dias e até concluir a
validação. Não execute `docker compose down -v`. Falhas após a troca exigem
correção local ou restauração coordenada; sessões antigas não são reaproveitadas.

## Equipes e lives

- Dono principal + membros ilimitados (sem cobrança). A API aplica as regras de
  papel (dono opera e gerencia; ajudante visualiza), inclusive em chamadas feitas
  fora do navegador.
- Convites valem sete dias e criam a vaga automaticamente quando não há vaga
  livre. Reenvio invalida o link anterior.
- Revogação remove o vínculo, preserva conta/histórico e desconecta SSE.
- Apenas o administrador geral registra usernames TikTok autorizados.
- Regras antigas permanecem sem expansão até a primeira alocação. No painel de
  cada organização, selecione o dono principal e a posição de todos os membros
  antes de salvar a alocação.
- Salvar a primeira alocação ativa as regras da organização. Cadastre as contas
  TikTok antes disso. Novas organizações com dono já são ativadas nesse fluxo.

## Contas restritas da live (assistentes da live)

- Papel `live_assistant` em `organization_members`: conta criada pelo dono no
  painel (seção "Contas da live") para assistir a **uma única live** por
  username TikTok. **Máximo de 2 contas por live**, garantido no banco pela PK
  `(org_id, live_name, slot)` com `slot IN (1,2)` da tabela `live_assistants`
  (válido também sob concorrência).
- Sem convite por e-mail e sem vaga de equipe: a conta não aparece nas listagens
  de equipe (`/api/org/members`, vagas, convites), não ocupa assento e não pode
  ser promovida por gestão de papéis.
- Permissões: leituras de observação (estado, lives, histórico, presentes,
  ranking, enquete/sorteio **somente leitura**, Fila PIX) **escopadas à live
  vinculada**, mais exatamente duas escritas — "Marcar como Respondido" da
  Fila PIX (`POST /api/pix/tickets/{id}/answer`) e da fila de presentes alvo
  (`POST /api/target-gift-history/answer`) — e anexar/desconectar **própria**
  live. Qualquer outra chamada (enquete, sorteio, settings, conectar/desconectar
  outra live, mensagens PIX, prioridades, gestão de org/equipe) → 403 com a
  mensagem "conta restrita da live: ação não permitida".
- SSE do assistente só entrega eventos da própria live; eventos da organização
  (Fila PIX, settings, forecast) continuam chegando — a Fila PIX é por
  organização (trade-off aceito: o assistente responde tickets de toda a org).
- Gestão (dono): `GET/POST /api/lives/assistants`,
  `POST /api/lives/assistants/password` (redefine senha e revoga sessões) e
  `POST /api/lives/assistants/delete` (remove vínculo + membership, desativa a
  conta e libera o slot). Ações auditadas em `organization_audit_logs`
  (`live.assistant.created|password|deleted`).
- Revogação implícita: live removida/desativada em `organization_allowed_lives`
  ou vínculo apagado → tenant resolve com código `assistant_revoked` (403) e o
  SSE é derrubado. A org de legado (`model.DefaultOrgID`) não aceita contas
  restritas — e não é mais provisionada no boot (instalações antigas podem
  removê-la; os guardas pelo id permanecem).

A cobrança (preço por vaga, períodos e "Fila de pagamento") foi removida do
produto sem apagar dados: as tabelas `organization_seat_subscriptions`,
`organization_seat_payments`, a coluna `users.subscription_expires_at` e as
keys de preço/auditoria em `settings` permanecem no banco, sem leitura nem
escrita pela aplicação (ver `docs/plano-remocao-cobranca.md`).

## Configuração e manutenção

`DATABASE_URL`, `AUTH_ENABLED=1` e `SITE_URL` substituem a configuração de
identidade anterior. `SITE_URL` deve ser a origem pública exata (HTTPS em
produção). Alterações exigem Origin e CSRF; proxies devem preservar cookies e
cabeçalhos. `AUTH_ENABLED=0` é recusado com origem HTTPS.

Backup inclui usuários, hashes, sessões, tokens e todas as tabelas operacionais.
Não exponha o PostgreSQL ou os backups publicamente. O SMTP segue usando
`SMTP_*` ou `RESEND_API_KEY` e `MAIL_FROM`.

## Validação

Use PostgreSQL descartável em `TEST_DATABASE_URL`; nunca aponte testes para
produção. Execute `go test -race ./...`, `go vet ./...`, lint e `npm test`.

Critérios: login/recuperação local, conta administrativa preservada, nenhuma
chamada remota de identidade, isolamento entre duas organizações, leitura dos
ajudantes, concorrência de convites, revogação e vencimento com SSE aberto,
limite de 2 contas restritas por live, escopo por live (estado/histórico/SSE)
e matriz de permissões do assistente.
