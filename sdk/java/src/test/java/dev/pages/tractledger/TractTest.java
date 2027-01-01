package dev.pages.tractledger;

import com.sun.net.httpserver.HttpServer;
import dev.pages.tractledger.Model.*;
import java.math.BigDecimal;
import java.math.BigInteger;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.time.OffsetDateTime;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HexFormat;
import java.util.LinkedList;
import java.util.List;
import java.util.Objects;
import java.util.stream.Stream;
import java.util.stream.StreamSupport;
import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;

/** The tests, without a test library: it runs with {@code java}, and ends badly when one fails. */
public final class TractTest {
    private interface Test {
        void run() throws Exception;
    }

    private static int failed;

    private static void test(String name, Test test) {
        try {
            test.run();
            System.out.println("ok   " + name);
        } catch (Throwable e) {
            failed++;
            System.out.println("FAIL " + name);
            e.printStackTrace(System.out);
        }
    }

    static void same(Object got, Object want) {
        if (!Objects.equals(got, want)) throw new AssertionError("got " + got + ", want " + want);
    }

    static TractException refused(Test test) throws Exception {
        try {
            test.run();
        } catch (TractException e) {
            return e;
        }
        throw new AssertionError("it was accepted");
    }

    private static void wrong(Test test) throws Exception {
        try {
            test.run();
        } catch (IllegalArgumentException e) {
            return;
        }
        throw new AssertionError("it was accepted");
    }

    private record Answer(int status, String body, String... headers) {}

    private record Asked(String what, String key, String type, String body) {}

    private static final Answer DROP = new Answer(0, "");
    private static final Answer TAKEN = new Answer(409, "{\"error\":\"no\",\"error_detail\":{\"code\":\"TXN_DUPLICATE_REFERENCE\",\"message\":\"no\"}}");

    /** Answers each request with the next of the answers, and keeps what was asked. */
    private static final class Fake implements AutoCloseable {
        final List<Asked> asked = new ArrayList<>();
        final HttpServer server;
        final Tract tract;

        Fake(Answer... answers) throws Exception {
            LinkedList<Answer> left = new LinkedList<>(Arrays.asList(answers));
            server = HttpServer.create(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0), 0);
            server.createContext("/", x -> {
                var headers = x.getRequestHeaders();
                asked.add(new Asked(x.getRequestMethod() + " " + x.getRequestURI(), headers.getFirst("X-Tract-Key"), headers.getFirst("Content-Type"),
                        new String(x.getRequestBody().readAllBytes(), StandardCharsets.UTF_8)));
                Answer answer = left.size() > 1 ? left.removeFirst() : left.getFirst();
                if (answer == DROP) throw new IllegalStateException("dropped");
                for (int i = 0; i + 1 < answer.headers.length; i += 2) x.getResponseHeaders().add(answer.headers[i], answer.headers[i + 1]);
                byte[] body = answer.body.getBytes(StandardCharsets.UTF_8);
                x.sendResponseHeaders(answer.status, body.length == 0 ? -1 : body.length);
                x.getResponseBody().write(body);
                x.close();
            });
            server.start();
            tract = new Tract(new Tract.Config().apiKey("segredo").url("http://127.0.0.1:" + server.getAddress().getPort() + "/"));
        }

        List<String> whats() {
            return asked.stream().map(Asked::what).toList();
        }

        @Override
        public void close() {
            server.stop(0);
        }
    }

    private static RecordTransaction sale() {
        return new RecordTransaction().preciseAmount(Money.minor("150.00", 100)).precision(100L).currency("BRL")
                .source("@a").destination("@b").reference("r1").description("x");
    }

    private static String sign(String payload, String at) throws Exception {
        Mac mac = Mac.getInstance("HmacSHA256");
        mac.init(new SecretKeySpec("chave".getBytes(StandardCharsets.UTF_8), "HmacSHA256"));
        return HexFormat.of().formatHex(mac.doFinal((at + "." + payload).getBytes(StandardCharsets.UTF_8)));
    }

    public static void main(String[] args) {
        test("a transaction whose answer was lost is not made twice", () -> {
            try (Fake fake = new Fake(DROP, TAKEN, new Answer(200, "{\"transaction_id\":\"txn_1\"}"))) {
                same(fake.tract.transactions.create(sale()).transactionId(), "txn_1");
                same(fake.whats(), List.of("POST /transactions", "POST /transactions", "GET /transactions/reference/r1"));
                same(fake.asked.get(0).key, "segredo");
            }
        });
        test("a reference used before is an error", () -> {
            try (Fake fake = new Fake(TAKEN)) {
                TractException e = refused(() -> fake.tract.transactions.create(sale()));
                same(List.of(e.code(), e.status(), fake.asked.size()), List.of("TXN_DUPLICATE_REFERENCE", 409, 1));
            }
        });
        test("only what is safe is tried again", () -> {
            try (Fake fake = new Fake(DROP)) {
                same(refused(() -> fake.tract.transactions.refund("txn_1", null)).code(), "NETWORK");
                same(fake.asked.size(), 1);
            }
            try (Fake fake = new Fake(new Answer(503, "down"), new Answer(201, "{\"transaction_id\":\"txn_2\"}"))) {
                same(fake.tract.transactions.refund("txn_1", null).transactionId(), "txn_2");
            }
            try (Fake fake = new Fake(new Answer(502, "<html>"), new Answer(200, "{\"ledger_id\":\"ldg_1\"}"))) {
                same(fake.tract.ledgers.get("ldg_1").ledgerId(), "ldg_1");
            }
        });
        test("lists go on until a page comes short", () -> {
            try (Fake fake = new Fake(new Answer(200, "[{\"transaction_id\":\"1\"},{\"transaction_id\":\"2\"}]"), new Answer(200, "[{\"transaction_id\":\"3\"}]"))) {
                List<String> ids = new ArrayList<>();
                for (Transaction t : fake.tract.transactions.listAll(new TransactionsListQuery().limit(2L).filter("status_eq", "APPLIED"))) ids.add(t.transactionId());
                same(ids, List.of("1", "2", "3"));
                same(fake.asked.get(1).what, "GET /transactions?limit=2&status_eq=APPLIED&offset=2");
            }
            try (Fake fake = new Fake(new Answer(200, "null"))) {
                same(fake.tract.ledgers.list(), List.of());
            }
        });
        test("money keeps every digit", () -> {
            same(Money.minor("1234.5", 100), BigInteger.valueOf(123450));
            same(Money.minor("10.0", 1), BigInteger.TEN);
            same(Money.plain(BigInteger.valueOf(-5), 100), "-0.05");
            same(Money.plain(new BigInteger("9007199254740993123"), 100), "90071992547409931.23");
            for (String bad : List.of("1,50", "-1", "1.", "", "abc", "1e3", "1.234")) wrong(() -> Money.minor(bad, 100));
            try (Fake fake = new Fake(new Answer(201, "{\"precise_amount\":90071992547409931230000,\"amount\":0.10,\"created_at\":\"2027-01-10T12:00:00Z\"}"))) {
                Transaction made = fake.tract.transactions.create(sale().preciseAmount(new BigInteger("90071992547409931230000")));
                same(made.preciseAmount(), new BigInteger("90071992547409931230000"));
                same(made.amount(), new BigDecimal("0.10"));
                same(made.createdAt(), OffsetDateTime.parse("2027-01-10T12:00:00Z"));
                same(fake.asked.get(0).body.contains("\"precise_amount\":90071992547409931230000,"), true);
            }
        });
        test("JSON goes and comes back", () -> {
            String text = "{\"a\":\"\\\"\\\\\\u000a\\u0001é😀\",\"b\":[1,-2.50,true,{}],\"c\":{\"d\":[]}}";
            same(Json.write(Json.read(text)), text);
            same(Json.read(" [null , \"\\u00e9\\/\" ] "), Arrays.asList(null, "é/"));
            for (String bad : List.of("", "{", "[1,]", "{\"a\"}", "tru", "\"a", "1 2", "{a:1}", "\"\\x\"", "--1", "[".repeat(5000))) wrong(() -> Json.read(bad));
            wrong(() -> Json.write(List.of(0.1)));
        });
        test("files go as a form", () -> {
            try (Fake fake = new Fake(new Answer(201, "{\"imported\":1}"))) {
                same(fake.tract.book.upload(new Upload("ven\"das\r\n.csv", "data;valor".getBytes()), new BookUploadForm().currency("BRL").precision(100L)).imported(), 1L);
                Asked sent = fake.asked.get(0);
                for (String part : List.of("name=\"currency\"\r\n\r\nBRL", "filename=\"ven_das__.csv\"", "data;valor")) same(sent.body.contains(part), true);
                same(sent.type.startsWith("multipart/form-data; boundary="), true);
            }
        });
        test("the key only travels safely, and only to Tract", () -> {
            wrong(() -> new Tract(new Tract.Config().apiKey("k").url("http://example.com")));
            wrong(() -> new Tract(new Tract.Config().apiKey("k").url("ftp://localhost")));
            try (Fake other = new Fake(new Answer(200, "[]")); Fake fake = new Fake(new Answer(302, "", "Location", "http://127.0.0.1:" + other.server.getAddress().getPort() + "/"))) {
                same(refused(() -> fake.tract.ledgers.list()).code(), "HTTP_302");
                same(other.asked.size(), 0);
            }
            try (Fake fake = new Fake(new Answer(200, "{}"))) {
                fake.tract.ledgers.get("../api-keys?x=1");
                same(fake.asked.get(0).what, "GET /ledgers/..%2Fapi-keys%3Fx%3D1");
                wrong(() -> fake.tract.ledgers.get(""));
                wrong(() -> fake.tract.ledgers.get(".."));
            }
        });
        test("a notice is believed only when it is signed and recent", () -> {
            byte[] payload = "{\"a\":1}".getBytes();
            String now = String.valueOf(Instant.now().getEpochSecond()), old = String.valueOf(Instant.now().getEpochSecond() - 600);
            same(Webhooks.verify(payload, sign("{\"a\":1}", now), now, "chave"), true);
            same(Webhooks.verify("{\"a\":2}".getBytes(), sign("{\"a\":1}", now), now, "chave"), false);
            same(Webhooks.verify(payload, sign("{\"a\":1}", now), now, "outra"), false);
            same(Webhooks.verify(payload, sign("{\"a\":1}", old), old, "chave"), false);
            same(Webhooks.verify(payload, null, now, "chave"), false);
            wrong(() -> Webhooks.verify(payload, "", now, ""));
        });
        test("an event is believed only when it is signed and recent", () -> {
            // The example of standardwebhooks.com, which is old on purpose.
            byte[] body = "{\"test\": 2432232314}".getBytes();
            String id = "msg_p5jXN8AQM9LWM0D4loKWxJek", at = "1614265330", good = "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE=", secret = "whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw";
            java.time.Duration ever = java.time.Duration.ofDays(365_000);
            same(Webhooks.verifyEvent(body, id, at, good, secret, ever), true);
            same(Webhooks.verifyEvent(body, id, at, "v1,AAAA " + good, secret, ever), true);
            same(Webhooks.verifyEvent(body, id, at, good, secret), false);
            same(Webhooks.verifyEvent("{}".getBytes(), id, at, good, secret, ever), false);
            same(Webhooks.verifyEvent(body, "msg_x", at, good, secret, ever), false);
            same(Webhooks.verifyEvent(body, id, at, null, secret, ever), false);
            same(Webhooks.verifyEvent(body, id, at, good, "whsec_AAAA", ever), false);
            wrong(() -> Webhooks.verifyEvent(body, id, at, good, "chave", ever));
        });
        if (System.getenv("TRACT_URL") != null) test("a real server", TractTest::live);
        else System.out.println("skip a real server: TRACT_URL is not set");
        if (failed > 0) System.exit(1);
    }

    /** The key is of an account. */
    private static void live() {
        Tract tract = new Tract();
        String run = "java-" + System.currentTimeMillis();
        String box = "@" + run + "-caixa";
        java.util.function.BiFunction<String, String, RecordTransaction> move = (reference, value) -> new RecordTransaction().preciseAmount(Money.minor(value, 100))
                .precision(100L).currency("BRL").source("@" + run + "-clientes").destination(box).reference(run + "-" + reference).description("Venda")
                .skipQueue(true).allowOverdraft(true);

        Transaction made = tract.transactions.create(move.apply("a", "150.00"));
        same(List.of(made.status(), made.preciseAmount()), List.of("APPLIED", BigInteger.valueOf(15000)));
        try {
            same(refused(() -> tract.transactions.create(move.apply("a", "150.00"))).code(), "TXN_DUPLICATE_REFERENCE");
        } catch (Exception e) {
            throw new AssertionError(e);
        }
        same(tract.transactions.byReference(run + "-a").transactionId(), made.transactionId());
        same(tract.balances.byName(box, "BRL").balance(), BigInteger.valueOf(15000));
        tract.transactions.refund(made.transactionId(), java.util.Map.of("skip_queue", true));
        same(tract.balances.byName(box, "BRL").balance(), BigInteger.ZERO);

        Transaction held = tract.transactions.create(move.apply("b", "20.00").inflight(true));
        same(held.status(), "INFLIGHT");
        tract.transactions.settle(held.transactionId(), new InflightUpdate().status("commit").skipQueue(true));
        same(tract.balances.byName(box, "BRL").balance(), BigInteger.valueOf(2000));

        List<String> want = Stream.of("c1", "c2", "c3").map(r -> tract.transactions.create(move.apply(r, "1.00")).reference()).toList();
        same(StreamSupport.stream(tract.transactions.listAll(new TransactionsListQuery().limit(2L).filter("reference_like", run + "-c%")).spliterator(), false)
                .map(Transaction::reference).sorted().toList(), want);

        String sales = "date;amount;reference;description\n2026-06-01;100.00;" + run + "-1;Venda 1\n2026-06-02;50.00;" + run + "-2;Venda 2\n";
        for (int i = 0; i < 2; i++) { // The same files change nothing.
            Tract.Checked found = tract.check(new Upload("extrato.csv", (sales + "2026-06-03;-3.50;" + run + "-t;Tarifa\n").getBytes()), new Upload("vendas.csv", sales.getBytes()), run, "plain");
            same(found.balanced(), false);
            same(found.findings().stream().map(f -> f.kind() + " " + f.amount()).toList(), List.of("missing_in_ledger -3.50"));
        }
    }
}
