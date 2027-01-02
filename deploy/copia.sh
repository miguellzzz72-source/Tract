#!/bin/bash
# A copy of the database every $COPIA_HORAS hours. Every copy of the last two days stays, and
# then one for each day, up to $DIAS days. "agora" makes one and leaves.
#
# A copy only gets its name after pg_restore reads it back, so a file called *.dump is
# one that opens.
set -euo pipefail
umask 077
horas=${COPIA_HORAS:-1}
pasta=${COPIA_PASTA:-/copias}

# The names carry the time, so this needs nothing from the files but their names.
limpar() {
  local recente velho dia antes='' arquivo
  recente=$(date -u -d '2 days ago' +%Y%m%d-%H%M%S)
  velho=$(date -u -d "${DIAS:-14} days ago" +%Y%m%d-%H%M%S)
  for arquivo in "$pasta"/tract-????????-??????.dump; do
    [ -f "$arquivo" ] || continue
    local hora=${arquivo##*/tract-}; hora=${hora%.dump}; dia=${hora%%-*}
    if [[ "$hora" < "$velho" ]] || { [[ "$hora" < "$recente" ]] && [ "$dia" = "$antes" ]; }; then rm -f "$arquivo"; else antes=$dia; fi
  done
  # A full disk stops the database. The oldest copies go first, and three always stay.
  while [ "$(df --output=pcent "$pasta" | tail -1 | tr -dc 0-9)" -ge "${COPIA_DISCO:-85}" ]; do
    mapfile -t lista < <(ls "$pasta"/tract-*.dump 2> /dev/null)
    [ "${#lista[@]}" -gt 3 ] || break
    echo "disco cheio: apagando ${lista[0]}" >&2
    rm -f "${lista[0]}"
  done
}

copiar() {
  local nome
  nome="$pasta/tract-$(date -u +%Y%m%d-%H%M%S).dump"
  rm -f "$pasta"/*.parcial
  pg_dump --format=custom --file "$nome.parcial"
  pg_restore --list "$nome.parcial" > /dev/null
  mv "$nome.parcial" "$nome"
  date -u +%FT%TZ > "$pasta/ultima-ok"
  # Old ones go only after a new one is safe.
  limpar
  echo "cópia pronta: $nome ($(du -h "$nome" | cut -f1))"
}

case "${1:-}" in
  agora) copiar; exit ;;
  limpar) limpar; exit ;;
esac

while true; do
  # A failed copy tries again in ten minutes instead of waiting for its next turn.
  if copiar; then sleep "$((horas * 3600))"; else echo "a cópia falhou; nova tentativa em 10 minutos" >&2; sleep 600; fi
done
