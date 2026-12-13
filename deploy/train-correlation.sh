#!/usr/bin/env sh
# Treina o modelo de correlação (Random Forest) com os pins fixados do banco
# de produção. Conecta via SSH ao VPS, abre um túnel local para o Postgres do
# container e roda backend/cmd/backfill-pinned-correlation.
#
# A gravação é idempotente e NÃO apaga nada:
#   INSERT ... ON CONFLICT (org_id, group_id, candidate_slot) DO NOTHING
#
# Uso:
#   ./deploy/train-correlation.sh compare              # métricas das duas janelas (nada gravado)
#   ./deploy/train-correlation.sh apply runtime        # grava amostras (janela runtime)
#   ./deploy/train-correlation.sh apply wide           # grava amostras (janela wide)
#   ./deploy/train-correlation.sh restart-backend      # reinicia o backend (retreino na hidratação)

set -eu

SSH_HOST="root@143.95.162.200"
SSH_PORT="22022"
APP_DIR="/opt/tiktok-live-monitor"
PG_CONTAINER="tiktok-live-monitor-postgres-1"
PG_NETWORK="tiktok-live-monitor_default"
TUNNEL_PORT="55432"
DB_USER="tlm"
DB_NAME="tiktok_live_monitor"

MODE="${1:-compare}"
WINDOW="${2:-}"

case "$MODE" in
  compare) ;;
  apply)
    if [ "$WINDOW" != "runtime" ] && [ "$WINDOW" != "wide" ]; then
      echo "uso: $0 apply runtime|wide" >&2
      exit 1
    fi
    ;;
  restart-backend)
    ssh -p "$SSH_PORT" "$SSH_HOST" \
      "cd $APP_DIR && docker compose -f docker-compose.production.yml restart backend" 2>/dev/null
    echo "Backend reiniciado — a consolidação retreinará as orgs na hidratação do modelo."
    exit 0
    ;;
  *)
    echo "uso: $0 compare | apply runtime|wide | restart-backend" >&2
    exit 1
    ;;
esac

echo ">> Obtendo credenciais e IP do Postgres no VPS..."
PG_PASS="$(ssh -p "$SSH_PORT" "$SSH_HOST" \
  "grep -E '^POSTGRES_PASSWORD=' $APP_DIR/.env | cut -d= -f2-" 2>/dev/null)"
PG_IP="$(ssh -p "$SSH_PORT" "$SSH_HOST" \
  "docker inspect -f '{{range \$k, \$v := .NetworkSettings.Networks}}{{if eq \$k \"$PG_NETWORK\"}}{{\$v.IPAddress}}{{end}}{{end}}' $PG_CONTAINER" 2>/dev/null)"
if [ -z "$PG_PASS" ] || [ -z "$PG_IP" ]; then
  echo "falha ao obter credenciais/IP do Postgres no VPS" >&2
  exit 1
fi

echo ">> Abrindo túnel local 127.0.0.1:$TUNNEL_PORT -> $PG_IP:5432..."
ssh -p "$SSH_PORT" -o ExitOnForwardFailure=yes -o ServerAliveInterval=30 \
  -N -L "$TUNNEL_PORT:$PG_IP:5432" "$SSH_HOST" 2>/dev/null &
TUNNEL_PID=$!
trap 'kill "$TUNNEL_PID" 2>/dev/null || true' EXIT INT TERM
sleep 2
if ! kill -0 "$TUNNEL_PID" 2>/dev/null; then
  echo "túnel SSH falhou (porta $TUNNEL_PORT ocupada?)" >&2
  exit 1
fi

if [ "$MODE" = "apply" ]; then
  set -- --apply --window "$WINDOW"
else
  set --
fi

echo ">> Rodando backfill (modo $MODE)..."
cd "$(dirname "$0")/../backend"
DATABASE_URL="postgres://$DB_USER:$PG_PASS@127.0.0.1:$TUNNEL_PORT/$DB_NAME?sslmode=disable" \
  go run ./cmd/backfill-pinned-correlation "$@"