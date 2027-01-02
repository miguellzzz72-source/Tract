import { site } from "@/site.config";

/**
 * The two files and the API sequence were run against this repository: the CLI from a local
 * build, the requests through the API's own router. The Docker commands follow
 * ../README.md and ../GUIA-ONBOARDING.md.
 */
export const build = `git clone ${site.repo}.git
cd Tract
go build -buildvcs=false -o tract ./cmd`;

export const files = `cat > statement.csv <<'EOF'
date,reference,description,amount
2026-04-14,PED-4471,Pix order 4471,1284.90
2026-04-14,PED-4473,Card order 4473,89.90
2026-04-14,FEE-4468,Chargeback fee 4468,-37.80
EOF

cat > ledger.csv <<'EOF'
date,reference,description,amount
2026-04-14,PED-4471,Order 4471 captured,1284.90
2026-04-13,PED-4473,Order 4473 captured,89.90
EOF`;

export const reconcile = `./tract reconcile statement.csv ledger.csv --lang en --currency BRL

# With your own files, for example an OFX statement and an XLSX export.
./tract reconcile statement.ofx ledger.xlsx --lang en`;

export const compose = `cat > docker-compose.erp.yaml <<'EOF'
services:
  server:
    environment:
      TRACT_RECONCILIATION_CANDIDATE_SOURCE: erp
  worker:
    environment:
      TRACT_RECONCILIATION_CANDIDATE_SOURCE: erp
EOF

docker compose -f docker-compose.dev.yaml -f docker-compose.erp.yaml up -d --build`;

export const key = `docker compose -f docker-compose.dev.yaml logs init | grep "API key"
export TRACT_KEY="paste-the-key-here"

curl -s localhost:5004/health
# {"status":"UP"}`;

export const stop = `docker compose -f docker-compose.dev.yaml down`;

export const importLedger = `curl -s -X POST localhost:5004/reconciliation/ledger/import \\
  -H "X-Tract-Key: $TRACT_KEY" \\
  -F file=@ledger.csv -F currency=BRL -F precision=100

# {"imported":2,"skipped":0,"currency":"BRL","precision":100}`;

export const createSource = `curl -s -X POST localhost:5004/reconciliation/sources \\
  -H "X-Tract-Key: $TRACT_KEY" -H "Content-Type: application/json" \\
  -d '{"name": "PSP statement", "kind": "file", "currency": "BRL", "precision": 100}'

# Copy source_id from the answer.
export SOURCE="src_..."

curl -s -X POST localhost:5004/reconciliation/sources/$SOURCE/upload \\
  -H "X-Tract-Key: $TRACT_KEY" -F file=@statement.csv`;

export const match = `curl -s -X POST localhost:5004/reconciliation/sources/$SOURCE/match \\
  -H "X-Tract-Key: $TRACT_KEY" -H "Content-Type: application/json" \\
  -d '{"tolerance": "0.50"}'

# Copy run_id: 2 matched, 1 unmatched.
export RUN="run_..."

curl -s localhost:5004/reconciliation/runs/$RUN/exceptions \\
  -H "X-Tract-Key: $TRACT_KEY"`;

export const finding = `[{
  "exception_id": "exc_...",
  "kind": "missing_in_ledger",
  "severity": "high",
  "amount": "-37.80",
  "explanation": "statement line \\"FEE-4468\\" of -37.80 on 2026-04-14
    has no ledger transaction inside the matching window",
  "status": "open"
}]`;

export const closeRun = `export FINDING="exc_..."

curl -s -X POST localhost:5004/reconciliation/exceptions/$FINDING/resolve \\
  -H "X-Tract-Key: $TRACT_KEY" -H "Content-Type: application/json" \\
  -d '{"status": "resolved", "reviewer": "ana@finance",
       "resolution": "Fee booked by hand on 15 April"}'

curl -s -X POST localhost:5004/reconciliation/runs/$RUN/close \\
  -H "X-Tract-Key: $TRACT_KEY" -H "Content-Type: application/json" \\
  -d '{"closed_by": "ana@finance",
       "note": "Chargeback fee 4468, booked on 15 April"}'`;
