// Written by sdk/gen from openapi/tract.yaml. Do not edit: run "go run ./sdk/gen".
#nullable enable

namespace TractLedger;

/// <summary>Every group of operations.</summary>
public class Groups
{
    public Ledgers Ledgers { get; }
    public Balances Balances { get; }
    public Transactions Transactions { get; }
    public Identities Identities { get; }
    public Accounts Accounts { get; }
    public Monitors Monitors { get; }
    public Hooks Hooks { get; }
    public Metadata Metadata { get; }
    public ApiKeys ApiKeys { get; }
    public Sources Sources { get; }
    public Statements Statements { get; }
    public Book Book { get; }
    public Runs Runs { get; }
    public Pairs Pairs { get; }
    public Findings Findings { get; }
    public Adjustments Adjustments { get; }
    public Closes Closes { get; }
    public Payments Payments { get; }
    public Workflows Workflows { get; }
    public WorkflowRuns WorkflowRuns { get; }
    public Search Search { get; }
    public Billing Billing { get; }
    public WebhookEndpoints WebhookEndpoints { get; }

    internal Groups(Caller api)
    {
        Ledgers = new Ledgers(api);
        Balances = new Balances(api);
        Transactions = new Transactions(api);
        Identities = new Identities(api);
        Accounts = new Accounts(api);
        Monitors = new Monitors(api);
        Hooks = new Hooks(api);
        Metadata = new Metadata(api);
        ApiKeys = new ApiKeys(api);
        Sources = new Sources(api);
        Statements = new Statements(api);
        Book = new Book(api);
        Runs = new Runs(api);
        Pairs = new Pairs(api);
        Findings = new Findings(api);
        Adjustments = new Adjustments(api);
        Closes = new Closes(api);
        Payments = new Payments(api);
        Workflows = new Workflows(api);
        WorkflowRuns = new WorkflowRuns(api);
        Search = new Search(api);
        Billing = new Billing(api);
        WebhookEndpoints = new WebhookEndpoints(api);
    }
}

/// <summary>The ledgers group of operations.</summary>
public class Ledgers
{
    private protected readonly Caller Api;

    internal Ledgers(Caller api) => Api = api;

    /// <summary>Get All Ledgers. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`.</summary>
    public Task<List<Ledger>> ListAsync(LedgersListQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<Ledger>>("GET", "/ledgers", query: query, cancel: cancel);

    /// <summary>The same as ListAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<Ledger> ListAllAsync(LedgersListQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<Ledger>>("GET", "/ledgers", query: query ?? new LedgersListQuery(), page: (limit, offset), cancel: cancel), cancel);

    /// <summary>Create Ledger. The ledger belongs to the account of the key, and only its keys see it. An account may have up to 100; `LGR_ACCOUNT_LIMIT` after that.</summary>
    public Task<Ledger> CreateAsync(CreateLedger body, CancellationToken cancel = default) =>
        Api.CallAsync<Ledger>("POST", "/ledgers", body: body, cancel: cancel);

    /// <summary>Get Ledger.</summary>
    public Task<Ledger> GetAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Ledger>("GET", $"/ledgers/{Caller.Seg(id)}", cancel: cancel);

    /// <summary>Update Ledger.</summary>
    public Task<Ledger> RenameAsync(string id, UpdateLedger body, CancellationToken cancel = default) =>
        Api.CallAsync<Ledger>("PUT", $"/ledgers/{Caller.Seg(id)}", body: body, cancel: cancel);

    /// <summary>Filter Ledgers.</summary>
    public Task<FilterResponse> SearchAsync(FilterRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<FilterResponse>("POST", "/ledgers/filter", body: body, cancel: cancel);
}

/// <summary>The balances group of operations.</summary>
public class Balances
{
    private protected readonly Caller Api;

    internal Balances(Caller api) => Api = api;

    /// <summary>Get Balances. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`.</summary>
    public Task<List<Balance>> ListAsync(BalancesListQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<Balance>>("GET", "/balances", query: query, cancel: cancel);

    /// <summary>The same as ListAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<Balance> ListAllAsync(BalancesListQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<Balance>>("GET", "/balances", query: query ?? new BalancesListQuery(), page: (limit, offset), cancel: cancel), cancel);

    /// <summary>Create Balance. The ledger and the identity must belong to the account of the key. An account's `indicator` is its own, so two accounts may both have `@caixa`. `track_fund_lineage` is not available to accounts created by sign-up.</summary>
    public Task<Balance> CreateAsync(CreateBalance body, CancellationToken cancel = default) =>
        Api.CallAsync<Balance>("POST", "/balances", body: body, cancel: cancel);

    /// <summary>Get Balance.</summary>
    public Task<Balance> GetAsync(string id, BalancesGetQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<Balance>("GET", $"/balances/{Caller.Seg(id)}", query: query, cancel: cancel);

    /// <summary>Get Balance By Indicator. Finds the balance among those of the account of the key.</summary>
    public Task<Balance> ByNameAsync(string indicator, string currency, CancellationToken cancel = default) =>
        Api.CallAsync<Balance>("GET", $"/balances/indicator/{Caller.Seg(indicator)}/currency/{Caller.Seg(currency)}", cancel: cancel);

    /// <summary>Get Balance At Time.</summary>
    public Task<Balance> AtAsync(string id, BalancesAtQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<Balance>("GET", $"/balances/{Caller.Seg(id)}/at", query: query, cancel: cancel);

    /// <summary>Filter Balances.</summary>
    public Task<FilterResponse> SearchAsync(FilterRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<FilterResponse>("POST", "/balances/filter", body: body, cancel: cancel);

    /// <summary>Update Balance Identity.</summary>
    public Task<Balance> SetIdentityAsync(string id, UpdateBalanceIdentity body, CancellationToken cancel = default) =>
        Api.CallAsync<Balance>("PUT", $"/balances/{Caller.Seg(id)}/identity", body: body, cancel: cancel);

    /// <summary>Get Balance Lineage.</summary>
    public Task<Dictionary<string, object?>> LineageAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("GET", $"/balances/{Caller.Seg(id)}/lineage", cancel: cancel);

    /// <summary>Take Balance Snapshots.</summary>
    public Task<Dictionary<string, object?>> SnapshotAsync(Dictionary<string, object?>? body = null, BalancesSnapshotQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("POST", "/balances-snapshots", body: body, query: query, cancel: cancel);
}

/// <summary>The transactions group of operations.</summary>
public class Transactions
{
    private protected readonly Caller Api;

    internal Transactions(Caller api) => Api = api;

    /// <summary>Get All Transactions. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`.</summary>
    public Task<List<Transaction>> ListAsync(TransactionsListQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<Transaction>>("GET", "/transactions", query: query, cancel: cancel);

    /// <summary>The same as ListAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<Transaction> ListAllAsync(TransactionsListQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<Transaction>>("GET", "/transactions", query: query ?? new TransactionsListQuery(), page: (limit, offset), cancel: cancel), cancel);

    /// <summary>Queue Transaction.</summary>
    public virtual Task<Transaction> CreateAsync(RecordTransaction body, CancellationToken cancel = default) =>
        Api.CallAsync<Transaction>("POST", "/transactions", body: body, cancel: cancel);

    /// <summary>Get Transaction.</summary>
    public Task<Transaction> GetAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Transaction>("GET", $"/transactions/{Caller.Seg(id)}", cancel: cancel);

    /// <summary>Get Transaction By Ref.</summary>
    public Task<Transaction> ByReferenceAsync(string reference, CancellationToken cancel = default) =>
        Api.CallAsync<Transaction>("GET", $"/transactions/reference/{Caller.Seg(reference)}", cancel: cancel);

    /// <summary>Filter Transactions.</summary>
    public Task<FilterResponse> SearchAsync(FilterRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<FilterResponse>("POST", "/transactions/filter", body: body, cancel: cancel);

    /// <summary>Refund Transaction.</summary>
    public Task<Transaction> RefundAsync(string id, Dictionary<string, object?>? body = null, CancellationToken cancel = default) =>
        Api.CallAsync<Transaction>("POST", $"/refund-transaction/{Caller.Seg(id)}", body: body, cancel: cancel);

    /// <summary>Update Inflight Status.</summary>
    public Task<Transaction> SettleAsync(string txID, InflightUpdate body, CancellationToken cancel = default) =>
        Api.CallAsync<Transaction>("PUT", $"/transactions/inflight/{Caller.Seg(txID)}", body: body, cancel: cancel);

    /// <summary>Create Bulk Transactions.</summary>
    public Task<BulkTransactionResult> CreateManyAsync(BulkTransactionRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<BulkTransactionResult>("POST", "/transactions/bulk", body: body, cancel: cancel);

    /// <summary>Bulk Commit Inflight.</summary>
    public Task<Dictionary<string, object?>> CommitManyAsync(BulkInflightCommitRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("POST", "/transactions/inflight/bulk/commit", body: body, cancel: cancel);

    /// <summary>Bulk Void Inflight.</summary>
    public Task<Dictionary<string, object?>> VoidManyAsync(BulkInflightVoidRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("POST", "/transactions/inflight/bulk/void", body: body, cancel: cancel);

    /// <summary>Get Transaction Lineage.</summary>
    public Task<Dictionary<string, object?>> LineageAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("GET", $"/transactions/{Caller.Seg(id)}/lineage", cancel: cancel);

    /// <summary>Recover Queued Transactions.</summary>
    public Task<Dictionary<string, object?>> RecoverAsync(Dictionary<string, object?>? body = null, TransactionsRecoverQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("POST", "/transactions/recover", body: body, query: query, cancel: cancel);
}

/// <summary>The identities group of operations.</summary>
public class Identities
{
    private protected readonly Caller Api;

    internal Identities(Caller api) => Api = api;

    /// <summary>Get All Identities. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`.</summary>
    public Task<List<Identity>> ListAsync(IdentitiesListQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<Identity>>("GET", "/identities", query: query, cancel: cancel);

    /// <summary>The same as ListAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<Identity> ListAllAsync(IdentitiesListQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<Identity>>("GET", "/identities", query: query ?? new IdentitiesListQuery(), page: (limit, offset), cancel: cancel), cancel);

    /// <summary>Create Identity. The identity belongs to the account of the key, and only its keys see it.</summary>
    public Task<Identity> CreateAsync(CreateIdentity body, CancellationToken cancel = default) =>
        Api.CallAsync<Identity>("POST", "/identities", body: body, cancel: cancel);

    /// <summary>Get Identity.</summary>
    public Task<Identity> GetAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Identity>("GET", $"/identities/{Caller.Seg(id)}", cancel: cancel);

    /// <summary>Update Identity.</summary>
    public Task<Identity> UpdateAsync(string id, CreateIdentity body, CancellationToken cancel = default) =>
        Api.CallAsync<Identity>("PUT", $"/identities/{Caller.Seg(id)}", body: body, cancel: cancel);

    /// <summary>Delete Identity.</summary>
    public Task<Dictionary<string, object?>> DeleteAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("DELETE", $"/identities/{Caller.Seg(id)}", cancel: cancel);

    /// <summary>Filter Identities.</summary>
    public Task<FilterResponse> SearchAsync(FilterRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<FilterResponse>("POST", "/identities/filter", body: body, cancel: cancel);

    /// <summary>Get Tokenized Fields.</summary>
    public Task<List<string>> ProtectedFieldsAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<List<string>>("GET", $"/identities/{Caller.Seg(id)}/tokenized-fields", cancel: cancel);

    /// <summary>Tokenize Identity.</summary>
    public Task<Dictionary<string, object?>> ProtectAsync(string id, TokenizeRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("POST", $"/identities/{Caller.Seg(id)}/tokenize", body: body, cancel: cancel);

    /// <summary>Tokenize Identity Field.</summary>
    public Task<Dictionary<string, object?>> ProtectFieldAsync(string id, string field, Dictionary<string, object?>? body = null, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("POST", $"/identities/{Caller.Seg(id)}/tokenize/{Caller.Seg(field)}", body: body, cancel: cancel);

    /// <summary>Detokenize Identity. Needs an API key of the operator. A console session is refused, even an owner's.</summary>
    public Task<Dictionary<string, object?>> RevealAsync(string id, DetokenizeRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("POST", $"/identities/{Caller.Seg(id)}/detokenize", body: body, cancel: cancel);

    /// <summary>Detokenize Identity Field. Needs an API key of the operator. A console session is refused, even an owner's.</summary>
    public Task<Dictionary<string, object?>> RevealFieldAsync(string id, string field, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("GET", $"/identities/{Caller.Seg(id)}/detokenize/{Caller.Seg(field)}", cancel: cancel);
}

/// <summary>The accounts group of operations.</summary>
public class Accounts
{
    private protected readonly Caller Api;

    internal Accounts(Caller api) => Api = api;

    /// <summary>Get All Accounts. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`.</summary>
    public Task<List<Account>> ListAsync(AccountsListQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<Account>>("GET", "/accounts", query: query, cancel: cancel);

    /// <summary>The same as ListAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<Account> ListAllAsync(AccountsListQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<Account>>("GET", "/accounts", query: query ?? new AccountsListQuery(), page: (limit, offset), cancel: cancel), cancel);

    /// <summary>Create Account.</summary>
    public Task<Account> CreateAsync(CreateAccount body, CancellationToken cancel = default) =>
        Api.CallAsync<Account>("POST", "/accounts", body: body, cancel: cancel);

    /// <summary>Get Account.</summary>
    public Task<Account> GetAsync(string id, AccountsGetQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<Account>("GET", $"/accounts/{Caller.Seg(id)}", query: query, cancel: cancel);

    /// <summary>Filter Accounts.</summary>
    public Task<FilterResponse> SearchAsync(FilterRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<FilterResponse>("POST", "/accounts/filter", body: body, cancel: cancel);
}

/// <summary>The monitors group of operations.</summary>
public class Monitors
{
    private protected readonly Caller Api;

    internal Monitors(Caller api) => Api = api;

    /// <summary>Get All Balance Monitors.</summary>
    public Task<List<BalanceMonitor>> ListAsync(CancellationToken cancel = default) =>
        Api.CallAsync<List<BalanceMonitor>>("GET", "/balance-monitors", cancel: cancel);

    /// <summary>Create Balance Monitor.</summary>
    public Task<BalanceMonitor> CreateAsync(CreateBalanceMonitor body, CancellationToken cancel = default) =>
        Api.CallAsync<BalanceMonitor>("POST", "/balance-monitors", body: body, cancel: cancel);

    /// <summary>Get Balance Monitor.</summary>
    public Task<BalanceMonitor> GetAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<BalanceMonitor>("GET", $"/balance-monitors/{Caller.Seg(id)}", cancel: cancel);

    /// <summary>Get Balance Monitors By Balance ID.</summary>
    public Task<List<BalanceMonitor>> OfBalanceAsync(string balanceId, CancellationToken cancel = default) =>
        Api.CallAsync<List<BalanceMonitor>>("GET", $"/balance-monitors/balances/{Caller.Seg(balanceId)}", cancel: cancel);

    /// <summary>Update Balance Monitor.</summary>
    public Task<BalanceMonitor> UpdateAsync(string id, CreateBalanceMonitor body, CancellationToken cancel = default) =>
        Api.CallAsync<BalanceMonitor>("PUT", $"/balance-monitors/{Caller.Seg(id)}", body: body, cancel: cancel);

    /// <summary>Delete Balance Monitor.</summary>
    public Task<Dictionary<string, object?>> DeleteAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("DELETE", $"/balance-monitors/{Caller.Seg(id)}", cancel: cancel);
}

/// <summary>The hooks group of operations.</summary>
public class Hooks
{
    private protected readonly Caller Api;

    internal Hooks(Caller api) => Api = api;

    /// <summary>List Hooks.</summary>
    public Task<List<Hook>> ListAsync(HooksListQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<Hook>>("GET", "/hooks", query: query, cancel: cancel);

    /// <summary>Register Hook.</summary>
    public Task<Hook> CreateAsync(Hook body, CancellationToken cancel = default) =>
        Api.CallAsync<Hook>("POST", "/hooks", body: body, cancel: cancel);

    /// <summary>Get Hook.</summary>
    public Task<Hook> GetAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Hook>("GET", $"/hooks/{Caller.Seg(id)}", cancel: cancel);

    /// <summary>Update Hook.</summary>
    public Task<Hook> UpdateAsync(string id, Hook body, CancellationToken cancel = default) =>
        Api.CallAsync<Hook>("PUT", $"/hooks/{Caller.Seg(id)}", body: body, cancel: cancel);

    /// <summary>Delete Hook.</summary>
    public Task<Dictionary<string, object?>> DeleteAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("DELETE", $"/hooks/{Caller.Seg(id)}", cancel: cancel);
}

/// <summary>The metadata group of operations.</summary>
public class Metadata
{
    private protected readonly Caller Api;

    internal Metadata(Caller api) => Api = api;

    /// <summary>Update Metadata.</summary>
    public Task<MetadataResponse> UpdateAsync(string entityId, MetadataRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<MetadataResponse>("POST", $"/{Caller.Seg(entityId)}/metadata", body: body, cancel: cancel);
}

/// <summary>The apiKeys group of operations.</summary>
public class ApiKeys
{
    private protected readonly Caller Api;

    internal ApiKeys(Caller api) => Api = api;

    /// <summary>List API Keys.</summary>
    public Task<List<APIKey>> ListAsync(ApiKeysListQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<APIKey>>("GET", "/api-keys", query: query, cancel: cancel);

    /// <summary>Create API Key. A caller other than the master key grants at most its own scopes, until its own expiry. A person signed in to the console grants no `api-keys` scope, for up to one year, and the key is revoked when they lose their access.</summary>
    public Task<APIKey> CreateAsync(CreateAPIKeyRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<APIKey>("POST", "/api-keys", body: body, cancel: cancel);

    /// <summary>Revoke API Key.</summary>
    public Task<Dictionary<string, object?>> RevokeAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("DELETE", $"/api-keys/{Caller.Seg(id)}", cancel: cancel);
}

/// <summary>The sources group of operations.</summary>
public class Sources
{
    private protected readonly Caller Api;

    internal Sources(Caller api) => Api = api;

    /// <summary>Get Reconciliation Sources.</summary>
    public Task<List<Source>> ListAsync(SourcesListQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<Source>>("GET", "/reconciliation/sources", query: query, cancel: cancel);

    /// <summary>The same as ListAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<Source> ListAllAsync(SourcesListQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<Source>>("GET", "/reconciliation/sources", query: query ?? new SourcesListQuery(), page: (limit, offset), cancel: cancel), cancel);

    /// <summary>Create Reconciliation Source.</summary>
    public Task<Source> CreateAsync(SourceRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<Source>("POST", "/reconciliation/sources", body: body, cancel: cancel);

    /// <summary>Get Reconciliation Source.</summary>
    public Task<Source> GetAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Source>("GET", $"/reconciliation/sources/{Caller.Seg(id)}", cancel: cancel);

    /// <summary>Update Reconciliation Source. A header value sent back as `********` keeps the stored one, as long as `kind`, the scheme, host and port of `url` and the set of `allowed_hosts` stay the same. Otherwise the answer is 400 and the value has to be sent again.</summary>
    public Task<Source> UpdateAsync(string id, SourceRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<Source>("PUT", $"/reconciliation/sources/{Caller.Seg(id)}", body: body, cancel: cancel);

    /// <summary>Upload To Reconciliation Source.</summary>
    public Task<Ingest> UploadAsync(string id, Upload file, CancellationToken cancel = default) =>
        Api.CallAsync<Ingest>("POST", $"/reconciliation/sources/{Caller.Seg(id)}/upload", file: file, cancel: cancel);

    /// <summary>Push To Reconciliation Source. Each line may say which payment it is part of, with `payment_id`, `movement` (payment, fee, refund, dispute, payout or other) and `method`. Those payments then appear in `/reconciliation/payments`.</summary>
    public Task<Ingest> PushAsync(string id, Dictionary<string, object?>? body = null, CancellationToken cancel = default) =>
        Api.CallAsync<Ingest>("POST", $"/reconciliation/sources/{Caller.Seg(id)}/records", body: body, cancel: cancel);

    /// <summary>Pull Reconciliation Source.</summary>
    public Task<Ingest> PullAsync(string id, Dictionary<string, object?>? body = null, CancellationToken cancel = default) =>
        Api.CallAsync<Ingest>("POST", $"/reconciliation/sources/{Caller.Seg(id)}/pull", body: body, cancel: cancel);

    /// <summary>Try an API before connecting it. Asks the API of an http source once, and a few times more to find out how it hands out its pages. Nothing is stored. With `detect`, what the configuration does not say is suggested: where the list is, which field is which, how the next page and the days are asked for.</summary>
    public Task<SourcePreview> PreviewAsync(SourcePreviewRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<SourcePreview>("POST", "/reconciliation/sources/preview", body: body, cancel: cancel);

    /// <summary>Start Reconciliation Match.</summary>
    public Task<Run> MatchAsync(string id, RunRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<Run>("POST", $"/reconciliation/sources/{Caller.Seg(id)}/match", body: body, cancel: cancel);

    /// <summary>Set Reconciliation Source Fees.</summary>
    public Task<Dictionary<string, object?>> SetFeesAsync(string id, Dictionary<string, object?>? body = null, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("PUT", $"/reconciliation/sources/{Caller.Seg(id)}/fees", body: body, cancel: cancel);

    /// <summary>Replace Reconciliation Open Payments. The charges of a source that moved no money yet, in place of the ones sent before. Tract asks the providers it connects to by itself; this is for a system of your own. One bad item refuses all of them.</summary>
    public Task<Dictionary<string, object?>> SetOpenPaymentsAsync(string id, List<OpenPayment> body, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("PUT", $"/reconciliation/sources/{Caller.Seg(id)}/open-payments", body: body, cancel: cancel);

    /// <summary>Connect Asaas.</summary>
    public Task<ConnectProviderResponse> ConnectAsaasAsync(ConnectProviderRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<ConnectProviderResponse>("POST", "/reconciliation/connect/asaas", body: body, cancel: cancel);

    /// <summary>Connect Mercado Pago.</summary>
    public Task<ConnectProviderResponse> ConnectMercadoPagoAsync(ConnectProviderRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<ConnectProviderResponse>("POST", "/reconciliation/connect/mercadopago", body: body, cancel: cancel);

    /// <summary>Connect Pagar.me.</summary>
    public Task<ConnectProviderResponse> ConnectPagarMeAsync(ConnectProviderRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<ConnectProviderResponse>("POST", "/reconciliation/connect/pagarme", body: body, cancel: cancel);

    /// <summary>Connect Stripe.</summary>
    public Task<ConnectProviderResponse> ConnectStripeAsync(ConnectProviderRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<ConnectProviderResponse>("POST", "/reconciliation/connect/stripe", body: body, cancel: cancel);

    /// <summary>Connect Abacate Pay.</summary>
    public Task<ConnectProviderResponse> ConnectAbacatePayAsync(ConnectProviderRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<ConnectProviderResponse>("POST", "/reconciliation/connect/abacatepay", body: body, cancel: cancel);
}

/// <summary>The statements group of operations.</summary>
public class Statements
{
    private protected readonly Caller Api;

    internal Statements(Caller api) => Api = api;

    /// <summary>Get Reconciliation Ingests.</summary>
    public Task<List<Ingest>> ListAsync(StatementsListQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<Ingest>>("GET", "/reconciliation/ingests", query: query, cancel: cancel);

    /// <summary>The same as ListAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<Ingest> ListAllAsync(StatementsListQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<Ingest>>("GET", "/reconciliation/ingests", query: query ?? new StatementsListQuery(), page: (limit, offset), cancel: cancel), cancel);

    /// <summary>Get Reconciliation Ingest.</summary>
    public Task<Ingest> GetAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Ingest>("GET", $"/reconciliation/ingests/{Caller.Seg(id)}", cancel: cancel);

    /// <summary>Get Reconciliation Ingest Records.</summary>
    public Task<List<StatementLine>> LinesAsync(string id, StatementsLinesQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<StatementLine>>("GET", $"/reconciliation/ingests/{Caller.Seg(id)}/records", query: query, cancel: cancel);

    /// <summary>The same as LinesAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<StatementLine> LinesAllAsync(string id, StatementsLinesQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<StatementLine>>("GET", $"/reconciliation/ingests/{Caller.Seg(id)}/records", query: query ?? new StatementsLinesQuery(), page: (limit, offset), cancel: cancel), cancel);
}

/// <summary>The book group of operations.</summary>
public class Book
{
    private protected readonly Caller Api;

    internal Book(Caller api) => Api = api;

    /// <summary>Push Reconciliation Ledger Entries.</summary>
    public Task<Dictionary<string, object?>> PushAsync(Dictionary<string, object?>? body = null, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("POST", "/reconciliation/ledger/entries", body: body, cancel: cancel);

    /// <summary>Import Reconciliation Ledger.</summary>
    public Task<BookImport> UploadAsync(Upload file, BookUploadForm form, CancellationToken cancel = default) =>
        Api.CallAsync<BookImport>("POST", "/reconciliation/ledger/import", file: file, form: form, cancel: cancel);
}

/// <summary>The runs group of operations.</summary>
public class Runs
{
    private protected readonly Caller Api;

    internal Runs(Caller api) => Api = api;

    /// <summary>Get Reconciliation Runs.</summary>
    public Task<List<Run>> ListAsync(RunsListQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<Run>>("GET", "/reconciliation/runs", query: query, cancel: cancel);

    /// <summary>The same as ListAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<Run> ListAllAsync(RunsListQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<Run>>("GET", "/reconciliation/runs", query: query ?? new RunsListQuery(), page: (limit, offset), cancel: cancel), cancel);

    /// <summary>Get Reconciliation Run.</summary>
    public Task<Run> GetAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Run>("GET", $"/reconciliation/runs/{Caller.Seg(id)}", cancel: cancel);

    /// <summary>Get Reconciliation Run Pairs.</summary>
    public Task<List<Pair>> PairsAsync(string id, RunsPairsQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<Pair>>("GET", $"/reconciliation/runs/{Caller.Seg(id)}/pairs", query: query, cancel: cancel);

    /// <summary>The same as PairsAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<Pair> PairsAllAsync(string id, RunsPairsQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<Pair>>("GET", $"/reconciliation/runs/{Caller.Seg(id)}/pairs", query: query ?? new RunsPairsQuery(), page: (limit, offset), cancel: cancel), cancel);

    /// <summary>Get Reconciliation Run Exceptions.</summary>
    public Task<List<Finding>> FindingsAsync(string id, RunsFindingsQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<Finding>>("GET", $"/reconciliation/runs/{Caller.Seg(id)}/exceptions", query: query, cancel: cancel);

    /// <summary>The same as FindingsAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<Finding> FindingsAllAsync(string id, RunsFindingsQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<Finding>>("GET", $"/reconciliation/runs/{Caller.Seg(id)}/exceptions", query: query ?? new RunsFindingsQuery(), page: (limit, offset), cancel: cancel), cancel);

    /// <summary>Get Reconciliation Exception Summary.</summary>
    public Task<FindingSummary> FindingSummaryAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<FindingSummary>("GET", $"/reconciliation/runs/{Caller.Seg(id)}/exceptions/summary", cancel: cancel);

    /// <summary>Get Reconciliation Run Cases. The findings of a run put together by what happened, with the rows of both sides and the money in each. One wrong amount is one case and two findings. The most serious come first. A case is open while any of its findings is, so it is decided by resolving `exception_ids`. Runs from before cases were kept have none.</summary>
    public Task<List<Case>> CasesAsync(string id, RunsCasesQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<Case>>("GET", $"/reconciliation/runs/{Caller.Seg(id)}/cases", query: query, cancel: cancel);

    /// <summary>The same as CasesAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<Case> CasesAllAsync(string id, RunsCasesQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<Case>>("GET", $"/reconciliation/runs/{Caller.Seg(id)}/cases", query: query ?? new RunsCasesQuery(), page: (limit, offset), cancel: cancel), cancel);

    /// <summary>Get Reconciliation Case Summary. How many cases are open and how much money is in them, by direction.</summary>
    public Task<CaseSummary> CaseSummaryAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<CaseSummary>("GET", $"/reconciliation/runs/{Caller.Seg(id)}/cases/summary", cancel: cancel);

    /// <summary>Get Reconciliation Run Fees.</summary>
    public Task<Dictionary<string, object?>> FeesAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("GET", $"/reconciliation/runs/{Caller.Seg(id)}/fees", cancel: cancel);

    /// <summary>Resolve Reconciliation Exceptions. Records the same decision on several findings of one run, all in one step, with the audit fields of a single resolution. Findings that are not open, or not of this run, are left as they are and counted as skipped, so a caller has to compare `changed` with `requested`.</summary>
    public Task<ResolveFindingsResult> ResolveFindingsAsync(string id, ResolveFindingsRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<ResolveFindingsResult>("POST", $"/reconciliation/runs/{Caller.Seg(id)}/exceptions/resolve", body: body, cancel: cancel);

    /// <summary>Close Reconciliation Run.</summary>
    public Task<Close> CloseAsync(string id, CloseRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<Close>("POST", $"/reconciliation/runs/{Caller.Seg(id)}/close", body: body, cancel: cancel);

    /// <summary>Get Reconciliation Run Close.</summary>
    public Task<Close> GetCloseAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Close>("GET", $"/reconciliation/runs/{Caller.Seg(id)}/close", cancel: cancel);
}

/// <summary>The pairs group of operations.</summary>
public class Pairs
{
    private protected readonly Caller Api;

    internal Pairs(Caller api) => Api = api;

    /// <summary>Get Reconciliation Pair.</summary>
    public Task<Pair> GetAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Pair>("GET", $"/reconciliation/pairs/{Caller.Seg(id)}", cancel: cancel);

    /// <summary>Review Reconciliation Pair.</summary>
    public Task<Pair> ReviewAsync(string id, ReviewRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<Pair>("POST", $"/reconciliation/pairs/{Caller.Seg(id)}/review", body: body, cancel: cancel);
}

/// <summary>The findings group of operations.</summary>
public class Findings
{
    private protected readonly Caller Api;

    internal Findings(Caller api) => Api = api;

    /// <summary>Get Reconciliation Exception.</summary>
    public Task<Finding> GetAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Finding>("GET", $"/reconciliation/exceptions/{Caller.Seg(id)}", cancel: cancel);

    /// <summary>Resolve Reconciliation Exception.</summary>
    public Task<Finding> ResolveAsync(string id, ResolveFindingRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<Finding>("POST", $"/reconciliation/exceptions/{Caller.Seg(id)}/resolve", body: body, cancel: cancel);

    /// <summary>Get Reconciliation Exception Adjustments.</summary>
    public Task<List<AdjustmentDraft>> AdjustmentsAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<List<AdjustmentDraft>>("GET", $"/reconciliation/exceptions/{Caller.Seg(id)}/adjustments", cancel: cancel);

    /// <summary>Prepare Reconciliation Adjustment.</summary>
    public Task<AdjustmentDraft> PrepareAdjustmentAsync(string id, PrepareAdjustmentRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<AdjustmentDraft>("POST", $"/reconciliation/exceptions/{Caller.Seg(id)}/adjustment", body: body, cancel: cancel);
}

/// <summary>The adjustments group of operations.</summary>
public class Adjustments
{
    private protected readonly Caller Api;

    internal Adjustments(Caller api) => Api = api;

    /// <summary>Get Reconciliation Adjustments.</summary>
    public Task<List<AdjustmentDraft>> ListAsync(AdjustmentsListQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<AdjustmentDraft>>("GET", "/reconciliation/adjustments", query: query, cancel: cancel);

    /// <summary>The same as ListAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<AdjustmentDraft> ListAllAsync(AdjustmentsListQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<AdjustmentDraft>>("GET", "/reconciliation/adjustments", query: query ?? new AdjustmentsListQuery(), page: (limit, offset), cancel: cancel), cancel);

    /// <summary>Get Reconciliation Adjustment.</summary>
    public Task<AdjustmentDraft> GetAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<AdjustmentDraft>("GET", $"/reconciliation/adjustments/{Caller.Seg(id)}", cancel: cancel);

    /// <summary>Approve Reconciliation Adjustment.</summary>
    public Task<AdjustmentDraft> ApproveAsync(string id, ApproveAdjustmentRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<AdjustmentDraft>("POST", $"/reconciliation/adjustments/{Caller.Seg(id)}/approve", body: body, cancel: cancel);

    /// <summary>Reject Reconciliation Adjustment.</summary>
    public Task<AdjustmentDraft> RejectAsync(string id, RejectAdjustmentRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<AdjustmentDraft>("POST", $"/reconciliation/adjustments/{Caller.Seg(id)}/reject", body: body, cancel: cancel);

    /// <summary>Get Reconciliation Adjustment Rules.</summary>
    public Task<List<AdjustmentRule>> RulesAsync(AdjustmentsRulesQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<AdjustmentRule>>("GET", "/reconciliation/adjustment-rules", query: query, cancel: cancel);

    /// <summary>The same as RulesAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<AdjustmentRule> RulesAllAsync(AdjustmentsRulesQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<AdjustmentRule>>("GET", "/reconciliation/adjustment-rules", query: query ?? new AdjustmentsRulesQuery(), page: (limit, offset), cancel: cancel), cancel);

    /// <summary>Get Reconciliation Adjustment Rule.</summary>
    public Task<AdjustmentRule> GetRuleAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<AdjustmentRule>("GET", $"/reconciliation/adjustment-rules/{Caller.Seg(id)}", cancel: cancel);

    /// <summary>Create Reconciliation Adjustment Rule.</summary>
    public Task<AdjustmentRule> CreateRuleAsync(AdjustmentRuleRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<AdjustmentRule>("POST", "/reconciliation/adjustment-rules", body: body, cancel: cancel);

    /// <summary>Deactivate Reconciliation Adjustment Rule.</summary>
    public Task<AdjustmentRule> DeactivateRuleAsync(string id, Dictionary<string, object?>? body = null, CancellationToken cancel = default) =>
        Api.CallAsync<AdjustmentRule>("POST", $"/reconciliation/adjustment-rules/{Caller.Seg(id)}/deactivate", body: body, cancel: cancel);
}

/// <summary>The closes group of operations.</summary>
public class Closes
{
    private protected readonly Caller Api;

    internal Closes(Caller api) => Api = api;

    /// <summary>Get Reconciliation Closes.</summary>
    public Task<List<Close>> ListAsync(ClosesListQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<Close>>("GET", "/reconciliation/closes", query: query, cancel: cancel);

    /// <summary>The same as ListAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<Close> ListAllAsync(ClosesListQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<Close>>("GET", "/reconciliation/closes", query: query ?? new ClosesListQuery(), page: (limit, offset), cancel: cancel), cancel);

    /// <summary>Get Reconciliation Close.</summary>
    public Task<Close> GetAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Close>("GET", $"/reconciliation/closes/{Caller.Seg(id)}", cancel: cancel);
}

/// <summary>The payments group of operations.</summary>
public class Payments
{
    private protected readonly Caller Api;

    internal Payments(Caller api) => Api = api;

    /// <summary>Get Reconciliation Payments. The payments of every provider in one shape, newest first. A payment is the sum of the lines its provider sent, so it always agrees with the reconciliation. Lines pushed with `payment_id` and `movement` are listed too. One that moved no money yet, like an unpaid boleto, is what the provider said at the last pull, or what was sent to `open-payments`.</summary>
    public Task<List<Payment>> ListAsync(PaymentsListQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<Payment>>("GET", "/reconciliation/payments", query: query, cancel: cancel);

    /// <summary>The same as ListAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<Payment> ListAllAsync(PaymentsListQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<Payment>>("GET", "/reconciliation/payments", query: query ?? new PaymentsListQuery(), page: (limit, offset), cancel: cancel), cancel);

    /// <summary>Get Reconciliation Payment Summary. The chosen payments added up, one row for each currency.</summary>
    public Task<List<PaymentTotal>> SummaryAsync(PaymentsSummaryQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<PaymentTotal>>("GET", "/reconciliation/payments/summary", query: query, cancel: cancel);

    /// <summary>Get Reconciliation Pilot Report.</summary>
    public Task<Dictionary<string, object?>> PilotReportAsync(PaymentsPilotReportQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("GET", "/reconciliation/pilot-report", query: query, cancel: cancel);
}

/// <summary>The workflows group of operations.</summary>
public class Workflows
{
    private protected readonly Caller Api;

    internal Workflows(Caller api) => Api = api;

    /// <summary>Get Workflows.</summary>
    public Task<List<WorkflowDefinition>> ListAsync(WorkflowsListQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<WorkflowDefinition>>("GET", "/workflows", query: query, cancel: cancel);

    /// <summary>The same as ListAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<WorkflowDefinition> ListAllAsync(WorkflowsListQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<WorkflowDefinition>>("GET", "/workflows", query: query ?? new WorkflowsListQuery(), page: (limit, offset), cancel: cancel), cancel);

    /// <summary>Create Workflow.</summary>
    public Task<WorkflowDefinition> CreateAsync(CreateWorkflow body, CancellationToken cancel = default) =>
        Api.CallAsync<WorkflowDefinition>("POST", "/workflows", body: body, cancel: cancel);

    /// <summary>Get Workflow.</summary>
    public Task<WorkflowDefinition> GetAsync(string id, WorkflowsGetQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<WorkflowDefinition>("GET", $"/workflows/{Caller.Seg(id)}", query: query, cancel: cancel);

    /// <summary>Update Workflow.</summary>
    public Task<WorkflowDefinition> UpdateAsync(string id, UpdateWorkflow body, CancellationToken cancel = default) =>
        Api.CallAsync<WorkflowDefinition>("PUT", $"/workflows/{Caller.Seg(id)}", body: body, cancel: cancel);

    /// <summary>Validate Workflow.</summary>
    public Task<WorkflowDefinition> ValidateAsync(CreateWorkflow body, CancellationToken cancel = default) =>
        Api.CallAsync<WorkflowDefinition>("POST", "/workflows/validate", body: body, cancel: cancel);

    /// <summary>Get Workflow Versions.</summary>
    public Task<List<WorkflowDefinition>> VersionsAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<List<WorkflowDefinition>>("GET", $"/workflows/{Caller.Seg(id)}/versions", cancel: cancel);

    /// <summary>Create Workflow Version.</summary>
    public Task<WorkflowDefinition> CreateVersionAsync(string id, CreateWorkflow body, CancellationToken cancel = default) =>
        Api.CallAsync<WorkflowDefinition>("POST", $"/workflows/{Caller.Seg(id)}/versions", body: body, cancel: cancel);

    /// <summary>Publish Workflow.</summary>
    public Task<Dictionary<string, object?>> PublishAsync(string id, Dictionary<string, object?>? body = null, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("POST", $"/workflows/{Caller.Seg(id)}/publish", body: body, cancel: cancel);

    /// <summary>Archive Workflow.</summary>
    public Task<Dictionary<string, object?>> ArchiveAsync(string id, Dictionary<string, object?>? body = null, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("POST", $"/workflows/{Caller.Seg(id)}/archive", body: body, cancel: cancel);

    /// <summary>Start Workflow Run.</summary>
    public Task<WorkflowRun> StartAsync(string id, StartWorkflowRun body, CancellationToken cancel = default) =>
        Api.CallAsync<WorkflowRun>("POST", $"/workflows/{Caller.Seg(id)}/runs", body: body, cancel: cancel);

    /// <summary>Get Workflow Activities.</summary>
    public Task<List<string>> ActivitiesAsync(CancellationToken cancel = default) =>
        Api.CallAsync<List<string>>("GET", "/workflow-activities", cancel: cancel);
}

/// <summary>The workflowRuns group of operations.</summary>
public class WorkflowRuns
{
    private protected readonly Caller Api;

    internal WorkflowRuns(Caller api) => Api = api;

    /// <summary>Get Workflow Runs.</summary>
    public Task<List<WorkflowRun>> ListAsync(WorkflowRunsListQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<List<WorkflowRun>>("GET", "/workflow-runs", query: query, cancel: cancel);

    /// <summary>The same as ListAsync, one after the other, page after page.</summary>
    public IAsyncEnumerable<WorkflowRun> ListAllAsync(WorkflowRunsListQuery? query = null, CancellationToken cancel = default) =>
        Caller.PagesAsync(query?.Limit, (limit, offset) => Api.CallAsync<List<WorkflowRun>>("GET", "/workflow-runs", query: query ?? new WorkflowRunsListQuery(), page: (limit, offset), cancel: cancel), cancel);

    /// <summary>Get Workflow Run.</summary>
    public Task<WorkflowRun> GetAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<WorkflowRun>("GET", $"/workflow-runs/{Caller.Seg(id)}", cancel: cancel);

    /// <summary>Get Workflow Run Steps.</summary>
    public Task<List<WorkflowStep>> StepsAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<List<WorkflowStep>>("GET", $"/workflow-runs/{Caller.Seg(id)}/steps", cancel: cancel);

    /// <summary>Cancel Workflow Run.</summary>
    public Task<Dictionary<string, object?>> CancelAsync(string id, Dictionary<string, object?>? body = null, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("POST", $"/workflow-runs/{Caller.Seg(id)}/cancel", body: body, cancel: cancel);

    /// <summary>Resume Workflow Run.</summary>
    public Task<Dictionary<string, object?>> ResumeAsync(string id, Dictionary<string, object?>? body = null, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("POST", $"/workflow-runs/{Caller.Seg(id)}/resume", body: body, cancel: cancel);
}

/// <summary>The search group of operations.</summary>
public class Search
{
    private protected readonly Caller Api;

    internal Search(Caller api) => Api = api;

    /// <summary>Search.</summary>
    public Task<SearchResponse> QueryAsync(string collection, SearchRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<SearchResponse>("POST", $"/search/{Caller.Seg(collection)}", body: body, cancel: cancel);

    /// <summary>Multi Search.</summary>
    public Task<MultiSearchResponse> QueryManyAsync(MultiSearchRequest body, CancellationToken cancel = default) =>
        Api.CallAsync<MultiSearchResponse>("POST", "/multi-search", body: body, cancel: cancel);

    /// <summary>Start Reindex.</summary>
    public Task<Dictionary<string, object?>> ReindexAsync(Dictionary<string, object?>? body = null, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("POST", "/search/reindex", body: body, cancel: cancel);

    /// <summary>Get Reindex Progress.</summary>
    public Task<Dictionary<string, object?>> ReindexProgressAsync(CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("GET", "/search/reindex", cancel: cancel);
}

/// <summary>The billing group of operations.</summary>
public class Billing
{
    private protected readonly Caller Api;

    internal Billing(Caller api) => Api = api;

    /// <summary>Public plan catalog.</summary>
    public Task<Dictionary<string, object?>> PlansAsync(CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("GET", "/billing/plans", cancel: cancel);

    /// <summary>Current subscription, entitlement, usage and plans.</summary>
    public Task<Dictionary<string, object?>> SubscriptionAsync(CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("GET", "/billing/subscription", cancel: cancel);

    /// <summary>Current period usage and recent history.</summary>
    public Task<Dictionary<string, object?>> UsageAsync(CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("GET", "/billing/usage", cancel: cancel);

    /// <summary>Who the account is.</summary>
    public Task<BillingProfile> CompanyAsync(CancellationToken cancel = default) =>
        Api.CallAsync<BillingProfile>("GET", "/billing/profile", cancel: cancel);

    /// <summary>Say who the account is.</summary>
    public Task<BillingProfile> SaveCompanyAsync(BillingProfileFields body, CancellationToken cancel = default) =>
        Api.CallAsync<BillingProfile>("PUT", "/billing/profile", body: body, cancel: cancel);

    /// <summary>Start the one-time cardless trial.</summary>
    public Task<Dictionary<string, object?>> StartTrialAsync(Dictionary<string, object?>? body = null, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("POST", "/billing/trial", body: body, cancel: cancel);

    /// <summary>Subscribe to a self-serve plan. Answers with the provider's checkout page. Where plans are sold by Pix (`sells_by_pix` at `/billing/subscription`), it starts the charges instead, and they are at `/billing/invoices`. The first one is due when the trial or the period already paid ends. Asking again for the same plan changes nothing.</summary>
    public Task<Dictionary<string, object?>> SubscribeAsync(Dictionary<string, object?>? body = null, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("POST", "/billing/checkout", body: body, cancel: cancel);

    /// <summary>The account's charges, with the Pix code of the open ones. Lines over a paid plan are counted as they arrive, at the price of that moment, and charged apart once the month ends, with ten days to pay. Less than R$ 10.00 waits for the next month. While one of these charges is more than ten days late, the plan stops at its limit.</summary>
    public Task<Dictionary<string, object?>> InvoicesAsync(CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("GET", "/billing/invoices", cancel: cancel);

    /// <summary>Say that a charge was paid. Tells the operator to look. The plan changes only when they confirm it.</summary>
    public Task ClaimPaidAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync("POST", $"/billing/invoices/{Caller.Seg(id)}/claim", cancel: cancel);

    /// <summary>Stop the charges. Open charges are removed. The plan stays until the period already paid ends.</summary>
    public Task<Dictionary<string, object?>> CancelAsync(CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("POST", "/billing/cancel", cancel: cancel);

    /// <summary>Issue a signed offline license for the current plan or trial. Only for plans that include it. The others answer 402 BILL_PLAN_LIMIT.</summary>
    public Task<Dictionary<string, object?>> LicenseAsync(CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("POST", "/billing/license", cancel: cancel);
}

/// <summary>The webhookEndpoints group of operations.</summary>
public class WebhookEndpoints
{
    private protected readonly Caller Api;

    internal WebhookEndpoints(Caller api) => Api = api;

    /// <summary>List the webhooks of the account.</summary>
    public Task<Dictionary<string, object?>> ListAsync(CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("GET", "/webhooks", cancel: cancel);

    /// <summary>Add a webhook. Answers with the secret that signs what is sent. It is shown this once.</summary>
    public Task<WebhookWithSecret> CreateAsync(WebhookInput body, CancellationToken cancel = default) =>
        Api.CallAsync<WebhookWithSecret>("POST", "/webhooks", body: body, cancel: cancel);

    /// <summary>Get a webhook.</summary>
    public Task<Webhook> GetAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<Webhook>("GET", $"/webhooks/{Caller.Seg(id)}", cancel: cancel);

    /// <summary>Change a webhook, or turn it on and off. What is left out stays as it is. Turning it off stops what was on its way.</summary>
    public Task<Webhook> UpdateAsync(string id, WebhookInput body, CancellationToken cancel = default) =>
        Api.CallAsync<Webhook>("PUT", $"/webhooks/{Caller.Seg(id)}", body: body, cancel: cancel);

    /// <summary>Delete a webhook and what was sent to it.</summary>
    public Task DeleteAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync("DELETE", $"/webhooks/{Caller.Seg(id)}", cancel: cancel);

    /// <summary>Replace the signing secret. The old one stops signing at once.</summary>
    public Task<WebhookWithSecret> RenewSecretAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<WebhookWithSecret>("POST", $"/webhooks/{Caller.Seg(id)}/secret", cancel: cancel);

    /// <summary>Send a test event.</summary>
    public Task<WebhookDelivery> TestAsync(string id, CancellationToken cancel = default) =>
        Api.CallAsync<WebhookDelivery>("POST", $"/webhooks/{Caller.Seg(id)}/test", cancel: cancel);

    /// <summary>What was sent, the newest first. Kept for 30 days.</summary>
    public Task<Dictionary<string, object?>> DeliveriesAsync(string id, WebhookEndpointsDeliveriesQuery? query = null, CancellationToken cancel = default) =>
        Api.CallAsync<Dictionary<string, object?>>("GET", $"/webhooks/{Caller.Seg(id)}/deliveries", query: query, cancel: cancel);

    /// <summary>One delivery, with what was sent.</summary>
    public Task<WebhookDelivery> DeliveryAsync(string id, string delivery, CancellationToken cancel = default) =>
        Api.CallAsync<WebhookDelivery>("GET", $"/webhooks/{Caller.Seg(id)}/deliveries/{Caller.Seg(delivery)}", cancel: cancel);

    /// <summary>Send one again. The event keeps its id.</summary>
    public Task<WebhookDelivery> ResendAsync(string id, string delivery, CancellationToken cancel = default) =>
        Api.CallAsync<WebhookDelivery>("POST", $"/webhooks/{Caller.Seg(id)}/deliveries/{Caller.Seg(delivery)}/resend", cancel: cancel);
}
