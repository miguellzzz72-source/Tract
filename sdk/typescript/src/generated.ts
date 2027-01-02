// Written by sdk/gen from openapi/tract.yaml. Do not edit: run "go run ./sdk/gen".

import { type Caller, type Options, type Upload, pages, seg } from './core.js'

/** An amount in minor units, as cents are. It is a bigint when it does not fit in a number. */
export type Minor = number | bigint
/** An object whose fields depend on you or on the provider. */
export type Fields = Record<string, unknown>

export interface WebhookInput {
  /** A public https address. */
  url?: string
  description?: string
  events?: ('reconciliation.completed' | 'reconciliation.closed' | 'source.failed' | 'transaction.applied' | 'transaction.inflight' | 'transaction.void' | 'transaction.rejected' | 'transaction_batch.completed' | 'transaction_batch.failed')[]
  active?: boolean
}

export interface Webhook {
  webhook_id: string
  /** A public https address. */
  url?: string
  description?: string
  events?: ('reconciliation.completed' | 'reconciliation.closed' | 'source.failed' | 'transaction.applied' | 'transaction.inflight' | 'transaction.void' | 'transaction.rejected' | 'transaction_batch.completed' | 'transaction_batch.failed')[]
  active?: boolean
  /** When it was turned off for failing for days. */
  gave_up_at?: string | null
  failing_since?: string | null
  created_at: string
  updated_at?: string
}

export interface WebhookWithSecret {
  webhook_id: string
  /** A public https address. */
  url?: string
  description?: string
  events?: ('reconciliation.completed' | 'reconciliation.closed' | 'source.failed' | 'transaction.applied' | 'transaction.inflight' | 'transaction.void' | 'transaction.rejected' | 'transaction_batch.completed' | 'transaction_batch.failed')[]
  active?: boolean
  /** When it was turned off for failing for days. */
  gave_up_at?: string | null
  failing_since?: string | null
  created_at: string
  updated_at?: string
  secret?: string
}

export interface WebhookDelivery {
  delivery_id: string
  webhook_id?: string
  event_id?: string
  event?: string
  status: 'pending' | 'delivered' | 'failed'
  attempts?: number
  /** The HTTP status of the last answer. Zero when there was none. */
  response?: number
  problem?: '' | 'status' | 'redirect' | 'timeout' | 'dns' | 'certificate' | 'connection' | 'address' | 'secret' | 'off'
  next_at?: string | null
  last_at?: string | null
  created_at: string
  /** What was sent. Only when one delivery is asked for. */
  payload?: Fields
}

export interface BillingProfileFields {
  company: string
  /** Two letters. */
  country: string
  /** CPF or CNPJ in Brazil. Punctuation is dropped. */
  tax_id: string
  /** The country code may be left out in Brazil. */
  phone: string
  segment?: '' | 'shop' | 'marketplace' | 'payments' | 'services' | 'accounting' | 'other'
  /** How many customers the company estimates it has. */
  customers?: '' | '1-100' | '101-1000' | '1001-10000' | '10001+'
}

export interface BillingProfile {
  profile?: BillingProfileFields
  complete?: boolean
}

export interface BookImport {
  imported?: number
  /** Already there. */
  skipped?: number
  rejected?: RejectedLine[]
}

export interface Ledger {
  ledger_id: string
  name: string
  created_at: string
  meta_data?: Fields | null
}

export interface CreateLedger {
  name: string
  meta_data?: Fields
}

export interface UpdateLedger {
  name?: string
}

export interface Balance {
  balance_id: string
  ledger_id?: string
  identity_id?: string
  indicator?: string | null
  currency: string
  /** Minor units; arbitrary precision. */
  balance: Minor
  credit_balance?: Minor
  debit_balance?: Minor
  inflight_balance?: Minor
  inflight_credit_balance?: Minor
  inflight_debit_balance?: Minor
  queued_debit_balance?: Minor
  queued_credit_balance?: Minor
  version?: number
  created_at: string
  inflight_expires_at?: string
  track_fund_lineage?: boolean
  allocation_strategy?: string | null
  meta_data?: Fields | null
}

export interface CreateBalance {
  ledger_id: string
  identity_id?: string
  currency: string
  /** Minor-unit scale, e.g. 100 for cents. */
  precision: number
  /** Symbolic name resolved by the ledger; only allowed on the general ledger. */
  indicator?: string
  track_fund_lineage?: boolean
  allocation_strategy?: string
  meta_data?: Fields
}

export interface UpdateBalanceIdentity {
  identity_id: string
}

export interface Distribution {
  /** Balance id or @indicator. */
  identifier?: string
  /** Percentage, fixed amount, or "left". */
  distribution?: string
  /** Fixed amount in minor units. */
  precise_distribution?: string
  transaction_id?: string
}

export interface Transaction {
  transaction_id: string
  parent_transaction?: string
  /** Major units. Prefer precise_amount. */
  amount: number
  /** Exact decimal string. */
  amount_string?: string
  /** Minor units; arbitrary precision. */
  precise_amount?: Minor
  precision: number
  status: 'QUEUED' | 'APPLIED' | 'VOID' | 'REJECTED' | 'INFLIGHT' | 'COMMIT' | 'SCHEDULED'
  source?: string
  destination?: string
  sources?: Distribution[]
  destinations?: Distribution[]
  /** Unique; a replay returns 409 TXN_DUPLICATE_REFERENCE. */
  reference?: string
  currency: string
  description?: string
  hash?: string
  allow_overdraft?: boolean
  inflight?: boolean
  skip_queue?: boolean
  atomic?: boolean
  created_at: string
  effective_date?: string | null
  scheduled_for?: string
  inflight_expiry_date?: string
  inflight_commit_date?: string
  meta_data?: Fields | null
}

export interface RecordTransaction {
  /** Major units. Send this or precise_amount, not both. */
  amount?: number
  /** Minor units, as cents are. The one to use for money. */
  precise_amount?: Minor
  precision: number
  currency: string
  /** Must be unique across the deployment. */
  reference: string
  /** Balance id or @indicator. */
  source?: string
  /** Balance id or @indicator. */
  destination?: string
  sources?: Distribution[]
  destinations?: Distribution[]
  allow_overdraft?: boolean
  overdraft_limit?: number
  inflight?: boolean
  /** Apply synchronously instead of returning QUEUED. */
  skip_queue?: boolean
  atomic?: boolean
  dry_run?: boolean
  description: string
  scheduled_for?: string
  inflight_expiry_date?: string
  inflight_commit_date?: string
  effective_date?: string
  meta_data?: Fields
}

export interface BulkTransactionRequest {
  transactions: RecordTransaction[]
  inflight?: boolean
  atomic?: boolean
  run_async?: boolean
  skip_queue?: boolean
  dry_run?: boolean
}

export interface BulkTransactionResult {
  batch_id: string
  status: string
  transaction_count?: number
  error?: string
}

export interface InflightUpdate {
  status: 'commit' | 'void'
  amount?: number
  precise_amount?: number
  skip_queue?: boolean
  reference?: string
  dry_run?: boolean
}

export interface BulkInflightCommitItem {
  transaction_id?: string
  amount?: number
  precise_amount?: number
}

export interface BulkInflightCommitRequest {
  transactions?: BulkInflightCommitItem[]
  skip_queue?: boolean
  dry_run?: boolean
}

export interface BulkInflightVoidRequest {
  transaction_ids?: string[]
  skip_queue?: boolean
  dry_run?: boolean
}

export interface WorkflowNode {
  id: string
  type: 'trigger' | 'action' | 'condition' | 'parallel' | 'delay'
  name?: string
  /** Registered activity name for action nodes. */
  activity?: string
  /** Activity that undoes this node; absent means irreversible. */
  compensate?: string
  /** Comparison such as key == value. */
  condition?: string
  /** Nanoseconds, for delay nodes. */
  duration?: number
  retry?: Fields
  config?: Fields
  position?: Fields
}

export interface WorkflowEdge {
  from: string
  to: string
  condition?: string
  label?: string
}

export interface WorkflowDefinition {
  workflow_id: string
  name: string
  version?: number
  status: 'draft' | 'active' | 'archived'
  nodes?: WorkflowNode[]
  edges?: WorkflowEdge[]
  created_at: string
}

export interface CreateWorkflow {
  name: string
  nodes: WorkflowNode[]
  edges: WorkflowEdge[]
}

export interface UpdateWorkflow {
  name?: string
  nodes?: WorkflowNode[]
  edges?: WorkflowEdge[]
}

export interface StartWorkflowRun {
  input?: Fields
  /** async is the default. */
  execute?: 'inline' | 'async'
}

export interface WorkflowRun {
  run_id: string
  workflow_id?: string
  version?: number
  status: 'pending' | 'running' | 'completed' | 'failed' | 'compensating' | 'compensated' | 'cancelled'
  current_node?: string
  error?: string
  input?: Fields
  context?: Fields
  created_at: string
  finished_at?: string | null
}

export interface WorkflowStep {
  node_id: string
  attempt?: number
  status: 'running' | 'succeeded' | 'failed' | 'compensated'
  output?: Fields
  error?: string
  idempotency_key?: string
  started_at?: string
  finished_at?: string | null
}

export interface Identity {
  identity_id: string
  identity_type?: string
  first_name?: string
  last_name?: string
  other_names?: string
  gender?: string
  dob?: string
  email_address?: string
  phone_number?: string
  nationality?: string
  organization_name?: string
  category?: string
  street?: string
  country?: string
  state?: string
  post_code?: string
  city?: string
  created_at: string
  meta_data?: Fields | null
}

export interface CreateIdentity {
  identity_type?: string
  first_name?: string
  last_name?: string
  other_names?: string
  gender?: string
  dob?: string
  email_address?: string
  phone_number?: string
  nationality?: string
  organization_name?: string
  category?: string
  street?: string
  country?: string
  state?: string
  post_code?: string
  city?: string
  meta_data?: Fields
}

export interface TokenizeRequest {
  fields: string[]
}

export interface DetokenizeRequest {
  fields: string[]
}

export interface Account {
  account_id: string
  bank_name?: string
  number?: string
  currency: string
  identity_id?: string
  ledger_id?: string
  balance_id?: string
  created_at: string
  meta_data?: Fields | null
}

export interface CreateAccount {
  bank_name: string
  number: string
  currency: string
  identity_id?: string
  ledger_id?: string
  balance_id?: string
  meta_data?: Fields
}

export interface BalanceMonitor {
  monitor_id: string
  balance_id?: string
  description?: string
  created_at: string
  condition?: MonitorCondition
  trigger?: string
  condition_state?: boolean | null
}

export interface MonitorCondition {
  precision?: number
  field?: string
  operator?: '>' | '<' | '>=' | '<=' | '=' | '!=' | '=='
  value?: number
  precise_value?: number
}

export interface CreateBalanceMonitor {
  balance_id: string
  condition: MonitorCondition
  call_back_url?: string
  description?: string
  trigger?: string
}

export interface APIKey {
  api_key_id: string
  name: string
  owner?: string
  scopes?: string[]
  expires_at?: string
  created_at: string
  last_used_at?: string | null
}

export interface CreateAPIKeyRequest {
  /** Cannot start with `console:`, which marks people signed in to the console. */
  name: string
  scopes: string[]
  owner: string
  expires_at: string
}

export interface Hook {
  id?: string
  name: string
  /** Must be a public http(s) host; private addresses are refused. */
  url: string
  type: 'PRE_TRANSACTION' | 'POST_TRANSACTION'
  active?: boolean
  /** Seconds. */
  timeout?: number
  retry_count?: number
  created_at?: string
  last_run?: string
  last_success?: boolean
}

export interface SourceConfig {
  url?: string
  method?: string
  /** Secret values are redacted on read. */
  headers?: Fields
  records_path?: string
  field_map?: Fields
  /** How amounts are written. Use minor for an integer in cents, where 1050 is 10.50. */
  amount_format?: 'plain' | 'br' | 'us' | 'minor'
  /** Values of the direction field that mean money out, for an API that sends every amount positive. */
  outgoing?: string[]
  pages?: SourcePages
  period?: SourcePeriod
  timeout_sec?: number
  /** How many days back each pull asks for. */
  window_days?: number
  /** Required for kind http; every hop is checked. */
  allowed_hosts?: string[]
  /** The balance of your ledger that is this account at the bank, by its id or a name like @banco. The statement is then compared with what entered and left it, and no sales need to be imported. */
  balance_id?: string
}

export interface SourcePages {
  by: 'page' | 'offset' | 'cursor' | 'last_id' | 'link'
  /** The query parameter that changes. Not used by link. */
  param?: string
  /** The number of the first page. 1 when it is not said. */
  start?: number
  size_param?: string
  size?: number
  /** Path of the next cursor or link in the answer, or of the identifier in the last record. A link without it is read from the Link header. */
  next?: string
}

export interface SourcePeriod {
  from: string
  to?: string
  format?: 'date' | 'br' | 'datetime' | 'unix' | 'unix_ms'
}

export interface SourcePreviewRequest {
  /** Uses the credential already stored for the headers sent masked. */
  source_id?: string
  config: SourceConfig
  currency?: string
  precision?: number
  /** Suggest what the configuration does not say. */
  detect?: boolean
}

export interface SourcePreview {
  config?: SourceConfig
  lists?: PreviewList[]
  fields?: PreviewField[]
  /** Records in the first page. */
  count?: number
  records?: StatementLine[]
  rejected_count?: number
  rejected?: RejectedLine[]
  /** No amount has a decimal. Only a person can say whether they are cents. */
  ask_cents?: boolean
  /** Records nothing tells apart. Only one of each would be stored. */
  repeated_ids?: number
  /** Records in the second page. */
  second_page?: number | null
  second_page_problem?: 'same' | 'missing' | 'refused'
  may_have_more?: boolean
  /** How many records the API says it has, when there are more than came. */
  total?: number
}

export interface PreviewList {
  path?: string
  count?: number
}

export interface PreviewField {
  path?: string
  sample?: string
  values?: string[]
  repeats?: boolean
}

export interface Source {
  source_id: string
  name: string
  kind: 'file' | 'http' | 'push' | 'abacatepay' | 'stripe' | 'mercadopago' | 'pagarme' | 'asaas'
  config?: SourceConfig
  currency: string
  precision: number
  active?: boolean
  created_at: string
  updated_at?: string
}

export interface SourceRequest {
  name: string
  kind: 'file' | 'http' | 'push' | 'abacatepay' | 'stripe' | 'mercadopago' | 'pagarme' | 'asaas'
  config?: SourceConfig
  currency: string
  precision: number
  active?: boolean
}

export interface ConnectProviderRequest {
  /** Provider credential (API key, secret key or access token). It is probed before anything is stored. */
  token: string
  name?: string
  /** Used by multi-currency connectors (Stripe, Mercado Pago); defaults to the provider's own currency. */
  currency?: string
  /** The balance of your ledger to compare with, by its id or a name like @banco. */
  balance_id?: string
}

export interface ConnectProviderResponse {
  source: Source
  /** Summary of the first pull and match run; null when no ingest was started. */
  first_pull?: Fields | null
}

export interface Ingest {
  ingest_id: string
  source_id?: string
  status: 'pending' | 'running' | 'completed' | 'failed'
  window_start?: string | null
  window_end?: string | null
  record_count?: number
  skipped_count?: number
  error?: string
  created_at: string
  finished_at?: string | null
  /** How many rows could not be read. */
  rejected_count?: number
  /** The first rows that could not be read. */
  rejected?: RejectedLine[]
}

export interface RejectedLine {
  /** Row of the file, counted from 1. Absent when what arrived has no rows; the reason then names the movement. */
  row?: number
  reason?: string
}

export interface StatementLine {
  record_id: string
  ingest_id?: string
  source_id?: string
  external_id?: string
  reference?: string
  /** Decimal string at the source's precision. */
  amount: string
  /** Signed minor units as a string. */
  amount_minor?: string
  precision: number
  currency: string
  description?: string
  occurred_at?: string
}

export interface Run {
  run_id: string
  source_id?: string
  ingest_id?: string
  status: string
  config?: Fields
  matched?: number
  review?: number
  ambiguous?: number
  unmatched?: number
  record_count?: number
  candidate_count?: number
  error?: string
  created_at: string
  finished_at?: string | null
}

export interface RunRequest {
  ingest_id?: string
  /** Decimal string, in major units. */
  tolerance?: string
  window_sec?: number
  min_score?: number
  auto_score?: number
  allow_groups?: boolean
  max_group_size?: number
  /** Keep for review what only the amount and the day tie together. Without it, a line and an entry with the same amount match on their own when both sides have the same number of them in those days. */
  require_reference?: boolean
}

export interface Signal {
  name: 'reference' | 'amount' | 'date' | 'description' | 'group' | 'only' | 'ambiguity'
  points?: number
  detail?: string
}

export interface Pair {
  pair_id: string
  run_id?: string
  source_id?: string
  record_id?: string
  external_id?: string
  internal_ids?: string[]
  ledger_entries?: LedgerEntry[]
  score?: number
  status: 'matched' | 'review' | 'ambiguous' | 'confirmed' | 'rejected'
  signals?: Signal[]
  amount_diff?: string
  time_diff_sec?: number
  grouped?: boolean
  reviewed_by?: string
  /** API key that authenticated the decision; empty for the master key. */
  reviewed_by_key?: string
  reviewed_at?: string | null
  created_at: string
}

export interface Payment {
  currency: string
  /** What the customer paid. */
  gross?: string
  /** What the provider kept. */
  fee?: string
  refunded?: string
  /** Taken back by a chargeback and not returned. */
  disputed?: string
  /** Lines of another kind, like an anticipation. */
  other?: string
  net?: string
  source_id?: string
  provider?: string
  /** The provider's identifier. */
  payment_id?: string
  reference?: string
  description?: string
  method?: string
  status: 'paid' | 'partially_refunded' | 'refunded' | 'disputed' | 'charges_only' | 'pending' | 'overdue' | 'receivable' | 'failed'
  /** What did not arrive yet, like instalments to come. Not in net. */
  open?: string
  due_at?: string | null
  /** When the provider said what is open. */
  as_of?: string | null
  occurred_at?: string
  updated_at?: string
  /** What the latest run says, fees aside. */
  book?: 'recorded' | 'review' | 'missing' | 'unchecked'
  movements?: PaymentMovement[]
}

export interface PaymentMovement {
  record_id: string
  movement?: 'payment' | 'fee' | 'refund' | 'dispute' | 'payout' | 'other'
  description?: string
  /** Signed. */
  amount: string
  occurred_at?: string
  book?: 'recorded' | 'review' | 'missing' | 'unchecked'
  internal_ids?: string[]
  ledger_entries?: LedgerEntry[]
}

export interface PaymentTotal {
  currency: string
  /** What the customer paid. */
  gross?: string
  /** What the provider kept. */
  fee?: string
  refunded?: string
  /** Taken back by a chargeback and not returned. */
  disputed?: string
  /** Lines of another kind, like an anticipation. */
  other?: string
  net?: string
  /** How many moved money. */
  count?: number
  /** Waiting for the customer. Not in net, like the two below. */
  pending?: string
  overdue?: string
  /** Paid by the customer, and still with the provider. */
  receivable?: string
}

export interface OpenPayment {
  payment_id: string
  status: 'pending' | 'overdue' | 'receivable' | 'failed'
  amount: string
  reference?: string
  description?: string
  method?: string
  created_at: string
  due_at?: string
}

export interface LedgerEntry {
  internal_id: string
  /** The client's own identifier, or one derived from the row when the file had none. */
  external_id?: string
  reference?: string
  description?: string
  occurred_at?: string
}

export interface ReviewRequest {
  decision: 'confirmed' | 'rejected'
  /** The declaration; a named key stands in when empty. */
  reviewer?: string
}

export interface Finding {
  exception_id: string
  run_id?: string
  source_id?: string
  kind: 'missing_in_ledger' | 'orphan_in_ledger' | 'ambiguous_match' | 'amount_mismatch' | 'date_mismatch'
  severity?: 'high' | 'medium' | 'low'
  record_id?: string
  external_id?: string
  internal_ids?: string[]
  ledger_entries?: LedgerEntry[]
  amount: string
  amount_minor?: string
  currency: string
  precision: number
  occurred_at?: string
  explanation?: string
  suggestion?: string
  status: 'open' | 'resolved' | 'ignored'
  resolution?: string
  resolved_by?: string
  resolved_by_key?: string
  resolved_at?: string | null
  created_at: string
}

export interface CaseRow {
  id?: string
  external_id?: string
  reference?: string
  description?: string
  occurred_at?: string
  amount: string
  currency: string
}

export interface Case {
  /** Unique inside the run. */
  case_id: string
  run_id?: string
  kind: 'amount_differs' | 'repeated_in_statement' | 'repeated_in_ledger' | 'not_in_statement' | 'not_in_ledger' | 'ambiguous' | 'dates_apart'
  status: 'open' | 'decided'
  severity?: 'high' | 'medium' | 'low'
  /** In Brazilian Portuguese. */
  title?: string
  /** In Brazilian Portuguese. */
  explanation?: string
  /** In Brazilian Portuguese. */
  suggestion?: string
  statement?: CaseRow[]
  statement_count?: number
  ledger?: CaseRow[]
  ledger_count?: number
  exception_ids?: string[]
  /** Money the statement moved and the ledger does not explain. */
  unrecorded?: string
  /** Money the ledger claims and the statement does not show. */
  unconfirmed?: string
  currency: string
  money_in?: boolean
  /** Why the difference is there, the surest first. Worked out from the rows alone, so the same files always have the same causes. Empty when nothing fits. */
  causes?: CaseCause[]
  /** The latest decision on the findings of the case. */
  decision?: Fields
  created_at: string
}

export interface CaseCause {
  kind: 'fee' | 'refund' | 'returned' | 'paid_together' | 'fee_withheld' | 'typing_error' | 'opposite_direction' | 'installment' | 'still_to_come'
  /** Proved when the statement itself says it or when it would fit by chance less than once in 500 times. */
  certainty?: 'proved' | 'likely'
  /** In Brazilian Portuguese. */
  title?: string
  /** In Brazilian Portuguese. */
  explanation?: string
  /** In Brazilian Portuguese. */
  suggestion?: string
  /** The rows that prove it and are not in the case. */
  statement?: CaseRow[]
  statement_count?: number
  /** The rows that prove it and are not in the case. */
  ledger?: CaseRow[]
  ledger_count?: number
  /** Findings of other cases that this cause explains too. */
  exception_ids?: string[]
}

export interface CaseSummary {
  run_id: string
  open?: number
  decided?: number
  /** Open cases that have a cause. */
  explained?: number
  /** The money of the open cases, by direction and side. */
  totals?: Fields[]
  /** The open differences cancel out, so the balances agree and the money does not. */
  offsetting?: boolean
}

export interface ResolveFindingRequest {
  status: 'resolved' | 'ignored'
  resolution: string
  /** The declaration; a named key stands in when empty. */
  reviewer?: string
}

export interface ResolveFindingsRequest {
  status: 'resolved' | 'ignored'
  resolution: string
  /** The declaration; a named key stands in when empty. */
  reviewer?: string
  exception_ids: string[]
}

export interface ResolveFindingsResult {
  run_id: string
  status: 'resolved' | 'ignored'
  /** Distinct findings in the request. */
  requested?: number
  changed?: number
  /** Not open, or not findings of this run. They were not changed. */
  skipped?: number
  resolved_by?: string
  resolved_by_key?: string
  resolved_at?: string
}

export interface FindingSummary {
  open?: number
  by_severity?: Fields
}

export interface AdjustmentRule {
  rule_id: string
  name: string
  source_id?: string
  kind: string
  ledger_account?: string
  offset_account?: string
  memo?: string
  max_amount?: string
  approvers?: string[]
  active?: boolean
  created_at: string
  updated_at?: string
}

export interface AdjustmentRuleRequest {
  name: string
  source_id?: string
  kind: string
  ledger_account: string
  offset_account: string
  memo?: string
  max_amount: string
  approvers: string[]
  active?: boolean
}

export interface PrepareAdjustmentRequest {
  rule_id?: string
}

export interface ApproveAdjustmentRequest {
  /** Ignored for a person signed in to the console, who is looked up by email. */
  approver: string
}

export interface RejectAdjustmentRequest {
  reviewer: string
  reason: string
}

export interface AdjustmentLine {
  account?: string
  amount: string
  amount_minor?: string
}

export interface AdjustmentDraft {
  adjustment_id: string
  exception_id?: string
  run_id?: string
  source_id?: string
  rule_id?: string
  kind: string
  currency: string
  precision: number
  ledger_account?: string
  amount: string
  amount_minor?: string
  lines?: AdjustmentLine[]
  memo?: string
  posting_date?: string
  status: string
  prepared_at?: string
  approved_by?: string
  approved_at?: string | null
  rejection?: string
  rejected_by?: string
  rejected_at?: string | null
}

export interface Close {
  close_id: string
  run_id?: string
  source_id?: string
  currency: string
  precision: number
  period_start?: string
  period_end?: string
  statement_total?: string
  ledger_total?: string
  difference?: string
  adjustment_total?: string
  residual?: string
  balanced?: boolean
  matched?: number
  /** Pairs the matcher accepted without a human in the loop. */
  auto_matched?: number
  review?: number
  ambiguous?: number
  unmatched?: number
  exceptions_total?: number
  exceptions_open?: number
  exceptions_high?: number
  exceptions_medium?: number
  exceptions_low?: number
  adjustments_draft?: number
  adjustments_approved?: number
  adjustments_rejected?: number
  open_exception_ids?: string[]
  approved_adjustment_ids?: string[]
  note?: string
  closed_by?: string
  closed_by_key?: string
  closed_at?: string
  status: string
}

export interface CloseRequest {
  /** The declaration; a named key stands in when empty. */
  closed_by: string
  /** Required when the residual is not zero. */
  note?: string
}

export interface QueryFilter {
  field: string
  operator: 'eq' | 'ne' | 'gt' | 'gte' | 'lt' | 'lte' | 'in' | 'between' | 'like' | 'ilike' | 'isnull' | 'isnotnull'
  /** Scalar or list, depending on the operator. */
  value?: Fields
  values?: string[]
}

export interface FilterRequest {
  filters?: QueryFilter[]
  logical_operator?: 'and' | 'or'
  limit?: number
  offset?: number
  sort_by?: string
  sort_order?: 'asc' | 'desc'
  include_count?: boolean
}

export interface FilterResponse {
  /** The filtered rows, typed by the endpoint. */
  data?: Fields
  total_count?: number | null
}

export interface SearchRequest {
  q?: string
  query_by?: string
  filter_by?: string
  sort_by?: string
  facet_by?: string
  max_facet_values?: number
  per_page?: number
  page?: number
  prefix?: boolean
  num_typos?: number
}

export interface SearchResponse {
  found?: number
  out_of?: number
  page?: number
  search_time_ms?: number
  hits?: Fields[]
}

export interface MultiSearchRequest {
  searches: SearchRequest[]
}

export interface MultiSearchResponse {
  results?: SearchResponse[]
}

export interface MetadataRequest {
  meta_data: Fields
}

export interface MetadataResponse {
  meta_data?: Fields
}

export interface LedgersListQuery {
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
  /** How multiple field_operator filters combine. */
  logical_operator?: 'and' | 'or'
  /** Filters are field_operator, as in status_eq or created_at_gte. */
  [filter: `${string}_${string}`]: unknown
}

export class Ledgers {
  constructor(protected readonly api: Caller) {}

  /** Get All Ledgers. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`. */
  list(query: LedgersListQuery = {}, options?: Options): Promise<Ledger[]> {
    return this.api.call('GET', '/ledgers', { query }, options)
  }

  /** The same as list, one after the other, page after page. */
  listAll(query: LedgersListQuery = {}, options?: Options): AsyncGenerator<Ledger> {
    return pages((page) => this.list(page, options), query)
  }

  /** Create Ledger. The ledger belongs to the account of the key, and only its keys see it. An account may have up to 100; `LGR_ACCOUNT_LIMIT` after that. */
  create(body: CreateLedger, options?: Options): Promise<Ledger> {
    return this.api.call('POST', '/ledgers', { body }, options)
  }

  /** Get Ledger. */
  get(id: string, options?: Options): Promise<Ledger> {
    return this.api.call('GET', `/ledgers/${seg(id)}`, {}, options)
  }

  /** Update Ledger. */
  rename(id: string, body: UpdateLedger, options?: Options): Promise<Ledger> {
    return this.api.call('PUT', `/ledgers/${seg(id)}`, { body }, options)
  }

  /** Filter Ledgers. */
  search(body: FilterRequest, options?: Options): Promise<FilterResponse> {
    return this.api.call('POST', '/ledgers/filter', { body }, options)
  }
}

export interface BalancesListQuery {
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
  /** How multiple field_operator filters combine. */
  logical_operator?: 'and' | 'or'
  /** Filters are field_operator, as in status_eq or created_at_gte. */
  [filter: `${string}_${string}`]: unknown
}

export interface BalancesGetQuery {
  /** Related entities to embed, e.g. ledger or identity. */
  include?: string[]
  /** Include balances held by queued transactions. */
  with_queued?: boolean
}

export interface BalancesAtQuery {
  /** Instant to reconstruct the balance at. */
  timestamp?: string
  /** Reconstruct lineage from this balance instead of the source. */
  from_source?: string
}

export interface BalancesSnapshotQuery {
  batch_size?: number
}

export class Balances {
  constructor(protected readonly api: Caller) {}

  /** Get Balances. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`. */
  list(query: BalancesListQuery = {}, options?: Options): Promise<Balance[]> {
    return this.api.call('GET', '/balances', { query }, options)
  }

  /** The same as list, one after the other, page after page. */
  listAll(query: BalancesListQuery = {}, options?: Options): AsyncGenerator<Balance> {
    return pages((page) => this.list(page, options), query)
  }

  /** Create Balance. The ledger and the identity must belong to the account of the key. An account's `indicator` is its own, so two accounts may both have `@caixa`. `track_fund_lineage` is not available to accounts created by sign-up. */
  create(body: CreateBalance, options?: Options): Promise<Balance> {
    return this.api.call('POST', '/balances', { body }, options)
  }

  /** Get Balance. */
  get(id: string, query: BalancesGetQuery = {}, options?: Options): Promise<Balance> {
    return this.api.call('GET', `/balances/${seg(id)}`, { query }, options)
  }

  /** Get Balance By Indicator. Finds the balance among those of the account of the key. */
  byName(indicator: string, currency: string, options?: Options): Promise<Balance> {
    return this.api.call('GET', `/balances/indicator/${seg(indicator)}/currency/${seg(currency)}`, {}, options)
  }

  /** Get Balance At Time. */
  at(id: string, query: BalancesAtQuery = {}, options?: Options): Promise<Balance> {
    return this.api.call('GET', `/balances/${seg(id)}/at`, { query }, options)
  }

  /** Filter Balances. */
  search(body: FilterRequest, options?: Options): Promise<FilterResponse> {
    return this.api.call('POST', '/balances/filter', { body }, options)
  }

  /** Update Balance Identity. */
  setIdentity(id: string, body: UpdateBalanceIdentity, options?: Options): Promise<Balance> {
    return this.api.call('PUT', `/balances/${seg(id)}/identity`, { body }, options)
  }

  /** Get Balance Lineage. */
  lineage(id: string, options?: Options): Promise<Fields> {
    return this.api.call('GET', `/balances/${seg(id)}/lineage`, {}, options)
  }

  /** Take Balance Snapshots. */
  snapshot(body: Fields, query: BalancesSnapshotQuery = {}, options?: Options): Promise<Fields> {
    return this.api.call('POST', '/balances-snapshots', { body, query }, options)
  }
}

export interface TransactionsListQuery {
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
  /** How multiple field_operator filters combine. */
  logical_operator?: 'and' | 'or'
  /** Filters are field_operator, as in status_eq or created_at_gte. */
  [filter: `${string}_${string}`]: unknown
}

export interface TransactionsRecoverQuery {
  /** Decimal amount above which queued transactions are recovered. */
  threshold?: string
}

export class Transactions {
  constructor(protected readonly api: Caller) {}

  /** Get All Transactions. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`. */
  list(query: TransactionsListQuery = {}, options?: Options): Promise<Transaction[]> {
    return this.api.call('GET', '/transactions', { query }, options)
  }

  /** The same as list, one after the other, page after page. */
  listAll(query: TransactionsListQuery = {}, options?: Options): AsyncGenerator<Transaction> {
    return pages((page) => this.list(page, options), query)
  }

  /** Queue Transaction. */
  create(body: RecordTransaction, options?: Options): Promise<Transaction> {
    return this.api.call('POST', '/transactions', { body }, options)
  }

  /** Get Transaction. */
  get(id: string, options?: Options): Promise<Transaction> {
    return this.api.call('GET', `/transactions/${seg(id)}`, {}, options)
  }

  /** Get Transaction By Ref. */
  byReference(reference: string, options?: Options): Promise<Transaction> {
    return this.api.call('GET', `/transactions/reference/${seg(reference)}`, {}, options)
  }

  /** Filter Transactions. */
  search(body: FilterRequest, options?: Options): Promise<FilterResponse> {
    return this.api.call('POST', '/transactions/filter', { body }, options)
  }

  /** Refund Transaction. */
  refund(id: string, body: Fields, options?: Options): Promise<Transaction> {
    return this.api.call('POST', `/refund-transaction/${seg(id)}`, { body }, options)
  }

  /** Update Inflight Status. */
  settle(txID: string, body: InflightUpdate, options?: Options): Promise<Transaction> {
    return this.api.call('PUT', `/transactions/inflight/${seg(txID)}`, { body }, options)
  }

  /** Create Bulk Transactions. */
  createMany(body: BulkTransactionRequest, options?: Options): Promise<BulkTransactionResult> {
    return this.api.call('POST', '/transactions/bulk', { body }, options)
  }

  /** Bulk Commit Inflight. */
  commitMany(body: BulkInflightCommitRequest, options?: Options): Promise<Fields> {
    return this.api.call('POST', '/transactions/inflight/bulk/commit', { body }, options)
  }

  /** Bulk Void Inflight. */
  voidMany(body: BulkInflightVoidRequest, options?: Options): Promise<Fields> {
    return this.api.call('POST', '/transactions/inflight/bulk/void', { body }, options)
  }

  /** Get Transaction Lineage. */
  lineage(id: string, options?: Options): Promise<Fields> {
    return this.api.call('GET', `/transactions/${seg(id)}/lineage`, {}, options)
  }

  /** Recover Queued Transactions. */
  recover(body: Fields, query: TransactionsRecoverQuery = {}, options?: Options): Promise<Fields> {
    return this.api.call('POST', '/transactions/recover', { body, query }, options)
  }
}

export interface IdentitiesListQuery {
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
  /** How multiple field_operator filters combine. */
  logical_operator?: 'and' | 'or'
  /** Filters are field_operator, as in status_eq or created_at_gte. */
  [filter: `${string}_${string}`]: unknown
}

export class Identities {
  constructor(protected readonly api: Caller) {}

  /** Get All Identities. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`. */
  list(query: IdentitiesListQuery = {}, options?: Options): Promise<Identity[]> {
    return this.api.call('GET', '/identities', { query }, options)
  }

  /** The same as list, one after the other, page after page. */
  listAll(query: IdentitiesListQuery = {}, options?: Options): AsyncGenerator<Identity> {
    return pages((page) => this.list(page, options), query)
  }

  /** Create Identity. The identity belongs to the account of the key, and only its keys see it. */
  create(body: CreateIdentity, options?: Options): Promise<Identity> {
    return this.api.call('POST', '/identities', { body }, options)
  }

  /** Get Identity. */
  get(id: string, options?: Options): Promise<Identity> {
    return this.api.call('GET', `/identities/${seg(id)}`, {}, options)
  }

  /** Update Identity. */
  update(id: string, body: CreateIdentity, options?: Options): Promise<Identity> {
    return this.api.call('PUT', `/identities/${seg(id)}`, { body }, options)
  }

  /** Delete Identity. */
  delete(id: string, options?: Options): Promise<Fields> {
    return this.api.call('DELETE', `/identities/${seg(id)}`, {}, options)
  }

  /** Filter Identities. */
  search(body: FilterRequest, options?: Options): Promise<FilterResponse> {
    return this.api.call('POST', '/identities/filter', { body }, options)
  }

  /** Get Tokenized Fields. */
  protectedFields(id: string, options?: Options): Promise<string[]> {
    return this.api.call('GET', `/identities/${seg(id)}/tokenized-fields`, {}, options)
  }

  /** Tokenize Identity. */
  protect(id: string, body: TokenizeRequest, options?: Options): Promise<Fields> {
    return this.api.call('POST', `/identities/${seg(id)}/tokenize`, { body }, options)
  }

  /** Tokenize Identity Field. */
  protectField(id: string, field: string, body: Fields, options?: Options): Promise<Fields> {
    return this.api.call('POST', `/identities/${seg(id)}/tokenize/${seg(field)}`, { body }, options)
  }

  /** Detokenize Identity. Needs an API key of the operator. A console session is refused, even an owner's. */
  reveal(id: string, body: DetokenizeRequest, options?: Options): Promise<Fields> {
    return this.api.call('POST', `/identities/${seg(id)}/detokenize`, { body }, options)
  }

  /** Detokenize Identity Field. Needs an API key of the operator. A console session is refused, even an owner's. */
  revealField(id: string, field: string, options?: Options): Promise<Fields> {
    return this.api.call('GET', `/identities/${seg(id)}/detokenize/${seg(field)}`, {}, options)
  }
}

export interface AccountsListQuery {
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
  /** How multiple field_operator filters combine. */
  logical_operator?: 'and' | 'or'
  /** Filters are field_operator, as in status_eq or created_at_gte. */
  [filter: `${string}_${string}`]: unknown
}

export interface AccountsGetQuery {
  /** Related entities to embed, e.g. ledger or identity. */
  include?: string[]
}

export class Accounts {
  constructor(protected readonly api: Caller) {}

  /** Get All Accounts. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`. */
  list(query: AccountsListQuery = {}, options?: Options): Promise<Account[]> {
    return this.api.call('GET', '/accounts', { query }, options)
  }

  /** The same as list, one after the other, page after page. */
  listAll(query: AccountsListQuery = {}, options?: Options): AsyncGenerator<Account> {
    return pages((page) => this.list(page, options), query)
  }

  /** Create Account. */
  create(body: CreateAccount, options?: Options): Promise<Account> {
    return this.api.call('POST', '/accounts', { body }, options)
  }

  /** Get Account. */
  get(id: string, query: AccountsGetQuery = {}, options?: Options): Promise<Account> {
    return this.api.call('GET', `/accounts/${seg(id)}`, { query }, options)
  }

  /** Filter Accounts. */
  search(body: FilterRequest, options?: Options): Promise<FilterResponse> {
    return this.api.call('POST', '/accounts/filter', { body }, options)
  }
}

export class Monitors {
  constructor(protected readonly api: Caller) {}

  /** Get All Balance Monitors. */
  list(options?: Options): Promise<BalanceMonitor[]> {
    return this.api.call('GET', '/balance-monitors', {}, options)
  }

  /** Create Balance Monitor. */
  create(body: CreateBalanceMonitor, options?: Options): Promise<BalanceMonitor> {
    return this.api.call('POST', '/balance-monitors', { body }, options)
  }

  /** Get Balance Monitor. */
  get(id: string, options?: Options): Promise<BalanceMonitor> {
    return this.api.call('GET', `/balance-monitors/${seg(id)}`, {}, options)
  }

  /** Get Balance Monitors By Balance ID. */
  ofBalance(balanceId: string, options?: Options): Promise<BalanceMonitor[]> {
    return this.api.call('GET', `/balance-monitors/balances/${seg(balanceId)}`, {}, options)
  }

  /** Update Balance Monitor. */
  update(id: string, body: CreateBalanceMonitor, options?: Options): Promise<BalanceMonitor> {
    return this.api.call('PUT', `/balance-monitors/${seg(id)}`, { body }, options)
  }

  /** Delete Balance Monitor. */
  delete(id: string, options?: Options): Promise<Fields> {
    return this.api.call('DELETE', `/balance-monitors/${seg(id)}`, {}, options)
  }
}

export interface HooksListQuery {
  type?: 'PRE_TRANSACTION' | 'POST_TRANSACTION'
}

export class Hooks {
  constructor(protected readonly api: Caller) {}

  /** List Hooks. */
  list(query: HooksListQuery = {}, options?: Options): Promise<Hook[]> {
    return this.api.call('GET', '/hooks', { query }, options)
  }

  /** Register Hook. */
  create(body: Hook, options?: Options): Promise<Hook> {
    return this.api.call('POST', '/hooks', { body }, options)
  }

  /** Get Hook. */
  get(id: string, options?: Options): Promise<Hook> {
    return this.api.call('GET', `/hooks/${seg(id)}`, {}, options)
  }

  /** Update Hook. */
  update(id: string, body: Hook, options?: Options): Promise<Hook> {
    return this.api.call('PUT', `/hooks/${seg(id)}`, { body }, options)
  }

  /** Delete Hook. */
  delete(id: string, options?: Options): Promise<Fields> {
    return this.api.call('DELETE', `/hooks/${seg(id)}`, {}, options)
  }
}

export class Metadata {
  constructor(protected readonly api: Caller) {}

  /** Update Metadata. */
  update(entityId: string, body: MetadataRequest, options?: Options): Promise<MetadataResponse> {
    return this.api.call('POST', `/${seg(entityId)}/metadata`, { body }, options)
  }
}

export interface ApiKeysListQuery {
  /** Filter API keys by owner. The master key may read any owner. */
  owner?: string
}

export class ApiKeys {
  constructor(protected readonly api: Caller) {}

  /** List API Keys. */
  list(query: ApiKeysListQuery = {}, options?: Options): Promise<APIKey[]> {
    return this.api.call('GET', '/api-keys', { query }, options)
  }

  /** Create API Key. A caller other than the master key grants at most its own scopes, until its own expiry. A person signed in to the console grants no `api-keys` scope, for up to one year, and the key is revoked when they lose their access. */
  create(body: CreateAPIKeyRequest, options?: Options): Promise<APIKey> {
    return this.api.call('POST', '/api-keys', { body }, options)
  }

  /** Revoke API Key. */
  revoke(id: string, options?: Options): Promise<Fields> {
    return this.api.call('DELETE', `/api-keys/${seg(id)}`, {}, options)
  }
}

export interface SourcesListQuery {
  /** Filter by active flag; omitted means both. */
  active?: 'true' | 'false'
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
}

export class Sources {
  constructor(protected readonly api: Caller) {}

  /** Get Reconciliation Sources. */
  list(query: SourcesListQuery = {}, options?: Options): Promise<Source[]> {
    return this.api.call('GET', '/reconciliation/sources', { query }, options)
  }

  /** The same as list, one after the other, page after page. */
  listAll(query: SourcesListQuery = {}, options?: Options): AsyncGenerator<Source> {
    return pages((page) => this.list(page, options), query)
  }

  /** Create Reconciliation Source. */
  create(body: SourceRequest, options?: Options): Promise<Source> {
    return this.api.call('POST', '/reconciliation/sources', { body }, options)
  }

  /** Get Reconciliation Source. */
  get(id: string, options?: Options): Promise<Source> {
    return this.api.call('GET', `/reconciliation/sources/${seg(id)}`, {}, options)
  }

  /** Update Reconciliation Source. A header value sent back as `********` keeps the stored one, as long as `kind`, the scheme, host and port of `url` and the set of `allowed_hosts` stay the same. Otherwise the answer is 400 and the value has to be sent again. */
  update(id: string, body: SourceRequest, options?: Options): Promise<Source> {
    return this.api.call('PUT', `/reconciliation/sources/${seg(id)}`, { body }, options)
  }

  /** Upload To Reconciliation Source. */
  upload(id: string, file: Upload, options?: Options): Promise<Ingest> {
    return this.api.call('POST', `/reconciliation/sources/${seg(id)}/upload`, { file }, options)
  }

  /** Push To Reconciliation Source. Each line may say which payment it is part of, with `payment_id`, `movement` (payment, fee, refund, dispute, payout or other) and `method`. Those payments then appear in `/reconciliation/payments`. */
  push(id: string, body: Fields, options?: Options): Promise<Ingest> {
    return this.api.call('POST', `/reconciliation/sources/${seg(id)}/records`, { body }, options)
  }

  /** Pull Reconciliation Source. */
  pull(id: string, body: Fields, options?: Options): Promise<Ingest> {
    return this.api.call('POST', `/reconciliation/sources/${seg(id)}/pull`, { body }, options)
  }

  /** Try an API before connecting it. Asks the API of an http source once, and a few times more to find out how it hands out its pages. Nothing is stored. With `detect`, what the configuration does not say is suggested: where the list is, which field is which, how the next page and the days are asked for. */
  preview(body: SourcePreviewRequest, options?: Options): Promise<SourcePreview> {
    return this.api.call('POST', '/reconciliation/sources/preview', { body }, options)
  }

  /** Start Reconciliation Match. */
  match(id: string, body: RunRequest, options?: Options): Promise<Run> {
    return this.api.call('POST', `/reconciliation/sources/${seg(id)}/match`, { body }, options)
  }

  /** Set Reconciliation Source Fees. */
  setFees(id: string, body: Fields, options?: Options): Promise<Fields> {
    return this.api.call('PUT', `/reconciliation/sources/${seg(id)}/fees`, { body }, options)
  }

  /** Replace Reconciliation Open Payments. The charges of a source that moved no money yet, in place of the ones sent before. Tract asks the providers it connects to by itself; this is for a system of your own. One bad item refuses all of them. */
  setOpenPayments(id: string, body: OpenPayment[], options?: Options): Promise<Fields> {
    return this.api.call('PUT', `/reconciliation/sources/${seg(id)}/open-payments`, { body }, options)
  }

  /** Connect Asaas. */
  connectAsaas(body: ConnectProviderRequest, options?: Options): Promise<ConnectProviderResponse> {
    return this.api.call('POST', '/reconciliation/connect/asaas', { body }, options)
  }

  /** Connect Mercado Pago. */
  connectMercadoPago(body: ConnectProviderRequest, options?: Options): Promise<ConnectProviderResponse> {
    return this.api.call('POST', '/reconciliation/connect/mercadopago', { body }, options)
  }

  /** Connect Pagar.me. */
  connectPagarMe(body: ConnectProviderRequest, options?: Options): Promise<ConnectProviderResponse> {
    return this.api.call('POST', '/reconciliation/connect/pagarme', { body }, options)
  }

  /** Connect Stripe. */
  connectStripe(body: ConnectProviderRequest, options?: Options): Promise<ConnectProviderResponse> {
    return this.api.call('POST', '/reconciliation/connect/stripe', { body }, options)
  }

  /** Connect Abacate Pay. */
  connectAbacatePay(body: ConnectProviderRequest, options?: Options): Promise<ConnectProviderResponse> {
    return this.api.call('POST', '/reconciliation/connect/abacatepay', { body }, options)
  }
}

export interface StatementsListQuery {
  source_id?: string
  status?: string
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
}

export interface StatementsLinesQuery {
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
}

export class Statements {
  constructor(protected readonly api: Caller) {}

  /** Get Reconciliation Ingests. */
  list(query: StatementsListQuery = {}, options?: Options): Promise<Ingest[]> {
    return this.api.call('GET', '/reconciliation/ingests', { query }, options)
  }

  /** The same as list, one after the other, page after page. */
  listAll(query: StatementsListQuery = {}, options?: Options): AsyncGenerator<Ingest> {
    return pages((page) => this.list(page, options), query)
  }

  /** Get Reconciliation Ingest. */
  get(id: string, options?: Options): Promise<Ingest> {
    return this.api.call('GET', `/reconciliation/ingests/${seg(id)}`, {}, options)
  }

  /** Get Reconciliation Ingest Records. */
  lines(id: string, query: StatementsLinesQuery = {}, options?: Options): Promise<StatementLine[]> {
    return this.api.call('GET', `/reconciliation/ingests/${seg(id)}/records`, { query }, options)
  }

  /** The same as lines, one after the other, page after page. */
  linesAll(id: string, query: StatementsLinesQuery = {}, options?: Options): AsyncGenerator<StatementLine> {
    return pages((page) => this.lines(id, page, options), query)
  }
}

export interface BookUploadForm {
  currency: string
  /** 100 for cents. */
  precision: number
  label?: string
  amount_format?: 'plain' | 'br' | 'us'
  /** A JSON object that says which column is which. */
  field_map?: string
}

export class Book {
  constructor(protected readonly api: Caller) {}

  /** Push Reconciliation Ledger Entries. */
  push(body: Fields, options?: Options): Promise<Fields> {
    return this.api.call('POST', '/reconciliation/ledger/entries', { body }, options)
  }

  /** Import Reconciliation Ledger. */
  upload(file: Upload, form: BookUploadForm, options?: Options): Promise<BookImport> {
    return this.api.call('POST', '/reconciliation/ledger/import', { file, form }, options)
  }
}

export interface RunsListQuery {
  source_id?: string
  status?: string
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
}

export interface RunsPairsQuery {
  status?: string
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
}

export interface RunsFindingsQuery {
  status?: string
  kind?: string
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
}

export interface RunsCasesQuery {
  status?: 'open' | 'decided'
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
}

export class Runs {
  constructor(protected readonly api: Caller) {}

  /** Get Reconciliation Runs. */
  list(query: RunsListQuery = {}, options?: Options): Promise<Run[]> {
    return this.api.call('GET', '/reconciliation/runs', { query }, options)
  }

  /** The same as list, one after the other, page after page. */
  listAll(query: RunsListQuery = {}, options?: Options): AsyncGenerator<Run> {
    return pages((page) => this.list(page, options), query)
  }

  /** Get Reconciliation Run. */
  get(id: string, options?: Options): Promise<Run> {
    return this.api.call('GET', `/reconciliation/runs/${seg(id)}`, {}, options)
  }

  /** Get Reconciliation Run Pairs. */
  pairs(id: string, query: RunsPairsQuery = {}, options?: Options): Promise<Pair[]> {
    return this.api.call('GET', `/reconciliation/runs/${seg(id)}/pairs`, { query }, options)
  }

  /** The same as pairs, one after the other, page after page. */
  pairsAll(id: string, query: RunsPairsQuery = {}, options?: Options): AsyncGenerator<Pair> {
    return pages((page) => this.pairs(id, page, options), query)
  }

  /** Get Reconciliation Run Exceptions. */
  findings(id: string, query: RunsFindingsQuery = {}, options?: Options): Promise<Finding[]> {
    return this.api.call('GET', `/reconciliation/runs/${seg(id)}/exceptions`, { query }, options)
  }

  /** The same as findings, one after the other, page after page. */
  findingsAll(id: string, query: RunsFindingsQuery = {}, options?: Options): AsyncGenerator<Finding> {
    return pages((page) => this.findings(id, page, options), query)
  }

  /** Get Reconciliation Exception Summary. */
  findingSummary(id: string, options?: Options): Promise<FindingSummary> {
    return this.api.call('GET', `/reconciliation/runs/${seg(id)}/exceptions/summary`, {}, options)
  }

  /** Get Reconciliation Run Cases. The findings of a run put together by what happened, with the rows of both sides and the money in each. One wrong amount is one case and two findings. The most serious come first. A case is open while any of its findings is, so it is decided by resolving `exception_ids`. Runs from before cases were kept have none. */
  cases(id: string, query: RunsCasesQuery = {}, options?: Options): Promise<Case[]> {
    return this.api.call('GET', `/reconciliation/runs/${seg(id)}/cases`, { query }, options)
  }

  /** The same as cases, one after the other, page after page. */
  casesAll(id: string, query: RunsCasesQuery = {}, options?: Options): AsyncGenerator<Case> {
    return pages((page) => this.cases(id, page, options), query)
  }

  /** Get Reconciliation Case Summary. How many cases are open and how much money is in them, by direction. */
  caseSummary(id: string, options?: Options): Promise<CaseSummary> {
    return this.api.call('GET', `/reconciliation/runs/${seg(id)}/cases/summary`, {}, options)
  }

  /** Get Reconciliation Run Fees. */
  fees(id: string, options?: Options): Promise<Fields> {
    return this.api.call('GET', `/reconciliation/runs/${seg(id)}/fees`, {}, options)
  }

  /** Resolve Reconciliation Exceptions. Records the same decision on several findings of one run, all in one step, with the audit fields of a single resolution. Findings that are not open, or not of this run, are left as they are and counted as skipped, so a caller has to compare `changed` with `requested`. */
  resolveFindings(id: string, body: ResolveFindingsRequest, options?: Options): Promise<ResolveFindingsResult> {
    return this.api.call('POST', `/reconciliation/runs/${seg(id)}/exceptions/resolve`, { body }, options)
  }

  /** Close Reconciliation Run. */
  close(id: string, body: CloseRequest, options?: Options): Promise<Close> {
    return this.api.call('POST', `/reconciliation/runs/${seg(id)}/close`, { body }, options)
  }

  /** Get Reconciliation Run Close. */
  getClose(id: string, options?: Options): Promise<Close> {
    return this.api.call('GET', `/reconciliation/runs/${seg(id)}/close`, {}, options)
  }
}

export class Pairs {
  constructor(protected readonly api: Caller) {}

  /** Get Reconciliation Pair. */
  get(id: string, options?: Options): Promise<Pair> {
    return this.api.call('GET', `/reconciliation/pairs/${seg(id)}`, {}, options)
  }

  /** Review Reconciliation Pair. */
  review(id: string, body: ReviewRequest, options?: Options): Promise<Pair> {
    return this.api.call('POST', `/reconciliation/pairs/${seg(id)}/review`, { body }, options)
  }
}

export class Findings {
  constructor(protected readonly api: Caller) {}

  /** Get Reconciliation Exception. */
  get(id: string, options?: Options): Promise<Finding> {
    return this.api.call('GET', `/reconciliation/exceptions/${seg(id)}`, {}, options)
  }

  /** Resolve Reconciliation Exception. */
  resolve(id: string, body: ResolveFindingRequest, options?: Options): Promise<Finding> {
    return this.api.call('POST', `/reconciliation/exceptions/${seg(id)}/resolve`, { body }, options)
  }

  /** Get Reconciliation Exception Adjustments. */
  adjustments(id: string, options?: Options): Promise<AdjustmentDraft[]> {
    return this.api.call('GET', `/reconciliation/exceptions/${seg(id)}/adjustments`, {}, options)
  }

  /** Prepare Reconciliation Adjustment. */
  prepareAdjustment(id: string, body: PrepareAdjustmentRequest, options?: Options): Promise<AdjustmentDraft> {
    return this.api.call('POST', `/reconciliation/exceptions/${seg(id)}/adjustment`, { body }, options)
  }
}

export interface AdjustmentsListQuery {
  run_id?: string
  status?: string
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
}

export interface AdjustmentsRulesQuery {
  source_id?: string
  kind?: string
  /** Filter by active flag; omitted means both. */
  active?: 'true' | 'false'
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
}

export class Adjustments {
  constructor(protected readonly api: Caller) {}

  /** Get Reconciliation Adjustments. */
  list(query: AdjustmentsListQuery = {}, options?: Options): Promise<AdjustmentDraft[]> {
    return this.api.call('GET', '/reconciliation/adjustments', { query }, options)
  }

  /** The same as list, one after the other, page after page. */
  listAll(query: AdjustmentsListQuery = {}, options?: Options): AsyncGenerator<AdjustmentDraft> {
    return pages((page) => this.list(page, options), query)
  }

  /** Get Reconciliation Adjustment. */
  get(id: string, options?: Options): Promise<AdjustmentDraft> {
    return this.api.call('GET', `/reconciliation/adjustments/${seg(id)}`, {}, options)
  }

  /** Approve Reconciliation Adjustment. */
  approve(id: string, body: ApproveAdjustmentRequest, options?: Options): Promise<AdjustmentDraft> {
    return this.api.call('POST', `/reconciliation/adjustments/${seg(id)}/approve`, { body }, options)
  }

  /** Reject Reconciliation Adjustment. */
  reject(id: string, body: RejectAdjustmentRequest, options?: Options): Promise<AdjustmentDraft> {
    return this.api.call('POST', `/reconciliation/adjustments/${seg(id)}/reject`, { body }, options)
  }

  /** Get Reconciliation Adjustment Rules. */
  rules(query: AdjustmentsRulesQuery = {}, options?: Options): Promise<AdjustmentRule[]> {
    return this.api.call('GET', '/reconciliation/adjustment-rules', { query }, options)
  }

  /** The same as rules, one after the other, page after page. */
  rulesAll(query: AdjustmentsRulesQuery = {}, options?: Options): AsyncGenerator<AdjustmentRule> {
    return pages((page) => this.rules(page, options), query)
  }

  /** Get Reconciliation Adjustment Rule. */
  getRule(id: string, options?: Options): Promise<AdjustmentRule> {
    return this.api.call('GET', `/reconciliation/adjustment-rules/${seg(id)}`, {}, options)
  }

  /** Create Reconciliation Adjustment Rule. */
  createRule(body: AdjustmentRuleRequest, options?: Options): Promise<AdjustmentRule> {
    return this.api.call('POST', '/reconciliation/adjustment-rules', { body }, options)
  }

  /** Deactivate Reconciliation Adjustment Rule. */
  deactivateRule(id: string, body: Fields, options?: Options): Promise<AdjustmentRule> {
    return this.api.call('POST', `/reconciliation/adjustment-rules/${seg(id)}/deactivate`, { body }, options)
  }
}

export interface ClosesListQuery {
  source_id?: string
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
}

export class Closes {
  constructor(protected readonly api: Caller) {}

  /** Get Reconciliation Closes. */
  list(query: ClosesListQuery = {}, options?: Options): Promise<Close[]> {
    return this.api.call('GET', '/reconciliation/closes', { query }, options)
  }

  /** The same as list, one after the other, page after page. */
  listAll(query: ClosesListQuery = {}, options?: Options): AsyncGenerator<Close> {
    return pages((page) => this.list(page, options), query)
  }

  /** Get Reconciliation Close. */
  get(id: string, options?: Options): Promise<Close> {
    return this.api.call('GET', `/reconciliation/closes/${seg(id)}`, {}, options)
  }
}

export interface PaymentsListQuery {
  source_id?: string
  status?: 'paid' | 'partially_refunded' | 'refunded' | 'disputed' | 'charges_only' | 'pending' | 'overdue' | 'receivable' | 'failed'
  /** pix, boleto, credit_card, debit_card, card or balance. Others are the provider's own name. */
  method?: string
  /** Part of the payment's identifier, or of the reference or description of any of its lines. An amount finds the payments of that gross amount. */
  search?: string
  /** First day of the payment, included. */
  from?: string
  /** Last day of the payment, included. */
  to?: string
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
}

export interface PaymentsSummaryQuery {
  source_id?: string
  status?: 'paid' | 'partially_refunded' | 'refunded' | 'disputed' | 'charges_only' | 'pending' | 'overdue' | 'receivable' | 'failed'
  /** pix, boleto, credit_card, debit_card, card or balance. Others are the provider's own name. */
  method?: string
  /** Part of the payment's identifier, or of the reference or description of any of its lines. An amount finds the payments of that gross amount. */
  search?: string
  /** First day of the payment, included. */
  from?: string
  /** Last day of the payment, included. */
  to?: string
}

export interface PaymentsPilotReportQuery {
  source_id?: string
  from?: string
  to?: string
  format?: 'json' | 'markdown' | 'md'
}

export class Payments {
  constructor(protected readonly api: Caller) {}

  /** Get Reconciliation Payments. The payments of every provider in one shape, newest first. A payment is the sum of the lines its provider sent, so it always agrees with the reconciliation. Lines pushed with `payment_id` and `movement` are listed too. One that moved no money yet, like an unpaid boleto, is what the provider said at the last pull, or what was sent to `open-payments`. */
  list(query: PaymentsListQuery = {}, options?: Options): Promise<Payment[]> {
    return this.api.call('GET', '/reconciliation/payments', { query }, options)
  }

  /** The same as list, one after the other, page after page. */
  listAll(query: PaymentsListQuery = {}, options?: Options): AsyncGenerator<Payment> {
    return pages((page) => this.list(page, options), query)
  }

  /** Get Reconciliation Payment Summary. The chosen payments added up, one row for each currency. */
  summary(query: PaymentsSummaryQuery = {}, options?: Options): Promise<PaymentTotal[]> {
    return this.api.call('GET', '/reconciliation/payments/summary', { query }, options)
  }

  /** Get Reconciliation Pilot Report. */
  pilotReport(query: PaymentsPilotReportQuery = {}, options?: Options): Promise<Fields> {
    return this.api.call('GET', '/reconciliation/pilot-report', { query }, options)
  }
}

export interface WorkflowsListQuery {
  status?: string
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
}

export interface WorkflowsGetQuery {
  /** Definition version. Omitted means the newest active version. */
  version?: number
}

export class Workflows {
  constructor(protected readonly api: Caller) {}

  /** Get Workflows. */
  list(query: WorkflowsListQuery = {}, options?: Options): Promise<WorkflowDefinition[]> {
    return this.api.call('GET', '/workflows', { query }, options)
  }

  /** The same as list, one after the other, page after page. */
  listAll(query: WorkflowsListQuery = {}, options?: Options): AsyncGenerator<WorkflowDefinition> {
    return pages((page) => this.list(page, options), query)
  }

  /** Create Workflow. */
  create(body: CreateWorkflow, options?: Options): Promise<WorkflowDefinition> {
    return this.api.call('POST', '/workflows', { body }, options)
  }

  /** Get Workflow. */
  get(id: string, query: WorkflowsGetQuery = {}, options?: Options): Promise<WorkflowDefinition> {
    return this.api.call('GET', `/workflows/${seg(id)}`, { query }, options)
  }

  /** Update Workflow. */
  update(id: string, body: UpdateWorkflow, options?: Options): Promise<WorkflowDefinition> {
    return this.api.call('PUT', `/workflows/${seg(id)}`, { body }, options)
  }

  /** Validate Workflow. */
  validate(body: CreateWorkflow, options?: Options): Promise<WorkflowDefinition> {
    return this.api.call('POST', '/workflows/validate', { body }, options)
  }

  /** Get Workflow Versions. */
  versions(id: string, options?: Options): Promise<WorkflowDefinition[]> {
    return this.api.call('GET', `/workflows/${seg(id)}/versions`, {}, options)
  }

  /** Create Workflow Version. */
  createVersion(id: string, body: CreateWorkflow, options?: Options): Promise<WorkflowDefinition> {
    return this.api.call('POST', `/workflows/${seg(id)}/versions`, { body }, options)
  }

  /** Publish Workflow. */
  publish(id: string, body: Fields, options?: Options): Promise<Fields> {
    return this.api.call('POST', `/workflows/${seg(id)}/publish`, { body }, options)
  }

  /** Archive Workflow. */
  archive(id: string, body: Fields, options?: Options): Promise<Fields> {
    return this.api.call('POST', `/workflows/${seg(id)}/archive`, { body }, options)
  }

  /** Start Workflow Run. */
  start(id: string, body: StartWorkflowRun, options?: Options): Promise<WorkflowRun> {
    return this.api.call('POST', `/workflows/${seg(id)}/runs`, { body }, options)
  }

  /** Get Workflow Activities. */
  activities(options?: Options): Promise<string[]> {
    return this.api.call('GET', '/workflow-activities', {}, options)
  }
}

export interface WorkflowRunsListQuery {
  workflow_id?: string
  status?: string
  /** Page size. The default is endpoint-specific (10 or 20). */
  limit?: number
  offset?: number
}

export class WorkflowRuns {
  constructor(protected readonly api: Caller) {}

  /** Get Workflow Runs. */
  list(query: WorkflowRunsListQuery = {}, options?: Options): Promise<WorkflowRun[]> {
    return this.api.call('GET', '/workflow-runs', { query }, options)
  }

  /** The same as list, one after the other, page after page. */
  listAll(query: WorkflowRunsListQuery = {}, options?: Options): AsyncGenerator<WorkflowRun> {
    return pages((page) => this.list(page, options), query)
  }

  /** Get Workflow Run. */
  get(id: string, options?: Options): Promise<WorkflowRun> {
    return this.api.call('GET', `/workflow-runs/${seg(id)}`, {}, options)
  }

  /** Get Workflow Run Steps. */
  steps(id: string, options?: Options): Promise<WorkflowStep[]> {
    return this.api.call('GET', `/workflow-runs/${seg(id)}/steps`, {}, options)
  }

  /** Cancel Workflow Run. */
  cancel(id: string, body: Fields, options?: Options): Promise<Fields> {
    return this.api.call('POST', `/workflow-runs/${seg(id)}/cancel`, { body }, options)
  }

  /** Resume Workflow Run. */
  resume(id: string, body: Fields, options?: Options): Promise<Fields> {
    return this.api.call('POST', `/workflow-runs/${seg(id)}/resume`, { body }, options)
  }
}

export class Search {
  constructor(protected readonly api: Caller) {}

  /** Search. */
  query(collection: string, body: SearchRequest, options?: Options): Promise<SearchResponse> {
    return this.api.call('POST', `/search/${seg(collection)}`, { body }, options)
  }

  /** Multi Search. */
  queryMany(body: MultiSearchRequest, options?: Options): Promise<MultiSearchResponse> {
    return this.api.call('POST', '/multi-search', { body }, options)
  }

  /** Start Reindex. */
  reindex(body: Fields, options?: Options): Promise<Fields> {
    return this.api.call('POST', '/search/reindex', { body }, options)
  }

  /** Get Reindex Progress. */
  reindexProgress(options?: Options): Promise<Fields> {
    return this.api.call('GET', '/search/reindex', {}, options)
  }
}

export class Billing {
  constructor(protected readonly api: Caller) {}

  /** Public plan catalog. */
  plans(options?: Options): Promise<Fields> {
    return this.api.call('GET', '/billing/plans', {}, options)
  }

  /** Current subscription, entitlement, usage and plans. */
  subscription(options?: Options): Promise<Fields> {
    return this.api.call('GET', '/billing/subscription', {}, options)
  }

  /** Current period usage and recent history. */
  usage(options?: Options): Promise<Fields> {
    return this.api.call('GET', '/billing/usage', {}, options)
  }

  /** Who the account is. */
  company(options?: Options): Promise<BillingProfile> {
    return this.api.call('GET', '/billing/profile', {}, options)
  }

  /** Say who the account is. */
  saveCompany(body: BillingProfileFields, options?: Options): Promise<BillingProfile> {
    return this.api.call('PUT', '/billing/profile', { body }, options)
  }

  /** Start the one-time cardless trial. */
  startTrial(body: Fields, options?: Options): Promise<Fields> {
    return this.api.call('POST', '/billing/trial', { body }, options)
  }

  /** Subscribe to a self-serve plan. Answers with the provider's checkout page. Where plans are sold by Pix (`sells_by_pix` at `/billing/subscription`), it starts the charges instead, and they are at `/billing/invoices`. The first one is due when the trial or the period already paid ends. Asking again for the same plan changes nothing. */
  subscribe(body: Fields, options?: Options): Promise<Fields> {
    return this.api.call('POST', '/billing/checkout', { body }, options)
  }

  /** The account's charges, with the Pix code of the open ones. Lines over a paid plan are counted as they arrive, at the price of that moment, and charged apart once the month ends, with ten days to pay. Less than R$ 10.00 waits for the next month. While one of these charges is more than ten days late, the plan stops at its limit. */
  invoices(options?: Options): Promise<Fields> {
    return this.api.call('GET', '/billing/invoices', {}, options)
  }

  /** Say that a charge was paid. Tells the operator to look. The plan changes only when they confirm it. */
  claimPaid(id: string, options?: Options): Promise<void> {
    return this.api.call('POST', `/billing/invoices/${seg(id)}/claim`, {}, options)
  }

  /** Stop the charges. Open charges are removed. The plan stays until the period already paid ends. */
  cancel(options?: Options): Promise<Fields> {
    return this.api.call('POST', '/billing/cancel', {}, options)
  }

  /** Issue a signed offline license for the current plan or trial. Only for plans that include it. The others answer 402 BILL_PLAN_LIMIT. */
  license(options?: Options): Promise<Fields> {
    return this.api.call('POST', '/billing/license', {}, options)
  }
}

export interface WebhookEndpointsDeliveriesQuery {
  status?: 'pending' | 'delivered' | 'failed'
  /** The last delivery_id already seen. */
  before?: string
  limit?: number
}

export class WebhookEndpoints {
  constructor(protected readonly api: Caller) {}

  /** List the webhooks of the account. */
  list(options?: Options): Promise<Fields> {
    return this.api.call('GET', '/webhooks', {}, options)
  }

  /** Add a webhook. Answers with the secret that signs what is sent. It is shown this once. */
  create(body: WebhookInput, options?: Options): Promise<WebhookWithSecret> {
    return this.api.call('POST', '/webhooks', { body }, options)
  }

  /** Get a webhook. */
  get(id: string, options?: Options): Promise<Webhook> {
    return this.api.call('GET', `/webhooks/${seg(id)}`, {}, options)
  }

  /** Change a webhook, or turn it on and off. What is left out stays as it is. Turning it off stops what was on its way. */
  update(id: string, body: WebhookInput, options?: Options): Promise<Webhook> {
    return this.api.call('PUT', `/webhooks/${seg(id)}`, { body }, options)
  }

  /** Delete a webhook and what was sent to it. */
  delete(id: string, options?: Options): Promise<void> {
    return this.api.call('DELETE', `/webhooks/${seg(id)}`, {}, options)
  }

  /** Replace the signing secret. The old one stops signing at once. */
  renewSecret(id: string, options?: Options): Promise<WebhookWithSecret> {
    return this.api.call('POST', `/webhooks/${seg(id)}/secret`, {}, options)
  }

  /** Send a test event. */
  test(id: string, options?: Options): Promise<WebhookDelivery> {
    return this.api.call('POST', `/webhooks/${seg(id)}/test`, {}, options)
  }

  /** What was sent, the newest first. Kept for 30 days. */
  deliveries(id: string, query: WebhookEndpointsDeliveriesQuery = {}, options?: Options): Promise<Fields> {
    return this.api.call('GET', `/webhooks/${seg(id)}/deliveries`, { query }, options)
  }

  /** One delivery, with what was sent. */
  delivery(id: string, delivery: string, options?: Options): Promise<WebhookDelivery> {
    return this.api.call('GET', `/webhooks/${seg(id)}/deliveries/${seg(delivery)}`, {}, options)
  }

  /** Send one again. The event keeps its id. */
  resend(id: string, delivery: string, options?: Options): Promise<WebhookDelivery> {
    return this.api.call('POST', `/webhooks/${seg(id)}/deliveries/${seg(delivery)}/resend`, {}, options)
  }
}

/** Every group of operations. */
export class Groups {
  readonly ledgers: Ledgers
  readonly balances: Balances
  readonly transactions: Transactions
  readonly identities: Identities
  readonly accounts: Accounts
  readonly monitors: Monitors
  readonly hooks: Hooks
  readonly metadata: Metadata
  readonly apiKeys: ApiKeys
  readonly sources: Sources
  readonly statements: Statements
  readonly book: Book
  readonly runs: Runs
  readonly pairs: Pairs
  readonly findings: Findings
  readonly adjustments: Adjustments
  readonly closes: Closes
  readonly payments: Payments
  readonly workflows: Workflows
  readonly workflowRuns: WorkflowRuns
  readonly search: Search
  readonly billing: Billing
  readonly webhookEndpoints: WebhookEndpoints

  constructor(api: Caller) {
    this.ledgers = new Ledgers(api)
    this.balances = new Balances(api)
    this.transactions = new Transactions(api)
    this.identities = new Identities(api)
    this.accounts = new Accounts(api)
    this.monitors = new Monitors(api)
    this.hooks = new Hooks(api)
    this.metadata = new Metadata(api)
    this.apiKeys = new ApiKeys(api)
    this.sources = new Sources(api)
    this.statements = new Statements(api)
    this.book = new Book(api)
    this.runs = new Runs(api)
    this.pairs = new Pairs(api)
    this.findings = new Findings(api)
    this.adjustments = new Adjustments(api)
    this.closes = new Closes(api)
    this.payments = new Payments(api)
    this.workflows = new Workflows(api)
    this.workflowRuns = new WorkflowRuns(api)
    this.search = new Search(api)
    this.billing = new Billing(api)
    this.webhookEndpoints = new WebhookEndpoints(api)
  }
}
