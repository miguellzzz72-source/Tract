#!/usr/bin/env bash
# Copies the data, then moves to the newest version.
set -euo pipefail
cd "$(dirname "$0")"
docker compose exec -T copia /bin/bash /copia.sh agora
exec ./instalar.sh
