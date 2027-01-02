// Written by sdk/gen from openapi/tract.yaml. Do not edit: run "go run ./sdk/gen".

package dev.pages.tractledger;

import java.math.BigDecimal;
import java.math.BigInteger;
import java.time.OffsetDateTime;
import java.util.List;
import java.util.Map;

/** What is sent and what comes back. Anything may be null: the server leaves out what is empty. */
public final class Model {
    private Model() {}

    public static final class WebhookInput extends Item {
        public WebhookInput() {}

        WebhookInput(Map<String, Object> fields) {
            super(fields);
        }

        /** A public https address. */
        public String url() {
            return textOf(get("url"));
        }

        public WebhookInput url(String value) {
            set("url", value);
            return this;
        }

        public String description() {
            return textOf(get("description"));
        }

        public WebhookInput description(String value) {
            set("description", value);
            return this;
        }

        public List<String> events() {
            return listed(get("events"), x -> textOf(x));
        }

        public WebhookInput events(List<String> value) {
            set("events", value);
            return this;
        }

        public Boolean active() {
            return (Boolean) get("active");
        }

        public WebhookInput active(Boolean value) {
            set("active", value);
            return this;
        }
    }

    public static final class Webhook extends Item {
        public Webhook() {}

        Webhook(Map<String, Object> fields) {
            super(fields);
        }

        public String webhookId() {
            return textOf(get("webhook_id"));
        }

        public Webhook webhookId(String value) {
            set("webhook_id", value);
            return this;
        }

        /** A public https address. */
        public String url() {
            return textOf(get("url"));
        }

        public Webhook url(String value) {
            set("url", value);
            return this;
        }

        public String description() {
            return textOf(get("description"));
        }

        public Webhook description(String value) {
            set("description", value);
            return this;
        }

        public List<String> events() {
            return listed(get("events"), x -> textOf(x));
        }

        public Webhook events(List<String> value) {
            set("events", value);
            return this;
        }

        public Boolean active() {
            return (Boolean) get("active");
        }

        public Webhook active(Boolean value) {
            set("active", value);
            return this;
        }

        /** When it was turned off for failing for days. */
        public OffsetDateTime gaveUpAt() {
            return time(get("gave_up_at"));
        }

        public Webhook gaveUpAt(OffsetDateTime value) {
            set("gave_up_at", value);
            return this;
        }

        public OffsetDateTime failingSince() {
            return time(get("failing_since"));
        }

        public Webhook failingSince(OffsetDateTime value) {
            set("failing_since", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public Webhook createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }

        public OffsetDateTime updatedAt() {
            return time(get("updated_at"));
        }

        public Webhook updatedAt(OffsetDateTime value) {
            set("updated_at", value);
            return this;
        }
    }

    public static final class WebhookWithSecret extends Item {
        public WebhookWithSecret() {}

        WebhookWithSecret(Map<String, Object> fields) {
            super(fields);
        }

        public String webhookId() {
            return textOf(get("webhook_id"));
        }

        public WebhookWithSecret webhookId(String value) {
            set("webhook_id", value);
            return this;
        }

        /** A public https address. */
        public String url() {
            return textOf(get("url"));
        }

        public WebhookWithSecret url(String value) {
            set("url", value);
            return this;
        }

        public String description() {
            return textOf(get("description"));
        }

        public WebhookWithSecret description(String value) {
            set("description", value);
            return this;
        }

        public List<String> events() {
            return listed(get("events"), x -> textOf(x));
        }

        public WebhookWithSecret events(List<String> value) {
            set("events", value);
            return this;
        }

        public Boolean active() {
            return (Boolean) get("active");
        }

        public WebhookWithSecret active(Boolean value) {
            set("active", value);
            return this;
        }

        /** When it was turned off for failing for days. */
        public OffsetDateTime gaveUpAt() {
            return time(get("gave_up_at"));
        }

        public WebhookWithSecret gaveUpAt(OffsetDateTime value) {
            set("gave_up_at", value);
            return this;
        }

        public OffsetDateTime failingSince() {
            return time(get("failing_since"));
        }

        public WebhookWithSecret failingSince(OffsetDateTime value) {
            set("failing_since", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public WebhookWithSecret createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }

        public OffsetDateTime updatedAt() {
            return time(get("updated_at"));
        }

        public WebhookWithSecret updatedAt(OffsetDateTime value) {
            set("updated_at", value);
            return this;
        }

        public String secret() {
            return textOf(get("secret"));
        }

        public WebhookWithSecret secret(String value) {
            set("secret", value);
            return this;
        }
    }

    public static final class WebhookDelivery extends Item {
        public WebhookDelivery() {}

        WebhookDelivery(Map<String, Object> fields) {
            super(fields);
        }

        public String deliveryId() {
            return textOf(get("delivery_id"));
        }

        public WebhookDelivery deliveryId(String value) {
            set("delivery_id", value);
            return this;
        }

        public String webhookId() {
            return textOf(get("webhook_id"));
        }

        public WebhookDelivery webhookId(String value) {
            set("webhook_id", value);
            return this;
        }

        public String eventId() {
            return textOf(get("event_id"));
        }

        public WebhookDelivery eventId(String value) {
            set("event_id", value);
            return this;
        }

        public String event() {
            return textOf(get("event"));
        }

        public WebhookDelivery event(String value) {
            set("event", value);
            return this;
        }

        /** One of pending, delivered, failed. */
        public String status() {
            return textOf(get("status"));
        }

        public WebhookDelivery status(String value) {
            set("status", value);
            return this;
        }

        public Long attempts() {
            return whole(get("attempts"));
        }

        public WebhookDelivery attempts(Long value) {
            set("attempts", value);
            return this;
        }

        /** The HTTP status of the last answer. Zero when there was none. */
        public Long response() {
            return whole(get("response"));
        }

        public WebhookDelivery response(Long value) {
            set("response", value);
            return this;
        }

        /** One of , status, redirect, timeout, dns, certificate, connection, address, secret, off. */
        public String problem() {
            return textOf(get("problem"));
        }

        public WebhookDelivery problem(String value) {
            set("problem", value);
            return this;
        }

        public OffsetDateTime nextAt() {
            return time(get("next_at"));
        }

        public WebhookDelivery nextAt(OffsetDateTime value) {
            set("next_at", value);
            return this;
        }

        public OffsetDateTime lastAt() {
            return time(get("last_at"));
        }

        public WebhookDelivery lastAt(OffsetDateTime value) {
            set("last_at", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public WebhookDelivery createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }

        /** What was sent. Only when one delivery is asked for. */
        public Map<String, Object> payload() {
            return objectOf(get("payload"));
        }

        public WebhookDelivery payload(Map<String, Object> value) {
            set("payload", value);
            return this;
        }
    }

    public static final class BillingProfileFields extends Item {
        public BillingProfileFields() {}

        BillingProfileFields(Map<String, Object> fields) {
            super(fields);
        }

        public String company() {
            return textOf(get("company"));
        }

        public BillingProfileFields company(String value) {
            set("company", value);
            return this;
        }

        /** Two letters. */
        public String country() {
            return textOf(get("country"));
        }

        public BillingProfileFields country(String value) {
            set("country", value);
            return this;
        }

        /** CPF or CNPJ in Brazil. Punctuation is dropped. */
        public String taxId() {
            return textOf(get("tax_id"));
        }

        public BillingProfileFields taxId(String value) {
            set("tax_id", value);
            return this;
        }

        /** The country code may be left out in Brazil. */
        public String phone() {
            return textOf(get("phone"));
        }

        public BillingProfileFields phone(String value) {
            set("phone", value);
            return this;
        }

        /** One of , shop, marketplace, payments, services, accounting, other. */
        public String segment() {
            return textOf(get("segment"));
        }

        public BillingProfileFields segment(String value) {
            set("segment", value);
            return this;
        }

        /** How many customers the company estimates it has. One of , 1-100, 101-1000, 1001-10000, 10001+. */
        public String customers() {
            return textOf(get("customers"));
        }

        public BillingProfileFields customers(String value) {
            set("customers", value);
            return this;
        }
    }

    public static final class BillingProfile extends Item {
        public BillingProfile() {}

        BillingProfile(Map<String, Object> fields) {
            super(fields);
        }

        public BillingProfileFields profile() {
            return made(get("profile"), BillingProfileFields::new);
        }

        public BillingProfile profile(BillingProfileFields value) {
            set("profile", value);
            return this;
        }

        public Boolean complete() {
            return (Boolean) get("complete");
        }

        public BillingProfile complete(Boolean value) {
            set("complete", value);
            return this;
        }
    }

    public static final class BookImport extends Item {
        public BookImport() {}

        BookImport(Map<String, Object> fields) {
            super(fields);
        }

        public Long imported() {
            return whole(get("imported"));
        }

        public BookImport imported(Long value) {
            set("imported", value);
            return this;
        }

        /** Already there. */
        public Long skipped() {
            return whole(get("skipped"));
        }

        public BookImport skipped(Long value) {
            set("skipped", value);
            return this;
        }

        public List<RejectedLine> rejected() {
            return listed(get("rejected"), x -> made(x, RejectedLine::new));
        }

        public BookImport rejected(List<RejectedLine> value) {
            set("rejected", value);
            return this;
        }
    }

    public static final class Ledger extends Item {
        public Ledger() {}

        Ledger(Map<String, Object> fields) {
            super(fields);
        }

        public String ledgerId() {
            return textOf(get("ledger_id"));
        }

        public Ledger ledgerId(String value) {
            set("ledger_id", value);
            return this;
        }

        public String name() {
            return textOf(get("name"));
        }

        public Ledger name(String value) {
            set("name", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public Ledger createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }

        public Map<String, Object> metaData() {
            return objectOf(get("meta_data"));
        }

        public Ledger metaData(Map<String, Object> value) {
            set("meta_data", value);
            return this;
        }
    }

    public static final class CreateLedger extends Item {
        public CreateLedger() {}

        CreateLedger(Map<String, Object> fields) {
            super(fields);
        }

        public String name() {
            return textOf(get("name"));
        }

        public CreateLedger name(String value) {
            set("name", value);
            return this;
        }

        public Map<String, Object> metaData() {
            return objectOf(get("meta_data"));
        }

        public CreateLedger metaData(Map<String, Object> value) {
            set("meta_data", value);
            return this;
        }
    }

    public static final class UpdateLedger extends Item {
        public UpdateLedger() {}

        UpdateLedger(Map<String, Object> fields) {
            super(fields);
        }

        public String name() {
            return textOf(get("name"));
        }

        public UpdateLedger name(String value) {
            set("name", value);
            return this;
        }
    }

    public static final class Balance extends Item {
        public Balance() {}

        Balance(Map<String, Object> fields) {
            super(fields);
        }

        public String balanceId() {
            return textOf(get("balance_id"));
        }

        public Balance balanceId(String value) {
            set("balance_id", value);
            return this;
        }

        public String ledgerId() {
            return textOf(get("ledger_id"));
        }

        public Balance ledgerId(String value) {
            set("ledger_id", value);
            return this;
        }

        public String identityId() {
            return textOf(get("identity_id"));
        }

        public Balance identityId(String value) {
            set("identity_id", value);
            return this;
        }

        public String indicator() {
            return textOf(get("indicator"));
        }

        public Balance indicator(String value) {
            set("indicator", value);
            return this;
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public Balance currency(String value) {
            set("currency", value);
            return this;
        }

        /** Minor units; arbitrary precision. */
        public BigInteger balance() {
            return big(get("balance"));
        }

        public Balance balance(BigInteger value) {
            set("balance", value);
            return this;
        }

        public BigInteger creditBalance() {
            return big(get("credit_balance"));
        }

        public Balance creditBalance(BigInteger value) {
            set("credit_balance", value);
            return this;
        }

        public BigInteger debitBalance() {
            return big(get("debit_balance"));
        }

        public Balance debitBalance(BigInteger value) {
            set("debit_balance", value);
            return this;
        }

        public BigInteger inflightBalance() {
            return big(get("inflight_balance"));
        }

        public Balance inflightBalance(BigInteger value) {
            set("inflight_balance", value);
            return this;
        }

        public BigInteger inflightCreditBalance() {
            return big(get("inflight_credit_balance"));
        }

        public Balance inflightCreditBalance(BigInteger value) {
            set("inflight_credit_balance", value);
            return this;
        }

        public BigInteger inflightDebitBalance() {
            return big(get("inflight_debit_balance"));
        }

        public Balance inflightDebitBalance(BigInteger value) {
            set("inflight_debit_balance", value);
            return this;
        }

        public BigInteger queuedDebitBalance() {
            return big(get("queued_debit_balance"));
        }

        public Balance queuedDebitBalance(BigInteger value) {
            set("queued_debit_balance", value);
            return this;
        }

        public BigInteger queuedCreditBalance() {
            return big(get("queued_credit_balance"));
        }

        public Balance queuedCreditBalance(BigInteger value) {
            set("queued_credit_balance", value);
            return this;
        }

        public Long version() {
            return whole(get("version"));
        }

        public Balance version(Long value) {
            set("version", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public Balance createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }

        public OffsetDateTime inflightExpiresAt() {
            return time(get("inflight_expires_at"));
        }

        public Balance inflightExpiresAt(OffsetDateTime value) {
            set("inflight_expires_at", value);
            return this;
        }

        public Boolean trackFundLineage() {
            return (Boolean) get("track_fund_lineage");
        }

        public Balance trackFundLineage(Boolean value) {
            set("track_fund_lineage", value);
            return this;
        }

        public String allocationStrategy() {
            return textOf(get("allocation_strategy"));
        }

        public Balance allocationStrategy(String value) {
            set("allocation_strategy", value);
            return this;
        }

        public Map<String, Object> metaData() {
            return objectOf(get("meta_data"));
        }

        public Balance metaData(Map<String, Object> value) {
            set("meta_data", value);
            return this;
        }
    }

    public static final class CreateBalance extends Item {
        public CreateBalance() {}

        CreateBalance(Map<String, Object> fields) {
            super(fields);
        }

        public String ledgerId() {
            return textOf(get("ledger_id"));
        }

        public CreateBalance ledgerId(String value) {
            set("ledger_id", value);
            return this;
        }

        public String identityId() {
            return textOf(get("identity_id"));
        }

        public CreateBalance identityId(String value) {
            set("identity_id", value);
            return this;
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public CreateBalance currency(String value) {
            set("currency", value);
            return this;
        }

        /** Minor-unit scale, e.g. 100 for cents. */
        public Long precision() {
            return whole(get("precision"));
        }

        public CreateBalance precision(Long value) {
            set("precision", value);
            return this;
        }

        /** Symbolic name resolved by the ledger; only allowed on the general ledger. */
        public String indicator() {
            return textOf(get("indicator"));
        }

        public CreateBalance indicator(String value) {
            set("indicator", value);
            return this;
        }

        public Boolean trackFundLineage() {
            return (Boolean) get("track_fund_lineage");
        }

        public CreateBalance trackFundLineage(Boolean value) {
            set("track_fund_lineage", value);
            return this;
        }

        public String allocationStrategy() {
            return textOf(get("allocation_strategy"));
        }

        public CreateBalance allocationStrategy(String value) {
            set("allocation_strategy", value);
            return this;
        }

        public Map<String, Object> metaData() {
            return objectOf(get("meta_data"));
        }

        public CreateBalance metaData(Map<String, Object> value) {
            set("meta_data", value);
            return this;
        }
    }

    public static final class UpdateBalanceIdentity extends Item {
        public UpdateBalanceIdentity() {}

        UpdateBalanceIdentity(Map<String, Object> fields) {
            super(fields);
        }

        public String identityId() {
            return textOf(get("identity_id"));
        }

        public UpdateBalanceIdentity identityId(String value) {
            set("identity_id", value);
            return this;
        }
    }

    public static final class Distribution extends Item {
        public Distribution() {}

        Distribution(Map<String, Object> fields) {
            super(fields);
        }

        /** Balance id or {@literal @}indicator. */
        public String identifier() {
            return textOf(get("identifier"));
        }

        public Distribution identifier(String value) {
            set("identifier", value);
            return this;
        }

        /** Percentage, fixed amount, or "left". */
        public String distribution() {
            return textOf(get("distribution"));
        }

        public Distribution distribution(String value) {
            set("distribution", value);
            return this;
        }

        /** Fixed amount in minor units. */
        public String preciseDistribution() {
            return textOf(get("precise_distribution"));
        }

        public Distribution preciseDistribution(String value) {
            set("precise_distribution", value);
            return this;
        }

        public String transactionId() {
            return textOf(get("transaction_id"));
        }

        public Distribution transactionId(String value) {
            set("transaction_id", value);
            return this;
        }
    }

    public static final class Transaction extends Item {
        public Transaction() {}

        Transaction(Map<String, Object> fields) {
            super(fields);
        }

        public String transactionId() {
            return textOf(get("transaction_id"));
        }

        public Transaction transactionId(String value) {
            set("transaction_id", value);
            return this;
        }

        public String parentTransaction() {
            return textOf(get("parent_transaction"));
        }

        public Transaction parentTransaction(String value) {
            set("parent_transaction", value);
            return this;
        }

        /** Major units. Prefer precise_amount. */
        public BigDecimal amount() {
            return number(get("amount"));
        }

        public Transaction amount(BigDecimal value) {
            set("amount", value);
            return this;
        }

        /** Exact decimal string. */
        public String amountString() {
            return textOf(get("amount_string"));
        }

        public Transaction amountString(String value) {
            set("amount_string", value);
            return this;
        }

        /** Minor units; arbitrary precision. */
        public BigInteger preciseAmount() {
            return big(get("precise_amount"));
        }

        public Transaction preciseAmount(BigInteger value) {
            set("precise_amount", value);
            return this;
        }

        public Long precision() {
            return whole(get("precision"));
        }

        public Transaction precision(Long value) {
            set("precision", value);
            return this;
        }

        /** One of QUEUED, APPLIED, VOID, REJECTED, INFLIGHT, COMMIT, SCHEDULED. */
        public String status() {
            return textOf(get("status"));
        }

        public Transaction status(String value) {
            set("status", value);
            return this;
        }

        public String source() {
            return textOf(get("source"));
        }

        public Transaction source(String value) {
            set("source", value);
            return this;
        }

        public String destination() {
            return textOf(get("destination"));
        }

        public Transaction destination(String value) {
            set("destination", value);
            return this;
        }

        public List<Distribution> sources() {
            return listed(get("sources"), x -> made(x, Distribution::new));
        }

        public Transaction sources(List<Distribution> value) {
            set("sources", value);
            return this;
        }

        public List<Distribution> destinations() {
            return listed(get("destinations"), x -> made(x, Distribution::new));
        }

        public Transaction destinations(List<Distribution> value) {
            set("destinations", value);
            return this;
        }

        /** Unique; a replay returns 409 TXN_DUPLICATE_REFERENCE. */
        public String reference() {
            return textOf(get("reference"));
        }

        public Transaction reference(String value) {
            set("reference", value);
            return this;
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public Transaction currency(String value) {
            set("currency", value);
            return this;
        }

        public String description() {
            return textOf(get("description"));
        }

        public Transaction description(String value) {
            set("description", value);
            return this;
        }

        public String hash() {
            return textOf(get("hash"));
        }

        public Transaction hash(String value) {
            set("hash", value);
            return this;
        }

        public Boolean allowOverdraft() {
            return (Boolean) get("allow_overdraft");
        }

        public Transaction allowOverdraft(Boolean value) {
            set("allow_overdraft", value);
            return this;
        }

        public Boolean inflight() {
            return (Boolean) get("inflight");
        }

        public Transaction inflight(Boolean value) {
            set("inflight", value);
            return this;
        }

        public Boolean skipQueue() {
            return (Boolean) get("skip_queue");
        }

        public Transaction skipQueue(Boolean value) {
            set("skip_queue", value);
            return this;
        }

        public Boolean atomic() {
            return (Boolean) get("atomic");
        }

        public Transaction atomic(Boolean value) {
            set("atomic", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public Transaction createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }

        public OffsetDateTime effectiveDate() {
            return time(get("effective_date"));
        }

        public Transaction effectiveDate(OffsetDateTime value) {
            set("effective_date", value);
            return this;
        }

        public OffsetDateTime scheduledFor() {
            return time(get("scheduled_for"));
        }

        public Transaction scheduledFor(OffsetDateTime value) {
            set("scheduled_for", value);
            return this;
        }

        public OffsetDateTime inflightExpiryDate() {
            return time(get("inflight_expiry_date"));
        }

        public Transaction inflightExpiryDate(OffsetDateTime value) {
            set("inflight_expiry_date", value);
            return this;
        }

        public OffsetDateTime inflightCommitDate() {
            return time(get("inflight_commit_date"));
        }

        public Transaction inflightCommitDate(OffsetDateTime value) {
            set("inflight_commit_date", value);
            return this;
        }

        public Map<String, Object> metaData() {
            return objectOf(get("meta_data"));
        }

        public Transaction metaData(Map<String, Object> value) {
            set("meta_data", value);
            return this;
        }
    }

    public static final class RecordTransaction extends Item {
        public RecordTransaction() {}

        RecordTransaction(Map<String, Object> fields) {
            super(fields);
        }

        /** Major units. Send this or precise_amount, not both. */
        public BigDecimal amount() {
            return number(get("amount"));
        }

        public RecordTransaction amount(BigDecimal value) {
            set("amount", value);
            return this;
        }

        /** Minor units, as cents are. The one to use for money. */
        public BigInteger preciseAmount() {
            return big(get("precise_amount"));
        }

        public RecordTransaction preciseAmount(BigInteger value) {
            set("precise_amount", value);
            return this;
        }

        public Long precision() {
            return whole(get("precision"));
        }

        public RecordTransaction precision(Long value) {
            set("precision", value);
            return this;
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public RecordTransaction currency(String value) {
            set("currency", value);
            return this;
        }

        /** Must be unique across the deployment. */
        public String reference() {
            return textOf(get("reference"));
        }

        public RecordTransaction reference(String value) {
            set("reference", value);
            return this;
        }

        /** Balance id or {@literal @}indicator. */
        public String source() {
            return textOf(get("source"));
        }

        public RecordTransaction source(String value) {
            set("source", value);
            return this;
        }

        /** Balance id or {@literal @}indicator. */
        public String destination() {
            return textOf(get("destination"));
        }

        public RecordTransaction destination(String value) {
            set("destination", value);
            return this;
        }

        public List<Distribution> sources() {
            return listed(get("sources"), x -> made(x, Distribution::new));
        }

        public RecordTransaction sources(List<Distribution> value) {
            set("sources", value);
            return this;
        }

        public List<Distribution> destinations() {
            return listed(get("destinations"), x -> made(x, Distribution::new));
        }

        public RecordTransaction destinations(List<Distribution> value) {
            set("destinations", value);
            return this;
        }

        public Boolean allowOverdraft() {
            return (Boolean) get("allow_overdraft");
        }

        public RecordTransaction allowOverdraft(Boolean value) {
            set("allow_overdraft", value);
            return this;
        }

        public BigDecimal overdraftLimit() {
            return number(get("overdraft_limit"));
        }

        public RecordTransaction overdraftLimit(BigDecimal value) {
            set("overdraft_limit", value);
            return this;
        }

        public Boolean inflight() {
            return (Boolean) get("inflight");
        }

        public RecordTransaction inflight(Boolean value) {
            set("inflight", value);
            return this;
        }

        /** Apply synchronously instead of returning QUEUED. */
        public Boolean skipQueue() {
            return (Boolean) get("skip_queue");
        }

        public RecordTransaction skipQueue(Boolean value) {
            set("skip_queue", value);
            return this;
        }

        public Boolean atomic() {
            return (Boolean) get("atomic");
        }

        public RecordTransaction atomic(Boolean value) {
            set("atomic", value);
            return this;
        }

        public Boolean dryRun() {
            return (Boolean) get("dry_run");
        }

        public RecordTransaction dryRun(Boolean value) {
            set("dry_run", value);
            return this;
        }

        public String description() {
            return textOf(get("description"));
        }

        public RecordTransaction description(String value) {
            set("description", value);
            return this;
        }

        public OffsetDateTime scheduledFor() {
            return time(get("scheduled_for"));
        }

        public RecordTransaction scheduledFor(OffsetDateTime value) {
            set("scheduled_for", value);
            return this;
        }

        public OffsetDateTime inflightExpiryDate() {
            return time(get("inflight_expiry_date"));
        }

        public RecordTransaction inflightExpiryDate(OffsetDateTime value) {
            set("inflight_expiry_date", value);
            return this;
        }

        public OffsetDateTime inflightCommitDate() {
            return time(get("inflight_commit_date"));
        }

        public RecordTransaction inflightCommitDate(OffsetDateTime value) {
            set("inflight_commit_date", value);
            return this;
        }

        public OffsetDateTime effectiveDate() {
            return time(get("effective_date"));
        }

        public RecordTransaction effectiveDate(OffsetDateTime value) {
            set("effective_date", value);
            return this;
        }

        public Map<String, Object> metaData() {
            return objectOf(get("meta_data"));
        }

        public RecordTransaction metaData(Map<String, Object> value) {
            set("meta_data", value);
            return this;
        }
    }

    public static final class BulkTransactionRequest extends Item {
        public BulkTransactionRequest() {}

        BulkTransactionRequest(Map<String, Object> fields) {
            super(fields);
        }

        public List<RecordTransaction> transactions() {
            return listed(get("transactions"), x -> made(x, RecordTransaction::new));
        }

        public BulkTransactionRequest transactions(List<RecordTransaction> value) {
            set("transactions", value);
            return this;
        }

        public Boolean inflight() {
            return (Boolean) get("inflight");
        }

        public BulkTransactionRequest inflight(Boolean value) {
            set("inflight", value);
            return this;
        }

        public Boolean atomic() {
            return (Boolean) get("atomic");
        }

        public BulkTransactionRequest atomic(Boolean value) {
            set("atomic", value);
            return this;
        }

        public Boolean runAsync() {
            return (Boolean) get("run_async");
        }

        public BulkTransactionRequest runAsync(Boolean value) {
            set("run_async", value);
            return this;
        }

        public Boolean skipQueue() {
            return (Boolean) get("skip_queue");
        }

        public BulkTransactionRequest skipQueue(Boolean value) {
            set("skip_queue", value);
            return this;
        }

        public Boolean dryRun() {
            return (Boolean) get("dry_run");
        }

        public BulkTransactionRequest dryRun(Boolean value) {
            set("dry_run", value);
            return this;
        }
    }

    public static final class BulkTransactionResult extends Item {
        public BulkTransactionResult() {}

        BulkTransactionResult(Map<String, Object> fields) {
            super(fields);
        }

        public String batchId() {
            return textOf(get("batch_id"));
        }

        public BulkTransactionResult batchId(String value) {
            set("batch_id", value);
            return this;
        }

        public String status() {
            return textOf(get("status"));
        }

        public BulkTransactionResult status(String value) {
            set("status", value);
            return this;
        }

        public Long transactionCount() {
            return whole(get("transaction_count"));
        }

        public BulkTransactionResult transactionCount(Long value) {
            set("transaction_count", value);
            return this;
        }

        public String error() {
            return textOf(get("error"));
        }

        public BulkTransactionResult error(String value) {
            set("error", value);
            return this;
        }
    }

    public static final class InflightUpdate extends Item {
        public InflightUpdate() {}

        InflightUpdate(Map<String, Object> fields) {
            super(fields);
        }

        /** One of commit, void. */
        public String status() {
            return textOf(get("status"));
        }

        public InflightUpdate status(String value) {
            set("status", value);
            return this;
        }

        public BigDecimal amount() {
            return number(get("amount"));
        }

        public InflightUpdate amount(BigDecimal value) {
            set("amount", value);
            return this;
        }

        public Long preciseAmount() {
            return whole(get("precise_amount"));
        }

        public InflightUpdate preciseAmount(Long value) {
            set("precise_amount", value);
            return this;
        }

        public Boolean skipQueue() {
            return (Boolean) get("skip_queue");
        }

        public InflightUpdate skipQueue(Boolean value) {
            set("skip_queue", value);
            return this;
        }

        public String reference() {
            return textOf(get("reference"));
        }

        public InflightUpdate reference(String value) {
            set("reference", value);
            return this;
        }

        public Boolean dryRun() {
            return (Boolean) get("dry_run");
        }

        public InflightUpdate dryRun(Boolean value) {
            set("dry_run", value);
            return this;
        }
    }

    public static final class BulkInflightCommitItem extends Item {
        public BulkInflightCommitItem() {}

        BulkInflightCommitItem(Map<String, Object> fields) {
            super(fields);
        }

        public String transactionId() {
            return textOf(get("transaction_id"));
        }

        public BulkInflightCommitItem transactionId(String value) {
            set("transaction_id", value);
            return this;
        }

        public BigDecimal amount() {
            return number(get("amount"));
        }

        public BulkInflightCommitItem amount(BigDecimal value) {
            set("amount", value);
            return this;
        }

        public Long preciseAmount() {
            return whole(get("precise_amount"));
        }

        public BulkInflightCommitItem preciseAmount(Long value) {
            set("precise_amount", value);
            return this;
        }
    }

    public static final class BulkInflightCommitRequest extends Item {
        public BulkInflightCommitRequest() {}

        BulkInflightCommitRequest(Map<String, Object> fields) {
            super(fields);
        }

        public List<BulkInflightCommitItem> transactions() {
            return listed(get("transactions"), x -> made(x, BulkInflightCommitItem::new));
        }

        public BulkInflightCommitRequest transactions(List<BulkInflightCommitItem> value) {
            set("transactions", value);
            return this;
        }

        public Boolean skipQueue() {
            return (Boolean) get("skip_queue");
        }

        public BulkInflightCommitRequest skipQueue(Boolean value) {
            set("skip_queue", value);
            return this;
        }

        public Boolean dryRun() {
            return (Boolean) get("dry_run");
        }

        public BulkInflightCommitRequest dryRun(Boolean value) {
            set("dry_run", value);
            return this;
        }
    }

    public static final class BulkInflightVoidRequest extends Item {
        public BulkInflightVoidRequest() {}

        BulkInflightVoidRequest(Map<String, Object> fields) {
            super(fields);
        }

        public List<String> transactionIds() {
            return listed(get("transaction_ids"), x -> textOf(x));
        }

        public BulkInflightVoidRequest transactionIds(List<String> value) {
            set("transaction_ids", value);
            return this;
        }

        public Boolean skipQueue() {
            return (Boolean) get("skip_queue");
        }

        public BulkInflightVoidRequest skipQueue(Boolean value) {
            set("skip_queue", value);
            return this;
        }

        public Boolean dryRun() {
            return (Boolean) get("dry_run");
        }

        public BulkInflightVoidRequest dryRun(Boolean value) {
            set("dry_run", value);
            return this;
        }
    }

    public static final class WorkflowNode extends Item {
        public WorkflowNode() {}

        WorkflowNode(Map<String, Object> fields) {
            super(fields);
        }

        public String id() {
            return textOf(get("id"));
        }

        public WorkflowNode id(String value) {
            set("id", value);
            return this;
        }

        /** One of trigger, action, condition, parallel, delay. */
        public String type() {
            return textOf(get("type"));
        }

        public WorkflowNode type(String value) {
            set("type", value);
            return this;
        }

        public String name() {
            return textOf(get("name"));
        }

        public WorkflowNode name(String value) {
            set("name", value);
            return this;
        }

        /** Registered activity name for action nodes. */
        public String activity() {
            return textOf(get("activity"));
        }

        public WorkflowNode activity(String value) {
            set("activity", value);
            return this;
        }

        /** Activity that undoes this node; absent means irreversible. */
        public String compensate() {
            return textOf(get("compensate"));
        }

        public WorkflowNode compensate(String value) {
            set("compensate", value);
            return this;
        }

        /** Comparison such as key == value. */
        public String condition() {
            return textOf(get("condition"));
        }

        public WorkflowNode condition(String value) {
            set("condition", value);
            return this;
        }

        /** Nanoseconds, for delay nodes. */
        public Long duration() {
            return whole(get("duration"));
        }

        public WorkflowNode duration(Long value) {
            set("duration", value);
            return this;
        }

        public Map<String, Object> retry() {
            return objectOf(get("retry"));
        }

        public WorkflowNode retry(Map<String, Object> value) {
            set("retry", value);
            return this;
        }

        public Map<String, Object> config() {
            return objectOf(get("config"));
        }

        public WorkflowNode config(Map<String, Object> value) {
            set("config", value);
            return this;
        }

        public Map<String, Object> position() {
            return objectOf(get("position"));
        }

        public WorkflowNode position(Map<String, Object> value) {
            set("position", value);
            return this;
        }
    }

    public static final class WorkflowEdge extends Item {
        public WorkflowEdge() {}

        WorkflowEdge(Map<String, Object> fields) {
            super(fields);
        }

        public String from() {
            return textOf(get("from"));
        }

        public WorkflowEdge from(String value) {
            set("from", value);
            return this;
        }

        public String to() {
            return textOf(get("to"));
        }

        public WorkflowEdge to(String value) {
            set("to", value);
            return this;
        }

        public String condition() {
            return textOf(get("condition"));
        }

        public WorkflowEdge condition(String value) {
            set("condition", value);
            return this;
        }

        public String label() {
            return textOf(get("label"));
        }

        public WorkflowEdge label(String value) {
            set("label", value);
            return this;
        }
    }

    public static final class WorkflowDefinition extends Item {
        public WorkflowDefinition() {}

        WorkflowDefinition(Map<String, Object> fields) {
            super(fields);
        }

        public String workflowId() {
            return textOf(get("workflow_id"));
        }

        public WorkflowDefinition workflowId(String value) {
            set("workflow_id", value);
            return this;
        }

        public String name() {
            return textOf(get("name"));
        }

        public WorkflowDefinition name(String value) {
            set("name", value);
            return this;
        }

        public Long version() {
            return whole(get("version"));
        }

        public WorkflowDefinition version(Long value) {
            set("version", value);
            return this;
        }

        /** One of draft, active, archived. */
        public String status() {
            return textOf(get("status"));
        }

        public WorkflowDefinition status(String value) {
            set("status", value);
            return this;
        }

        public List<WorkflowNode> nodes() {
            return listed(get("nodes"), x -> made(x, WorkflowNode::new));
        }

        public WorkflowDefinition nodes(List<WorkflowNode> value) {
            set("nodes", value);
            return this;
        }

        public List<WorkflowEdge> edges() {
            return listed(get("edges"), x -> made(x, WorkflowEdge::new));
        }

        public WorkflowDefinition edges(List<WorkflowEdge> value) {
            set("edges", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public WorkflowDefinition createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }
    }

    public static final class CreateWorkflow extends Item {
        public CreateWorkflow() {}

        CreateWorkflow(Map<String, Object> fields) {
            super(fields);
        }

        public String name() {
            return textOf(get("name"));
        }

        public CreateWorkflow name(String value) {
            set("name", value);
            return this;
        }

        public List<WorkflowNode> nodes() {
            return listed(get("nodes"), x -> made(x, WorkflowNode::new));
        }

        public CreateWorkflow nodes(List<WorkflowNode> value) {
            set("nodes", value);
            return this;
        }

        public List<WorkflowEdge> edges() {
            return listed(get("edges"), x -> made(x, WorkflowEdge::new));
        }

        public CreateWorkflow edges(List<WorkflowEdge> value) {
            set("edges", value);
            return this;
        }
    }

    public static final class UpdateWorkflow extends Item {
        public UpdateWorkflow() {}

        UpdateWorkflow(Map<String, Object> fields) {
            super(fields);
        }

        public String name() {
            return textOf(get("name"));
        }

        public UpdateWorkflow name(String value) {
            set("name", value);
            return this;
        }

        public List<WorkflowNode> nodes() {
            return listed(get("nodes"), x -> made(x, WorkflowNode::new));
        }

        public UpdateWorkflow nodes(List<WorkflowNode> value) {
            set("nodes", value);
            return this;
        }

        public List<WorkflowEdge> edges() {
            return listed(get("edges"), x -> made(x, WorkflowEdge::new));
        }

        public UpdateWorkflow edges(List<WorkflowEdge> value) {
            set("edges", value);
            return this;
        }
    }

    public static final class StartWorkflowRun extends Item {
        public StartWorkflowRun() {}

        StartWorkflowRun(Map<String, Object> fields) {
            super(fields);
        }

        public Map<String, Object> input() {
            return objectOf(get("input"));
        }

        public StartWorkflowRun input(Map<String, Object> value) {
            set("input", value);
            return this;
        }

        /** async is the default. One of inline, async. */
        public String execute() {
            return textOf(get("execute"));
        }

        public StartWorkflowRun execute(String value) {
            set("execute", value);
            return this;
        }
    }

    public static final class WorkflowRun extends Item {
        public WorkflowRun() {}

        WorkflowRun(Map<String, Object> fields) {
            super(fields);
        }

        public String runId() {
            return textOf(get("run_id"));
        }

        public WorkflowRun runId(String value) {
            set("run_id", value);
            return this;
        }

        public String workflowId() {
            return textOf(get("workflow_id"));
        }

        public WorkflowRun workflowId(String value) {
            set("workflow_id", value);
            return this;
        }

        public Long version() {
            return whole(get("version"));
        }

        public WorkflowRun version(Long value) {
            set("version", value);
            return this;
        }

        /** One of pending, running, completed, failed, compensating, compensated, cancelled. */
        public String status() {
            return textOf(get("status"));
        }

        public WorkflowRun status(String value) {
            set("status", value);
            return this;
        }

        public String currentNode() {
            return textOf(get("current_node"));
        }

        public WorkflowRun currentNode(String value) {
            set("current_node", value);
            return this;
        }

        public String error() {
            return textOf(get("error"));
        }

        public WorkflowRun error(String value) {
            set("error", value);
            return this;
        }

        public Map<String, Object> input() {
            return objectOf(get("input"));
        }

        public WorkflowRun input(Map<String, Object> value) {
            set("input", value);
            return this;
        }

        public Map<String, Object> context() {
            return objectOf(get("context"));
        }

        public WorkflowRun context(Map<String, Object> value) {
            set("context", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public WorkflowRun createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }

        public OffsetDateTime finishedAt() {
            return time(get("finished_at"));
        }

        public WorkflowRun finishedAt(OffsetDateTime value) {
            set("finished_at", value);
            return this;
        }
    }

    public static final class WorkflowStep extends Item {
        public WorkflowStep() {}

        WorkflowStep(Map<String, Object> fields) {
            super(fields);
        }

        public String nodeId() {
            return textOf(get("node_id"));
        }

        public WorkflowStep nodeId(String value) {
            set("node_id", value);
            return this;
        }

        public Long attempt() {
            return whole(get("attempt"));
        }

        public WorkflowStep attempt(Long value) {
            set("attempt", value);
            return this;
        }

        /** One of running, succeeded, failed, compensated. */
        public String status() {
            return textOf(get("status"));
        }

        public WorkflowStep status(String value) {
            set("status", value);
            return this;
        }

        public Map<String, Object> output() {
            return objectOf(get("output"));
        }

        public WorkflowStep output(Map<String, Object> value) {
            set("output", value);
            return this;
        }

        public String error() {
            return textOf(get("error"));
        }

        public WorkflowStep error(String value) {
            set("error", value);
            return this;
        }

        public String idempotencyKey() {
            return textOf(get("idempotency_key"));
        }

        public WorkflowStep idempotencyKey(String value) {
            set("idempotency_key", value);
            return this;
        }

        public OffsetDateTime startedAt() {
            return time(get("started_at"));
        }

        public WorkflowStep startedAt(OffsetDateTime value) {
            set("started_at", value);
            return this;
        }

        public OffsetDateTime finishedAt() {
            return time(get("finished_at"));
        }

        public WorkflowStep finishedAt(OffsetDateTime value) {
            set("finished_at", value);
            return this;
        }
    }

    public static final class Identity extends Item {
        public Identity() {}

        Identity(Map<String, Object> fields) {
            super(fields);
        }

        public String identityId() {
            return textOf(get("identity_id"));
        }

        public Identity identityId(String value) {
            set("identity_id", value);
            return this;
        }

        public String identityType() {
            return textOf(get("identity_type"));
        }

        public Identity identityType(String value) {
            set("identity_type", value);
            return this;
        }

        public String firstName() {
            return textOf(get("first_name"));
        }

        public Identity firstName(String value) {
            set("first_name", value);
            return this;
        }

        public String lastName() {
            return textOf(get("last_name"));
        }

        public Identity lastName(String value) {
            set("last_name", value);
            return this;
        }

        public String otherNames() {
            return textOf(get("other_names"));
        }

        public Identity otherNames(String value) {
            set("other_names", value);
            return this;
        }

        public String gender() {
            return textOf(get("gender"));
        }

        public Identity gender(String value) {
            set("gender", value);
            return this;
        }

        public OffsetDateTime dob() {
            return time(get("dob"));
        }

        public Identity dob(OffsetDateTime value) {
            set("dob", value);
            return this;
        }

        public String emailAddress() {
            return textOf(get("email_address"));
        }

        public Identity emailAddress(String value) {
            set("email_address", value);
            return this;
        }

        public String phoneNumber() {
            return textOf(get("phone_number"));
        }

        public Identity phoneNumber(String value) {
            set("phone_number", value);
            return this;
        }

        public String nationality() {
            return textOf(get("nationality"));
        }

        public Identity nationality(String value) {
            set("nationality", value);
            return this;
        }

        public String organizationName() {
            return textOf(get("organization_name"));
        }

        public Identity organizationName(String value) {
            set("organization_name", value);
            return this;
        }

        public String category() {
            return textOf(get("category"));
        }

        public Identity category(String value) {
            set("category", value);
            return this;
        }

        public String street() {
            return textOf(get("street"));
        }

        public Identity street(String value) {
            set("street", value);
            return this;
        }

        public String country() {
            return textOf(get("country"));
        }

        public Identity country(String value) {
            set("country", value);
            return this;
        }

        public String state() {
            return textOf(get("state"));
        }

        public Identity state(String value) {
            set("state", value);
            return this;
        }

        public String postCode() {
            return textOf(get("post_code"));
        }

        public Identity postCode(String value) {
            set("post_code", value);
            return this;
        }

        public String city() {
            return textOf(get("city"));
        }

        public Identity city(String value) {
            set("city", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public Identity createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }

        public Map<String, Object> metaData() {
            return objectOf(get("meta_data"));
        }

        public Identity metaData(Map<String, Object> value) {
            set("meta_data", value);
            return this;
        }
    }

    public static final class CreateIdentity extends Item {
        public CreateIdentity() {}

        CreateIdentity(Map<String, Object> fields) {
            super(fields);
        }

        public String identityType() {
            return textOf(get("identity_type"));
        }

        public CreateIdentity identityType(String value) {
            set("identity_type", value);
            return this;
        }

        public String firstName() {
            return textOf(get("first_name"));
        }

        public CreateIdentity firstName(String value) {
            set("first_name", value);
            return this;
        }

        public String lastName() {
            return textOf(get("last_name"));
        }

        public CreateIdentity lastName(String value) {
            set("last_name", value);
            return this;
        }

        public String otherNames() {
            return textOf(get("other_names"));
        }

        public CreateIdentity otherNames(String value) {
            set("other_names", value);
            return this;
        }

        public String gender() {
            return textOf(get("gender"));
        }

        public CreateIdentity gender(String value) {
            set("gender", value);
            return this;
        }

        public OffsetDateTime dob() {
            return time(get("dob"));
        }

        public CreateIdentity dob(OffsetDateTime value) {
            set("dob", value);
            return this;
        }

        public String emailAddress() {
            return textOf(get("email_address"));
        }

        public CreateIdentity emailAddress(String value) {
            set("email_address", value);
            return this;
        }

        public String phoneNumber() {
            return textOf(get("phone_number"));
        }

        public CreateIdentity phoneNumber(String value) {
            set("phone_number", value);
            return this;
        }

        public String nationality() {
            return textOf(get("nationality"));
        }

        public CreateIdentity nationality(String value) {
            set("nationality", value);
            return this;
        }

        public String organizationName() {
            return textOf(get("organization_name"));
        }

        public CreateIdentity organizationName(String value) {
            set("organization_name", value);
            return this;
        }

        public String category() {
            return textOf(get("category"));
        }

        public CreateIdentity category(String value) {
            set("category", value);
            return this;
        }

        public String street() {
            return textOf(get("street"));
        }

        public CreateIdentity street(String value) {
            set("street", value);
            return this;
        }

        public String country() {
            return textOf(get("country"));
        }

        public CreateIdentity country(String value) {
            set("country", value);
            return this;
        }

        public String state() {
            return textOf(get("state"));
        }

        public CreateIdentity state(String value) {
            set("state", value);
            return this;
        }

        public String postCode() {
            return textOf(get("post_code"));
        }

        public CreateIdentity postCode(String value) {
            set("post_code", value);
            return this;
        }

        public String city() {
            return textOf(get("city"));
        }

        public CreateIdentity city(String value) {
            set("city", value);
            return this;
        }

        public Map<String, Object> metaData() {
            return objectOf(get("meta_data"));
        }

        public CreateIdentity metaData(Map<String, Object> value) {
            set("meta_data", value);
            return this;
        }
    }

    public static final class TokenizeRequest extends Item {
        public TokenizeRequest() {}

        TokenizeRequest(Map<String, Object> fields) {
            super(fields);
        }

        public List<String> fields() {
            return listed(get("fields"), x -> textOf(x));
        }

        public TokenizeRequest fields(List<String> value) {
            set("fields", value);
            return this;
        }
    }

    public static final class DetokenizeRequest extends Item {
        public DetokenizeRequest() {}

        DetokenizeRequest(Map<String, Object> fields) {
            super(fields);
        }

        public List<String> fields() {
            return listed(get("fields"), x -> textOf(x));
        }

        public DetokenizeRequest fields(List<String> value) {
            set("fields", value);
            return this;
        }
    }

    public static final class Account extends Item {
        public Account() {}

        Account(Map<String, Object> fields) {
            super(fields);
        }

        public String accountId() {
            return textOf(get("account_id"));
        }

        public Account accountId(String value) {
            set("account_id", value);
            return this;
        }

        public String bankName() {
            return textOf(get("bank_name"));
        }

        public Account bankName(String value) {
            set("bank_name", value);
            return this;
        }

        public String number() {
            return textOf(get("number"));
        }

        public Account number(String value) {
            set("number", value);
            return this;
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public Account currency(String value) {
            set("currency", value);
            return this;
        }

        public String identityId() {
            return textOf(get("identity_id"));
        }

        public Account identityId(String value) {
            set("identity_id", value);
            return this;
        }

        public String ledgerId() {
            return textOf(get("ledger_id"));
        }

        public Account ledgerId(String value) {
            set("ledger_id", value);
            return this;
        }

        public String balanceId() {
            return textOf(get("balance_id"));
        }

        public Account balanceId(String value) {
            set("balance_id", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public Account createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }

        public Map<String, Object> metaData() {
            return objectOf(get("meta_data"));
        }

        public Account metaData(Map<String, Object> value) {
            set("meta_data", value);
            return this;
        }
    }

    public static final class CreateAccount extends Item {
        public CreateAccount() {}

        CreateAccount(Map<String, Object> fields) {
            super(fields);
        }

        public String bankName() {
            return textOf(get("bank_name"));
        }

        public CreateAccount bankName(String value) {
            set("bank_name", value);
            return this;
        }

        public String number() {
            return textOf(get("number"));
        }

        public CreateAccount number(String value) {
            set("number", value);
            return this;
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public CreateAccount currency(String value) {
            set("currency", value);
            return this;
        }

        public String identityId() {
            return textOf(get("identity_id"));
        }

        public CreateAccount identityId(String value) {
            set("identity_id", value);
            return this;
        }

        public String ledgerId() {
            return textOf(get("ledger_id"));
        }

        public CreateAccount ledgerId(String value) {
            set("ledger_id", value);
            return this;
        }

        public String balanceId() {
            return textOf(get("balance_id"));
        }

        public CreateAccount balanceId(String value) {
            set("balance_id", value);
            return this;
        }

        public Map<String, Object> metaData() {
            return objectOf(get("meta_data"));
        }

        public CreateAccount metaData(Map<String, Object> value) {
            set("meta_data", value);
            return this;
        }
    }

    public static final class BalanceMonitor extends Item {
        public BalanceMonitor() {}

        BalanceMonitor(Map<String, Object> fields) {
            super(fields);
        }

        public String monitorId() {
            return textOf(get("monitor_id"));
        }

        public BalanceMonitor monitorId(String value) {
            set("monitor_id", value);
            return this;
        }

        public String balanceId() {
            return textOf(get("balance_id"));
        }

        public BalanceMonitor balanceId(String value) {
            set("balance_id", value);
            return this;
        }

        public String description() {
            return textOf(get("description"));
        }

        public BalanceMonitor description(String value) {
            set("description", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public BalanceMonitor createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }

        public MonitorCondition condition() {
            return made(get("condition"), MonitorCondition::new);
        }

        public BalanceMonitor condition(MonitorCondition value) {
            set("condition", value);
            return this;
        }

        public String trigger() {
            return textOf(get("trigger"));
        }

        public BalanceMonitor trigger(String value) {
            set("trigger", value);
            return this;
        }

        public Boolean conditionState() {
            return (Boolean) get("condition_state");
        }

        public BalanceMonitor conditionState(Boolean value) {
            set("condition_state", value);
            return this;
        }
    }

    public static final class MonitorCondition extends Item {
        public MonitorCondition() {}

        MonitorCondition(Map<String, Object> fields) {
            super(fields);
        }

        public Long precision() {
            return whole(get("precision"));
        }

        public MonitorCondition precision(Long value) {
            set("precision", value);
            return this;
        }

        public String field() {
            return textOf(get("field"));
        }

        public MonitorCondition field(String value) {
            set("field", value);
            return this;
        }

        /** One of &gt;, &lt;, &gt;=, &lt;=, =, !=, ==. */
        public String operator() {
            return textOf(get("operator"));
        }

        public MonitorCondition operator(String value) {
            set("operator", value);
            return this;
        }

        public BigDecimal value() {
            return number(get("value"));
        }

        public MonitorCondition value(BigDecimal value) {
            set("value", value);
            return this;
        }

        public Long preciseValue() {
            return whole(get("precise_value"));
        }

        public MonitorCondition preciseValue(Long value) {
            set("precise_value", value);
            return this;
        }
    }

    public static final class CreateBalanceMonitor extends Item {
        public CreateBalanceMonitor() {}

        CreateBalanceMonitor(Map<String, Object> fields) {
            super(fields);
        }

        public String balanceId() {
            return textOf(get("balance_id"));
        }

        public CreateBalanceMonitor balanceId(String value) {
            set("balance_id", value);
            return this;
        }

        public MonitorCondition condition() {
            return made(get("condition"), MonitorCondition::new);
        }

        public CreateBalanceMonitor condition(MonitorCondition value) {
            set("condition", value);
            return this;
        }

        public String callBackUrl() {
            return textOf(get("call_back_url"));
        }

        public CreateBalanceMonitor callBackUrl(String value) {
            set("call_back_url", value);
            return this;
        }

        public String description() {
            return textOf(get("description"));
        }

        public CreateBalanceMonitor description(String value) {
            set("description", value);
            return this;
        }

        public String trigger() {
            return textOf(get("trigger"));
        }

        public CreateBalanceMonitor trigger(String value) {
            set("trigger", value);
            return this;
        }
    }

    public static final class APIKey extends Item {
        public APIKey() {}

        APIKey(Map<String, Object> fields) {
            super(fields);
        }

        public String apiKeyId() {
            return textOf(get("api_key_id"));
        }

        public APIKey apiKeyId(String value) {
            set("api_key_id", value);
            return this;
        }

        public String name() {
            return textOf(get("name"));
        }

        public APIKey name(String value) {
            set("name", value);
            return this;
        }

        public String owner() {
            return textOf(get("owner"));
        }

        public APIKey owner(String value) {
            set("owner", value);
            return this;
        }

        public List<String> scopes() {
            return listed(get("scopes"), x -> textOf(x));
        }

        public APIKey scopes(List<String> value) {
            set("scopes", value);
            return this;
        }

        public OffsetDateTime expiresAt() {
            return time(get("expires_at"));
        }

        public APIKey expiresAt(OffsetDateTime value) {
            set("expires_at", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public APIKey createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }

        public OffsetDateTime lastUsedAt() {
            return time(get("last_used_at"));
        }

        public APIKey lastUsedAt(OffsetDateTime value) {
            set("last_used_at", value);
            return this;
        }
    }

    public static final class CreateAPIKeyRequest extends Item {
        public CreateAPIKeyRequest() {}

        CreateAPIKeyRequest(Map<String, Object> fields) {
            super(fields);
        }

        /** Cannot start with `console:`, which marks people signed in to the console. */
        public String name() {
            return textOf(get("name"));
        }

        public CreateAPIKeyRequest name(String value) {
            set("name", value);
            return this;
        }

        public List<String> scopes() {
            return listed(get("scopes"), x -> textOf(x));
        }

        public CreateAPIKeyRequest scopes(List<String> value) {
            set("scopes", value);
            return this;
        }

        public String owner() {
            return textOf(get("owner"));
        }

        public CreateAPIKeyRequest owner(String value) {
            set("owner", value);
            return this;
        }

        public OffsetDateTime expiresAt() {
            return time(get("expires_at"));
        }

        public CreateAPIKeyRequest expiresAt(OffsetDateTime value) {
            set("expires_at", value);
            return this;
        }
    }

    public static final class Hook extends Item {
        public Hook() {}

        Hook(Map<String, Object> fields) {
            super(fields);
        }

        public String id() {
            return textOf(get("id"));
        }

        public Hook id(String value) {
            set("id", value);
            return this;
        }

        public String name() {
            return textOf(get("name"));
        }

        public Hook name(String value) {
            set("name", value);
            return this;
        }

        /** Must be a public http(s) host; private addresses are refused. */
        public String url() {
            return textOf(get("url"));
        }

        public Hook url(String value) {
            set("url", value);
            return this;
        }

        /** One of PRE_TRANSACTION, POST_TRANSACTION. */
        public String type() {
            return textOf(get("type"));
        }

        public Hook type(String value) {
            set("type", value);
            return this;
        }

        public Boolean active() {
            return (Boolean) get("active");
        }

        public Hook active(Boolean value) {
            set("active", value);
            return this;
        }

        /** Seconds. */
        public Long timeout() {
            return whole(get("timeout"));
        }

        public Hook timeout(Long value) {
            set("timeout", value);
            return this;
        }

        public Long retryCount() {
            return whole(get("retry_count"));
        }

        public Hook retryCount(Long value) {
            set("retry_count", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public Hook createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }

        public OffsetDateTime lastRun() {
            return time(get("last_run"));
        }

        public Hook lastRun(OffsetDateTime value) {
            set("last_run", value);
            return this;
        }

        public Boolean lastSuccess() {
            return (Boolean) get("last_success");
        }

        public Hook lastSuccess(Boolean value) {
            set("last_success", value);
            return this;
        }
    }

    public static final class SourceConfig extends Item {
        public SourceConfig() {}

        SourceConfig(Map<String, Object> fields) {
            super(fields);
        }

        public String url() {
            return textOf(get("url"));
        }

        public SourceConfig url(String value) {
            set("url", value);
            return this;
        }

        public String method() {
            return textOf(get("method"));
        }

        public SourceConfig method(String value) {
            set("method", value);
            return this;
        }

        /** Secret values are redacted on read. */
        public Map<String, Object> headers() {
            return objectOf(get("headers"));
        }

        public SourceConfig headers(Map<String, Object> value) {
            set("headers", value);
            return this;
        }

        public String recordsPath() {
            return textOf(get("records_path"));
        }

        public SourceConfig recordsPath(String value) {
            set("records_path", value);
            return this;
        }

        public Map<String, Object> fieldMap() {
            return objectOf(get("field_map"));
        }

        public SourceConfig fieldMap(Map<String, Object> value) {
            set("field_map", value);
            return this;
        }

        /** How amounts are written. Use minor for an integer in cents, where 1050 is 10.50. One of plain, br, us, minor. */
        public String amountFormat() {
            return textOf(get("amount_format"));
        }

        public SourceConfig amountFormat(String value) {
            set("amount_format", value);
            return this;
        }

        /** Values of the direction field that mean money out, for an API that sends every amount positive. */
        public List<String> outgoing() {
            return listed(get("outgoing"), x -> textOf(x));
        }

        public SourceConfig outgoing(List<String> value) {
            set("outgoing", value);
            return this;
        }

        public SourcePages pages() {
            return made(get("pages"), SourcePages::new);
        }

        public SourceConfig pages(SourcePages value) {
            set("pages", value);
            return this;
        }

        public SourcePeriod period() {
            return made(get("period"), SourcePeriod::new);
        }

        public SourceConfig period(SourcePeriod value) {
            set("period", value);
            return this;
        }

        public Long timeoutSec() {
            return whole(get("timeout_sec"));
        }

        public SourceConfig timeoutSec(Long value) {
            set("timeout_sec", value);
            return this;
        }

        /** How many days back each pull asks for. */
        public Long windowDays() {
            return whole(get("window_days"));
        }

        public SourceConfig windowDays(Long value) {
            set("window_days", value);
            return this;
        }

        /** Required for kind http; every hop is checked. */
        public List<String> allowedHosts() {
            return listed(get("allowed_hosts"), x -> textOf(x));
        }

        public SourceConfig allowedHosts(List<String> value) {
            set("allowed_hosts", value);
            return this;
        }

        /** The balance of your ledger that is this account at the bank, by its id or a name like {@literal @}banco. The statement is then compared with what entered and left it, and no sales need to be imported. */
        public String balanceId() {
            return textOf(get("balance_id"));
        }

        public SourceConfig balanceId(String value) {
            set("balance_id", value);
            return this;
        }
    }

    public static final class SourcePages extends Item {
        public SourcePages() {}

        SourcePages(Map<String, Object> fields) {
            super(fields);
        }

        /** One of page, offset, cursor, last_id, link. */
        public String by() {
            return textOf(get("by"));
        }

        public SourcePages by(String value) {
            set("by", value);
            return this;
        }

        /** The query parameter that changes. Not used by link. */
        public String param() {
            return textOf(get("param"));
        }

        public SourcePages param(String value) {
            set("param", value);
            return this;
        }

        /** The number of the first page. 1 when it is not said. */
        public Long start() {
            return whole(get("start"));
        }

        public SourcePages start(Long value) {
            set("start", value);
            return this;
        }

        public String sizeParam() {
            return textOf(get("size_param"));
        }

        public SourcePages sizeParam(String value) {
            set("size_param", value);
            return this;
        }

        public Long size() {
            return whole(get("size"));
        }

        public SourcePages size(Long value) {
            set("size", value);
            return this;
        }

        /** Path of the next cursor or link in the answer, or of the identifier in the last record. A link without it is read from the Link header. */
        public String next() {
            return textOf(get("next"));
        }

        public SourcePages next(String value) {
            set("next", value);
            return this;
        }
    }

    public static final class SourcePeriod extends Item {
        public SourcePeriod() {}

        SourcePeriod(Map<String, Object> fields) {
            super(fields);
        }

        public String from() {
            return textOf(get("from"));
        }

        public SourcePeriod from(String value) {
            set("from", value);
            return this;
        }

        public String to() {
            return textOf(get("to"));
        }

        public SourcePeriod to(String value) {
            set("to", value);
            return this;
        }

        /** One of date, br, datetime, unix, unix_ms. */
        public String format() {
            return textOf(get("format"));
        }

        public SourcePeriod format(String value) {
            set("format", value);
            return this;
        }
    }

    public static final class SourcePreviewRequest extends Item {
        public SourcePreviewRequest() {}

        SourcePreviewRequest(Map<String, Object> fields) {
            super(fields);
        }

        /** Uses the credential already stored for the headers sent masked. */
        public String sourceId() {
            return textOf(get("source_id"));
        }

        public SourcePreviewRequest sourceId(String value) {
            set("source_id", value);
            return this;
        }

        public SourceConfig config() {
            return made(get("config"), SourceConfig::new);
        }

        public SourcePreviewRequest config(SourceConfig value) {
            set("config", value);
            return this;
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public SourcePreviewRequest currency(String value) {
            set("currency", value);
            return this;
        }

        public Long precision() {
            return whole(get("precision"));
        }

        public SourcePreviewRequest precision(Long value) {
            set("precision", value);
            return this;
        }

        /** Suggest what the configuration does not say. */
        public Boolean detect() {
            return (Boolean) get("detect");
        }

        public SourcePreviewRequest detect(Boolean value) {
            set("detect", value);
            return this;
        }
    }

    public static final class SourcePreview extends Item {
        public SourcePreview() {}

        SourcePreview(Map<String, Object> fields) {
            super(fields);
        }

        public SourceConfig config() {
            return made(get("config"), SourceConfig::new);
        }

        public SourcePreview config(SourceConfig value) {
            set("config", value);
            return this;
        }

        public List<PreviewList> lists() {
            return listed(get("lists"), x -> made(x, PreviewList::new));
        }

        public SourcePreview lists(List<PreviewList> value) {
            set("lists", value);
            return this;
        }

        public List<PreviewField> fields() {
            return listed(get("fields"), x -> made(x, PreviewField::new));
        }

        public SourcePreview fields(List<PreviewField> value) {
            set("fields", value);
            return this;
        }

        /** Records in the first page. */
        public Long count() {
            return whole(get("count"));
        }

        public SourcePreview count(Long value) {
            set("count", value);
            return this;
        }

        public List<StatementLine> records() {
            return listed(get("records"), x -> made(x, StatementLine::new));
        }

        public SourcePreview records(List<StatementLine> value) {
            set("records", value);
            return this;
        }

        public Long rejectedCount() {
            return whole(get("rejected_count"));
        }

        public SourcePreview rejectedCount(Long value) {
            set("rejected_count", value);
            return this;
        }

        public List<RejectedLine> rejected() {
            return listed(get("rejected"), x -> made(x, RejectedLine::new));
        }

        public SourcePreview rejected(List<RejectedLine> value) {
            set("rejected", value);
            return this;
        }

        /** No amount has a decimal. Only a person can say whether they are cents. */
        public Boolean askCents() {
            return (Boolean) get("ask_cents");
        }

        public SourcePreview askCents(Boolean value) {
            set("ask_cents", value);
            return this;
        }

        /** Records nothing tells apart. Only one of each would be stored. */
        public Long repeatedIds() {
            return whole(get("repeated_ids"));
        }

        public SourcePreview repeatedIds(Long value) {
            set("repeated_ids", value);
            return this;
        }

        /** Records in the second page. */
        public Long secondPage() {
            return whole(get("second_page"));
        }

        public SourcePreview secondPage(Long value) {
            set("second_page", value);
            return this;
        }

        /** One of same, missing, refused. */
        public String secondPageProblem() {
            return textOf(get("second_page_problem"));
        }

        public SourcePreview secondPageProblem(String value) {
            set("second_page_problem", value);
            return this;
        }

        public Boolean mayHaveMore() {
            return (Boolean) get("may_have_more");
        }

        public SourcePreview mayHaveMore(Boolean value) {
            set("may_have_more", value);
            return this;
        }

        /** How many records the API says it has, when there are more than came. */
        public Long total() {
            return whole(get("total"));
        }

        public SourcePreview total(Long value) {
            set("total", value);
            return this;
        }
    }

    public static final class PreviewList extends Item {
        public PreviewList() {}

        PreviewList(Map<String, Object> fields) {
            super(fields);
        }

        public String path() {
            return textOf(get("path"));
        }

        public PreviewList path(String value) {
            set("path", value);
            return this;
        }

        public Long count() {
            return whole(get("count"));
        }

        public PreviewList count(Long value) {
            set("count", value);
            return this;
        }
    }

    public static final class PreviewField extends Item {
        public PreviewField() {}

        PreviewField(Map<String, Object> fields) {
            super(fields);
        }

        public String path() {
            return textOf(get("path"));
        }

        public PreviewField path(String value) {
            set("path", value);
            return this;
        }

        public String sample() {
            return textOf(get("sample"));
        }

        public PreviewField sample(String value) {
            set("sample", value);
            return this;
        }

        public List<String> values() {
            return listed(get("values"), x -> textOf(x));
        }

        public PreviewField values(List<String> value) {
            set("values", value);
            return this;
        }

        public Boolean repeats() {
            return (Boolean) get("repeats");
        }

        public PreviewField repeats(Boolean value) {
            set("repeats", value);
            return this;
        }
    }

    public static final class Source extends Item {
        public Source() {}

        Source(Map<String, Object> fields) {
            super(fields);
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public Source sourceId(String value) {
            set("source_id", value);
            return this;
        }

        public String name() {
            return textOf(get("name"));
        }

        public Source name(String value) {
            set("name", value);
            return this;
        }

        /** One of file, http, push, abacatepay, stripe, mercadopago, pagarme, asaas. */
        public String kind() {
            return textOf(get("kind"));
        }

        public Source kind(String value) {
            set("kind", value);
            return this;
        }

        public SourceConfig config() {
            return made(get("config"), SourceConfig::new);
        }

        public Source config(SourceConfig value) {
            set("config", value);
            return this;
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public Source currency(String value) {
            set("currency", value);
            return this;
        }

        public Long precision() {
            return whole(get("precision"));
        }

        public Source precision(Long value) {
            set("precision", value);
            return this;
        }

        public Boolean active() {
            return (Boolean) get("active");
        }

        public Source active(Boolean value) {
            set("active", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public Source createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }

        public OffsetDateTime updatedAt() {
            return time(get("updated_at"));
        }

        public Source updatedAt(OffsetDateTime value) {
            set("updated_at", value);
            return this;
        }
    }

    public static final class SourceRequest extends Item {
        public SourceRequest() {}

        SourceRequest(Map<String, Object> fields) {
            super(fields);
        }

        public String name() {
            return textOf(get("name"));
        }

        public SourceRequest name(String value) {
            set("name", value);
            return this;
        }

        /** One of file, http, push, abacatepay, stripe, mercadopago, pagarme, asaas. */
        public String kind() {
            return textOf(get("kind"));
        }

        public SourceRequest kind(String value) {
            set("kind", value);
            return this;
        }

        public SourceConfig config() {
            return made(get("config"), SourceConfig::new);
        }

        public SourceRequest config(SourceConfig value) {
            set("config", value);
            return this;
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public SourceRequest currency(String value) {
            set("currency", value);
            return this;
        }

        public Long precision() {
            return whole(get("precision"));
        }

        public SourceRequest precision(Long value) {
            set("precision", value);
            return this;
        }

        public Boolean active() {
            return (Boolean) get("active");
        }

        public SourceRequest active(Boolean value) {
            set("active", value);
            return this;
        }
    }

    public static final class ConnectProviderRequest extends Item {
        public ConnectProviderRequest() {}

        ConnectProviderRequest(Map<String, Object> fields) {
            super(fields);
        }

        /** Provider credential (API key, secret key or access token). It is probed before anything is stored. */
        public String token() {
            return textOf(get("token"));
        }

        public ConnectProviderRequest token(String value) {
            set("token", value);
            return this;
        }

        public String name() {
            return textOf(get("name"));
        }

        public ConnectProviderRequest name(String value) {
            set("name", value);
            return this;
        }

        /** Used by multi-currency connectors (Stripe, Mercado Pago); defaults to the provider's own currency. */
        public String currency() {
            return textOf(get("currency"));
        }

        public ConnectProviderRequest currency(String value) {
            set("currency", value);
            return this;
        }

        /** The balance of your ledger to compare with, by its id or a name like {@literal @}banco. */
        public String balanceId() {
            return textOf(get("balance_id"));
        }

        public ConnectProviderRequest balanceId(String value) {
            set("balance_id", value);
            return this;
        }
    }

    public static final class ConnectProviderResponse extends Item {
        public ConnectProviderResponse() {}

        ConnectProviderResponse(Map<String, Object> fields) {
            super(fields);
        }

        public Source source() {
            return made(get("source"), Source::new);
        }

        public ConnectProviderResponse source(Source value) {
            set("source", value);
            return this;
        }

        /** Summary of the first pull and match run; null when no ingest was started. */
        public Map<String, Object> firstPull() {
            return objectOf(get("first_pull"));
        }

        public ConnectProviderResponse firstPull(Map<String, Object> value) {
            set("first_pull", value);
            return this;
        }
    }

    public static final class Ingest extends Item {
        public Ingest() {}

        Ingest(Map<String, Object> fields) {
            super(fields);
        }

        public String ingestId() {
            return textOf(get("ingest_id"));
        }

        public Ingest ingestId(String value) {
            set("ingest_id", value);
            return this;
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public Ingest sourceId(String value) {
            set("source_id", value);
            return this;
        }

        /** One of pending, running, completed, failed. */
        public String status() {
            return textOf(get("status"));
        }

        public Ingest status(String value) {
            set("status", value);
            return this;
        }

        public OffsetDateTime windowStart() {
            return time(get("window_start"));
        }

        public Ingest windowStart(OffsetDateTime value) {
            set("window_start", value);
            return this;
        }

        public OffsetDateTime windowEnd() {
            return time(get("window_end"));
        }

        public Ingest windowEnd(OffsetDateTime value) {
            set("window_end", value);
            return this;
        }

        public Long recordCount() {
            return whole(get("record_count"));
        }

        public Ingest recordCount(Long value) {
            set("record_count", value);
            return this;
        }

        public Long skippedCount() {
            return whole(get("skipped_count"));
        }

        public Ingest skippedCount(Long value) {
            set("skipped_count", value);
            return this;
        }

        public String error() {
            return textOf(get("error"));
        }

        public Ingest error(String value) {
            set("error", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public Ingest createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }

        public OffsetDateTime finishedAt() {
            return time(get("finished_at"));
        }

        public Ingest finishedAt(OffsetDateTime value) {
            set("finished_at", value);
            return this;
        }

        /** How many rows could not be read. */
        public Long rejectedCount() {
            return whole(get("rejected_count"));
        }

        public Ingest rejectedCount(Long value) {
            set("rejected_count", value);
            return this;
        }

        /** The first rows that could not be read. */
        public List<RejectedLine> rejected() {
            return listed(get("rejected"), x -> made(x, RejectedLine::new));
        }

        public Ingest rejected(List<RejectedLine> value) {
            set("rejected", value);
            return this;
        }
    }

    public static final class RejectedLine extends Item {
        public RejectedLine() {}

        RejectedLine(Map<String, Object> fields) {
            super(fields);
        }

        /** Row of the file, counted from 1. Absent when what arrived has no rows; the reason then names the movement. */
        public Long row() {
            return whole(get("row"));
        }

        public RejectedLine row(Long value) {
            set("row", value);
            return this;
        }

        public String reason() {
            return textOf(get("reason"));
        }

        public RejectedLine reason(String value) {
            set("reason", value);
            return this;
        }
    }

    public static final class StatementLine extends Item {
        public StatementLine() {}

        StatementLine(Map<String, Object> fields) {
            super(fields);
        }

        public String recordId() {
            return textOf(get("record_id"));
        }

        public StatementLine recordId(String value) {
            set("record_id", value);
            return this;
        }

        public String ingestId() {
            return textOf(get("ingest_id"));
        }

        public StatementLine ingestId(String value) {
            set("ingest_id", value);
            return this;
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public StatementLine sourceId(String value) {
            set("source_id", value);
            return this;
        }

        public String externalId() {
            return textOf(get("external_id"));
        }

        public StatementLine externalId(String value) {
            set("external_id", value);
            return this;
        }

        public String reference() {
            return textOf(get("reference"));
        }

        public StatementLine reference(String value) {
            set("reference", value);
            return this;
        }

        /** Decimal string at the source's precision. */
        public String amount() {
            return textOf(get("amount"));
        }

        public StatementLine amount(String value) {
            set("amount", value);
            return this;
        }

        /** Signed minor units as a string. */
        public String amountMinor() {
            return textOf(get("amount_minor"));
        }

        public StatementLine amountMinor(String value) {
            set("amount_minor", value);
            return this;
        }

        public Long precision() {
            return whole(get("precision"));
        }

        public StatementLine precision(Long value) {
            set("precision", value);
            return this;
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public StatementLine currency(String value) {
            set("currency", value);
            return this;
        }

        public String description() {
            return textOf(get("description"));
        }

        public StatementLine description(String value) {
            set("description", value);
            return this;
        }

        public OffsetDateTime occurredAt() {
            return time(get("occurred_at"));
        }

        public StatementLine occurredAt(OffsetDateTime value) {
            set("occurred_at", value);
            return this;
        }
    }

    public static final class Run extends Item {
        public Run() {}

        Run(Map<String, Object> fields) {
            super(fields);
        }

        public String runId() {
            return textOf(get("run_id"));
        }

        public Run runId(String value) {
            set("run_id", value);
            return this;
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public Run sourceId(String value) {
            set("source_id", value);
            return this;
        }

        public String ingestId() {
            return textOf(get("ingest_id"));
        }

        public Run ingestId(String value) {
            set("ingest_id", value);
            return this;
        }

        public String status() {
            return textOf(get("status"));
        }

        public Run status(String value) {
            set("status", value);
            return this;
        }

        public Map<String, Object> config() {
            return objectOf(get("config"));
        }

        public Run config(Map<String, Object> value) {
            set("config", value);
            return this;
        }

        public Long matched() {
            return whole(get("matched"));
        }

        public Run matched(Long value) {
            set("matched", value);
            return this;
        }

        public Long review() {
            return whole(get("review"));
        }

        public Run review(Long value) {
            set("review", value);
            return this;
        }

        public Long ambiguous() {
            return whole(get("ambiguous"));
        }

        public Run ambiguous(Long value) {
            set("ambiguous", value);
            return this;
        }

        public Long unmatched() {
            return whole(get("unmatched"));
        }

        public Run unmatched(Long value) {
            set("unmatched", value);
            return this;
        }

        public Long recordCount() {
            return whole(get("record_count"));
        }

        public Run recordCount(Long value) {
            set("record_count", value);
            return this;
        }

        public Long candidateCount() {
            return whole(get("candidate_count"));
        }

        public Run candidateCount(Long value) {
            set("candidate_count", value);
            return this;
        }

        public String error() {
            return textOf(get("error"));
        }

        public Run error(String value) {
            set("error", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public Run createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }

        public OffsetDateTime finishedAt() {
            return time(get("finished_at"));
        }

        public Run finishedAt(OffsetDateTime value) {
            set("finished_at", value);
            return this;
        }
    }

    public static final class RunRequest extends Item {
        public RunRequest() {}

        RunRequest(Map<String, Object> fields) {
            super(fields);
        }

        public String ingestId() {
            return textOf(get("ingest_id"));
        }

        public RunRequest ingestId(String value) {
            set("ingest_id", value);
            return this;
        }

        /** Decimal string, in major units. */
        public String tolerance() {
            return textOf(get("tolerance"));
        }

        public RunRequest tolerance(String value) {
            set("tolerance", value);
            return this;
        }

        public Long windowSec() {
            return whole(get("window_sec"));
        }

        public RunRequest windowSec(Long value) {
            set("window_sec", value);
            return this;
        }

        public Long minScore() {
            return whole(get("min_score"));
        }

        public RunRequest minScore(Long value) {
            set("min_score", value);
            return this;
        }

        public Long autoScore() {
            return whole(get("auto_score"));
        }

        public RunRequest autoScore(Long value) {
            set("auto_score", value);
            return this;
        }

        public Boolean allowGroups() {
            return (Boolean) get("allow_groups");
        }

        public RunRequest allowGroups(Boolean value) {
            set("allow_groups", value);
            return this;
        }

        public Long maxGroupSize() {
            return whole(get("max_group_size"));
        }

        public RunRequest maxGroupSize(Long value) {
            set("max_group_size", value);
            return this;
        }

        /** Keep for review what only the amount and the day tie together. Without it, a line and an entry with the same amount match on their own when both sides have the same number of them in those days. */
        public Boolean requireReference() {
            return (Boolean) get("require_reference");
        }

        public RunRequest requireReference(Boolean value) {
            set("require_reference", value);
            return this;
        }
    }

    public static final class Signal extends Item {
        public Signal() {}

        Signal(Map<String, Object> fields) {
            super(fields);
        }

        /** One of reference, amount, date, description, group, only, ambiguity. */
        public String name() {
            return textOf(get("name"));
        }

        public Signal name(String value) {
            set("name", value);
            return this;
        }

        public Long points() {
            return whole(get("points"));
        }

        public Signal points(Long value) {
            set("points", value);
            return this;
        }

        public String detail() {
            return textOf(get("detail"));
        }

        public Signal detail(String value) {
            set("detail", value);
            return this;
        }
    }

    public static final class Pair extends Item {
        public Pair() {}

        Pair(Map<String, Object> fields) {
            super(fields);
        }

        public String pairId() {
            return textOf(get("pair_id"));
        }

        public Pair pairId(String value) {
            set("pair_id", value);
            return this;
        }

        public String runId() {
            return textOf(get("run_id"));
        }

        public Pair runId(String value) {
            set("run_id", value);
            return this;
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public Pair sourceId(String value) {
            set("source_id", value);
            return this;
        }

        public String recordId() {
            return textOf(get("record_id"));
        }

        public Pair recordId(String value) {
            set("record_id", value);
            return this;
        }

        public String externalId() {
            return textOf(get("external_id"));
        }

        public Pair externalId(String value) {
            set("external_id", value);
            return this;
        }

        public List<String> internalIds() {
            return listed(get("internal_ids"), x -> textOf(x));
        }

        public Pair internalIds(List<String> value) {
            set("internal_ids", value);
            return this;
        }

        public List<LedgerEntry> ledgerEntries() {
            return listed(get("ledger_entries"), x -> made(x, LedgerEntry::new));
        }

        public Pair ledgerEntries(List<LedgerEntry> value) {
            set("ledger_entries", value);
            return this;
        }

        public Long score() {
            return whole(get("score"));
        }

        public Pair score(Long value) {
            set("score", value);
            return this;
        }

        /** One of matched, review, ambiguous, confirmed, rejected. */
        public String status() {
            return textOf(get("status"));
        }

        public Pair status(String value) {
            set("status", value);
            return this;
        }

        public List<Signal> signals() {
            return listed(get("signals"), x -> made(x, Signal::new));
        }

        public Pair signals(List<Signal> value) {
            set("signals", value);
            return this;
        }

        public String amountDiff() {
            return textOf(get("amount_diff"));
        }

        public Pair amountDiff(String value) {
            set("amount_diff", value);
            return this;
        }

        public Long timeDiffSec() {
            return whole(get("time_diff_sec"));
        }

        public Pair timeDiffSec(Long value) {
            set("time_diff_sec", value);
            return this;
        }

        public Boolean grouped() {
            return (Boolean) get("grouped");
        }

        public Pair grouped(Boolean value) {
            set("grouped", value);
            return this;
        }

        public String reviewedBy() {
            return textOf(get("reviewed_by"));
        }

        public Pair reviewedBy(String value) {
            set("reviewed_by", value);
            return this;
        }

        /** API key that authenticated the decision; empty for the master key. */
        public String reviewedByKey() {
            return textOf(get("reviewed_by_key"));
        }

        public Pair reviewedByKey(String value) {
            set("reviewed_by_key", value);
            return this;
        }

        public OffsetDateTime reviewedAt() {
            return time(get("reviewed_at"));
        }

        public Pair reviewedAt(OffsetDateTime value) {
            set("reviewed_at", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public Pair createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }
    }

    public static final class Payment extends Item {
        public Payment() {}

        Payment(Map<String, Object> fields) {
            super(fields);
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public Payment currency(String value) {
            set("currency", value);
            return this;
        }

        /** What the customer paid. */
        public String gross() {
            return textOf(get("gross"));
        }

        public Payment gross(String value) {
            set("gross", value);
            return this;
        }

        /** What the provider kept. */
        public String fee() {
            return textOf(get("fee"));
        }

        public Payment fee(String value) {
            set("fee", value);
            return this;
        }

        public String refunded() {
            return textOf(get("refunded"));
        }

        public Payment refunded(String value) {
            set("refunded", value);
            return this;
        }

        /** Taken back by a chargeback and not returned. */
        public String disputed() {
            return textOf(get("disputed"));
        }

        public Payment disputed(String value) {
            set("disputed", value);
            return this;
        }

        /** Lines of another kind, like an anticipation. */
        public String other() {
            return textOf(get("other"));
        }

        public Payment other(String value) {
            set("other", value);
            return this;
        }

        public String net() {
            return textOf(get("net"));
        }

        public Payment net(String value) {
            set("net", value);
            return this;
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public Payment sourceId(String value) {
            set("source_id", value);
            return this;
        }

        public String provider() {
            return textOf(get("provider"));
        }

        public Payment provider(String value) {
            set("provider", value);
            return this;
        }

        /** The provider's identifier. */
        public String paymentId() {
            return textOf(get("payment_id"));
        }

        public Payment paymentId(String value) {
            set("payment_id", value);
            return this;
        }

        public String reference() {
            return textOf(get("reference"));
        }

        public Payment reference(String value) {
            set("reference", value);
            return this;
        }

        public String description() {
            return textOf(get("description"));
        }

        public Payment description(String value) {
            set("description", value);
            return this;
        }

        public String method() {
            return textOf(get("method"));
        }

        public Payment method(String value) {
            set("method", value);
            return this;
        }

        /** One of paid, partially_refunded, refunded, disputed, charges_only, pending, overdue, receivable, failed. */
        public String status() {
            return textOf(get("status"));
        }

        public Payment status(String value) {
            set("status", value);
            return this;
        }

        /** What did not arrive yet, like instalments to come. Not in net. */
        public String open() {
            return textOf(get("open"));
        }

        public Payment open(String value) {
            set("open", value);
            return this;
        }

        public OffsetDateTime dueAt() {
            return time(get("due_at"));
        }

        public Payment dueAt(OffsetDateTime value) {
            set("due_at", value);
            return this;
        }

        /** When the provider said what is open. */
        public OffsetDateTime asOf() {
            return time(get("as_of"));
        }

        public Payment asOf(OffsetDateTime value) {
            set("as_of", value);
            return this;
        }

        public OffsetDateTime occurredAt() {
            return time(get("occurred_at"));
        }

        public Payment occurredAt(OffsetDateTime value) {
            set("occurred_at", value);
            return this;
        }

        public OffsetDateTime updatedAt() {
            return time(get("updated_at"));
        }

        public Payment updatedAt(OffsetDateTime value) {
            set("updated_at", value);
            return this;
        }

        /** What the latest run says, fees aside. One of recorded, review, missing, unchecked. */
        public String book() {
            return textOf(get("book"));
        }

        public Payment book(String value) {
            set("book", value);
            return this;
        }

        public List<PaymentMovement> movements() {
            return listed(get("movements"), x -> made(x, PaymentMovement::new));
        }

        public Payment movements(List<PaymentMovement> value) {
            set("movements", value);
            return this;
        }
    }

    public static final class PaymentMovement extends Item {
        public PaymentMovement() {}

        PaymentMovement(Map<String, Object> fields) {
            super(fields);
        }

        public String recordId() {
            return textOf(get("record_id"));
        }

        public PaymentMovement recordId(String value) {
            set("record_id", value);
            return this;
        }

        /** One of payment, fee, refund, dispute, payout, other. */
        public String movement() {
            return textOf(get("movement"));
        }

        public PaymentMovement movement(String value) {
            set("movement", value);
            return this;
        }

        public String description() {
            return textOf(get("description"));
        }

        public PaymentMovement description(String value) {
            set("description", value);
            return this;
        }

        /** Signed. */
        public String amount() {
            return textOf(get("amount"));
        }

        public PaymentMovement amount(String value) {
            set("amount", value);
            return this;
        }

        public OffsetDateTime occurredAt() {
            return time(get("occurred_at"));
        }

        public PaymentMovement occurredAt(OffsetDateTime value) {
            set("occurred_at", value);
            return this;
        }

        /** One of recorded, review, missing, unchecked. */
        public String book() {
            return textOf(get("book"));
        }

        public PaymentMovement book(String value) {
            set("book", value);
            return this;
        }

        public List<String> internalIds() {
            return listed(get("internal_ids"), x -> textOf(x));
        }

        public PaymentMovement internalIds(List<String> value) {
            set("internal_ids", value);
            return this;
        }

        public List<LedgerEntry> ledgerEntries() {
            return listed(get("ledger_entries"), x -> made(x, LedgerEntry::new));
        }

        public PaymentMovement ledgerEntries(List<LedgerEntry> value) {
            set("ledger_entries", value);
            return this;
        }
    }

    public static final class PaymentTotal extends Item {
        public PaymentTotal() {}

        PaymentTotal(Map<String, Object> fields) {
            super(fields);
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public PaymentTotal currency(String value) {
            set("currency", value);
            return this;
        }

        /** What the customer paid. */
        public String gross() {
            return textOf(get("gross"));
        }

        public PaymentTotal gross(String value) {
            set("gross", value);
            return this;
        }

        /** What the provider kept. */
        public String fee() {
            return textOf(get("fee"));
        }

        public PaymentTotal fee(String value) {
            set("fee", value);
            return this;
        }

        public String refunded() {
            return textOf(get("refunded"));
        }

        public PaymentTotal refunded(String value) {
            set("refunded", value);
            return this;
        }

        /** Taken back by a chargeback and not returned. */
        public String disputed() {
            return textOf(get("disputed"));
        }

        public PaymentTotal disputed(String value) {
            set("disputed", value);
            return this;
        }

        /** Lines of another kind, like an anticipation. */
        public String other() {
            return textOf(get("other"));
        }

        public PaymentTotal other(String value) {
            set("other", value);
            return this;
        }

        public String net() {
            return textOf(get("net"));
        }

        public PaymentTotal net(String value) {
            set("net", value);
            return this;
        }

        /** How many moved money. */
        public Long count() {
            return whole(get("count"));
        }

        public PaymentTotal count(Long value) {
            set("count", value);
            return this;
        }

        /** Waiting for the customer. Not in net, like the two below. */
        public String pending() {
            return textOf(get("pending"));
        }

        public PaymentTotal pending(String value) {
            set("pending", value);
            return this;
        }

        public String overdue() {
            return textOf(get("overdue"));
        }

        public PaymentTotal overdue(String value) {
            set("overdue", value);
            return this;
        }

        /** Paid by the customer, and still with the provider. */
        public String receivable() {
            return textOf(get("receivable"));
        }

        public PaymentTotal receivable(String value) {
            set("receivable", value);
            return this;
        }
    }

    public static final class OpenPayment extends Item {
        public OpenPayment() {}

        OpenPayment(Map<String, Object> fields) {
            super(fields);
        }

        public String paymentId() {
            return textOf(get("payment_id"));
        }

        public OpenPayment paymentId(String value) {
            set("payment_id", value);
            return this;
        }

        /** One of pending, overdue, receivable, failed. */
        public String status() {
            return textOf(get("status"));
        }

        public OpenPayment status(String value) {
            set("status", value);
            return this;
        }

        public String amount() {
            return textOf(get("amount"));
        }

        public OpenPayment amount(String value) {
            set("amount", value);
            return this;
        }

        public String reference() {
            return textOf(get("reference"));
        }

        public OpenPayment reference(String value) {
            set("reference", value);
            return this;
        }

        public String description() {
            return textOf(get("description"));
        }

        public OpenPayment description(String value) {
            set("description", value);
            return this;
        }

        public String method() {
            return textOf(get("method"));
        }

        public OpenPayment method(String value) {
            set("method", value);
            return this;
        }

        public String createdAt() {
            return textOf(get("created_at"));
        }

        public OpenPayment createdAt(String value) {
            set("created_at", value);
            return this;
        }

        public String dueAt() {
            return textOf(get("due_at"));
        }

        public OpenPayment dueAt(String value) {
            set("due_at", value);
            return this;
        }
    }

    public static final class LedgerEntry extends Item {
        public LedgerEntry() {}

        LedgerEntry(Map<String, Object> fields) {
            super(fields);
        }

        public String internalId() {
            return textOf(get("internal_id"));
        }

        public LedgerEntry internalId(String value) {
            set("internal_id", value);
            return this;
        }

        /** The client's own identifier, or one derived from the row when the file had none. */
        public String externalId() {
            return textOf(get("external_id"));
        }

        public LedgerEntry externalId(String value) {
            set("external_id", value);
            return this;
        }

        public String reference() {
            return textOf(get("reference"));
        }

        public LedgerEntry reference(String value) {
            set("reference", value);
            return this;
        }

        public String description() {
            return textOf(get("description"));
        }

        public LedgerEntry description(String value) {
            set("description", value);
            return this;
        }

        public OffsetDateTime occurredAt() {
            return time(get("occurred_at"));
        }

        public LedgerEntry occurredAt(OffsetDateTime value) {
            set("occurred_at", value);
            return this;
        }
    }

    public static final class ReviewRequest extends Item {
        public ReviewRequest() {}

        ReviewRequest(Map<String, Object> fields) {
            super(fields);
        }

        /** One of confirmed, rejected. */
        public String decision() {
            return textOf(get("decision"));
        }

        public ReviewRequest decision(String value) {
            set("decision", value);
            return this;
        }

        /** The declaration; a named key stands in when empty. */
        public String reviewer() {
            return textOf(get("reviewer"));
        }

        public ReviewRequest reviewer(String value) {
            set("reviewer", value);
            return this;
        }
    }

    public static final class Finding extends Item {
        public Finding() {}

        Finding(Map<String, Object> fields) {
            super(fields);
        }

        public String exceptionId() {
            return textOf(get("exception_id"));
        }

        public Finding exceptionId(String value) {
            set("exception_id", value);
            return this;
        }

        public String runId() {
            return textOf(get("run_id"));
        }

        public Finding runId(String value) {
            set("run_id", value);
            return this;
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public Finding sourceId(String value) {
            set("source_id", value);
            return this;
        }

        /** One of missing_in_ledger, orphan_in_ledger, ambiguous_match, amount_mismatch, date_mismatch. */
        public String kind() {
            return textOf(get("kind"));
        }

        public Finding kind(String value) {
            set("kind", value);
            return this;
        }

        /** One of high, medium, low. */
        public String severity() {
            return textOf(get("severity"));
        }

        public Finding severity(String value) {
            set("severity", value);
            return this;
        }

        public String recordId() {
            return textOf(get("record_id"));
        }

        public Finding recordId(String value) {
            set("record_id", value);
            return this;
        }

        public String externalId() {
            return textOf(get("external_id"));
        }

        public Finding externalId(String value) {
            set("external_id", value);
            return this;
        }

        public List<String> internalIds() {
            return listed(get("internal_ids"), x -> textOf(x));
        }

        public Finding internalIds(List<String> value) {
            set("internal_ids", value);
            return this;
        }

        public List<LedgerEntry> ledgerEntries() {
            return listed(get("ledger_entries"), x -> made(x, LedgerEntry::new));
        }

        public Finding ledgerEntries(List<LedgerEntry> value) {
            set("ledger_entries", value);
            return this;
        }

        public String amount() {
            return textOf(get("amount"));
        }

        public Finding amount(String value) {
            set("amount", value);
            return this;
        }

        public String amountMinor() {
            return textOf(get("amount_minor"));
        }

        public Finding amountMinor(String value) {
            set("amount_minor", value);
            return this;
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public Finding currency(String value) {
            set("currency", value);
            return this;
        }

        public Long precision() {
            return whole(get("precision"));
        }

        public Finding precision(Long value) {
            set("precision", value);
            return this;
        }

        public OffsetDateTime occurredAt() {
            return time(get("occurred_at"));
        }

        public Finding occurredAt(OffsetDateTime value) {
            set("occurred_at", value);
            return this;
        }

        public String explanation() {
            return textOf(get("explanation"));
        }

        public Finding explanation(String value) {
            set("explanation", value);
            return this;
        }

        public String suggestion() {
            return textOf(get("suggestion"));
        }

        public Finding suggestion(String value) {
            set("suggestion", value);
            return this;
        }

        /** One of open, resolved, ignored. */
        public String status() {
            return textOf(get("status"));
        }

        public Finding status(String value) {
            set("status", value);
            return this;
        }

        public String resolution() {
            return textOf(get("resolution"));
        }

        public Finding resolution(String value) {
            set("resolution", value);
            return this;
        }

        public String resolvedBy() {
            return textOf(get("resolved_by"));
        }

        public Finding resolvedBy(String value) {
            set("resolved_by", value);
            return this;
        }

        public String resolvedByKey() {
            return textOf(get("resolved_by_key"));
        }

        public Finding resolvedByKey(String value) {
            set("resolved_by_key", value);
            return this;
        }

        public OffsetDateTime resolvedAt() {
            return time(get("resolved_at"));
        }

        public Finding resolvedAt(OffsetDateTime value) {
            set("resolved_at", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public Finding createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }
    }

    public static final class CaseRow extends Item {
        public CaseRow() {}

        CaseRow(Map<String, Object> fields) {
            super(fields);
        }

        public String id() {
            return textOf(get("id"));
        }

        public CaseRow id(String value) {
            set("id", value);
            return this;
        }

        public String externalId() {
            return textOf(get("external_id"));
        }

        public CaseRow externalId(String value) {
            set("external_id", value);
            return this;
        }

        public String reference() {
            return textOf(get("reference"));
        }

        public CaseRow reference(String value) {
            set("reference", value);
            return this;
        }

        public String description() {
            return textOf(get("description"));
        }

        public CaseRow description(String value) {
            set("description", value);
            return this;
        }

        public OffsetDateTime occurredAt() {
            return time(get("occurred_at"));
        }

        public CaseRow occurredAt(OffsetDateTime value) {
            set("occurred_at", value);
            return this;
        }

        public String amount() {
            return textOf(get("amount"));
        }

        public CaseRow amount(String value) {
            set("amount", value);
            return this;
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public CaseRow currency(String value) {
            set("currency", value);
            return this;
        }
    }

    public static final class Case extends Item {
        public Case() {}

        Case(Map<String, Object> fields) {
            super(fields);
        }

        /** Unique inside the run. */
        public String caseId() {
            return textOf(get("case_id"));
        }

        public Case caseId(String value) {
            set("case_id", value);
            return this;
        }

        public String runId() {
            return textOf(get("run_id"));
        }

        public Case runId(String value) {
            set("run_id", value);
            return this;
        }

        /** One of amount_differs, repeated_in_statement, repeated_in_ledger, not_in_statement, not_in_ledger, ambiguous, dates_apart. */
        public String kind() {
            return textOf(get("kind"));
        }

        public Case kind(String value) {
            set("kind", value);
            return this;
        }

        /** One of open, decided. */
        public String status() {
            return textOf(get("status"));
        }

        public Case status(String value) {
            set("status", value);
            return this;
        }

        /** One of high, medium, low. */
        public String severity() {
            return textOf(get("severity"));
        }

        public Case severity(String value) {
            set("severity", value);
            return this;
        }

        /** In Brazilian Portuguese. */
        public String title() {
            return textOf(get("title"));
        }

        public Case title(String value) {
            set("title", value);
            return this;
        }

        /** In Brazilian Portuguese. */
        public String explanation() {
            return textOf(get("explanation"));
        }

        public Case explanation(String value) {
            set("explanation", value);
            return this;
        }

        /** In Brazilian Portuguese. */
        public String suggestion() {
            return textOf(get("suggestion"));
        }

        public Case suggestion(String value) {
            set("suggestion", value);
            return this;
        }

        public List<CaseRow> statement() {
            return listed(get("statement"), x -> made(x, CaseRow::new));
        }

        public Case statement(List<CaseRow> value) {
            set("statement", value);
            return this;
        }

        public Long statementCount() {
            return whole(get("statement_count"));
        }

        public Case statementCount(Long value) {
            set("statement_count", value);
            return this;
        }

        public List<CaseRow> ledger() {
            return listed(get("ledger"), x -> made(x, CaseRow::new));
        }

        public Case ledger(List<CaseRow> value) {
            set("ledger", value);
            return this;
        }

        public Long ledgerCount() {
            return whole(get("ledger_count"));
        }

        public Case ledgerCount(Long value) {
            set("ledger_count", value);
            return this;
        }

        public List<String> exceptionIds() {
            return listed(get("exception_ids"), x -> textOf(x));
        }

        public Case exceptionIds(List<String> value) {
            set("exception_ids", value);
            return this;
        }

        /** Money the statement moved and the ledger does not explain. */
        public String unrecorded() {
            return textOf(get("unrecorded"));
        }

        public Case unrecorded(String value) {
            set("unrecorded", value);
            return this;
        }

        /** Money the ledger claims and the statement does not show. */
        public String unconfirmed() {
            return textOf(get("unconfirmed"));
        }

        public Case unconfirmed(String value) {
            set("unconfirmed", value);
            return this;
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public Case currency(String value) {
            set("currency", value);
            return this;
        }

        public Boolean moneyIn() {
            return (Boolean) get("money_in");
        }

        public Case moneyIn(Boolean value) {
            set("money_in", value);
            return this;
        }

        /** Why the difference is there, the surest first. Worked out from the rows alone, so the same files always have the same causes. Empty when nothing fits. */
        public List<CaseCause> causes() {
            return listed(get("causes"), x -> made(x, CaseCause::new));
        }

        public Case causes(List<CaseCause> value) {
            set("causes", value);
            return this;
        }

        /** The latest decision on the findings of the case. */
        public Map<String, Object> decision() {
            return objectOf(get("decision"));
        }

        public Case decision(Map<String, Object> value) {
            set("decision", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public Case createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }
    }

    public static final class CaseCause extends Item {
        public CaseCause() {}

        CaseCause(Map<String, Object> fields) {
            super(fields);
        }

        /** One of fee, refund, returned, paid_together, fee_withheld, typing_error, opposite_direction, installment, still_to_come. */
        public String kind() {
            return textOf(get("kind"));
        }

        public CaseCause kind(String value) {
            set("kind", value);
            return this;
        }

        /** Proved when the statement itself says it or when it would fit by chance less than once in 500 times. One of proved, likely. */
        public String certainty() {
            return textOf(get("certainty"));
        }

        public CaseCause certainty(String value) {
            set("certainty", value);
            return this;
        }

        /** In Brazilian Portuguese. */
        public String title() {
            return textOf(get("title"));
        }

        public CaseCause title(String value) {
            set("title", value);
            return this;
        }

        /** In Brazilian Portuguese. */
        public String explanation() {
            return textOf(get("explanation"));
        }

        public CaseCause explanation(String value) {
            set("explanation", value);
            return this;
        }

        /** In Brazilian Portuguese. */
        public String suggestion() {
            return textOf(get("suggestion"));
        }

        public CaseCause suggestion(String value) {
            set("suggestion", value);
            return this;
        }

        /** The rows that prove it and are not in the case. */
        public List<CaseRow> statement() {
            return listed(get("statement"), x -> made(x, CaseRow::new));
        }

        public CaseCause statement(List<CaseRow> value) {
            set("statement", value);
            return this;
        }

        public Long statementCount() {
            return whole(get("statement_count"));
        }

        public CaseCause statementCount(Long value) {
            set("statement_count", value);
            return this;
        }

        /** The rows that prove it and are not in the case. */
        public List<CaseRow> ledger() {
            return listed(get("ledger"), x -> made(x, CaseRow::new));
        }

        public CaseCause ledger(List<CaseRow> value) {
            set("ledger", value);
            return this;
        }

        public Long ledgerCount() {
            return whole(get("ledger_count"));
        }

        public CaseCause ledgerCount(Long value) {
            set("ledger_count", value);
            return this;
        }

        /** Findings of other cases that this cause explains too. */
        public List<String> exceptionIds() {
            return listed(get("exception_ids"), x -> textOf(x));
        }

        public CaseCause exceptionIds(List<String> value) {
            set("exception_ids", value);
            return this;
        }
    }

    public static final class CaseSummary extends Item {
        public CaseSummary() {}

        CaseSummary(Map<String, Object> fields) {
            super(fields);
        }

        public String runId() {
            return textOf(get("run_id"));
        }

        public CaseSummary runId(String value) {
            set("run_id", value);
            return this;
        }

        public Long open() {
            return whole(get("open"));
        }

        public CaseSummary open(Long value) {
            set("open", value);
            return this;
        }

        public Long decided() {
            return whole(get("decided"));
        }

        public CaseSummary decided(Long value) {
            set("decided", value);
            return this;
        }

        /** Open cases that have a cause. */
        public Long explained() {
            return whole(get("explained"));
        }

        public CaseSummary explained(Long value) {
            set("explained", value);
            return this;
        }

        /** The money of the open cases, by direction and side. */
        public List<Map<String, Object>> totals() {
            return listed(get("totals"), x -> objectOf(x));
        }

        public CaseSummary totals(List<Map<String, Object>> value) {
            set("totals", value);
            return this;
        }

        /** The open differences cancel out, so the balances agree and the money does not. */
        public Boolean offsetting() {
            return (Boolean) get("offsetting");
        }

        public CaseSummary offsetting(Boolean value) {
            set("offsetting", value);
            return this;
        }
    }

    public static final class ResolveFindingRequest extends Item {
        public ResolveFindingRequest() {}

        ResolveFindingRequest(Map<String, Object> fields) {
            super(fields);
        }

        /** One of resolved, ignored. */
        public String status() {
            return textOf(get("status"));
        }

        public ResolveFindingRequest status(String value) {
            set("status", value);
            return this;
        }

        public String resolution() {
            return textOf(get("resolution"));
        }

        public ResolveFindingRequest resolution(String value) {
            set("resolution", value);
            return this;
        }

        /** The declaration; a named key stands in when empty. */
        public String reviewer() {
            return textOf(get("reviewer"));
        }

        public ResolveFindingRequest reviewer(String value) {
            set("reviewer", value);
            return this;
        }
    }

    public static final class ResolveFindingsRequest extends Item {
        public ResolveFindingsRequest() {}

        ResolveFindingsRequest(Map<String, Object> fields) {
            super(fields);
        }

        /** One of resolved, ignored. */
        public String status() {
            return textOf(get("status"));
        }

        public ResolveFindingsRequest status(String value) {
            set("status", value);
            return this;
        }

        public String resolution() {
            return textOf(get("resolution"));
        }

        public ResolveFindingsRequest resolution(String value) {
            set("resolution", value);
            return this;
        }

        /** The declaration; a named key stands in when empty. */
        public String reviewer() {
            return textOf(get("reviewer"));
        }

        public ResolveFindingsRequest reviewer(String value) {
            set("reviewer", value);
            return this;
        }

        public List<String> exceptionIds() {
            return listed(get("exception_ids"), x -> textOf(x));
        }

        public ResolveFindingsRequest exceptionIds(List<String> value) {
            set("exception_ids", value);
            return this;
        }
    }

    public static final class ResolveFindingsResult extends Item {
        public ResolveFindingsResult() {}

        ResolveFindingsResult(Map<String, Object> fields) {
            super(fields);
        }

        public String runId() {
            return textOf(get("run_id"));
        }

        public ResolveFindingsResult runId(String value) {
            set("run_id", value);
            return this;
        }

        /** One of resolved, ignored. */
        public String status() {
            return textOf(get("status"));
        }

        public ResolveFindingsResult status(String value) {
            set("status", value);
            return this;
        }

        /** Distinct findings in the request. */
        public Long requested() {
            return whole(get("requested"));
        }

        public ResolveFindingsResult requested(Long value) {
            set("requested", value);
            return this;
        }

        public Long changed() {
            return whole(get("changed"));
        }

        public ResolveFindingsResult changed(Long value) {
            set("changed", value);
            return this;
        }

        /** Not open, or not findings of this run. They were not changed. */
        public Long skipped() {
            return whole(get("skipped"));
        }

        public ResolveFindingsResult skipped(Long value) {
            set("skipped", value);
            return this;
        }

        public String resolvedBy() {
            return textOf(get("resolved_by"));
        }

        public ResolveFindingsResult resolvedBy(String value) {
            set("resolved_by", value);
            return this;
        }

        public String resolvedByKey() {
            return textOf(get("resolved_by_key"));
        }

        public ResolveFindingsResult resolvedByKey(String value) {
            set("resolved_by_key", value);
            return this;
        }

        public OffsetDateTime resolvedAt() {
            return time(get("resolved_at"));
        }

        public ResolveFindingsResult resolvedAt(OffsetDateTime value) {
            set("resolved_at", value);
            return this;
        }
    }

    public static final class FindingSummary extends Item {
        public FindingSummary() {}

        FindingSummary(Map<String, Object> fields) {
            super(fields);
        }

        public Long open() {
            return whole(get("open"));
        }

        public FindingSummary open(Long value) {
            set("open", value);
            return this;
        }

        public Map<String, Object> bySeverity() {
            return objectOf(get("by_severity"));
        }

        public FindingSummary bySeverity(Map<String, Object> value) {
            set("by_severity", value);
            return this;
        }
    }

    public static final class AdjustmentRule extends Item {
        public AdjustmentRule() {}

        AdjustmentRule(Map<String, Object> fields) {
            super(fields);
        }

        public String ruleId() {
            return textOf(get("rule_id"));
        }

        public AdjustmentRule ruleId(String value) {
            set("rule_id", value);
            return this;
        }

        public String name() {
            return textOf(get("name"));
        }

        public AdjustmentRule name(String value) {
            set("name", value);
            return this;
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public AdjustmentRule sourceId(String value) {
            set("source_id", value);
            return this;
        }

        public String kind() {
            return textOf(get("kind"));
        }

        public AdjustmentRule kind(String value) {
            set("kind", value);
            return this;
        }

        public String ledgerAccount() {
            return textOf(get("ledger_account"));
        }

        public AdjustmentRule ledgerAccount(String value) {
            set("ledger_account", value);
            return this;
        }

        public String offsetAccount() {
            return textOf(get("offset_account"));
        }

        public AdjustmentRule offsetAccount(String value) {
            set("offset_account", value);
            return this;
        }

        public String memo() {
            return textOf(get("memo"));
        }

        public AdjustmentRule memo(String value) {
            set("memo", value);
            return this;
        }

        public String maxAmount() {
            return textOf(get("max_amount"));
        }

        public AdjustmentRule maxAmount(String value) {
            set("max_amount", value);
            return this;
        }

        public List<String> approvers() {
            return listed(get("approvers"), x -> textOf(x));
        }

        public AdjustmentRule approvers(List<String> value) {
            set("approvers", value);
            return this;
        }

        public Boolean active() {
            return (Boolean) get("active");
        }

        public AdjustmentRule active(Boolean value) {
            set("active", value);
            return this;
        }

        public OffsetDateTime createdAt() {
            return time(get("created_at"));
        }

        public AdjustmentRule createdAt(OffsetDateTime value) {
            set("created_at", value);
            return this;
        }

        public OffsetDateTime updatedAt() {
            return time(get("updated_at"));
        }

        public AdjustmentRule updatedAt(OffsetDateTime value) {
            set("updated_at", value);
            return this;
        }
    }

    public static final class AdjustmentRuleRequest extends Item {
        public AdjustmentRuleRequest() {}

        AdjustmentRuleRequest(Map<String, Object> fields) {
            super(fields);
        }

        public String name() {
            return textOf(get("name"));
        }

        public AdjustmentRuleRequest name(String value) {
            set("name", value);
            return this;
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public AdjustmentRuleRequest sourceId(String value) {
            set("source_id", value);
            return this;
        }

        public String kind() {
            return textOf(get("kind"));
        }

        public AdjustmentRuleRequest kind(String value) {
            set("kind", value);
            return this;
        }

        public String ledgerAccount() {
            return textOf(get("ledger_account"));
        }

        public AdjustmentRuleRequest ledgerAccount(String value) {
            set("ledger_account", value);
            return this;
        }

        public String offsetAccount() {
            return textOf(get("offset_account"));
        }

        public AdjustmentRuleRequest offsetAccount(String value) {
            set("offset_account", value);
            return this;
        }

        public String memo() {
            return textOf(get("memo"));
        }

        public AdjustmentRuleRequest memo(String value) {
            set("memo", value);
            return this;
        }

        public String maxAmount() {
            return textOf(get("max_amount"));
        }

        public AdjustmentRuleRequest maxAmount(String value) {
            set("max_amount", value);
            return this;
        }

        public List<String> approvers() {
            return listed(get("approvers"), x -> textOf(x));
        }

        public AdjustmentRuleRequest approvers(List<String> value) {
            set("approvers", value);
            return this;
        }

        public Boolean active() {
            return (Boolean) get("active");
        }

        public AdjustmentRuleRequest active(Boolean value) {
            set("active", value);
            return this;
        }
    }

    public static final class PrepareAdjustmentRequest extends Item {
        public PrepareAdjustmentRequest() {}

        PrepareAdjustmentRequest(Map<String, Object> fields) {
            super(fields);
        }

        public String ruleId() {
            return textOf(get("rule_id"));
        }

        public PrepareAdjustmentRequest ruleId(String value) {
            set("rule_id", value);
            return this;
        }
    }

    public static final class ApproveAdjustmentRequest extends Item {
        public ApproveAdjustmentRequest() {}

        ApproveAdjustmentRequest(Map<String, Object> fields) {
            super(fields);
        }

        /** Ignored for a person signed in to the console, who is looked up by email. */
        public String approver() {
            return textOf(get("approver"));
        }

        public ApproveAdjustmentRequest approver(String value) {
            set("approver", value);
            return this;
        }
    }

    public static final class RejectAdjustmentRequest extends Item {
        public RejectAdjustmentRequest() {}

        RejectAdjustmentRequest(Map<String, Object> fields) {
            super(fields);
        }

        public String reviewer() {
            return textOf(get("reviewer"));
        }

        public RejectAdjustmentRequest reviewer(String value) {
            set("reviewer", value);
            return this;
        }

        public String reason() {
            return textOf(get("reason"));
        }

        public RejectAdjustmentRequest reason(String value) {
            set("reason", value);
            return this;
        }
    }

    public static final class AdjustmentLine extends Item {
        public AdjustmentLine() {}

        AdjustmentLine(Map<String, Object> fields) {
            super(fields);
        }

        public String account() {
            return textOf(get("account"));
        }

        public AdjustmentLine account(String value) {
            set("account", value);
            return this;
        }

        public String amount() {
            return textOf(get("amount"));
        }

        public AdjustmentLine amount(String value) {
            set("amount", value);
            return this;
        }

        public String amountMinor() {
            return textOf(get("amount_minor"));
        }

        public AdjustmentLine amountMinor(String value) {
            set("amount_minor", value);
            return this;
        }
    }

    public static final class AdjustmentDraft extends Item {
        public AdjustmentDraft() {}

        AdjustmentDraft(Map<String, Object> fields) {
            super(fields);
        }

        public String adjustmentId() {
            return textOf(get("adjustment_id"));
        }

        public AdjustmentDraft adjustmentId(String value) {
            set("adjustment_id", value);
            return this;
        }

        public String exceptionId() {
            return textOf(get("exception_id"));
        }

        public AdjustmentDraft exceptionId(String value) {
            set("exception_id", value);
            return this;
        }

        public String runId() {
            return textOf(get("run_id"));
        }

        public AdjustmentDraft runId(String value) {
            set("run_id", value);
            return this;
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public AdjustmentDraft sourceId(String value) {
            set("source_id", value);
            return this;
        }

        public String ruleId() {
            return textOf(get("rule_id"));
        }

        public AdjustmentDraft ruleId(String value) {
            set("rule_id", value);
            return this;
        }

        public String kind() {
            return textOf(get("kind"));
        }

        public AdjustmentDraft kind(String value) {
            set("kind", value);
            return this;
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public AdjustmentDraft currency(String value) {
            set("currency", value);
            return this;
        }

        public Long precision() {
            return whole(get("precision"));
        }

        public AdjustmentDraft precision(Long value) {
            set("precision", value);
            return this;
        }

        public String ledgerAccount() {
            return textOf(get("ledger_account"));
        }

        public AdjustmentDraft ledgerAccount(String value) {
            set("ledger_account", value);
            return this;
        }

        public String amount() {
            return textOf(get("amount"));
        }

        public AdjustmentDraft amount(String value) {
            set("amount", value);
            return this;
        }

        public String amountMinor() {
            return textOf(get("amount_minor"));
        }

        public AdjustmentDraft amountMinor(String value) {
            set("amount_minor", value);
            return this;
        }

        public List<AdjustmentLine> lines() {
            return listed(get("lines"), x -> made(x, AdjustmentLine::new));
        }

        public AdjustmentDraft lines(List<AdjustmentLine> value) {
            set("lines", value);
            return this;
        }

        public String memo() {
            return textOf(get("memo"));
        }

        public AdjustmentDraft memo(String value) {
            set("memo", value);
            return this;
        }

        public String postingDate() {
            return textOf(get("posting_date"));
        }

        public AdjustmentDraft postingDate(String value) {
            set("posting_date", value);
            return this;
        }

        public String status() {
            return textOf(get("status"));
        }

        public AdjustmentDraft status(String value) {
            set("status", value);
            return this;
        }

        public OffsetDateTime preparedAt() {
            return time(get("prepared_at"));
        }

        public AdjustmentDraft preparedAt(OffsetDateTime value) {
            set("prepared_at", value);
            return this;
        }

        public String approvedBy() {
            return textOf(get("approved_by"));
        }

        public AdjustmentDraft approvedBy(String value) {
            set("approved_by", value);
            return this;
        }

        public OffsetDateTime approvedAt() {
            return time(get("approved_at"));
        }

        public AdjustmentDraft approvedAt(OffsetDateTime value) {
            set("approved_at", value);
            return this;
        }

        public String rejection() {
            return textOf(get("rejection"));
        }

        public AdjustmentDraft rejection(String value) {
            set("rejection", value);
            return this;
        }

        public String rejectedBy() {
            return textOf(get("rejected_by"));
        }

        public AdjustmentDraft rejectedBy(String value) {
            set("rejected_by", value);
            return this;
        }

        public OffsetDateTime rejectedAt() {
            return time(get("rejected_at"));
        }

        public AdjustmentDraft rejectedAt(OffsetDateTime value) {
            set("rejected_at", value);
            return this;
        }
    }

    public static final class Close extends Item {
        public Close() {}

        Close(Map<String, Object> fields) {
            super(fields);
        }

        public String closeId() {
            return textOf(get("close_id"));
        }

        public Close closeId(String value) {
            set("close_id", value);
            return this;
        }

        public String runId() {
            return textOf(get("run_id"));
        }

        public Close runId(String value) {
            set("run_id", value);
            return this;
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public Close sourceId(String value) {
            set("source_id", value);
            return this;
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public Close currency(String value) {
            set("currency", value);
            return this;
        }

        public Long precision() {
            return whole(get("precision"));
        }

        public Close precision(Long value) {
            set("precision", value);
            return this;
        }

        public String periodStart() {
            return textOf(get("period_start"));
        }

        public Close periodStart(String value) {
            set("period_start", value);
            return this;
        }

        public String periodEnd() {
            return textOf(get("period_end"));
        }

        public Close periodEnd(String value) {
            set("period_end", value);
            return this;
        }

        public String statementTotal() {
            return textOf(get("statement_total"));
        }

        public Close statementTotal(String value) {
            set("statement_total", value);
            return this;
        }

        public String ledgerTotal() {
            return textOf(get("ledger_total"));
        }

        public Close ledgerTotal(String value) {
            set("ledger_total", value);
            return this;
        }

        public String difference() {
            return textOf(get("difference"));
        }

        public Close difference(String value) {
            set("difference", value);
            return this;
        }

        public String adjustmentTotal() {
            return textOf(get("adjustment_total"));
        }

        public Close adjustmentTotal(String value) {
            set("adjustment_total", value);
            return this;
        }

        public String residual() {
            return textOf(get("residual"));
        }

        public Close residual(String value) {
            set("residual", value);
            return this;
        }

        public Boolean balanced() {
            return (Boolean) get("balanced");
        }

        public Close balanced(Boolean value) {
            set("balanced", value);
            return this;
        }

        public Long matched() {
            return whole(get("matched"));
        }

        public Close matched(Long value) {
            set("matched", value);
            return this;
        }

        /** Pairs the matcher accepted without a human in the loop. */
        public Long autoMatched() {
            return whole(get("auto_matched"));
        }

        public Close autoMatched(Long value) {
            set("auto_matched", value);
            return this;
        }

        public Long review() {
            return whole(get("review"));
        }

        public Close review(Long value) {
            set("review", value);
            return this;
        }

        public Long ambiguous() {
            return whole(get("ambiguous"));
        }

        public Close ambiguous(Long value) {
            set("ambiguous", value);
            return this;
        }

        public Long unmatched() {
            return whole(get("unmatched"));
        }

        public Close unmatched(Long value) {
            set("unmatched", value);
            return this;
        }

        public Long exceptionsTotal() {
            return whole(get("exceptions_total"));
        }

        public Close exceptionsTotal(Long value) {
            set("exceptions_total", value);
            return this;
        }

        public Long exceptionsOpen() {
            return whole(get("exceptions_open"));
        }

        public Close exceptionsOpen(Long value) {
            set("exceptions_open", value);
            return this;
        }

        public Long exceptionsHigh() {
            return whole(get("exceptions_high"));
        }

        public Close exceptionsHigh(Long value) {
            set("exceptions_high", value);
            return this;
        }

        public Long exceptionsMedium() {
            return whole(get("exceptions_medium"));
        }

        public Close exceptionsMedium(Long value) {
            set("exceptions_medium", value);
            return this;
        }

        public Long exceptionsLow() {
            return whole(get("exceptions_low"));
        }

        public Close exceptionsLow(Long value) {
            set("exceptions_low", value);
            return this;
        }

        public Long adjustmentsDraft() {
            return whole(get("adjustments_draft"));
        }

        public Close adjustmentsDraft(Long value) {
            set("adjustments_draft", value);
            return this;
        }

        public Long adjustmentsApproved() {
            return whole(get("adjustments_approved"));
        }

        public Close adjustmentsApproved(Long value) {
            set("adjustments_approved", value);
            return this;
        }

        public Long adjustmentsRejected() {
            return whole(get("adjustments_rejected"));
        }

        public Close adjustmentsRejected(Long value) {
            set("adjustments_rejected", value);
            return this;
        }

        public List<String> openExceptionIds() {
            return listed(get("open_exception_ids"), x -> textOf(x));
        }

        public Close openExceptionIds(List<String> value) {
            set("open_exception_ids", value);
            return this;
        }

        public List<String> approvedAdjustmentIds() {
            return listed(get("approved_adjustment_ids"), x -> textOf(x));
        }

        public Close approvedAdjustmentIds(List<String> value) {
            set("approved_adjustment_ids", value);
            return this;
        }

        public String note() {
            return textOf(get("note"));
        }

        public Close note(String value) {
            set("note", value);
            return this;
        }

        public String closedBy() {
            return textOf(get("closed_by"));
        }

        public Close closedBy(String value) {
            set("closed_by", value);
            return this;
        }

        public String closedByKey() {
            return textOf(get("closed_by_key"));
        }

        public Close closedByKey(String value) {
            set("closed_by_key", value);
            return this;
        }

        public OffsetDateTime closedAt() {
            return time(get("closed_at"));
        }

        public Close closedAt(OffsetDateTime value) {
            set("closed_at", value);
            return this;
        }

        public String status() {
            return textOf(get("status"));
        }

        public Close status(String value) {
            set("status", value);
            return this;
        }
    }

    public static final class CloseRequest extends Item {
        public CloseRequest() {}

        CloseRequest(Map<String, Object> fields) {
            super(fields);
        }

        /** The declaration; a named key stands in when empty. */
        public String closedBy() {
            return textOf(get("closed_by"));
        }

        public CloseRequest closedBy(String value) {
            set("closed_by", value);
            return this;
        }

        /** Required when the residual is not zero. */
        public String note() {
            return textOf(get("note"));
        }

        public CloseRequest note(String value) {
            set("note", value);
            return this;
        }
    }

    public static final class QueryFilter extends Item {
        public QueryFilter() {}

        QueryFilter(Map<String, Object> fields) {
            super(fields);
        }

        public String field() {
            return textOf(get("field"));
        }

        public QueryFilter field(String value) {
            set("field", value);
            return this;
        }

        /** One of eq, ne, gt, gte, lt, lte, in, between, like, ilike, isnull, isnotnull. */
        public String operator() {
            return textOf(get("operator"));
        }

        public QueryFilter operator(String value) {
            set("operator", value);
            return this;
        }

        /** Scalar or list, depending on the operator. */
        public Map<String, Object> value() {
            return objectOf(get("value"));
        }

        public QueryFilter value(Map<String, Object> value) {
            set("value", value);
            return this;
        }

        public List<String> values() {
            return listed(get("values"), x -> textOf(x));
        }

        public QueryFilter values(List<String> value) {
            set("values", value);
            return this;
        }
    }

    public static final class FilterRequest extends Item {
        public FilterRequest() {}

        FilterRequest(Map<String, Object> fields) {
            super(fields);
        }

        public List<QueryFilter> filters() {
            return listed(get("filters"), x -> made(x, QueryFilter::new));
        }

        public FilterRequest filters(List<QueryFilter> value) {
            set("filters", value);
            return this;
        }

        /** One of and, or. */
        public String logicalOperator() {
            return textOf(get("logical_operator"));
        }

        public FilterRequest logicalOperator(String value) {
            set("logical_operator", value);
            return this;
        }

        public Long limit() {
            return whole(get("limit"));
        }

        public FilterRequest limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public FilterRequest offset(Long value) {
            set("offset", value);
            return this;
        }

        public String sortBy() {
            return textOf(get("sort_by"));
        }

        public FilterRequest sortBy(String value) {
            set("sort_by", value);
            return this;
        }

        /** One of asc, desc. */
        public String sortOrder() {
            return textOf(get("sort_order"));
        }

        public FilterRequest sortOrder(String value) {
            set("sort_order", value);
            return this;
        }

        public Boolean includeCount() {
            return (Boolean) get("include_count");
        }

        public FilterRequest includeCount(Boolean value) {
            set("include_count", value);
            return this;
        }
    }

    public static final class FilterResponse extends Item {
        public FilterResponse() {}

        FilterResponse(Map<String, Object> fields) {
            super(fields);
        }

        /** The filtered rows, typed by the endpoint. */
        public Map<String, Object> data() {
            return objectOf(get("data"));
        }

        public FilterResponse data(Map<String, Object> value) {
            set("data", value);
            return this;
        }

        public Long totalCount() {
            return whole(get("total_count"));
        }

        public FilterResponse totalCount(Long value) {
            set("total_count", value);
            return this;
        }
    }

    public static final class SearchRequest extends Item {
        public SearchRequest() {}

        SearchRequest(Map<String, Object> fields) {
            super(fields);
        }

        public String q() {
            return textOf(get("q"));
        }

        public SearchRequest q(String value) {
            set("q", value);
            return this;
        }

        public String queryBy() {
            return textOf(get("query_by"));
        }

        public SearchRequest queryBy(String value) {
            set("query_by", value);
            return this;
        }

        public String filterBy() {
            return textOf(get("filter_by"));
        }

        public SearchRequest filterBy(String value) {
            set("filter_by", value);
            return this;
        }

        public String sortBy() {
            return textOf(get("sort_by"));
        }

        public SearchRequest sortBy(String value) {
            set("sort_by", value);
            return this;
        }

        public String facetBy() {
            return textOf(get("facet_by"));
        }

        public SearchRequest facetBy(String value) {
            set("facet_by", value);
            return this;
        }

        public Long maxFacetValues() {
            return whole(get("max_facet_values"));
        }

        public SearchRequest maxFacetValues(Long value) {
            set("max_facet_values", value);
            return this;
        }

        public Long perPage() {
            return whole(get("per_page"));
        }

        public SearchRequest perPage(Long value) {
            set("per_page", value);
            return this;
        }

        public Long page() {
            return whole(get("page"));
        }

        public SearchRequest page(Long value) {
            set("page", value);
            return this;
        }

        public Boolean prefix() {
            return (Boolean) get("prefix");
        }

        public SearchRequest prefix(Boolean value) {
            set("prefix", value);
            return this;
        }

        public Long numTypos() {
            return whole(get("num_typos"));
        }

        public SearchRequest numTypos(Long value) {
            set("num_typos", value);
            return this;
        }
    }

    public static final class SearchResponse extends Item {
        public SearchResponse() {}

        SearchResponse(Map<String, Object> fields) {
            super(fields);
        }

        public Long found() {
            return whole(get("found"));
        }

        public SearchResponse found(Long value) {
            set("found", value);
            return this;
        }

        public Long outOf() {
            return whole(get("out_of"));
        }

        public SearchResponse outOf(Long value) {
            set("out_of", value);
            return this;
        }

        public Long page() {
            return whole(get("page"));
        }

        public SearchResponse page(Long value) {
            set("page", value);
            return this;
        }

        public Long searchTimeMs() {
            return whole(get("search_time_ms"));
        }

        public SearchResponse searchTimeMs(Long value) {
            set("search_time_ms", value);
            return this;
        }

        public List<Map<String, Object>> hits() {
            return listed(get("hits"), x -> objectOf(x));
        }

        public SearchResponse hits(List<Map<String, Object>> value) {
            set("hits", value);
            return this;
        }
    }

    public static final class MultiSearchRequest extends Item {
        public MultiSearchRequest() {}

        MultiSearchRequest(Map<String, Object> fields) {
            super(fields);
        }

        public List<SearchRequest> searches() {
            return listed(get("searches"), x -> made(x, SearchRequest::new));
        }

        public MultiSearchRequest searches(List<SearchRequest> value) {
            set("searches", value);
            return this;
        }
    }

    public static final class MultiSearchResponse extends Item {
        public MultiSearchResponse() {}

        MultiSearchResponse(Map<String, Object> fields) {
            super(fields);
        }

        public List<SearchResponse> results() {
            return listed(get("results"), x -> made(x, SearchResponse::new));
        }

        public MultiSearchResponse results(List<SearchResponse> value) {
            set("results", value);
            return this;
        }
    }

    public static final class MetadataRequest extends Item {
        public MetadataRequest() {}

        MetadataRequest(Map<String, Object> fields) {
            super(fields);
        }

        public Map<String, Object> metaData() {
            return objectOf(get("meta_data"));
        }

        public MetadataRequest metaData(Map<String, Object> value) {
            set("meta_data", value);
            return this;
        }
    }

    public static final class MetadataResponse extends Item {
        public MetadataResponse() {}

        MetadataResponse(Map<String, Object> fields) {
            super(fields);
        }

        public Map<String, Object> metaData() {
            return objectOf(get("meta_data"));
        }

        public MetadataResponse metaData(Map<String, Object> value) {
            set("meta_data", value);
            return this;
        }
    }

    public static final class LedgersListQuery extends Item {
        public LedgersListQuery() {}

        LedgersListQuery(Map<String, Object> fields) {
            super(fields);
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public LedgersListQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public LedgersListQuery offset(Long value) {
            set("offset", value);
            return this;
        }

        /** How multiple field_operator filters combine. One of and, or. */
        public String logicalOperator() {
            return textOf(get("logical_operator"));
        }

        public LedgersListQuery logicalOperator(String value) {
            set("logical_operator", value);
            return this;
        }

        /** Filters by field_operator, as in status_eq or created_at_gte. */
        public LedgersListQuery filter(String name, Object value) {
            set(name, value);
            return this;
        }
    }

    public static final class BalancesListQuery extends Item {
        public BalancesListQuery() {}

        BalancesListQuery(Map<String, Object> fields) {
            super(fields);
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public BalancesListQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public BalancesListQuery offset(Long value) {
            set("offset", value);
            return this;
        }

        /** How multiple field_operator filters combine. One of and, or. */
        public String logicalOperator() {
            return textOf(get("logical_operator"));
        }

        public BalancesListQuery logicalOperator(String value) {
            set("logical_operator", value);
            return this;
        }

        /** Filters by field_operator, as in status_eq or created_at_gte. */
        public BalancesListQuery filter(String name, Object value) {
            set(name, value);
            return this;
        }
    }

    public static final class BalancesGetQuery extends Item {
        public BalancesGetQuery() {}

        BalancesGetQuery(Map<String, Object> fields) {
            super(fields);
        }

        /** Related entities to embed, e.g. ledger or identity. */
        public List<String> include() {
            return listed(get("include"), x -> textOf(x));
        }

        public BalancesGetQuery include(List<String> value) {
            set("include", value);
            return this;
        }

        /** Include balances held by queued transactions. */
        public Boolean withQueued() {
            return (Boolean) get("with_queued");
        }

        public BalancesGetQuery withQueued(Boolean value) {
            set("with_queued", value);
            return this;
        }
    }

    public static final class BalancesAtQuery extends Item {
        public BalancesAtQuery() {}

        BalancesAtQuery(Map<String, Object> fields) {
            super(fields);
        }

        /** Instant to reconstruct the balance at. */
        public OffsetDateTime timestamp() {
            return time(get("timestamp"));
        }

        public BalancesAtQuery timestamp(OffsetDateTime value) {
            set("timestamp", value);
            return this;
        }

        /** Reconstruct lineage from this balance instead of the source. */
        public String fromSource() {
            return textOf(get("from_source"));
        }

        public BalancesAtQuery fromSource(String value) {
            set("from_source", value);
            return this;
        }
    }

    public static final class BalancesSnapshotQuery extends Item {
        public BalancesSnapshotQuery() {}

        BalancesSnapshotQuery(Map<String, Object> fields) {
            super(fields);
        }

        public Long batchSize() {
            return whole(get("batch_size"));
        }

        public BalancesSnapshotQuery batchSize(Long value) {
            set("batch_size", value);
            return this;
        }
    }

    public static final class TransactionsListQuery extends Item {
        public TransactionsListQuery() {}

        TransactionsListQuery(Map<String, Object> fields) {
            super(fields);
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public TransactionsListQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public TransactionsListQuery offset(Long value) {
            set("offset", value);
            return this;
        }

        /** How multiple field_operator filters combine. One of and, or. */
        public String logicalOperator() {
            return textOf(get("logical_operator"));
        }

        public TransactionsListQuery logicalOperator(String value) {
            set("logical_operator", value);
            return this;
        }

        /** Filters by field_operator, as in status_eq or created_at_gte. */
        public TransactionsListQuery filter(String name, Object value) {
            set(name, value);
            return this;
        }
    }

    public static final class TransactionsRecoverQuery extends Item {
        public TransactionsRecoverQuery() {}

        TransactionsRecoverQuery(Map<String, Object> fields) {
            super(fields);
        }

        /** Decimal amount above which queued transactions are recovered. */
        public String threshold() {
            return textOf(get("threshold"));
        }

        public TransactionsRecoverQuery threshold(String value) {
            set("threshold", value);
            return this;
        }
    }

    public static final class IdentitiesListQuery extends Item {
        public IdentitiesListQuery() {}

        IdentitiesListQuery(Map<String, Object> fields) {
            super(fields);
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public IdentitiesListQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public IdentitiesListQuery offset(Long value) {
            set("offset", value);
            return this;
        }

        /** How multiple field_operator filters combine. One of and, or. */
        public String logicalOperator() {
            return textOf(get("logical_operator"));
        }

        public IdentitiesListQuery logicalOperator(String value) {
            set("logical_operator", value);
            return this;
        }

        /** Filters by field_operator, as in status_eq or created_at_gte. */
        public IdentitiesListQuery filter(String name, Object value) {
            set(name, value);
            return this;
        }
    }

    public static final class AccountsListQuery extends Item {
        public AccountsListQuery() {}

        AccountsListQuery(Map<String, Object> fields) {
            super(fields);
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public AccountsListQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public AccountsListQuery offset(Long value) {
            set("offset", value);
            return this;
        }

        /** How multiple field_operator filters combine. One of and, or. */
        public String logicalOperator() {
            return textOf(get("logical_operator"));
        }

        public AccountsListQuery logicalOperator(String value) {
            set("logical_operator", value);
            return this;
        }

        /** Filters by field_operator, as in status_eq or created_at_gte. */
        public AccountsListQuery filter(String name, Object value) {
            set(name, value);
            return this;
        }
    }

    public static final class AccountsGetQuery extends Item {
        public AccountsGetQuery() {}

        AccountsGetQuery(Map<String, Object> fields) {
            super(fields);
        }

        /** Related entities to embed, e.g. ledger or identity. */
        public List<String> include() {
            return listed(get("include"), x -> textOf(x));
        }

        public AccountsGetQuery include(List<String> value) {
            set("include", value);
            return this;
        }
    }

    public static final class HooksListQuery extends Item {
        public HooksListQuery() {}

        HooksListQuery(Map<String, Object> fields) {
            super(fields);
        }

        /** One of PRE_TRANSACTION, POST_TRANSACTION. */
        public String type() {
            return textOf(get("type"));
        }

        public HooksListQuery type(String value) {
            set("type", value);
            return this;
        }
    }

    public static final class ApiKeysListQuery extends Item {
        public ApiKeysListQuery() {}

        ApiKeysListQuery(Map<String, Object> fields) {
            super(fields);
        }

        /** Filter API keys by owner. The master key may read any owner. */
        public String owner() {
            return textOf(get("owner"));
        }

        public ApiKeysListQuery owner(String value) {
            set("owner", value);
            return this;
        }
    }

    public static final class SourcesListQuery extends Item {
        public SourcesListQuery() {}

        SourcesListQuery(Map<String, Object> fields) {
            super(fields);
        }

        /** Filter by active flag; omitted means both. One of true, false. */
        public String active() {
            return textOf(get("active"));
        }

        public SourcesListQuery active(String value) {
            set("active", value);
            return this;
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public SourcesListQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public SourcesListQuery offset(Long value) {
            set("offset", value);
            return this;
        }
    }

    public static final class StatementsListQuery extends Item {
        public StatementsListQuery() {}

        StatementsListQuery(Map<String, Object> fields) {
            super(fields);
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public StatementsListQuery sourceId(String value) {
            set("source_id", value);
            return this;
        }

        public String status() {
            return textOf(get("status"));
        }

        public StatementsListQuery status(String value) {
            set("status", value);
            return this;
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public StatementsListQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public StatementsListQuery offset(Long value) {
            set("offset", value);
            return this;
        }
    }

    public static final class StatementsLinesQuery extends Item {
        public StatementsLinesQuery() {}

        StatementsLinesQuery(Map<String, Object> fields) {
            super(fields);
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public StatementsLinesQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public StatementsLinesQuery offset(Long value) {
            set("offset", value);
            return this;
        }
    }

    public static final class BookUploadForm extends Item {
        public BookUploadForm() {}

        BookUploadForm(Map<String, Object> fields) {
            super(fields);
        }

        public String currency() {
            return textOf(get("currency"));
        }

        public BookUploadForm currency(String value) {
            set("currency", value);
            return this;
        }

        /** 100 for cents. */
        public Long precision() {
            return whole(get("precision"));
        }

        public BookUploadForm precision(Long value) {
            set("precision", value);
            return this;
        }

        public String label() {
            return textOf(get("label"));
        }

        public BookUploadForm label(String value) {
            set("label", value);
            return this;
        }

        /** One of plain, br, us. */
        public String amountFormat() {
            return textOf(get("amount_format"));
        }

        public BookUploadForm amountFormat(String value) {
            set("amount_format", value);
            return this;
        }

        /** A JSON object that says which column is which. */
        public String fieldMap() {
            return textOf(get("field_map"));
        }

        public BookUploadForm fieldMap(String value) {
            set("field_map", value);
            return this;
        }
    }

    public static final class RunsListQuery extends Item {
        public RunsListQuery() {}

        RunsListQuery(Map<String, Object> fields) {
            super(fields);
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public RunsListQuery sourceId(String value) {
            set("source_id", value);
            return this;
        }

        public String status() {
            return textOf(get("status"));
        }

        public RunsListQuery status(String value) {
            set("status", value);
            return this;
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public RunsListQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public RunsListQuery offset(Long value) {
            set("offset", value);
            return this;
        }
    }

    public static final class RunsPairsQuery extends Item {
        public RunsPairsQuery() {}

        RunsPairsQuery(Map<String, Object> fields) {
            super(fields);
        }

        public String status() {
            return textOf(get("status"));
        }

        public RunsPairsQuery status(String value) {
            set("status", value);
            return this;
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public RunsPairsQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public RunsPairsQuery offset(Long value) {
            set("offset", value);
            return this;
        }
    }

    public static final class RunsFindingsQuery extends Item {
        public RunsFindingsQuery() {}

        RunsFindingsQuery(Map<String, Object> fields) {
            super(fields);
        }

        public String status() {
            return textOf(get("status"));
        }

        public RunsFindingsQuery status(String value) {
            set("status", value);
            return this;
        }

        public String kind() {
            return textOf(get("kind"));
        }

        public RunsFindingsQuery kind(String value) {
            set("kind", value);
            return this;
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public RunsFindingsQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public RunsFindingsQuery offset(Long value) {
            set("offset", value);
            return this;
        }
    }

    public static final class RunsCasesQuery extends Item {
        public RunsCasesQuery() {}

        RunsCasesQuery(Map<String, Object> fields) {
            super(fields);
        }

        /** One of open, decided. */
        public String status() {
            return textOf(get("status"));
        }

        public RunsCasesQuery status(String value) {
            set("status", value);
            return this;
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public RunsCasesQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public RunsCasesQuery offset(Long value) {
            set("offset", value);
            return this;
        }
    }

    public static final class AdjustmentsListQuery extends Item {
        public AdjustmentsListQuery() {}

        AdjustmentsListQuery(Map<String, Object> fields) {
            super(fields);
        }

        public String runId() {
            return textOf(get("run_id"));
        }

        public AdjustmentsListQuery runId(String value) {
            set("run_id", value);
            return this;
        }

        public String status() {
            return textOf(get("status"));
        }

        public AdjustmentsListQuery status(String value) {
            set("status", value);
            return this;
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public AdjustmentsListQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public AdjustmentsListQuery offset(Long value) {
            set("offset", value);
            return this;
        }
    }

    public static final class AdjustmentsRulesQuery extends Item {
        public AdjustmentsRulesQuery() {}

        AdjustmentsRulesQuery(Map<String, Object> fields) {
            super(fields);
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public AdjustmentsRulesQuery sourceId(String value) {
            set("source_id", value);
            return this;
        }

        public String kind() {
            return textOf(get("kind"));
        }

        public AdjustmentsRulesQuery kind(String value) {
            set("kind", value);
            return this;
        }

        /** Filter by active flag; omitted means both. One of true, false. */
        public String active() {
            return textOf(get("active"));
        }

        public AdjustmentsRulesQuery active(String value) {
            set("active", value);
            return this;
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public AdjustmentsRulesQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public AdjustmentsRulesQuery offset(Long value) {
            set("offset", value);
            return this;
        }
    }

    public static final class ClosesListQuery extends Item {
        public ClosesListQuery() {}

        ClosesListQuery(Map<String, Object> fields) {
            super(fields);
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public ClosesListQuery sourceId(String value) {
            set("source_id", value);
            return this;
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public ClosesListQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public ClosesListQuery offset(Long value) {
            set("offset", value);
            return this;
        }
    }

    public static final class PaymentsListQuery extends Item {
        public PaymentsListQuery() {}

        PaymentsListQuery(Map<String, Object> fields) {
            super(fields);
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public PaymentsListQuery sourceId(String value) {
            set("source_id", value);
            return this;
        }

        /** One of paid, partially_refunded, refunded, disputed, charges_only, pending, overdue, receivable, failed. */
        public String status() {
            return textOf(get("status"));
        }

        public PaymentsListQuery status(String value) {
            set("status", value);
            return this;
        }

        /** pix, boleto, credit_card, debit_card, card or balance. Others are the provider's own name. */
        public String method() {
            return textOf(get("method"));
        }

        public PaymentsListQuery method(String value) {
            set("method", value);
            return this;
        }

        /** Part of the payment's identifier, or of the reference or description of any of its lines. An amount finds the payments of that gross amount. */
        public String search() {
            return textOf(get("search"));
        }

        public PaymentsListQuery search(String value) {
            set("search", value);
            return this;
        }

        /** First day of the payment, included. */
        public String from() {
            return textOf(get("from"));
        }

        public PaymentsListQuery from(String value) {
            set("from", value);
            return this;
        }

        /** Last day of the payment, included. */
        public String to() {
            return textOf(get("to"));
        }

        public PaymentsListQuery to(String value) {
            set("to", value);
            return this;
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public PaymentsListQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public PaymentsListQuery offset(Long value) {
            set("offset", value);
            return this;
        }
    }

    public static final class PaymentsSummaryQuery extends Item {
        public PaymentsSummaryQuery() {}

        PaymentsSummaryQuery(Map<String, Object> fields) {
            super(fields);
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public PaymentsSummaryQuery sourceId(String value) {
            set("source_id", value);
            return this;
        }

        /** One of paid, partially_refunded, refunded, disputed, charges_only, pending, overdue, receivable, failed. */
        public String status() {
            return textOf(get("status"));
        }

        public PaymentsSummaryQuery status(String value) {
            set("status", value);
            return this;
        }

        /** pix, boleto, credit_card, debit_card, card or balance. Others are the provider's own name. */
        public String method() {
            return textOf(get("method"));
        }

        public PaymentsSummaryQuery method(String value) {
            set("method", value);
            return this;
        }

        /** Part of the payment's identifier, or of the reference or description of any of its lines. An amount finds the payments of that gross amount. */
        public String search() {
            return textOf(get("search"));
        }

        public PaymentsSummaryQuery search(String value) {
            set("search", value);
            return this;
        }

        /** First day of the payment, included. */
        public String from() {
            return textOf(get("from"));
        }

        public PaymentsSummaryQuery from(String value) {
            set("from", value);
            return this;
        }

        /** Last day of the payment, included. */
        public String to() {
            return textOf(get("to"));
        }

        public PaymentsSummaryQuery to(String value) {
            set("to", value);
            return this;
        }
    }

    public static final class PaymentsPilotReportQuery extends Item {
        public PaymentsPilotReportQuery() {}

        PaymentsPilotReportQuery(Map<String, Object> fields) {
            super(fields);
        }

        public String sourceId() {
            return textOf(get("source_id"));
        }

        public PaymentsPilotReportQuery sourceId(String value) {
            set("source_id", value);
            return this;
        }

        public String from() {
            return textOf(get("from"));
        }

        public PaymentsPilotReportQuery from(String value) {
            set("from", value);
            return this;
        }

        public String to() {
            return textOf(get("to"));
        }

        public PaymentsPilotReportQuery to(String value) {
            set("to", value);
            return this;
        }

        /** One of json, markdown, md. */
        public String format() {
            return textOf(get("format"));
        }

        public PaymentsPilotReportQuery format(String value) {
            set("format", value);
            return this;
        }
    }

    public static final class WorkflowsListQuery extends Item {
        public WorkflowsListQuery() {}

        WorkflowsListQuery(Map<String, Object> fields) {
            super(fields);
        }

        public String status() {
            return textOf(get("status"));
        }

        public WorkflowsListQuery status(String value) {
            set("status", value);
            return this;
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public WorkflowsListQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public WorkflowsListQuery offset(Long value) {
            set("offset", value);
            return this;
        }
    }

    public static final class WorkflowsGetQuery extends Item {
        public WorkflowsGetQuery() {}

        WorkflowsGetQuery(Map<String, Object> fields) {
            super(fields);
        }

        /** Definition version. Omitted means the newest active version. */
        public Long version() {
            return whole(get("version"));
        }

        public WorkflowsGetQuery version(Long value) {
            set("version", value);
            return this;
        }
    }

    public static final class WorkflowRunsListQuery extends Item {
        public WorkflowRunsListQuery() {}

        WorkflowRunsListQuery(Map<String, Object> fields) {
            super(fields);
        }

        public String workflowId() {
            return textOf(get("workflow_id"));
        }

        public WorkflowRunsListQuery workflowId(String value) {
            set("workflow_id", value);
            return this;
        }

        public String status() {
            return textOf(get("status"));
        }

        public WorkflowRunsListQuery status(String value) {
            set("status", value);
            return this;
        }

        /** Page size. The default is endpoint-specific (10 or 20). */
        public Long limit() {
            return whole(get("limit"));
        }

        public WorkflowRunsListQuery limit(Long value) {
            set("limit", value);
            return this;
        }

        public Long offset() {
            return whole(get("offset"));
        }

        public WorkflowRunsListQuery offset(Long value) {
            set("offset", value);
            return this;
        }
    }

    public static final class WebhookEndpointsDeliveriesQuery extends Item {
        public WebhookEndpointsDeliveriesQuery() {}

        WebhookEndpointsDeliveriesQuery(Map<String, Object> fields) {
            super(fields);
        }

        /** One of pending, delivered, failed. */
        public String status() {
            return textOf(get("status"));
        }

        public WebhookEndpointsDeliveriesQuery status(String value) {
            set("status", value);
            return this;
        }

        /** The last delivery_id already seen. */
        public String before() {
            return textOf(get("before"));
        }

        public WebhookEndpointsDeliveriesQuery before(String value) {
            set("before", value);
            return this;
        }

        public Long limit() {
            return whole(get("limit"));
        }

        public WebhookEndpointsDeliveriesQuery limit(Long value) {
            set("limit", value);
            return this;
        }
    }
}
