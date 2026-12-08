#!/bin/sh
# Copyright 2024 Tract Finance Authors.
# Copyright 2024-2026 Tract Finance Authors.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#
# Creates tract.json with docker-compose defaults when missing. Edit tract.json
# directly for custom configuration.

set -eu

# Keep URL parsing deterministic and encode credentials byte-by-byte.
export LC_ALL=C

ROOT_DIR="$(cd "$(dirname "$0")" && pwd)"
CONFIG_FILE="${ROOT_DIR}/tract.json"

if [ -f "${CONFIG_FILE}" ]; then
    exit 0
fi

# Docker creates a directory when the bind-mount source file is missing.
if [ -d "${CONFIG_FILE}" ]; then
    rm -rf "${CONFIG_FILE}"
fi

url_encode() {
    value=$1
    encoded=""

    while [ -n "${value}" ]; do
        character=${value%"${value#?}"}
        case "${character}" in
            [a-zA-Z0-9.~_-]) encoded="${encoded}${character}" ;;
            *) encoded="${encoded}$(printf '%%%02X' "'${character}")" ;;
        esac
        value=${value#?}
    done

    printf '%s' "${encoded}"
}

json_escape() {
    value=$1

    while [ -n "${value}" ]; do
        character=${value%"${value#?}"}
        case "${character}" in
            '"') printf '\\"' ;;
            '\') printf '\\\\' ;;
            [[:cntrl:]]) printf '\\u%04x' "'${character}" ;;
            *) printf '%s' "${character}" ;;
        esac
        value=${value#?}
    done
}

POSTGRES_USER=${POSTGRES_USER:-postgres}
POSTGRES_PASSWORD=${POSTGRES_PASSWORD:-password}
POSTGRES_DB=${POSTGRES_DB:-tract}

if [ -n "${TRACT_DATA_SOURCE_DNS:-}" ]; then
    DATA_SOURCE_DNS=${TRACT_DATA_SOURCE_DNS}
else
    ENCODED_USER=$(url_encode "${POSTGRES_USER}")
    ENCODED_PASSWORD=$(url_encode "${POSTGRES_PASSWORD}")
    ENCODED_DB=$(url_encode "${POSTGRES_DB}")
    DATA_SOURCE_DNS="postgres://${ENCODED_USER}:${ENCODED_PASSWORD}@postgres:5432/${ENCODED_DB}?sslmode=disable"
fi

PROJECT_NAME=$(json_escape "${TRACT_PROJECT_NAME:-Tract}")
DATA_SOURCE_DNS=$(json_escape "${DATA_SOURCE_DNS}")

# The API key is generated, not left empty.
#
# Without one, server.secure stays false and every route answers anyone who can
# reach the port — a default that is convenient for a five-minute look and
# indefensible for anything else. Generating it here means the safe configuration is
# the one you get by not thinking about it, which is the only kind of default that
# survives contact with a deadline.
random_hex() {
    if command -v openssl >/dev/null 2>&1; then
        openssl rand -hex 32
    else
        # BusyBox od. 32 bytes rendered as hex, whitespace stripped.
        od -An -tx1 -N32 /dev/urandom | tr -d ' \n'
    fi
}

SECRET_KEY=$(random_hex)

# The generated file contains the database password; keep it private from creation.
umask 077
cat > "${CONFIG_FILE}" <<EOF
{
  "project_name": "${PROJECT_NAME}",
  "data_source": {
    "dns": "${DATA_SOURCE_DNS}"
  },
  "redis": {
    "dns": "redis:6379"
  },
  "server": {
    "port": "5001",
    "secure": true,
    "secret_key": "${SECRET_KEY}"
  }
}
EOF

# The umask above is the mechanism; this is the guarantee. The file holds the
# database password and the API key, and a umask that the platform does not honour
# would leave both readable.
chmod 600 "${CONFIG_FILE}" 2>/dev/null || true

echo "Created ${CONFIG_FILE} from the compose environment."
echo ""
echo "  API key (X-Tract-Key): ${SECRET_KEY}"
echo ""
echo "  Authentication is ON. Every request needs that header, and it is not"
echo "  printed again — it lives in ${CONFIG_FILE}."
echo ""
echo "Edit ${CONFIG_FILE} to customize your Tract configuration."
