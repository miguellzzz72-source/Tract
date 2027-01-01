#!/bin/bash
# Server and worker in one container, for platforms that only run one, like Render's free
# plan. deploy/README.md has the steps. If either stops, both stop, and the platform
# starts the container again: half of Tract running would look like all of it.
set -euo pipefail

: "${TRACT_DATA_SOURCE_DNS:?falta o endereço do PostgreSQL}"
: "${TRACT_REDIS_DNS:?falta o endereço do Redis}"
: "${TRACT_SERVER_SECRET_KEY:?falta a chave mestra}"
: "${TRACT_RECON_SECRET_KEY:?falta a chave que protege as credenciais dos clientes}"

export TRACT_SERVER_PORT="${PORT:-${TRACT_SERVER_PORT:-5001}}"
export TRACT_SERVER_SECURE="${TRACT_SERVER_SECURE:-true}"
export TRACT_SERVER_SECURE_COOKIES="${TRACT_SERVER_SECURE_COOKIES:-true}"
export TRACT_RECONCILIATION_CANDIDATE_SOURCE="${TRACT_RECONCILIATION_CANDIDATE_SOURCE:-erp}"
export TRACT_BILLING_ENABLED="${TRACT_BILLING_ENABLED:-true}"
# Two processes share the few connections of a free database.
export TRACT_DATABASE_MAX_OPEN_CONNS="${TRACT_DATABASE_MAX_OPEN_CONNS:-15}"
export TRACT_DATABASE_MAX_IDLE_CONNS="${TRACT_DATABASE_MAX_IDLE_CONNS:-5}"
# A free database sleeps after five minutes without a query and bills the hours it is up. Let
# it sleep when nobody uses Tract, and drop the connections before it does.
export TRACT_IDLE_AFTER="${TRACT_IDLE_AFTER:-3m}"
export TRACT_DATABASE_CONN_MAX_IDLE_TIME="${TRACT_DATABASE_CONN_MAX_IDLE_TIME:-2m}"
# And a free Redis takes 50 connections, while the defaults keep 20 idle for each client.
export TRACT_REDIS_POOL_SIZE="${TRACT_REDIS_POOL_SIZE:-5}"
export TRACT_REDIS_MIN_IDLE_CONNS="${TRACT_REDIS_MIN_IDLE_CONNS:-1}"
# Render sets RENDER. Its edge is Cloudflare, which refuses a request that brings this
# header from outside.
if [ "${RENDER:-}" = true ]; then
  export TRACT_SERVER_CLIENT_IP_HEADER="${TRACT_SERVER_CLIENT_IP_HEADER:-CF-Connecting-IP}"
  # The address people open, which the company sign-in returns to.
  if [ -n "${RENDER_EXTERNAL_URL:-}" ]; then
    export TRACT_CONSOLE_URL="${TRACT_CONSOLE_URL:-${RENDER_EXTERNAL_URL%/}/app/}"
  fi
fi

tract migrate up
tract start &
tract workers &

parar() { trap - TERM INT; kill -TERM $(jobs -p) 2> /dev/null || true; wait; exit 0; }
trap parar TERM INT

codigo=0
wait -n || codigo=$?
echo "tract-tudo: um dos dois processos parou (código $codigo); encerrando o outro" >&2
kill -TERM $(jobs -p) 2> /dev/null || true
wait || true
exit 1
