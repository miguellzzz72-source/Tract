#!/usr/bin/env bash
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
# End-to-end check of the reconciliation module against a running Tract.
#
# It talks to the HTTP API only, so it exercises the same surface a client uses:
# a statement uploaded, matched, a finding resolved with a name attached, a period
# closed, and a webhook accepted once and refused when the secret is wrong.
#
# No external network. The provider connector is not exercised here on purpose: a
# test that depends on api.abacatepay.com is a test that fails when their status
# page is red, and says nothing about this code. The connector's own shape is
# covered by unit tests with fixtures taken from their documentation.
#
# Usage: scripts/e2e-reconciliation.sh [base_url] [api_key]
#   base_url  defaults to http://127.0.0.1:5001
#   api_key   defaults to $TRACT_KEY
set -uo pipefail

BASE="${1:-http://127.0.0.1:5001}"
KEY="${2:-${TRACT_KEY:-}}"
WEBHOOK_SECRET="${TRACT_RECONCILIATION_WEBHOOK_SECRET:-}"

# The key the provider signs deliveries with. It is published and the same for every
# account, which is why the signature proves integrity and the secret proves origin.
ABACATEPAY_PUBLIC_KEY="t9dXRhHHo3yDEj5pVDYz0frf7q6bMKyMRmxxCPIPp3RCplBfXRxqlC6ZpiWmOqj4L63qEaeUOtrCI8P0VMUgo6iIga2ri9ogaHFs0WIIywSMg0q7RmBfybe1E5XJcfC4IW3alNqym0tXoAKkzvfEjZxV6bE0oG2zJrNNYmUCKZyV0KZ3JS8Votf9EAWWYdiDkMkpbMdPggfh1EqHlVkMiTady6jOR3hyzGEHrIz2Ret0xHKMbiqkr9HS1JhNHDX9"

PASS=0
FAIL=0
declare -a FAILURES=()

ok()   { PASS=$((PASS + 1)); printf '  ok   %s\n' "$1"; }
bad()  { FAIL=$((FAIL + 1)); FAILURES+=("$1"); printf '  FAIL %s\n' "$1"; }
note() { printf '\n== %s\n' "$1"; }

# sign BODY — the X-Webhook-Signature the provider would send: HMAC-SHA256 over the
# raw body, base64. Computed over the exact bytes, never over a re-serialised JSON.
sign() { printf '%s' "$1" | openssl dgst -sha256 -hmac "$ABACATEPAY_PUBLIC_KEY" -binary | base64; }

# request METHOD PATH [curl args...] — sets CODE and BODY.
request() {
    local method="$1" path="$2"; shift 2
    local out
    out=$(curl -sS -X "$method" "$BASE$path" \
        -H "X-Tract-Key: $KEY" \
        -w $'\n%{http_code}' "$@" 2>/dev/null) || { CODE=000; BODY=""; return; }
    CODE="${out##*$'\n'}"
    BODY="${out%$'\n'*}"
}

# expect_code NAME WANT — compares CODE.
expect_code() {
    if [ "$CODE" = "$2" ]; then ok "$1 (HTTP $CODE)"; else bad "$1: want $2, got $CODE — $BODY"; fi
}

# json FIELD — reads FIELD from BODY with python (no jq dependency).
json() {
    python3 -c "
import json,sys
try:
    d=json.loads(sys.stdin.read())
except Exception:
    sys.exit(0)
cur=d
for part in '''$1'''.split('.'):
    if isinstance(cur,list) and part.isdigit() and int(part)<len(cur): cur=cur[int(part)]
    elif isinstance(cur,dict) and part in cur: cur=cur[part]
    else: cur=''
print(cur if cur is not None else '')
" <<< "$BODY" 2>/dev/null
}

# expect_json NAME FIELD WANT
expect_json() {
    local got; got=$(json "$2")
    if [ "$got" = "$3" ]; then ok "$1 ($2=$got)"; else bad "$1: $2 want '$3', got '$got' — $BODY"; fi
}

if [ -z "$KEY" ]; then
    echo "no API key: pass it as the second argument or set TRACT_KEY" >&2
    exit 2
fi
if [ -z "$WEBHOOK_SECRET" ]; then
    echo "no webhook secret: set TRACT_RECONCILIATION_WEBHOOK_SECRET" >&2
    exit 2
fi

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

# Every run uses its own identifiers. A fixed set would make the second run of this
# script store nothing — the records would already be known — and a developer who
# runs it twice would see a failure that is not one.
STAMP="$(date +%s)$$"

note "health"
request GET /health
expect_code "health answers" 200

note "a statement source and its upload"
request POST /reconciliation/sources -H 'Content-Type: application/json' -d '{
  "name": "E2E statement", "kind": "file", "currency": "BRL", "precision": 100
}'
expect_code "create the source" 201
SOURCE=$(json source_id)
if [ -z "$SOURCE" ]; then
    echo "no source id; stopping" >&2
    exit 1
fi

# Three lines: two that should pair with the ledger and one that should not.
cat > "$WORK/statement.csv" <<CSV
external_id,reference,amount,date,description
e2e-$STAMP-1,DOC-$STAMP-1,100.00,2026-01-05,Pagamento PIX
e2e-$STAMP-2,DOC-$STAMP-2,250.00,2026-01-05,Transferência
e2e-$STAMP-3,DOC-$STAMP-3,42.42,2026-01-06,Taxa avulsa
CSV

request POST "/reconciliation/sources/$SOURCE/upload" -F "file=@$WORK/statement.csv"
expect_code "upload the statement" 201
expect_json "three lines stored" "record_count" "3"

note "matching against the ledger"
request POST "/reconciliation/sources/$SOURCE/match" -H 'Content-Type: application/json' -d '{"tolerance": "0.00"}'
expect_code "run a matching pass" 201
RUN=$(json run_id)
if [ -z "$RUN" ]; then
    echo "no run id; stopping" >&2
    exit 1
fi
expect_json "the run is completed" "status" "completed"

note "the findings a client reads"
request GET "/reconciliation/runs/$RUN/exceptions"
expect_code "list the findings" 200
EXC=$(json "0.exception_id")
if [ -z "$EXC" ]; then
    bad "the run produced no finding; with an empty ledger every line should be one"
else
    ok "the run produced findings (first: $EXC)"
fi

request GET "/reconciliation/runs/$RUN/exceptions/summary"
expect_code "summary by severity" 200

note "resolving a finding requires a reason and a name"
if [ -n "$EXC" ]; then
    request POST "/reconciliation/exceptions/$EXC/resolve" \
        -H 'Content-Type: application/json' -d '{"status":"resolved"}'
    expect_code "a resolution with no reason is refused" 400

    request POST "/reconciliation/exceptions/$EXC/resolve" \
        -H 'Content-Type: application/json' \
        -d '{"status":"resolved","resolution":"conferido no extrato do banco"}'
    expect_code "a resolution with no name is refused" 400

    request POST "/reconciliation/exceptions/$EXC/resolve" \
        -H 'Content-Type: application/json' \
        -d '{"status":"resolved","resolution":"conferido no extrato do banco","reviewer":"e2e@tract"}'
    expect_code "a signed resolution is accepted" 200
fi

note "closing a period"
request POST "/reconciliation/runs/$RUN/close" -H 'Content-Type: application/json' \
    -d '{"closed_by": "e2e@tract"}'
# Either it closes, or it refuses and names what is open. Both are correct; a 500
# is not, and neither is a 200 with open high findings.
if [ "$CODE" = "201" ] || [ "$CODE" = "200" ]; then
    ok "the period closed (residual was zero or a note was accepted)"
elif [ "$CODE" = "422" ] || [ "$CODE" = "409" ]; then
    ok "the period was refused with a reason (HTTP $CODE)"
else
    bad "close: unexpected HTTP $CODE — $BODY"
fi

note "the provider pull, against a stub that replays their documentation"
# The connector is pointed at scripts/abacatepay-stub.py through
# TRACT_RECONCILIATION_ABACATEPAY_BASE_URL. Without an account there is no other
# way to drive this path, and a provider connector that has never pulled is a
# module with an untested half.
#
# This runs BEFORE the ledger import on purpose: with an empty ledger every line is
# unmatched and its amount is visible in the findings. Import the ledger first and
# the two that pair stop being findings, which is correct behaviour and would make
# the assertions below look broken.
request POST /reconciliation/sources -H 'Content-Type: application/json' -d '{
  "name": "E2E pull", "kind": "abacatepay", "currency": "BRL", "precision": 100,
  "config": {"headers": {"Authorization": "Bearer tok_stub"}, "window_days": 1}
}'
expect_code "create the pull source" 201
PULL_SOURCE=$(json source_id)

request POST "/reconciliation/sources/$PULL_SOURCE/pull"
if [ "$CODE" = "200" ] || [ "$CODE" = "201" ]; then
    ok "the pull completed (HTTP $CODE)"
    # Two transactions, three movements: the payment and its fee are separate
    # records. A connector that collapsed them would report 2 here.
    expect_json "three movements stored" "record_count" "3"
else
    bad "the pull failed: HTTP $CODE — $BODY"
fi

request POST "/reconciliation/sources/$PULL_SOURCE/match" -H 'Content-Type: application/json' -d '{"tolerance": "0.00"}'
if [ "$CODE" = "201" ] || [ "$CODE" = "200" ]; then
    PULL_RUN=$(json run_id)
    # Guards the ordering above: if the ledger was already imported, this is not 3.
    expect_json "nothing paired yet (the ledger is still empty)" "unmatched" "3"
    request GET "/reconciliation/runs/$PULL_RUN/exceptions"
    # The cents and the direction: 10000 cents is 100.00, and the 199-cent fee is a
    # debit, so it must read -1.99. Getting either wrong is how a reconciliation
    # becomes quietly, expensively wrong.
    if printf '%s' "$BODY" | grep -q '"amount":"100.00"'; then
        ok "10000 cents read as 100.00"
    else
        bad "the credit is not 100.00 — $BODY"
    fi
    if printf '%s' "$BODY" | grep -q '"amount":"-1.99"'; then
        ok "199 cents with balanceEffect=debit read as -1.99"
    else
        bad "the fee is not -1.99 (sign or cents wrong) — $BODY"
    fi
else
    bad "the match after the pull failed: HTTP $CODE — $BODY"
fi

note "the ledger side, imported from an ERP"
# The other half of the reconciliation: a payment provider has the statement, and
# only the client has the ledger. Importing it is what turns "here is your
# statement" into "here is what does not add up".
cat > "$WORK/ledger.csv" <<CSV
external_id,amount,date,reference,description
led-$STAMP-1,100.00,2026-01-05,DOC-$STAMP-1,Pagamento PIX
led-$STAMP-2,250.00,2026-01-05,DOC-$STAMP-2,Transferência
CSV

request POST /reconciliation/ledger/import \
    -F "file=@$WORK/ledger.csv" -F "currency=BRL" -F "precision=100" -F "label=e2e"
expect_code "import the ledger entries" 201
expect_json "two entries stored" "imported" "2"

# The same file again: a monthly export usually covers the month and a bit of the
# one before, and re-importing must not double the ledger.
request POST /reconciliation/ledger/import \
    -F "file=@$WORK/ledger.csv" -F "currency=BRL" -F "precision=100" -F "label=e2e"
expect_code "re-importing the same file is accepted" 201
expect_json "and stores nothing new" "imported" "0"
expect_json "and says both were already known" "skipped" "2"

# Now the two lines that have a ledger entry should pair, and only the third should
# still be reported. This is the assertion that proves the two halves connect.
request POST "/reconciliation/sources/$SOURCE/match" \
    -H 'Content-Type: application/json' -d '{"tolerance": "0.00"}'
if [ "$CODE" = "201" ] || [ "$CODE" = "200" ]; then
    LEDGER_RUN=$(json run_id)
    MATCHED=$(json matched)
    if [ "${MATCHED:-0}" -ge 2 ] 2>/dev/null; then
        ok "the imported ledger produced $MATCHED pair(s)"
    else
        bad "matched = ${MATCHED:-0}, want at least 2 — the two halves did not connect"
    fi
    request GET "/reconciliation/runs/$LEDGER_RUN/exceptions"
    expect_code "the run still lists what is left" 200
else
    bad "the match against the imported ledger failed: HTTP $CODE — $BODY"
fi

note "the ERP pushing an entry as it is booked"
# The same table and the same matcher as the file import; only the transport
# differs. This is the path an ERP uses when it knows an invoice was booked the
# moment it was booked, instead of exporting a file at month-end.
request POST /reconciliation/ledger/entries -H 'Content-Type: application/json' -d "{
  \"currency\": \"BRL\", \"precision\": 100, \"label\": \"erp-push\",
  \"entries\": [{
    \"external_id\": \"push-$STAMP-3\",
    \"amount\": \"42.42\",
    \"occurred_at\": \"2026-01-06T12:00:00Z\",
    \"reference\": \"DOC-$STAMP-3\",
    \"description\": \"Taxa avulsa\"
  }]
}"
expect_code "the push is accepted" 201
expect_json "one entry stored" "imported" "1"

# A retry after a timeout must not book the entry twice.
request POST /reconciliation/ledger/entries -H 'Content-Type: application/json' -d "{
  \"currency\": \"BRL\", \"precision\": 100, \"label\": \"erp-push\",
  \"entries\": [{
    \"external_id\": \"push-$STAMP-3\", \"amount\": \"42.42\",
    \"occurred_at\": \"2026-01-06T12:00:00Z\", \"reference\": \"DOC-$STAMP-3\"
  }]
}"
expect_code "a retry is accepted" 201
expect_json "and books nothing new" "imported" "0"
expect_json "and reports it as already known" "skipped" "1"

# The third statement line now has a ledger entry, so nothing should be left.
request POST "/reconciliation/sources/$SOURCE/match" \
    -H 'Content-Type: application/json' -d '{"tolerance": "0.00"}'
if [ "$CODE" = "201" ] || [ "$CODE" = "200" ]; then
    ALL_MATCHED=$(json matched)
    if [ "${ALL_MATCHED:-0}" -ge 3 ] 2>/dev/null; then
        ok "the pushed entry completed the match ($ALL_MATCHED pairs)"
    else
        bad "matched = ${ALL_MATCHED:-0} after the push, want 3"
    fi
else
    bad "the match after the push failed: HTTP $CODE — $BODY"
fi

note "the webhook receiver"
request POST /reconciliation/sources -H 'Content-Type: application/json' -d '{
  "name": "E2E provider", "kind": "abacatepay", "currency": "BRL", "precision": 100,
  "config": {"headers": {"Authorization": "Bearer tok_e2e"}}
}'
expect_code "create a provider source" 201
PROVIDER=$(json source_id)

EVENT="{\"id\":\"log_e2e_$STAMP\",\"event\":\"checkout.completed\",\"apiVersion\":2,\"devMode\":false,\"data\":{\"amount\":10000}}"

SIG=$(sign "$EVENT")

request POST "/reconciliation/webhooks/abacatepay/$PROVIDER" \
    -H "X-Webhook-Secret: $WEBHOOK_SECRET" -H "X-Webhook-Signature: $SIG" \
    -H 'Content-Type: application/json' -d "$EVENT"
expect_code "a new delivery is accepted" 202
expect_json "and asks for a pull" "pull" "scheduled"

request POST "/reconciliation/webhooks/abacatepay/$PROVIDER" \
    -H "X-Webhook-Secret: $WEBHOOK_SECRET" -H "X-Webhook-Signature: $SIG" \
    -H 'Content-Type: application/json' -d "$EVENT"
expect_code "a retry is accepted too (the provider must not be told to repeat it)" 202
expect_json "and is recognised as a duplicate" "duplicate" "True"

request POST "/reconciliation/webhooks/abacatepay/$PROVIDER" \
    -H "X-Webhook-Secret: segredo-errado" -H "X-Webhook-Signature: $SIG" \
    -H 'Content-Type: application/json' -d "$EVENT"
expect_code "a wrong secret is refused" 401

request POST "/reconciliation/webhooks/abacatepay/$PROVIDER" \
    -H "X-Webhook-Secret: $WEBHOOK_SECRET" -H "X-Webhook-Signature: $SIG" \
    -H 'Content-Type: application/json' \
    -d '{"id":"log_e2e_tampered","event":"checkout.completed","apiVersion":2,"data":{"amount":99999}}'
expect_code "a valid signature over a different body is refused" 401

request POST "/reconciliation/webhooks/abacatepay/src_inexistente" \
    -H "X-Webhook-Secret: $WEBHOOK_SECRET" -H "X-Webhook-Signature: $SIG" \
    -H 'Content-Type: application/json' -d "$EVENT"
expect_code "an unknown source is refused" 404

NO_ID='{"event":"x"}'
request POST "/reconciliation/webhooks/abacatepay/$PROVIDER" \
    -H "X-Webhook-Secret: $WEBHOOK_SECRET" -H "X-Webhook-Signature: $(sign "$NO_ID")" \
    -H 'Content-Type: application/json' -d "$NO_ID"
expect_code "an envelope with no id is refused" 400

note "the credential is never returned"
request GET "/reconciliation/sources/$PROVIDER"
expect_code "read the provider source" 200
if printf '%s' "$BODY" | grep -q "tok_e2e"; then
    bad "the API returned the provider token"
else
    ok "the provider token is not in the response"
fi

note "the page a finance person uses"
# No key, because a browser navigation cannot set a header. The page carries no
# data: everything it shows comes from the authenticated endpoints below it.
PAGE_CODE=$(curl -sS -o /dev/null -w '%{http_code}' "$BASE/reconciliation/ui")
if [ "$PAGE_CODE" = "200" ]; then
    ok "the page is served without a key (HTTP $PAGE_CODE)"
else
    bad "the page answered $PAGE_CODE; a browser cannot send X-Tract-Key"
fi

# And the bypass is exactly one path: the API still refuses an anonymous caller.
NOAUTH_CODE=$(curl -sS -o /dev/null -w '%{http_code}' "$BASE/reconciliation/sources")
if [ "$NOAUTH_CODE" = "401" ]; then
    ok "the API still refuses an anonymous caller (HTTP 401)"
else
    bad "an unauthenticated API call answered $NOAUTH_CODE, want 401 — the bypass leaked"
fi

note "result"
printf '  %d passed, %d failed\n' "$PASS" "$FAIL"
if [ "$FAIL" -gt 0 ]; then
    printf '\nfailures:\n'
    printf '  - %s\n' "${FAILURES[@]}"
    exit 1
fi
exit 0
