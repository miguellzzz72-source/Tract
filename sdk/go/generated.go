// Written by sdk/gen from openapi/tract.yaml. Do not edit: run "go run ./sdk/gen".

package tract

import (
	"context"
	"iter"
	"math/big"
	"net/http"
	"time"
)

type WebhookInput struct {
	// A public https address.
	URL         string   `json:"url,omitempty"`
	Description string   `json:"description,omitempty"`
	Events      []string `json:"events,omitempty"`
	Active      bool     `json:"active,omitempty"`
}

type Webhook struct {
	WebhookID string `json:"webhook_id"`
	// A public https address.
	URL         string   `json:"url,omitempty"`
	Description string   `json:"description,omitempty"`
	Events      []string `json:"events,omitempty"`
	Active      bool     `json:"active,omitempty"`
	// When it was turned off for failing for days.
	GaveUpAt     *time.Time `json:"gave_up_at,omitempty"`
	FailingSince *time.Time `json:"failing_since,omitempty"`
	CreatedAt    *time.Time `json:"created_at"`
	UpdatedAt    *time.Time `json:"updated_at,omitempty"`
}

type WebhookWithSecret struct {
	WebhookID string `json:"webhook_id"`
	// A public https address.
	URL         string   `json:"url,omitempty"`
	Description string   `json:"description,omitempty"`
	Events      []string `json:"events,omitempty"`
	Active      bool     `json:"active,omitempty"`
	// When it was turned off for failing for days.
	GaveUpAt     *time.Time `json:"gave_up_at,omitempty"`
	FailingSince *time.Time `json:"failing_since,omitempty"`
	CreatedAt    *time.Time `json:"created_at"`
	UpdatedAt    *time.Time `json:"updated_at,omitempty"`
	Secret       string     `json:"secret,omitempty"`
}

type WebhookDelivery struct {
	DeliveryID string `json:"delivery_id"`
	WebhookID  string `json:"webhook_id,omitempty"`
	EventID    string `json:"event_id,omitempty"`
	Event      string `json:"event,omitempty"`
	// One of pending, delivered, failed.
	Status   string `json:"status"`
	Attempts int64  `json:"attempts,omitempty"`
	// The HTTP status of the last answer. Zero when there was none.
	Response int64 `json:"response,omitempty"`
	// One of , status, redirect, timeout, dns, certificate, connection, address, secret, off.
	Problem   string     `json:"problem,omitempty"`
	NextAt    *time.Time `json:"next_at,omitempty"`
	LastAt    *time.Time `json:"last_at,omitempty"`
	CreatedAt *time.Time `json:"created_at"`
	// What was sent. Only when one delivery is asked for.
	Payload map[string]any `json:"payload,omitempty"`
}

type BillingProfileFields struct {
	Company string `json:"company"`
	// Two letters.
	Country string `json:"country"`
	// CPF or CNPJ in Brazil. Punctuation is dropped.
	TaxID string `json:"tax_id"`
	// The country code may be left out in Brazil.
	Phone string `json:"phone"`
	// One of , shop, marketplace, payments, services, accounting, other.
	Segment string `json:"segment,omitempty"`
	// How many customers the company estimates it has. One of , 1-100, 101-1000, 1001-10000, 10001+.
	Customers string `json:"customers,omitempty"`
}

type BillingProfile struct {
	Profile  *BillingProfileFields `json:"profile,omitempty"`
	Complete bool                  `json:"complete,omitempty"`
}

type BookImport struct {
	Imported int64 `json:"imported,omitempty"`
	// Already there.
	Skipped  int64          `json:"skipped,omitempty"`
	Rejected []RejectedLine `json:"rejected,omitempty"`
}

type Ledger struct {
	LedgerID  string         `json:"ledger_id"`
	Name      string         `json:"name"`
	CreatedAt *time.Time     `json:"created_at"`
	MetaData  map[string]any `json:"meta_data,omitempty"`
}

type CreateLedger struct {
	Name     string         `json:"name"`
	MetaData map[string]any `json:"meta_data,omitempty"`
}

type UpdateLedger struct {
	Name string `json:"name,omitempty"`
}

type Balance struct {
	BalanceID  string `json:"balance_id"`
	LedgerID   string `json:"ledger_id,omitempty"`
	IdentityID string `json:"identity_id,omitempty"`
	Indicator  string `json:"indicator,omitempty"`
	Currency   string `json:"currency"`
	// Minor units; arbitrary precision.
	Balance               *big.Int       `json:"balance"`
	CreditBalance         *big.Int       `json:"credit_balance,omitempty"`
	DebitBalance          *big.Int       `json:"debit_balance,omitempty"`
	InflightBalance       *big.Int       `json:"inflight_balance,omitempty"`
	InflightCreditBalance *big.Int       `json:"inflight_credit_balance,omitempty"`
	InflightDebitBalance  *big.Int       `json:"inflight_debit_balance,omitempty"`
	QueuedDebitBalance    *big.Int       `json:"queued_debit_balance,omitempty"`
	QueuedCreditBalance   *big.Int       `json:"queued_credit_balance,omitempty"`
	Version               int64          `json:"version,omitempty"`
	CreatedAt             *time.Time     `json:"created_at"`
	InflightExpiresAt     *time.Time     `json:"inflight_expires_at,omitempty"`
	TrackFundLineage      bool           `json:"track_fund_lineage,omitempty"`
	AllocationStrategy    string         `json:"allocation_strategy,omitempty"`
	MetaData              map[string]any `json:"meta_data,omitempty"`
}

type CreateBalance struct {
	LedgerID   string `json:"ledger_id"`
	IdentityID string `json:"identity_id,omitempty"`
	Currency   string `json:"currency"`
	// Minor-unit scale, e.g. 100 for cents.
	Precision int64 `json:"precision"`
	// Symbolic name resolved by the ledger; only allowed on the general ledger.
	Indicator          string         `json:"indicator,omitempty"`
	TrackFundLineage   bool           `json:"track_fund_lineage,omitempty"`
	AllocationStrategy string         `json:"allocation_strategy,omitempty"`
	MetaData           map[string]any `json:"meta_data,omitempty"`
}

type UpdateBalanceIdentity struct {
	IdentityID string `json:"identity_id"`
}

type Distribution struct {
	// Balance id or @indicator.
	Identifier string `json:"identifier,omitempty"`
	// Percentage, fixed amount, or "left".
	Distribution string `json:"distribution,omitempty"`
	// Fixed amount in minor units.
	PreciseDistribution string `json:"precise_distribution,omitempty"`
	TransactionID       string `json:"transaction_id,omitempty"`
}

type Transaction struct {
	TransactionID     string `json:"transaction_id"`
	ParentTransaction string `json:"parent_transaction,omitempty"`
	// Major units. Prefer precise_amount.
	Amount float64 `json:"amount"`
	// Exact decimal string.
	AmountString string `json:"amount_string,omitempty"`
	// Minor units; arbitrary precision.
	PreciseAmount *big.Int `json:"precise_amount,omitempty"`
	Precision     int64    `json:"precision"`
	// One of QUEUED, APPLIED, VOID, REJECTED, INFLIGHT, COMMIT, SCHEDULED.
	Status       string         `json:"status"`
	Source       string         `json:"source,omitempty"`
	Destination  string         `json:"destination,omitempty"`
	Sources      []Distribution `json:"sources,omitempty"`
	Destinations []Distribution `json:"destinations,omitempty"`
	// Unique; a replay returns 409 TXN_DUPLICATE_REFERENCE.
	Reference          string         `json:"reference,omitempty"`
	Currency           string         `json:"currency"`
	Description        string         `json:"description,omitempty"`
	Hash               string         `json:"hash,omitempty"`
	AllowOverdraft     bool           `json:"allow_overdraft,omitempty"`
	Inflight           bool           `json:"inflight,omitempty"`
	SkipQueue          bool           `json:"skip_queue,omitempty"`
	Atomic             bool           `json:"atomic,omitempty"`
	CreatedAt          *time.Time     `json:"created_at"`
	EffectiveDate      *time.Time     `json:"effective_date,omitempty"`
	ScheduledFor       *time.Time     `json:"scheduled_for,omitempty"`
	InflightExpiryDate *time.Time     `json:"inflight_expiry_date,omitempty"`
	InflightCommitDate *time.Time     `json:"inflight_commit_date,omitempty"`
	MetaData           map[string]any `json:"meta_data,omitempty"`
}

type RecordTransaction struct {
	// Major units. Send this or precise_amount, not both.
	Amount float64 `json:"amount,omitempty"`
	// Minor units, as cents are. The one to use for money.
	PreciseAmount *big.Int `json:"precise_amount,omitempty"`
	Precision     int64    `json:"precision"`
	Currency      string   `json:"currency"`
	// Must be unique across the deployment.
	Reference string `json:"reference"`
	// Balance id or @indicator.
	Source string `json:"source,omitempty"`
	// Balance id or @indicator.
	Destination    string         `json:"destination,omitempty"`
	Sources        []Distribution `json:"sources,omitempty"`
	Destinations   []Distribution `json:"destinations,omitempty"`
	AllowOverdraft bool           `json:"allow_overdraft,omitempty"`
	OverdraftLimit float64        `json:"overdraft_limit,omitempty"`
	Inflight       bool           `json:"inflight,omitempty"`
	// Apply synchronously instead of returning QUEUED.
	SkipQueue          bool           `json:"skip_queue,omitempty"`
	Atomic             bool           `json:"atomic,omitempty"`
	DryRun             bool           `json:"dry_run,omitempty"`
	Description        string         `json:"description"`
	ScheduledFor       *time.Time     `json:"scheduled_for,omitempty"`
	InflightExpiryDate *time.Time     `json:"inflight_expiry_date,omitempty"`
	InflightCommitDate *time.Time     `json:"inflight_commit_date,omitempty"`
	EffectiveDate      *time.Time     `json:"effective_date,omitempty"`
	MetaData           map[string]any `json:"meta_data,omitempty"`
}

type BulkTransactionRequest struct {
	Transactions []RecordTransaction `json:"transactions"`
	Inflight     bool                `json:"inflight,omitempty"`
	Atomic       bool                `json:"atomic,omitempty"`
	RunAsync     bool                `json:"run_async,omitempty"`
	SkipQueue    bool                `json:"skip_queue,omitempty"`
	DryRun       bool                `json:"dry_run,omitempty"`
}

type BulkTransactionResult struct {
	BatchID          string `json:"batch_id"`
	Status           string `json:"status"`
	TransactionCount int64  `json:"transaction_count,omitempty"`
	Error            string `json:"error,omitempty"`
}

type InflightUpdate struct {
	// One of commit, void.
	Status        string  `json:"status"`
	Amount        float64 `json:"amount,omitempty"`
	PreciseAmount int64   `json:"precise_amount,omitempty"`
	SkipQueue     bool    `json:"skip_queue,omitempty"`
	Reference     string  `json:"reference,omitempty"`
	DryRun        bool    `json:"dry_run,omitempty"`
}

type BulkInflightCommitItem struct {
	TransactionID string  `json:"transaction_id,omitempty"`
	Amount        float64 `json:"amount,omitempty"`
	PreciseAmount int64   `json:"precise_amount,omitempty"`
}

type BulkInflightCommitRequest struct {
	Transactions []BulkInflightCommitItem `json:"transactions,omitempty"`
	SkipQueue    bool                     `json:"skip_queue,omitempty"`
	DryRun       bool                     `json:"dry_run,omitempty"`
}

type BulkInflightVoidRequest struct {
	TransactionIds []string `json:"transaction_ids,omitempty"`
	SkipQueue      bool     `json:"skip_queue,omitempty"`
	DryRun         bool     `json:"dry_run,omitempty"`
}

type WorkflowNode struct {
	ID string `json:"id"`
	// One of trigger, action, condition, parallel, delay.
	Type string `json:"type"`
	Name string `json:"name,omitempty"`
	// Registered activity name for action nodes.
	Activity string `json:"activity,omitempty"`
	// Activity that undoes this node; absent means irreversible.
	Compensate string `json:"compensate,omitempty"`
	// Comparison such as key == value.
	Condition string `json:"condition,omitempty"`
	// Nanoseconds, for delay nodes.
	Duration int64          `json:"duration,omitempty"`
	Retry    map[string]any `json:"retry,omitempty"`
	Config   map[string]any `json:"config,omitempty"`
	Position map[string]any `json:"position,omitempty"`
}

type WorkflowEdge struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Condition string `json:"condition,omitempty"`
	Label     string `json:"label,omitempty"`
}

type WorkflowDefinition struct {
	WorkflowID string `json:"workflow_id"`
	Name       string `json:"name"`
	Version    int64  `json:"version,omitempty"`
	// One of draft, active, archived.
	Status    string         `json:"status"`
	Nodes     []WorkflowNode `json:"nodes,omitempty"`
	Edges     []WorkflowEdge `json:"edges,omitempty"`
	CreatedAt *time.Time     `json:"created_at"`
}

type CreateWorkflow struct {
	Name  string         `json:"name"`
	Nodes []WorkflowNode `json:"nodes"`
	Edges []WorkflowEdge `json:"edges"`
}

type UpdateWorkflow struct {
	Name  string         `json:"name,omitempty"`
	Nodes []WorkflowNode `json:"nodes,omitempty"`
	Edges []WorkflowEdge `json:"edges,omitempty"`
}

type StartWorkflowRun struct {
	Input map[string]any `json:"input,omitempty"`
	// async is the default. One of inline, async.
	Execute string `json:"execute,omitempty"`
}

type WorkflowRun struct {
	RunID      string `json:"run_id"`
	WorkflowID string `json:"workflow_id,omitempty"`
	Version    int64  `json:"version,omitempty"`
	// One of pending, running, completed, failed, compensating, compensated, cancelled.
	Status      string         `json:"status"`
	CurrentNode string         `json:"current_node,omitempty"`
	Error       string         `json:"error,omitempty"`
	Input       map[string]any `json:"input,omitempty"`
	Context     map[string]any `json:"context,omitempty"`
	CreatedAt   *time.Time     `json:"created_at"`
	FinishedAt  *time.Time     `json:"finished_at,omitempty"`
}

type WorkflowStep struct {
	NodeID  string `json:"node_id"`
	Attempt int64  `json:"attempt,omitempty"`
	// One of running, succeeded, failed, compensated.
	Status         string         `json:"status"`
	Output         map[string]any `json:"output,omitempty"`
	Error          string         `json:"error,omitempty"`
	IdempotencyKey string         `json:"idempotency_key,omitempty"`
	StartedAt      *time.Time     `json:"started_at,omitempty"`
	FinishedAt     *time.Time     `json:"finished_at,omitempty"`
}

type Identity struct {
	IdentityID       string         `json:"identity_id"`
	IdentityType     string         `json:"identity_type,omitempty"`
	FirstName        string         `json:"first_name,omitempty"`
	LastName         string         `json:"last_name,omitempty"`
	OtherNames       string         `json:"other_names,omitempty"`
	Gender           string         `json:"gender,omitempty"`
	Dob              *time.Time     `json:"dob,omitempty"`
	EmailAddress     string         `json:"email_address,omitempty"`
	PhoneNumber      string         `json:"phone_number,omitempty"`
	Nationality      string         `json:"nationality,omitempty"`
	OrganizationName string         `json:"organization_name,omitempty"`
	Category         string         `json:"category,omitempty"`
	Street           string         `json:"street,omitempty"`
	Country          string         `json:"country,omitempty"`
	State            string         `json:"state,omitempty"`
	PostCode         string         `json:"post_code,omitempty"`
	City             string         `json:"city,omitempty"`
	CreatedAt        *time.Time     `json:"created_at"`
	MetaData         map[string]any `json:"meta_data,omitempty"`
}

type CreateIdentity struct {
	IdentityType     string         `json:"identity_type,omitempty"`
	FirstName        string         `json:"first_name,omitempty"`
	LastName         string         `json:"last_name,omitempty"`
	OtherNames       string         `json:"other_names,omitempty"`
	Gender           string         `json:"gender,omitempty"`
	Dob              *time.Time     `json:"dob,omitempty"`
	EmailAddress     string         `json:"email_address,omitempty"`
	PhoneNumber      string         `json:"phone_number,omitempty"`
	Nationality      string         `json:"nationality,omitempty"`
	OrganizationName string         `json:"organization_name,omitempty"`
	Category         string         `json:"category,omitempty"`
	Street           string         `json:"street,omitempty"`
	Country          string         `json:"country,omitempty"`
	State            string         `json:"state,omitempty"`
	PostCode         string         `json:"post_code,omitempty"`
	City             string         `json:"city,omitempty"`
	MetaData         map[string]any `json:"meta_data,omitempty"`
}

type TokenizeRequest struct {
	Fields []string `json:"fields"`
}

type DetokenizeRequest struct {
	Fields []string `json:"fields"`
}

type Account struct {
	AccountID  string         `json:"account_id"`
	BankName   string         `json:"bank_name,omitempty"`
	Number     string         `json:"number,omitempty"`
	Currency   string         `json:"currency"`
	IdentityID string         `json:"identity_id,omitempty"`
	LedgerID   string         `json:"ledger_id,omitempty"`
	BalanceID  string         `json:"balance_id,omitempty"`
	CreatedAt  *time.Time     `json:"created_at"`
	MetaData   map[string]any `json:"meta_data,omitempty"`
}

type CreateAccount struct {
	BankName   string         `json:"bank_name"`
	Number     string         `json:"number"`
	Currency   string         `json:"currency"`
	IdentityID string         `json:"identity_id,omitempty"`
	LedgerID   string         `json:"ledger_id,omitempty"`
	BalanceID  string         `json:"balance_id,omitempty"`
	MetaData   map[string]any `json:"meta_data,omitempty"`
}

type BalanceMonitor struct {
	MonitorID      string            `json:"monitor_id"`
	BalanceID      string            `json:"balance_id,omitempty"`
	Description    string            `json:"description,omitempty"`
	CreatedAt      *time.Time        `json:"created_at"`
	Condition      *MonitorCondition `json:"condition,omitempty"`
	Trigger        string            `json:"trigger,omitempty"`
	ConditionState bool              `json:"condition_state,omitempty"`
}

type MonitorCondition struct {
	Precision int64  `json:"precision,omitempty"`
	Field     string `json:"field,omitempty"`
	// One of >, <, >=, <=, =, !=, ==.
	Operator     string  `json:"operator,omitempty"`
	Value        float64 `json:"value,omitempty"`
	PreciseValue int64   `json:"precise_value,omitempty"`
}

type CreateBalanceMonitor struct {
	BalanceID   string            `json:"balance_id"`
	Condition   *MonitorCondition `json:"condition"`
	CallBackURL string            `json:"call_back_url,omitempty"`
	Description string            `json:"description,omitempty"`
	Trigger     string            `json:"trigger,omitempty"`
}

type APIKey struct {
	APIKeyID   string     `json:"api_key_id"`
	Name       string     `json:"name"`
	Owner      string     `json:"owner,omitempty"`
	Scopes     []string   `json:"scopes,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	CreatedAt  *time.Time `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

type CreateAPIKeyRequest struct {
	// Cannot start with `console:`, which marks people signed in to the console.
	Name      string     `json:"name"`
	Scopes    []string   `json:"scopes"`
	Owner     string     `json:"owner"`
	ExpiresAt *time.Time `json:"expires_at"`
}

type Hook struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
	// Must be a public http(s) host; private addresses are refused.
	URL string `json:"url"`
	// One of PRE_TRANSACTION, POST_TRANSACTION.
	Type   string `json:"type"`
	Active bool   `json:"active,omitempty"`
	// Seconds.
	Timeout     int64      `json:"timeout,omitempty"`
	RetryCount  int64      `json:"retry_count,omitempty"`
	CreatedAt   *time.Time `json:"created_at,omitempty"`
	LastRun     *time.Time `json:"last_run,omitempty"`
	LastSuccess bool       `json:"last_success,omitempty"`
}

type SourceConfig struct {
	URL    string `json:"url,omitempty"`
	Method string `json:"method,omitempty"`
	// Secret values are redacted on read.
	Headers     map[string]any `json:"headers,omitempty"`
	RecordsPath string         `json:"records_path,omitempty"`
	FieldMap    map[string]any `json:"field_map,omitempty"`
	// How amounts are written. Use minor for an integer in cents, where 1050 is 10.50. One of plain, br, us, minor.
	AmountFormat string `json:"amount_format,omitempty"`
	// Values of the direction field that mean money out, for an API that sends every amount positive.
	Outgoing   []string      `json:"outgoing,omitempty"`
	Pages      *SourcePages  `json:"pages,omitempty"`
	Period     *SourcePeriod `json:"period,omitempty"`
	TimeoutSec int64         `json:"timeout_sec,omitempty"`
	// How many days back each pull asks for.
	WindowDays int64 `json:"window_days,omitempty"`
	// Required for kind http; every hop is checked.
	AllowedHosts []string `json:"allowed_hosts,omitempty"`
	// The balance of your ledger that is this account at the bank, by its id or a name like @banco. The statement is then compared with what entered and left it, and no sales need to be imported.
	BalanceID string `json:"balance_id,omitempty"`
}

type SourcePages struct {
	// One of page, offset, cursor, last_id, link.
	By string `json:"by"`
	// The query parameter that changes. Not used by link.
	Param string `json:"param,omitempty"`
	// The number of the first page. 1 when it is not said.
	Start     int64  `json:"start,omitempty"`
	SizeParam string `json:"size_param,omitempty"`
	Size      int64  `json:"size,omitempty"`
	// Path of the next cursor or link in the answer, or of the identifier in the last record. A link without it is read from the Link header.
	Next string `json:"next,omitempty"`
}

type SourcePeriod struct {
	From string `json:"from"`
	To   string `json:"to,omitempty"`
	// One of date, br, datetime, unix, unix_ms.
	Format string `json:"format,omitempty"`
}

type SourcePreviewRequest struct {
	// Uses the credential already stored for the headers sent masked.
	SourceID  string        `json:"source_id,omitempty"`
	Config    *SourceConfig `json:"config"`
	Currency  string        `json:"currency,omitempty"`
	Precision int64         `json:"precision,omitempty"`
	// Suggest what the configuration does not say.
	Detect bool `json:"detect,omitempty"`
}

type SourcePreview struct {
	Config *SourceConfig  `json:"config,omitempty"`
	Lists  []PreviewList  `json:"lists,omitempty"`
	Fields []PreviewField `json:"fields,omitempty"`
	// Records in the first page.
	Count         int64           `json:"count,omitempty"`
	Records       []StatementLine `json:"records,omitempty"`
	RejectedCount int64           `json:"rejected_count,omitempty"`
	Rejected      []RejectedLine  `json:"rejected,omitempty"`
	// No amount has a decimal. Only a person can say whether they are cents.
	AskCents bool `json:"ask_cents,omitempty"`
	// Records nothing tells apart. Only one of each would be stored.
	RepeatedIds int64 `json:"repeated_ids,omitempty"`
	// Records in the second page.
	SecondPage int64 `json:"second_page,omitempty"`
	// One of same, missing, refused.
	SecondPageProblem string `json:"second_page_problem,omitempty"`
	MayHaveMore       bool   `json:"may_have_more,omitempty"`
	// How many records the API says it has, when there are more than came.
	Total int64 `json:"total,omitempty"`
}

type PreviewList struct {
	Path  string `json:"path,omitempty"`
	Count int64  `json:"count,omitempty"`
}

type PreviewField struct {
	Path    string   `json:"path,omitempty"`
	Sample  string   `json:"sample,omitempty"`
	Values  []string `json:"values,omitempty"`
	Repeats bool     `json:"repeats,omitempty"`
}

type Source struct {
	SourceID string `json:"source_id"`
	Name     string `json:"name"`
	// One of file, http, push, abacatepay, stripe, mercadopago, pagarme, asaas.
	Kind      string        `json:"kind"`
	Config    *SourceConfig `json:"config,omitempty"`
	Currency  string        `json:"currency"`
	Precision int64         `json:"precision"`
	Active    bool          `json:"active,omitempty"`
	CreatedAt *time.Time    `json:"created_at"`
	UpdatedAt *time.Time    `json:"updated_at,omitempty"`
}

type SourceRequest struct {
	Name string `json:"name"`
	// One of file, http, push, abacatepay, stripe, mercadopago, pagarme, asaas.
	Kind      string        `json:"kind"`
	Config    *SourceConfig `json:"config,omitempty"`
	Currency  string        `json:"currency"`
	Precision int64         `json:"precision"`
	Active    bool          `json:"active,omitempty"`
}

type ConnectProviderRequest struct {
	// Provider credential (API key, secret key or access token). It is probed before anything is stored.
	Token string `json:"token"`
	Name  string `json:"name,omitempty"`
	// Used by multi-currency connectors (Stripe, Mercado Pago); defaults to the provider's own currency.
	Currency string `json:"currency,omitempty"`
	// The balance of your ledger to compare with, by its id or a name like @banco.
	BalanceID string `json:"balance_id,omitempty"`
}

type ConnectProviderResponse struct {
	Source *Source `json:"source"`
	// Summary of the first pull and match run; null when no ingest was started.
	FirstPull map[string]any `json:"first_pull,omitempty"`
}

type Ingest struct {
	IngestID string `json:"ingest_id"`
	SourceID string `json:"source_id,omitempty"`
	// One of pending, running, completed, failed.
	Status       string     `json:"status"`
	WindowStart  *time.Time `json:"window_start,omitempty"`
	WindowEnd    *time.Time `json:"window_end,omitempty"`
	RecordCount  int64      `json:"record_count,omitempty"`
	SkippedCount int64      `json:"skipped_count,omitempty"`
	Error        string     `json:"error,omitempty"`
	CreatedAt    *time.Time `json:"created_at"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
	// How many rows could not be read.
	RejectedCount int64 `json:"rejected_count,omitempty"`
	// The first rows that could not be read.
	Rejected []RejectedLine `json:"rejected,omitempty"`
}

type RejectedLine struct {
	// Row of the file, counted from 1. Absent when what arrived has no rows; the reason then names the movement.
	Row    int64  `json:"row,omitempty"`
	Reason string `json:"reason,omitempty"`
}

type StatementLine struct {
	RecordID   string `json:"record_id"`
	IngestID   string `json:"ingest_id,omitempty"`
	SourceID   string `json:"source_id,omitempty"`
	ExternalID string `json:"external_id,omitempty"`
	Reference  string `json:"reference,omitempty"`
	// Decimal string at the source's precision.
	Amount string `json:"amount"`
	// Signed minor units as a string.
	AmountMinor string     `json:"amount_minor,omitempty"`
	Precision   int64      `json:"precision"`
	Currency    string     `json:"currency"`
	Description string     `json:"description,omitempty"`
	OccurredAt  *time.Time `json:"occurred_at,omitempty"`
}

type Run struct {
	RunID          string         `json:"run_id"`
	SourceID       string         `json:"source_id,omitempty"`
	IngestID       string         `json:"ingest_id,omitempty"`
	Status         string         `json:"status"`
	Config         map[string]any `json:"config,omitempty"`
	Matched        int64          `json:"matched,omitempty"`
	Review         int64          `json:"review,omitempty"`
	Ambiguous      int64          `json:"ambiguous,omitempty"`
	Unmatched      int64          `json:"unmatched,omitempty"`
	RecordCount    int64          `json:"record_count,omitempty"`
	CandidateCount int64          `json:"candidate_count,omitempty"`
	Error          string         `json:"error,omitempty"`
	CreatedAt      *time.Time     `json:"created_at"`
	FinishedAt     *time.Time     `json:"finished_at,omitempty"`
}

type RunRequest struct {
	IngestID string `json:"ingest_id,omitempty"`
	// Decimal string, in major units.
	Tolerance    string `json:"tolerance,omitempty"`
	WindowSec    int64  `json:"window_sec,omitempty"`
	MinScore     int64  `json:"min_score,omitempty"`
	AutoScore    int64  `json:"auto_score,omitempty"`
	AllowGroups  bool   `json:"allow_groups,omitempty"`
	MaxGroupSize int64  `json:"max_group_size,omitempty"`
	// Keep for review what only the amount and the day tie together. Without it, a line and an entry with the same amount match on their own when both sides have the same number of them in those days.
	RequireReference bool `json:"require_reference,omitempty"`
}

type Signal struct {
	// One of reference, amount, date, description, group, only, ambiguity.
	Name   string `json:"name"`
	Points int64  `json:"points,omitempty"`
	Detail string `json:"detail,omitempty"`
}

type Pair struct {
	PairID        string        `json:"pair_id"`
	RunID         string        `json:"run_id,omitempty"`
	SourceID      string        `json:"source_id,omitempty"`
	RecordID      string        `json:"record_id,omitempty"`
	ExternalID    string        `json:"external_id,omitempty"`
	InternalIds   []string      `json:"internal_ids,omitempty"`
	LedgerEntries []LedgerEntry `json:"ledger_entries,omitempty"`
	Score         int64         `json:"score,omitempty"`
	// One of matched, review, ambiguous, confirmed, rejected.
	Status      string   `json:"status"`
	Signals     []Signal `json:"signals,omitempty"`
	AmountDiff  string   `json:"amount_diff,omitempty"`
	TimeDiffSec int64    `json:"time_diff_sec,omitempty"`
	Grouped     bool     `json:"grouped,omitempty"`
	ReviewedBy  string   `json:"reviewed_by,omitempty"`
	// API key that authenticated the decision; empty for the master key.
	ReviewedByKey string     `json:"reviewed_by_key,omitempty"`
	ReviewedAt    *time.Time `json:"reviewed_at,omitempty"`
	CreatedAt     *time.Time `json:"created_at"`
}

type Payment struct {
	Currency string `json:"currency"`
	// What the customer paid.
	Gross string `json:"gross,omitempty"`
	// What the provider kept.
	Fee      string `json:"fee,omitempty"`
	Refunded string `json:"refunded,omitempty"`
	// Taken back by a chargeback and not returned.
	Disputed string `json:"disputed,omitempty"`
	// Lines of another kind, like an anticipation.
	Other    string `json:"other,omitempty"`
	Net      string `json:"net,omitempty"`
	SourceID string `json:"source_id,omitempty"`
	Provider string `json:"provider,omitempty"`
	// The provider's identifier.
	PaymentID   string `json:"payment_id,omitempty"`
	Reference   string `json:"reference,omitempty"`
	Description string `json:"description,omitempty"`
	Method      string `json:"method,omitempty"`
	// One of paid, partially_refunded, refunded, disputed, charges_only, pending, overdue, receivable, failed.
	Status string `json:"status"`
	// What did not arrive yet, like instalments to come. Not in net.
	Open  string     `json:"open,omitempty"`
	DueAt *time.Time `json:"due_at,omitempty"`
	// When the provider said what is open.
	AsOf       *time.Time `json:"as_of,omitempty"`
	OccurredAt *time.Time `json:"occurred_at,omitempty"`
	UpdatedAt  *time.Time `json:"updated_at,omitempty"`
	// What the latest run says, fees aside. One of recorded, review, missing, unchecked.
	Book      string            `json:"book,omitempty"`
	Movements []PaymentMovement `json:"movements,omitempty"`
}

type PaymentMovement struct {
	RecordID string `json:"record_id"`
	// One of payment, fee, refund, dispute, payout, other.
	Movement    string `json:"movement,omitempty"`
	Description string `json:"description,omitempty"`
	// Signed.
	Amount     string     `json:"amount"`
	OccurredAt *time.Time `json:"occurred_at,omitempty"`
	// One of recorded, review, missing, unchecked.
	Book          string        `json:"book,omitempty"`
	InternalIds   []string      `json:"internal_ids,omitempty"`
	LedgerEntries []LedgerEntry `json:"ledger_entries,omitempty"`
}

type PaymentTotal struct {
	Currency string `json:"currency"`
	// What the customer paid.
	Gross string `json:"gross,omitempty"`
	// What the provider kept.
	Fee      string `json:"fee,omitempty"`
	Refunded string `json:"refunded,omitempty"`
	// Taken back by a chargeback and not returned.
	Disputed string `json:"disputed,omitempty"`
	// Lines of another kind, like an anticipation.
	Other string `json:"other,omitempty"`
	Net   string `json:"net,omitempty"`
	// How many moved money.
	Count int64 `json:"count,omitempty"`
	// Waiting for the customer. Not in net, like the two below.
	Pending string `json:"pending,omitempty"`
	Overdue string `json:"overdue,omitempty"`
	// Paid by the customer, and still with the provider.
	Receivable string `json:"receivable,omitempty"`
}

type OpenPayment struct {
	PaymentID string `json:"payment_id"`
	// One of pending, overdue, receivable, failed.
	Status      string `json:"status"`
	Amount      string `json:"amount"`
	Reference   string `json:"reference,omitempty"`
	Description string `json:"description,omitempty"`
	Method      string `json:"method,omitempty"`
	CreatedAt   string `json:"created_at"`
	DueAt       string `json:"due_at,omitempty"`
}

type LedgerEntry struct {
	InternalID string `json:"internal_id"`
	// The client's own identifier, or one derived from the row when the file had none.
	ExternalID  string     `json:"external_id,omitempty"`
	Reference   string     `json:"reference,omitempty"`
	Description string     `json:"description,omitempty"`
	OccurredAt  *time.Time `json:"occurred_at,omitempty"`
}

type ReviewRequest struct {
	// One of confirmed, rejected.
	Decision string `json:"decision"`
	// The declaration; a named key stands in when empty.
	Reviewer string `json:"reviewer,omitempty"`
}

type Finding struct {
	ExceptionID string `json:"exception_id"`
	RunID       string `json:"run_id,omitempty"`
	SourceID    string `json:"source_id,omitempty"`
	// One of missing_in_ledger, orphan_in_ledger, ambiguous_match, amount_mismatch, date_mismatch.
	Kind string `json:"kind"`
	// One of high, medium, low.
	Severity      string        `json:"severity,omitempty"`
	RecordID      string        `json:"record_id,omitempty"`
	ExternalID    string        `json:"external_id,omitempty"`
	InternalIds   []string      `json:"internal_ids,omitempty"`
	LedgerEntries []LedgerEntry `json:"ledger_entries,omitempty"`
	Amount        string        `json:"amount"`
	AmountMinor   string        `json:"amount_minor,omitempty"`
	Currency      string        `json:"currency"`
	Precision     int64         `json:"precision"`
	OccurredAt    *time.Time    `json:"occurred_at,omitempty"`
	Explanation   string        `json:"explanation,omitempty"`
	Suggestion    string        `json:"suggestion,omitempty"`
	// One of open, resolved, ignored.
	Status        string     `json:"status"`
	Resolution    string     `json:"resolution,omitempty"`
	ResolvedBy    string     `json:"resolved_by,omitempty"`
	ResolvedByKey string     `json:"resolved_by_key,omitempty"`
	ResolvedAt    *time.Time `json:"resolved_at,omitempty"`
	CreatedAt     *time.Time `json:"created_at"`
}

type CaseRow struct {
	ID          string     `json:"id,omitempty"`
	ExternalID  string     `json:"external_id,omitempty"`
	Reference   string     `json:"reference,omitempty"`
	Description string     `json:"description,omitempty"`
	OccurredAt  *time.Time `json:"occurred_at,omitempty"`
	Amount      string     `json:"amount"`
	Currency    string     `json:"currency"`
}

type Case struct {
	// Unique inside the run.
	CaseID string `json:"case_id"`
	RunID  string `json:"run_id,omitempty"`
	// One of amount_differs, repeated_in_statement, repeated_in_ledger, not_in_statement, not_in_ledger, ambiguous, dates_apart.
	Kind string `json:"kind"`
	// One of open, decided.
	Status string `json:"status"`
	// One of high, medium, low.
	Severity string `json:"severity,omitempty"`
	// In Brazilian Portuguese.
	Title string `json:"title,omitempty"`
	// In Brazilian Portuguese.
	Explanation string `json:"explanation,omitempty"`
	// In Brazilian Portuguese.
	Suggestion     string    `json:"suggestion,omitempty"`
	Statement      []CaseRow `json:"statement,omitempty"`
	StatementCount int64     `json:"statement_count,omitempty"`
	Ledger         []CaseRow `json:"ledger,omitempty"`
	LedgerCount    int64     `json:"ledger_count,omitempty"`
	ExceptionIds   []string  `json:"exception_ids,omitempty"`
	// Money the statement moved and the ledger does not explain.
	Unrecorded string `json:"unrecorded,omitempty"`
	// Money the ledger claims and the statement does not show.
	Unconfirmed string `json:"unconfirmed,omitempty"`
	Currency    string `json:"currency"`
	MoneyIn     bool   `json:"money_in,omitempty"`
	// Why the difference is there, the surest first. Worked out from the rows alone, so the same files always have the same causes. Empty when nothing fits.
	Causes []CaseCause `json:"causes,omitempty"`
	// The latest decision on the findings of the case.
	Decision  map[string]any `json:"decision,omitempty"`
	CreatedAt *time.Time     `json:"created_at"`
}

type CaseCause struct {
	// One of fee, refund, returned, paid_together, fee_withheld, typing_error, opposite_direction, installment, still_to_come.
	Kind string `json:"kind"`
	// Proved when the statement itself says it or when it would fit by chance less than once in 500 times. One of proved, likely.
	Certainty string `json:"certainty,omitempty"`
	// In Brazilian Portuguese.
	Title string `json:"title,omitempty"`
	// In Brazilian Portuguese.
	Explanation string `json:"explanation,omitempty"`
	// In Brazilian Portuguese.
	Suggestion string `json:"suggestion,omitempty"`
	// The rows that prove it and are not in the case.
	Statement      []CaseRow `json:"statement,omitempty"`
	StatementCount int64     `json:"statement_count,omitempty"`
	// The rows that prove it and are not in the case.
	Ledger      []CaseRow `json:"ledger,omitempty"`
	LedgerCount int64     `json:"ledger_count,omitempty"`
	// Findings of other cases that this cause explains too.
	ExceptionIds []string `json:"exception_ids,omitempty"`
}

type CaseSummary struct {
	RunID   string `json:"run_id"`
	Open    int64  `json:"open,omitempty"`
	Decided int64  `json:"decided,omitempty"`
	// Open cases that have a cause.
	Explained int64 `json:"explained,omitempty"`
	// The money of the open cases, by direction and side.
	Totals []map[string]any `json:"totals,omitempty"`
	// The open differences cancel out, so the balances agree and the money does not.
	Offsetting bool `json:"offsetting,omitempty"`
}

type ResolveFindingRequest struct {
	// One of resolved, ignored.
	Status     string `json:"status"`
	Resolution string `json:"resolution"`
	// The declaration; a named key stands in when empty.
	Reviewer string `json:"reviewer,omitempty"`
}

type ResolveFindingsRequest struct {
	// One of resolved, ignored.
	Status     string `json:"status"`
	Resolution string `json:"resolution"`
	// The declaration; a named key stands in when empty.
	Reviewer     string   `json:"reviewer,omitempty"`
	ExceptionIds []string `json:"exception_ids"`
}

type ResolveFindingsResult struct {
	RunID string `json:"run_id"`
	// One of resolved, ignored.
	Status string `json:"status"`
	// Distinct findings in the request.
	Requested int64 `json:"requested,omitempty"`
	Changed   int64 `json:"changed,omitempty"`
	// Not open, or not findings of this run. They were not changed.
	Skipped       int64      `json:"skipped,omitempty"`
	ResolvedBy    string     `json:"resolved_by,omitempty"`
	ResolvedByKey string     `json:"resolved_by_key,omitempty"`
	ResolvedAt    *time.Time `json:"resolved_at,omitempty"`
}

type FindingSummary struct {
	Open       int64          `json:"open,omitempty"`
	BySeverity map[string]any `json:"by_severity,omitempty"`
}

type AdjustmentRule struct {
	RuleID        string     `json:"rule_id"`
	Name          string     `json:"name"`
	SourceID      string     `json:"source_id,omitempty"`
	Kind          string     `json:"kind"`
	LedgerAccount string     `json:"ledger_account,omitempty"`
	OffsetAccount string     `json:"offset_account,omitempty"`
	Memo          string     `json:"memo,omitempty"`
	MaxAmount     string     `json:"max_amount,omitempty"`
	Approvers     []string   `json:"approvers,omitempty"`
	Active        bool       `json:"active,omitempty"`
	CreatedAt     *time.Time `json:"created_at"`
	UpdatedAt     *time.Time `json:"updated_at,omitempty"`
}

type AdjustmentRuleRequest struct {
	Name          string   `json:"name"`
	SourceID      string   `json:"source_id,omitempty"`
	Kind          string   `json:"kind"`
	LedgerAccount string   `json:"ledger_account"`
	OffsetAccount string   `json:"offset_account"`
	Memo          string   `json:"memo,omitempty"`
	MaxAmount     string   `json:"max_amount"`
	Approvers     []string `json:"approvers"`
	Active        bool     `json:"active,omitempty"`
}

type PrepareAdjustmentRequest struct {
	RuleID string `json:"rule_id,omitempty"`
}

type ApproveAdjustmentRequest struct {
	// Ignored for a person signed in to the console, who is looked up by email.
	Approver string `json:"approver"`
}

type RejectAdjustmentRequest struct {
	Reviewer string `json:"reviewer"`
	Reason   string `json:"reason"`
}

type AdjustmentLine struct {
	Account     string `json:"account,omitempty"`
	Amount      string `json:"amount"`
	AmountMinor string `json:"amount_minor,omitempty"`
}

type AdjustmentDraft struct {
	AdjustmentID  string           `json:"adjustment_id"`
	ExceptionID   string           `json:"exception_id,omitempty"`
	RunID         string           `json:"run_id,omitempty"`
	SourceID      string           `json:"source_id,omitempty"`
	RuleID        string           `json:"rule_id,omitempty"`
	Kind          string           `json:"kind"`
	Currency      string           `json:"currency"`
	Precision     int64            `json:"precision"`
	LedgerAccount string           `json:"ledger_account,omitempty"`
	Amount        string           `json:"amount"`
	AmountMinor   string           `json:"amount_minor,omitempty"`
	Lines         []AdjustmentLine `json:"lines,omitempty"`
	Memo          string           `json:"memo,omitempty"`
	PostingDate   string           `json:"posting_date,omitempty"`
	Status        string           `json:"status"`
	PreparedAt    *time.Time       `json:"prepared_at,omitempty"`
	ApprovedBy    string           `json:"approved_by,omitempty"`
	ApprovedAt    *time.Time       `json:"approved_at,omitempty"`
	Rejection     string           `json:"rejection,omitempty"`
	RejectedBy    string           `json:"rejected_by,omitempty"`
	RejectedAt    *time.Time       `json:"rejected_at,omitempty"`
}

type Close struct {
	CloseID         string `json:"close_id"`
	RunID           string `json:"run_id,omitempty"`
	SourceID        string `json:"source_id,omitempty"`
	Currency        string `json:"currency"`
	Precision       int64  `json:"precision"`
	PeriodStart     string `json:"period_start,omitempty"`
	PeriodEnd       string `json:"period_end,omitempty"`
	StatementTotal  string `json:"statement_total,omitempty"`
	LedgerTotal     string `json:"ledger_total,omitempty"`
	Difference      string `json:"difference,omitempty"`
	AdjustmentTotal string `json:"adjustment_total,omitempty"`
	Residual        string `json:"residual,omitempty"`
	Balanced        bool   `json:"balanced,omitempty"`
	Matched         int64  `json:"matched,omitempty"`
	// Pairs the matcher accepted without a human in the loop.
	AutoMatched           int64      `json:"auto_matched,omitempty"`
	Review                int64      `json:"review,omitempty"`
	Ambiguous             int64      `json:"ambiguous,omitempty"`
	Unmatched             int64      `json:"unmatched,omitempty"`
	ExceptionsTotal       int64      `json:"exceptions_total,omitempty"`
	ExceptionsOpen        int64      `json:"exceptions_open,omitempty"`
	ExceptionsHigh        int64      `json:"exceptions_high,omitempty"`
	ExceptionsMedium      int64      `json:"exceptions_medium,omitempty"`
	ExceptionsLow         int64      `json:"exceptions_low,omitempty"`
	AdjustmentsDraft      int64      `json:"adjustments_draft,omitempty"`
	AdjustmentsApproved   int64      `json:"adjustments_approved,omitempty"`
	AdjustmentsRejected   int64      `json:"adjustments_rejected,omitempty"`
	OpenExceptionIds      []string   `json:"open_exception_ids,omitempty"`
	ApprovedAdjustmentIds []string   `json:"approved_adjustment_ids,omitempty"`
	Note                  string     `json:"note,omitempty"`
	ClosedBy              string     `json:"closed_by,omitempty"`
	ClosedByKey           string     `json:"closed_by_key,omitempty"`
	ClosedAt              *time.Time `json:"closed_at,omitempty"`
	Status                string     `json:"status"`
}

type CloseRequest struct {
	// The declaration; a named key stands in when empty.
	ClosedBy string `json:"closed_by"`
	// Required when the residual is not zero.
	Note string `json:"note,omitempty"`
}

type QueryFilter struct {
	Field string `json:"field"`
	// One of eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull.
	Operator string `json:"operator"`
	// Scalar or list, depending on the operator.
	Value  map[string]any `json:"value,omitempty"`
	Values []string       `json:"values,omitempty"`
}

type FilterRequest struct {
	Filters []QueryFilter `json:"filters,omitempty"`
	// One of and, or.
	LogicalOperator string `json:"logical_operator,omitempty"`
	Limit           int64  `json:"limit,omitempty"`
	Offset          int64  `json:"offset,omitempty"`
	SortBy          string `json:"sort_by,omitempty"`
	// One of asc, desc.
	SortOrder    string `json:"sort_order,omitempty"`
	IncludeCount bool   `json:"include_count,omitempty"`
}

type FilterResponse struct {
	// The filtered rows, typed by the endpoint.
	Data       map[string]any `json:"data,omitempty"`
	TotalCount int64          `json:"total_count,omitempty"`
}

type SearchRequest struct {
	Q              string `json:"q,omitempty"`
	QueryBy        string `json:"query_by,omitempty"`
	FilterBy       string `json:"filter_by,omitempty"`
	SortBy         string `json:"sort_by,omitempty"`
	FacetBy        string `json:"facet_by,omitempty"`
	MaxFacetValues int64  `json:"max_facet_values,omitempty"`
	PerPage        int64  `json:"per_page,omitempty"`
	Page           int64  `json:"page,omitempty"`
	Prefix         bool   `json:"prefix,omitempty"`
	NumTypos       int64  `json:"num_typos,omitempty"`
}

type SearchResponse struct {
	Found        int64            `json:"found,omitempty"`
	OutOf        int64            `json:"out_of,omitempty"`
	Page         int64            `json:"page,omitempty"`
	SearchTimeMs int64            `json:"search_time_ms,omitempty"`
	Hits         []map[string]any `json:"hits,omitempty"`
}

type MultiSearchRequest struct {
	Searches []SearchRequest `json:"searches"`
}

type MultiSearchResponse struct {
	Results []SearchResponse `json:"results,omitempty"`
}

type MetadataRequest struct {
	MetaData map[string]any `json:"meta_data"`
}

type MetadataResponse struct {
	MetaData map[string]any `json:"meta_data,omitempty"`
}

// LedgersService is the ledgers group of operations.
type LedgersService struct{ api *Client }

// LedgersListQuery has what List takes besides its first arguments. Zero values are left out.
type LedgersListQuery struct {
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
	// How multiple field_operator filters combine. One of and, or.
	LogicalOperator string `json:"logical_operator,omitempty"`
	// Filters are field_operator, as in status_eq or created_at_gte.
	Filters map[string]string `json:"-"`
}

// List: Get All Ledgers. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`.
func (s *LedgersService) List(ctx context.Context, query LedgersListQuery) ([]Ledger, error) {
	var out []Ledger
	if err := s.api.call(ctx, http.MethodGet, "/ledgers", request{query: query, filters: query.Filters}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAll is the same as List, one after the other, page after page.
func (s *LedgersService) ListAll(ctx context.Context, query LedgersListQuery) iter.Seq2[Ledger, error] {
	return pages(query.Limit, func(limit, offset int64) ([]Ledger, error) {
		query.Limit, query.Offset = limit, offset
		return s.List(ctx, query)
	})
}

// Create: Create Ledger. The ledger belongs to the account of the key, and only its keys see it. An account may have up to 100; `LGR_ACCOUNT_LIMIT` after that.
func (s *LedgersService) Create(ctx context.Context, body CreateLedger) (*Ledger, error) {
	var out Ledger
	if err := s.api.call(ctx, http.MethodPost, "/ledgers", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get: Get Ledger.
func (s *LedgersService) Get(ctx context.Context, id string) (*Ledger, error) {
	var out Ledger
	if err := s.api.call(ctx, http.MethodGet, "/ledgers/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Rename: Update Ledger.
func (s *LedgersService) Rename(ctx context.Context, id string, body UpdateLedger) (*Ledger, error) {
	var out Ledger
	if err := s.api.call(ctx, http.MethodPut, "/ledgers/"+seg(id), request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Search: Filter Ledgers.
func (s *LedgersService) Search(ctx context.Context, body FilterRequest) (*FilterResponse, error) {
	var out FilterResponse
	if err := s.api.call(ctx, http.MethodPost, "/ledgers/filter", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// BalancesService is the balances group of operations.
type BalancesService struct{ api *Client }

// BalancesListQuery has what List takes besides its first arguments. Zero values are left out.
type BalancesListQuery struct {
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
	// How multiple field_operator filters combine. One of and, or.
	LogicalOperator string `json:"logical_operator,omitempty"`
	// Filters are field_operator, as in status_eq or created_at_gte.
	Filters map[string]string `json:"-"`
}

// List: Get Balances. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`.
func (s *BalancesService) List(ctx context.Context, query BalancesListQuery) ([]Balance, error) {
	var out []Balance
	if err := s.api.call(ctx, http.MethodGet, "/balances", request{query: query, filters: query.Filters}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAll is the same as List, one after the other, page after page.
func (s *BalancesService) ListAll(ctx context.Context, query BalancesListQuery) iter.Seq2[Balance, error] {
	return pages(query.Limit, func(limit, offset int64) ([]Balance, error) {
		query.Limit, query.Offset = limit, offset
		return s.List(ctx, query)
	})
}

// Create: Create Balance. The ledger and the identity must belong to the account of the key. An account's `indicator` is its own, so two accounts may both have `@caixa`. `track_fund_lineage` is not available to accounts created by sign-up.
func (s *BalancesService) Create(ctx context.Context, body CreateBalance) (*Balance, error) {
	var out Balance
	if err := s.api.call(ctx, http.MethodPost, "/balances", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// BalancesGetQuery has what Get takes besides its first arguments. Zero values are left out.
type BalancesGetQuery struct {
	// Related entities to embed, e.g. ledger or identity.
	Include []string `json:"include,omitempty"`
	// Include balances held by queued transactions.
	WithQueued bool `json:"with_queued,omitempty"`
}

// Get: Get Balance.
func (s *BalancesService) Get(ctx context.Context, id string, query BalancesGetQuery) (*Balance, error) {
	var out Balance
	if err := s.api.call(ctx, http.MethodGet, "/balances/"+seg(id), request{query: query}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ByName: Get Balance By Indicator. Finds the balance among those of the account of the key.
func (s *BalancesService) ByName(ctx context.Context, indicator string, currency string) (*Balance, error) {
	var out Balance
	if err := s.api.call(ctx, http.MethodGet, "/balances/indicator/"+seg(indicator)+"/currency/"+seg(currency), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// BalancesAtQuery has what At takes besides its first arguments. Zero values are left out.
type BalancesAtQuery struct {
	// Instant to reconstruct the balance at.
	Timestamp *time.Time `json:"timestamp,omitempty"`
	// Reconstruct lineage from this balance instead of the source.
	FromSource string `json:"from_source,omitempty"`
}

// At: Get Balance At Time.
func (s *BalancesService) At(ctx context.Context, id string, query BalancesAtQuery) (*Balance, error) {
	var out Balance
	if err := s.api.call(ctx, http.MethodGet, "/balances/"+seg(id)+"/at", request{query: query}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Search: Filter Balances.
func (s *BalancesService) Search(ctx context.Context, body FilterRequest) (*FilterResponse, error) {
	var out FilterResponse
	if err := s.api.call(ctx, http.MethodPost, "/balances/filter", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SetIdentity: Update Balance Identity.
func (s *BalancesService) SetIdentity(ctx context.Context, id string, body UpdateBalanceIdentity) (*Balance, error) {
	var out Balance
	if err := s.api.call(ctx, http.MethodPut, "/balances/"+seg(id)+"/identity", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Lineage: Get Balance Lineage.
func (s *BalancesService) Lineage(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodGet, "/balances/"+seg(id)+"/lineage", request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// BalancesSnapshotQuery has what Snapshot takes besides its first arguments. Zero values are left out.
type BalancesSnapshotQuery struct {
	BatchSize int64 `json:"batch_size,omitempty"`
}

// Snapshot: Take Balance Snapshots.
func (s *BalancesService) Snapshot(ctx context.Context, body map[string]any, query BalancesSnapshotQuery) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPost, "/balances-snapshots", request{body: body, query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// TransactionsService is the transactions group of operations.
type TransactionsService struct{ api *Client }

// TransactionsListQuery has what List takes besides its first arguments. Zero values are left out.
type TransactionsListQuery struct {
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
	// How multiple field_operator filters combine. One of and, or.
	LogicalOperator string `json:"logical_operator,omitempty"`
	// Filters are field_operator, as in status_eq or created_at_gte.
	Filters map[string]string `json:"-"`
}

// List: Get All Transactions. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`.
func (s *TransactionsService) List(ctx context.Context, query TransactionsListQuery) ([]Transaction, error) {
	var out []Transaction
	if err := s.api.call(ctx, http.MethodGet, "/transactions", request{query: query, filters: query.Filters}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAll is the same as List, one after the other, page after page.
func (s *TransactionsService) ListAll(ctx context.Context, query TransactionsListQuery) iter.Seq2[Transaction, error] {
	return pages(query.Limit, func(limit, offset int64) ([]Transaction, error) {
		query.Limit, query.Offset = limit, offset
		return s.List(ctx, query)
	})
}

// Create: Queue Transaction.
func (s *TransactionsService) Create(ctx context.Context, body RecordTransaction) (*Transaction, error) {
	var out Transaction
	if err := s.api.call(ctx, http.MethodPost, "/transactions", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get: Get Transaction.
func (s *TransactionsService) Get(ctx context.Context, id string) (*Transaction, error) {
	var out Transaction
	if err := s.api.call(ctx, http.MethodGet, "/transactions/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ByReference: Get Transaction By Ref.
func (s *TransactionsService) ByReference(ctx context.Context, reference string) (*Transaction, error) {
	var out Transaction
	if err := s.api.call(ctx, http.MethodGet, "/transactions/reference/"+seg(reference), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Search: Filter Transactions.
func (s *TransactionsService) Search(ctx context.Context, body FilterRequest) (*FilterResponse, error) {
	var out FilterResponse
	if err := s.api.call(ctx, http.MethodPost, "/transactions/filter", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Refund: Refund Transaction.
func (s *TransactionsService) Refund(ctx context.Context, id string, body map[string]any) (*Transaction, error) {
	var out Transaction
	if err := s.api.call(ctx, http.MethodPost, "/refund-transaction/"+seg(id), request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Settle: Update Inflight Status.
func (s *TransactionsService) Settle(ctx context.Context, txID string, body InflightUpdate) (*Transaction, error) {
	var out Transaction
	if err := s.api.call(ctx, http.MethodPut, "/transactions/inflight/"+seg(txID), request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateMany: Create Bulk Transactions.
func (s *TransactionsService) CreateMany(ctx context.Context, body BulkTransactionRequest) (*BulkTransactionResult, error) {
	var out BulkTransactionResult
	if err := s.api.call(ctx, http.MethodPost, "/transactions/bulk", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CommitMany: Bulk Commit Inflight.
func (s *TransactionsService) CommitMany(ctx context.Context, body BulkInflightCommitRequest) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPost, "/transactions/inflight/bulk/commit", request{body: body}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// VoidMany: Bulk Void Inflight.
func (s *TransactionsService) VoidMany(ctx context.Context, body BulkInflightVoidRequest) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPost, "/transactions/inflight/bulk/void", request{body: body}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Lineage: Get Transaction Lineage.
func (s *TransactionsService) Lineage(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodGet, "/transactions/"+seg(id)+"/lineage", request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// TransactionsRecoverQuery has what Recover takes besides its first arguments. Zero values are left out.
type TransactionsRecoverQuery struct {
	// Decimal amount above which queued transactions are recovered.
	Threshold string `json:"threshold,omitempty"`
}

// Recover: Recover Queued Transactions.
func (s *TransactionsService) Recover(ctx context.Context, body map[string]any, query TransactionsRecoverQuery) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPost, "/transactions/recover", request{body: body, query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// IdentitiesService is the identities group of operations.
type IdentitiesService struct{ api *Client }

// IdentitiesListQuery has what List takes besides its first arguments. Zero values are left out.
type IdentitiesListQuery struct {
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
	// How multiple field_operator filters combine. One of and, or.
	LogicalOperator string `json:"logical_operator,omitempty"`
	// Filters are field_operator, as in status_eq or created_at_gte.
	Filters map[string]string `json:"-"`
}

// List: Get All Identities. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`.
func (s *IdentitiesService) List(ctx context.Context, query IdentitiesListQuery) ([]Identity, error) {
	var out []Identity
	if err := s.api.call(ctx, http.MethodGet, "/identities", request{query: query, filters: query.Filters}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAll is the same as List, one after the other, page after page.
func (s *IdentitiesService) ListAll(ctx context.Context, query IdentitiesListQuery) iter.Seq2[Identity, error] {
	return pages(query.Limit, func(limit, offset int64) ([]Identity, error) {
		query.Limit, query.Offset = limit, offset
		return s.List(ctx, query)
	})
}

// Create: Create Identity. The identity belongs to the account of the key, and only its keys see it.
func (s *IdentitiesService) Create(ctx context.Context, body CreateIdentity) (*Identity, error) {
	var out Identity
	if err := s.api.call(ctx, http.MethodPost, "/identities", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get: Get Identity.
func (s *IdentitiesService) Get(ctx context.Context, id string) (*Identity, error) {
	var out Identity
	if err := s.api.call(ctx, http.MethodGet, "/identities/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Update: Update Identity.
func (s *IdentitiesService) Update(ctx context.Context, id string, body CreateIdentity) (*Identity, error) {
	var out Identity
	if err := s.api.call(ctx, http.MethodPut, "/identities/"+seg(id), request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Delete: Delete Identity.
func (s *IdentitiesService) Delete(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodDelete, "/identities/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Search: Filter Identities.
func (s *IdentitiesService) Search(ctx context.Context, body FilterRequest) (*FilterResponse, error) {
	var out FilterResponse
	if err := s.api.call(ctx, http.MethodPost, "/identities/filter", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ProtectedFields: Get Tokenized Fields.
func (s *IdentitiesService) ProtectedFields(ctx context.Context, id string) ([]string, error) {
	var out []string
	if err := s.api.call(ctx, http.MethodGet, "/identities/"+seg(id)+"/tokenized-fields", request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Protect: Tokenize Identity.
func (s *IdentitiesService) Protect(ctx context.Context, id string, body TokenizeRequest) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPost, "/identities/"+seg(id)+"/tokenize", request{body: body}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ProtectField: Tokenize Identity Field.
func (s *IdentitiesService) ProtectField(ctx context.Context, id string, field string, body map[string]any) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPost, "/identities/"+seg(id)+"/tokenize/"+seg(field), request{body: body}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Reveal: Detokenize Identity. Needs an API key of the operator. A console session is refused, even an owner's.
func (s *IdentitiesService) Reveal(ctx context.Context, id string, body DetokenizeRequest) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPost, "/identities/"+seg(id)+"/detokenize", request{body: body}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// RevealField: Detokenize Identity Field. Needs an API key of the operator. A console session is refused, even an owner's.
func (s *IdentitiesService) RevealField(ctx context.Context, id string, field string) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodGet, "/identities/"+seg(id)+"/detokenize/"+seg(field), request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// AccountsService is the accounts group of operations.
type AccountsService struct{ api *Client }

// AccountsListQuery has what List takes besides its first arguments. Zero values are left out.
type AccountsListQuery struct {
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
	// How multiple field_operator filters combine. One of and, or.
	LogicalOperator string `json:"logical_operator,omitempty"`
	// Filters are field_operator, as in status_eq or created_at_gte.
	Filters map[string]string `json:"-"`
}

// List: Get All Accounts. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`.
func (s *AccountsService) List(ctx context.Context, query AccountsListQuery) ([]Account, error) {
	var out []Account
	if err := s.api.call(ctx, http.MethodGet, "/accounts", request{query: query, filters: query.Filters}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAll is the same as List, one after the other, page after page.
func (s *AccountsService) ListAll(ctx context.Context, query AccountsListQuery) iter.Seq2[Account, error] {
	return pages(query.Limit, func(limit, offset int64) ([]Account, error) {
		query.Limit, query.Offset = limit, offset
		return s.List(ctx, query)
	})
}

// Create: Create Account.
func (s *AccountsService) Create(ctx context.Context, body CreateAccount) (*Account, error) {
	var out Account
	if err := s.api.call(ctx, http.MethodPost, "/accounts", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AccountsGetQuery has what Get takes besides its first arguments. Zero values are left out.
type AccountsGetQuery struct {
	// Related entities to embed, e.g. ledger or identity.
	Include []string `json:"include,omitempty"`
}

// Get: Get Account.
func (s *AccountsService) Get(ctx context.Context, id string, query AccountsGetQuery) (*Account, error) {
	var out Account
	if err := s.api.call(ctx, http.MethodGet, "/accounts/"+seg(id), request{query: query}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Search: Filter Accounts.
func (s *AccountsService) Search(ctx context.Context, body FilterRequest) (*FilterResponse, error) {
	var out FilterResponse
	if err := s.api.call(ctx, http.MethodPost, "/accounts/filter", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// MonitorsService is the monitors group of operations.
type MonitorsService struct{ api *Client }

// List: Get All Balance Monitors.
func (s *MonitorsService) List(ctx context.Context) ([]BalanceMonitor, error) {
	var out []BalanceMonitor
	if err := s.api.call(ctx, http.MethodGet, "/balance-monitors", request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Create: Create Balance Monitor.
func (s *MonitorsService) Create(ctx context.Context, body CreateBalanceMonitor) (*BalanceMonitor, error) {
	var out BalanceMonitor
	if err := s.api.call(ctx, http.MethodPost, "/balance-monitors", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get: Get Balance Monitor.
func (s *MonitorsService) Get(ctx context.Context, id string) (*BalanceMonitor, error) {
	var out BalanceMonitor
	if err := s.api.call(ctx, http.MethodGet, "/balance-monitors/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// OfBalance: Get Balance Monitors By Balance ID.
func (s *MonitorsService) OfBalance(ctx context.Context, balanceId string) ([]BalanceMonitor, error) {
	var out []BalanceMonitor
	if err := s.api.call(ctx, http.MethodGet, "/balance-monitors/balances/"+seg(balanceId), request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Update: Update Balance Monitor.
func (s *MonitorsService) Update(ctx context.Context, id string, body CreateBalanceMonitor) (*BalanceMonitor, error) {
	var out BalanceMonitor
	if err := s.api.call(ctx, http.MethodPut, "/balance-monitors/"+seg(id), request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Delete: Delete Balance Monitor.
func (s *MonitorsService) Delete(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodDelete, "/balance-monitors/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// HooksService is the hooks group of operations.
type HooksService struct{ api *Client }

// HooksListQuery has what List takes besides its first arguments. Zero values are left out.
type HooksListQuery struct {
	// One of PRE_TRANSACTION, POST_TRANSACTION.
	Type string `json:"type,omitempty"`
}

// List: List Hooks.
func (s *HooksService) List(ctx context.Context, query HooksListQuery) ([]Hook, error) {
	var out []Hook
	if err := s.api.call(ctx, http.MethodGet, "/hooks", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Create: Register Hook.
func (s *HooksService) Create(ctx context.Context, body Hook) (*Hook, error) {
	var out Hook
	if err := s.api.call(ctx, http.MethodPost, "/hooks", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get: Get Hook.
func (s *HooksService) Get(ctx context.Context, id string) (*Hook, error) {
	var out Hook
	if err := s.api.call(ctx, http.MethodGet, "/hooks/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Update: Update Hook.
func (s *HooksService) Update(ctx context.Context, id string, body Hook) (*Hook, error) {
	var out Hook
	if err := s.api.call(ctx, http.MethodPut, "/hooks/"+seg(id), request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Delete: Delete Hook.
func (s *HooksService) Delete(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodDelete, "/hooks/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// MetadataService is the metadata group of operations.
type MetadataService struct{ api *Client }

// Update: Update Metadata.
func (s *MetadataService) Update(ctx context.Context, entityId string, body MetadataRequest) (*MetadataResponse, error) {
	var out MetadataResponse
	if err := s.api.call(ctx, http.MethodPost, "/"+seg(entityId)+"/metadata", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ApiKeysService is the apiKeys group of operations.
type ApiKeysService struct{ api *Client }

// ApiKeysListQuery has what List takes besides its first arguments. Zero values are left out.
type ApiKeysListQuery struct {
	// Filter API keys by owner. The master key may read any owner.
	Owner string `json:"owner,omitempty"`
}

// List: List API Keys.
func (s *ApiKeysService) List(ctx context.Context, query ApiKeysListQuery) ([]APIKey, error) {
	var out []APIKey
	if err := s.api.call(ctx, http.MethodGet, "/api-keys", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Create: Create API Key. A caller other than the master key grants at most its own scopes, until its own expiry. A person signed in to the console grants no `api-keys` scope, for up to one year, and the key is revoked when they lose their access.
func (s *ApiKeysService) Create(ctx context.Context, body CreateAPIKeyRequest) (*APIKey, error) {
	var out APIKey
	if err := s.api.call(ctx, http.MethodPost, "/api-keys", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Revoke: Revoke API Key.
func (s *ApiKeysService) Revoke(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodDelete, "/api-keys/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SourcesService is the sources group of operations.
type SourcesService struct{ api *Client }

// SourcesListQuery has what List takes besides its first arguments. Zero values are left out.
type SourcesListQuery struct {
	// Filter by active flag; omitted means both. One of true, false.
	Active string `json:"active,omitempty"`
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
}

// List: Get Reconciliation Sources.
func (s *SourcesService) List(ctx context.Context, query SourcesListQuery) ([]Source, error) {
	var out []Source
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/sources", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAll is the same as List, one after the other, page after page.
func (s *SourcesService) ListAll(ctx context.Context, query SourcesListQuery) iter.Seq2[Source, error] {
	return pages(query.Limit, func(limit, offset int64) ([]Source, error) {
		query.Limit, query.Offset = limit, offset
		return s.List(ctx, query)
	})
}

// Create: Create Reconciliation Source.
func (s *SourcesService) Create(ctx context.Context, body SourceRequest) (*Source, error) {
	var out Source
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/sources", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get: Get Reconciliation Source.
func (s *SourcesService) Get(ctx context.Context, id string) (*Source, error) {
	var out Source
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/sources/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Update: Update Reconciliation Source. A header value sent back as `********` keeps the stored one, as long as `kind`, the scheme, host and port of `url` and the set of `allowed_hosts` stay the same. Otherwise the answer is 400 and the value has to be sent again.
func (s *SourcesService) Update(ctx context.Context, id string, body SourceRequest) (*Source, error) {
	var out Source
	if err := s.api.call(ctx, http.MethodPut, "/reconciliation/sources/"+seg(id), request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Upload: Upload To Reconciliation Source.
func (s *SourcesService) Upload(ctx context.Context, id string, file File) (*Ingest, error) {
	var out Ingest
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/sources/"+seg(id)+"/upload", request{file: &file}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Push: Push To Reconciliation Source. Each line may say which payment it is part of, with `payment_id`, `movement` (payment, fee, refund, dispute, payout or other) and `method`. Those payments then appear in `/reconciliation/payments`.
func (s *SourcesService) Push(ctx context.Context, id string, body map[string]any) (*Ingest, error) {
	var out Ingest
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/sources/"+seg(id)+"/records", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Pull: Pull Reconciliation Source.
func (s *SourcesService) Pull(ctx context.Context, id string, body map[string]any) (*Ingest, error) {
	var out Ingest
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/sources/"+seg(id)+"/pull", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Preview: Try an API before connecting it. Asks the API of an http source once, and a few times more to find out how it hands out its pages. Nothing is stored. With `detect`, what the configuration does not say is suggested: where the list is, which field is which, how the next page and the days are asked for.
func (s *SourcesService) Preview(ctx context.Context, body SourcePreviewRequest) (*SourcePreview, error) {
	var out SourcePreview
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/sources/preview", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Match: Start Reconciliation Match.
func (s *SourcesService) Match(ctx context.Context, id string, body RunRequest) (*Run, error) {
	var out Run
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/sources/"+seg(id)+"/match", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SetFees: Set Reconciliation Source Fees.
func (s *SourcesService) SetFees(ctx context.Context, id string, body map[string]any) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPut, "/reconciliation/sources/"+seg(id)+"/fees", request{body: body}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SetOpenPayments: Replace Reconciliation Open Payments. The charges of a source that moved no money yet, in place of the ones sent before. Tract asks the providers it connects to by itself; this is for a system of your own. One bad item refuses all of them.
func (s *SourcesService) SetOpenPayments(ctx context.Context, id string, body []OpenPayment) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPut, "/reconciliation/sources/"+seg(id)+"/open-payments", request{body: body}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ConnectAsaas: Connect Asaas.
func (s *SourcesService) ConnectAsaas(ctx context.Context, body ConnectProviderRequest) (*ConnectProviderResponse, error) {
	var out ConnectProviderResponse
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/connect/asaas", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ConnectMercadoPago: Connect Mercado Pago.
func (s *SourcesService) ConnectMercadoPago(ctx context.Context, body ConnectProviderRequest) (*ConnectProviderResponse, error) {
	var out ConnectProviderResponse
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/connect/mercadopago", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ConnectPagarMe: Connect Pagar.me.
func (s *SourcesService) ConnectPagarMe(ctx context.Context, body ConnectProviderRequest) (*ConnectProviderResponse, error) {
	var out ConnectProviderResponse
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/connect/pagarme", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ConnectStripe: Connect Stripe.
func (s *SourcesService) ConnectStripe(ctx context.Context, body ConnectProviderRequest) (*ConnectProviderResponse, error) {
	var out ConnectProviderResponse
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/connect/stripe", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ConnectAbacatePay: Connect Abacate Pay.
func (s *SourcesService) ConnectAbacatePay(ctx context.Context, body ConnectProviderRequest) (*ConnectProviderResponse, error) {
	var out ConnectProviderResponse
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/connect/abacatepay", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// StatementsService is the statements group of operations.
type StatementsService struct{ api *Client }

// StatementsListQuery has what List takes besides its first arguments. Zero values are left out.
type StatementsListQuery struct {
	SourceID string `json:"source_id,omitempty"`
	Status   string `json:"status,omitempty"`
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
}

// List: Get Reconciliation Ingests.
func (s *StatementsService) List(ctx context.Context, query StatementsListQuery) ([]Ingest, error) {
	var out []Ingest
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/ingests", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAll is the same as List, one after the other, page after page.
func (s *StatementsService) ListAll(ctx context.Context, query StatementsListQuery) iter.Seq2[Ingest, error] {
	return pages(query.Limit, func(limit, offset int64) ([]Ingest, error) {
		query.Limit, query.Offset = limit, offset
		return s.List(ctx, query)
	})
}

// Get: Get Reconciliation Ingest.
func (s *StatementsService) Get(ctx context.Context, id string) (*Ingest, error) {
	var out Ingest
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/ingests/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// StatementsLinesQuery has what Lines takes besides its first arguments. Zero values are left out.
type StatementsLinesQuery struct {
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
}

// Lines: Get Reconciliation Ingest Records.
func (s *StatementsService) Lines(ctx context.Context, id string, query StatementsLinesQuery) ([]StatementLine, error) {
	var out []StatementLine
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/ingests/"+seg(id)+"/records", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// LinesAll is the same as Lines, one after the other, page after page.
func (s *StatementsService) LinesAll(ctx context.Context, id string, query StatementsLinesQuery) iter.Seq2[StatementLine, error] {
	return pages(query.Limit, func(limit, offset int64) ([]StatementLine, error) {
		query.Limit, query.Offset = limit, offset
		return s.Lines(ctx, id, query)
	})
}

// BookService is the book group of operations.
type BookService struct{ api *Client }

// Push: Push Reconciliation Ledger Entries.
func (s *BookService) Push(ctx context.Context, body map[string]any) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/ledger/entries", request{body: body}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// BookUploadForm has what Upload takes besides its first arguments. Zero values are left out.
type BookUploadForm struct {
	Currency string `json:"currency"`
	// 100 for cents.
	Precision int64  `json:"precision"`
	Label     string `json:"label,omitempty"`
	// One of plain, br, us.
	AmountFormat string `json:"amount_format,omitempty"`
	// A JSON object that says which column is which.
	FieldMap string `json:"field_map,omitempty"`
}

// Upload: Import Reconciliation Ledger.
func (s *BookService) Upload(ctx context.Context, file File, form BookUploadForm) (*BookImport, error) {
	var out BookImport
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/ledger/import", request{file: &file, form: form}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RunsService is the runs group of operations.
type RunsService struct{ api *Client }

// RunsListQuery has what List takes besides its first arguments. Zero values are left out.
type RunsListQuery struct {
	SourceID string `json:"source_id,omitempty"`
	Status   string `json:"status,omitempty"`
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
}

// List: Get Reconciliation Runs.
func (s *RunsService) List(ctx context.Context, query RunsListQuery) ([]Run, error) {
	var out []Run
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/runs", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAll is the same as List, one after the other, page after page.
func (s *RunsService) ListAll(ctx context.Context, query RunsListQuery) iter.Seq2[Run, error] {
	return pages(query.Limit, func(limit, offset int64) ([]Run, error) {
		query.Limit, query.Offset = limit, offset
		return s.List(ctx, query)
	})
}

// Get: Get Reconciliation Run.
func (s *RunsService) Get(ctx context.Context, id string) (*Run, error) {
	var out Run
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/runs/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RunsPairsQuery has what Pairs takes besides its first arguments. Zero values are left out.
type RunsPairsQuery struct {
	Status string `json:"status,omitempty"`
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
}

// Pairs: Get Reconciliation Run Pairs.
func (s *RunsService) Pairs(ctx context.Context, id string, query RunsPairsQuery) ([]Pair, error) {
	var out []Pair
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/runs/"+seg(id)+"/pairs", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// PairsAll is the same as Pairs, one after the other, page after page.
func (s *RunsService) PairsAll(ctx context.Context, id string, query RunsPairsQuery) iter.Seq2[Pair, error] {
	return pages(query.Limit, func(limit, offset int64) ([]Pair, error) {
		query.Limit, query.Offset = limit, offset
		return s.Pairs(ctx, id, query)
	})
}

// RunsFindingsQuery has what Findings takes besides its first arguments. Zero values are left out.
type RunsFindingsQuery struct {
	Status string `json:"status,omitempty"`
	Kind   string `json:"kind,omitempty"`
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
}

// Findings: Get Reconciliation Run Exceptions.
func (s *RunsService) Findings(ctx context.Context, id string, query RunsFindingsQuery) ([]Finding, error) {
	var out []Finding
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/runs/"+seg(id)+"/exceptions", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// FindingsAll is the same as Findings, one after the other, page after page.
func (s *RunsService) FindingsAll(ctx context.Context, id string, query RunsFindingsQuery) iter.Seq2[Finding, error] {
	return pages(query.Limit, func(limit, offset int64) ([]Finding, error) {
		query.Limit, query.Offset = limit, offset
		return s.Findings(ctx, id, query)
	})
}

// FindingSummary: Get Reconciliation Exception Summary.
func (s *RunsService) FindingSummary(ctx context.Context, id string) (*FindingSummary, error) {
	var out FindingSummary
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/runs/"+seg(id)+"/exceptions/summary", request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RunsCasesQuery has what Cases takes besides its first arguments. Zero values are left out.
type RunsCasesQuery struct {
	// One of open, decided.
	Status string `json:"status,omitempty"`
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
}

// Cases: Get Reconciliation Run Cases. The findings of a run put together by what happened, with the rows of both sides and the money in each. One wrong amount is one case and two findings. The most serious come first. A case is open while any of its findings is, so it is decided by resolving `exception_ids`. Runs from before cases were kept have none.
func (s *RunsService) Cases(ctx context.Context, id string, query RunsCasesQuery) ([]Case, error) {
	var out []Case
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/runs/"+seg(id)+"/cases", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// CasesAll is the same as Cases, one after the other, page after page.
func (s *RunsService) CasesAll(ctx context.Context, id string, query RunsCasesQuery) iter.Seq2[Case, error] {
	return pages(query.Limit, func(limit, offset int64) ([]Case, error) {
		query.Limit, query.Offset = limit, offset
		return s.Cases(ctx, id, query)
	})
}

// CaseSummary: Get Reconciliation Case Summary. How many cases are open and how much money is in them, by direction.
func (s *RunsService) CaseSummary(ctx context.Context, id string) (*CaseSummary, error) {
	var out CaseSummary
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/runs/"+seg(id)+"/cases/summary", request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Fees: Get Reconciliation Run Fees.
func (s *RunsService) Fees(ctx context.Context, id string) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/runs/"+seg(id)+"/fees", request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ResolveFindings: Resolve Reconciliation Exceptions. Records the same decision on several findings of one run, all in one step, with the audit fields of a single resolution. Findings that are not open, or not of this run, are left as they are and counted as skipped, so a caller has to compare `changed` with `requested`.
func (s *RunsService) ResolveFindings(ctx context.Context, id string, body ResolveFindingsRequest) (*ResolveFindingsResult, error) {
	var out ResolveFindingsResult
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/runs/"+seg(id)+"/exceptions/resolve", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Close: Close Reconciliation Run.
func (s *RunsService) Close(ctx context.Context, id string, body CloseRequest) (*Close, error) {
	var out Close
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/runs/"+seg(id)+"/close", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetClose: Get Reconciliation Run Close.
func (s *RunsService) GetClose(ctx context.Context, id string) (*Close, error) {
	var out Close
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/runs/"+seg(id)+"/close", request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// PairsService is the pairs group of operations.
type PairsService struct{ api *Client }

// Get: Get Reconciliation Pair.
func (s *PairsService) Get(ctx context.Context, id string) (*Pair, error) {
	var out Pair
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/pairs/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Review: Review Reconciliation Pair.
func (s *PairsService) Review(ctx context.Context, id string, body ReviewRequest) (*Pair, error) {
	var out Pair
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/pairs/"+seg(id)+"/review", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// FindingsService is the findings group of operations.
type FindingsService struct{ api *Client }

// Get: Get Reconciliation Exception.
func (s *FindingsService) Get(ctx context.Context, id string) (*Finding, error) {
	var out Finding
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/exceptions/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Resolve: Resolve Reconciliation Exception.
func (s *FindingsService) Resolve(ctx context.Context, id string, body ResolveFindingRequest) (*Finding, error) {
	var out Finding
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/exceptions/"+seg(id)+"/resolve", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Adjustments: Get Reconciliation Exception Adjustments.
func (s *FindingsService) Adjustments(ctx context.Context, id string) ([]AdjustmentDraft, error) {
	var out []AdjustmentDraft
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/exceptions/"+seg(id)+"/adjustments", request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// PrepareAdjustment: Prepare Reconciliation Adjustment.
func (s *FindingsService) PrepareAdjustment(ctx context.Context, id string, body PrepareAdjustmentRequest) (*AdjustmentDraft, error) {
	var out AdjustmentDraft
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/exceptions/"+seg(id)+"/adjustment", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AdjustmentsService is the adjustments group of operations.
type AdjustmentsService struct{ api *Client }

// AdjustmentsListQuery has what List takes besides its first arguments. Zero values are left out.
type AdjustmentsListQuery struct {
	RunID  string `json:"run_id,omitempty"`
	Status string `json:"status,omitempty"`
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
}

// List: Get Reconciliation Adjustments.
func (s *AdjustmentsService) List(ctx context.Context, query AdjustmentsListQuery) ([]AdjustmentDraft, error) {
	var out []AdjustmentDraft
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/adjustments", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAll is the same as List, one after the other, page after page.
func (s *AdjustmentsService) ListAll(ctx context.Context, query AdjustmentsListQuery) iter.Seq2[AdjustmentDraft, error] {
	return pages(query.Limit, func(limit, offset int64) ([]AdjustmentDraft, error) {
		query.Limit, query.Offset = limit, offset
		return s.List(ctx, query)
	})
}

// Get: Get Reconciliation Adjustment.
func (s *AdjustmentsService) Get(ctx context.Context, id string) (*AdjustmentDraft, error) {
	var out AdjustmentDraft
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/adjustments/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Approve: Approve Reconciliation Adjustment.
func (s *AdjustmentsService) Approve(ctx context.Context, id string, body ApproveAdjustmentRequest) (*AdjustmentDraft, error) {
	var out AdjustmentDraft
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/adjustments/"+seg(id)+"/approve", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Reject: Reject Reconciliation Adjustment.
func (s *AdjustmentsService) Reject(ctx context.Context, id string, body RejectAdjustmentRequest) (*AdjustmentDraft, error) {
	var out AdjustmentDraft
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/adjustments/"+seg(id)+"/reject", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AdjustmentsRulesQuery has what Rules takes besides its first arguments. Zero values are left out.
type AdjustmentsRulesQuery struct {
	SourceID string `json:"source_id,omitempty"`
	Kind     string `json:"kind,omitempty"`
	// Filter by active flag; omitted means both. One of true, false.
	Active string `json:"active,omitempty"`
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
}

// Rules: Get Reconciliation Adjustment Rules.
func (s *AdjustmentsService) Rules(ctx context.Context, query AdjustmentsRulesQuery) ([]AdjustmentRule, error) {
	var out []AdjustmentRule
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/adjustment-rules", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// RulesAll is the same as Rules, one after the other, page after page.
func (s *AdjustmentsService) RulesAll(ctx context.Context, query AdjustmentsRulesQuery) iter.Seq2[AdjustmentRule, error] {
	return pages(query.Limit, func(limit, offset int64) ([]AdjustmentRule, error) {
		query.Limit, query.Offset = limit, offset
		return s.Rules(ctx, query)
	})
}

// GetRule: Get Reconciliation Adjustment Rule.
func (s *AdjustmentsService) GetRule(ctx context.Context, id string) (*AdjustmentRule, error) {
	var out AdjustmentRule
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/adjustment-rules/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateRule: Create Reconciliation Adjustment Rule.
func (s *AdjustmentsService) CreateRule(ctx context.Context, body AdjustmentRuleRequest) (*AdjustmentRule, error) {
	var out AdjustmentRule
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/adjustment-rules", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeactivateRule: Deactivate Reconciliation Adjustment Rule.
func (s *AdjustmentsService) DeactivateRule(ctx context.Context, id string, body map[string]any) (*AdjustmentRule, error) {
	var out AdjustmentRule
	if err := s.api.call(ctx, http.MethodPost, "/reconciliation/adjustment-rules/"+seg(id)+"/deactivate", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ClosesService is the closes group of operations.
type ClosesService struct{ api *Client }

// ClosesListQuery has what List takes besides its first arguments. Zero values are left out.
type ClosesListQuery struct {
	SourceID string `json:"source_id,omitempty"`
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
}

// List: Get Reconciliation Closes.
func (s *ClosesService) List(ctx context.Context, query ClosesListQuery) ([]Close, error) {
	var out []Close
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/closes", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAll is the same as List, one after the other, page after page.
func (s *ClosesService) ListAll(ctx context.Context, query ClosesListQuery) iter.Seq2[Close, error] {
	return pages(query.Limit, func(limit, offset int64) ([]Close, error) {
		query.Limit, query.Offset = limit, offset
		return s.List(ctx, query)
	})
}

// Get: Get Reconciliation Close.
func (s *ClosesService) Get(ctx context.Context, id string) (*Close, error) {
	var out Close
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/closes/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// PaymentsService is the payments group of operations.
type PaymentsService struct{ api *Client }

// PaymentsListQuery has what List takes besides its first arguments. Zero values are left out.
type PaymentsListQuery struct {
	SourceID string `json:"source_id,omitempty"`
	// One of paid, partially_refunded, refunded, disputed, charges_only, pending, overdue, receivable, failed.
	Status string `json:"status,omitempty"`
	// pix, boleto, credit_card, debit_card, card or balance. Others are the provider's own name.
	Method string `json:"method,omitempty"`
	// Part of the payment's identifier, or of the reference or description of any of its lines. An amount finds the payments of that gross amount.
	Search string `json:"search,omitempty"`
	// First day of the payment, included.
	From string `json:"from,omitempty"`
	// Last day of the payment, included.
	To string `json:"to,omitempty"`
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
}

// List: Get Reconciliation Payments. The payments of every provider in one shape, newest first. A payment is the sum of the lines its provider sent, so it always agrees with the reconciliation. Lines pushed with `payment_id` and `movement` are listed too. One that moved no money yet, like an unpaid boleto, is what the provider said at the last pull, or what was sent to `open-payments`.
func (s *PaymentsService) List(ctx context.Context, query PaymentsListQuery) ([]Payment, error) {
	var out []Payment
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/payments", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAll is the same as List, one after the other, page after page.
func (s *PaymentsService) ListAll(ctx context.Context, query PaymentsListQuery) iter.Seq2[Payment, error] {
	return pages(query.Limit, func(limit, offset int64) ([]Payment, error) {
		query.Limit, query.Offset = limit, offset
		return s.List(ctx, query)
	})
}

// PaymentsSummaryQuery has what Summary takes besides its first arguments. Zero values are left out.
type PaymentsSummaryQuery struct {
	SourceID string `json:"source_id,omitempty"`
	// One of paid, partially_refunded, refunded, disputed, charges_only, pending, overdue, receivable, failed.
	Status string `json:"status,omitempty"`
	// pix, boleto, credit_card, debit_card, card or balance. Others are the provider's own name.
	Method string `json:"method,omitempty"`
	// Part of the payment's identifier, or of the reference or description of any of its lines. An amount finds the payments of that gross amount.
	Search string `json:"search,omitempty"`
	// First day of the payment, included.
	From string `json:"from,omitempty"`
	// Last day of the payment, included.
	To string `json:"to,omitempty"`
}

// Summary: Get Reconciliation Payment Summary. The chosen payments added up, one row for each currency.
func (s *PaymentsService) Summary(ctx context.Context, query PaymentsSummaryQuery) ([]PaymentTotal, error) {
	var out []PaymentTotal
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/payments/summary", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// PaymentsPilotReportQuery has what PilotReport takes besides its first arguments. Zero values are left out.
type PaymentsPilotReportQuery struct {
	SourceID string `json:"source_id,omitempty"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
	// One of json, markdown, md.
	Format string `json:"format,omitempty"`
}

// PilotReport: Get Reconciliation Pilot Report.
func (s *PaymentsService) PilotReport(ctx context.Context, query PaymentsPilotReportQuery) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodGet, "/reconciliation/pilot-report", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// WorkflowsService is the workflows group of operations.
type WorkflowsService struct{ api *Client }

// WorkflowsListQuery has what List takes besides its first arguments. Zero values are left out.
type WorkflowsListQuery struct {
	Status string `json:"status,omitempty"`
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
}

// List: Get Workflows.
func (s *WorkflowsService) List(ctx context.Context, query WorkflowsListQuery) ([]WorkflowDefinition, error) {
	var out []WorkflowDefinition
	if err := s.api.call(ctx, http.MethodGet, "/workflows", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAll is the same as List, one after the other, page after page.
func (s *WorkflowsService) ListAll(ctx context.Context, query WorkflowsListQuery) iter.Seq2[WorkflowDefinition, error] {
	return pages(query.Limit, func(limit, offset int64) ([]WorkflowDefinition, error) {
		query.Limit, query.Offset = limit, offset
		return s.List(ctx, query)
	})
}

// Create: Create Workflow.
func (s *WorkflowsService) Create(ctx context.Context, body CreateWorkflow) (*WorkflowDefinition, error) {
	var out WorkflowDefinition
	if err := s.api.call(ctx, http.MethodPost, "/workflows", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// WorkflowsGetQuery has what Get takes besides its first arguments. Zero values are left out.
type WorkflowsGetQuery struct {
	// Definition version. Omitted means the newest active version.
	Version int64 `json:"version,omitempty"`
}

// Get: Get Workflow.
func (s *WorkflowsService) Get(ctx context.Context, id string, query WorkflowsGetQuery) (*WorkflowDefinition, error) {
	var out WorkflowDefinition
	if err := s.api.call(ctx, http.MethodGet, "/workflows/"+seg(id), request{query: query}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Update: Update Workflow.
func (s *WorkflowsService) Update(ctx context.Context, id string, body UpdateWorkflow) (*WorkflowDefinition, error) {
	var out WorkflowDefinition
	if err := s.api.call(ctx, http.MethodPut, "/workflows/"+seg(id), request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Validate: Validate Workflow.
func (s *WorkflowsService) Validate(ctx context.Context, body CreateWorkflow) (*WorkflowDefinition, error) {
	var out WorkflowDefinition
	if err := s.api.call(ctx, http.MethodPost, "/workflows/validate", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Versions: Get Workflow Versions.
func (s *WorkflowsService) Versions(ctx context.Context, id string) ([]WorkflowDefinition, error) {
	var out []WorkflowDefinition
	if err := s.api.call(ctx, http.MethodGet, "/workflows/"+seg(id)+"/versions", request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// CreateVersion: Create Workflow Version.
func (s *WorkflowsService) CreateVersion(ctx context.Context, id string, body CreateWorkflow) (*WorkflowDefinition, error) {
	var out WorkflowDefinition
	if err := s.api.call(ctx, http.MethodPost, "/workflows/"+seg(id)+"/versions", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Publish: Publish Workflow.
func (s *WorkflowsService) Publish(ctx context.Context, id string, body map[string]any) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPost, "/workflows/"+seg(id)+"/publish", request{body: body}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Archive: Archive Workflow.
func (s *WorkflowsService) Archive(ctx context.Context, id string, body map[string]any) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPost, "/workflows/"+seg(id)+"/archive", request{body: body}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Start: Start Workflow Run.
func (s *WorkflowsService) Start(ctx context.Context, id string, body StartWorkflowRun) (*WorkflowRun, error) {
	var out WorkflowRun
	if err := s.api.call(ctx, http.MethodPost, "/workflows/"+seg(id)+"/runs", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Activities: Get Workflow Activities.
func (s *WorkflowsService) Activities(ctx context.Context) ([]string, error) {
	var out []string
	if err := s.api.call(ctx, http.MethodGet, "/workflow-activities", request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// WorkflowRunsService is the workflowRuns group of operations.
type WorkflowRunsService struct{ api *Client }

// WorkflowRunsListQuery has what List takes besides its first arguments. Zero values are left out.
type WorkflowRunsListQuery struct {
	WorkflowID string `json:"workflow_id,omitempty"`
	Status     string `json:"status,omitempty"`
	// Page size. The default is endpoint-specific (10 or 20).
	Limit  int64 `json:"limit,omitempty"`
	Offset int64 `json:"offset,omitempty"`
}

// List: Get Workflow Runs.
func (s *WorkflowRunsService) List(ctx context.Context, query WorkflowRunsListQuery) ([]WorkflowRun, error) {
	var out []WorkflowRun
	if err := s.api.call(ctx, http.MethodGet, "/workflow-runs", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAll is the same as List, one after the other, page after page.
func (s *WorkflowRunsService) ListAll(ctx context.Context, query WorkflowRunsListQuery) iter.Seq2[WorkflowRun, error] {
	return pages(query.Limit, func(limit, offset int64) ([]WorkflowRun, error) {
		query.Limit, query.Offset = limit, offset
		return s.List(ctx, query)
	})
}

// Get: Get Workflow Run.
func (s *WorkflowRunsService) Get(ctx context.Context, id string) (*WorkflowRun, error) {
	var out WorkflowRun
	if err := s.api.call(ctx, http.MethodGet, "/workflow-runs/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Steps: Get Workflow Run Steps.
func (s *WorkflowRunsService) Steps(ctx context.Context, id string) ([]WorkflowStep, error) {
	var out []WorkflowStep
	if err := s.api.call(ctx, http.MethodGet, "/workflow-runs/"+seg(id)+"/steps", request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Cancel: Cancel Workflow Run.
func (s *WorkflowRunsService) Cancel(ctx context.Context, id string, body map[string]any) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPost, "/workflow-runs/"+seg(id)+"/cancel", request{body: body}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Resume: Resume Workflow Run.
func (s *WorkflowRunsService) Resume(ctx context.Context, id string, body map[string]any) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPost, "/workflow-runs/"+seg(id)+"/resume", request{body: body}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SearchService is the search group of operations.
type SearchService struct{ api *Client }

// Query: Search.
func (s *SearchService) Query(ctx context.Context, collection string, body SearchRequest) (*SearchResponse, error) {
	var out SearchResponse
	if err := s.api.call(ctx, http.MethodPost, "/search/"+seg(collection), request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// QueryMany: Multi Search.
func (s *SearchService) QueryMany(ctx context.Context, body MultiSearchRequest) (*MultiSearchResponse, error) {
	var out MultiSearchResponse
	if err := s.api.call(ctx, http.MethodPost, "/multi-search", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Reindex: Start Reindex.
func (s *SearchService) Reindex(ctx context.Context, body map[string]any) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPost, "/search/reindex", request{body: body}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ReindexProgress: Get Reindex Progress.
func (s *SearchService) ReindexProgress(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodGet, "/search/reindex", request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// BillingService is the billing group of operations.
type BillingService struct{ api *Client }

// Plans: Public plan catalog.
func (s *BillingService) Plans(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodGet, "/billing/plans", request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Subscription: Current subscription, entitlement, usage and plans.
func (s *BillingService) Subscription(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodGet, "/billing/subscription", request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Usage: Current period usage and recent history.
func (s *BillingService) Usage(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodGet, "/billing/usage", request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Company: Who the account is.
func (s *BillingService) Company(ctx context.Context) (*BillingProfile, error) {
	var out BillingProfile
	if err := s.api.call(ctx, http.MethodGet, "/billing/profile", request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SaveCompany: Say who the account is.
func (s *BillingService) SaveCompany(ctx context.Context, body BillingProfileFields) (*BillingProfile, error) {
	var out BillingProfile
	if err := s.api.call(ctx, http.MethodPut, "/billing/profile", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// StartTrial: Start the one-time cardless trial.
func (s *BillingService) StartTrial(ctx context.Context, body map[string]any) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPost, "/billing/trial", request{body: body}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Subscribe: Subscribe to a self-serve plan. Answers with the provider's checkout page. Where plans are sold by Pix (`sells_by_pix` at `/billing/subscription`), it starts the charges instead, and they are at `/billing/invoices`. The first one is due when the trial or the period already paid ends. Asking again for the same plan changes nothing.
func (s *BillingService) Subscribe(ctx context.Context, body map[string]any) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPost, "/billing/checkout", request{body: body}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Invoices: The account's charges, with the Pix code of the open ones. Lines over a paid plan are counted as they arrive, at the price of that moment, and charged apart once the month ends, with ten days to pay. Less than R$ 10.00 waits for the next month. While one of these charges is more than ten days late, the plan stops at its limit.
func (s *BillingService) Invoices(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodGet, "/billing/invoices", request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ClaimPaid: Say that a charge was paid. Tells the operator to look. The plan changes only when they confirm it.
func (s *BillingService) ClaimPaid(ctx context.Context, id string) error {
	return s.api.call(ctx, http.MethodPost, "/billing/invoices/"+seg(id)+"/claim", request{}, nil)
}

// Cancel: Stop the charges. Open charges are removed. The plan stays until the period already paid ends.
func (s *BillingService) Cancel(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPost, "/billing/cancel", request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// License: Issue a signed offline license for the current plan or trial. Only for plans that include it. The others answer 402 BILL_PLAN_LIMIT.
func (s *BillingService) License(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodPost, "/billing/license", request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// WebhookEndpointsService is the webhookEndpoints group of operations.
type WebhookEndpointsService struct{ api *Client }

// List: List the webhooks of the account.
func (s *WebhookEndpointsService) List(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodGet, "/webhooks", request{}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Create: Add a webhook. Answers with the secret that signs what is sent. It is shown this once.
func (s *WebhookEndpointsService) Create(ctx context.Context, body WebhookInput) (*WebhookWithSecret, error) {
	var out WebhookWithSecret
	if err := s.api.call(ctx, http.MethodPost, "/webhooks", request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get: Get a webhook.
func (s *WebhookEndpointsService) Get(ctx context.Context, id string) (*Webhook, error) {
	var out Webhook
	if err := s.api.call(ctx, http.MethodGet, "/webhooks/"+seg(id), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Update: Change a webhook, or turn it on and off. What is left out stays as it is. Turning it off stops what was on its way.
func (s *WebhookEndpointsService) Update(ctx context.Context, id string, body WebhookInput) (*Webhook, error) {
	var out Webhook
	if err := s.api.call(ctx, http.MethodPut, "/webhooks/"+seg(id), request{body: body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Delete: Delete a webhook and what was sent to it.
func (s *WebhookEndpointsService) Delete(ctx context.Context, id string) error {
	return s.api.call(ctx, http.MethodDelete, "/webhooks/"+seg(id), request{}, nil)
}

// RenewSecret: Replace the signing secret. The old one stops signing at once.
func (s *WebhookEndpointsService) RenewSecret(ctx context.Context, id string) (*WebhookWithSecret, error) {
	var out WebhookWithSecret
	if err := s.api.call(ctx, http.MethodPost, "/webhooks/"+seg(id)+"/secret", request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Test: Send a test event.
func (s *WebhookEndpointsService) Test(ctx context.Context, id string) (*WebhookDelivery, error) {
	var out WebhookDelivery
	if err := s.api.call(ctx, http.MethodPost, "/webhooks/"+seg(id)+"/test", request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// WebhookEndpointsDeliveriesQuery has what Deliveries takes besides its first arguments. Zero values are left out.
type WebhookEndpointsDeliveriesQuery struct {
	// One of pending, delivered, failed.
	Status string `json:"status,omitempty"`
	// The last delivery_id already seen.
	Before string `json:"before,omitempty"`
	Limit  int64  `json:"limit,omitempty"`
}

// Deliveries: What was sent, the newest first. Kept for 30 days.
func (s *WebhookEndpointsService) Deliveries(ctx context.Context, id string, query WebhookEndpointsDeliveriesQuery) (map[string]any, error) {
	var out map[string]any
	if err := s.api.call(ctx, http.MethodGet, "/webhooks/"+seg(id)+"/deliveries", request{query: query}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Delivery: One delivery, with what was sent.
func (s *WebhookEndpointsService) Delivery(ctx context.Context, id string, delivery string) (*WebhookDelivery, error) {
	var out WebhookDelivery
	if err := s.api.call(ctx, http.MethodGet, "/webhooks/"+seg(id)+"/deliveries/"+seg(delivery), request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Resend: Send one again. The event keeps its id.
func (s *WebhookEndpointsService) Resend(ctx context.Context, id string, delivery string) (*WebhookDelivery, error) {
	var out WebhookDelivery
	if err := s.api.call(ctx, http.MethodPost, "/webhooks/"+seg(id)+"/deliveries/"+seg(delivery)+"/resend", request{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Groups has every group of operations.
type Groups struct {
	Ledgers          *LedgersService
	Balances         *BalancesService
	Transactions     *TransactionsService
	Identities       *IdentitiesService
	Accounts         *AccountsService
	Monitors         *MonitorsService
	Hooks            *HooksService
	Metadata         *MetadataService
	ApiKeys          *ApiKeysService
	Sources          *SourcesService
	Statements       *StatementsService
	Book             *BookService
	Runs             *RunsService
	Pairs            *PairsService
	Findings         *FindingsService
	Adjustments      *AdjustmentsService
	Closes           *ClosesService
	Payments         *PaymentsService
	Workflows        *WorkflowsService
	WorkflowRuns     *WorkflowRunsService
	Search           *SearchService
	Billing          *BillingService
	WebhookEndpoints *WebhookEndpointsService
}

func newGroups(c *Client) Groups {
	return Groups{
		Ledgers:          &LedgersService{c},
		Balances:         &BalancesService{c},
		Transactions:     &TransactionsService{c},
		Identities:       &IdentitiesService{c},
		Accounts:         &AccountsService{c},
		Monitors:         &MonitorsService{c},
		Hooks:            &HooksService{c},
		Metadata:         &MetadataService{c},
		ApiKeys:          &ApiKeysService{c},
		Sources:          &SourcesService{c},
		Statements:       &StatementsService{c},
		Book:             &BookService{c},
		Runs:             &RunsService{c},
		Pairs:            &PairsService{c},
		Findings:         &FindingsService{c},
		Adjustments:      &AdjustmentsService{c},
		Closes:           &ClosesService{c},
		Payments:         &PaymentsService{c},
		Workflows:        &WorkflowsService{c},
		WorkflowRuns:     &WorkflowRunsService{c},
		Search:           &SearchService{c},
		Billing:          &BillingService{c},
		WebhookEndpoints: &WebhookEndpointsService{c},
	}
}
