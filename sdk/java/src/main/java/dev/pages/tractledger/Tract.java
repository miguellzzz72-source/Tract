package dev.pages.tractledger;

import dev.pages.tractledger.Model.*;
import java.time.Duration;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.Map;

/**
 * The client. It can be used by many threads at once.
 *
 * <pre>{@code
 * Tract tract = new Tract(System.getenv("TRACT_API_KEY"));
 * tract.transactions.create(new RecordTransaction()
 *     .preciseAmount(Money.minor("150.00", 100)).precision(100L).currency("BRL")
 *     .source("@clientes").destination("@caixa").reference("pedido-1").description("Venda"));
 * }</pre>
 */
public final class Tract extends Groups {
    /** Where Tract runs for whoever does not run their own. */
    public static final String HOSTED = "https://tractledger.onrender.com";

    /** Transactions that can be sent again without moving the money twice. */
    public final SafeTransactions transactions;

    /** Reads the key from TRACT_API_KEY and the address from TRACT_URL. */
    public Tract() {
        this(new Config());
    }

    /** A key created at "Chaves de API" in the app. */
    public Tract(String apiKey) {
        this(new Config().apiKey(apiKey));
    }

    public Tract(Config config) {
        this(new Caller(config));
    }

    private Tract(Caller api) {
        super(api);
        transactions = new SafeTransactions(api);
    }

    /** How to reach Tract. What is not said has a default. */
    public static final class Config {
        String apiKey;
        String url;
        int maxRetries = 2;
        Duration timeout = Duration.ofSeconds(60);
        boolean allowInsecure;

        public Config apiKey(String value) {
            apiKey = value;
            return this;
        }

        public Config url(String value) {
            url = value;
            return this;
        }

        /** How many times a request is made again when the server could not take it. 2 by default. */
        public Config maxRetries(int value) {
            maxRetries = value;
            return this;
        }

        /** How long one try may take. 60 seconds by default. */
        public Config timeout(Duration value) {
            timeout = value;
            return this;
        }

        /** Lets the key travel without HTTPS to a server that is not this computer. */
        public Config allowInsecure() {
            allowInsecure = true;
            return this;
        }
    }

    public static final class SafeTransactions extends Transactions {
        SafeTransactions(Caller api) {
            super(api);
        }

        /**
         * Records a transaction. The reference is yours and is taken once, so when the network fails
         * on the way this sends it again, and answers with the first one if that had arrived.
         */
        @Override
        public Transaction create(RecordTransaction body) {
            boolean[] unsure = {false};
            return api.repeat(true, () -> {
                try {
                    return new Transaction(Item.objectOf(api.once("POST", "/transactions", null, body, null, null)));
                } catch (TractException e) {
                    if (unsure[0] && e.code().equals("TXN_DUPLICATE_REFERENCE") && !Boolean.TRUE.equals(body.dryRun())) return byReference(body.reference());
                    unsure[0] |= e.unsure();
                    throw e;
                }
            });
        }
    }

    /** What {@link #check} found. The findings are what does not match, the worst first. */
    public record Checked(Run run, List<Finding> findings) {
        public boolean balanced() {
            return findings.isEmpty();
        }
    }

    /** Compares two files in reais. See {@link #check(Upload, Upload, String, String, long, String)}. */
    public Checked check(Upload statement, Upload sales, String account, String amountFormat) {
        return check(statement, sales, account, "BRL", 100, amountFormat);
    }

    /**
     * Compares a bank statement with your sales, and says what does not match. The same files twice
     * change nothing.
     *
     * @param account where the statement is from. It is created when there is none with this name
     * @param amountFormat plain for 1234.56, br for 1.234,56, us for 1,234.56, or null
     */
    public Checked check(Upload statement, Upload sales, String account, String currency, long precision, String amountFormat) {
        Source source = null;
        for (Source s : sources.listAll(new SourcesListQuery().active("true"))) {
            if (account.equals(s.name()) && "file".equals(s.kind())) {
                source = s;
                break;
            }
        }
        if (source == null) {
            source = sources.create(new SourceRequest().name(account).kind("file").currency(currency).precision(precision).active(true)
                    .config(new SourceConfig().amountFormat(amountFormat)));
        }
        Ingest ingest = sources.upload(source.sourceId(), statement);
        book.upload(sales, new BookUploadForm().currency(currency).precision(precision).label(sales.name()).amountFormat(amountFormat));
        boolean fresh = ingest.recordCount() != null && ingest.recordCount() > 0;
        Run run = sources.match(source.sourceId(), fresh ? new RunRequest().ingestId(ingest.ingestId()) : new RunRequest());
        List<Finding> findings = new ArrayList<>();
        runs.findingsAll(run.runId(), new RunsFindingsQuery().status("open")).forEach(findings::add);
        Map<String, Integer> weight = Map.of("high", 0, "medium", 1);
        findings.sort(Comparator.comparingInt(f -> weight.getOrDefault(String.valueOf(f.severity()), 2)));
        return new Checked(run, List.copyOf(findings));
    }
}
