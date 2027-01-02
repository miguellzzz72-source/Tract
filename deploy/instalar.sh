#!/usr/bin/env bash
# Installs Tract on this server. Safe to run again: an existing .env is kept.
set -euo pipefail
cd "$(dirname "$0")"
umask 077

falha() { echo "erro: $*" >&2; exit 1; }

command -v docker > /dev/null || falha "o Docker não está instalado; veja o passo 3 do README"
docker compose version > /dev/null 2>&1 || falha "falta o Docker Compose; veja o passo 3 do README"
docker info > /dev/null 2>&1 || falha "sem permissão para usar o Docker; rode com sudo"

# Apache or nginx on the same machine would only show up later, as an error of Docker's.
if [ -z "${TRACT_PULAR_PORTAS:-}" ] && [ -z "$(docker compose ps -q caddy 2> /dev/null)" ]; then
  ocupadas=$(ss -ltnpH '( sport = :80 or sport = :443 )' 2> /dev/null || true)
  [ -z "$ocupadas" ] || falha "outro programa usa a porta 80 ou 443; pare-o antes:
$ocupadas"
fi

# The free machines have 1 GB. Tract fits, but an update or a system upgrade may not, and
# then Linux kills the database. Undo with: swapoff /swap-tract; rm /swap-tract; and the
# line of /etc/fstab.
memoria=${TRACT_MEMORIA_KB:-$(awk '/^MemTotal/ {print $2}' /proc/meminfo)}
if [ "$(id -u)" = 0 ] && [ "$memoria" -lt 1900000 ] && [ -z "$(swapon --noheadings)" ]; then
  echo "Servidor com pouca memória: criando 2 GB de reserva em /swap-tract."
  if fallocate -l 2G /swap-tract && chmod 600 /swap-tract && mkswap /swap-tract > /dev/null && swapon /swap-tract; then
    grep -q '^/swap-tract ' /etc/fstab || echo '/swap-tract none swap sw 0 0' >> /etc/fstab
  else
    rm -f /swap-tract
    echo "Não consegui criar a reserva; sigo sem ela." >&2
  fi
fi

if [ ! -f .env ]; then
  dominio="${TRACT_DOMAIN:-}"
  [ -n "$dominio" ] || read -rp "Endereço do Tract, sem https (ex.: tract.duckdns.org): " dominio
  [[ "$dominio" =~ ^[A-Za-z0-9.-]+$ ]] || falha "endereço inválido: $dominio"
  segredo() { head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n'; }
  # Written whole or not at all: a half .env would be kept by the next run.
  sed -e "s|^TRACT_DOMAIN=.*|TRACT_DOMAIN=$dominio|" \
      -e "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$(segredo)|" \
      -e "s|^TRACT_SERVER_SECRET_KEY=.*|TRACT_SERVER_SECRET_KEY=$(segredo)|" \
      -e "s|^TRACT_RECON_SECRET_KEY=.*|TRACT_RECON_SECRET_KEY=$(segredo)|" \
      modelo.env > .env.novo
  mv .env.novo .env
  echo "Criei o arquivo .env com chaves novas."
fi

mkdir -p copias
perfil=()
grep -q '^COPIA_EXTERNA=sim' .env && perfil=(--profile externa)

[ -n "${TRACT_SEM_BAIXAR:-}" ] || docker compose "${perfil[@]}" pull
docker compose "${perfil[@]}" up -d --wait --wait-timeout 300 caddy server worker postgres redis ||
  { docker compose ps; docker compose logs --tail 40 server; falha "o Tract não subiu; as linhas acima dizem por quê"; }
docker compose "${perfil[@]}" up -d
# A container keeps the file it started with, and an update brings another.
docker compose exec -T copia cat /copia.sh 2> /dev/null | cmp -s - copia.sh || docker compose restart copia
docker compose exec -T caddy cat /etc/caddy/Caddyfile 2> /dev/null | cmp -s - Caddyfile || docker compose restart caddy

dominio=$(sed -n 's/^TRACT_DOMAIN=//p' .env)
cat <<FIM

O Tract está no ar em https://$dominio/app/

Agora:
  1. Guarde uma cópia do arquivo $(pwd)/.env fora deste servidor, em um cofre de senhas.
     Sem ele, nem as cópias dos dados devolvem as credenciais dos clientes.
  2. Abra o endereço acima e crie o primeiro usuário. A chave mestra é o valor de
     TRACT_SERVER_SECRET_KEY nesse arquivo.
FIM
