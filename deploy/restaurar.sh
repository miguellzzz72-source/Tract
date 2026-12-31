#!/usr/bin/env bash
# Puts the database back to a copy. Everything recorded after that copy is lost.
#   ./restaurar.sh copias/tract-20270105-060000.dump
set -euo pipefail
cd "$(dirname "$0")"

copia="${1:-}"
[ -f "$copia" ] || { echo "uso: ./restaurar.sh copias/ARQUIVO.dump" >&2; ls copias/*.dump 2>/dev/null >&2 || true; exit 1; }
if [ "${2:-}" != --sim ]; then
  echo "Isto troca todos os dados atuais pelos de $copia."
  read -rp "Digite RESTAURAR para continuar: " resposta
  [ "$resposta" = RESTAURAR ] || { echo "Nada foi mudado."; exit 1; }
fi

banco() { docker compose exec -T postgres "$@"; }
# Read before anything is touched: a broken file must not cost the current data.
banco pg_restore --list < "$copia" > /dev/null || { echo "erro: o arquivo não é uma cópia válida; nada foi mudado" >&2; exit 1; }

docker compose stop server worker copia
echo "Guardando o estado atual em copias/antes-da-restauracao.dump"
umask 077
banco pg_dump -U tract -d tract --format=custom > copias/antes-da-restauracao.dump
banco dropdb -U tract --force --if-exists tract_nova
banco createdb -U tract tract_nova
# Into a new database, so that a failure halfway leaves the old one in place.
banco pg_restore -U tract -d tract_nova --exit-on-error --no-owner < "$copia" ||
  { banco dropdb -U tract --force tract_nova; docker compose start server worker copia; echo "erro: a restauração falhou; os dados de antes continuam" >&2; exit 1; }
banco psql -U tract -d postgres -v ON_ERROR_STOP=1 -q \
  -c 'DROP DATABASE IF EXISTS tract_antiga WITH (FORCE)' \
  -c 'ALTER DATABASE tract RENAME TO tract_antiga' \
  -c 'ALTER DATABASE tract_nova RENAME TO tract'
docker compose up -d --wait --wait-timeout 300 server worker
docker compose start copia
echo "Dados restaurados. O banco anterior ficou guardado como tract_antiga."
