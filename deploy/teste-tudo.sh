#!/usr/bin/env bash
# Runs Tract the way Render's free plan does: one container, 512 MB, a tenth of a processor,
# a port chosen by the platform, a Redis of 25 MB and 50 connections, and the database
# somewhere else. For CI.
set -euo pipefail
[ "${CI:-}" = true ] || { echo "este teste só roda no CI" >&2; exit 1; }
passo() { echo; echo "=== $*"; }
falha() { echo "FALHOU: $*" >&2; docker logs --tail 60 tudo >&2; exit 1; }
site=http://127.0.0.1:10000
mestra=chave-mestra-do-teste-0123456789abcdef
senha='uma senha de teste longa'
# chamar METODO CAMINHO STATUS [curl...]
chamar() {
  local metodo=$1 caminho=$2 espera=$3 status; shift 3
  status=$(curl -s -o /tmp/corpo -w '%{http_code}' -X "$metodo" -H 'Content-Type: application/json' "$@" "$site$caminho" || true)
  [ "$status" = "$espera" ] || falha "$metodo $caminho respondeu $status, e não $espera: $(cat /tmp/corpo)"
}
subir() {
  docker rm -f tudo > /dev/null 2>&1 || true
  docker run -d --name tudo --network tudo --memory 512m --memory-swap 512m --cpus 0.1 -p 127.0.0.1:10000:10000 \
    -e RENDER=true -e PORT=10000 -e TRACT_BILLING_SIGNUP_ENABLED=true \
    -e TRACT_DATA_SOURCE_DNS='postgresql://tract:senha@banco:5432/tract?sslmode=disable&channel_binding=require' \
    -e TRACT_REDIS_DNS=redis://fila:6379 \
    -e TRACT_SERVER_SECRET_KEY=$mestra -e TRACT_RECON_SECRET_KEY=outra-chave-do-teste-0123456789 \
    "$TRACT_IMAGE" tract-tudo > /dev/null
  local inicio=$SECONDS
  for _ in $(seq 1 150); do
    curl -sf "$site/health" > /dev/null && { echo "subiu em $((SECONDS - inicio)) segundos"; return; }
    [ "$(docker inspect -f '{{.State.Running}}' tudo)" = true ] || falha "caiu enquanto subia"
    sleep 1
  done
  falha "não respondeu em 150 segundos"
}
parado() { for _ in $(seq 1 40); do [ "$(docker inspect -f '{{.State.Running}}' tudo)" = false ] && return; sleep 1; done; falha "$1"; }

passo "sem as chaves ele nem começa"
docker run --rm "$TRACT_IMAGE" tract-tudo && falha "começou sem configuração"

passo "subir"
docker network create tudo > /dev/null
docker run -d --name banco --network tudo -e POSTGRES_USER=tract -e POSTGRES_PASSWORD=senha -e POSTGRES_DB=tract postgres:16 > /dev/null
docker run -d --name fila --network tudo redis:7.2 redis-server --maxmemory 25mb --maxmemory-policy noeviction --maxclients 50 > /dev/null
for _ in $(seq 1 30); do docker exec banco pg_isready -U tract -d tract -h 127.0.0.1 > /dev/null && break; sleep 1; done
subir
curl -s "$site/app/" | grep -q '<div id="root">' || falha "o painel não abriu"
docker top tudo | grep -q 'tract workers' || falha "o trabalhador não está rodando"

passo "o que é interno pede chave"
for caminho in /backup /backup-s3 /mocked-account /accounts; do chamar GET "$caminho" 401; done
[ "$(curl -s -o /dev/null -w '%{http_code}' "$site/metrics")" != 200 ] || falha "/metrics está aberto"

passo "usuários, e um limite por visitante"
chamar POST /console/auth/bootstrap 201 -H "X-Tract-Key: $mestra" -d "{\"email\":\"operador@teste.com\",\"password\":\"$senha\"}"
for i in $(seq 1 5); do chamar POST /signup 201 -H 'CF-Connecting-IP: 203.0.113.7' -H "X-Forwarded-For: 9.9.9.$i" -d "{\"email\":\"a$i@teste.com\"}"; done
chamar POST /signup 429 -H 'CF-Connecting-IP: 203.0.113.7' -H 'X-Forwarded-For: 9.9.9.9' -d '{"email":"a6@teste.com"}'
chamar POST /signup 201 -H 'CF-Connecting-IP: 203.0.113.8' -d '{"email":"b@teste.com"}'

passo "cabe na fila grátis"
abertas=$(docker exec fila redis-cli info clients | tr -d '\r' | sed -n 's/^connected_clients://p')
recusadas=$(docker exec fila redis-cli info stats | tr -d '\r' | sed -n 's/^rejected_connections://p')
echo "conexões abertas: $abertas de 50; recusadas: $recusadas"
[ "$recusadas" = 0 ] || falha "a fila recusou conexões"

passo "os dados não moram no contêiner"
docker stats --no-stream --format 'memória: {{.MemUsage}}' tudo
docker stop -t 45 tudo > /dev/null
[ "$(docker inspect -f '{{.State.ExitCode}}' tudo)" = 0 ] || falha "não desligou direito"
subir
chamar POST /console/auth/login 200 -d "{\"email\":\"operador@teste.com\",\"password\":\"$senha\"}"

passo "metade parada não finge que está tudo bem"
docker exec tudo bash -c 'for p in /proc/[0-9]*; do tr "\0" " " < "$p/cmdline" 2> /dev/null | grep -q "^tract workers" && kill -9 "${p#/proc/}"; done; true'
parado "o servidor continuou sozinho depois que o trabalhador caiu"
[ "$(docker inspect -f '{{.State.ExitCode}}' tudo)" != 0 ] || falha "a plataforma não saberia que caiu"

passo "levar os dados para o servidor instalado"
cd "$(dirname "$0")"
entrar_no_servidor() { curl -ks -o /dev/null -w '%{http_code}' -X POST -H 'Content-Type: application/json' -d "{\"email\":\"mudou@teste.com\",\"password\":\"$senha\"}" https://localhost/console/auth/login; }
subir
chamar POST /console/auth/signup 201 -d "{\"email\":\"mudou@teste.com\",\"password\":\"$senha\"}"
[ "$(entrar_no_servidor)" != 200 ] || falha "o servidor já conhecia a conta"
docker network connect tract_interna banco
sudo sh -c 'docker compose exec -T copia pg_dump -Fc --no-owner --no-privileges "postgresql://tract:senha@banco:5432/tract?sslmode=disable&channel_binding=disable" > copias/do-neon.dump'
sudo ./restaurar.sh copias/do-neon.dump --sim
[ "$(entrar_no_servidor)" = 200 ] || falha "a conta não chegou ao servidor"

echo; echo "TUDO CERTO"
