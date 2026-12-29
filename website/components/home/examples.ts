/**
 * Checked against ../openapi/tract.yaml, the handlers and the CLI. The responses come from
 * running the same requests through the API's router, cut to the fields shown.
 */
export const examples = [
  {
    name: "Reconcile two files",
    title: "Offline, with no database",
    code: `# Exits with 1 when a high-severity
# finding is open, so a job can stop.
tract reconcile statement.ofx ledger.csv \\
  --json report.json \\
  --fail-on high`,
  },
  {
    name: "Connect a provider",
    title: "POST /reconciliation/connect/{provider}",
    code: `curl -X POST localhost:5004/reconciliation/connect/pagarme \\
  -H "X-Tract-Key: $TRACT_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"token": "sk_..."}'

# The token is tried before anything is stored.
# A refused token answers 422 and creates nothing.`,
  },
  {
    name: "Read the evidence",
    title: "GET /reconciliation/runs/{id}/pairs",
    code: `{
  "score": 97,
  "status": "matched",
  "amount_diff": "0.00",
  "signals": [
    { "name": "amount", "points": 60, "detail": "amount 89.90 matches exactly" },
    { "name": "reference", "points": 20, "detail": "reference \\"PED-4473\\" matches" },
    { "name": "date", "points": 14, "detail": "24h apart" },
    { "name": "description", "points": 3, "detail": "shares 4473, order" }
  ]
}`,
  },
  {
    name: "Close the period",
    title: "POST /reconciliation/runs/{id}/close",
    code: `curl -X POST localhost:5004/reconciliation/runs/$RUN/close \\
  -H "X-Tract-Key: $TRACT_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{"closed_by": "ana@finance"}'

# 409 RECON_CLOSE_BLOCKED     a high finding is still open
# 422 RECON_CLOSE_NEEDS_NOTE  the residual is not zero
# 201                         closed, and it stays closed`,
  },
];
