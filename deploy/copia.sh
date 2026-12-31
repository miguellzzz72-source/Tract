#!/bin/bash
# One copy of the database per day, kept for $DIAS days. "agora" makes one and leaves.
#
# A copy only gets its name after pg_restore reads it back, so a file called *.dump is
# one that opens.
set -euo pipefail
umask 077

copiar() {
  local nome="/copias/tract-$(date -u +%Y%m%d-%H%M%S).dump"
  rm -f /copias/*.parcial
  pg_dump --format=custom --file "$nome.parcial"
  pg_restore --list "$nome.parcial" > /dev/null
  mv "$nome.parcial" "$nome"
  date -u +%FT%TZ > /copias/ultima-ok
  # Old ones go only after a new one is safe.
  find /copias -name 'tract-*.dump' -mtime "+${DIAS:-14}" -delete
  echo "cópia pronta: $nome ($(du -h "$nome" | cut -f1))"
}

if [ "${1:-}" = agora ]; then
  copiar
  exit
fi

while true; do
  # A failed copy tries again in ten minutes instead of waiting for tomorrow.
  if copiar; then sleep 86400; else echo "a cópia falhou; nova tentativa em 10 minutos" >&2; sleep 600; fi
done
