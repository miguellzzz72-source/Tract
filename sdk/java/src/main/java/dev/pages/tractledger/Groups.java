// Written by sdk/gen from openapi/tract.yaml. Do not edit: run "go run ./sdk/gen".

package dev.pages.tractledger;

import static dev.pages.tractledger.Item.listed;
import static dev.pages.tractledger.Item.made;
import static dev.pages.tractledger.Item.objectOf;
import static dev.pages.tractledger.Item.textOf;

import dev.pages.tractledger.Model.*;
import java.util.List;
import java.util.Map;

/** Every group of operations. */
public class Groups {
    public final Ledgers ledgers;
    public final Balances balances;
    public final Transactions transactions;
    public final Identities identities;
    public final Accounts accounts;
    public final Monitors monitors;
    public final Hooks hooks;
    public final Metadata metadata;
    public final ApiKeys apiKeys;
    public final Sources sources;
    public final Statements statements;
    public final Book book;
    public final Runs runs;
    public final Pairs pairs;
    public final Findings findings;
    public final Adjustments adjustments;
    public final Closes closes;
    public final Payments payments;
    public final Workflows workflows;
    public final WorkflowRuns workflowRuns;
    public final Search search;
    public final Billing billing;
    public final WebhookEndpoints webhookEndpoints;

    Groups(Caller api) {
        ledgers = new Ledgers(api);
        balances = new Balances(api);
        transactions = new Transactions(api);
        identities = new Identities(api);
        accounts = new Accounts(api);
        monitors = new Monitors(api);
        hooks = new Hooks(api);
        metadata = new Metadata(api);
        apiKeys = new ApiKeys(api);
        sources = new Sources(api);
        statements = new Statements(api);
        book = new Book(api);
        runs = new Runs(api);
        pairs = new Pairs(api);
        findings = new Findings(api);
        adjustments = new Adjustments(api);
        closes = new Closes(api);
        payments = new Payments(api);
        workflows = new Workflows(api);
        workflowRuns = new WorkflowRuns(api);
        search = new Search(api);
        billing = new Billing(api);
        webhookEndpoints = new WebhookEndpoints(api);
    }

    public static class Ledgers {
        final Caller api;

        Ledgers(Caller api) {
            this.api = api;
        }

        /** Get All Ledgers. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`. */
        public List<Ledger> list(LedgersListQuery query) {
            return listed(api.call("GET", "/ledgers", query, null, null, null), x -> made(x, Ledger::new));
        }

        /** The same, with nothing more to say. */
        public List<Ledger> list() {
            return list(new LedgersListQuery());
        }

        /** The same as list, one after the other, page after page. */
        public Iterable<Ledger> listAll(LedgersListQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> list(new LedgersListQuery(Caller.page(query, limit, offset))));
        }

        /** Create Ledger. The ledger belongs to the account of the key, and only its keys see it. An account may have up to 100; `LGR_ACCOUNT_LIMIT` after that. */
        public Ledger create(CreateLedger body) {
            return made(api.call("POST", "/ledgers", null, body, null, null), Ledger::new);
        }

        /** Get Ledger. */
        public Ledger get(String id) {
            return made(api.call("GET", "/ledgers/" + Caller.seg(id), null, null, null, null), Ledger::new);
        }

        /** Update Ledger. */
        public Ledger rename(String id, UpdateLedger body) {
            return made(api.call("PUT", "/ledgers/" + Caller.seg(id), null, body, null, null), Ledger::new);
        }

        /** Filter Ledgers. */
        public FilterResponse search(FilterRequest body) {
            return made(api.call("POST", "/ledgers/filter", null, body, null, null), FilterResponse::new);
        }
    }

    public static class Balances {
        final Caller api;

        Balances(Caller api) {
            this.api = api;
        }

        /** Get Balances. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`. */
        public List<Balance> list(BalancesListQuery query) {
            return listed(api.call("GET", "/balances", query, null, null, null), x -> made(x, Balance::new));
        }

        /** The same, with nothing more to say. */
        public List<Balance> list() {
            return list(new BalancesListQuery());
        }

        /** The same as list, one after the other, page after page. */
        public Iterable<Balance> listAll(BalancesListQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> list(new BalancesListQuery(Caller.page(query, limit, offset))));
        }

        /** Create Balance. The ledger and the identity must belong to the account of the key. An account's `indicator` is its own, so two accounts may both have `{@literal @}caixa`. `track_fund_lineage` is not available to accounts created by sign-up. */
        public Balance create(CreateBalance body) {
            return made(api.call("POST", "/balances", null, body, null, null), Balance::new);
        }

        /** Get Balance. */
        public Balance get(String id, BalancesGetQuery query) {
            return made(api.call("GET", "/balances/" + Caller.seg(id), query, null, null, null), Balance::new);
        }

        /** The same, with nothing more to say. */
        public Balance get(String id) {
            return get(id, new BalancesGetQuery());
        }

        /** Get Balance By Indicator. Finds the balance among those of the account of the key. */
        public Balance byName(String indicator, String currency) {
            return made(api.call("GET", "/balances/indicator/" + Caller.seg(indicator) + "/currency/" + Caller.seg(currency), null, null, null, null), Balance::new);
        }

        /** Get Balance At Time. */
        public Balance at(String id, BalancesAtQuery query) {
            return made(api.call("GET", "/balances/" + Caller.seg(id) + "/at", query, null, null, null), Balance::new);
        }

        /** The same, with nothing more to say. */
        public Balance at(String id) {
            return at(id, new BalancesAtQuery());
        }

        /** Filter Balances. */
        public FilterResponse search(FilterRequest body) {
            return made(api.call("POST", "/balances/filter", null, body, null, null), FilterResponse::new);
        }

        /** Update Balance Identity. */
        public Balance setIdentity(String id, UpdateBalanceIdentity body) {
            return made(api.call("PUT", "/balances/" + Caller.seg(id) + "/identity", null, body, null, null), Balance::new);
        }

        /** Get Balance Lineage. */
        public Map<String, Object> lineage(String id) {
            return objectOf(api.call("GET", "/balances/" + Caller.seg(id) + "/lineage", null, null, null, null));
        }

        /** Take Balance Snapshots. */
        public Map<String, Object> snapshot(Map<String, Object> body, BalancesSnapshotQuery query) {
            return objectOf(api.call("POST", "/balances-snapshots", query, body, null, null));
        }

        /** The same, with nothing more to say. */
        public Map<String, Object> snapshot(Map<String, Object> body) {
            return snapshot(body, new BalancesSnapshotQuery());
        }
    }

    public static class Transactions {
        final Caller api;

        Transactions(Caller api) {
            this.api = api;
        }

        /** Get All Transactions. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`. */
        public List<Transaction> list(TransactionsListQuery query) {
            return listed(api.call("GET", "/transactions", query, null, null, null), x -> made(x, Transaction::new));
        }

        /** The same, with nothing more to say. */
        public List<Transaction> list() {
            return list(new TransactionsListQuery());
        }

        /** The same as list, one after the other, page after page. */
        public Iterable<Transaction> listAll(TransactionsListQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> list(new TransactionsListQuery(Caller.page(query, limit, offset))));
        }

        /** Queue Transaction. */
        public Transaction create(RecordTransaction body) {
            return made(api.call("POST", "/transactions", null, body, null, null), Transaction::new);
        }

        /** Get Transaction. */
        public Transaction get(String id) {
            return made(api.call("GET", "/transactions/" + Caller.seg(id), null, null, null, null), Transaction::new);
        }

        /** Get Transaction By Ref. */
        public Transaction byReference(String reference) {
            return made(api.call("GET", "/transactions/reference/" + Caller.seg(reference), null, null, null, null), Transaction::new);
        }

        /** Filter Transactions. */
        public FilterResponse search(FilterRequest body) {
            return made(api.call("POST", "/transactions/filter", null, body, null, null), FilterResponse::new);
        }

        /** Refund Transaction. */
        public Transaction refund(String id, Map<String, Object> body) {
            return made(api.call("POST", "/refund-transaction/" + Caller.seg(id), null, body, null, null), Transaction::new);
        }

        /** Update Inflight Status. */
        public Transaction settle(String txID, InflightUpdate body) {
            return made(api.call("PUT", "/transactions/inflight/" + Caller.seg(txID), null, body, null, null), Transaction::new);
        }

        /** Create Bulk Transactions. */
        public BulkTransactionResult createMany(BulkTransactionRequest body) {
            return made(api.call("POST", "/transactions/bulk", null, body, null, null), BulkTransactionResult::new);
        }

        /** Bulk Commit Inflight. */
        public Map<String, Object> commitMany(BulkInflightCommitRequest body) {
            return objectOf(api.call("POST", "/transactions/inflight/bulk/commit", null, body, null, null));
        }

        /** Bulk Void Inflight. */
        public Map<String, Object> voidMany(BulkInflightVoidRequest body) {
            return objectOf(api.call("POST", "/transactions/inflight/bulk/void", null, body, null, null));
        }

        /** Get Transaction Lineage. */
        public Map<String, Object> lineage(String id) {
            return objectOf(api.call("GET", "/transactions/" + Caller.seg(id) + "/lineage", null, null, null, null));
        }

        /** Recover Queued Transactions. */
        public Map<String, Object> recover(Map<String, Object> body, TransactionsRecoverQuery query) {
            return objectOf(api.call("POST", "/transactions/recover", query, body, null, null));
        }

        /** The same, with nothing more to say. */
        public Map<String, Object> recover(Map<String, Object> body) {
            return recover(body, new TransactionsRecoverQuery());
        }
    }

    public static class Identities {
        final Caller api;

        Identities(Caller api) {
            this.api = api;
        }

        /** Get All Identities. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`. */
        public List<Identity> list(IdentitiesListQuery query) {
            return listed(api.call("GET", "/identities", query, null, null, null), x -> made(x, Identity::new));
        }

        /** The same, with nothing more to say. */
        public List<Identity> list() {
            return list(new IdentitiesListQuery());
        }

        /** The same as list, one after the other, page after page. */
        public Iterable<Identity> listAll(IdentitiesListQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> list(new IdentitiesListQuery(Caller.page(query, limit, offset))));
        }

        /** Create Identity. The identity belongs to the account of the key, and only its keys see it. */
        public Identity create(CreateIdentity body) {
            return made(api.call("POST", "/identities", null, body, null, null), Identity::new);
        }

        /** Get Identity. */
        public Identity get(String id) {
            return made(api.call("GET", "/identities/" + Caller.seg(id), null, null, null, null), Identity::new);
        }

        /** Update Identity. */
        public Identity update(String id, CreateIdentity body) {
            return made(api.call("PUT", "/identities/" + Caller.seg(id), null, body, null, null), Identity::new);
        }

        /** Delete Identity. */
        public Map<String, Object> delete(String id) {
            return objectOf(api.call("DELETE", "/identities/" + Caller.seg(id), null, null, null, null));
        }

        /** Filter Identities. */
        public FilterResponse search(FilterRequest body) {
            return made(api.call("POST", "/identities/filter", null, body, null, null), FilterResponse::new);
        }

        /** Get Tokenized Fields. */
        public List<String> protectedFields(String id) {
            return listed(api.call("GET", "/identities/" + Caller.seg(id) + "/tokenized-fields", null, null, null, null), x -> textOf(x));
        }

        /** Tokenize Identity. */
        public Map<String, Object> protect(String id, TokenizeRequest body) {
            return objectOf(api.call("POST", "/identities/" + Caller.seg(id) + "/tokenize", null, body, null, null));
        }

        /** Tokenize Identity Field. */
        public Map<String, Object> protectField(String id, String field, Map<String, Object> body) {
            return objectOf(api.call("POST", "/identities/" + Caller.seg(id) + "/tokenize/" + Caller.seg(field), null, body, null, null));
        }

        /** Detokenize Identity. Needs an API key of the operator. A console session is refused, even an owner's. */
        public Map<String, Object> reveal(String id, DetokenizeRequest body) {
            return objectOf(api.call("POST", "/identities/" + Caller.seg(id) + "/detokenize", null, body, null, null));
        }

        /** Detokenize Identity Field. Needs an API key of the operator. A console session is refused, even an owner's. */
        public Map<String, Object> revealField(String id, String field) {
            return objectOf(api.call("GET", "/identities/" + Caller.seg(id) + "/detokenize/" + Caller.seg(field), null, null, null, null));
        }
    }

    public static class Accounts {
        final Caller api;

        Accounts(Caller api) {
            this.api = api;
        }

        /** Get All Accounts. Supports `field_operator=value` filters (eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull) and `logical_operator=and|or`. */
        public List<Account> list(AccountsListQuery query) {
            return listed(api.call("GET", "/accounts", query, null, null, null), x -> made(x, Account::new));
        }

        /** The same, with nothing more to say. */
        public List<Account> list() {
            return list(new AccountsListQuery());
        }

        /** The same as list, one after the other, page after page. */
        public Iterable<Account> listAll(AccountsListQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> list(new AccountsListQuery(Caller.page(query, limit, offset))));
        }

        /** Create Account. */
        public Account create(CreateAccount body) {
            return made(api.call("POST", "/accounts", null, body, null, null), Account::new);
        }

        /** Get Account. */
        public Account get(String id, AccountsGetQuery query) {
            return made(api.call("GET", "/accounts/" + Caller.seg(id), query, null, null, null), Account::new);
        }

        /** The same, with nothing more to say. */
        public Account get(String id) {
            return get(id, new AccountsGetQuery());
        }

        /** Filter Accounts. */
        public FilterResponse search(FilterRequest body) {
            return made(api.call("POST", "/accounts/filter", null, body, null, null), FilterResponse::new);
        }
    }

    public static class Monitors {
        final Caller api;

        Monitors(Caller api) {
            this.api = api;
        }

        /** Get All Balance Monitors. */
        public List<BalanceMonitor> list() {
            return listed(api.call("GET", "/balance-monitors", null, null, null, null), x -> made(x, BalanceMonitor::new));
        }

        /** Create Balance Monitor. */
        public BalanceMonitor create(CreateBalanceMonitor body) {
            return made(api.call("POST", "/balance-monitors", null, body, null, null), BalanceMonitor::new);
        }

        /** Get Balance Monitor. */
        public BalanceMonitor get(String id) {
            return made(api.call("GET", "/balance-monitors/" + Caller.seg(id), null, null, null, null), BalanceMonitor::new);
        }

        /** Get Balance Monitors By Balance ID. */
        public List<BalanceMonitor> ofBalance(String balanceId) {
            return listed(api.call("GET", "/balance-monitors/balances/" + Caller.seg(balanceId), null, null, null, null), x -> made(x, BalanceMonitor::new));
        }

        /** Update Balance Monitor. */
        public BalanceMonitor update(String id, CreateBalanceMonitor body) {
            return made(api.call("PUT", "/balance-monitors/" + Caller.seg(id), null, body, null, null), BalanceMonitor::new);
        }

        /** Delete Balance Monitor. */
        public Map<String, Object> delete(String id) {
            return objectOf(api.call("DELETE", "/balance-monitors/" + Caller.seg(id), null, null, null, null));
        }
    }

    public static class Hooks {
        final Caller api;

        Hooks(Caller api) {
            this.api = api;
        }

        /** List Hooks. */
        public List<Hook> list(HooksListQuery query) {
            return listed(api.call("GET", "/hooks", query, null, null, null), x -> made(x, Hook::new));
        }

        /** The same, with nothing more to say. */
        public List<Hook> list() {
            return list(new HooksListQuery());
        }

        /** Register Hook. */
        public Hook create(Hook body) {
            return made(api.call("POST", "/hooks", null, body, null, null), Hook::new);
        }

        /** Get Hook. */
        public Hook get(String id) {
            return made(api.call("GET", "/hooks/" + Caller.seg(id), null, null, null, null), Hook::new);
        }

        /** Update Hook. */
        public Hook update(String id, Hook body) {
            return made(api.call("PUT", "/hooks/" + Caller.seg(id), null, body, null, null), Hook::new);
        }

        /** Delete Hook. */
        public Map<String, Object> delete(String id) {
            return objectOf(api.call("DELETE", "/hooks/" + Caller.seg(id), null, null, null, null));
        }
    }

    public static class Metadata {
        final Caller api;

        Metadata(Caller api) {
            this.api = api;
        }

        /** Update Metadata. */
        public MetadataResponse update(String entityId, MetadataRequest body) {
            return made(api.call("POST", "/" + Caller.seg(entityId) + "/metadata", null, body, null, null), MetadataResponse::new);
        }
    }

    public static class ApiKeys {
        final Caller api;

        ApiKeys(Caller api) {
            this.api = api;
        }

        /** List API Keys. */
        public List<APIKey> list(ApiKeysListQuery query) {
            return listed(api.call("GET", "/api-keys", query, null, null, null), x -> made(x, APIKey::new));
        }

        /** The same, with nothing more to say. */
        public List<APIKey> list() {
            return list(new ApiKeysListQuery());
        }

        /** Create API Key. A caller other than the master key grants at most its own scopes, until its own expiry. A person signed in to the console grants no `api-keys` scope, for up to one year, and the key is revoked when they lose their access. */
        public APIKey create(CreateAPIKeyRequest body) {
            return made(api.call("POST", "/api-keys", null, body, null, null), APIKey::new);
        }

        /** Revoke API Key. */
        public Map<String, Object> revoke(String id) {
            return objectOf(api.call("DELETE", "/api-keys/" + Caller.seg(id), null, null, null, null));
        }
    }

    public static class Sources {
        final Caller api;

        Sources(Caller api) {
            this.api = api;
        }

        /** Get Reconciliation Sources. */
        public List<Source> list(SourcesListQuery query) {
            return listed(api.call("GET", "/reconciliation/sources", query, null, null, null), x -> made(x, Source::new));
        }

        /** The same, with nothing more to say. */
        public List<Source> list() {
            return list(new SourcesListQuery());
        }

        /** The same as list, one after the other, page after page. */
        public Iterable<Source> listAll(SourcesListQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> list(new SourcesListQuery(Caller.page(query, limit, offset))));
        }

        /** Create Reconciliation Source. */
        public Source create(SourceRequest body) {
            return made(api.call("POST", "/reconciliation/sources", null, body, null, null), Source::new);
        }

        /** Get Reconciliation Source. */
        public Source get(String id) {
            return made(api.call("GET", "/reconciliation/sources/" + Caller.seg(id), null, null, null, null), Source::new);
        }

        /** Update Reconciliation Source. A header value sent back as `********` keeps the stored one, as long as `kind`, the scheme, host and port of `url` and the set of `allowed_hosts` stay the same. Otherwise the answer is 400 and the value has to be sent again. */
        public Source update(String id, SourceRequest body) {
            return made(api.call("PUT", "/reconciliation/sources/" + Caller.seg(id), null, body, null, null), Source::new);
        }

        /** Upload To Reconciliation Source. */
        public Ingest upload(String id, Upload file) {
            return made(api.call("POST", "/reconciliation/sources/" + Caller.seg(id) + "/upload", null, null, file, null), Ingest::new);
        }

        /** Push To Reconciliation Source. Each line may say which payment it is part of, with `payment_id`, `movement` (payment, fee, refund, dispute, payout or other) and `method`. Those payments then appear in `/reconciliation/payments`. */
        public Ingest push(String id, Map<String, Object> body) {
            return made(api.call("POST", "/reconciliation/sources/" + Caller.seg(id) + "/records", null, body, null, null), Ingest::new);
        }

        /** Pull Reconciliation Source. */
        public Ingest pull(String id, Map<String, Object> body) {
            return made(api.call("POST", "/reconciliation/sources/" + Caller.seg(id) + "/pull", null, body, null, null), Ingest::new);
        }

        /** Try an API before connecting it. Asks the API of an http source once, and a few times more to find out how it hands out its pages. Nothing is stored. With `detect`, what the configuration does not say is suggested: where the list is, which field is which, how the next page and the days are asked for. */
        public SourcePreview preview(SourcePreviewRequest body) {
            return made(api.call("POST", "/reconciliation/sources/preview", null, body, null, null), SourcePreview::new);
        }

        /** Start Reconciliation Match. */
        public Run match(String id, RunRequest body) {
            return made(api.call("POST", "/reconciliation/sources/" + Caller.seg(id) + "/match", null, body, null, null), Run::new);
        }

        /** Set Reconciliation Source Fees. */
        public Map<String, Object> setFees(String id, Map<String, Object> body) {
            return objectOf(api.call("PUT", "/reconciliation/sources/" + Caller.seg(id) + "/fees", null, body, null, null));
        }

        /** Replace Reconciliation Open Payments. The charges of a source that moved no money yet, in place of the ones sent before. Tract asks the providers it connects to by itself; this is for a system of your own. One bad item refuses all of them. */
        public Map<String, Object> setOpenPayments(String id, List<OpenPayment> body) {
            return objectOf(api.call("PUT", "/reconciliation/sources/" + Caller.seg(id) + "/open-payments", null, body, null, null));
        }

        /** Connect Asaas. */
        public ConnectProviderResponse connectAsaas(ConnectProviderRequest body) {
            return made(api.call("POST", "/reconciliation/connect/asaas", null, body, null, null), ConnectProviderResponse::new);
        }

        /** Connect Mercado Pago. */
        public ConnectProviderResponse connectMercadoPago(ConnectProviderRequest body) {
            return made(api.call("POST", "/reconciliation/connect/mercadopago", null, body, null, null), ConnectProviderResponse::new);
        }

        /** Connect Pagar.me. */
        public ConnectProviderResponse connectPagarMe(ConnectProviderRequest body) {
            return made(api.call("POST", "/reconciliation/connect/pagarme", null, body, null, null), ConnectProviderResponse::new);
        }

        /** Connect Stripe. */
        public ConnectProviderResponse connectStripe(ConnectProviderRequest body) {
            return made(api.call("POST", "/reconciliation/connect/stripe", null, body, null, null), ConnectProviderResponse::new);
        }

        /** Connect Abacate Pay. */
        public ConnectProviderResponse connectAbacatePay(ConnectProviderRequest body) {
            return made(api.call("POST", "/reconciliation/connect/abacatepay", null, body, null, null), ConnectProviderResponse::new);
        }
    }

    public static class Statements {
        final Caller api;

        Statements(Caller api) {
            this.api = api;
        }

        /** Get Reconciliation Ingests. */
        public List<Ingest> list(StatementsListQuery query) {
            return listed(api.call("GET", "/reconciliation/ingests", query, null, null, null), x -> made(x, Ingest::new));
        }

        /** The same, with nothing more to say. */
        public List<Ingest> list() {
            return list(new StatementsListQuery());
        }

        /** The same as list, one after the other, page after page. */
        public Iterable<Ingest> listAll(StatementsListQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> list(new StatementsListQuery(Caller.page(query, limit, offset))));
        }

        /** Get Reconciliation Ingest. */
        public Ingest get(String id) {
            return made(api.call("GET", "/reconciliation/ingests/" + Caller.seg(id), null, null, null, null), Ingest::new);
        }

        /** Get Reconciliation Ingest Records. */
        public List<StatementLine> lines(String id, StatementsLinesQuery query) {
            return listed(api.call("GET", "/reconciliation/ingests/" + Caller.seg(id) + "/records", query, null, null, null), x -> made(x, StatementLine::new));
        }

        /** The same, with nothing more to say. */
        public List<StatementLine> lines(String id) {
            return lines(id, new StatementsLinesQuery());
        }

        /** The same as lines, one after the other, page after page. */
        public Iterable<StatementLine> linesAll(String id, StatementsLinesQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> lines(id, new StatementsLinesQuery(Caller.page(query, limit, offset))));
        }
    }

    public static class Book {
        final Caller api;

        Book(Caller api) {
            this.api = api;
        }

        /** Push Reconciliation Ledger Entries. */
        public Map<String, Object> push(Map<String, Object> body) {
            return objectOf(api.call("POST", "/reconciliation/ledger/entries", null, body, null, null));
        }

        /** Import Reconciliation Ledger. */
        public BookImport upload(Upload file, BookUploadForm form) {
            return made(api.call("POST", "/reconciliation/ledger/import", null, null, file, form), BookImport::new);
        }
    }

    public static class Runs {
        final Caller api;

        Runs(Caller api) {
            this.api = api;
        }

        /** Get Reconciliation Runs. */
        public List<Run> list(RunsListQuery query) {
            return listed(api.call("GET", "/reconciliation/runs", query, null, null, null), x -> made(x, Run::new));
        }

        /** The same, with nothing more to say. */
        public List<Run> list() {
            return list(new RunsListQuery());
        }

        /** The same as list, one after the other, page after page. */
        public Iterable<Run> listAll(RunsListQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> list(new RunsListQuery(Caller.page(query, limit, offset))));
        }

        /** Get Reconciliation Run. */
        public Run get(String id) {
            return made(api.call("GET", "/reconciliation/runs/" + Caller.seg(id), null, null, null, null), Run::new);
        }

        /** Get Reconciliation Run Pairs. */
        public List<Pair> pairs(String id, RunsPairsQuery query) {
            return listed(api.call("GET", "/reconciliation/runs/" + Caller.seg(id) + "/pairs", query, null, null, null), x -> made(x, Pair::new));
        }

        /** The same, with nothing more to say. */
        public List<Pair> pairs(String id) {
            return pairs(id, new RunsPairsQuery());
        }

        /** The same as pairs, one after the other, page after page. */
        public Iterable<Pair> pairsAll(String id, RunsPairsQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> pairs(id, new RunsPairsQuery(Caller.page(query, limit, offset))));
        }

        /** Get Reconciliation Run Exceptions. */
        public List<Finding> findings(String id, RunsFindingsQuery query) {
            return listed(api.call("GET", "/reconciliation/runs/" + Caller.seg(id) + "/exceptions", query, null, null, null), x -> made(x, Finding::new));
        }

        /** The same, with nothing more to say. */
        public List<Finding> findings(String id) {
            return findings(id, new RunsFindingsQuery());
        }

        /** The same as findings, one after the other, page after page. */
        public Iterable<Finding> findingsAll(String id, RunsFindingsQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> findings(id, new RunsFindingsQuery(Caller.page(query, limit, offset))));
        }

        /** Get Reconciliation Exception Summary. */
        public FindingSummary findingSummary(String id) {
            return made(api.call("GET", "/reconciliation/runs/" + Caller.seg(id) + "/exceptions/summary", null, null, null, null), FindingSummary::new);
        }

        /** Get Reconciliation Run Cases. The findings of a run put together by what happened, with the rows of both sides and the money in each. One wrong amount is one case and two findings. The most serious come first. A case is open while any of its findings is, so it is decided by resolving `exception_ids`. Runs from before cases were kept have none. */
        public List<Case> cases(String id, RunsCasesQuery query) {
            return listed(api.call("GET", "/reconciliation/runs/" + Caller.seg(id) + "/cases", query, null, null, null), x -> made(x, Case::new));
        }

        /** The same, with nothing more to say. */
        public List<Case> cases(String id) {
            return cases(id, new RunsCasesQuery());
        }

        /** The same as cases, one after the other, page after page. */
        public Iterable<Case> casesAll(String id, RunsCasesQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> cases(id, new RunsCasesQuery(Caller.page(query, limit, offset))));
        }

        /** Get Reconciliation Case Summary. How many cases are open and how much money is in them, by direction. */
        public CaseSummary caseSummary(String id) {
            return made(api.call("GET", "/reconciliation/runs/" + Caller.seg(id) + "/cases/summary", null, null, null, null), CaseSummary::new);
        }

        /** Get Reconciliation Run Fees. */
        public Map<String, Object> fees(String id) {
            return objectOf(api.call("GET", "/reconciliation/runs/" + Caller.seg(id) + "/fees", null, null, null, null));
        }

        /** Resolve Reconciliation Exceptions. Records the same decision on several findings of one run, all in one step, with the audit fields of a single resolution. Findings that are not open, or not of this run, are left as they are and counted as skipped, so a caller has to compare `changed` with `requested`. */
        public ResolveFindingsResult resolveFindings(String id, ResolveFindingsRequest body) {
            return made(api.call("POST", "/reconciliation/runs/" + Caller.seg(id) + "/exceptions/resolve", null, body, null, null), ResolveFindingsResult::new);
        }

        /** Close Reconciliation Run. */
        public Close close(String id, CloseRequest body) {
            return made(api.call("POST", "/reconciliation/runs/" + Caller.seg(id) + "/close", null, body, null, null), Close::new);
        }

        /** Get Reconciliation Run Close. */
        public Close getClose(String id) {
            return made(api.call("GET", "/reconciliation/runs/" + Caller.seg(id) + "/close", null, null, null, null), Close::new);
        }
    }

    public static class Pairs {
        final Caller api;

        Pairs(Caller api) {
            this.api = api;
        }

        /** Get Reconciliation Pair. */
        public Pair get(String id) {
            return made(api.call("GET", "/reconciliation/pairs/" + Caller.seg(id), null, null, null, null), Pair::new);
        }

        /** Review Reconciliation Pair. */
        public Pair review(String id, ReviewRequest body) {
            return made(api.call("POST", "/reconciliation/pairs/" + Caller.seg(id) + "/review", null, body, null, null), Pair::new);
        }
    }

    public static class Findings {
        final Caller api;

        Findings(Caller api) {
            this.api = api;
        }

        /** Get Reconciliation Exception. */
        public Finding get(String id) {
            return made(api.call("GET", "/reconciliation/exceptions/" + Caller.seg(id), null, null, null, null), Finding::new);
        }

        /** Resolve Reconciliation Exception. */
        public Finding resolve(String id, ResolveFindingRequest body) {
            return made(api.call("POST", "/reconciliation/exceptions/" + Caller.seg(id) + "/resolve", null, body, null, null), Finding::new);
        }

        /** Get Reconciliation Exception Adjustments. */
        public List<AdjustmentDraft> adjustments(String id) {
            return listed(api.call("GET", "/reconciliation/exceptions/" + Caller.seg(id) + "/adjustments", null, null, null, null), x -> made(x, AdjustmentDraft::new));
        }

        /** Prepare Reconciliation Adjustment. */
        public AdjustmentDraft prepareAdjustment(String id, PrepareAdjustmentRequest body) {
            return made(api.call("POST", "/reconciliation/exceptions/" + Caller.seg(id) + "/adjustment", null, body, null, null), AdjustmentDraft::new);
        }
    }

    public static class Adjustments {
        final Caller api;

        Adjustments(Caller api) {
            this.api = api;
        }

        /** Get Reconciliation Adjustments. */
        public List<AdjustmentDraft> list(AdjustmentsListQuery query) {
            return listed(api.call("GET", "/reconciliation/adjustments", query, null, null, null), x -> made(x, AdjustmentDraft::new));
        }

        /** The same, with nothing more to say. */
        public List<AdjustmentDraft> list() {
            return list(new AdjustmentsListQuery());
        }

        /** The same as list, one after the other, page after page. */
        public Iterable<AdjustmentDraft> listAll(AdjustmentsListQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> list(new AdjustmentsListQuery(Caller.page(query, limit, offset))));
        }

        /** Get Reconciliation Adjustment. */
        public AdjustmentDraft get(String id) {
            return made(api.call("GET", "/reconciliation/adjustments/" + Caller.seg(id), null, null, null, null), AdjustmentDraft::new);
        }

        /** Approve Reconciliation Adjustment. */
        public AdjustmentDraft approve(String id, ApproveAdjustmentRequest body) {
            return made(api.call("POST", "/reconciliation/adjustments/" + Caller.seg(id) + "/approve", null, body, null, null), AdjustmentDraft::new);
        }

        /** Reject Reconciliation Adjustment. */
        public AdjustmentDraft reject(String id, RejectAdjustmentRequest body) {
            return made(api.call("POST", "/reconciliation/adjustments/" + Caller.seg(id) + "/reject", null, body, null, null), AdjustmentDraft::new);
        }

        /** Get Reconciliation Adjustment Rules. */
        public List<AdjustmentRule> rules(AdjustmentsRulesQuery query) {
            return listed(api.call("GET", "/reconciliation/adjustment-rules", query, null, null, null), x -> made(x, AdjustmentRule::new));
        }

        /** The same, with nothing more to say. */
        public List<AdjustmentRule> rules() {
            return rules(new AdjustmentsRulesQuery());
        }

        /** The same as rules, one after the other, page after page. */
        public Iterable<AdjustmentRule> rulesAll(AdjustmentsRulesQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> rules(new AdjustmentsRulesQuery(Caller.page(query, limit, offset))));
        }

        /** Get Reconciliation Adjustment Rule. */
        public AdjustmentRule getRule(String id) {
            return made(api.call("GET", "/reconciliation/adjustment-rules/" + Caller.seg(id), null, null, null, null), AdjustmentRule::new);
        }

        /** Create Reconciliation Adjustment Rule. */
        public AdjustmentRule createRule(AdjustmentRuleRequest body) {
            return made(api.call("POST", "/reconciliation/adjustment-rules", null, body, null, null), AdjustmentRule::new);
        }

        /** Deactivate Reconciliation Adjustment Rule. */
        public AdjustmentRule deactivateRule(String id, Map<String, Object> body) {
            return made(api.call("POST", "/reconciliation/adjustment-rules/" + Caller.seg(id) + "/deactivate", null, body, null, null), AdjustmentRule::new);
        }
    }

    public static class Closes {
        final Caller api;

        Closes(Caller api) {
            this.api = api;
        }

        /** Get Reconciliation Closes. */
        public List<Close> list(ClosesListQuery query) {
            return listed(api.call("GET", "/reconciliation/closes", query, null, null, null), x -> made(x, Close::new));
        }

        /** The same, with nothing more to say. */
        public List<Close> list() {
            return list(new ClosesListQuery());
        }

        /** The same as list, one after the other, page after page. */
        public Iterable<Close> listAll(ClosesListQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> list(new ClosesListQuery(Caller.page(query, limit, offset))));
        }

        /** Get Reconciliation Close. */
        public Close get(String id) {
            return made(api.call("GET", "/reconciliation/closes/" + Caller.seg(id), null, null, null, null), Close::new);
        }
    }

    public static class Payments {
        final Caller api;

        Payments(Caller api) {
            this.api = api;
        }

        /** Get Reconciliation Payments. The payments of every provider in one shape, newest first. A payment is the sum of the lines its provider sent, so it always agrees with the reconciliation. Lines pushed with `payment_id` and `movement` are listed too. One that moved no money yet, like an unpaid boleto, is what the provider said at the last pull, or what was sent to `open-payments`. */
        public List<Payment> list(PaymentsListQuery query) {
            return listed(api.call("GET", "/reconciliation/payments", query, null, null, null), x -> made(x, Payment::new));
        }

        /** The same, with nothing more to say. */
        public List<Payment> list() {
            return list(new PaymentsListQuery());
        }

        /** The same as list, one after the other, page after page. */
        public Iterable<Payment> listAll(PaymentsListQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> list(new PaymentsListQuery(Caller.page(query, limit, offset))));
        }

        /** Get Reconciliation Payment Summary. The chosen payments added up, one row for each currency. */
        public List<PaymentTotal> summary(PaymentsSummaryQuery query) {
            return listed(api.call("GET", "/reconciliation/payments/summary", query, null, null, null), x -> made(x, PaymentTotal::new));
        }

        /** The same, with nothing more to say. */
        public List<PaymentTotal> summary() {
            return summary(new PaymentsSummaryQuery());
        }

        /** Get Reconciliation Pilot Report. */
        public Map<String, Object> pilotReport(PaymentsPilotReportQuery query) {
            return objectOf(api.call("GET", "/reconciliation/pilot-report", query, null, null, null));
        }

        /** The same, with nothing more to say. */
        public Map<String, Object> pilotReport() {
            return pilotReport(new PaymentsPilotReportQuery());
        }
    }

    public static class Workflows {
        final Caller api;

        Workflows(Caller api) {
            this.api = api;
        }

        /** Get Workflows. */
        public List<WorkflowDefinition> list(WorkflowsListQuery query) {
            return listed(api.call("GET", "/workflows", query, null, null, null), x -> made(x, WorkflowDefinition::new));
        }

        /** The same, with nothing more to say. */
        public List<WorkflowDefinition> list() {
            return list(new WorkflowsListQuery());
        }

        /** The same as list, one after the other, page after page. */
        public Iterable<WorkflowDefinition> listAll(WorkflowsListQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> list(new WorkflowsListQuery(Caller.page(query, limit, offset))));
        }

        /** Create Workflow. */
        public WorkflowDefinition create(CreateWorkflow body) {
            return made(api.call("POST", "/workflows", null, body, null, null), WorkflowDefinition::new);
        }

        /** Get Workflow. */
        public WorkflowDefinition get(String id, WorkflowsGetQuery query) {
            return made(api.call("GET", "/workflows/" + Caller.seg(id), query, null, null, null), WorkflowDefinition::new);
        }

        /** The same, with nothing more to say. */
        public WorkflowDefinition get(String id) {
            return get(id, new WorkflowsGetQuery());
        }

        /** Update Workflow. */
        public WorkflowDefinition update(String id, UpdateWorkflow body) {
            return made(api.call("PUT", "/workflows/" + Caller.seg(id), null, body, null, null), WorkflowDefinition::new);
        }

        /** Validate Workflow. */
        public WorkflowDefinition validate(CreateWorkflow body) {
            return made(api.call("POST", "/workflows/validate", null, body, null, null), WorkflowDefinition::new);
        }

        /** Get Workflow Versions. */
        public List<WorkflowDefinition> versions(String id) {
            return listed(api.call("GET", "/workflows/" + Caller.seg(id) + "/versions", null, null, null, null), x -> made(x, WorkflowDefinition::new));
        }

        /** Create Workflow Version. */
        public WorkflowDefinition createVersion(String id, CreateWorkflow body) {
            return made(api.call("POST", "/workflows/" + Caller.seg(id) + "/versions", null, body, null, null), WorkflowDefinition::new);
        }

        /** Publish Workflow. */
        public Map<String, Object> publish(String id, Map<String, Object> body) {
            return objectOf(api.call("POST", "/workflows/" + Caller.seg(id) + "/publish", null, body, null, null));
        }

        /** Archive Workflow. */
        public Map<String, Object> archive(String id, Map<String, Object> body) {
            return objectOf(api.call("POST", "/workflows/" + Caller.seg(id) + "/archive", null, body, null, null));
        }

        /** Start Workflow Run. */
        public WorkflowRun start(String id, StartWorkflowRun body) {
            return made(api.call("POST", "/workflows/" + Caller.seg(id) + "/runs", null, body, null, null), WorkflowRun::new);
        }

        /** Get Workflow Activities. */
        public List<String> activities() {
            return listed(api.call("GET", "/workflow-activities", null, null, null, null), x -> textOf(x));
        }
    }

    public static class WorkflowRuns {
        final Caller api;

        WorkflowRuns(Caller api) {
            this.api = api;
        }

        /** Get Workflow Runs. */
        public List<WorkflowRun> list(WorkflowRunsListQuery query) {
            return listed(api.call("GET", "/workflow-runs", query, null, null, null), x -> made(x, WorkflowRun::new));
        }

        /** The same, with nothing more to say. */
        public List<WorkflowRun> list() {
            return list(new WorkflowRunsListQuery());
        }

        /** The same as list, one after the other, page after page. */
        public Iterable<WorkflowRun> listAll(WorkflowRunsListQuery query) {
            return Caller.pages(query.limit(), (limit, offset) -> list(new WorkflowRunsListQuery(Caller.page(query, limit, offset))));
        }

        /** Get Workflow Run. */
        public WorkflowRun get(String id) {
            return made(api.call("GET", "/workflow-runs/" + Caller.seg(id), null, null, null, null), WorkflowRun::new);
        }

        /** Get Workflow Run Steps. */
        public List<WorkflowStep> steps(String id) {
            return listed(api.call("GET", "/workflow-runs/" + Caller.seg(id) + "/steps", null, null, null, null), x -> made(x, WorkflowStep::new));
        }

        /** Cancel Workflow Run. */
        public Map<String, Object> cancel(String id, Map<String, Object> body) {
            return objectOf(api.call("POST", "/workflow-runs/" + Caller.seg(id) + "/cancel", null, body, null, null));
        }

        /** Resume Workflow Run. */
        public Map<String, Object> resume(String id, Map<String, Object> body) {
            return objectOf(api.call("POST", "/workflow-runs/" + Caller.seg(id) + "/resume", null, body, null, null));
        }
    }

    public static class Search {
        final Caller api;

        Search(Caller api) {
            this.api = api;
        }

        /** Search. */
        public SearchResponse query(String collection, SearchRequest body) {
            return made(api.call("POST", "/search/" + Caller.seg(collection), null, body, null, null), SearchResponse::new);
        }

        /** Multi Search. */
        public MultiSearchResponse queryMany(MultiSearchRequest body) {
            return made(api.call("POST", "/multi-search", null, body, null, null), MultiSearchResponse::new);
        }

        /** Start Reindex. */
        public Map<String, Object> reindex(Map<String, Object> body) {
            return objectOf(api.call("POST", "/search/reindex", null, body, null, null));
        }

        /** Get Reindex Progress. */
        public Map<String, Object> reindexProgress() {
            return objectOf(api.call("GET", "/search/reindex", null, null, null, null));
        }
    }

    public static class Billing {
        final Caller api;

        Billing(Caller api) {
            this.api = api;
        }

        /** Public plan catalog. */
        public Map<String, Object> plans() {
            return objectOf(api.call("GET", "/billing/plans", null, null, null, null));
        }

        /** Current subscription, entitlement, usage and plans. */
        public Map<String, Object> subscription() {
            return objectOf(api.call("GET", "/billing/subscription", null, null, null, null));
        }

        /** Current period usage and recent history. */
        public Map<String, Object> usage() {
            return objectOf(api.call("GET", "/billing/usage", null, null, null, null));
        }

        /** Who the account is. */
        public BillingProfile company() {
            return made(api.call("GET", "/billing/profile", null, null, null, null), BillingProfile::new);
        }

        /** Say who the account is. */
        public BillingProfile saveCompany(BillingProfileFields body) {
            return made(api.call("PUT", "/billing/profile", null, body, null, null), BillingProfile::new);
        }

        /** Start the one-time cardless trial. */
        public Map<String, Object> startTrial(Map<String, Object> body) {
            return objectOf(api.call("POST", "/billing/trial", null, body, null, null));
        }

        /** Subscribe to a self-serve plan. Answers with the provider's checkout page. Where plans are sold by Pix (`sells_by_pix` at `/billing/subscription`), it starts the charges instead, and they are at `/billing/invoices`. The first one is due when the trial or the period already paid ends. Asking again for the same plan changes nothing. */
        public Map<String, Object> subscribe(Map<String, Object> body) {
            return objectOf(api.call("POST", "/billing/checkout", null, body, null, null));
        }

        /** The account's charges, with the Pix code of the open ones. Lines over a paid plan are counted as they arrive, at the price of that moment, and charged apart once the month ends, with ten days to pay. Less than R$ 10.00 waits for the next month. While one of these charges is more than ten days late, the plan stops at its limit. */
        public Map<String, Object> invoices() {
            return objectOf(api.call("GET", "/billing/invoices", null, null, null, null));
        }

        /** Say that a charge was paid. Tells the operator to look. The plan changes only when they confirm it. */
        public void claimPaid(String id) {
            api.call("POST", "/billing/invoices/" + Caller.seg(id) + "/claim", null, null, null, null);
        }

        /** Stop the charges. Open charges are removed. The plan stays until the period already paid ends. */
        public Map<String, Object> cancel() {
            return objectOf(api.call("POST", "/billing/cancel", null, null, null, null));
        }

        /** Issue a signed offline license for the current plan or trial. Only for plans that include it. The others answer 402 BILL_PLAN_LIMIT. */
        public Map<String, Object> license() {
            return objectOf(api.call("POST", "/billing/license", null, null, null, null));
        }
    }

    public static class WebhookEndpoints {
        final Caller api;

        WebhookEndpoints(Caller api) {
            this.api = api;
        }

        /** List the webhooks of the account. */
        public Map<String, Object> list() {
            return objectOf(api.call("GET", "/webhooks", null, null, null, null));
        }

        /** Add a webhook. Answers with the secret that signs what is sent. It is shown this once. */
        public WebhookWithSecret create(WebhookInput body) {
            return made(api.call("POST", "/webhooks", null, body, null, null), WebhookWithSecret::new);
        }

        /** Get a webhook. */
        public Webhook get(String id) {
            return made(api.call("GET", "/webhooks/" + Caller.seg(id), null, null, null, null), Webhook::new);
        }

        /** Change a webhook, or turn it on and off. What is left out stays as it is. Turning it off stops what was on its way. */
        public Webhook update(String id, WebhookInput body) {
            return made(api.call("PUT", "/webhooks/" + Caller.seg(id), null, body, null, null), Webhook::new);
        }

        /** Delete a webhook and what was sent to it. */
        public void delete(String id) {
            api.call("DELETE", "/webhooks/" + Caller.seg(id), null, null, null, null);
        }

        /** Replace the signing secret. The old one stops signing at once. */
        public WebhookWithSecret renewSecret(String id) {
            return made(api.call("POST", "/webhooks/" + Caller.seg(id) + "/secret", null, null, null, null), WebhookWithSecret::new);
        }

        /** Send a test event. */
        public WebhookDelivery test(String id) {
            return made(api.call("POST", "/webhooks/" + Caller.seg(id) + "/test", null, null, null, null), WebhookDelivery::new);
        }

        /** What was sent, the newest first. Kept for 30 days. */
        public Map<String, Object> deliveries(String id, WebhookEndpointsDeliveriesQuery query) {
            return objectOf(api.call("GET", "/webhooks/" + Caller.seg(id) + "/deliveries", query, null, null, null));
        }

        /** The same, with nothing more to say. */
        public Map<String, Object> deliveries(String id) {
            return deliveries(id, new WebhookEndpointsDeliveriesQuery());
        }

        /** One delivery, with what was sent. */
        public WebhookDelivery delivery(String id, String delivery) {
            return made(api.call("GET", "/webhooks/" + Caller.seg(id) + "/deliveries/" + Caller.seg(delivery), null, null, null, null), WebhookDelivery::new);
        }

        /** Send one again. The event keeps its id. */
        public WebhookDelivery resend(String id, String delivery) {
            return made(api.call("POST", "/webhooks/" + Caller.seg(id) + "/deliveries/" + Caller.seg(delivery) + "/resend", null, null, null, null), WebhookDelivery::new);
        }
    }
}
