// Written by sdk/gen from openapi/tract.yaml. Do not edit: run "go run ./sdk/gen".
#nullable enable

using System.Numerics;
using System.Text.Json;
using System.Text.Json.Serialization;

namespace TractLedger;

public sealed class WebhookInput
{
    /// <summary>A public https address.</summary>
    [JsonPropertyName("url")]
    public string? Url { get; set; }

    [JsonPropertyName("description")]
    public string? Description { get; set; }

    [JsonPropertyName("events")]
    public List<string>? Events { get; set; }

    [JsonPropertyName("active")]
    public bool? Active { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class Webhook
{
    [JsonPropertyName("webhook_id")]
    public string? WebhookId { get; set; }

    /// <summary>A public https address.</summary>
    [JsonPropertyName("url")]
    public string? Url { get; set; }

    [JsonPropertyName("description")]
    public string? Description { get; set; }

    [JsonPropertyName("events")]
    public List<string>? Events { get; set; }

    [JsonPropertyName("active")]
    public bool? Active { get; set; }

    /// <summary>When it was turned off for failing for days.</summary>
    [JsonPropertyName("gave_up_at")]
    public DateTimeOffset? GaveUpAt { get; set; }

    [JsonPropertyName("failing_since")]
    public DateTimeOffset? FailingSince { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    [JsonPropertyName("updated_at")]
    public DateTimeOffset? UpdatedAt { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class WebhookWithSecret
{
    [JsonPropertyName("webhook_id")]
    public string? WebhookId { get; set; }

    /// <summary>A public https address.</summary>
    [JsonPropertyName("url")]
    public string? Url { get; set; }

    [JsonPropertyName("description")]
    public string? Description { get; set; }

    [JsonPropertyName("events")]
    public List<string>? Events { get; set; }

    [JsonPropertyName("active")]
    public bool? Active { get; set; }

    /// <summary>When it was turned off for failing for days.</summary>
    [JsonPropertyName("gave_up_at")]
    public DateTimeOffset? GaveUpAt { get; set; }

    [JsonPropertyName("failing_since")]
    public DateTimeOffset? FailingSince { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    [JsonPropertyName("updated_at")]
    public DateTimeOffset? UpdatedAt { get; set; }

    [JsonPropertyName("secret")]
    public string? Secret { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class WebhookDelivery
{
    [JsonPropertyName("delivery_id")]
    public string? DeliveryId { get; set; }

    [JsonPropertyName("webhook_id")]
    public string? WebhookId { get; set; }

    [JsonPropertyName("event_id")]
    public string? EventId { get; set; }

    [JsonPropertyName("event")]
    public string? Event { get; set; }

    /// <summary>One of pending, delivered, failed.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    [JsonPropertyName("attempts")]
    public long? Attempts { get; set; }

    /// <summary>The HTTP status of the last answer. Zero when there was none.</summary>
    [JsonPropertyName("response")]
    public long? Response { get; set; }

    /// <summary>One of , status, redirect, timeout, dns, certificate, connection, address, secret, off.</summary>
    [JsonPropertyName("problem")]
    public string? Problem { get; set; }

    [JsonPropertyName("next_at")]
    public DateTimeOffset? NextAt { get; set; }

    [JsonPropertyName("last_at")]
    public DateTimeOffset? LastAt { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    /// <summary>What was sent. Only when one delivery is asked for.</summary>
    [JsonPropertyName("payload")]
    public Dictionary<string, object?>? Payload { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class BillingProfileFields
{
    [JsonPropertyName("company")]
    public string? Company { get; set; }

    /// <summary>Two letters.</summary>
    [JsonPropertyName("country")]
    public string? Country { get; set; }

    /// <summary>CPF or CNPJ in Brazil. Punctuation is dropped.</summary>
    [JsonPropertyName("tax_id")]
    public string? TaxId { get; set; }

    /// <summary>The country code may be left out in Brazil.</summary>
    [JsonPropertyName("phone")]
    public string? Phone { get; set; }

    /// <summary>One of , shop, marketplace, payments, services, accounting, other.</summary>
    [JsonPropertyName("segment")]
    public string? Segment { get; set; }

    /// <summary>How many customers the company estimates it has. One of , 1-100, 101-1000, 1001-10000, 10001+.</summary>
    [JsonPropertyName("customers")]
    public string? Customers { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class BillingProfile
{
    [JsonPropertyName("profile")]
    public BillingProfileFields? Profile { get; set; }

    [JsonPropertyName("complete")]
    public bool? Complete { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class BookImport
{
    [JsonPropertyName("imported")]
    public long? Imported { get; set; }

    /// <summary>Already there.</summary>
    [JsonPropertyName("skipped")]
    public long? Skipped { get; set; }

    [JsonPropertyName("rejected")]
    public List<RejectedLine>? Rejected { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class Ledger
{
    [JsonPropertyName("ledger_id")]
    public string? LedgerId { get; set; }

    [JsonPropertyName("name")]
    public string? Name { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    [JsonPropertyName("meta_data")]
    public Dictionary<string, object?>? MetaData { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class CreateLedger
{
    [JsonPropertyName("name")]
    public string? Name { get; set; }

    [JsonPropertyName("meta_data")]
    public Dictionary<string, object?>? MetaData { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class UpdateLedger
{
    [JsonPropertyName("name")]
    public string? Name { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class Balance
{
    [JsonPropertyName("balance_id")]
    public string? BalanceId { get; set; }

    [JsonPropertyName("ledger_id")]
    public string? LedgerId { get; set; }

    [JsonPropertyName("identity_id")]
    public string? IdentityId { get; set; }

    [JsonPropertyName("indicator")]
    public string? Indicator { get; set; }

    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    /// <summary>Minor units; arbitrary precision.</summary>
    [JsonPropertyName("balance")]
    public BigInteger? BalanceValue { get; set; }

    [JsonPropertyName("credit_balance")]
    public BigInteger? CreditBalance { get; set; }

    [JsonPropertyName("debit_balance")]
    public BigInteger? DebitBalance { get; set; }

    [JsonPropertyName("inflight_balance")]
    public BigInteger? InflightBalance { get; set; }

    [JsonPropertyName("inflight_credit_balance")]
    public BigInteger? InflightCreditBalance { get; set; }

    [JsonPropertyName("inflight_debit_balance")]
    public BigInteger? InflightDebitBalance { get; set; }

    [JsonPropertyName("queued_debit_balance")]
    public BigInteger? QueuedDebitBalance { get; set; }

    [JsonPropertyName("queued_credit_balance")]
    public BigInteger? QueuedCreditBalance { get; set; }

    [JsonPropertyName("version")]
    public long? Version { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    [JsonPropertyName("inflight_expires_at")]
    public DateTimeOffset? InflightExpiresAt { get; set; }

    [JsonPropertyName("track_fund_lineage")]
    public bool? TrackFundLineage { get; set; }

    [JsonPropertyName("allocation_strategy")]
    public string? AllocationStrategy { get; set; }

    [JsonPropertyName("meta_data")]
    public Dictionary<string, object?>? MetaData { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class CreateBalance
{
    [JsonPropertyName("ledger_id")]
    public string? LedgerId { get; set; }

    [JsonPropertyName("identity_id")]
    public string? IdentityId { get; set; }

    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    /// <summary>Minor-unit scale, e.g. 100 for cents.</summary>
    [JsonPropertyName("precision")]
    public long? Precision { get; set; }

    /// <summary>Symbolic name resolved by the ledger; only allowed on the general ledger.</summary>
    [JsonPropertyName("indicator")]
    public string? Indicator { get; set; }

    [JsonPropertyName("track_fund_lineage")]
    public bool? TrackFundLineage { get; set; }

    [JsonPropertyName("allocation_strategy")]
    public string? AllocationStrategy { get; set; }

    [JsonPropertyName("meta_data")]
    public Dictionary<string, object?>? MetaData { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class UpdateBalanceIdentity
{
    [JsonPropertyName("identity_id")]
    public string? IdentityId { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class Distribution
{
    /// <summary>Balance id or @indicator.</summary>
    [JsonPropertyName("identifier")]
    public string? Identifier { get; set; }

    /// <summary>Percentage, fixed amount, or "left".</summary>
    [JsonPropertyName("distribution")]
    public string? DistributionValue { get; set; }

    /// <summary>Fixed amount in minor units.</summary>
    [JsonPropertyName("precise_distribution")]
    public string? PreciseDistribution { get; set; }

    [JsonPropertyName("transaction_id")]
    public string? TransactionId { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class Transaction
{
    [JsonPropertyName("transaction_id")]
    public string? TransactionId { get; set; }

    [JsonPropertyName("parent_transaction")]
    public string? ParentTransaction { get; set; }

    /// <summary>Major units. Prefer precise_amount.</summary>
    [JsonPropertyName("amount")]
    public decimal? Amount { get; set; }

    /// <summary>Exact decimal string.</summary>
    [JsonPropertyName("amount_string")]
    public string? AmountString { get; set; }

    /// <summary>Minor units; arbitrary precision.</summary>
    [JsonPropertyName("precise_amount")]
    public BigInteger? PreciseAmount { get; set; }

    [JsonPropertyName("precision")]
    public long? Precision { get; set; }

    /// <summary>One of QUEUED, APPLIED, VOID, REJECTED, INFLIGHT, COMMIT, SCHEDULED.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    [JsonPropertyName("source")]
    public string? Source { get; set; }

    [JsonPropertyName("destination")]
    public string? Destination { get; set; }

    [JsonPropertyName("sources")]
    public List<Distribution>? Sources { get; set; }

    [JsonPropertyName("destinations")]
    public List<Distribution>? Destinations { get; set; }

    /// <summary>Unique; a replay returns 409 TXN_DUPLICATE_REFERENCE.</summary>
    [JsonPropertyName("reference")]
    public string? Reference { get; set; }

    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    [JsonPropertyName("description")]
    public string? Description { get; set; }

    [JsonPropertyName("hash")]
    public string? Hash { get; set; }

    [JsonPropertyName("allow_overdraft")]
    public bool? AllowOverdraft { get; set; }

    [JsonPropertyName("inflight")]
    public bool? Inflight { get; set; }

    [JsonPropertyName("skip_queue")]
    public bool? SkipQueue { get; set; }

    [JsonPropertyName("atomic")]
    public bool? Atomic { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    [JsonPropertyName("effective_date")]
    public DateTimeOffset? EffectiveDate { get; set; }

    [JsonPropertyName("scheduled_for")]
    public DateTimeOffset? ScheduledFor { get; set; }

    [JsonPropertyName("inflight_expiry_date")]
    public DateTimeOffset? InflightExpiryDate { get; set; }

    [JsonPropertyName("inflight_commit_date")]
    public DateTimeOffset? InflightCommitDate { get; set; }

    [JsonPropertyName("meta_data")]
    public Dictionary<string, object?>? MetaData { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class RecordTransaction
{
    /// <summary>Major units. Send this or precise_amount, not both.</summary>
    [JsonPropertyName("amount")]
    public decimal? Amount { get; set; }

    /// <summary>Minor units, as cents are. The one to use for money.</summary>
    [JsonPropertyName("precise_amount")]
    public BigInteger? PreciseAmount { get; set; }

    [JsonPropertyName("precision")]
    public long? Precision { get; set; }

    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    /// <summary>Must be unique across the deployment.</summary>
    [JsonPropertyName("reference")]
    public string? Reference { get; set; }

    /// <summary>Balance id or @indicator.</summary>
    [JsonPropertyName("source")]
    public string? Source { get; set; }

    /// <summary>Balance id or @indicator.</summary>
    [JsonPropertyName("destination")]
    public string? Destination { get; set; }

    [JsonPropertyName("sources")]
    public List<Distribution>? Sources { get; set; }

    [JsonPropertyName("destinations")]
    public List<Distribution>? Destinations { get; set; }

    [JsonPropertyName("allow_overdraft")]
    public bool? AllowOverdraft { get; set; }

    [JsonPropertyName("overdraft_limit")]
    public decimal? OverdraftLimit { get; set; }

    [JsonPropertyName("inflight")]
    public bool? Inflight { get; set; }

    /// <summary>Apply synchronously instead of returning QUEUED.</summary>
    [JsonPropertyName("skip_queue")]
    public bool? SkipQueue { get; set; }

    [JsonPropertyName("atomic")]
    public bool? Atomic { get; set; }

    [JsonPropertyName("dry_run")]
    public bool? DryRun { get; set; }

    [JsonPropertyName("description")]
    public string? Description { get; set; }

    [JsonPropertyName("scheduled_for")]
    public DateTimeOffset? ScheduledFor { get; set; }

    [JsonPropertyName("inflight_expiry_date")]
    public DateTimeOffset? InflightExpiryDate { get; set; }

    [JsonPropertyName("inflight_commit_date")]
    public DateTimeOffset? InflightCommitDate { get; set; }

    [JsonPropertyName("effective_date")]
    public DateTimeOffset? EffectiveDate { get; set; }

    [JsonPropertyName("meta_data")]
    public Dictionary<string, object?>? MetaData { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class BulkTransactionRequest
{
    [JsonPropertyName("transactions")]
    public List<RecordTransaction>? Transactions { get; set; }

    [JsonPropertyName("inflight")]
    public bool? Inflight { get; set; }

    [JsonPropertyName("atomic")]
    public bool? Atomic { get; set; }

    [JsonPropertyName("run_async")]
    public bool? RunAsync { get; set; }

    [JsonPropertyName("skip_queue")]
    public bool? SkipQueue { get; set; }

    [JsonPropertyName("dry_run")]
    public bool? DryRun { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class BulkTransactionResult
{
    [JsonPropertyName("batch_id")]
    public string? BatchId { get; set; }

    [JsonPropertyName("status")]
    public string? Status { get; set; }

    [JsonPropertyName("transaction_count")]
    public long? TransactionCount { get; set; }

    [JsonPropertyName("error")]
    public string? Error { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class InflightUpdate
{
    /// <summary>One of commit, void.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    [JsonPropertyName("amount")]
    public decimal? Amount { get; set; }

    [JsonPropertyName("precise_amount")]
    public long? PreciseAmount { get; set; }

    [JsonPropertyName("skip_queue")]
    public bool? SkipQueue { get; set; }

    [JsonPropertyName("reference")]
    public string? Reference { get; set; }

    [JsonPropertyName("dry_run")]
    public bool? DryRun { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class BulkInflightCommitItem
{
    [JsonPropertyName("transaction_id")]
    public string? TransactionId { get; set; }

    [JsonPropertyName("amount")]
    public decimal? Amount { get; set; }

    [JsonPropertyName("precise_amount")]
    public long? PreciseAmount { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class BulkInflightCommitRequest
{
    [JsonPropertyName("transactions")]
    public List<BulkInflightCommitItem>? Transactions { get; set; }

    [JsonPropertyName("skip_queue")]
    public bool? SkipQueue { get; set; }

    [JsonPropertyName("dry_run")]
    public bool? DryRun { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class BulkInflightVoidRequest
{
    [JsonPropertyName("transaction_ids")]
    public List<string>? TransactionIds { get; set; }

    [JsonPropertyName("skip_queue")]
    public bool? SkipQueue { get; set; }

    [JsonPropertyName("dry_run")]
    public bool? DryRun { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class WorkflowNode
{
    [JsonPropertyName("id")]
    public string? Id { get; set; }

    /// <summary>One of trigger, action, condition, parallel, delay.</summary>
    [JsonPropertyName("type")]
    public string? Type { get; set; }

    [JsonPropertyName("name")]
    public string? Name { get; set; }

    /// <summary>Registered activity name for action nodes.</summary>
    [JsonPropertyName("activity")]
    public string? Activity { get; set; }

    /// <summary>Activity that undoes this node; absent means irreversible.</summary>
    [JsonPropertyName("compensate")]
    public string? Compensate { get; set; }

    /// <summary>Comparison such as key == value.</summary>
    [JsonPropertyName("condition")]
    public string? Condition { get; set; }

    /// <summary>Nanoseconds, for delay nodes.</summary>
    [JsonPropertyName("duration")]
    public long? Duration { get; set; }

    [JsonPropertyName("retry")]
    public Dictionary<string, object?>? Retry { get; set; }

    [JsonPropertyName("config")]
    public Dictionary<string, object?>? Config { get; set; }

    [JsonPropertyName("position")]
    public Dictionary<string, object?>? Position { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class WorkflowEdge
{
    [JsonPropertyName("from")]
    public string? From { get; set; }

    [JsonPropertyName("to")]
    public string? To { get; set; }

    [JsonPropertyName("condition")]
    public string? Condition { get; set; }

    [JsonPropertyName("label")]
    public string? Label { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class WorkflowDefinition
{
    [JsonPropertyName("workflow_id")]
    public string? WorkflowId { get; set; }

    [JsonPropertyName("name")]
    public string? Name { get; set; }

    [JsonPropertyName("version")]
    public long? Version { get; set; }

    /// <summary>One of draft, active, archived.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    [JsonPropertyName("nodes")]
    public List<WorkflowNode>? Nodes { get; set; }

    [JsonPropertyName("edges")]
    public List<WorkflowEdge>? Edges { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class CreateWorkflow
{
    [JsonPropertyName("name")]
    public string? Name { get; set; }

    [JsonPropertyName("nodes")]
    public List<WorkflowNode>? Nodes { get; set; }

    [JsonPropertyName("edges")]
    public List<WorkflowEdge>? Edges { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class UpdateWorkflow
{
    [JsonPropertyName("name")]
    public string? Name { get; set; }

    [JsonPropertyName("nodes")]
    public List<WorkflowNode>? Nodes { get; set; }

    [JsonPropertyName("edges")]
    public List<WorkflowEdge>? Edges { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class StartWorkflowRun
{
    [JsonPropertyName("input")]
    public Dictionary<string, object?>? Input { get; set; }

    /// <summary>async is the default. One of inline, async.</summary>
    [JsonPropertyName("execute")]
    public string? Execute { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class WorkflowRun
{
    [JsonPropertyName("run_id")]
    public string? RunId { get; set; }

    [JsonPropertyName("workflow_id")]
    public string? WorkflowId { get; set; }

    [JsonPropertyName("version")]
    public long? Version { get; set; }

    /// <summary>One of pending, running, completed, failed, compensating, compensated, cancelled.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    [JsonPropertyName("current_node")]
    public string? CurrentNode { get; set; }

    [JsonPropertyName("error")]
    public string? Error { get; set; }

    [JsonPropertyName("input")]
    public Dictionary<string, object?>? Input { get; set; }

    [JsonPropertyName("context")]
    public Dictionary<string, object?>? Context { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    [JsonPropertyName("finished_at")]
    public DateTimeOffset? FinishedAt { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class WorkflowStep
{
    [JsonPropertyName("node_id")]
    public string? NodeId { get; set; }

    [JsonPropertyName("attempt")]
    public long? Attempt { get; set; }

    /// <summary>One of running, succeeded, failed, compensated.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    [JsonPropertyName("output")]
    public Dictionary<string, object?>? Output { get; set; }

    [JsonPropertyName("error")]
    public string? Error { get; set; }

    [JsonPropertyName("idempotency_key")]
    public string? IdempotencyKey { get; set; }

    [JsonPropertyName("started_at")]
    public DateTimeOffset? StartedAt { get; set; }

    [JsonPropertyName("finished_at")]
    public DateTimeOffset? FinishedAt { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class Identity
{
    [JsonPropertyName("identity_id")]
    public string? IdentityId { get; set; }

    [JsonPropertyName("identity_type")]
    public string? IdentityType { get; set; }

    [JsonPropertyName("first_name")]
    public string? FirstName { get; set; }

    [JsonPropertyName("last_name")]
    public string? LastName { get; set; }

    [JsonPropertyName("other_names")]
    public string? OtherNames { get; set; }

    [JsonPropertyName("gender")]
    public string? Gender { get; set; }

    [JsonPropertyName("dob")]
    public DateTimeOffset? Dob { get; set; }

    [JsonPropertyName("email_address")]
    public string? EmailAddress { get; set; }

    [JsonPropertyName("phone_number")]
    public string? PhoneNumber { get; set; }

    [JsonPropertyName("nationality")]
    public string? Nationality { get; set; }

    [JsonPropertyName("organization_name")]
    public string? OrganizationName { get; set; }

    [JsonPropertyName("category")]
    public string? Category { get; set; }

    [JsonPropertyName("street")]
    public string? Street { get; set; }

    [JsonPropertyName("country")]
    public string? Country { get; set; }

    [JsonPropertyName("state")]
    public string? State { get; set; }

    [JsonPropertyName("post_code")]
    public string? PostCode { get; set; }

    [JsonPropertyName("city")]
    public string? City { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    [JsonPropertyName("meta_data")]
    public Dictionary<string, object?>? MetaData { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class CreateIdentity
{
    [JsonPropertyName("identity_type")]
    public string? IdentityType { get; set; }

    [JsonPropertyName("first_name")]
    public string? FirstName { get; set; }

    [JsonPropertyName("last_name")]
    public string? LastName { get; set; }

    [JsonPropertyName("other_names")]
    public string? OtherNames { get; set; }

    [JsonPropertyName("gender")]
    public string? Gender { get; set; }

    [JsonPropertyName("dob")]
    public DateTimeOffset? Dob { get; set; }

    [JsonPropertyName("email_address")]
    public string? EmailAddress { get; set; }

    [JsonPropertyName("phone_number")]
    public string? PhoneNumber { get; set; }

    [JsonPropertyName("nationality")]
    public string? Nationality { get; set; }

    [JsonPropertyName("organization_name")]
    public string? OrganizationName { get; set; }

    [JsonPropertyName("category")]
    public string? Category { get; set; }

    [JsonPropertyName("street")]
    public string? Street { get; set; }

    [JsonPropertyName("country")]
    public string? Country { get; set; }

    [JsonPropertyName("state")]
    public string? State { get; set; }

    [JsonPropertyName("post_code")]
    public string? PostCode { get; set; }

    [JsonPropertyName("city")]
    public string? City { get; set; }

    [JsonPropertyName("meta_data")]
    public Dictionary<string, object?>? MetaData { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class TokenizeRequest
{
    [JsonPropertyName("fields")]
    public List<string>? Fields { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class DetokenizeRequest
{
    [JsonPropertyName("fields")]
    public List<string>? Fields { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class Account
{
    [JsonPropertyName("account_id")]
    public string? AccountId { get; set; }

    [JsonPropertyName("bank_name")]
    public string? BankName { get; set; }

    [JsonPropertyName("number")]
    public string? Number { get; set; }

    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    [JsonPropertyName("identity_id")]
    public string? IdentityId { get; set; }

    [JsonPropertyName("ledger_id")]
    public string? LedgerId { get; set; }

    [JsonPropertyName("balance_id")]
    public string? BalanceId { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    [JsonPropertyName("meta_data")]
    public Dictionary<string, object?>? MetaData { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class CreateAccount
{
    [JsonPropertyName("bank_name")]
    public string? BankName { get; set; }

    [JsonPropertyName("number")]
    public string? Number { get; set; }

    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    [JsonPropertyName("identity_id")]
    public string? IdentityId { get; set; }

    [JsonPropertyName("ledger_id")]
    public string? LedgerId { get; set; }

    [JsonPropertyName("balance_id")]
    public string? BalanceId { get; set; }

    [JsonPropertyName("meta_data")]
    public Dictionary<string, object?>? MetaData { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class BalanceMonitor
{
    [JsonPropertyName("monitor_id")]
    public string? MonitorId { get; set; }

    [JsonPropertyName("balance_id")]
    public string? BalanceId { get; set; }

    [JsonPropertyName("description")]
    public string? Description { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    [JsonPropertyName("condition")]
    public MonitorCondition? Condition { get; set; }

    [JsonPropertyName("trigger")]
    public string? Trigger { get; set; }

    [JsonPropertyName("condition_state")]
    public bool? ConditionState { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class MonitorCondition
{
    [JsonPropertyName("precision")]
    public long? Precision { get; set; }

    [JsonPropertyName("field")]
    public string? Field { get; set; }

    /// <summary>One of &gt;, &lt;, &gt;=, &lt;=, =, !=, ==.</summary>
    [JsonPropertyName("operator")]
    public string? Operator { get; set; }

    [JsonPropertyName("value")]
    public decimal? Value { get; set; }

    [JsonPropertyName("precise_value")]
    public long? PreciseValue { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class CreateBalanceMonitor
{
    [JsonPropertyName("balance_id")]
    public string? BalanceId { get; set; }

    [JsonPropertyName("condition")]
    public MonitorCondition? Condition { get; set; }

    [JsonPropertyName("call_back_url")]
    public string? CallBackUrl { get; set; }

    [JsonPropertyName("description")]
    public string? Description { get; set; }

    [JsonPropertyName("trigger")]
    public string? Trigger { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class APIKey
{
    [JsonPropertyName("api_key_id")]
    public string? ApiKeyId { get; set; }

    [JsonPropertyName("name")]
    public string? Name { get; set; }

    [JsonPropertyName("owner")]
    public string? Owner { get; set; }

    [JsonPropertyName("scopes")]
    public List<string>? Scopes { get; set; }

    [JsonPropertyName("expires_at")]
    public DateTimeOffset? ExpiresAt { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    [JsonPropertyName("last_used_at")]
    public DateTimeOffset? LastUsedAt { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class CreateAPIKeyRequest
{
    /// <summary>Cannot start with `console:`, which marks people signed in to the console.</summary>
    [JsonPropertyName("name")]
    public string? Name { get; set; }

    [JsonPropertyName("scopes")]
    public List<string>? Scopes { get; set; }

    [JsonPropertyName("owner")]
    public string? Owner { get; set; }

    [JsonPropertyName("expires_at")]
    public DateTimeOffset? ExpiresAt { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class Hook
{
    [JsonPropertyName("id")]
    public string? Id { get; set; }

    [JsonPropertyName("name")]
    public string? Name { get; set; }

    /// <summary>Must be a public http(s) host; private addresses are refused.</summary>
    [JsonPropertyName("url")]
    public string? Url { get; set; }

    /// <summary>One of PRE_TRANSACTION, POST_TRANSACTION.</summary>
    [JsonPropertyName("type")]
    public string? Type { get; set; }

    [JsonPropertyName("active")]
    public bool? Active { get; set; }

    /// <summary>Seconds.</summary>
    [JsonPropertyName("timeout")]
    public long? Timeout { get; set; }

    [JsonPropertyName("retry_count")]
    public long? RetryCount { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    [JsonPropertyName("last_run")]
    public DateTimeOffset? LastRun { get; set; }

    [JsonPropertyName("last_success")]
    public bool? LastSuccess { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class SourceConfig
{
    [JsonPropertyName("url")]
    public string? Url { get; set; }

    [JsonPropertyName("method")]
    public string? Method { get; set; }

    /// <summary>Secret values are redacted on read.</summary>
    [JsonPropertyName("headers")]
    public Dictionary<string, object?>? Headers { get; set; }

    [JsonPropertyName("records_path")]
    public string? RecordsPath { get; set; }

    [JsonPropertyName("field_map")]
    public Dictionary<string, object?>? FieldMap { get; set; }

    /// <summary>How amounts are written. Use minor for an integer in cents, where 1050 is 10.50. One of plain, br, us, minor.</summary>
    [JsonPropertyName("amount_format")]
    public string? AmountFormat { get; set; }

    /// <summary>Values of the direction field that mean money out, for an API that sends every amount positive.</summary>
    [JsonPropertyName("outgoing")]
    public List<string>? Outgoing { get; set; }

    [JsonPropertyName("pages")]
    public SourcePages? Pages { get; set; }

    [JsonPropertyName("period")]
    public SourcePeriod? Period { get; set; }

    [JsonPropertyName("timeout_sec")]
    public long? TimeoutSec { get; set; }

    /// <summary>How many days back each pull asks for.</summary>
    [JsonPropertyName("window_days")]
    public long? WindowDays { get; set; }

    /// <summary>Required for kind http; every hop is checked.</summary>
    [JsonPropertyName("allowed_hosts")]
    public List<string>? AllowedHosts { get; set; }

    /// <summary>The balance of your ledger that is this account at the bank, by its id or a name like @banco. The statement is then compared with what entered and left it, and no sales need to be imported.</summary>
    [JsonPropertyName("balance_id")]
    public string? BalanceId { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class SourcePages
{
    /// <summary>One of page, offset, cursor, last_id, link.</summary>
    [JsonPropertyName("by")]
    public string? By { get; set; }

    /// <summary>The query parameter that changes. Not used by link.</summary>
    [JsonPropertyName("param")]
    public string? Param { get; set; }

    /// <summary>The number of the first page. 1 when it is not said.</summary>
    [JsonPropertyName("start")]
    public long? Start { get; set; }

    [JsonPropertyName("size_param")]
    public string? SizeParam { get; set; }

    [JsonPropertyName("size")]
    public long? Size { get; set; }

    /// <summary>Path of the next cursor or link in the answer, or of the identifier in the last record. A link without it is read from the Link header.</summary>
    [JsonPropertyName("next")]
    public string? Next { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class SourcePeriod
{
    [JsonPropertyName("from")]
    public string? From { get; set; }

    [JsonPropertyName("to")]
    public string? To { get; set; }

    /// <summary>One of date, br, datetime, unix, unix_ms.</summary>
    [JsonPropertyName("format")]
    public string? Format { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class SourcePreviewRequest
{
    /// <summary>Uses the credential already stored for the headers sent masked.</summary>
    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    [JsonPropertyName("config")]
    public SourceConfig? Config { get; set; }

    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    [JsonPropertyName("precision")]
    public long? Precision { get; set; }

    /// <summary>Suggest what the configuration does not say.</summary>
    [JsonPropertyName("detect")]
    public bool? Detect { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class SourcePreview
{
    [JsonPropertyName("config")]
    public SourceConfig? Config { get; set; }

    [JsonPropertyName("lists")]
    public List<PreviewList>? Lists { get; set; }

    [JsonPropertyName("fields")]
    public List<PreviewField>? Fields { get; set; }

    /// <summary>Records in the first page.</summary>
    [JsonPropertyName("count")]
    public long? Count { get; set; }

    [JsonPropertyName("records")]
    public List<StatementLine>? Records { get; set; }

    [JsonPropertyName("rejected_count")]
    public long? RejectedCount { get; set; }

    [JsonPropertyName("rejected")]
    public List<RejectedLine>? Rejected { get; set; }

    /// <summary>No amount has a decimal. Only a person can say whether they are cents.</summary>
    [JsonPropertyName("ask_cents")]
    public bool? AskCents { get; set; }

    /// <summary>Records nothing tells apart. Only one of each would be stored.</summary>
    [JsonPropertyName("repeated_ids")]
    public long? RepeatedIds { get; set; }

    /// <summary>Records in the second page.</summary>
    [JsonPropertyName("second_page")]
    public long? SecondPage { get; set; }

    /// <summary>One of same, missing, refused.</summary>
    [JsonPropertyName("second_page_problem")]
    public string? SecondPageProblem { get; set; }

    [JsonPropertyName("may_have_more")]
    public bool? MayHaveMore { get; set; }

    /// <summary>How many records the API says it has, when there are more than came.</summary>
    [JsonPropertyName("total")]
    public long? Total { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class PreviewList
{
    [JsonPropertyName("path")]
    public string? Path { get; set; }

    [JsonPropertyName("count")]
    public long? Count { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class PreviewField
{
    [JsonPropertyName("path")]
    public string? Path { get; set; }

    [JsonPropertyName("sample")]
    public string? Sample { get; set; }

    [JsonPropertyName("values")]
    public List<string>? Values { get; set; }

    [JsonPropertyName("repeats")]
    public bool? Repeats { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class Source
{
    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    [JsonPropertyName("name")]
    public string? Name { get; set; }

    /// <summary>One of file, http, push, abacatepay, stripe, mercadopago, pagarme, asaas.</summary>
    [JsonPropertyName("kind")]
    public string? Kind { get; set; }

    [JsonPropertyName("config")]
    public SourceConfig? Config { get; set; }

    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    [JsonPropertyName("precision")]
    public long? Precision { get; set; }

    [JsonPropertyName("active")]
    public bool? Active { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    [JsonPropertyName("updated_at")]
    public DateTimeOffset? UpdatedAt { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class SourceRequest
{
    [JsonPropertyName("name")]
    public string? Name { get; set; }

    /// <summary>One of file, http, push, abacatepay, stripe, mercadopago, pagarme, asaas.</summary>
    [JsonPropertyName("kind")]
    public string? Kind { get; set; }

    [JsonPropertyName("config")]
    public SourceConfig? Config { get; set; }

    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    [JsonPropertyName("precision")]
    public long? Precision { get; set; }

    [JsonPropertyName("active")]
    public bool? Active { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class ConnectProviderRequest
{
    /// <summary>Provider credential (API key, secret key or access token). It is probed before anything is stored.</summary>
    [JsonPropertyName("token")]
    public string? Token { get; set; }

    [JsonPropertyName("name")]
    public string? Name { get; set; }

    /// <summary>Used by multi-currency connectors (Stripe, Mercado Pago); defaults to the provider's own currency.</summary>
    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    /// <summary>The balance of your ledger to compare with, by its id or a name like @banco.</summary>
    [JsonPropertyName("balance_id")]
    public string? BalanceId { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class ConnectProviderResponse
{
    [JsonPropertyName("source")]
    public Source? Source { get; set; }

    /// <summary>Summary of the first pull and match run; null when no ingest was started.</summary>
    [JsonPropertyName("first_pull")]
    public Dictionary<string, object?>? FirstPull { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class Ingest
{
    [JsonPropertyName("ingest_id")]
    public string? IngestId { get; set; }

    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    /// <summary>One of pending, running, completed, failed.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    [JsonPropertyName("window_start")]
    public DateTimeOffset? WindowStart { get; set; }

    [JsonPropertyName("window_end")]
    public DateTimeOffset? WindowEnd { get; set; }

    [JsonPropertyName("record_count")]
    public long? RecordCount { get; set; }

    [JsonPropertyName("skipped_count")]
    public long? SkippedCount { get; set; }

    [JsonPropertyName("error")]
    public string? Error { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    [JsonPropertyName("finished_at")]
    public DateTimeOffset? FinishedAt { get; set; }

    /// <summary>How many rows could not be read.</summary>
    [JsonPropertyName("rejected_count")]
    public long? RejectedCount { get; set; }

    /// <summary>The first rows that could not be read.</summary>
    [JsonPropertyName("rejected")]
    public List<RejectedLine>? Rejected { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class RejectedLine
{
    /// <summary>Row of the file, counted from 1. Absent when what arrived has no rows; the reason then names the movement.</summary>
    [JsonPropertyName("row")]
    public long? Row { get; set; }

    [JsonPropertyName("reason")]
    public string? Reason { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class StatementLine
{
    [JsonPropertyName("record_id")]
    public string? RecordId { get; set; }

    [JsonPropertyName("ingest_id")]
    public string? IngestId { get; set; }

    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    [JsonPropertyName("external_id")]
    public string? ExternalId { get; set; }

    [JsonPropertyName("reference")]
    public string? Reference { get; set; }

    /// <summary>Decimal string at the source's precision.</summary>
    [JsonPropertyName("amount")]
    public string? Amount { get; set; }

    /// <summary>Signed minor units as a string.</summary>
    [JsonPropertyName("amount_minor")]
    public string? AmountMinor { get; set; }

    [JsonPropertyName("precision")]
    public long? Precision { get; set; }

    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    [JsonPropertyName("description")]
    public string? Description { get; set; }

    [JsonPropertyName("occurred_at")]
    public DateTimeOffset? OccurredAt { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class Run
{
    [JsonPropertyName("run_id")]
    public string? RunId { get; set; }

    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    [JsonPropertyName("ingest_id")]
    public string? IngestId { get; set; }

    [JsonPropertyName("status")]
    public string? Status { get; set; }

    [JsonPropertyName("config")]
    public Dictionary<string, object?>? Config { get; set; }

    [JsonPropertyName("matched")]
    public long? Matched { get; set; }

    [JsonPropertyName("review")]
    public long? Review { get; set; }

    [JsonPropertyName("ambiguous")]
    public long? Ambiguous { get; set; }

    [JsonPropertyName("unmatched")]
    public long? Unmatched { get; set; }

    [JsonPropertyName("record_count")]
    public long? RecordCount { get; set; }

    [JsonPropertyName("candidate_count")]
    public long? CandidateCount { get; set; }

    [JsonPropertyName("error")]
    public string? Error { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    [JsonPropertyName("finished_at")]
    public DateTimeOffset? FinishedAt { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class RunRequest
{
    [JsonPropertyName("ingest_id")]
    public string? IngestId { get; set; }

    /// <summary>Decimal string, in major units.</summary>
    [JsonPropertyName("tolerance")]
    public string? Tolerance { get; set; }

    [JsonPropertyName("window_sec")]
    public long? WindowSec { get; set; }

    [JsonPropertyName("min_score")]
    public long? MinScore { get; set; }

    [JsonPropertyName("auto_score")]
    public long? AutoScore { get; set; }

    [JsonPropertyName("allow_groups")]
    public bool? AllowGroups { get; set; }

    [JsonPropertyName("max_group_size")]
    public long? MaxGroupSize { get; set; }

    /// <summary>Keep for review what only the amount and the day tie together. Without it, a line and an entry with the same amount match on their own when both sides have the same number of them in those days.</summary>
    [JsonPropertyName("require_reference")]
    public bool? RequireReference { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class Signal
{
    /// <summary>One of reference, amount, date, description, group, only, ambiguity.</summary>
    [JsonPropertyName("name")]
    public string? Name { get; set; }

    [JsonPropertyName("points")]
    public long? Points { get; set; }

    [JsonPropertyName("detail")]
    public string? Detail { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class Pair
{
    [JsonPropertyName("pair_id")]
    public string? PairId { get; set; }

    [JsonPropertyName("run_id")]
    public string? RunId { get; set; }

    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    [JsonPropertyName("record_id")]
    public string? RecordId { get; set; }

    [JsonPropertyName("external_id")]
    public string? ExternalId { get; set; }

    [JsonPropertyName("internal_ids")]
    public List<string>? InternalIds { get; set; }

    [JsonPropertyName("ledger_entries")]
    public List<LedgerEntry>? LedgerEntries { get; set; }

    [JsonPropertyName("score")]
    public long? Score { get; set; }

    /// <summary>One of matched, review, ambiguous, confirmed, rejected.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    [JsonPropertyName("signals")]
    public List<Signal>? Signals { get; set; }

    [JsonPropertyName("amount_diff")]
    public string? AmountDiff { get; set; }

    [JsonPropertyName("time_diff_sec")]
    public long? TimeDiffSec { get; set; }

    [JsonPropertyName("grouped")]
    public bool? Grouped { get; set; }

    [JsonPropertyName("reviewed_by")]
    public string? ReviewedBy { get; set; }

    /// <summary>API key that authenticated the decision; empty for the master key.</summary>
    [JsonPropertyName("reviewed_by_key")]
    public string? ReviewedByKey { get; set; }

    [JsonPropertyName("reviewed_at")]
    public DateTimeOffset? ReviewedAt { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class Payment
{
    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    /// <summary>What the customer paid.</summary>
    [JsonPropertyName("gross")]
    public string? Gross { get; set; }

    /// <summary>What the provider kept.</summary>
    [JsonPropertyName("fee")]
    public string? Fee { get; set; }

    [JsonPropertyName("refunded")]
    public string? Refunded { get; set; }

    /// <summary>Taken back by a chargeback and not returned.</summary>
    [JsonPropertyName("disputed")]
    public string? Disputed { get; set; }

    /// <summary>Lines of another kind, like an anticipation.</summary>
    [JsonPropertyName("other")]
    public string? Other { get; set; }

    [JsonPropertyName("net")]
    public string? Net { get; set; }

    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    [JsonPropertyName("provider")]
    public string? Provider { get; set; }

    /// <summary>The provider's identifier.</summary>
    [JsonPropertyName("payment_id")]
    public string? PaymentId { get; set; }

    [JsonPropertyName("reference")]
    public string? Reference { get; set; }

    [JsonPropertyName("description")]
    public string? Description { get; set; }

    [JsonPropertyName("method")]
    public string? Method { get; set; }

    /// <summary>One of paid, partially_refunded, refunded, disputed, charges_only, pending, overdue, receivable, failed.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    /// <summary>What did not arrive yet, like instalments to come. Not in net.</summary>
    [JsonPropertyName("open")]
    public string? Open { get; set; }

    [JsonPropertyName("due_at")]
    public DateTimeOffset? DueAt { get; set; }

    /// <summary>When the provider said what is open.</summary>
    [JsonPropertyName("as_of")]
    public DateTimeOffset? AsOf { get; set; }

    [JsonPropertyName("occurred_at")]
    public DateTimeOffset? OccurredAt { get; set; }

    [JsonPropertyName("updated_at")]
    public DateTimeOffset? UpdatedAt { get; set; }

    /// <summary>What the latest run says, fees aside. One of recorded, review, missing, unchecked.</summary>
    [JsonPropertyName("book")]
    public string? Book { get; set; }

    [JsonPropertyName("movements")]
    public List<PaymentMovement>? Movements { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class PaymentMovement
{
    [JsonPropertyName("record_id")]
    public string? RecordId { get; set; }

    /// <summary>One of payment, fee, refund, dispute, payout, other.</summary>
    [JsonPropertyName("movement")]
    public string? Movement { get; set; }

    [JsonPropertyName("description")]
    public string? Description { get; set; }

    /// <summary>Signed.</summary>
    [JsonPropertyName("amount")]
    public string? Amount { get; set; }

    [JsonPropertyName("occurred_at")]
    public DateTimeOffset? OccurredAt { get; set; }

    /// <summary>One of recorded, review, missing, unchecked.</summary>
    [JsonPropertyName("book")]
    public string? Book { get; set; }

    [JsonPropertyName("internal_ids")]
    public List<string>? InternalIds { get; set; }

    [JsonPropertyName("ledger_entries")]
    public List<LedgerEntry>? LedgerEntries { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class PaymentTotal
{
    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    /// <summary>What the customer paid.</summary>
    [JsonPropertyName("gross")]
    public string? Gross { get; set; }

    /// <summary>What the provider kept.</summary>
    [JsonPropertyName("fee")]
    public string? Fee { get; set; }

    [JsonPropertyName("refunded")]
    public string? Refunded { get; set; }

    /// <summary>Taken back by a chargeback and not returned.</summary>
    [JsonPropertyName("disputed")]
    public string? Disputed { get; set; }

    /// <summary>Lines of another kind, like an anticipation.</summary>
    [JsonPropertyName("other")]
    public string? Other { get; set; }

    [JsonPropertyName("net")]
    public string? Net { get; set; }

    /// <summary>How many moved money.</summary>
    [JsonPropertyName("count")]
    public long? Count { get; set; }

    /// <summary>Waiting for the customer. Not in net, like the two below.</summary>
    [JsonPropertyName("pending")]
    public string? Pending { get; set; }

    [JsonPropertyName("overdue")]
    public string? Overdue { get; set; }

    /// <summary>Paid by the customer, and still with the provider.</summary>
    [JsonPropertyName("receivable")]
    public string? Receivable { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class OpenPayment
{
    [JsonPropertyName("payment_id")]
    public string? PaymentId { get; set; }

    /// <summary>One of pending, overdue, receivable, failed.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    [JsonPropertyName("amount")]
    public string? Amount { get; set; }

    [JsonPropertyName("reference")]
    public string? Reference { get; set; }

    [JsonPropertyName("description")]
    public string? Description { get; set; }

    [JsonPropertyName("method")]
    public string? Method { get; set; }

    [JsonPropertyName("created_at")]
    public string? CreatedAt { get; set; }

    [JsonPropertyName("due_at")]
    public string? DueAt { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class LedgerEntry
{
    [JsonPropertyName("internal_id")]
    public string? InternalId { get; set; }

    /// <summary>The client's own identifier, or one derived from the row when the file had none.</summary>
    [JsonPropertyName("external_id")]
    public string? ExternalId { get; set; }

    [JsonPropertyName("reference")]
    public string? Reference { get; set; }

    [JsonPropertyName("description")]
    public string? Description { get; set; }

    [JsonPropertyName("occurred_at")]
    public DateTimeOffset? OccurredAt { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class ReviewRequest
{
    /// <summary>One of confirmed, rejected.</summary>
    [JsonPropertyName("decision")]
    public string? Decision { get; set; }

    /// <summary>The declaration; a named key stands in when empty.</summary>
    [JsonPropertyName("reviewer")]
    public string? Reviewer { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class Finding
{
    [JsonPropertyName("exception_id")]
    public string? ExceptionId { get; set; }

    [JsonPropertyName("run_id")]
    public string? RunId { get; set; }

    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    /// <summary>One of missing_in_ledger, orphan_in_ledger, ambiguous_match, amount_mismatch, date_mismatch.</summary>
    [JsonPropertyName("kind")]
    public string? Kind { get; set; }

    /// <summary>One of high, medium, low.</summary>
    [JsonPropertyName("severity")]
    public string? Severity { get; set; }

    [JsonPropertyName("record_id")]
    public string? RecordId { get; set; }

    [JsonPropertyName("external_id")]
    public string? ExternalId { get; set; }

    [JsonPropertyName("internal_ids")]
    public List<string>? InternalIds { get; set; }

    [JsonPropertyName("ledger_entries")]
    public List<LedgerEntry>? LedgerEntries { get; set; }

    [JsonPropertyName("amount")]
    public string? Amount { get; set; }

    [JsonPropertyName("amount_minor")]
    public string? AmountMinor { get; set; }

    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    [JsonPropertyName("precision")]
    public long? Precision { get; set; }

    [JsonPropertyName("occurred_at")]
    public DateTimeOffset? OccurredAt { get; set; }

    [JsonPropertyName("explanation")]
    public string? Explanation { get; set; }

    [JsonPropertyName("suggestion")]
    public string? Suggestion { get; set; }

    /// <summary>One of open, resolved, ignored.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    [JsonPropertyName("resolution")]
    public string? Resolution { get; set; }

    [JsonPropertyName("resolved_by")]
    public string? ResolvedBy { get; set; }

    [JsonPropertyName("resolved_by_key")]
    public string? ResolvedByKey { get; set; }

    [JsonPropertyName("resolved_at")]
    public DateTimeOffset? ResolvedAt { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class CaseRow
{
    [JsonPropertyName("id")]
    public string? Id { get; set; }

    [JsonPropertyName("external_id")]
    public string? ExternalId { get; set; }

    [JsonPropertyName("reference")]
    public string? Reference { get; set; }

    [JsonPropertyName("description")]
    public string? Description { get; set; }

    [JsonPropertyName("occurred_at")]
    public DateTimeOffset? OccurredAt { get; set; }

    [JsonPropertyName("amount")]
    public string? Amount { get; set; }

    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class Case
{
    /// <summary>Unique inside the run.</summary>
    [JsonPropertyName("case_id")]
    public string? CaseId { get; set; }

    [JsonPropertyName("run_id")]
    public string? RunId { get; set; }

    /// <summary>One of amount_differs, repeated_in_statement, repeated_in_ledger, not_in_statement, not_in_ledger, ambiguous, dates_apart.</summary>
    [JsonPropertyName("kind")]
    public string? Kind { get; set; }

    /// <summary>One of open, decided.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    /// <summary>One of high, medium, low.</summary>
    [JsonPropertyName("severity")]
    public string? Severity { get; set; }

    /// <summary>In Brazilian Portuguese.</summary>
    [JsonPropertyName("title")]
    public string? Title { get; set; }

    /// <summary>In Brazilian Portuguese.</summary>
    [JsonPropertyName("explanation")]
    public string? Explanation { get; set; }

    /// <summary>In Brazilian Portuguese.</summary>
    [JsonPropertyName("suggestion")]
    public string? Suggestion { get; set; }

    [JsonPropertyName("statement")]
    public List<CaseRow>? Statement { get; set; }

    [JsonPropertyName("statement_count")]
    public long? StatementCount { get; set; }

    [JsonPropertyName("ledger")]
    public List<CaseRow>? Ledger { get; set; }

    [JsonPropertyName("ledger_count")]
    public long? LedgerCount { get; set; }

    [JsonPropertyName("exception_ids")]
    public List<string>? ExceptionIds { get; set; }

    /// <summary>Money the statement moved and the ledger does not explain.</summary>
    [JsonPropertyName("unrecorded")]
    public string? Unrecorded { get; set; }

    /// <summary>Money the ledger claims and the statement does not show.</summary>
    [JsonPropertyName("unconfirmed")]
    public string? Unconfirmed { get; set; }

    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    [JsonPropertyName("money_in")]
    public bool? MoneyIn { get; set; }

    /// <summary>Why the difference is there, the surest first. Worked out from the rows alone, so the same files always have the same causes. Empty when nothing fits.</summary>
    [JsonPropertyName("causes")]
    public List<CaseCause>? Causes { get; set; }

    /// <summary>The latest decision on the findings of the case.</summary>
    [JsonPropertyName("decision")]
    public Dictionary<string, object?>? Decision { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class CaseCause
{
    /// <summary>One of fee, refund, returned, paid_together, fee_withheld, typing_error, opposite_direction, installment, still_to_come.</summary>
    [JsonPropertyName("kind")]
    public string? Kind { get; set; }

    /// <summary>Proved when the statement itself says it or when it would fit by chance less than once in 500 times. One of proved, likely.</summary>
    [JsonPropertyName("certainty")]
    public string? Certainty { get; set; }

    /// <summary>In Brazilian Portuguese.</summary>
    [JsonPropertyName("title")]
    public string? Title { get; set; }

    /// <summary>In Brazilian Portuguese.</summary>
    [JsonPropertyName("explanation")]
    public string? Explanation { get; set; }

    /// <summary>In Brazilian Portuguese.</summary>
    [JsonPropertyName("suggestion")]
    public string? Suggestion { get; set; }

    /// <summary>The rows that prove it and are not in the case.</summary>
    [JsonPropertyName("statement")]
    public List<CaseRow>? Statement { get; set; }

    [JsonPropertyName("statement_count")]
    public long? StatementCount { get; set; }

    /// <summary>The rows that prove it and are not in the case.</summary>
    [JsonPropertyName("ledger")]
    public List<CaseRow>? Ledger { get; set; }

    [JsonPropertyName("ledger_count")]
    public long? LedgerCount { get; set; }

    /// <summary>Findings of other cases that this cause explains too.</summary>
    [JsonPropertyName("exception_ids")]
    public List<string>? ExceptionIds { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class CaseSummary
{
    [JsonPropertyName("run_id")]
    public string? RunId { get; set; }

    [JsonPropertyName("open")]
    public long? Open { get; set; }

    [JsonPropertyName("decided")]
    public long? Decided { get; set; }

    /// <summary>Open cases that have a cause.</summary>
    [JsonPropertyName("explained")]
    public long? Explained { get; set; }

    /// <summary>The money of the open cases, by direction and side.</summary>
    [JsonPropertyName("totals")]
    public List<Dictionary<string, object?>>? Totals { get; set; }

    /// <summary>The open differences cancel out, so the balances agree and the money does not.</summary>
    [JsonPropertyName("offsetting")]
    public bool? Offsetting { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class ResolveFindingRequest
{
    /// <summary>One of resolved, ignored.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    [JsonPropertyName("resolution")]
    public string? Resolution { get; set; }

    /// <summary>The declaration; a named key stands in when empty.</summary>
    [JsonPropertyName("reviewer")]
    public string? Reviewer { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class ResolveFindingsRequest
{
    /// <summary>One of resolved, ignored.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    [JsonPropertyName("resolution")]
    public string? Resolution { get; set; }

    /// <summary>The declaration; a named key stands in when empty.</summary>
    [JsonPropertyName("reviewer")]
    public string? Reviewer { get; set; }

    [JsonPropertyName("exception_ids")]
    public List<string>? ExceptionIds { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class ResolveFindingsResult
{
    [JsonPropertyName("run_id")]
    public string? RunId { get; set; }

    /// <summary>One of resolved, ignored.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    /// <summary>Distinct findings in the request.</summary>
    [JsonPropertyName("requested")]
    public long? Requested { get; set; }

    [JsonPropertyName("changed")]
    public long? Changed { get; set; }

    /// <summary>Not open, or not findings of this run. They were not changed.</summary>
    [JsonPropertyName("skipped")]
    public long? Skipped { get; set; }

    [JsonPropertyName("resolved_by")]
    public string? ResolvedBy { get; set; }

    [JsonPropertyName("resolved_by_key")]
    public string? ResolvedByKey { get; set; }

    [JsonPropertyName("resolved_at")]
    public DateTimeOffset? ResolvedAt { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class FindingSummary
{
    [JsonPropertyName("open")]
    public long? Open { get; set; }

    [JsonPropertyName("by_severity")]
    public Dictionary<string, object?>? BySeverity { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class AdjustmentRule
{
    [JsonPropertyName("rule_id")]
    public string? RuleId { get; set; }

    [JsonPropertyName("name")]
    public string? Name { get; set; }

    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    [JsonPropertyName("kind")]
    public string? Kind { get; set; }

    [JsonPropertyName("ledger_account")]
    public string? LedgerAccount { get; set; }

    [JsonPropertyName("offset_account")]
    public string? OffsetAccount { get; set; }

    [JsonPropertyName("memo")]
    public string? Memo { get; set; }

    [JsonPropertyName("max_amount")]
    public string? MaxAmount { get; set; }

    [JsonPropertyName("approvers")]
    public List<string>? Approvers { get; set; }

    [JsonPropertyName("active")]
    public bool? Active { get; set; }

    [JsonPropertyName("created_at")]
    public DateTimeOffset? CreatedAt { get; set; }

    [JsonPropertyName("updated_at")]
    public DateTimeOffset? UpdatedAt { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class AdjustmentRuleRequest
{
    [JsonPropertyName("name")]
    public string? Name { get; set; }

    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    [JsonPropertyName("kind")]
    public string? Kind { get; set; }

    [JsonPropertyName("ledger_account")]
    public string? LedgerAccount { get; set; }

    [JsonPropertyName("offset_account")]
    public string? OffsetAccount { get; set; }

    [JsonPropertyName("memo")]
    public string? Memo { get; set; }

    [JsonPropertyName("max_amount")]
    public string? MaxAmount { get; set; }

    [JsonPropertyName("approvers")]
    public List<string>? Approvers { get; set; }

    [JsonPropertyName("active")]
    public bool? Active { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class PrepareAdjustmentRequest
{
    [JsonPropertyName("rule_id")]
    public string? RuleId { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class ApproveAdjustmentRequest
{
    /// <summary>Ignored for a person signed in to the console, who is looked up by email.</summary>
    [JsonPropertyName("approver")]
    public string? Approver { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class RejectAdjustmentRequest
{
    [JsonPropertyName("reviewer")]
    public string? Reviewer { get; set; }

    [JsonPropertyName("reason")]
    public string? Reason { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class AdjustmentLine
{
    [JsonPropertyName("account")]
    public string? Account { get; set; }

    [JsonPropertyName("amount")]
    public string? Amount { get; set; }

    [JsonPropertyName("amount_minor")]
    public string? AmountMinor { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class AdjustmentDraft
{
    [JsonPropertyName("adjustment_id")]
    public string? AdjustmentId { get; set; }

    [JsonPropertyName("exception_id")]
    public string? ExceptionId { get; set; }

    [JsonPropertyName("run_id")]
    public string? RunId { get; set; }

    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    [JsonPropertyName("rule_id")]
    public string? RuleId { get; set; }

    [JsonPropertyName("kind")]
    public string? Kind { get; set; }

    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    [JsonPropertyName("precision")]
    public long? Precision { get; set; }

    [JsonPropertyName("ledger_account")]
    public string? LedgerAccount { get; set; }

    [JsonPropertyName("amount")]
    public string? Amount { get; set; }

    [JsonPropertyName("amount_minor")]
    public string? AmountMinor { get; set; }

    [JsonPropertyName("lines")]
    public List<AdjustmentLine>? Lines { get; set; }

    [JsonPropertyName("memo")]
    public string? Memo { get; set; }

    [JsonPropertyName("posting_date")]
    public string? PostingDate { get; set; }

    [JsonPropertyName("status")]
    public string? Status { get; set; }

    [JsonPropertyName("prepared_at")]
    public DateTimeOffset? PreparedAt { get; set; }

    [JsonPropertyName("approved_by")]
    public string? ApprovedBy { get; set; }

    [JsonPropertyName("approved_at")]
    public DateTimeOffset? ApprovedAt { get; set; }

    [JsonPropertyName("rejection")]
    public string? Rejection { get; set; }

    [JsonPropertyName("rejected_by")]
    public string? RejectedBy { get; set; }

    [JsonPropertyName("rejected_at")]
    public DateTimeOffset? RejectedAt { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class Close
{
    [JsonPropertyName("close_id")]
    public string? CloseId { get; set; }

    [JsonPropertyName("run_id")]
    public string? RunId { get; set; }

    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    [JsonPropertyName("precision")]
    public long? Precision { get; set; }

    [JsonPropertyName("period_start")]
    public string? PeriodStart { get; set; }

    [JsonPropertyName("period_end")]
    public string? PeriodEnd { get; set; }

    [JsonPropertyName("statement_total")]
    public string? StatementTotal { get; set; }

    [JsonPropertyName("ledger_total")]
    public string? LedgerTotal { get; set; }

    [JsonPropertyName("difference")]
    public string? Difference { get; set; }

    [JsonPropertyName("adjustment_total")]
    public string? AdjustmentTotal { get; set; }

    [JsonPropertyName("residual")]
    public string? Residual { get; set; }

    [JsonPropertyName("balanced")]
    public bool? Balanced { get; set; }

    [JsonPropertyName("matched")]
    public long? Matched { get; set; }

    /// <summary>Pairs the matcher accepted without a human in the loop.</summary>
    [JsonPropertyName("auto_matched")]
    public long? AutoMatched { get; set; }

    [JsonPropertyName("review")]
    public long? Review { get; set; }

    [JsonPropertyName("ambiguous")]
    public long? Ambiguous { get; set; }

    [JsonPropertyName("unmatched")]
    public long? Unmatched { get; set; }

    [JsonPropertyName("exceptions_total")]
    public long? ExceptionsTotal { get; set; }

    [JsonPropertyName("exceptions_open")]
    public long? ExceptionsOpen { get; set; }

    [JsonPropertyName("exceptions_high")]
    public long? ExceptionsHigh { get; set; }

    [JsonPropertyName("exceptions_medium")]
    public long? ExceptionsMedium { get; set; }

    [JsonPropertyName("exceptions_low")]
    public long? ExceptionsLow { get; set; }

    [JsonPropertyName("adjustments_draft")]
    public long? AdjustmentsDraft { get; set; }

    [JsonPropertyName("adjustments_approved")]
    public long? AdjustmentsApproved { get; set; }

    [JsonPropertyName("adjustments_rejected")]
    public long? AdjustmentsRejected { get; set; }

    [JsonPropertyName("open_exception_ids")]
    public List<string>? OpenExceptionIds { get; set; }

    [JsonPropertyName("approved_adjustment_ids")]
    public List<string>? ApprovedAdjustmentIds { get; set; }

    [JsonPropertyName("note")]
    public string? Note { get; set; }

    [JsonPropertyName("closed_by")]
    public string? ClosedBy { get; set; }

    [JsonPropertyName("closed_by_key")]
    public string? ClosedByKey { get; set; }

    [JsonPropertyName("closed_at")]
    public DateTimeOffset? ClosedAt { get; set; }

    [JsonPropertyName("status")]
    public string? Status { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class CloseRequest
{
    /// <summary>The declaration; a named key stands in when empty.</summary>
    [JsonPropertyName("closed_by")]
    public string? ClosedBy { get; set; }

    /// <summary>Required when the residual is not zero.</summary>
    [JsonPropertyName("note")]
    public string? Note { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class QueryFilter
{
    [JsonPropertyName("field")]
    public string? Field { get; set; }

    /// <summary>One of eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull.</summary>
    [JsonPropertyName("operator")]
    public string? Operator { get; set; }

    /// <summary>Scalar or list, depending on the operator.</summary>
    [JsonPropertyName("value")]
    public Dictionary<string, object?>? Value { get; set; }

    [JsonPropertyName("values")]
    public List<string>? Values { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class FilterRequest
{
    [JsonPropertyName("filters")]
    public List<QueryFilter>? Filters { get; set; }

    /// <summary>One of and, or.</summary>
    [JsonPropertyName("logical_operator")]
    public string? LogicalOperator { get; set; }

    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }

    [JsonPropertyName("sort_by")]
    public string? SortBy { get; set; }

    /// <summary>One of asc, desc.</summary>
    [JsonPropertyName("sort_order")]
    public string? SortOrder { get; set; }

    [JsonPropertyName("include_count")]
    public bool? IncludeCount { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class FilterResponse
{
    /// <summary>The filtered rows, typed by the endpoint.</summary>
    [JsonPropertyName("data")]
    public Dictionary<string, object?>? Data { get; set; }

    [JsonPropertyName("total_count")]
    public long? TotalCount { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class SearchRequest
{
    [JsonPropertyName("q")]
    public string? Q { get; set; }

    [JsonPropertyName("query_by")]
    public string? QueryBy { get; set; }

    [JsonPropertyName("filter_by")]
    public string? FilterBy { get; set; }

    [JsonPropertyName("sort_by")]
    public string? SortBy { get; set; }

    [JsonPropertyName("facet_by")]
    public string? FacetBy { get; set; }

    [JsonPropertyName("max_facet_values")]
    public long? MaxFacetValues { get; set; }

    [JsonPropertyName("per_page")]
    public long? PerPage { get; set; }

    [JsonPropertyName("page")]
    public long? Page { get; set; }

    [JsonPropertyName("prefix")]
    public bool? Prefix { get; set; }

    [JsonPropertyName("num_typos")]
    public long? NumTypos { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class SearchResponse
{
    [JsonPropertyName("found")]
    public long? Found { get; set; }

    [JsonPropertyName("out_of")]
    public long? OutOf { get; set; }

    [JsonPropertyName("page")]
    public long? Page { get; set; }

    [JsonPropertyName("search_time_ms")]
    public long? SearchTimeMs { get; set; }

    [JsonPropertyName("hits")]
    public List<Dictionary<string, object?>>? Hits { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class MultiSearchRequest
{
    [JsonPropertyName("searches")]
    public List<SearchRequest>? Searches { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class MultiSearchResponse
{
    [JsonPropertyName("results")]
    public List<SearchResponse>? Results { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class MetadataRequest
{
    [JsonPropertyName("meta_data")]
    public Dictionary<string, object?>? MetaData { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class MetadataResponse
{
    [JsonPropertyName("meta_data")]
    public Dictionary<string, object?>? MetaData { get; set; }

    /// <summary>What the server sent and this version does not know.</summary>
    [JsonExtensionData]
    public Dictionary<string, JsonElement>? More { get; set; }
}

public sealed class LedgersListQuery
{
    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }

    /// <summary>How multiple field_operator filters combine. One of and, or.</summary>
    [JsonPropertyName("logical_operator")]
    public string? LogicalOperator { get; set; }

    /// <summary>Filters by field_operator, as in status_eq or created_at_gte.</summary>
    [JsonIgnore]
    public Dictionary<string, object> Filters { get; } = [];
}

public sealed class BalancesListQuery
{
    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }

    /// <summary>How multiple field_operator filters combine. One of and, or.</summary>
    [JsonPropertyName("logical_operator")]
    public string? LogicalOperator { get; set; }

    /// <summary>Filters by field_operator, as in status_eq or created_at_gte.</summary>
    [JsonIgnore]
    public Dictionary<string, object> Filters { get; } = [];
}

public sealed class BalancesGetQuery
{
    /// <summary>Related entities to embed, e.g. ledger or identity.</summary>
    [JsonPropertyName("include")]
    public List<string>? Include { get; set; }

    /// <summary>Include balances held by queued transactions.</summary>
    [JsonPropertyName("with_queued")]
    public bool? WithQueued { get; set; }
}

public sealed class BalancesAtQuery
{
    /// <summary>Instant to reconstruct the balance at.</summary>
    [JsonPropertyName("timestamp")]
    public DateTimeOffset? Timestamp { get; set; }

    /// <summary>Reconstruct lineage from this balance instead of the source.</summary>
    [JsonPropertyName("from_source")]
    public string? FromSource { get; set; }
}

public sealed class BalancesSnapshotQuery
{
    [JsonPropertyName("batch_size")]
    public long? BatchSize { get; set; }
}

public sealed class TransactionsListQuery
{
    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }

    /// <summary>How multiple field_operator filters combine. One of and, or.</summary>
    [JsonPropertyName("logical_operator")]
    public string? LogicalOperator { get; set; }

    /// <summary>Filters by field_operator, as in status_eq or created_at_gte.</summary>
    [JsonIgnore]
    public Dictionary<string, object> Filters { get; } = [];
}

public sealed class TransactionsRecoverQuery
{
    /// <summary>Decimal amount above which queued transactions are recovered.</summary>
    [JsonPropertyName("threshold")]
    public string? Threshold { get; set; }
}

public sealed class IdentitiesListQuery
{
    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }

    /// <summary>How multiple field_operator filters combine. One of and, or.</summary>
    [JsonPropertyName("logical_operator")]
    public string? LogicalOperator { get; set; }

    /// <summary>Filters by field_operator, as in status_eq or created_at_gte.</summary>
    [JsonIgnore]
    public Dictionary<string, object> Filters { get; } = [];
}

public sealed class AccountsListQuery
{
    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }

    /// <summary>How multiple field_operator filters combine. One of and, or.</summary>
    [JsonPropertyName("logical_operator")]
    public string? LogicalOperator { get; set; }

    /// <summary>Filters by field_operator, as in status_eq or created_at_gte.</summary>
    [JsonIgnore]
    public Dictionary<string, object> Filters { get; } = [];
}

public sealed class AccountsGetQuery
{
    /// <summary>Related entities to embed, e.g. ledger or identity.</summary>
    [JsonPropertyName("include")]
    public List<string>? Include { get; set; }
}

public sealed class HooksListQuery
{
    /// <summary>One of PRE_TRANSACTION, POST_TRANSACTION.</summary>
    [JsonPropertyName("type")]
    public string? Type { get; set; }
}

public sealed class ApiKeysListQuery
{
    /// <summary>Filter API keys by owner. The master key may read any owner.</summary>
    [JsonPropertyName("owner")]
    public string? Owner { get; set; }
}

public sealed class SourcesListQuery
{
    /// <summary>Filter by active flag; omitted means both. One of true, false.</summary>
    [JsonPropertyName("active")]
    public string? Active { get; set; }

    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }
}

public sealed class StatementsListQuery
{
    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    [JsonPropertyName("status")]
    public string? Status { get; set; }

    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }
}

public sealed class StatementsLinesQuery
{
    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }
}

public sealed class BookUploadForm
{
    [JsonPropertyName("currency")]
    public string? Currency { get; set; }

    /// <summary>100 for cents.</summary>
    [JsonPropertyName("precision")]
    public long? Precision { get; set; }

    [JsonPropertyName("label")]
    public string? Label { get; set; }

    /// <summary>One of plain, br, us.</summary>
    [JsonPropertyName("amount_format")]
    public string? AmountFormat { get; set; }

    /// <summary>A JSON object that says which column is which.</summary>
    [JsonPropertyName("field_map")]
    public string? FieldMap { get; set; }
}

public sealed class RunsListQuery
{
    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    [JsonPropertyName("status")]
    public string? Status { get; set; }

    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }
}

public sealed class RunsPairsQuery
{
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }
}

public sealed class RunsFindingsQuery
{
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    [JsonPropertyName("kind")]
    public string? Kind { get; set; }

    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }
}

public sealed class RunsCasesQuery
{
    /// <summary>One of open, decided.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }
}

public sealed class AdjustmentsListQuery
{
    [JsonPropertyName("run_id")]
    public string? RunId { get; set; }

    [JsonPropertyName("status")]
    public string? Status { get; set; }

    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }
}

public sealed class AdjustmentsRulesQuery
{
    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    [JsonPropertyName("kind")]
    public string? Kind { get; set; }

    /// <summary>Filter by active flag; omitted means both. One of true, false.</summary>
    [JsonPropertyName("active")]
    public string? Active { get; set; }

    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }
}

public sealed class ClosesListQuery
{
    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }
}

public sealed class PaymentsListQuery
{
    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    /// <summary>One of paid, partially_refunded, refunded, disputed, charges_only, pending, overdue, receivable, failed.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    /// <summary>pix, boleto, credit_card, debit_card, card or balance. Others are the provider's own name.</summary>
    [JsonPropertyName("method")]
    public string? Method { get; set; }

    /// <summary>Part of the payment's identifier, or of the reference or description of any of its lines. An amount finds the payments of that gross amount.</summary>
    [JsonPropertyName("search")]
    public string? Search { get; set; }

    /// <summary>First day of the payment, included.</summary>
    [JsonPropertyName("from")]
    public string? From { get; set; }

    /// <summary>Last day of the payment, included.</summary>
    [JsonPropertyName("to")]
    public string? To { get; set; }

    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }
}

public sealed class PaymentsSummaryQuery
{
    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    /// <summary>One of paid, partially_refunded, refunded, disputed, charges_only, pending, overdue, receivable, failed.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    /// <summary>pix, boleto, credit_card, debit_card, card or balance. Others are the provider's own name.</summary>
    [JsonPropertyName("method")]
    public string? Method { get; set; }

    /// <summary>Part of the payment's identifier, or of the reference or description of any of its lines. An amount finds the payments of that gross amount.</summary>
    [JsonPropertyName("search")]
    public string? Search { get; set; }

    /// <summary>First day of the payment, included.</summary>
    [JsonPropertyName("from")]
    public string? From { get; set; }

    /// <summary>Last day of the payment, included.</summary>
    [JsonPropertyName("to")]
    public string? To { get; set; }
}

public sealed class PaymentsPilotReportQuery
{
    [JsonPropertyName("source_id")]
    public string? SourceId { get; set; }

    [JsonPropertyName("from")]
    public string? From { get; set; }

    [JsonPropertyName("to")]
    public string? To { get; set; }

    /// <summary>One of json, markdown, md.</summary>
    [JsonPropertyName("format")]
    public string? Format { get; set; }
}

public sealed class WorkflowsListQuery
{
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }
}

public sealed class WorkflowsGetQuery
{
    /// <summary>Definition version. Omitted means the newest active version.</summary>
    [JsonPropertyName("version")]
    public long? Version { get; set; }
}

public sealed class WorkflowRunsListQuery
{
    [JsonPropertyName("workflow_id")]
    public string? WorkflowId { get; set; }

    [JsonPropertyName("status")]
    public string? Status { get; set; }

    /// <summary>Page size. The default is endpoint-specific (10 or 20).</summary>
    [JsonPropertyName("limit")]
    public long? Limit { get; set; }

    [JsonPropertyName("offset")]
    public long? Offset { get; set; }
}

public sealed class WebhookEndpointsDeliveriesQuery
{
    /// <summary>One of pending, delivered, failed.</summary>
    [JsonPropertyName("status")]
    public string? Status { get; set; }

    /// <summary>The last delivery_id already seen.</summary>
    [JsonPropertyName("before")]
    public string? Before { get; set; }

    [JsonPropertyName("limit")]
    public long? Limit { get; set; }
}
