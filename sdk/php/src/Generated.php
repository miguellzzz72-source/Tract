<?php

// Written by sdk/gen from openapi/tract.yaml. Do not edit: run "go run ./sdk/gen".

declare(strict_types=1);

namespace Tract;

/**
 * What is sent and what comes back, for editors and for PHPStan. The server leaves out what is empty.
 *
 * @phpstan-type WebhookInput array{
 *     url?: string,
 *     description?: string,
 *     events?: list<'reconciliation.completed'|'reconciliation.closed'|'source.failed'|'transaction.applied'|'transaction.inflight'|'transaction.void'|'transaction.rejected'|'transaction_batch.completed'|'transaction_batch.failed'>,
 *     active?: bool,
 * }
 * @phpstan-type Webhook array{
 *     webhook_id: string,
 *     url?: string,
 *     description?: string,
 *     events?: list<'reconciliation.completed'|'reconciliation.closed'|'source.failed'|'transaction.applied'|'transaction.inflight'|'transaction.void'|'transaction.rejected'|'transaction_batch.completed'|'transaction_batch.failed'>,
 *     active?: bool,
 *     gave_up_at?: string|null,
 *     failing_since?: string|null,
 *     created_at: string,
 *     updated_at?: string,
 * }
 * @phpstan-type WebhookWithSecret array{
 *     webhook_id: string,
 *     url?: string,
 *     description?: string,
 *     events?: list<'reconciliation.completed'|'reconciliation.closed'|'source.failed'|'transaction.applied'|'transaction.inflight'|'transaction.void'|'transaction.rejected'|'transaction_batch.completed'|'transaction_batch.failed'>,
 *     active?: bool,
 *     gave_up_at?: string|null,
 *     failing_since?: string|null,
 *     created_at: string,
 *     updated_at?: string,
 *     secret?: string,
 * }
 * @phpstan-type WebhookDelivery array{
 *     delivery_id: string,
 *     webhook_id?: string,
 *     event_id?: string,
 *     event?: string,
 *     status: 'pending'|'delivered'|'failed',
 *     attempts?: int,
 *     response?: int,
 *     problem?: ''|'status'|'redirect'|'timeout'|'dns'|'certificate'|'connection'|'address'|'secret'|'off',
 *     next_at?: string|null,
 *     last_at?: string|null,
 *     created_at: string,
 *     payload?: array<string, mixed>,
 * }
 * @phpstan-type BillingProfileFields array{
 *     company: string,
 *     country: string,
 *     tax_id: string,
 *     phone: string,
 *     segment?: ''|'shop'|'marketplace'|'payments'|'services'|'accounting'|'other',
 *     customers?: ''|'1-100'|'101-1000'|'1001-10000'|'10001+',
 * }
 * @phpstan-type BillingProfile array{
 *     profile?: BillingProfileFields,
 *     complete?: bool,
 * }
 * @phpstan-type BookImport array{
 *     imported?: int,
 *     skipped?: int,
 *     rejected?: list<RejectedLine>,
 * }
 * @phpstan-type Ledger array{
 *     ledger_id: string,
 *     name: string,
 *     created_at: string,
 *     meta_data?: array<string, mixed>|null,
 * }
 * @phpstan-type CreateLedger array{
 *     name: string,
 *     meta_data?: array<string, mixed>,
 * }
 * @phpstan-type UpdateLedger array{
 *     name?: string,
 * }
 * @phpstan-type Balance array{
 *     balance_id: string,
 *     ledger_id?: string,
 *     identity_id?: string,
 *     indicator?: string|null,
 *     currency: string,
 *     balance: int|numeric-string,
 *     credit_balance?: int|numeric-string,
 *     debit_balance?: int|numeric-string,
 *     inflight_balance?: int|numeric-string,
 *     inflight_credit_balance?: int|numeric-string,
 *     inflight_debit_balance?: int|numeric-string,
 *     queued_debit_balance?: int|numeric-string,
 *     queued_credit_balance?: int|numeric-string,
 *     version?: int,
 *     created_at: string,
 *     inflight_expires_at?: string,
 *     track_fund_lineage?: bool,
 *     allocation_strategy?: string|null,
 *     meta_data?: array<string, mixed>|null,
 * }
 * @phpstan-type CreateBalance array{
 *     ledger_id: string,
 *     identity_id?: string,
 *     currency: string,
 *     precision: int,
 *     indicator?: string,
 *     track_fund_lineage?: bool,
 *     allocation_strategy?: string,
 *     meta_data?: array<string, mixed>,
 * }
 * @phpstan-type UpdateBalanceIdentity array{
 *     identity_id: string,
 * }
 * @phpstan-type Distribution array{
 *     identifier?: string,
 *     distribution?: string,
 *     precise_distribution?: string,
 *     transaction_id?: string,
 * }
 * @phpstan-type Transaction array{
 *     transaction_id: string,
 *     parent_transaction?: string,
 *     amount: int|float,
 *     amount_string?: string,
 *     precise_amount?: int|numeric-string,
 *     precision: int,
 *     status: 'QUEUED'|'APPLIED'|'VOID'|'REJECTED'|'INFLIGHT'|'COMMIT'|'SCHEDULED',
 *     source?: string,
 *     destination?: string,
 *     sources?: list<Distribution>,
 *     destinations?: list<Distribution>,
 *     reference?: string,
 *     currency: string,
 *     description?: string,
 *     hash?: string,
 *     allow_overdraft?: bool,
 *     inflight?: bool,
 *     skip_queue?: bool,
 *     atomic?: bool,
 *     created_at: string,
 *     effective_date?: string|null,
 *     scheduled_for?: string,
 *     inflight_expiry_date?: string,
 *     inflight_commit_date?: string,
 *     meta_data?: array<string, mixed>|null,
 * }
 * @phpstan-type RecordTransaction array{
 *     amount?: int|float,
 *     precise_amount?: int|numeric-string,
 *     precision: int,
 *     currency: string,
 *     reference: string,
 *     source?: string,
 *     destination?: string,
 *     sources?: list<Distribution>,
 *     destinations?: list<Distribution>,
 *     allow_overdraft?: bool,
 *     overdraft_limit?: int|float,
 *     inflight?: bool,
 *     skip_queue?: bool,
 *     atomic?: bool,
 *     dry_run?: bool,
 *     description: string,
 *     scheduled_for?: string,
 *     inflight_expiry_date?: string,
 *     inflight_commit_date?: string,
 *     effective_date?: string,
 *     meta_data?: array<string, mixed>,
 * }
 * @phpstan-type BulkTransactionRequest array{
 *     transactions: list<RecordTransaction>,
 *     inflight?: bool,
 *     atomic?: bool,
 *     run_async?: bool,
 *     skip_queue?: bool,
 *     dry_run?: bool,
 * }
 * @phpstan-type BulkTransactionResult array{
 *     batch_id: string,
 *     status: string,
 *     transaction_count?: int,
 *     error?: string,
 * }
 * @phpstan-type InflightUpdate array{
 *     status: 'commit'|'void',
 *     amount?: int|float,
 *     precise_amount?: int,
 *     skip_queue?: bool,
 *     reference?: string,
 *     dry_run?: bool,
 * }
 * @phpstan-type BulkInflightCommitItem array{
 *     transaction_id?: string,
 *     amount?: int|float,
 *     precise_amount?: int,
 * }
 * @phpstan-type BulkInflightCommitRequest array{
 *     transactions?: list<BulkInflightCommitItem>,
 *     skip_queue?: bool,
 *     dry_run?: bool,
 * }
 * @phpstan-type BulkInflightVoidRequest array{
 *     transaction_ids?: list<string>,
 *     skip_queue?: bool,
 *     dry_run?: bool,
 * }
 * @phpstan-type WorkflowNode array{
 *     id: string,
 *     type: 'trigger'|'action'|'condition'|'parallel'|'delay',
 *     name?: string,
 *     activity?: string,
 *     compensate?: string,
 *     condition?: string,
 *     duration?: int,
 *     retry?: array<string, mixed>,
 *     config?: array<string, mixed>,
 *     position?: array<string, mixed>,
 * }
 * @phpstan-type WorkflowEdge array{
 *     from: string,
 *     to: string,
 *     condition?: string,
 *     label?: string,
 * }
 * @phpstan-type WorkflowDefinition array{
 *     workflow_id: string,
 *     name: string,
 *     version?: int,
 *     status: 'draft'|'active'|'archived',
 *     nodes?: list<WorkflowNode>,
 *     edges?: list<WorkflowEdge>,
 *     created_at: string,
 * }
 * @phpstan-type CreateWorkflow array{
 *     name: string,
 *     nodes: list<WorkflowNode>,
 *     edges: list<WorkflowEdge>,
 * }
 * @phpstan-type UpdateWorkflow array{
 *     name?: string,
 *     nodes?: list<WorkflowNode>,
 *     edges?: list<WorkflowEdge>,
 * }
 * @phpstan-type StartWorkflowRun array{
 *     input?: array<string, mixed>,
 *     execute?: 'inline'|'async',
 * }
 * @phpstan-type WorkflowRun array{
 *     run_id: string,
 *     workflow_id?: string,
 *     version?: int,
 *     status: 'pending'|'running'|'completed'|'failed'|'compensating'|'compensated'|'cancelled',
 *     current_node?: string,
 *     error?: string,
 *     input?: array<string, mixed>,
 *     context?: array<string, mixed>,
 *     created_at: string,
 *     finished_at?: string|null,
 * }
 * @phpstan-type WorkflowStep array{
 *     node_id: string,
 *     attempt?: int,
 *     status: 'running'|'succeeded'|'failed'|'compensated',
 *     output?: array<string, mixed>,
 *     error?: string,
 *     idempotency_key?: string,
 *     started_at?: string,
 *     finished_at?: string|null,
 * }
 * @phpstan-type Identity array{
 *     identity_id: string,
 *     identity_type?: string,
 *     first_name?: string,
 *     last_name?: string,
 *     other_names?: string,
 *     gender?: string,
 *     dob?: string,
 *     email_address?: string,
 *     phone_number?: string,
 *     nationality?: string,
 *     organization_name?: string,
 *     category?: string,
 *     street?: string,
 *     country?: string,
 *     state?: string,
 *     post_code?: string,
 *     city?: string,
 *     created_at: string,
 *     meta_data?: array<string, mixed>|null,
 * }
 * @phpstan-type CreateIdentity array{
 *     identity_type?: string,
 *     first_name?: string,
 *     last_name?: string,
 *     other_names?: string,
 *     gender?: string,
 *     dob?: string,
 *     email_address?: string,
 *     phone_number?: string,
 *     nationality?: string,
 *     organization_name?: string,
 *     category?: string,
 *     street?: string,
 *     country?: string,
 *     state?: string,
 *     post_code?: string,
 *     city?: string,
 *     meta_data?: array<string, mixed>,
 * }
 * @phpstan-type TokenizeRequest array{
 *     fields: list<string>,
 * }
 * @phpstan-type DetokenizeRequest array{
 *     fields: list<string>,
 * }
 * @phpstan-type Account array{
 *     account_id: string,
 *     bank_name?: string,
 *     number?: string,
 *     currency: string,
 *     identity_id?: string,
 *     ledger_id?: string,
 *     balance_id?: string,
 *     created_at: string,
 *     meta_data?: array<string, mixed>|null,
 * }
 * @phpstan-type CreateAccount array{
 *     bank_name: string,
 *     number: string,
 *     currency: string,
 *     identity_id?: string,
 *     ledger_id?: string,
 *     balance_id?: string,
 *     meta_data?: array<string, mixed>,
 * }
 * @phpstan-type BalanceMonitor array{
 *     monitor_id: string,
 *     balance_id?: string,
 *     description?: string,
 *     created_at: string,
 *     condition?: MonitorCondition,
 *     trigger?: string,
 *     condition_state?: bool|null,
 * }
 * @phpstan-type MonitorCondition array{
 *     precision?: int,
 *     field?: string,
 *     operator?: '>'|'<'|'>='|'<='|'='|'!='|'==',
 *     value?: int|float,
 *     precise_value?: int,
 * }
 * @phpstan-type CreateBalanceMonitor array{
 *     balance_id: string,
 *     condition: MonitorCondition,
 *     call_back_url?: string,
 *     description?: string,
 *     trigger?: string,
 * }
 * @phpstan-type APIKey array{
 *     api_key_id: string,
 *     name: string,
 *     owner?: string,
 *     scopes?: list<string>,
 *     expires_at?: string,
 *     created_at: string,
 *     last_used_at?: string|null,
 * }
 * @phpstan-type CreateAPIKeyRequest array{
 *     name: string,
 *     scopes: list<string>,
 *     owner: string,
 *     expires_at: string,
 * }
 * @phpstan-type Hook array{
 *     id?: string,
 *     name: string,
 *     url: string,
 *     type: 'PRE_TRANSACTION'|'POST_TRANSACTION',
 *     active?: bool,
 *     timeout?: int,
 *     retry_count?: int,
 *     created_at?: string,
 *     last_run?: string,
 *     last_success?: bool,
 * }
 * @phpstan-type SourceConfig array{
 *     url?: string,
 *     method?: string,
 *     headers?: array<string, mixed>,
 *     records_path?: string,
 *     field_map?: array<string, mixed>,
 *     amount_format?: 'plain'|'br'|'us'|'minor',
 *     outgoing?: list<string>,
 *     pages?: SourcePages,
 *     period?: SourcePeriod,
 *     timeout_sec?: int,
 *     window_days?: int,
 *     allowed_hosts?: list<string>,
 *     balance_id?: string,
 * }
 * @phpstan-type SourcePages array{
 *     by: 'page'|'offset'|'cursor'|'last_id'|'link',
 *     param?: string,
 *     start?: int,
 *     size_param?: string,
 *     size?: int,
 *     next?: string,
 * }
 * @phpstan-type SourcePeriod array{
 *     from: string,
 *     to?: string,
 *     format?: 'date'|'br'|'datetime'|'unix'|'unix_ms',
 * }
 * @phpstan-type SourcePreviewRequest array{
 *     source_id?: string,
 *     config: SourceConfig,
 *     currency?: string,
 *     precision?: int,
 *     detect?: bool,
 * }
 * @phpstan-type SourcePreview array{
 *     config?: SourceConfig,
 *     lists?: list<PreviewList>,
 *     fields?: list<PreviewField>,
 *     count?: int,
 *     records?: list<StatementLine>,
 *     rejected_count?: int,
 *     rejected?: list<RejectedLine>,
 *     ask_cents?: bool,
 *     repeated_ids?: int,
 *     second_page?: int|null,
 *     second_page_problem?: 'same'|'missing'|'refused',
 *     may_have_more?: bool,
 *     total?: int,
 * }
 * @phpstan-type PreviewList array{
 *     path?: string,
 *     count?: int,
 * }
 * @phpstan-type PreviewField array{
 *     path?: string,
 *     sample?: string,
 *     values?: list<string>,
 *     repeats?: bool,
 * }
 * @phpstan-type Source array{
 *     source_id: string,
 *     name: string,
 *     kind: 'file'|'http'|'push'|'abacatepay'|'stripe'|'mercadopago'|'pagarme'|'asaas',
 *     config?: SourceConfig,
 *     currency: string,
 *     precision: int,
 *     active?: bool,
 *     created_at: string,
 *     updated_at?: string,
 * }
 * @phpstan-type SourceRequest array{
 *     name: string,
 *     kind: 'file'|'http'|'push'|'abacatepay'|'stripe'|'mercadopago'|'pagarme'|'asaas',
 *     config?: SourceConfig,
 *     currency: string,
 *     precision: int,
 *     active?: bool,
 * }
 * @phpstan-type ConnectProviderRequest array{
 *     token: string,
 *     name?: string,
 *     currency?: string,
 *     balance_id?: string,
 * }
 * @phpstan-type ConnectProviderResponse array{
 *     source: Source,
 *     first_pull?: array<string, mixed>|null,
 * }
 * @phpstan-type Ingest array{
 *     ingest_id: string,
 *     source_id?: string,
 *     status: 'pending'|'running'|'completed'|'failed',
 *     window_start?: string|null,
 *     window_end?: string|null,
 *     record_count?: int,
 *     skipped_count?: int,
 *     error?: string,
 *     created_at: string,
 *     finished_at?: string|null,
 *     rejected_count?: int,
 *     rejected?: list<RejectedLine>,
 * }
 * @phpstan-type RejectedLine array{
 *     row?: int,
 *     reason?: string,
 * }
 * @phpstan-type StatementLine array{
 *     record_id: string,
 *     ingest_id?: string,
 *     source_id?: string,
 *     external_id?: string,
 *     reference?: string,
 *     amount: string,
 *     amount_minor?: string,
 *     precision: int,
 *     currency: string,
 *     description?: string,
 *     occurred_at?: string,
 * }
 * @phpstan-type Run array{
 *     run_id: string,
 *     source_id?: string,
 *     ingest_id?: string,
 *     status: string,
 *     config?: array<string, mixed>,
 *     matched?: int,
 *     review?: int,
 *     ambiguous?: int,
 *     unmatched?: int,
 *     record_count?: int,
 *     candidate_count?: int,
 *     error?: string,
 *     created_at: string,
 *     finished_at?: string|null,
 * }
 * @phpstan-type RunRequest array{
 *     ingest_id?: string,
 *     tolerance?: string,
 *     window_sec?: int,
 *     min_score?: int,
 *     auto_score?: int,
 *     allow_groups?: bool,
 *     max_group_size?: int,
 *     require_reference?: bool,
 * }
 * @phpstan-type Signal array{
 *     name: 'reference'|'amount'|'date'|'description'|'group'|'only'|'ambiguity',
 *     points?: int,
 *     detail?: string,
 * }
 * @phpstan-type Pair array{
 *     pair_id: string,
 *     run_id?: string,
 *     source_id?: string,
 *     record_id?: string,
 *     external_id?: string,
 *     internal_ids?: list<string>,
 *     ledger_entries?: list<LedgerEntry>,
 *     score?: int,
 *     status: 'matched'|'review'|'ambiguous'|'confirmed'|'rejected',
 *     signals?: list<Signal>,
 *     amount_diff?: string,
 *     time_diff_sec?: int,
 *     grouped?: bool,
 *     reviewed_by?: string,
 *     reviewed_by_key?: string,
 *     reviewed_at?: string|null,
 *     created_at: string,
 * }
 * @phpstan-type Payment array{
 *     currency: string,
 *     gross?: string,
 *     fee?: string,
 *     refunded?: string,
 *     disputed?: string,
 *     other?: string,
 *     net?: string,
 *     source_id?: string,
 *     provider?: string,
 *     payment_id?: string,
 *     reference?: string,
 *     description?: string,
 *     method?: string,
 *     status: 'paid'|'partially_refunded'|'refunded'|'disputed'|'charges_only'|'pending'|'overdue'|'receivable'|'failed',
 *     open?: string,
 *     due_at?: string|null,
 *     as_of?: string|null,
 *     occurred_at?: string,
 *     updated_at?: string,
 *     book?: 'recorded'|'review'|'missing'|'unchecked',
 *     movements?: list<PaymentMovement>,
 * }
 * @phpstan-type PaymentMovement array{
 *     record_id: string,
 *     movement?: 'payment'|'fee'|'refund'|'dispute'|'payout'|'other',
 *     description?: string,
 *     amount: string,
 *     occurred_at?: string,
 *     book?: 'recorded'|'review'|'missing'|'unchecked',
 *     internal_ids?: list<string>,
 *     ledger_entries?: list<LedgerEntry>,
 * }
 * @phpstan-type PaymentTotal array{
 *     currency: string,
 *     gross?: string,
 *     fee?: string,
 *     refunded?: string,
 *     disputed?: string,
 *     other?: string,
 *     net?: string,
 *     count?: int,
 *     pending?: string,
 *     overdue?: string,
 *     receivable?: string,
 * }
 * @phpstan-type OpenPayment array{
 *     payment_id: string,
 *     status: 'pending'|'overdue'|'receivable'|'failed',
 *     amount: string,
 *     reference?: string,
 *     description?: string,
 *     method?: string,
 *     created_at: string,
 *     due_at?: string,
 * }
 * @phpstan-type LedgerEntry array{
 *     internal_id: string,
 *     external_id?: string,
 *     reference?: string,
 *     description?: string,
 *     occurred_at?: string,
 * }
 * @phpstan-type ReviewRequest array{
 *     decision: 'confirmed'|'rejected',
 *     reviewer?: string,
 * }
 * @phpstan-type Finding array{
 *     exception_id: string,
 *     run_id?: string,
 *     source_id?: string,
 *     kind: 'missing_in_ledger'|'orphan_in_ledger'|'ambiguous_match'|'amount_mismatch'|'date_mismatch',
 *     severity?: 'high'|'medium'|'low',
 *     record_id?: string,
 *     external_id?: string,
 *     internal_ids?: list<string>,
 *     ledger_entries?: list<LedgerEntry>,
 *     amount: string,
 *     amount_minor?: string,
 *     currency: string,
 *     precision: int,
 *     occurred_at?: string,
 *     explanation?: string,
 *     suggestion?: string,
 *     status: 'open'|'resolved'|'ignored',
 *     resolution?: string,
 *     resolved_by?: string,
 *     resolved_by_key?: string,
 *     resolved_at?: string|null,
 *     created_at: string,
 * }
 * @phpstan-type CaseRow array{
 *     id?: string,
 *     external_id?: string,
 *     reference?: string,
 *     description?: string,
 *     occurred_at?: string,
 *     amount: string,
 *     currency: string,
 * }
 * @phpstan-type Case array{
 *     case_id: string,
 *     run_id?: string,
 *     kind: 'amount_differs'|'repeated_in_statement'|'repeated_in_ledger'|'not_in_statement'|'not_in_ledger'|'ambiguous'|'dates_apart',
 *     status: 'open'|'decided',
 *     severity?: 'high'|'medium'|'low',
 *     title?: string,
 *     explanation?: string,
 *     suggestion?: string,
 *     statement?: list<CaseRow>,
 *     statement_count?: int,
 *     ledger?: list<CaseRow>,
 *     ledger_count?: int,
 *     exception_ids?: list<string>,
 *     unrecorded?: string,
 *     unconfirmed?: string,
 *     currency: string,
 *     money_in?: bool,
 *     causes?: list<CaseCause>,
 *     decision?: array<string, mixed>,
 *     created_at: string,
 * }
 * @phpstan-type CaseCause array{
 *     kind: 'fee'|'refund'|'returned'|'paid_together'|'fee_withheld'|'typing_error'|'opposite_direction'|'installment'|'still_to_come',
 *     certainty?: 'proved'|'likely',
 *     title?: string,
 *     explanation?: string,
 *     suggestion?: string,
 *     statement?: list<CaseRow>,
 *     statement_count?: int,
 *     ledger?: list<CaseRow>,
 *     ledger_count?: int,
 *     exception_ids?: list<string>,
 * }
 * @phpstan-type CaseSummary array{
 *     run_id: string,
 *     open?: int,
 *     decided?: int,
 *     explained?: int,
 *     totals?: list<array<string, mixed>>,
 *     offsetting?: bool,
 * }
 * @phpstan-type ResolveFindingRequest array{
 *     status: 'resolved'|'ignored',
 *     resolution: string,
 *     reviewer?: string,
 * }
 * @phpstan-type ResolveFindingsRequest array{
 *     status: 'resolved'|'ignored',
 *     resolution: string,
 *     reviewer?: string,
 *     exception_ids: list<string>,
 * }
 * @phpstan-type ResolveFindingsResult array{
 *     run_id: string,
 *     status: 'resolved'|'ignored',
 *     requested?: int,
 *     changed?: int,
 *     skipped?: int,
 *     resolved_by?: string,
 *     resolved_by_key?: string,
 *     resolved_at?: string,
 * }
 * @phpstan-type FindingSummary array{
 *     open?: int,
 *     by_severity?: array<string, mixed>,
 * }
 * @phpstan-type AdjustmentRule array{
 *     rule_id: string,
 *     name: string,
 *     source_id?: string,
 *     kind: string,
 *     ledger_account?: string,
 *     offset_account?: string,
 *     memo?: string,
 *     max_amount?: string,
 *     approvers?: list<string>,
 *     active?: bool,
 *     created_at: string,
 *     updated_at?: string,
 * }
 * @phpstan-type AdjustmentRuleRequest array{
 *     name: string,
 *     source_id?: string,
 *     kind: string,
 *     ledger_account: string,
 *     offset_account: string,
 *     memo?: string,
 *     max_amount: string,
 *     approvers: list<string>,
 *     active?: bool,
 * }
 * @phpstan-type PrepareAdjustmentRequest array{
 *     rule_id?: string,
 * }
 * @phpstan-type ApproveAdjustmentRequest array{
 *     approver: string,
 * }
 * @phpstan-type RejectAdjustmentRequest array{
 *     reviewer: string,
 *     reason: string,
 * }
 * @phpstan-type AdjustmentLine array{
 *     account?: string,
 *     amount: string,
 *     amount_minor?: string,
 * }
 * @phpstan-type AdjustmentDraft array{
 *     adjustment_id: string,
 *     exception_id?: string,
 *     run_id?: string,
 *     source_id?: string,
 *     rule_id?: string,
 *     kind: string,
 *     currency: string,
 *     precision: int,
 *     ledger_account?: string,
 *     amount: string,
 *     amount_minor?: string,
 *     lines?: list<AdjustmentLine>,
 *     memo?: string,
 *     posting_date?: string,
 *     status: string,
 *     prepared_at?: string,
 *     approved_by?: string,
 *     approved_at?: string|null,
 *     rejection?: string,
 *     rejected_by?: string,
 *     rejected_at?: string|null,
 * }
 * @phpstan-type Close array{
 *     close_id: string,
 *     run_id?: string,
 *     source_id?: string,
 *     currency: string,
 *     precision: int,
 *     period_start?: string,
 *     period_end?: string,
 *     statement_total?: string,
 *     ledger_total?: string,
 *     difference?: string,
 *     adjustment_total?: string,
 *     residual?: string,
 *     balanced?: bool,
 *     matched?: int,
 *     auto_matched?: int,
 *     review?: int,
 *     ambiguous?: int,
 *     unmatched?: int,
 *     exceptions_total?: int,
 *     exceptions_open?: int,
 *     exceptions_high?: int,
 *     exceptions_medium?: int,
 *     exceptions_low?: int,
 *     adjustments_draft?: int,
 *     adjustments_approved?: int,
 *     adjustments_rejected?: int,
 *     open_exception_ids?: list<string>,
 *     approved_adjustment_ids?: list<string>,
 *     note?: string,
 *     closed_by?: string,
 *     closed_by_key?: string,
 *     closed_at?: string,
 *     status: string,
 * }
 * @phpstan-type CloseRequest array{
 *     closed_by: string,
 *     note?: string,
 * }
 * @phpstan-type QueryFilter array{
 *     field: string,
 *     operator: 'eq'|'ne'|'gt'|'gte'|'lt'|'lte'|'in'|'between'|'like'|'ilike'|'isnull'|'isnotnull',
 *     value?: array<string, mixed>,
 *     values?: list<string>,
 * }
 * @phpstan-type FilterRequest array{
 *     filters?: list<QueryFilter>,
 *     logical_operator?: 'and'|'or',
 *     limit?: int,
 *     offset?: int,
 *     sort_by?: string,
 *     sort_order?: 'asc'|'desc',
 *     include_count?: bool,
 * }
 * @phpstan-type FilterResponse array{
 *     data?: array<string, mixed>,
 *     total_count?: int|null,
 * }
 * @phpstan-type SearchRequest array{
 *     q?: string,
 *     query_by?: string,
 *     filter_by?: string,
 *     sort_by?: string,
 *     facet_by?: string,
 *     max_facet_values?: int,
 *     per_page?: int,
 *     page?: int,
 *     prefix?: bool,
 *     num_typos?: int,
 * }
 * @phpstan-type SearchResponse array{
 *     found?: int,
 *     out_of?: int,
 *     page?: int,
 *     search_time_ms?: int,
 *     hits?: list<array<string, mixed>>,
 * }
 * @phpstan-type MultiSearchRequest array{
 *     searches: list<SearchRequest>,
 * }
 * @phpstan-type MultiSearchResponse array{
 *     results?: list<SearchResponse>,
 * }
 * @phpstan-type MetadataRequest array{
 *     meta_data: array<string, mixed>,
 * }
 * @phpstan-type MetadataResponse array{
 *     meta_data?: array<string, mixed>,
 * }
 */
interface Types
{
}

/**
 * The ledgers group of operations.
 *
 * @phpstan-import-type CreateLedger from Types
 *
 * @phpstan-import-type FilterRequest from Types
 *
 * @phpstan-import-type FilterResponse from Types
 *
 * @phpstan-import-type Ledger from Types
 *
 * @phpstan-import-type UpdateLedger from Types
 */
class Ledgers
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Get All Ledgers. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`.
     *
     * @param array<string, mixed> $query limit, offset, logical_operator, and filters by field_operator, as in status_eq or created_at_gte
     * @return list<Ledger>
     */
    public function list(array $query = []): array
    {
        return $this->api->call('GET', '/ledgers', query: $query) ?? [];
    }

    /**
     * The same as list, one after the other, page after page.
     *
     * @param array<string, mixed> $query limit, offset, logical_operator, and filters by field_operator, as in status_eq or created_at_gte
     * @return \Generator<int, Ledger>
     */
    public function listAll(array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->list($page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }

    /**
     * Create Ledger. The ledger belongs to the account of the key, and only its keys see it. An account may have up to 100; `LGR_ACCOUNT_LIMIT` after that.
     *
     * @param CreateLedger $body
     * @return Ledger
     */
    public function create(array $body): array
    {
        return $this->api->call('POST', '/ledgers', body: $body) ?? [];
    }

    /**
     * Get Ledger.
     *
     * @return Ledger
     */
    public function get(string $id): array
    {
        return $this->api->call('GET', '/ledgers/' . Caller::seg($id)) ?? [];
    }

    /**
     * Update Ledger.
     *
     * @param UpdateLedger $body
     * @return Ledger
     */
    public function rename(string $id, array $body): array
    {
        return $this->api->call('PUT', '/ledgers/' . Caller::seg($id), body: $body) ?? [];
    }

    /**
     * Filter Ledgers.
     *
     * @param FilterRequest $body
     * @return FilterResponse
     */
    public function search(array $body): array
    {
        return $this->api->call('POST', '/ledgers/filter', body: $body) ?? [];
    }
}

/**
 * The balances group of operations.
 *
 * @phpstan-import-type Balance from Types
 *
 * @phpstan-import-type CreateBalance from Types
 *
 * @phpstan-import-type FilterRequest from Types
 *
 * @phpstan-import-type FilterResponse from Types
 *
 * @phpstan-import-type UpdateBalanceIdentity from Types
 */
class Balances
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Get Balances. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`.
     *
     * @param array<string, mixed> $query limit, offset, logical_operator, and filters by field_operator, as in status_eq or created_at_gte
     * @return list<Balance>
     */
    public function list(array $query = []): array
    {
        return $this->api->call('GET', '/balances', query: $query) ?? [];
    }

    /**
     * The same as list, one after the other, page after page.
     *
     * @param array<string, mixed> $query limit, offset, logical_operator, and filters by field_operator, as in status_eq or created_at_gte
     * @return \Generator<int, Balance>
     */
    public function listAll(array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->list($page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }

    /**
     * Create Balance. The ledger and the identity must belong to the account of the key. An account's `indicator` is its own, so two accounts may both have `@caixa`. `track_fund_lineage` is not available to accounts created by sign-up.
     *
     * @param CreateBalance $body
     * @return Balance
     */
    public function create(array $body): array
    {
        return $this->api->call('POST', '/balances', body: $body) ?? [];
    }

    /**
     * Get Balance.
     *
     * @param array{
     *     include?: list<string>,
     *     with_queued?: bool,
     * } $query
     * @return Balance
     */
    public function get(string $id, array $query = []): array
    {
        return $this->api->call('GET', '/balances/' . Caller::seg($id), query: $query) ?? [];
    }

    /**
     * Get Balance By Indicator. Finds the balance among those of the account of the key.
     *
     * @return Balance
     */
    public function byName(string $indicator, string $currency): array
    {
        return $this->api->call('GET', '/balances/indicator/' . Caller::seg($indicator) . '/currency/' . Caller::seg($currency)) ?? [];
    }

    /**
     * Get Balance At Time.
     *
     * @param array{
     *     timestamp?: string,
     *     from_source?: string,
     * } $query
     * @return Balance
     */
    public function at(string $id, array $query = []): array
    {
        return $this->api->call('GET', '/balances/' . Caller::seg($id) . '/at', query: $query) ?? [];
    }

    /**
     * Filter Balances.
     *
     * @param FilterRequest $body
     * @return FilterResponse
     */
    public function search(array $body): array
    {
        return $this->api->call('POST', '/balances/filter', body: $body) ?? [];
    }

    /**
     * Update Balance Identity.
     *
     * @param UpdateBalanceIdentity $body
     * @return Balance
     */
    public function setIdentity(string $id, array $body): array
    {
        return $this->api->call('PUT', '/balances/' . Caller::seg($id) . '/identity', body: $body) ?? [];
    }

    /**
     * Get Balance Lineage.
     *
     * @return array<string, mixed>
     */
    public function lineage(string $id): array
    {
        return $this->api->call('GET', '/balances/' . Caller::seg($id) . '/lineage') ?? [];
    }

    /**
     * Take Balance Snapshots.
     *
     * @param array<string, mixed> $body
     * @param array{
     *     batch_size?: int,
     * } $query
     * @return array<string, mixed>
     */
    public function snapshot(array $body = [], array $query = []): array
    {
        return $this->api->call('POST', '/balances-snapshots', body: $body, query: $query) ?? [];
    }
}

/**
 * The transactions group of operations.
 *
 * @phpstan-import-type BulkInflightCommitRequest from Types
 *
 * @phpstan-import-type BulkInflightVoidRequest from Types
 *
 * @phpstan-import-type BulkTransactionRequest from Types
 *
 * @phpstan-import-type BulkTransactionResult from Types
 *
 * @phpstan-import-type FilterRequest from Types
 *
 * @phpstan-import-type FilterResponse from Types
 *
 * @phpstan-import-type InflightUpdate from Types
 *
 * @phpstan-import-type RecordTransaction from Types
 *
 * @phpstan-import-type Transaction from Types
 */
class Transactions
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Get All Transactions. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`.
     *
     * @param array<string, mixed> $query limit, offset, logical_operator, and filters by field_operator, as in status_eq or created_at_gte
     * @return list<Transaction>
     */
    public function list(array $query = []): array
    {
        return $this->api->call('GET', '/transactions', query: $query) ?? [];
    }

    /**
     * The same as list, one after the other, page after page.
     *
     * @param array<string, mixed> $query limit, offset, logical_operator, and filters by field_operator, as in status_eq or created_at_gte
     * @return \Generator<int, Transaction>
     */
    public function listAll(array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->list($page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }

    /**
     * Queue Transaction.
     *
     * @param RecordTransaction $body
     * @return Transaction
     */
    public function create(array $body): array
    {
        return $this->api->call('POST', '/transactions', body: $body) ?? [];
    }

    /**
     * Get Transaction.
     *
     * @return Transaction
     */
    public function get(string $id): array
    {
        return $this->api->call('GET', '/transactions/' . Caller::seg($id)) ?? [];
    }

    /**
     * Get Transaction By Ref.
     *
     * @return Transaction
     */
    public function byReference(string $reference): array
    {
        return $this->api->call('GET', '/transactions/reference/' . Caller::seg($reference)) ?? [];
    }

    /**
     * Filter Transactions.
     *
     * @param FilterRequest $body
     * @return FilterResponse
     */
    public function search(array $body): array
    {
        return $this->api->call('POST', '/transactions/filter', body: $body) ?? [];
    }

    /**
     * Refund Transaction.
     *
     * @param array<string, mixed> $body
     * @return Transaction
     */
    public function refund(string $id, array $body = []): array
    {
        return $this->api->call('POST', '/refund-transaction/' . Caller::seg($id), body: $body) ?? [];
    }

    /**
     * Update Inflight Status.
     *
     * @param InflightUpdate $body
     * @return Transaction
     */
    public function settle(string $txID, array $body): array
    {
        return $this->api->call('PUT', '/transactions/inflight/' . Caller::seg($txID), body: $body) ?? [];
    }

    /**
     * Create Bulk Transactions.
     *
     * @param BulkTransactionRequest $body
     * @return BulkTransactionResult
     */
    public function createMany(array $body): array
    {
        return $this->api->call('POST', '/transactions/bulk', body: $body) ?? [];
    }

    /**
     * Bulk Commit Inflight.
     *
     * @param BulkInflightCommitRequest $body
     * @return array<string, mixed>
     */
    public function commitMany(array $body): array
    {
        return $this->api->call('POST', '/transactions/inflight/bulk/commit', body: $body) ?? [];
    }

    /**
     * Bulk Void Inflight.
     *
     * @param BulkInflightVoidRequest $body
     * @return array<string, mixed>
     */
    public function voidMany(array $body): array
    {
        return $this->api->call('POST', '/transactions/inflight/bulk/void', body: $body) ?? [];
    }

    /**
     * Get Transaction Lineage.
     *
     * @return array<string, mixed>
     */
    public function lineage(string $id): array
    {
        return $this->api->call('GET', '/transactions/' . Caller::seg($id) . '/lineage') ?? [];
    }

    /**
     * Recover Queued Transactions.
     *
     * @param array<string, mixed> $body
     * @param array{
     *     threshold?: string,
     * } $query
     * @return array<string, mixed>
     */
    public function recover(array $body = [], array $query = []): array
    {
        return $this->api->call('POST', '/transactions/recover', body: $body, query: $query) ?? [];
    }
}

/**
 * The identities group of operations.
 *
 * @phpstan-import-type CreateIdentity from Types
 *
 * @phpstan-import-type DetokenizeRequest from Types
 *
 * @phpstan-import-type FilterRequest from Types
 *
 * @phpstan-import-type FilterResponse from Types
 *
 * @phpstan-import-type Identity from Types
 *
 * @phpstan-import-type TokenizeRequest from Types
 */
class Identities
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Get All Identities. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`.
     *
     * @param array<string, mixed> $query limit, offset, logical_operator, and filters by field_operator, as in status_eq or created_at_gte
     * @return list<Identity>
     */
    public function list(array $query = []): array
    {
        return $this->api->call('GET', '/identities', query: $query) ?? [];
    }

    /**
     * The same as list, one after the other, page after page.
     *
     * @param array<string, mixed> $query limit, offset, logical_operator, and filters by field_operator, as in status_eq or created_at_gte
     * @return \Generator<int, Identity>
     */
    public function listAll(array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->list($page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }

    /**
     * Create Identity. The identity belongs to the account of the key, and only its keys see it.
     *
     * @param CreateIdentity $body
     * @return Identity
     */
    public function create(array $body): array
    {
        return $this->api->call('POST', '/identities', body: $body) ?? [];
    }

    /**
     * Get Identity.
     *
     * @return Identity
     */
    public function get(string $id): array
    {
        return $this->api->call('GET', '/identities/' . Caller::seg($id)) ?? [];
    }

    /**
     * Update Identity.
     *
     * @param CreateIdentity $body
     * @return Identity
     */
    public function update(string $id, array $body): array
    {
        return $this->api->call('PUT', '/identities/' . Caller::seg($id), body: $body) ?? [];
    }

    /**
     * Delete Identity.
     *
     * @return array<string, mixed>
     */
    public function delete(string $id): array
    {
        return $this->api->call('DELETE', '/identities/' . Caller::seg($id)) ?? [];
    }

    /**
     * Filter Identities.
     *
     * @param FilterRequest $body
     * @return FilterResponse
     */
    public function search(array $body): array
    {
        return $this->api->call('POST', '/identities/filter', body: $body) ?? [];
    }

    /**
     * Get Tokenized Fields.
     *
     * @return list<string>
     */
    public function protectedFields(string $id): array
    {
        return $this->api->call('GET', '/identities/' . Caller::seg($id) . '/tokenized-fields') ?? [];
    }

    /**
     * Tokenize Identity.
     *
     * @param TokenizeRequest $body
     * @return array<string, mixed>
     */
    public function protect(string $id, array $body): array
    {
        return $this->api->call('POST', '/identities/' . Caller::seg($id) . '/tokenize', body: $body) ?? [];
    }

    /**
     * Tokenize Identity Field.
     *
     * @param array<string, mixed> $body
     * @return array<string, mixed>
     */
    public function protectField(string $id, string $field, array $body = []): array
    {
        return $this->api->call('POST', '/identities/' . Caller::seg($id) . '/tokenize/' . Caller::seg($field), body: $body) ?? [];
    }

    /**
     * Detokenize Identity. Needs an API key of the operator. A console session is refused, even an owner's.
     *
     * @param DetokenizeRequest $body
     * @return array<string, mixed>
     */
    public function reveal(string $id, array $body): array
    {
        return $this->api->call('POST', '/identities/' . Caller::seg($id) . '/detokenize', body: $body) ?? [];
    }

    /**
     * Detokenize Identity Field. Needs an API key of the operator. A console session is refused, even an owner's.
     *
     * @return array<string, mixed>
     */
    public function revealField(string $id, string $field): array
    {
        return $this->api->call('GET', '/identities/' . Caller::seg($id) . '/detokenize/' . Caller::seg($field)) ?? [];
    }
}

/**
 * The accounts group of operations.
 *
 * @phpstan-import-type Account from Types
 *
 * @phpstan-import-type CreateAccount from Types
 *
 * @phpstan-import-type FilterRequest from Types
 *
 * @phpstan-import-type FilterResponse from Types
 */
class Accounts
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Get All Accounts. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`.
     *
     * @param array<string, mixed> $query limit, offset, logical_operator, and filters by field_operator, as in status_eq or created_at_gte
     * @return list<Account>
     */
    public function list(array $query = []): array
    {
        return $this->api->call('GET', '/accounts', query: $query) ?? [];
    }

    /**
     * The same as list, one after the other, page after page.
     *
     * @param array<string, mixed> $query limit, offset, logical_operator, and filters by field_operator, as in status_eq or created_at_gte
     * @return \Generator<int, Account>
     */
    public function listAll(array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->list($page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }

    /**
     * Create Account.
     *
     * @param CreateAccount $body
     * @return Account
     */
    public function create(array $body): array
    {
        return $this->api->call('POST', '/accounts', body: $body) ?? [];
    }

    /**
     * Get Account.
     *
     * @param array{
     *     include?: list<string>,
     * } $query
     * @return Account
     */
    public function get(string $id, array $query = []): array
    {
        return $this->api->call('GET', '/accounts/' . Caller::seg($id), query: $query) ?? [];
    }

    /**
     * Filter Accounts.
     *
     * @param FilterRequest $body
     * @return FilterResponse
     */
    public function search(array $body): array
    {
        return $this->api->call('POST', '/accounts/filter', body: $body) ?? [];
    }
}

/**
 * The monitors group of operations.
 *
 * @phpstan-import-type BalanceMonitor from Types
 *
 * @phpstan-import-type CreateBalanceMonitor from Types
 */
class Monitors
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Get All Balance Monitors.
     *
     * @return list<BalanceMonitor>
     */
    public function list(): array
    {
        return $this->api->call('GET', '/balance-monitors') ?? [];
    }

    /**
     * Create Balance Monitor.
     *
     * @param CreateBalanceMonitor $body
     * @return BalanceMonitor
     */
    public function create(array $body): array
    {
        return $this->api->call('POST', '/balance-monitors', body: $body) ?? [];
    }

    /**
     * Get Balance Monitor.
     *
     * @return BalanceMonitor
     */
    public function get(string $id): array
    {
        return $this->api->call('GET', '/balance-monitors/' . Caller::seg($id)) ?? [];
    }

    /**
     * Get Balance Monitors By Balance ID.
     *
     * @return list<BalanceMonitor>
     */
    public function ofBalance(string $balanceId): array
    {
        return $this->api->call('GET', '/balance-monitors/balances/' . Caller::seg($balanceId)) ?? [];
    }

    /**
     * Update Balance Monitor.
     *
     * @param CreateBalanceMonitor $body
     * @return BalanceMonitor
     */
    public function update(string $id, array $body): array
    {
        return $this->api->call('PUT', '/balance-monitors/' . Caller::seg($id), body: $body) ?? [];
    }

    /**
     * Delete Balance Monitor.
     *
     * @return array<string, mixed>
     */
    public function delete(string $id): array
    {
        return $this->api->call('DELETE', '/balance-monitors/' . Caller::seg($id)) ?? [];
    }
}

/**
 * The hooks group of operations.
 *
 * @phpstan-import-type Hook from Types
 */
class Hooks
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * List Hooks.
     *
     * @param array{
     *     type?: 'PRE_TRANSACTION'|'POST_TRANSACTION',
     * } $query
     * @return list<Hook>
     */
    public function list(array $query = []): array
    {
        return $this->api->call('GET', '/hooks', query: $query) ?? [];
    }

    /**
     * Register Hook.
     *
     * @param Hook $body
     * @return Hook
     */
    public function create(array $body): array
    {
        return $this->api->call('POST', '/hooks', body: $body) ?? [];
    }

    /**
     * Get Hook.
     *
     * @return Hook
     */
    public function get(string $id): array
    {
        return $this->api->call('GET', '/hooks/' . Caller::seg($id)) ?? [];
    }

    /**
     * Update Hook.
     *
     * @param Hook $body
     * @return Hook
     */
    public function update(string $id, array $body): array
    {
        return $this->api->call('PUT', '/hooks/' . Caller::seg($id), body: $body) ?? [];
    }

    /**
     * Delete Hook.
     *
     * @return array<string, mixed>
     */
    public function delete(string $id): array
    {
        return $this->api->call('DELETE', '/hooks/' . Caller::seg($id)) ?? [];
    }
}

/**
 * The metadata group of operations.
 *
 * @phpstan-import-type MetadataRequest from Types
 *
 * @phpstan-import-type MetadataResponse from Types
 */
class Metadata
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Update Metadata.
     *
     * @param MetadataRequest $body
     * @return MetadataResponse
     */
    public function update(string $entityId, array $body): array
    {
        return $this->api->call('POST', '/' . Caller::seg($entityId) . '/metadata', body: $body) ?? [];
    }
}

/**
 * The apiKeys group of operations.
 *
 * @phpstan-import-type APIKey from Types
 *
 * @phpstan-import-type CreateAPIKeyRequest from Types
 */
class ApiKeys
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * List API Keys.
     *
     * @param array{
     *     owner?: string,
     * } $query
     * @return list<APIKey>
     */
    public function list(array $query = []): array
    {
        return $this->api->call('GET', '/api-keys', query: $query) ?? [];
    }

    /**
     * Create API Key. A caller other than the master key grants at most its own scopes, until its own expiry. A person signed in to the console grants no `api-keys` scope, for up to one year, and the key is revoked when they lose their access.
     *
     * @param CreateAPIKeyRequest $body
     * @return APIKey
     */
    public function create(array $body): array
    {
        return $this->api->call('POST', '/api-keys', body: $body) ?? [];
    }

    /**
     * Revoke API Key.
     *
     * @return array<string, mixed>
     */
    public function revoke(string $id): array
    {
        return $this->api->call('DELETE', '/api-keys/' . Caller::seg($id)) ?? [];
    }
}

/**
 * The sources group of operations.
 *
 * @phpstan-import-type ConnectProviderRequest from Types
 *
 * @phpstan-import-type ConnectProviderResponse from Types
 *
 * @phpstan-import-type Ingest from Types
 *
 * @phpstan-import-type OpenPayment from Types
 *
 * @phpstan-import-type Run from Types
 *
 * @phpstan-import-type RunRequest from Types
 *
 * @phpstan-import-type Source from Types
 *
 * @phpstan-import-type SourcePreview from Types
 *
 * @phpstan-import-type SourcePreviewRequest from Types
 *
 * @phpstan-import-type SourceRequest from Types
 */
class Sources
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Get Reconciliation Sources.
     *
     * @param array{
     *     active?: 'true'|'false',
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return list<Source>
     */
    public function list(array $query = []): array
    {
        return $this->api->call('GET', '/reconciliation/sources', query: $query) ?? [];
    }

    /**
     * The same as list, one after the other, page after page.
     *
     * @param array{
     *     active?: 'true'|'false',
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return \Generator<int, Source>
     */
    public function listAll(array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->list($page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }

    /**
     * Create Reconciliation Source.
     *
     * @param SourceRequest $body
     * @return Source
     */
    public function create(array $body): array
    {
        return $this->api->call('POST', '/reconciliation/sources', body: $body) ?? [];
    }

    /**
     * Get Reconciliation Source.
     *
     * @return Source
     */
    public function get(string $id): array
    {
        return $this->api->call('GET', '/reconciliation/sources/' . Caller::seg($id)) ?? [];
    }

    /**
     * Update Reconciliation Source. A header value sent back as `********` keeps the stored one, as long as `kind`, the scheme, host and port of `url` and the set of `allowed_hosts` stay the same. Otherwise the answer is 400 and the value has to be sent again.
     *
     * @param SourceRequest $body
     * @return Source
     */
    public function update(string $id, array $body): array
    {
        return $this->api->call('PUT', '/reconciliation/sources/' . Caller::seg($id), body: $body) ?? [];
    }

    /**
     * Upload To Reconciliation Source.
     *
     * @return Ingest
     */
    public function upload(string $id, Upload $file): array
    {
        return $this->api->call('POST', '/reconciliation/sources/' . Caller::seg($id) . '/upload', file: $file) ?? [];
    }

    /**
     * Push To Reconciliation Source. Each line may say which payment it is part of, with `payment_id`, `movement` (payment, fee, refund, dispute, payout or other) and `method`. Those payments then appear in `/reconciliation/payments`.
     *
     * @param array<string, mixed> $body
     * @return Ingest
     */
    public function push(string $id, array $body = []): array
    {
        return $this->api->call('POST', '/reconciliation/sources/' . Caller::seg($id) . '/records', body: $body) ?? [];
    }

    /**
     * Pull Reconciliation Source.
     *
     * @param array<string, mixed> $body
     * @return Ingest
     */
    public function pull(string $id, array $body = []): array
    {
        return $this->api->call('POST', '/reconciliation/sources/' . Caller::seg($id) . '/pull', body: $body) ?? [];
    }

    /**
     * Try an API before connecting it. Asks the API of an http source once, and a few times more to find out how it hands out its pages. Nothing is stored. With `detect`, what the configuration does not say is suggested: where the list is, which field is which, how the next page and the days are asked for.
     *
     * @param SourcePreviewRequest $body
     * @return SourcePreview
     */
    public function preview(array $body): array
    {
        return $this->api->call('POST', '/reconciliation/sources/preview', body: $body) ?? [];
    }

    /**
     * Start Reconciliation Match.
     *
     * @param RunRequest $body
     * @return Run
     */
    public function match(string $id, array $body): array
    {
        return $this->api->call('POST', '/reconciliation/sources/' . Caller::seg($id) . '/match', body: $body) ?? [];
    }

    /**
     * Set Reconciliation Source Fees.
     *
     * @param array<string, mixed> $body
     * @return array<string, mixed>
     */
    public function setFees(string $id, array $body = []): array
    {
        return $this->api->call('PUT', '/reconciliation/sources/' . Caller::seg($id) . '/fees', body: $body) ?? [];
    }

    /**
     * Replace Reconciliation Open Payments. The charges of a source that moved no money yet, in place of the ones sent before. Tract asks the providers it connects to by itself; this is for a system of your own. One bad item refuses all of them.
     *
     * @param list<OpenPayment> $body
     * @return array<string, mixed>
     */
    public function setOpenPayments(string $id, array $body): array
    {
        return $this->api->call('PUT', '/reconciliation/sources/' . Caller::seg($id) . '/open-payments', body: $body) ?? [];
    }

    /**
     * Connect Asaas.
     *
     * @param ConnectProviderRequest $body
     * @return ConnectProviderResponse
     */
    public function connectAsaas(array $body): array
    {
        return $this->api->call('POST', '/reconciliation/connect/asaas', body: $body) ?? [];
    }

    /**
     * Connect Mercado Pago.
     *
     * @param ConnectProviderRequest $body
     * @return ConnectProviderResponse
     */
    public function connectMercadoPago(array $body): array
    {
        return $this->api->call('POST', '/reconciliation/connect/mercadopago', body: $body) ?? [];
    }

    /**
     * Connect Pagar.me.
     *
     * @param ConnectProviderRequest $body
     * @return ConnectProviderResponse
     */
    public function connectPagarMe(array $body): array
    {
        return $this->api->call('POST', '/reconciliation/connect/pagarme', body: $body) ?? [];
    }

    /**
     * Connect Stripe.
     *
     * @param ConnectProviderRequest $body
     * @return ConnectProviderResponse
     */
    public function connectStripe(array $body): array
    {
        return $this->api->call('POST', '/reconciliation/connect/stripe', body: $body) ?? [];
    }

    /**
     * Connect Abacate Pay.
     *
     * @param ConnectProviderRequest $body
     * @return ConnectProviderResponse
     */
    public function connectAbacatePay(array $body): array
    {
        return $this->api->call('POST', '/reconciliation/connect/abacatepay', body: $body) ?? [];
    }
}

/**
 * The statements group of operations.
 *
 * @phpstan-import-type Ingest from Types
 *
 * @phpstan-import-type StatementLine from Types
 */
class Statements
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Get Reconciliation Ingests.
     *
     * @param array{
     *     source_id?: string,
     *     status?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return list<Ingest>
     */
    public function list(array $query = []): array
    {
        return $this->api->call('GET', '/reconciliation/ingests', query: $query) ?? [];
    }

    /**
     * The same as list, one after the other, page after page.
     *
     * @param array{
     *     source_id?: string,
     *     status?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return \Generator<int, Ingest>
     */
    public function listAll(array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->list($page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }

    /**
     * Get Reconciliation Ingest.
     *
     * @return Ingest
     */
    public function get(string $id): array
    {
        return $this->api->call('GET', '/reconciliation/ingests/' . Caller::seg($id)) ?? [];
    }

    /**
     * Get Reconciliation Ingest Records.
     *
     * @param array{
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return list<StatementLine>
     */
    public function lines(string $id, array $query = []): array
    {
        return $this->api->call('GET', '/reconciliation/ingests/' . Caller::seg($id) . '/records', query: $query) ?? [];
    }

    /**
     * The same as lines, one after the other, page after page.
     *
     * @param array{
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return \Generator<int, StatementLine>
     */
    public function linesAll(string $id, array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->lines($id, $page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }
}

/**
 * The book group of operations.
 *
 * @phpstan-import-type BookImport from Types
 */
class Book
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Push Reconciliation Ledger Entries.
     *
     * @param array<string, mixed> $body
     * @return array<string, mixed>
     */
    public function push(array $body = []): array
    {
        return $this->api->call('POST', '/reconciliation/ledger/entries', body: $body) ?? [];
    }

    /**
     * Import Reconciliation Ledger.
     *
     * @param array{
     *     currency: string,
     *     precision: int,
     *     label?: string,
     *     amount_format?: 'plain'|'br'|'us',
     *     field_map?: string,
     * } $form
     * @return BookImport
     */
    public function upload(Upload $file, array $form): array
    {
        return $this->api->call('POST', '/reconciliation/ledger/import', file: $file, form: $form) ?? [];
    }
}

/**
 * The runs group of operations.
 *
 * @phpstan-import-type Case from Types
 *
 * @phpstan-import-type CaseSummary from Types
 *
 * @phpstan-import-type Close from Types
 *
 * @phpstan-import-type CloseRequest from Types
 *
 * @phpstan-import-type Finding from Types
 *
 * @phpstan-import-type FindingSummary from Types
 *
 * @phpstan-import-type Pair from Types
 *
 * @phpstan-import-type ResolveFindingsRequest from Types
 *
 * @phpstan-import-type ResolveFindingsResult from Types
 *
 * @phpstan-import-type Run from Types
 */
class Runs
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Get Reconciliation Runs.
     *
     * @param array{
     *     source_id?: string,
     *     status?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return list<Run>
     */
    public function list(array $query = []): array
    {
        return $this->api->call('GET', '/reconciliation/runs', query: $query) ?? [];
    }

    /**
     * The same as list, one after the other, page after page.
     *
     * @param array{
     *     source_id?: string,
     *     status?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return \Generator<int, Run>
     */
    public function listAll(array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->list($page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }

    /**
     * Get Reconciliation Run.
     *
     * @return Run
     */
    public function get(string $id): array
    {
        return $this->api->call('GET', '/reconciliation/runs/' . Caller::seg($id)) ?? [];
    }

    /**
     * Get Reconciliation Run Pairs.
     *
     * @param array{
     *     status?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return list<Pair>
     */
    public function pairs(string $id, array $query = []): array
    {
        return $this->api->call('GET', '/reconciliation/runs/' . Caller::seg($id) . '/pairs', query: $query) ?? [];
    }

    /**
     * The same as pairs, one after the other, page after page.
     *
     * @param array{
     *     status?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return \Generator<int, Pair>
     */
    public function pairsAll(string $id, array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->pairs($id, $page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }

    /**
     * Get Reconciliation Run Exceptions.
     *
     * @param array{
     *     status?: string,
     *     kind?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return list<Finding>
     */
    public function findings(string $id, array $query = []): array
    {
        return $this->api->call('GET', '/reconciliation/runs/' . Caller::seg($id) . '/exceptions', query: $query) ?? [];
    }

    /**
     * The same as findings, one after the other, page after page.
     *
     * @param array{
     *     status?: string,
     *     kind?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return \Generator<int, Finding>
     */
    public function findingsAll(string $id, array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->findings($id, $page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }

    /**
     * Get Reconciliation Exception Summary.
     *
     * @return FindingSummary
     */
    public function findingSummary(string $id): array
    {
        return $this->api->call('GET', '/reconciliation/runs/' . Caller::seg($id) . '/exceptions/summary') ?? [];
    }

    /**
     * Get Reconciliation Run Cases. The findings of a run put together by what happened, with the rows of both sides and the money in each. One wrong amount is one case and two findings. The most serious come first. A case is open while any of its findings is, so it is decided by resolving `exception_ids`. Runs from before cases were kept have none.
     *
     * @param array{
     *     status?: 'open'|'decided',
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return list<Case>
     */
    public function cases(string $id, array $query = []): array
    {
        return $this->api->call('GET', '/reconciliation/runs/' . Caller::seg($id) . '/cases', query: $query) ?? [];
    }

    /**
     * The same as cases, one after the other, page after page.
     *
     * @param array{
     *     status?: 'open'|'decided',
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return \Generator<int, Case>
     */
    public function casesAll(string $id, array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->cases($id, $page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }

    /**
     * Get Reconciliation Case Summary. How many cases are open and how much money is in them, by direction.
     *
     * @return CaseSummary
     */
    public function caseSummary(string $id): array
    {
        return $this->api->call('GET', '/reconciliation/runs/' . Caller::seg($id) . '/cases/summary') ?? [];
    }

    /**
     * Get Reconciliation Run Fees.
     *
     * @return array<string, mixed>
     */
    public function fees(string $id): array
    {
        return $this->api->call('GET', '/reconciliation/runs/' . Caller::seg($id) . '/fees') ?? [];
    }

    /**
     * Resolve Reconciliation Exceptions. Records the same decision on several findings of one run, all in one step, with the audit fields of a single resolution. Findings that are not open, or not of this run, are left as they are and counted as skipped, so a caller has to compare `changed` with `requested`.
     *
     * @param ResolveFindingsRequest $body
     * @return ResolveFindingsResult
     */
    public function resolveFindings(string $id, array $body): array
    {
        return $this->api->call('POST', '/reconciliation/runs/' . Caller::seg($id) . '/exceptions/resolve', body: $body) ?? [];
    }

    /**
     * Close Reconciliation Run.
     *
     * @param CloseRequest $body
     * @return Close
     */
    public function close(string $id, array $body): array
    {
        return $this->api->call('POST', '/reconciliation/runs/' . Caller::seg($id) . '/close', body: $body) ?? [];
    }

    /**
     * Get Reconciliation Run Close.
     *
     * @return Close
     */
    public function getClose(string $id): array
    {
        return $this->api->call('GET', '/reconciliation/runs/' . Caller::seg($id) . '/close') ?? [];
    }
}

/**
 * The pairs group of operations.
 *
 * @phpstan-import-type Pair from Types
 *
 * @phpstan-import-type ReviewRequest from Types
 */
class Pairs
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Get Reconciliation Pair.
     *
     * @return Pair
     */
    public function get(string $id): array
    {
        return $this->api->call('GET', '/reconciliation/pairs/' . Caller::seg($id)) ?? [];
    }

    /**
     * Review Reconciliation Pair.
     *
     * @param ReviewRequest $body
     * @return Pair
     */
    public function review(string $id, array $body): array
    {
        return $this->api->call('POST', '/reconciliation/pairs/' . Caller::seg($id) . '/review', body: $body) ?? [];
    }
}

/**
 * The findings group of operations.
 *
 * @phpstan-import-type AdjustmentDraft from Types
 *
 * @phpstan-import-type Finding from Types
 *
 * @phpstan-import-type PrepareAdjustmentRequest from Types
 *
 * @phpstan-import-type ResolveFindingRequest from Types
 */
class Findings
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Get Reconciliation Exception.
     *
     * @return Finding
     */
    public function get(string $id): array
    {
        return $this->api->call('GET', '/reconciliation/exceptions/' . Caller::seg($id)) ?? [];
    }

    /**
     * Resolve Reconciliation Exception.
     *
     * @param ResolveFindingRequest $body
     * @return Finding
     */
    public function resolve(string $id, array $body): array
    {
        return $this->api->call('POST', '/reconciliation/exceptions/' . Caller::seg($id) . '/resolve', body: $body) ?? [];
    }

    /**
     * Get Reconciliation Exception Adjustments.
     *
     * @return list<AdjustmentDraft>
     */
    public function adjustments(string $id): array
    {
        return $this->api->call('GET', '/reconciliation/exceptions/' . Caller::seg($id) . '/adjustments') ?? [];
    }

    /**
     * Prepare Reconciliation Adjustment.
     *
     * @param PrepareAdjustmentRequest $body
     * @return AdjustmentDraft
     */
    public function prepareAdjustment(string $id, array $body): array
    {
        return $this->api->call('POST', '/reconciliation/exceptions/' . Caller::seg($id) . '/adjustment', body: $body) ?? [];
    }
}

/**
 * The adjustments group of operations.
 *
 * @phpstan-import-type AdjustmentDraft from Types
 *
 * @phpstan-import-type AdjustmentRule from Types
 *
 * @phpstan-import-type AdjustmentRuleRequest from Types
 *
 * @phpstan-import-type ApproveAdjustmentRequest from Types
 *
 * @phpstan-import-type RejectAdjustmentRequest from Types
 */
class Adjustments
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Get Reconciliation Adjustments.
     *
     * @param array{
     *     run_id?: string,
     *     status?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return list<AdjustmentDraft>
     */
    public function list(array $query = []): array
    {
        return $this->api->call('GET', '/reconciliation/adjustments', query: $query) ?? [];
    }

    /**
     * The same as list, one after the other, page after page.
     *
     * @param array{
     *     run_id?: string,
     *     status?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return \Generator<int, AdjustmentDraft>
     */
    public function listAll(array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->list($page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }

    /**
     * Get Reconciliation Adjustment.
     *
     * @return AdjustmentDraft
     */
    public function get(string $id): array
    {
        return $this->api->call('GET', '/reconciliation/adjustments/' . Caller::seg($id)) ?? [];
    }

    /**
     * Approve Reconciliation Adjustment.
     *
     * @param ApproveAdjustmentRequest $body
     * @return AdjustmentDraft
     */
    public function approve(string $id, array $body): array
    {
        return $this->api->call('POST', '/reconciliation/adjustments/' . Caller::seg($id) . '/approve', body: $body) ?? [];
    }

    /**
     * Reject Reconciliation Adjustment.
     *
     * @param RejectAdjustmentRequest $body
     * @return AdjustmentDraft
     */
    public function reject(string $id, array $body): array
    {
        return $this->api->call('POST', '/reconciliation/adjustments/' . Caller::seg($id) . '/reject', body: $body) ?? [];
    }

    /**
     * Get Reconciliation Adjustment Rules.
     *
     * @param array{
     *     source_id?: string,
     *     kind?: string,
     *     active?: 'true'|'false',
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return list<AdjustmentRule>
     */
    public function rules(array $query = []): array
    {
        return $this->api->call('GET', '/reconciliation/adjustment-rules', query: $query) ?? [];
    }

    /**
     * The same as rules, one after the other, page after page.
     *
     * @param array{
     *     source_id?: string,
     *     kind?: string,
     *     active?: 'true'|'false',
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return \Generator<int, AdjustmentRule>
     */
    public function rulesAll(array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->rules($page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }

    /**
     * Get Reconciliation Adjustment Rule.
     *
     * @return AdjustmentRule
     */
    public function getRule(string $id): array
    {
        return $this->api->call('GET', '/reconciliation/adjustment-rules/' . Caller::seg($id)) ?? [];
    }

    /**
     * Create Reconciliation Adjustment Rule.
     *
     * @param AdjustmentRuleRequest $body
     * @return AdjustmentRule
     */
    public function createRule(array $body): array
    {
        return $this->api->call('POST', '/reconciliation/adjustment-rules', body: $body) ?? [];
    }

    /**
     * Deactivate Reconciliation Adjustment Rule.
     *
     * @param array<string, mixed> $body
     * @return AdjustmentRule
     */
    public function deactivateRule(string $id, array $body = []): array
    {
        return $this->api->call('POST', '/reconciliation/adjustment-rules/' . Caller::seg($id) . '/deactivate', body: $body) ?? [];
    }
}

/**
 * The closes group of operations.
 *
 * @phpstan-import-type Close from Types
 */
class Closes
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Get Reconciliation Closes.
     *
     * @param array{
     *     source_id?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return list<Close>
     */
    public function list(array $query = []): array
    {
        return $this->api->call('GET', '/reconciliation/closes', query: $query) ?? [];
    }

    /**
     * The same as list, one after the other, page after page.
     *
     * @param array{
     *     source_id?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return \Generator<int, Close>
     */
    public function listAll(array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->list($page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }

    /**
     * Get Reconciliation Close.
     *
     * @return Close
     */
    public function get(string $id): array
    {
        return $this->api->call('GET', '/reconciliation/closes/' . Caller::seg($id)) ?? [];
    }
}

/**
 * The payments group of operations.
 *
 * @phpstan-import-type Payment from Types
 *
 * @phpstan-import-type PaymentTotal from Types
 */
class Payments
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Get Reconciliation Payments. The payments of every provider in one shape, newest first. A payment is the sum of the lines its provider sent, so it always agrees with the reconciliation. Lines pushed with `payment_id` and `movement` are listed too. One that moved no money yet, like an unpaid boleto, is what the provider said at the last pull, or what was sent to `open-payments`.
     *
     * @param array{
     *     source_id?: string,
     *     status?: 'paid'|'partially_refunded'|'refunded'|'disputed'|'charges_only'|'pending'|'overdue'|'receivable'|'failed',
     *     method?: string,
     *     search?: string,
     *     from?: string,
     *     to?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return list<Payment>
     */
    public function list(array $query = []): array
    {
        return $this->api->call('GET', '/reconciliation/payments', query: $query) ?? [];
    }

    /**
     * The same as list, one after the other, page after page.
     *
     * @param array{
     *     source_id?: string,
     *     status?: 'paid'|'partially_refunded'|'refunded'|'disputed'|'charges_only'|'pending'|'overdue'|'receivable'|'failed',
     *     method?: string,
     *     search?: string,
     *     from?: string,
     *     to?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return \Generator<int, Payment>
     */
    public function listAll(array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->list($page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }

    /**
     * Get Reconciliation Payment Summary. The chosen payments added up, one row for each currency.
     *
     * @param array{
     *     source_id?: string,
     *     status?: 'paid'|'partially_refunded'|'refunded'|'disputed'|'charges_only'|'pending'|'overdue'|'receivable'|'failed',
     *     method?: string,
     *     search?: string,
     *     from?: string,
     *     to?: string,
     * } $query
     * @return list<PaymentTotal>
     */
    public function summary(array $query = []): array
    {
        return $this->api->call('GET', '/reconciliation/payments/summary', query: $query) ?? [];
    }

    /**
     * Get Reconciliation Pilot Report.
     *
     * @param array{
     *     source_id?: string,
     *     from?: string,
     *     to?: string,
     *     format?: 'json'|'markdown'|'md',
     * } $query
     * @return array<string, mixed>
     */
    public function pilotReport(array $query = []): array
    {
        return $this->api->call('GET', '/reconciliation/pilot-report', query: $query) ?? [];
    }
}

/**
 * The workflows group of operations.
 *
 * @phpstan-import-type CreateWorkflow from Types
 *
 * @phpstan-import-type StartWorkflowRun from Types
 *
 * @phpstan-import-type UpdateWorkflow from Types
 *
 * @phpstan-import-type WorkflowDefinition from Types
 *
 * @phpstan-import-type WorkflowRun from Types
 */
class Workflows
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Get Workflows.
     *
     * @param array{
     *     status?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return list<WorkflowDefinition>
     */
    public function list(array $query = []): array
    {
        return $this->api->call('GET', '/workflows', query: $query) ?? [];
    }

    /**
     * The same as list, one after the other, page after page.
     *
     * @param array{
     *     status?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return \Generator<int, WorkflowDefinition>
     */
    public function listAll(array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->list($page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }

    /**
     * Create Workflow.
     *
     * @param CreateWorkflow $body
     * @return WorkflowDefinition
     */
    public function create(array $body): array
    {
        return $this->api->call('POST', '/workflows', body: $body) ?? [];
    }

    /**
     * Get Workflow.
     *
     * @param array{
     *     version?: int,
     * } $query
     * @return WorkflowDefinition
     */
    public function get(string $id, array $query = []): array
    {
        return $this->api->call('GET', '/workflows/' . Caller::seg($id), query: $query) ?? [];
    }

    /**
     * Update Workflow.
     *
     * @param UpdateWorkflow $body
     * @return WorkflowDefinition
     */
    public function update(string $id, array $body): array
    {
        return $this->api->call('PUT', '/workflows/' . Caller::seg($id), body: $body) ?? [];
    }

    /**
     * Validate Workflow.
     *
     * @param CreateWorkflow $body
     * @return WorkflowDefinition
     */
    public function validate(array $body): array
    {
        return $this->api->call('POST', '/workflows/validate', body: $body) ?? [];
    }

    /**
     * Get Workflow Versions.
     *
     * @return list<WorkflowDefinition>
     */
    public function versions(string $id): array
    {
        return $this->api->call('GET', '/workflows/' . Caller::seg($id) . '/versions') ?? [];
    }

    /**
     * Create Workflow Version.
     *
     * @param CreateWorkflow $body
     * @return WorkflowDefinition
     */
    public function createVersion(string $id, array $body): array
    {
        return $this->api->call('POST', '/workflows/' . Caller::seg($id) . '/versions', body: $body) ?? [];
    }

    /**
     * Publish Workflow.
     *
     * @param array<string, mixed> $body
     * @return array<string, mixed>
     */
    public function publish(string $id, array $body = []): array
    {
        return $this->api->call('POST', '/workflows/' . Caller::seg($id) . '/publish', body: $body) ?? [];
    }

    /**
     * Archive Workflow.
     *
     * @param array<string, mixed> $body
     * @return array<string, mixed>
     */
    public function archive(string $id, array $body = []): array
    {
        return $this->api->call('POST', '/workflows/' . Caller::seg($id) . '/archive', body: $body) ?? [];
    }

    /**
     * Start Workflow Run.
     *
     * @param StartWorkflowRun $body
     * @return WorkflowRun
     */
    public function start(string $id, array $body): array
    {
        return $this->api->call('POST', '/workflows/' . Caller::seg($id) . '/runs', body: $body) ?? [];
    }

    /**
     * Get Workflow Activities.
     *
     * @return list<string>
     */
    public function activities(): array
    {
        return $this->api->call('GET', '/workflow-activities') ?? [];
    }
}

/**
 * The workflowRuns group of operations.
 *
 * @phpstan-import-type WorkflowRun from Types
 *
 * @phpstan-import-type WorkflowStep from Types
 */
class WorkflowRuns
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Get Workflow Runs.
     *
     * @param array{
     *     workflow_id?: string,
     *     status?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return list<WorkflowRun>
     */
    public function list(array $query = []): array
    {
        return $this->api->call('GET', '/workflow-runs', query: $query) ?? [];
    }

    /**
     * The same as list, one after the other, page after page.
     *
     * @param array{
     *     workflow_id?: string,
     *     status?: string,
     *     limit?: int,
     *     offset?: int,
     * } $query
     * @return \Generator<int, WorkflowRun>
     */
    public function listAll(array $query = []): \Generator
    {
        $page = ['limit' => Caller::size($query['limit'] ?? null), 'offset' => 0];
        do {
            $found = $this->list($page + $query);
            foreach ($found as $one) {
                yield $one;
            }
            $page['offset'] += $page['limit'];
        } while (count($found) >= $page['limit']);
    }

    /**
     * Get Workflow Run.
     *
     * @return WorkflowRun
     */
    public function get(string $id): array
    {
        return $this->api->call('GET', '/workflow-runs/' . Caller::seg($id)) ?? [];
    }

    /**
     * Get Workflow Run Steps.
     *
     * @return list<WorkflowStep>
     */
    public function steps(string $id): array
    {
        return $this->api->call('GET', '/workflow-runs/' . Caller::seg($id) . '/steps') ?? [];
    }

    /**
     * Cancel Workflow Run.
     *
     * @param array<string, mixed> $body
     * @return array<string, mixed>
     */
    public function cancel(string $id, array $body = []): array
    {
        return $this->api->call('POST', '/workflow-runs/' . Caller::seg($id) . '/cancel', body: $body) ?? [];
    }

    /**
     * Resume Workflow Run.
     *
     * @param array<string, mixed> $body
     * @return array<string, mixed>
     */
    public function resume(string $id, array $body = []): array
    {
        return $this->api->call('POST', '/workflow-runs/' . Caller::seg($id) . '/resume', body: $body) ?? [];
    }
}

/**
 * The search group of operations.
 *
 * @phpstan-import-type MultiSearchRequest from Types
 *
 * @phpstan-import-type MultiSearchResponse from Types
 *
 * @phpstan-import-type SearchRequest from Types
 *
 * @phpstan-import-type SearchResponse from Types
 */
class Search
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Search.
     *
     * @param SearchRequest $body
     * @return SearchResponse
     */
    public function query(string $collection, array $body): array
    {
        return $this->api->call('POST', '/search/' . Caller::seg($collection), body: $body) ?? [];
    }

    /**
     * Multi Search.
     *
     * @param MultiSearchRequest $body
     * @return MultiSearchResponse
     */
    public function queryMany(array $body): array
    {
        return $this->api->call('POST', '/multi-search', body: $body) ?? [];
    }

    /**
     * Start Reindex.
     *
     * @param array<string, mixed> $body
     * @return array<string, mixed>
     */
    public function reindex(array $body = []): array
    {
        return $this->api->call('POST', '/search/reindex', body: $body) ?? [];
    }

    /**
     * Get Reindex Progress.
     *
     * @return array<string, mixed>
     */
    public function reindexProgress(): array
    {
        return $this->api->call('GET', '/search/reindex') ?? [];
    }
}

/**
 * The billing group of operations.
 *
 * @phpstan-import-type BillingProfile from Types
 *
 * @phpstan-import-type BillingProfileFields from Types
 */
class Billing
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * Public plan catalog.
     *
     * @return array<string, mixed>
     */
    public function plans(): array
    {
        return $this->api->call('GET', '/billing/plans') ?? [];
    }

    /**
     * Current subscription, entitlement, usage and plans.
     *
     * @return array<string, mixed>
     */
    public function subscription(): array
    {
        return $this->api->call('GET', '/billing/subscription') ?? [];
    }

    /**
     * Current period usage and recent history.
     *
     * @return array<string, mixed>
     */
    public function usage(): array
    {
        return $this->api->call('GET', '/billing/usage') ?? [];
    }

    /**
     * Who the account is.
     *
     * @return BillingProfile
     */
    public function company(): array
    {
        return $this->api->call('GET', '/billing/profile') ?? [];
    }

    /**
     * Say who the account is.
     *
     * @param BillingProfileFields $body
     * @return BillingProfile
     */
    public function saveCompany(array $body): array
    {
        return $this->api->call('PUT', '/billing/profile', body: $body) ?? [];
    }

    /**
     * Start the one-time cardless trial.
     *
     * @param array<string, mixed> $body
     * @return array<string, mixed>
     */
    public function startTrial(array $body = []): array
    {
        return $this->api->call('POST', '/billing/trial', body: $body) ?? [];
    }

    /**
     * Subscribe to a self-serve plan. Answers with the provider's checkout page. Where plans are sold by Pix (`sells_by_pix` at `/billing/subscription`), it starts the charges instead, and they are at `/billing/invoices`. The first one is due when the trial or the period already paid ends. Asking again for the same plan changes nothing.
     *
     * @param array<string, mixed> $body
     * @return array<string, mixed>
     */
    public function subscribe(array $body = []): array
    {
        return $this->api->call('POST', '/billing/checkout', body: $body) ?? [];
    }

    /**
     * The account's charges, with the Pix code of the open ones. Lines over a paid plan are counted as they arrive, at the price of that moment, and charged apart once the month ends, with ten days to pay. Less than R$ 10.00 waits for the next month. While one of these charges is more than ten days late, the plan stops at its limit.
     *
     * @return array<string, mixed>
     */
    public function invoices(): array
    {
        return $this->api->call('GET', '/billing/invoices') ?? [];
    }

    /**
     * Say that a charge was paid. Tells the operator to look. The plan changes only when they confirm it.
     */
    public function claimPaid(string $id): void
    {
        $this->api->call('POST', '/billing/invoices/' . Caller::seg($id) . '/claim');
    }

    /**
     * Stop the charges. Open charges are removed. The plan stays until the period already paid ends.
     *
     * @return array<string, mixed>
     */
    public function cancel(): array
    {
        return $this->api->call('POST', '/billing/cancel') ?? [];
    }

    /**
     * Issue a signed offline license for the current plan or trial. Only for plans that include it. The others answer 402 BILL_PLAN_LIMIT.
     *
     * @return array<string, mixed>
     */
    public function license(): array
    {
        return $this->api->call('POST', '/billing/license') ?? [];
    }
}

/**
 * The webhookEndpoints group of operations.
 *
 * @phpstan-import-type Webhook from Types
 *
 * @phpstan-import-type WebhookDelivery from Types
 *
 * @phpstan-import-type WebhookInput from Types
 *
 * @phpstan-import-type WebhookWithSecret from Types
 */
class WebhookEndpoints
{
    public function __construct(protected readonly Caller $api)
    {
    }

    /**
     * List the webhooks of the account.
     *
     * @return array<string, mixed>
     */
    public function list(): array
    {
        return $this->api->call('GET', '/webhooks') ?? [];
    }

    /**
     * Add a webhook. Answers with the secret that signs what is sent. It is shown this once.
     *
     * @param WebhookInput $body
     * @return WebhookWithSecret
     */
    public function create(array $body): array
    {
        return $this->api->call('POST', '/webhooks', body: $body) ?? [];
    }

    /**
     * Get a webhook.
     *
     * @return Webhook
     */
    public function get(string $id): array
    {
        return $this->api->call('GET', '/webhooks/' . Caller::seg($id)) ?? [];
    }

    /**
     * Change a webhook, or turn it on and off. What is left out stays as it is. Turning it off stops what was on its way.
     *
     * @param WebhookInput $body
     * @return Webhook
     */
    public function update(string $id, array $body): array
    {
        return $this->api->call('PUT', '/webhooks/' . Caller::seg($id), body: $body) ?? [];
    }

    /**
     * Delete a webhook and what was sent to it.
     */
    public function delete(string $id): void
    {
        $this->api->call('DELETE', '/webhooks/' . Caller::seg($id));
    }

    /**
     * Replace the signing secret. The old one stops signing at once.
     *
     * @return WebhookWithSecret
     */
    public function renewSecret(string $id): array
    {
        return $this->api->call('POST', '/webhooks/' . Caller::seg($id) . '/secret') ?? [];
    }

    /**
     * Send a test event.
     *
     * @return WebhookDelivery
     */
    public function test(string $id): array
    {
        return $this->api->call('POST', '/webhooks/' . Caller::seg($id) . '/test') ?? [];
    }

    /**
     * What was sent, the newest first. Kept for 30 days.
     *
     * @param array{
     *     status?: 'pending'|'delivered'|'failed',
     *     before?: string,
     *     limit?: int,
     * } $query
     * @return array<string, mixed>
     */
    public function deliveries(string $id, array $query = []): array
    {
        return $this->api->call('GET', '/webhooks/' . Caller::seg($id) . '/deliveries', query: $query) ?? [];
    }

    /**
     * One delivery, with what was sent.
     *
     * @return WebhookDelivery
     */
    public function delivery(string $id, string $delivery): array
    {
        return $this->api->call('GET', '/webhooks/' . Caller::seg($id) . '/deliveries/' . Caller::seg($delivery)) ?? [];
    }

    /**
     * Send one again. The event keeps its id.
     *
     * @return WebhookDelivery
     */
    public function resend(string $id, string $delivery): array
    {
        return $this->api->call('POST', '/webhooks/' . Caller::seg($id) . '/deliveries/' . Caller::seg($delivery) . '/resend') ?? [];
    }
}

/** Every group of operations. */
class Groups
{
    public readonly Ledgers $ledgers;
    public readonly Balances $balances;
    public readonly Identities $identities;
    public readonly Accounts $accounts;
    public readonly Monitors $monitors;
    public readonly Hooks $hooks;
    public readonly Metadata $metadata;
    public readonly ApiKeys $apiKeys;
    public readonly Sources $sources;
    public readonly Statements $statements;
    public readonly Book $book;
    public readonly Runs $runs;
    public readonly Pairs $pairs;
    public readonly Findings $findings;
    public readonly Adjustments $adjustments;
    public readonly Closes $closes;
    public readonly Payments $payments;
    public readonly Workflows $workflows;
    public readonly WorkflowRuns $workflowRuns;
    public readonly Search $search;
    public readonly Billing $billing;
    public readonly WebhookEndpoints $webhookEndpoints;

    public function __construct(Caller $api)
    {
        $this->ledgers = new Ledgers($api);
        $this->balances = new Balances($api);
        $this->identities = new Identities($api);
        $this->accounts = new Accounts($api);
        $this->monitors = new Monitors($api);
        $this->hooks = new Hooks($api);
        $this->metadata = new Metadata($api);
        $this->apiKeys = new ApiKeys($api);
        $this->sources = new Sources($api);
        $this->statements = new Statements($api);
        $this->book = new Book($api);
        $this->runs = new Runs($api);
        $this->pairs = new Pairs($api);
        $this->findings = new Findings($api);
        $this->adjustments = new Adjustments($api);
        $this->closes = new Closes($api);
        $this->payments = new Payments($api);
        $this->workflows = new Workflows($api);
        $this->workflowRuns = new WorkflowRuns($api);
        $this->search = new Search($api);
        $this->billing = new Billing($api);
        $this->webhookEndpoints = new WebhookEndpoints($api);
    }
}
