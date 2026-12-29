import type { Point } from "@/components/diagram/Wire";

/**
 * The service as the code wires it. Checked against ../cmd/server.go, ../cmd/workers.go,
 * ../cmd/workflow.go, ../transaction_queue.go, ../internal/lock, ../reconciliation_candidates.go,
 * ../internal/workflowactivities and ../cmd/tract-mcp. These are the main paths, not every call.
 *
 * Three columns (0-28, 36-64, 72-100) and four rows (0-14, 26-40, 60-74, 86-100), in percent.
 * The line at 50 is shared: the API and the workers load the same three modules.
 */
export type PartId =
  | "systems" | "mcp" | "providers"
  | "api" | "redis" | "workers"
  | "workflows" | "ledger" | "reconciliation"
  | "postgres";

export type Part = {
  id: PartId;
  name: string;
  note: string;
  tone: "caller" | "entry" | "engine" | "core" | "store";
  col: 1 | 2 | 3;
  row: 1 | 2 | 3 | 4;
  wide?: boolean;
};

export const parts: Part[] = [
  { id: "systems", name: "Your systems", note: "Files and HTTP calls", tone: "caller", col: 1, row: 1 },
  { id: "mcp", name: "MCP server", note: "Read only", tone: "caller", col: 2, row: 1 },
  { id: "providers", name: "Payment providers", note: "Statement APIs", tone: "caller", col: 3, row: 1 },
  { id: "api", name: "HTTP API", note: "Port 5004", tone: "entry", col: 1, row: 2 },
  { id: "redis", name: "Redis", note: "Queues and locks", tone: "store", col: 2, row: 2 },
  { id: "workers", name: "Workers", note: "Queues, schedules, runs", tone: "entry", col: 3, row: 2 },
  { id: "workflows", name: "Workflows", note: "Journal, retry, compensate", tone: "engine", col: 1, row: 3 },
  { id: "ledger", name: "Ledger engine", note: "Locks, invariants, postings", tone: "core", col: 2, row: 3 },
  { id: "reconciliation", name: "Reconciliation", note: "Ingest, match, close", tone: "engine", col: 3, row: 3 },
  { id: "postgres", name: "PostgreSQL", note: "Every financial fact", tone: "store", col: 1, row: 4, wide: true },
];

const path = {
  systemsApi: [[14, 14], [14, 26]],
  mcpApi: [[42, 14], [42, 20], [22, 20], [22, 26]],
  workersProviders: [[82, 26], [82, 14]],
  providersWorkers: [[90, 14], [90, 26]],
  apiRedis: [[28, 33], [36, 33]],
  redisWorkers: [[64, 33], [72, 33]],
  apiWorkflows: [[14, 40], [14, 60]],
  apiLedger: [[14, 40], [14, 50], [46, 50], [46, 60]],
  workersLedger: [[86, 40], [86, 50], [46, 50], [46, 60]],
  workersWorkflows: [[86, 40], [86, 50], [14, 50], [14, 60]],
  workersReconciliation: [[86, 40], [86, 60]],
  ledgerRedis: [[54, 60], [54, 40]],
  workflowsLedger: [[28, 67], [36, 67]],
  ledgerReconciliation: [[64, 67], [72, 67]],
  workflowsPostgres: [[14, 74], [14, 86]],
  ledgerPostgres: [[46, 74], [46, 86]],
  postgresLedger: [[54, 86], [54, 74]],
  reconciliationPostgres: [[86, 74], [86, 86]],
} satisfies Record<string, Point[]>;

/** Drawn once under everything. The shared line is a rail, so it has no arrowhead. */
export const wires: { points: readonly Point[]; arrow: boolean }[] = [
  ...[
    path.systemsApi, path.mcpApi, path.workersProviders, path.providersWorkers, path.apiRedis, path.redisWorkers,
    path.apiWorkflows, path.workersReconciliation, path.ledgerRedis, path.workflowsLedger, path.ledgerReconciliation,
    path.workflowsPostgres, path.ledgerPostgres, path.postgresLedger, path.reconciliationPostgres,
  ].map((points) => ({ points, arrow: true })),
  { points: [[14, 50], [86, 50]], arrow: false },
  { points: [[46, 50], [46, 60]], arrow: true },
];

export type Hop = { from: PartId; to: PartId; points: readonly Point[]; title: string; text: string };
export type Journey = { name: string; hops: Hop[] };

export const journeys: Journey[] = [
  {
    name: "Post a transaction",
    hops: [
      { from: "systems", to: "api", points: path.systemsApi, title: "Your system calls the API", text: "With a scoped key, an amount and a unique reference." },
      { from: "api", to: "redis", points: path.apiRedis, title: "It is saved, then queued", text: "The row exists before the queue does. With skip_queue it is applied in the same request." },
      { from: "redis", to: "workers", points: path.redisWorkers, title: "A worker takes it", text: "Queues are split by source balance." },
      { from: "workers", to: "ledger", points: path.workersLedger, title: "The ledger engine takes over", text: "Double entry and precision are checked here, for every caller." },
      { from: "ledger", to: "redis", points: path.ledgerRedis, title: "The balances are locked", text: "Always in the same key order, so two postings cannot deadlock." },
      { from: "ledger", to: "postgres", points: path.ledgerPostgres, title: "The posting is written once", text: "A retry with the same reference is refused as a duplicate." },
    ],
  },
  {
    name: "Pull a statement",
    hops: [
      { from: "redis", to: "workers", points: path.redisWorkers, title: "A scheduled task comes due", text: "At 06:00, or on the schedule you set." },
      { from: "workers", to: "providers", points: path.workersProviders, title: "The worker asks the provider", text: "With your credential, one page after another." },
      { from: "providers", to: "workers", points: path.providersWorkers, title: "The lines come back", text: "A source that fails is named and does not stop the others." },
      { from: "workers", to: "reconciliation", points: path.workersReconciliation, title: "They become records", text: "One shape for every provider, and the same line twice counts once." },
      { from: "ledger", to: "reconciliation", points: path.ledgerReconciliation, title: "Your entries are read", text: "Reading is all that happens to the ledger. A match never posts." },
      { from: "reconciliation", to: "postgres", points: path.reconciliationPostgres, title: "Pairs and findings are stored", text: "If one needs a person, a webhook or Slack message says so." },
    ],
  },
  {
    name: "Run a workflow",
    hops: [
      { from: "systems", to: "api", points: path.systemsApi, title: "You start a published workflow", text: "The run is recorded and the API answers 202 without waiting." },
      { from: "workers", to: "workflows", points: path.workersWorkflows, title: "A workflow worker claims it", text: "It holds a lease. If it dies, another worker resumes the run." },
      { from: "workflows", to: "ledger", points: path.workflowsLedger, title: "A step posts through the ledger", text: "ledger.transfer, with ledger.refund to compensate it." },
      { from: "ledger", to: "postgres", points: path.ledgerPostgres, title: "The posting is written", text: "Under the same rules as a call to the API." },
      { from: "workflows", to: "postgres", points: path.workflowsPostgres, title: "Every attempt is journaled", text: "In the same database as the ledger, so there is no second store." },
    ],
  },
  {
    name: "Ask through MCP",
    hops: [
      { from: "mcp", to: "api", points: path.mcpApi, title: "A model asks a question", text: "Every tool is a GET, sent with a scoped API key." },
      { from: "api", to: "ledger", points: path.apiLedger, title: "The API reads the ledger", text: "On the same routes, with the same checks as any caller." },
      { from: "postgres", to: "ledger", points: path.postgresLedger, title: "The facts come back", text: "It can explain a balance or a match. It has no tool that writes." },
    ],
  },
];
