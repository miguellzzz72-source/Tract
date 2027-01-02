"""Written by sdk/gen from openapi/tract.yaml. Do not edit: run "go run ./sdk/gen"."""

from __future__ import annotations

from collections.abc import Iterator
from typing import Any, List, Literal, TypedDict, cast  # noqa: UP035

from ._core import Caller, Upload, pages, seg

__all__ = [
    "WebhookInput",
    "Webhook",
    "WebhookWithSecret",
    "WebhookDelivery",
    "BillingProfileFields",
    "BillingProfile",
    "BookImport",
    "Ledger",
    "CreateLedger",
    "UpdateLedger",
    "Balance",
    "CreateBalance",
    "UpdateBalanceIdentity",
    "Distribution",
    "Transaction",
    "RecordTransaction",
    "BulkTransactionRequest",
    "BulkTransactionResult",
    "InflightUpdate",
    "BulkInflightCommitItem",
    "BulkInflightCommitRequest",
    "BulkInflightVoidRequest",
    "WorkflowNode",
    "WorkflowEdge",
    "WorkflowDefinition",
    "CreateWorkflow",
    "UpdateWorkflow",
    "StartWorkflowRun",
    "WorkflowRun",
    "WorkflowStep",
    "Identity",
    "CreateIdentity",
    "TokenizeRequest",
    "DetokenizeRequest",
    "Account",
    "CreateAccount",
    "BalanceMonitor",
    "MonitorCondition",
    "CreateBalanceMonitor",
    "APIKey",
    "CreateAPIKeyRequest",
    "Hook",
    "SourceConfig",
    "SourcePages",
    "SourcePeriod",
    "SourcePreviewRequest",
    "SourcePreview",
    "PreviewList",
    "PreviewField",
    "Source",
    "SourceRequest",
    "ConnectProviderRequest",
    "ConnectProviderResponse",
    "Ingest",
    "RejectedLine",
    "StatementLine",
    "Run",
    "RunRequest",
    "Signal",
    "Pair",
    "Payment",
    "PaymentMovement",
    "PaymentTotal",
    "OpenPayment",
    "LedgerEntry",
    "ReviewRequest",
    "Finding",
    "CaseRow",
    "Case",
    "CaseCause",
    "CaseSummary",
    "ResolveFindingRequest",
    "ResolveFindingsRequest",
    "ResolveFindingsResult",
    "FindingSummary",
    "AdjustmentRule",
    "AdjustmentRuleRequest",
    "PrepareAdjustmentRequest",
    "ApproveAdjustmentRequest",
    "RejectAdjustmentRequest",
    "AdjustmentLine",
    "AdjustmentDraft",
    "Close",
    "CloseRequest",
    "QueryFilter",
    "FilterRequest",
    "FilterResponse",
    "SearchRequest",
    "SearchResponse",
    "MultiSearchRequest",
    "MultiSearchResponse",
    "MetadataRequest",
    "MetadataResponse",
]


class WebhookInput(TypedDict, total=False):
    url: str
    """A public https address."""
    description: str
    events: List[Literal["reconciliation.completed", "reconciliation.closed", "source.failed", "transaction.applied", "transaction.inflight", "transaction.void", "transaction.rejected", "transaction_batch.completed", "transaction_batch.failed"]]
    active: bool


class Webhook(TypedDict, total=False):
    webhook_id: str
    url: str
    """A public https address."""
    description: str
    events: List[Literal["reconciliation.completed", "reconciliation.closed", "source.failed", "transaction.applied", "transaction.inflight", "transaction.void", "transaction.rejected", "transaction_batch.completed", "transaction_batch.failed"]]
    active: bool
    gave_up_at: str | None
    """When it was turned off for failing for days."""
    failing_since: str | None
    created_at: str
    updated_at: str


class WebhookWithSecret(TypedDict, total=False):
    webhook_id: str
    url: str
    """A public https address."""
    description: str
    events: List[Literal["reconciliation.completed", "reconciliation.closed", "source.failed", "transaction.applied", "transaction.inflight", "transaction.void", "transaction.rejected", "transaction_batch.completed", "transaction_batch.failed"]]
    active: bool
    gave_up_at: str | None
    """When it was turned off for failing for days."""
    failing_since: str | None
    created_at: str
    updated_at: str
    secret: str


class WebhookDelivery(TypedDict, total=False):
    delivery_id: str
    webhook_id: str
    event_id: str
    event: str
    status: Literal["pending", "delivered", "failed"]
    attempts: int
    response: int
    """The HTTP status of the last answer. Zero when there was none."""
    problem: Literal["", "status", "redirect", "timeout", "dns", "certificate", "connection", "address", "secret", "off"]
    next_at: str | None
    last_at: str | None
    created_at: str
    payload: dict[str, Any]
    """What was sent. Only when one delivery is asked for."""


class BillingProfileFields(TypedDict, total=False):
    company: str
    country: str
    """Two letters."""
    tax_id: str
    """CPF or CNPJ in Brazil. Punctuation is dropped."""
    phone: str
    """The country code may be left out in Brazil."""
    segment: Literal["", "shop", "marketplace", "payments", "services", "accounting", "other"]
    customers: Literal["", "1-100", "101-1000", "1001-10000", "10001+"]
    """How many customers the company estimates it has."""


class BillingProfile(TypedDict, total=False):
    profile: BillingProfileFields
    complete: bool


class BookImport(TypedDict, total=False):
    imported: int
    skipped: int
    """Already there."""
    rejected: List[RejectedLine]


class Ledger(TypedDict, total=False):
    ledger_id: str
    name: str
    created_at: str
    meta_data: dict[str, Any] | None


class CreateLedger(TypedDict, total=False):
    name: str
    meta_data: dict[str, Any]


class UpdateLedger(TypedDict, total=False):
    name: str


class Balance(TypedDict, total=False):
    balance_id: str
    ledger_id: str
    identity_id: str
    indicator: str | None
    currency: str
    balance: int
    """Minor units; arbitrary precision."""
    credit_balance: int
    debit_balance: int
    inflight_balance: int
    inflight_credit_balance: int
    inflight_debit_balance: int
    queued_debit_balance: int
    queued_credit_balance: int
    version: int
    created_at: str
    inflight_expires_at: str
    track_fund_lineage: bool
    allocation_strategy: str | None
    meta_data: dict[str, Any] | None


class CreateBalance(TypedDict, total=False):
    ledger_id: str
    identity_id: str
    currency: str
    precision: int
    """Minor-unit scale, e.g. 100 for cents."""
    indicator: str
    """Symbolic name resolved by the ledger; only allowed on the general ledger."""
    track_fund_lineage: bool
    allocation_strategy: str
    meta_data: dict[str, Any]


class UpdateBalanceIdentity(TypedDict, total=False):
    identity_id: str


class Distribution(TypedDict, total=False):
    identifier: str
    """Balance id or @indicator."""
    distribution: str
    """Percentage, fixed amount, or "left"."""
    precise_distribution: str
    """Fixed amount in minor units."""
    transaction_id: str


class Transaction(TypedDict, total=False):
    transaction_id: str
    parent_transaction: str
    amount: float
    """Major units. Prefer precise_amount."""
    amount_string: str
    """Exact decimal string."""
    precise_amount: int
    """Minor units; arbitrary precision."""
    precision: int
    status: Literal["QUEUED", "APPLIED", "VOID", "REJECTED", "INFLIGHT", "COMMIT", "SCHEDULED"]
    source: str
    destination: str
    sources: List[Distribution]
    destinations: List[Distribution]
    reference: str
    """Unique; a replay returns 409 TXN_DUPLICATE_REFERENCE."""
    currency: str
    description: str
    hash: str
    allow_overdraft: bool
    inflight: bool
    skip_queue: bool
    atomic: bool
    created_at: str
    effective_date: str | None
    scheduled_for: str
    inflight_expiry_date: str
    inflight_commit_date: str
    meta_data: dict[str, Any] | None


class RecordTransaction(TypedDict, total=False):
    amount: float
    """Major units. Send this or precise_amount, not both."""
    precise_amount: int
    """Minor units, as cents are. The one to use for money."""
    precision: int
    currency: str
    reference: str
    """Must be unique across the deployment."""
    source: str
    """Balance id or @indicator."""
    destination: str
    """Balance id or @indicator."""
    sources: List[Distribution]
    destinations: List[Distribution]
    allow_overdraft: bool
    overdraft_limit: float
    inflight: bool
    skip_queue: bool
    """Apply synchronously instead of returning QUEUED."""
    atomic: bool
    dry_run: bool
    description: str
    scheduled_for: str
    inflight_expiry_date: str
    inflight_commit_date: str
    effective_date: str
    meta_data: dict[str, Any]


class BulkTransactionRequest(TypedDict, total=False):
    transactions: List[RecordTransaction]
    inflight: bool
    atomic: bool
    run_async: bool
    skip_queue: bool
    dry_run: bool


class BulkTransactionResult(TypedDict, total=False):
    batch_id: str
    status: str
    transaction_count: int
    error: str


class InflightUpdate(TypedDict, total=False):
    status: Literal["commit", "void"]
    amount: float
    precise_amount: int
    skip_queue: bool
    reference: str
    dry_run: bool


class BulkInflightCommitItem(TypedDict, total=False):
    transaction_id: str
    amount: float
    precise_amount: int


class BulkInflightCommitRequest(TypedDict, total=False):
    transactions: List[BulkInflightCommitItem]
    skip_queue: bool
    dry_run: bool


class BulkInflightVoidRequest(TypedDict, total=False):
    transaction_ids: List[str]
    skip_queue: bool
    dry_run: bool


class WorkflowNode(TypedDict, total=False):
    id: str
    type: Literal["trigger", "action", "condition", "parallel", "delay"]
    name: str
    activity: str
    """Registered activity name for action nodes."""
    compensate: str
    """Activity that undoes this node; absent means irreversible."""
    condition: str
    """Comparison such as key == value."""
    duration: int
    """Nanoseconds, for delay nodes."""
    retry: dict[str, Any]
    config: dict[str, Any]
    position: dict[str, Any]


WorkflowEdge = TypedDict(
    "WorkflowEdge",
    {
        "from": "str",
        "to": "str",
        "condition": "str",
        "label": "str",
    },
    total=False,
)


class WorkflowDefinition(TypedDict, total=False):
    workflow_id: str
    name: str
    version: int
    status: Literal["draft", "active", "archived"]
    nodes: List[WorkflowNode]
    edges: List[WorkflowEdge]
    created_at: str


class CreateWorkflow(TypedDict, total=False):
    name: str
    nodes: List[WorkflowNode]
    edges: List[WorkflowEdge]


class UpdateWorkflow(TypedDict, total=False):
    name: str
    nodes: List[WorkflowNode]
    edges: List[WorkflowEdge]


class StartWorkflowRun(TypedDict, total=False):
    input: dict[str, Any]
    execute: Literal["inline", "async"]
    """async is the default."""


class WorkflowRun(TypedDict, total=False):
    run_id: str
    workflow_id: str
    version: int
    status: Literal["pending", "running", "completed", "failed", "compensating", "compensated", "cancelled"]
    current_node: str
    error: str
    input: dict[str, Any]
    context: dict[str, Any]
    created_at: str
    finished_at: str | None


class WorkflowStep(TypedDict, total=False):
    node_id: str
    attempt: int
    status: Literal["running", "succeeded", "failed", "compensated"]
    output: dict[str, Any]
    error: str
    idempotency_key: str
    started_at: str
    finished_at: str | None


class Identity(TypedDict, total=False):
    identity_id: str
    identity_type: str
    first_name: str
    last_name: str
    other_names: str
    gender: str
    dob: str
    email_address: str
    phone_number: str
    nationality: str
    organization_name: str
    category: str
    street: str
    country: str
    state: str
    post_code: str
    city: str
    created_at: str
    meta_data: dict[str, Any] | None


class CreateIdentity(TypedDict, total=False):
    identity_type: str
    first_name: str
    last_name: str
    other_names: str
    gender: str
    dob: str
    email_address: str
    phone_number: str
    nationality: str
    organization_name: str
    category: str
    street: str
    country: str
    state: str
    post_code: str
    city: str
    meta_data: dict[str, Any]


class TokenizeRequest(TypedDict, total=False):
    fields: List[str]


class DetokenizeRequest(TypedDict, total=False):
    fields: List[str]


class Account(TypedDict, total=False):
    account_id: str
    bank_name: str
    number: str
    currency: str
    identity_id: str
    ledger_id: str
    balance_id: str
    created_at: str
    meta_data: dict[str, Any] | None


class CreateAccount(TypedDict, total=False):
    bank_name: str
    number: str
    currency: str
    identity_id: str
    ledger_id: str
    balance_id: str
    meta_data: dict[str, Any]


class BalanceMonitor(TypedDict, total=False):
    monitor_id: str
    balance_id: str
    description: str
    created_at: str
    condition: MonitorCondition
    trigger: str
    condition_state: bool | None


class MonitorCondition(TypedDict, total=False):
    precision: int
    field: str
    operator: Literal[">", "<", ">=", "<=", "=", "!=", "=="]
    value: float
    precise_value: int


class CreateBalanceMonitor(TypedDict, total=False):
    balance_id: str
    condition: MonitorCondition
    call_back_url: str
    description: str
    trigger: str


class APIKey(TypedDict, total=False):
    api_key_id: str
    name: str
    owner: str
    scopes: List[str]
    expires_at: str
    created_at: str
    last_used_at: str | None


class CreateAPIKeyRequest(TypedDict, total=False):
    name: str
    """Cannot start with `console:`, which marks people signed in to the console."""
    scopes: List[str]
    owner: str
    expires_at: str


class Hook(TypedDict, total=False):
    id: str
    name: str
    url: str
    """Must be a public http(s) host; private addresses are refused."""
    type: Literal["PRE_TRANSACTION", "POST_TRANSACTION"]
    active: bool
    timeout: int
    """Seconds."""
    retry_count: int
    created_at: str
    last_run: str
    last_success: bool


class SourceConfig(TypedDict, total=False):
    url: str
    method: str
    headers: dict[str, Any]
    """Secret values are redacted on read."""
    records_path: str
    field_map: dict[str, Any]
    amount_format: Literal["plain", "br", "us", "minor"]
    """How amounts are written. Use minor for an integer in cents, where 1050 is 10.50."""
    outgoing: List[str]
    """Values of the direction field that mean money out, for an API that sends every amount positive."""
    pages: SourcePages
    period: SourcePeriod
    timeout_sec: int
    window_days: int
    """How many days back each pull asks for."""
    allowed_hosts: List[str]
    """Required for kind http; every hop is checked."""
    balance_id: str
    """The balance of your ledger that is this account at the bank, by its id or a name like @banco. The statement is then compared with what entered and left it, and no sales need to be imported."""


class SourcePages(TypedDict, total=False):
    by: Literal["page", "offset", "cursor", "last_id", "link"]
    param: str
    """The query parameter that changes. Not used by link."""
    start: int
    """The number of the first page. 1 when it is not said."""
    size_param: str
    size: int
    next: str
    """Path of the next cursor or link in the answer, or of the identifier in the last record. A link without it is read from the Link header."""


SourcePeriod = TypedDict(
    "SourcePeriod",
    {
        "from": "str",
        "to": "str",
        "format": "Literal['date', 'br', 'datetime', 'unix', 'unix_ms']",
    },
    total=False,
)


class SourcePreviewRequest(TypedDict, total=False):
    source_id: str
    """Uses the credential already stored for the headers sent masked."""
    config: SourceConfig
    currency: str
    precision: int
    detect: bool
    """Suggest what the configuration does not say."""


class SourcePreview(TypedDict, total=False):
    config: SourceConfig
    lists: List[PreviewList]
    fields: List[PreviewField]
    count: int
    """Records in the first page."""
    records: List[StatementLine]
    rejected_count: int
    rejected: List[RejectedLine]
    ask_cents: bool
    """No amount has a decimal. Only a person can say whether they are cents."""
    repeated_ids: int
    """Records nothing tells apart. Only one of each would be stored."""
    second_page: int | None
    """Records in the second page."""
    second_page_problem: Literal["same", "missing", "refused"]
    may_have_more: bool
    total: int
    """How many records the API says it has, when there are more than came."""


class PreviewList(TypedDict, total=False):
    path: str
    count: int


class PreviewField(TypedDict, total=False):
    path: str
    sample: str
    values: List[str]
    repeats: bool


class Source(TypedDict, total=False):
    source_id: str
    name: str
    kind: Literal["file", "http", "push", "abacatepay", "stripe", "mercadopago", "pagarme", "asaas"]
    config: SourceConfig
    currency: str
    precision: int
    active: bool
    created_at: str
    updated_at: str


class SourceRequest(TypedDict, total=False):
    name: str
    kind: Literal["file", "http", "push", "abacatepay", "stripe", "mercadopago", "pagarme", "asaas"]
    config: SourceConfig
    currency: str
    precision: int
    active: bool


class ConnectProviderRequest(TypedDict, total=False):
    token: str
    """Provider credential (API key, secret key or access token). It is probed before anything is stored."""
    name: str
    currency: str
    """Used by multi-currency connectors (Stripe, Mercado Pago); defaults to the provider's own currency."""
    balance_id: str
    """The balance of your ledger to compare with, by its id or a name like @banco."""


class ConnectProviderResponse(TypedDict, total=False):
    source: Source
    first_pull: dict[str, Any] | None
    """Summary of the first pull and match run; null when no ingest was started."""


class Ingest(TypedDict, total=False):
    ingest_id: str
    source_id: str
    status: Literal["pending", "running", "completed", "failed"]
    window_start: str | None
    window_end: str | None
    record_count: int
    skipped_count: int
    error: str
    created_at: str
    finished_at: str | None
    rejected_count: int
    """How many rows could not be read."""
    rejected: List[RejectedLine]
    """The first rows that could not be read."""


class RejectedLine(TypedDict, total=False):
    row: int
    """Row of the file, counted from 1. Absent when what arrived has no rows; the reason then names the movement."""
    reason: str


class StatementLine(TypedDict, total=False):
    record_id: str
    ingest_id: str
    source_id: str
    external_id: str
    reference: str
    amount: str
    """Decimal string at the source's precision."""
    amount_minor: str
    """Signed minor units as a string."""
    precision: int
    currency: str
    description: str
    occurred_at: str


class Run(TypedDict, total=False):
    run_id: str
    source_id: str
    ingest_id: str
    status: str
    config: dict[str, Any]
    matched: int
    review: int
    ambiguous: int
    unmatched: int
    record_count: int
    candidate_count: int
    error: str
    created_at: str
    finished_at: str | None


class RunRequest(TypedDict, total=False):
    ingest_id: str
    tolerance: str
    """Decimal string, in major units."""
    window_sec: int
    min_score: int
    auto_score: int
    allow_groups: bool
    max_group_size: int
    require_reference: bool
    """Keep for review what only the amount and the day tie together. Without it, a line and an entry with the same amount match on their own when both sides have the same number of them in those days."""


class Signal(TypedDict, total=False):
    name: Literal["reference", "amount", "date", "description", "group", "only", "ambiguity"]
    points: int
    detail: str


class Pair(TypedDict, total=False):
    pair_id: str
    run_id: str
    source_id: str
    record_id: str
    external_id: str
    internal_ids: List[str]
    ledger_entries: List[LedgerEntry]
    score: int
    status: Literal["matched", "review", "ambiguous", "confirmed", "rejected"]
    signals: List[Signal]
    amount_diff: str
    time_diff_sec: int
    grouped: bool
    reviewed_by: str
    reviewed_by_key: str
    """API key that authenticated the decision; empty for the master key."""
    reviewed_at: str | None
    created_at: str


class Payment(TypedDict, total=False):
    currency: str
    gross: str
    """What the customer paid."""
    fee: str
    """What the provider kept."""
    refunded: str
    disputed: str
    """Taken back by a chargeback and not returned."""
    other: str
    """Lines of another kind, like an anticipation."""
    net: str
    source_id: str
    provider: str
    payment_id: str
    """The provider's identifier."""
    reference: str
    description: str
    method: str
    status: Literal["paid", "partially_refunded", "refunded", "disputed", "charges_only", "pending", "overdue", "receivable", "failed"]
    open: str
    """What did not arrive yet, like instalments to come. Not in net."""
    due_at: str | None
    as_of: str | None
    """When the provider said what is open."""
    occurred_at: str
    updated_at: str
    book: Literal["recorded", "review", "missing", "unchecked"]
    """What the latest run says, fees aside."""
    movements: List[PaymentMovement]


class PaymentMovement(TypedDict, total=False):
    record_id: str
    movement: Literal["payment", "fee", "refund", "dispute", "payout", "other"]
    description: str
    amount: str
    """Signed."""
    occurred_at: str
    book: Literal["recorded", "review", "missing", "unchecked"]
    internal_ids: List[str]
    ledger_entries: List[LedgerEntry]


class PaymentTotal(TypedDict, total=False):
    currency: str
    gross: str
    """What the customer paid."""
    fee: str
    """What the provider kept."""
    refunded: str
    disputed: str
    """Taken back by a chargeback and not returned."""
    other: str
    """Lines of another kind, like an anticipation."""
    net: str
    count: int
    """How many moved money."""
    pending: str
    """Waiting for the customer. Not in net, like the two below."""
    overdue: str
    receivable: str
    """Paid by the customer, and still with the provider."""


class OpenPayment(TypedDict, total=False):
    payment_id: str
    status: Literal["pending", "overdue", "receivable", "failed"]
    amount: str
    reference: str
    description: str
    method: str
    created_at: str
    due_at: str


class LedgerEntry(TypedDict, total=False):
    internal_id: str
    external_id: str
    """The client's own identifier, or one derived from the row when the file had none."""
    reference: str
    description: str
    occurred_at: str


class ReviewRequest(TypedDict, total=False):
    decision: Literal["confirmed", "rejected"]
    reviewer: str
    """The declaration; a named key stands in when empty."""


class Finding(TypedDict, total=False):
    exception_id: str
    run_id: str
    source_id: str
    kind: Literal["missing_in_ledger", "orphan_in_ledger", "ambiguous_match", "amount_mismatch", "date_mismatch"]
    severity: Literal["high", "medium", "low"]
    record_id: str
    external_id: str
    internal_ids: List[str]
    ledger_entries: List[LedgerEntry]
    amount: str
    amount_minor: str
    currency: str
    precision: int
    occurred_at: str
    explanation: str
    suggestion: str
    status: Literal["open", "resolved", "ignored"]
    resolution: str
    resolved_by: str
    resolved_by_key: str
    resolved_at: str | None
    created_at: str


class CaseRow(TypedDict, total=False):
    id: str
    external_id: str
    reference: str
    description: str
    occurred_at: str
    amount: str
    currency: str


class Case(TypedDict, total=False):
    case_id: str
    """Unique inside the run."""
    run_id: str
    kind: Literal["amount_differs", "repeated_in_statement", "repeated_in_ledger", "not_in_statement", "not_in_ledger", "ambiguous", "dates_apart"]
    status: Literal["open", "decided"]
    severity: Literal["high", "medium", "low"]
    title: str
    """In Brazilian Portuguese."""
    explanation: str
    """In Brazilian Portuguese."""
    suggestion: str
    """In Brazilian Portuguese."""
    statement: List[CaseRow]
    statement_count: int
    ledger: List[CaseRow]
    ledger_count: int
    exception_ids: List[str]
    unrecorded: str
    """Money the statement moved and the ledger does not explain."""
    unconfirmed: str
    """Money the ledger claims and the statement does not show."""
    currency: str
    money_in: bool
    causes: List[CaseCause]
    """Why the difference is there, the surest first. Worked out from the rows alone, so the same files always have the same causes. Empty when nothing fits."""
    decision: dict[str, Any]
    """The latest decision on the findings of the case."""
    created_at: str


class CaseCause(TypedDict, total=False):
    kind: Literal["fee", "refund", "returned", "paid_together", "fee_withheld", "typing_error", "opposite_direction", "installment", "still_to_come"]
    certainty: Literal["proved", "likely"]
    """Proved when the statement itself says it or when it would fit by chance less than once in 500 times."""
    title: str
    """In Brazilian Portuguese."""
    explanation: str
    """In Brazilian Portuguese."""
    suggestion: str
    """In Brazilian Portuguese."""
    statement: List[CaseRow]
    """The rows that prove it and are not in the case."""
    statement_count: int
    ledger: List[CaseRow]
    """The rows that prove it and are not in the case."""
    ledger_count: int
    exception_ids: List[str]
    """Findings of other cases that this cause explains too."""


class CaseSummary(TypedDict, total=False):
    run_id: str
    open: int
    decided: int
    explained: int
    """Open cases that have a cause."""
    totals: List[dict[str, Any]]
    """The money of the open cases, by direction and side."""
    offsetting: bool
    """The open differences cancel out, so the balances agree and the money does not."""


class ResolveFindingRequest(TypedDict, total=False):
    status: Literal["resolved", "ignored"]
    resolution: str
    reviewer: str
    """The declaration; a named key stands in when empty."""


class ResolveFindingsRequest(TypedDict, total=False):
    status: Literal["resolved", "ignored"]
    resolution: str
    reviewer: str
    """The declaration; a named key stands in when empty."""
    exception_ids: List[str]


class ResolveFindingsResult(TypedDict, total=False):
    run_id: str
    status: Literal["resolved", "ignored"]
    requested: int
    """Distinct findings in the request."""
    changed: int
    skipped: int
    """Not open, or not findings of this run. They were not changed."""
    resolved_by: str
    resolved_by_key: str
    resolved_at: str


class FindingSummary(TypedDict, total=False):
    open: int
    by_severity: dict[str, Any]


class AdjustmentRule(TypedDict, total=False):
    rule_id: str
    name: str
    source_id: str
    kind: str
    ledger_account: str
    offset_account: str
    memo: str
    max_amount: str
    approvers: List[str]
    active: bool
    created_at: str
    updated_at: str


class AdjustmentRuleRequest(TypedDict, total=False):
    name: str
    source_id: str
    kind: str
    ledger_account: str
    offset_account: str
    memo: str
    max_amount: str
    approvers: List[str]
    active: bool


class PrepareAdjustmentRequest(TypedDict, total=False):
    rule_id: str


class ApproveAdjustmentRequest(TypedDict, total=False):
    approver: str
    """Ignored for a person signed in to the console, who is looked up by email."""


class RejectAdjustmentRequest(TypedDict, total=False):
    reviewer: str
    reason: str


class AdjustmentLine(TypedDict, total=False):
    account: str
    amount: str
    amount_minor: str


class AdjustmentDraft(TypedDict, total=False):
    adjustment_id: str
    exception_id: str
    run_id: str
    source_id: str
    rule_id: str
    kind: str
    currency: str
    precision: int
    ledger_account: str
    amount: str
    amount_minor: str
    lines: List[AdjustmentLine]
    memo: str
    posting_date: str
    status: str
    prepared_at: str
    approved_by: str
    approved_at: str | None
    rejection: str
    rejected_by: str
    rejected_at: str | None


class Close(TypedDict, total=False):
    close_id: str
    run_id: str
    source_id: str
    currency: str
    precision: int
    period_start: str
    period_end: str
    statement_total: str
    ledger_total: str
    difference: str
    adjustment_total: str
    residual: str
    balanced: bool
    matched: int
    auto_matched: int
    """Pairs the matcher accepted without a human in the loop."""
    review: int
    ambiguous: int
    unmatched: int
    exceptions_total: int
    exceptions_open: int
    exceptions_high: int
    exceptions_medium: int
    exceptions_low: int
    adjustments_draft: int
    adjustments_approved: int
    adjustments_rejected: int
    open_exception_ids: List[str]
    approved_adjustment_ids: List[str]
    note: str
    closed_by: str
    closed_by_key: str
    closed_at: str
    status: str


class CloseRequest(TypedDict, total=False):
    closed_by: str
    """The declaration; a named key stands in when empty."""
    note: str
    """Required when the residual is not zero."""


class QueryFilter(TypedDict, total=False):
    field: str
    operator: Literal["eq", "ne", "gt", "gte", "lt", "lte", "in", "between", "like", "ilike", "isnull", "isnotnull"]
    value: dict[str, Any]
    """Scalar or list, depending on the operator."""
    values: List[str]


class FilterRequest(TypedDict, total=False):
    filters: List[QueryFilter]
    logical_operator: Literal["and", "or"]
    limit: int
    offset: int
    sort_by: str
    sort_order: Literal["asc", "desc"]
    include_count: bool


class FilterResponse(TypedDict, total=False):
    data: dict[str, Any]
    """The filtered rows, typed by the endpoint."""
    total_count: int | None


class SearchRequest(TypedDict, total=False):
    q: str
    query_by: str
    filter_by: str
    sort_by: str
    facet_by: str
    max_facet_values: int
    per_page: int
    page: int
    prefix: bool
    num_typos: int


class SearchResponse(TypedDict, total=False):
    found: int
    out_of: int
    page: int
    search_time_ms: int
    hits: List[dict[str, Any]]


class MultiSearchRequest(TypedDict, total=False):
    searches: List[SearchRequest]


class MultiSearchResponse(TypedDict, total=False):
    results: List[SearchResponse]


class MetadataRequest(TypedDict, total=False):
    meta_data: dict[str, Any]


class MetadataResponse(TypedDict, total=False):
    meta_data: dict[str, Any]


class Ledgers:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def list(self, *, limit: int | None = None, offset: int | None = None, logical_operator: Literal["and", "or"] | None = None, **filters: Any) -> List[Ledger]:
        """Get All Ledgers. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`."""
        return cast("List[Ledger]", self._api.call("GET", "/ledgers", query={"limit": limit, "offset": offset, "logical_operator": logical_operator, **filters}))

    def list_all(self, *, limit: int | None = None, logical_operator: Literal["and", "or"] | None = None, **filters: Any) -> Iterator[Ledger]:
        """The same as list, one after the other, page after page."""
        return pages(lambda size, start: self.list(logical_operator=logical_operator, **filters, limit=size, offset=start), limit)

    def create(self, body: CreateLedger) -> Ledger:
        """Create Ledger. The ledger belongs to the account of the key, and only its keys see it. An account may have up to 100; `LGR_ACCOUNT_LIMIT` after that."""
        return cast("Ledger", self._api.call("POST", "/ledgers", body=body))

    def get(self, id: str) -> Ledger:
        """Get Ledger."""
        return cast("Ledger", self._api.call("GET", f"/ledgers/{seg(id)}"))

    def rename(self, id: str, body: UpdateLedger) -> Ledger:
        """Update Ledger."""
        return cast("Ledger", self._api.call("PUT", f"/ledgers/{seg(id)}", body=body))

    def search(self, body: FilterRequest) -> FilterResponse:
        """Filter Ledgers."""
        return cast("FilterResponse", self._api.call("POST", "/ledgers/filter", body=body))


class Balances:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def list(self, *, limit: int | None = None, offset: int | None = None, logical_operator: Literal["and", "or"] | None = None, **filters: Any) -> List[Balance]:
        """Get Balances. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`."""
        return cast("List[Balance]", self._api.call("GET", "/balances", query={"limit": limit, "offset": offset, "logical_operator": logical_operator, **filters}))

    def list_all(self, *, limit: int | None = None, logical_operator: Literal["and", "or"] | None = None, **filters: Any) -> Iterator[Balance]:
        """The same as list, one after the other, page after page."""
        return pages(lambda size, start: self.list(logical_operator=logical_operator, **filters, limit=size, offset=start), limit)

    def create(self, body: CreateBalance) -> Balance:
        """Create Balance. The ledger and the identity must belong to the account of the key. An account's `indicator` is its own, so two accounts may both have `@caixa`. `track_fund_lineage` is not available to accounts created by sign-up."""
        return cast("Balance", self._api.call("POST", "/balances", body=body))

    def get(self, id: str, *, include: List[str] | None = None, with_queued: bool | None = None) -> Balance:
        """Get Balance."""
        return cast("Balance", self._api.call("GET", f"/balances/{seg(id)}", query={"include": include, "with_queued": with_queued}))

    def by_name(self, indicator: str, currency: str) -> Balance:
        """Get Balance By Indicator. Finds the balance among those of the account of the key."""
        return cast("Balance", self._api.call("GET", f"/balances/indicator/{seg(indicator)}/currency/{seg(currency)}"))

    def at(self, id: str, *, timestamp: str | None = None, from_source: str | None = None) -> Balance:
        """Get Balance At Time."""
        return cast("Balance", self._api.call("GET", f"/balances/{seg(id)}/at", query={"timestamp": timestamp, "from_source": from_source}))

    def search(self, body: FilterRequest) -> FilterResponse:
        """Filter Balances."""
        return cast("FilterResponse", self._api.call("POST", "/balances/filter", body=body))

    def set_identity(self, id: str, body: UpdateBalanceIdentity) -> Balance:
        """Update Balance Identity."""
        return cast("Balance", self._api.call("PUT", f"/balances/{seg(id)}/identity", body=body))

    def lineage(self, id: str) -> dict[str, Any]:
        """Get Balance Lineage."""
        return cast("dict[str, Any]", self._api.call("GET", f"/balances/{seg(id)}/lineage"))

    def snapshot(self, body: dict[str, Any], *, batch_size: int | None = None) -> dict[str, Any]:
        """Take Balance Snapshots."""
        return cast("dict[str, Any]", self._api.call("POST", "/balances-snapshots", body=body, query={"batch_size": batch_size}))


class Transactions:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def list(self, *, limit: int | None = None, offset: int | None = None, logical_operator: Literal["and", "or"] | None = None, **filters: Any) -> List[Transaction]:
        """Get All Transactions. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`."""
        return cast("List[Transaction]", self._api.call("GET", "/transactions", query={"limit": limit, "offset": offset, "logical_operator": logical_operator, **filters}))

    def list_all(self, *, limit: int | None = None, logical_operator: Literal["and", "or"] | None = None, **filters: Any) -> Iterator[Transaction]:
        """The same as list, one after the other, page after page."""
        return pages(lambda size, start: self.list(logical_operator=logical_operator, **filters, limit=size, offset=start), limit)

    def create(self, body: RecordTransaction) -> Transaction:
        """Queue Transaction."""
        return cast("Transaction", self._api.call("POST", "/transactions", body=body))

    def get(self, id: str) -> Transaction:
        """Get Transaction."""
        return cast("Transaction", self._api.call("GET", f"/transactions/{seg(id)}"))

    def by_reference(self, reference: str) -> Transaction:
        """Get Transaction By Ref."""
        return cast("Transaction", self._api.call("GET", f"/transactions/reference/{seg(reference)}"))

    def search(self, body: FilterRequest) -> FilterResponse:
        """Filter Transactions."""
        return cast("FilterResponse", self._api.call("POST", "/transactions/filter", body=body))

    def refund(self, id: str, body: dict[str, Any]) -> Transaction:
        """Refund Transaction."""
        return cast("Transaction", self._api.call("POST", f"/refund-transaction/{seg(id)}", body=body))

    def settle(self, tx_id: str, body: InflightUpdate) -> Transaction:
        """Update Inflight Status."""
        return cast("Transaction", self._api.call("PUT", f"/transactions/inflight/{seg(tx_id)}", body=body))

    def create_many(self, body: BulkTransactionRequest) -> BulkTransactionResult:
        """Create Bulk Transactions."""
        return cast("BulkTransactionResult", self._api.call("POST", "/transactions/bulk", body=body))

    def commit_many(self, body: BulkInflightCommitRequest) -> dict[str, Any]:
        """Bulk Commit Inflight."""
        return cast("dict[str, Any]", self._api.call("POST", "/transactions/inflight/bulk/commit", body=body))

    def void_many(self, body: BulkInflightVoidRequest) -> dict[str, Any]:
        """Bulk Void Inflight."""
        return cast("dict[str, Any]", self._api.call("POST", "/transactions/inflight/bulk/void", body=body))

    def lineage(self, id: str) -> dict[str, Any]:
        """Get Transaction Lineage."""
        return cast("dict[str, Any]", self._api.call("GET", f"/transactions/{seg(id)}/lineage"))

    def recover(self, body: dict[str, Any], *, threshold: str | None = None) -> dict[str, Any]:
        """Recover Queued Transactions."""
        return cast("dict[str, Any]", self._api.call("POST", "/transactions/recover", body=body, query={"threshold": threshold}))


class Identities:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def list(self, *, limit: int | None = None, offset: int | None = None, logical_operator: Literal["and", "or"] | None = None, **filters: Any) -> List[Identity]:
        """Get All Identities. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`."""
        return cast("List[Identity]", self._api.call("GET", "/identities", query={"limit": limit, "offset": offset, "logical_operator": logical_operator, **filters}))

    def list_all(self, *, limit: int | None = None, logical_operator: Literal["and", "or"] | None = None, **filters: Any) -> Iterator[Identity]:
        """The same as list, one after the other, page after page."""
        return pages(lambda size, start: self.list(logical_operator=logical_operator, **filters, limit=size, offset=start), limit)

    def create(self, body: CreateIdentity) -> Identity:
        """Create Identity. The identity belongs to the account of the key, and only its keys see it."""
        return cast("Identity", self._api.call("POST", "/identities", body=body))

    def get(self, id: str) -> Identity:
        """Get Identity."""
        return cast("Identity", self._api.call("GET", f"/identities/{seg(id)}"))

    def update(self, id: str, body: CreateIdentity) -> Identity:
        """Update Identity."""
        return cast("Identity", self._api.call("PUT", f"/identities/{seg(id)}", body=body))

    def delete(self, id: str) -> dict[str, Any]:
        """Delete Identity."""
        return cast("dict[str, Any]", self._api.call("DELETE", f"/identities/{seg(id)}"))

    def search(self, body: FilterRequest) -> FilterResponse:
        """Filter Identities."""
        return cast("FilterResponse", self._api.call("POST", "/identities/filter", body=body))

    def protected_fields(self, id: str) -> List[str]:
        """Get Tokenized Fields."""
        return cast("List[str]", self._api.call("GET", f"/identities/{seg(id)}/tokenized-fields"))

    def protect(self, id: str, body: TokenizeRequest) -> dict[str, Any]:
        """Tokenize Identity."""
        return cast("dict[str, Any]", self._api.call("POST", f"/identities/{seg(id)}/tokenize", body=body))

    def protect_field(self, id: str, field: str, body: dict[str, Any]) -> dict[str, Any]:
        """Tokenize Identity Field."""
        return cast("dict[str, Any]", self._api.call("POST", f"/identities/{seg(id)}/tokenize/{seg(field)}", body=body))

    def reveal(self, id: str, body: DetokenizeRequest) -> dict[str, Any]:
        """Detokenize Identity. Needs an API key of the operator. A console session is refused, even an owner's."""
        return cast("dict[str, Any]", self._api.call("POST", f"/identities/{seg(id)}/detokenize", body=body))

    def reveal_field(self, id: str, field: str) -> dict[str, Any]:
        """Detokenize Identity Field. Needs an API key of the operator. A console session is refused, even an owner's."""
        return cast("dict[str, Any]", self._api.call("GET", f"/identities/{seg(id)}/detokenize/{seg(field)}"))


class Accounts:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def list(self, *, limit: int | None = None, offset: int | None = None, logical_operator: Literal["and", "or"] | None = None, **filters: Any) -> List[Account]:
        """Get All Accounts. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`."""
        return cast("List[Account]", self._api.call("GET", "/accounts", query={"limit": limit, "offset": offset, "logical_operator": logical_operator, **filters}))

    def list_all(self, *, limit: int | None = None, logical_operator: Literal["and", "or"] | None = None, **filters: Any) -> Iterator[Account]:
        """The same as list, one after the other, page after page."""
        return pages(lambda size, start: self.list(logical_operator=logical_operator, **filters, limit=size, offset=start), limit)

    def create(self, body: CreateAccount) -> Account:
        """Create Account."""
        return cast("Account", self._api.call("POST", "/accounts", body=body))

    def get(self, id: str, *, include: List[str] | None = None) -> Account:
        """Get Account."""
        return cast("Account", self._api.call("GET", f"/accounts/{seg(id)}", query={"include": include}))

    def search(self, body: FilterRequest) -> FilterResponse:
        """Filter Accounts."""
        return cast("FilterResponse", self._api.call("POST", "/accounts/filter", body=body))


class Monitors:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def list(self) -> List[BalanceMonitor]:
        """Get All Balance Monitors."""
        return cast("List[BalanceMonitor]", self._api.call("GET", "/balance-monitors"))

    def create(self, body: CreateBalanceMonitor) -> BalanceMonitor:
        """Create Balance Monitor."""
        return cast("BalanceMonitor", self._api.call("POST", "/balance-monitors", body=body))

    def get(self, id: str) -> BalanceMonitor:
        """Get Balance Monitor."""
        return cast("BalanceMonitor", self._api.call("GET", f"/balance-monitors/{seg(id)}"))

    def of_balance(self, balance_id: str) -> List[BalanceMonitor]:
        """Get Balance Monitors By Balance ID."""
        return cast("List[BalanceMonitor]", self._api.call("GET", f"/balance-monitors/balances/{seg(balance_id)}"))

    def update(self, id: str, body: CreateBalanceMonitor) -> BalanceMonitor:
        """Update Balance Monitor."""
        return cast("BalanceMonitor", self._api.call("PUT", f"/balance-monitors/{seg(id)}", body=body))

    def delete(self, id: str) -> dict[str, Any]:
        """Delete Balance Monitor."""
        return cast("dict[str, Any]", self._api.call("DELETE", f"/balance-monitors/{seg(id)}"))


class Hooks:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def list(self, *, type: Literal["PRE_TRANSACTION", "POST_TRANSACTION"] | None = None) -> List[Hook]:
        """List Hooks."""
        return cast("List[Hook]", self._api.call("GET", "/hooks", query={"type": type}))

    def create(self, body: Hook) -> Hook:
        """Register Hook."""
        return cast("Hook", self._api.call("POST", "/hooks", body=body))

    def get(self, id: str) -> Hook:
        """Get Hook."""
        return cast("Hook", self._api.call("GET", f"/hooks/{seg(id)}"))

    def update(self, id: str, body: Hook) -> Hook:
        """Update Hook."""
        return cast("Hook", self._api.call("PUT", f"/hooks/{seg(id)}", body=body))

    def delete(self, id: str) -> dict[str, Any]:
        """Delete Hook."""
        return cast("dict[str, Any]", self._api.call("DELETE", f"/hooks/{seg(id)}"))


class Metadata:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def update(self, entity_id: str, body: MetadataRequest) -> MetadataResponse:
        """Update Metadata."""
        return cast("MetadataResponse", self._api.call("POST", f"/{seg(entity_id)}/metadata", body=body))


class ApiKeys:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def list(self, *, owner: str | None = None) -> List[APIKey]:
        """List API Keys."""
        return cast("List[APIKey]", self._api.call("GET", "/api-keys", query={"owner": owner}))

    def create(self, body: CreateAPIKeyRequest) -> APIKey:
        """Create API Key. A caller other than the master key grants at most its own scopes, until its own expiry. A person signed in to the console grants no `api-keys` scope, for up to one year, and the key is revoked when they lose their access."""
        return cast("APIKey", self._api.call("POST", "/api-keys", body=body))

    def revoke(self, id: str) -> dict[str, Any]:
        """Revoke API Key."""
        return cast("dict[str, Any]", self._api.call("DELETE", f"/api-keys/{seg(id)}"))


class Sources:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def list(self, *, active: Literal["true", "false"] | None = None, limit: int | None = None, offset: int | None = None) -> List[Source]:
        """Get Reconciliation Sources."""
        return cast("List[Source]", self._api.call("GET", "/reconciliation/sources", query={"active": active, "limit": limit, "offset": offset}))

    def list_all(self, *, active: Literal["true", "false"] | None = None, limit: int | None = None) -> Iterator[Source]:
        """The same as list, one after the other, page after page."""
        return pages(lambda size, start: self.list(active=active, limit=size, offset=start), limit)

    def create(self, body: SourceRequest) -> Source:
        """Create Reconciliation Source."""
        return cast("Source", self._api.call("POST", "/reconciliation/sources", body=body))

    def get(self, id: str) -> Source:
        """Get Reconciliation Source."""
        return cast("Source", self._api.call("GET", f"/reconciliation/sources/{seg(id)}"))

    def update(self, id: str, body: SourceRequest) -> Source:
        """Update Reconciliation Source. A header value sent back as `********` keeps the stored one, as long as `kind`, the scheme, host and port of `url` and the set of `allowed_hosts` stay the same. Otherwise the answer is 400 and the value has to be sent again."""
        return cast("Source", self._api.call("PUT", f"/reconciliation/sources/{seg(id)}", body=body))

    def upload(self, id: str, file: Upload) -> Ingest:
        """Upload To Reconciliation Source."""
        return cast("Ingest", self._api.call("POST", f"/reconciliation/sources/{seg(id)}/upload", file=file))

    def push(self, id: str, body: dict[str, Any]) -> Ingest:
        """Push To Reconciliation Source. Each line may say which payment it is part of, with `payment_id`, `movement` (payment, fee, refund, dispute, payout or other) and `method`. Those payments then appear in `/reconciliation/payments`."""
        return cast("Ingest", self._api.call("POST", f"/reconciliation/sources/{seg(id)}/records", body=body))

    def pull(self, id: str, body: dict[str, Any]) -> Ingest:
        """Pull Reconciliation Source."""
        return cast("Ingest", self._api.call("POST", f"/reconciliation/sources/{seg(id)}/pull", body=body))

    def preview(self, body: SourcePreviewRequest) -> SourcePreview:
        """Try an API before connecting it. Asks the API of an http source once, and a few times more to find out how it hands out its pages. Nothing is stored. With `detect`, what the configuration does not say is suggested: where the list is, which field is which, how the next page and the days are asked for."""
        return cast("SourcePreview", self._api.call("POST", "/reconciliation/sources/preview", body=body))

    def match(self, id: str, body: RunRequest) -> Run:
        """Start Reconciliation Match."""
        return cast("Run", self._api.call("POST", f"/reconciliation/sources/{seg(id)}/match", body=body))

    def set_fees(self, id: str, body: dict[str, Any]) -> dict[str, Any]:
        """Set Reconciliation Source Fees."""
        return cast("dict[str, Any]", self._api.call("PUT", f"/reconciliation/sources/{seg(id)}/fees", body=body))

    def set_open_payments(self, id: str, body: List[OpenPayment]) -> dict[str, Any]:
        """Replace Reconciliation Open Payments. The charges of a source that moved no money yet, in place of the ones sent before. Tract asks the providers it connects to by itself; this is for a system of your own. One bad item refuses all of them."""
        return cast("dict[str, Any]", self._api.call("PUT", f"/reconciliation/sources/{seg(id)}/open-payments", body=body))

    def connect_asaas(self, body: ConnectProviderRequest) -> ConnectProviderResponse:
        """Connect Asaas."""
        return cast("ConnectProviderResponse", self._api.call("POST", "/reconciliation/connect/asaas", body=body))

    def connect_mercado_pago(self, body: ConnectProviderRequest) -> ConnectProviderResponse:
        """Connect Mercado Pago."""
        return cast("ConnectProviderResponse", self._api.call("POST", "/reconciliation/connect/mercadopago", body=body))

    def connect_pagar_me(self, body: ConnectProviderRequest) -> ConnectProviderResponse:
        """Connect Pagar.me."""
        return cast("ConnectProviderResponse", self._api.call("POST", "/reconciliation/connect/pagarme", body=body))

    def connect_stripe(self, body: ConnectProviderRequest) -> ConnectProviderResponse:
        """Connect Stripe."""
        return cast("ConnectProviderResponse", self._api.call("POST", "/reconciliation/connect/stripe", body=body))

    def connect_abacate_pay(self, body: ConnectProviderRequest) -> ConnectProviderResponse:
        """Connect Abacate Pay."""
        return cast("ConnectProviderResponse", self._api.call("POST", "/reconciliation/connect/abacatepay", body=body))


class Statements:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def list(self, *, source_id: str | None = None, status: str | None = None, limit: int | None = None, offset: int | None = None) -> List[Ingest]:
        """Get Reconciliation Ingests."""
        return cast("List[Ingest]", self._api.call("GET", "/reconciliation/ingests", query={"source_id": source_id, "status": status, "limit": limit, "offset": offset}))

    def list_all(self, *, source_id: str | None = None, status: str | None = None, limit: int | None = None) -> Iterator[Ingest]:
        """The same as list, one after the other, page after page."""
        return pages(lambda size, start: self.list(source_id=source_id, status=status, limit=size, offset=start), limit)

    def get(self, id: str) -> Ingest:
        """Get Reconciliation Ingest."""
        return cast("Ingest", self._api.call("GET", f"/reconciliation/ingests/{seg(id)}"))

    def lines(self, id: str, *, limit: int | None = None, offset: int | None = None) -> List[StatementLine]:
        """Get Reconciliation Ingest Records."""
        return cast("List[StatementLine]", self._api.call("GET", f"/reconciliation/ingests/{seg(id)}/records", query={"limit": limit, "offset": offset}))

    def lines_all(self, id: str, *, limit: int | None = None) -> Iterator[StatementLine]:
        """The same as lines, one after the other, page after page."""
        return pages(lambda size, start: self.lines(id, limit=size, offset=start), limit)


class Book:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def push(self, body: dict[str, Any]) -> dict[str, Any]:
        """Push Reconciliation Ledger Entries."""
        return cast("dict[str, Any]", self._api.call("POST", "/reconciliation/ledger/entries", body=body))

    def upload(self, file: Upload, *, currency: str, precision: int, label: str | None = None, amount_format: Literal["plain", "br", "us"] | None = None, field_map: str | None = None) -> BookImport:
        """Import Reconciliation Ledger."""
        return cast("BookImport", self._api.call("POST", "/reconciliation/ledger/import", file=file, form={"currency": currency, "precision": precision, "label": label, "amount_format": amount_format, "field_map": field_map}))


class Runs:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def list(self, *, source_id: str | None = None, status: str | None = None, limit: int | None = None, offset: int | None = None) -> List[Run]:
        """Get Reconciliation Runs."""
        return cast("List[Run]", self._api.call("GET", "/reconciliation/runs", query={"source_id": source_id, "status": status, "limit": limit, "offset": offset}))

    def list_all(self, *, source_id: str | None = None, status: str | None = None, limit: int | None = None) -> Iterator[Run]:
        """The same as list, one after the other, page after page."""
        return pages(lambda size, start: self.list(source_id=source_id, status=status, limit=size, offset=start), limit)

    def get(self, id: str) -> Run:
        """Get Reconciliation Run."""
        return cast("Run", self._api.call("GET", f"/reconciliation/runs/{seg(id)}"))

    def pairs(self, id: str, *, status: str | None = None, limit: int | None = None, offset: int | None = None) -> List[Pair]:
        """Get Reconciliation Run Pairs."""
        return cast("List[Pair]", self._api.call("GET", f"/reconciliation/runs/{seg(id)}/pairs", query={"status": status, "limit": limit, "offset": offset}))

    def pairs_all(self, id: str, *, status: str | None = None, limit: int | None = None) -> Iterator[Pair]:
        """The same as pairs, one after the other, page after page."""
        return pages(lambda size, start: self.pairs(id, status=status, limit=size, offset=start), limit)

    def findings(self, id: str, *, status: str | None = None, kind: str | None = None, limit: int | None = None, offset: int | None = None) -> List[Finding]:
        """Get Reconciliation Run Exceptions."""
        return cast("List[Finding]", self._api.call("GET", f"/reconciliation/runs/{seg(id)}/exceptions", query={"status": status, "kind": kind, "limit": limit, "offset": offset}))

    def findings_all(self, id: str, *, status: str | None = None, kind: str | None = None, limit: int | None = None) -> Iterator[Finding]:
        """The same as findings, one after the other, page after page."""
        return pages(lambda size, start: self.findings(id, status=status, kind=kind, limit=size, offset=start), limit)

    def finding_summary(self, id: str) -> FindingSummary:
        """Get Reconciliation Exception Summary."""
        return cast("FindingSummary", self._api.call("GET", f"/reconciliation/runs/{seg(id)}/exceptions/summary"))

    def cases(self, id: str, *, status: Literal["open", "decided"] | None = None, limit: int | None = None, offset: int | None = None) -> List[Case]:
        """Get Reconciliation Run Cases. The findings of a run put together by what happened, with the rows of both sides and the money in each. One wrong amount is one case and two findings. The most serious come first. A case is open while any of its findings is, so it is decided by resolving `exception_ids`. Runs from before cases were kept have none."""
        return cast("List[Case]", self._api.call("GET", f"/reconciliation/runs/{seg(id)}/cases", query={"status": status, "limit": limit, "offset": offset}))

    def cases_all(self, id: str, *, status: Literal["open", "decided"] | None = None, limit: int | None = None) -> Iterator[Case]:
        """The same as cases, one after the other, page after page."""
        return pages(lambda size, start: self.cases(id, status=status, limit=size, offset=start), limit)

    def case_summary(self, id: str) -> CaseSummary:
        """Get Reconciliation Case Summary. How many cases are open and how much money is in them, by direction."""
        return cast("CaseSummary", self._api.call("GET", f"/reconciliation/runs/{seg(id)}/cases/summary"))

    def fees(self, id: str) -> dict[str, Any]:
        """Get Reconciliation Run Fees."""
        return cast("dict[str, Any]", self._api.call("GET", f"/reconciliation/runs/{seg(id)}/fees"))

    def resolve_findings(self, id: str, body: ResolveFindingsRequest) -> ResolveFindingsResult:
        """Resolve Reconciliation Exceptions. Records the same decision on several findings of one run, all in one step, with the audit fields of a single resolution. Findings that are not open, or not of this run, are left as they are and counted as skipped, so a caller has to compare `changed` with `requested`."""
        return cast("ResolveFindingsResult", self._api.call("POST", f"/reconciliation/runs/{seg(id)}/exceptions/resolve", body=body))

    def close(self, id: str, body: CloseRequest) -> Close:
        """Close Reconciliation Run."""
        return cast("Close", self._api.call("POST", f"/reconciliation/runs/{seg(id)}/close", body=body))

    def get_close(self, id: str) -> Close:
        """Get Reconciliation Run Close."""
        return cast("Close", self._api.call("GET", f"/reconciliation/runs/{seg(id)}/close"))


class Pairs:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def get(self, id: str) -> Pair:
        """Get Reconciliation Pair."""
        return cast("Pair", self._api.call("GET", f"/reconciliation/pairs/{seg(id)}"))

    def review(self, id: str, body: ReviewRequest) -> Pair:
        """Review Reconciliation Pair."""
        return cast("Pair", self._api.call("POST", f"/reconciliation/pairs/{seg(id)}/review", body=body))


class Findings:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def get(self, id: str) -> Finding:
        """Get Reconciliation Exception."""
        return cast("Finding", self._api.call("GET", f"/reconciliation/exceptions/{seg(id)}"))

    def resolve(self, id: str, body: ResolveFindingRequest) -> Finding:
        """Resolve Reconciliation Exception."""
        return cast("Finding", self._api.call("POST", f"/reconciliation/exceptions/{seg(id)}/resolve", body=body))

    def adjustments(self, id: str) -> List[AdjustmentDraft]:
        """Get Reconciliation Exception Adjustments."""
        return cast("List[AdjustmentDraft]", self._api.call("GET", f"/reconciliation/exceptions/{seg(id)}/adjustments"))

    def prepare_adjustment(self, id: str, body: PrepareAdjustmentRequest) -> AdjustmentDraft:
        """Prepare Reconciliation Adjustment."""
        return cast("AdjustmentDraft", self._api.call("POST", f"/reconciliation/exceptions/{seg(id)}/adjustment", body=body))


class Adjustments:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def list(self, *, run_id: str | None = None, status: str | None = None, limit: int | None = None, offset: int | None = None) -> List[AdjustmentDraft]:
        """Get Reconciliation Adjustments."""
        return cast("List[AdjustmentDraft]", self._api.call("GET", "/reconciliation/adjustments", query={"run_id": run_id, "status": status, "limit": limit, "offset": offset}))

    def list_all(self, *, run_id: str | None = None, status: str | None = None, limit: int | None = None) -> Iterator[AdjustmentDraft]:
        """The same as list, one after the other, page after page."""
        return pages(lambda size, start: self.list(run_id=run_id, status=status, limit=size, offset=start), limit)

    def get(self, id: str) -> AdjustmentDraft:
        """Get Reconciliation Adjustment."""
        return cast("AdjustmentDraft", self._api.call("GET", f"/reconciliation/adjustments/{seg(id)}"))

    def approve(self, id: str, body: ApproveAdjustmentRequest) -> AdjustmentDraft:
        """Approve Reconciliation Adjustment."""
        return cast("AdjustmentDraft", self._api.call("POST", f"/reconciliation/adjustments/{seg(id)}/approve", body=body))

    def reject(self, id: str, body: RejectAdjustmentRequest) -> AdjustmentDraft:
        """Reject Reconciliation Adjustment."""
        return cast("AdjustmentDraft", self._api.call("POST", f"/reconciliation/adjustments/{seg(id)}/reject", body=body))

    def rules(self, *, source_id: str | None = None, kind: str | None = None, active: Literal["true", "false"] | None = None, limit: int | None = None, offset: int | None = None) -> List[AdjustmentRule]:
        """Get Reconciliation Adjustment Rules."""
        return cast("List[AdjustmentRule]", self._api.call("GET", "/reconciliation/adjustment-rules", query={"source_id": source_id, "kind": kind, "active": active, "limit": limit, "offset": offset}))

    def rules_all(self, *, source_id: str | None = None, kind: str | None = None, active: Literal["true", "false"] | None = None, limit: int | None = None) -> Iterator[AdjustmentRule]:
        """The same as rules, one after the other, page after page."""
        return pages(lambda size, start: self.rules(source_id=source_id, kind=kind, active=active, limit=size, offset=start), limit)

    def get_rule(self, id: str) -> AdjustmentRule:
        """Get Reconciliation Adjustment Rule."""
        return cast("AdjustmentRule", self._api.call("GET", f"/reconciliation/adjustment-rules/{seg(id)}"))

    def create_rule(self, body: AdjustmentRuleRequest) -> AdjustmentRule:
        """Create Reconciliation Adjustment Rule."""
        return cast("AdjustmentRule", self._api.call("POST", "/reconciliation/adjustment-rules", body=body))

    def deactivate_rule(self, id: str, body: dict[str, Any]) -> AdjustmentRule:
        """Deactivate Reconciliation Adjustment Rule."""
        return cast("AdjustmentRule", self._api.call("POST", f"/reconciliation/adjustment-rules/{seg(id)}/deactivate", body=body))


class Closes:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def list(self, *, source_id: str | None = None, limit: int | None = None, offset: int | None = None) -> List[Close]:
        """Get Reconciliation Closes."""
        return cast("List[Close]", self._api.call("GET", "/reconciliation/closes", query={"source_id": source_id, "limit": limit, "offset": offset}))

    def list_all(self, *, source_id: str | None = None, limit: int | None = None) -> Iterator[Close]:
        """The same as list, one after the other, page after page."""
        return pages(lambda size, start: self.list(source_id=source_id, limit=size, offset=start), limit)

    def get(self, id: str) -> Close:
        """Get Reconciliation Close."""
        return cast("Close", self._api.call("GET", f"/reconciliation/closes/{seg(id)}"))


class Payments:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def list(self, *, source_id: str | None = None, status: Literal["paid", "partially_refunded", "refunded", "disputed", "charges_only", "pending", "overdue", "receivable", "failed"] | None = None, method: str | None = None, search: str | None = None, from_: str | None = None, to: str | None = None, limit: int | None = None, offset: int | None = None) -> List[Payment]:
        """Get Reconciliation Payments. The payments of every provider in one shape, newest first. A payment is the sum of the lines its provider sent, so it always agrees with the reconciliation. Lines pushed with `payment_id` and `movement` are listed too. One that moved no money yet, like an unpaid boleto, is what the provider said at the last pull, or what was sent to `open-payments`."""
        return cast("List[Payment]", self._api.call("GET", "/reconciliation/payments", query={"source_id": source_id, "status": status, "method": method, "search": search, "from": from_, "to": to, "limit": limit, "offset": offset}))

    def list_all(self, *, source_id: str | None = None, status: Literal["paid", "partially_refunded", "refunded", "disputed", "charges_only", "pending", "overdue", "receivable", "failed"] | None = None, method: str | None = None, search: str | None = None, from_: str | None = None, to: str | None = None, limit: int | None = None) -> Iterator[Payment]:
        """The same as list, one after the other, page after page."""
        return pages(lambda size, start: self.list(source_id=source_id, status=status, method=method, search=search, from_=from_, to=to, limit=size, offset=start), limit)

    def summary(self, *, source_id: str | None = None, status: Literal["paid", "partially_refunded", "refunded", "disputed", "charges_only", "pending", "overdue", "receivable", "failed"] | None = None, method: str | None = None, search: str | None = None, from_: str | None = None, to: str | None = None) -> List[PaymentTotal]:
        """Get Reconciliation Payment Summary. The chosen payments added up, one row for each currency."""
        return cast("List[PaymentTotal]", self._api.call("GET", "/reconciliation/payments/summary", query={"source_id": source_id, "status": status, "method": method, "search": search, "from": from_, "to": to}))

    def pilot_report(self, *, source_id: str | None = None, from_: str | None = None, to: str | None = None, format: Literal["json", "markdown", "md"] | None = None) -> dict[str, Any]:
        """Get Reconciliation Pilot Report."""
        return cast("dict[str, Any]", self._api.call("GET", "/reconciliation/pilot-report", query={"source_id": source_id, "from": from_, "to": to, "format": format}))


class Workflows:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def list(self, *, status: str | None = None, limit: int | None = None, offset: int | None = None) -> List[WorkflowDefinition]:
        """Get Workflows."""
        return cast("List[WorkflowDefinition]", self._api.call("GET", "/workflows", query={"status": status, "limit": limit, "offset": offset}))

    def list_all(self, *, status: str | None = None, limit: int | None = None) -> Iterator[WorkflowDefinition]:
        """The same as list, one after the other, page after page."""
        return pages(lambda size, start: self.list(status=status, limit=size, offset=start), limit)

    def create(self, body: CreateWorkflow) -> WorkflowDefinition:
        """Create Workflow."""
        return cast("WorkflowDefinition", self._api.call("POST", "/workflows", body=body))

    def get(self, id: str, *, version: int | None = None) -> WorkflowDefinition:
        """Get Workflow."""
        return cast("WorkflowDefinition", self._api.call("GET", f"/workflows/{seg(id)}", query={"version": version}))

    def update(self, id: str, body: UpdateWorkflow) -> WorkflowDefinition:
        """Update Workflow."""
        return cast("WorkflowDefinition", self._api.call("PUT", f"/workflows/{seg(id)}", body=body))

    def validate(self, body: CreateWorkflow) -> WorkflowDefinition:
        """Validate Workflow."""
        return cast("WorkflowDefinition", self._api.call("POST", "/workflows/validate", body=body))

    def versions(self, id: str) -> List[WorkflowDefinition]:
        """Get Workflow Versions."""
        return cast("List[WorkflowDefinition]", self._api.call("GET", f"/workflows/{seg(id)}/versions"))

    def create_version(self, id: str, body: CreateWorkflow) -> WorkflowDefinition:
        """Create Workflow Version."""
        return cast("WorkflowDefinition", self._api.call("POST", f"/workflows/{seg(id)}/versions", body=body))

    def publish(self, id: str, body: dict[str, Any]) -> dict[str, Any]:
        """Publish Workflow."""
        return cast("dict[str, Any]", self._api.call("POST", f"/workflows/{seg(id)}/publish", body=body))

    def archive(self, id: str, body: dict[str, Any]) -> dict[str, Any]:
        """Archive Workflow."""
        return cast("dict[str, Any]", self._api.call("POST", f"/workflows/{seg(id)}/archive", body=body))

    def start(self, id: str, body: StartWorkflowRun) -> WorkflowRun:
        """Start Workflow Run."""
        return cast("WorkflowRun", self._api.call("POST", f"/workflows/{seg(id)}/runs", body=body))

    def activities(self) -> List[str]:
        """Get Workflow Activities."""
        return cast("List[str]", self._api.call("GET", "/workflow-activities"))


class WorkflowRuns:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def list(self, *, workflow_id: str | None = None, status: str | None = None, limit: int | None = None, offset: int | None = None) -> List[WorkflowRun]:
        """Get Workflow Runs."""
        return cast("List[WorkflowRun]", self._api.call("GET", "/workflow-runs", query={"workflow_id": workflow_id, "status": status, "limit": limit, "offset": offset}))

    def list_all(self, *, workflow_id: str | None = None, status: str | None = None, limit: int | None = None) -> Iterator[WorkflowRun]:
        """The same as list, one after the other, page after page."""
        return pages(lambda size, start: self.list(workflow_id=workflow_id, status=status, limit=size, offset=start), limit)

    def get(self, id: str) -> WorkflowRun:
        """Get Workflow Run."""
        return cast("WorkflowRun", self._api.call("GET", f"/workflow-runs/{seg(id)}"))

    def steps(self, id: str) -> List[WorkflowStep]:
        """Get Workflow Run Steps."""
        return cast("List[WorkflowStep]", self._api.call("GET", f"/workflow-runs/{seg(id)}/steps"))

    def cancel(self, id: str, body: dict[str, Any]) -> dict[str, Any]:
        """Cancel Workflow Run."""
        return cast("dict[str, Any]", self._api.call("POST", f"/workflow-runs/{seg(id)}/cancel", body=body))

    def resume(self, id: str, body: dict[str, Any]) -> dict[str, Any]:
        """Resume Workflow Run."""
        return cast("dict[str, Any]", self._api.call("POST", f"/workflow-runs/{seg(id)}/resume", body=body))


class Search:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def query(self, collection: str, body: SearchRequest) -> SearchResponse:
        """Search."""
        return cast("SearchResponse", self._api.call("POST", f"/search/{seg(collection)}", body=body))

    def query_many(self, body: MultiSearchRequest) -> MultiSearchResponse:
        """Multi Search."""
        return cast("MultiSearchResponse", self._api.call("POST", "/multi-search", body=body))

    def reindex(self, body: dict[str, Any]) -> dict[str, Any]:
        """Start Reindex."""
        return cast("dict[str, Any]", self._api.call("POST", "/search/reindex", body=body))

    def reindex_progress(self) -> dict[str, Any]:
        """Get Reindex Progress."""
        return cast("dict[str, Any]", self._api.call("GET", "/search/reindex"))


class Billing:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def plans(self) -> dict[str, Any]:
        """Public plan catalog."""
        return cast("dict[str, Any]", self._api.call("GET", "/billing/plans"))

    def subscription(self) -> dict[str, Any]:
        """Current subscription, entitlement, usage and plans."""
        return cast("dict[str, Any]", self._api.call("GET", "/billing/subscription"))

    def usage(self) -> dict[str, Any]:
        """Current period usage and recent history."""
        return cast("dict[str, Any]", self._api.call("GET", "/billing/usage"))

    def company(self) -> BillingProfile:
        """Who the account is."""
        return cast("BillingProfile", self._api.call("GET", "/billing/profile"))

    def save_company(self, body: BillingProfileFields) -> BillingProfile:
        """Say who the account is."""
        return cast("BillingProfile", self._api.call("PUT", "/billing/profile", body=body))

    def start_trial(self, body: dict[str, Any]) -> dict[str, Any]:
        """Start the one-time cardless trial."""
        return cast("dict[str, Any]", self._api.call("POST", "/billing/trial", body=body))

    def subscribe(self, body: dict[str, Any]) -> dict[str, Any]:
        """Subscribe to a self-serve plan. Answers with the provider's checkout page. Where plans are sold by Pix (`sells_by_pix` at `/billing/subscription`), it starts the charges instead, and they are at `/billing/invoices`. The first one is due when the trial or the period already paid ends. Asking again for the same plan changes nothing."""
        return cast("dict[str, Any]", self._api.call("POST", "/billing/checkout", body=body))

    def invoices(self) -> dict[str, Any]:
        """The account's charges, with the Pix code of the open ones. Lines over a paid plan are counted as they arrive, at the price of that moment, and charged apart once the month ends, with ten days to pay. Less than R$ 10.00 waits for the next month. While one of these charges is more than ten days late, the plan stops at its limit."""
        return cast("dict[str, Any]", self._api.call("GET", "/billing/invoices"))

    def claim_paid(self, id: str) -> None:
        """Say that a charge was paid. Tells the operator to look. The plan changes only when they confirm it."""
        return cast("None", self._api.call("POST", f"/billing/invoices/{seg(id)}/claim"))

    def cancel(self) -> dict[str, Any]:
        """Stop the charges. Open charges are removed. The plan stays until the period already paid ends."""
        return cast("dict[str, Any]", self._api.call("POST", "/billing/cancel"))

    def license(self) -> dict[str, Any]:
        """Issue a signed offline license for the current plan or trial. Only for plans that include it. The others answer 402 BILL_PLAN_LIMIT."""
        return cast("dict[str, Any]", self._api.call("POST", "/billing/license"))


class WebhookEndpoints:
    def __init__(self, api: Caller) -> None:
        self._api = api

    def list(self) -> dict[str, Any]:
        """List the webhooks of the account."""
        return cast("dict[str, Any]", self._api.call("GET", "/webhooks"))

    def create(self, body: WebhookInput) -> WebhookWithSecret:
        """Add a webhook. Answers with the secret that signs what is sent. It is shown this once."""
        return cast("WebhookWithSecret", self._api.call("POST", "/webhooks", body=body))

    def get(self, id: str) -> Webhook:
        """Get a webhook."""
        return cast("Webhook", self._api.call("GET", f"/webhooks/{seg(id)}"))

    def update(self, id: str, body: WebhookInput) -> Webhook:
        """Change a webhook, or turn it on and off. What is left out stays as it is. Turning it off stops what was on its way."""
        return cast("Webhook", self._api.call("PUT", f"/webhooks/{seg(id)}", body=body))

    def delete(self, id: str) -> None:
        """Delete a webhook and what was sent to it."""
        return cast("None", self._api.call("DELETE", f"/webhooks/{seg(id)}"))

    def renew_secret(self, id: str) -> WebhookWithSecret:
        """Replace the signing secret. The old one stops signing at once."""
        return cast("WebhookWithSecret", self._api.call("POST", f"/webhooks/{seg(id)}/secret"))

    def test(self, id: str) -> WebhookDelivery:
        """Send a test event."""
        return cast("WebhookDelivery", self._api.call("POST", f"/webhooks/{seg(id)}/test"))

    def deliveries(self, id: str, *, status: Literal["pending", "delivered", "failed"] | None = None, before: str | None = None, limit: int | None = None) -> dict[str, Any]:
        """What was sent, the newest first. Kept for 30 days."""
        return cast("dict[str, Any]", self._api.call("GET", f"/webhooks/{seg(id)}/deliveries", query={"status": status, "before": before, "limit": limit}))

    def delivery(self, id: str, delivery: str) -> WebhookDelivery:
        """One delivery, with what was sent."""
        return cast("WebhookDelivery", self._api.call("GET", f"/webhooks/{seg(id)}/deliveries/{seg(delivery)}"))

    def resend(self, id: str, delivery: str) -> WebhookDelivery:
        """Send one again. The event keeps its id."""
        return cast("WebhookDelivery", self._api.call("POST", f"/webhooks/{seg(id)}/deliveries/{seg(delivery)}/resend"))


class Groups:
    """Every group of operations."""

    def __init__(self, api: Caller) -> None:
        self.ledgers = Ledgers(api)
        self.balances = Balances(api)
        self.transactions = Transactions(api)
        self.identities = Identities(api)
        self.accounts = Accounts(api)
        self.monitors = Monitors(api)
        self.hooks = Hooks(api)
        self.metadata = Metadata(api)
        self.api_keys = ApiKeys(api)
        self.sources = Sources(api)
        self.statements = Statements(api)
        self.book = Book(api)
        self.runs = Runs(api)
        self.pairs = Pairs(api)
        self.findings = Findings(api)
        self.adjustments = Adjustments(api)
        self.closes = Closes(api)
        self.payments = Payments(api)
        self.workflows = Workflows(api)
        self.workflow_runs = WorkflowRuns(api)
        self.search = Search(api)
        self.billing = Billing(api)
        self.webhook_endpoints = WebhookEndpoints(api)
