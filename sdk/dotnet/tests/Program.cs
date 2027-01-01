// The tests, without a test library: it ends badly when one fails.
using System.Net;
using System.Numerics;
using System.Security.Cryptography;
using System.Text;
using TractLedger;

var failed = 0;

async Task Test(string name, Func<Task> test)
{
    try
    {
        await test();
        Console.WriteLine($"ok   {name}");
    }
    catch (Exception e)
    {
        failed++;
        Console.WriteLine($"FAIL {name}\n{e}");
    }
}

static void Same<T>(T got, T want)
{
    if (!EqualityComparer<T>.Default.Equals(got, want))
    {
        throw new InvalidOperationException($"got {got}, want {want}");
    }
}

static async Task<E> Refused<E>(Func<Task> test)
    where E : Exception
{
    try
    {
        await test();
    }
    catch (E e)
    {
        return e;
    }
    throw new InvalidOperationException("it was accepted");
}

static TractClient Client(Fake fake) => new(new TractOptions { ApiKey = "segredo", Url = "http://localhost:1/", Handler = fake });
static RecordTransaction Sale() => new() { PreciseAmount = Money.Minor("150.00"), Precision = 100, Currency = "BRL", Source = "@a", Destination = "@b", Reference = "r1", Description = "x" };
var taken = new Answer(409, """{"error":"no","error_detail":{"code":"TXN_DUPLICATE_REFERENCE","message":"no"}}""");

await Test("a transaction whose answer was lost is not made twice", async () =>
{
    var fake = new Fake(Answer.Drop, taken, new Answer(200, """{"transaction_id":"txn_1"}"""));
    Same((await Client(fake).Transactions.CreateAsync(Sale())).TransactionId, "txn_1");
    Same(string.Join(", ", fake.Asked.Select(a => a.What)), "POST /transactions, POST /transactions, GET /transactions/reference/r1");
    Same(fake.Asked[0].Key, "segredo");
});
await Test("a reference used before is an error", async () =>
{
    var fake = new Fake(taken);
    var e = await Refused<TractException>(() => Client(fake).Transactions.CreateAsync(Sale()));
    Same((e.Code, e.Status, fake.Asked.Count), ("TXN_DUPLICATE_REFERENCE", 409, 1));
});
await Test("only what is safe is tried again", async () =>
{
    var broken = new Fake(Answer.Drop);
    Same((await Refused<TractException>(() => Client(broken).Transactions.RefundAsync("txn_1"))).Code, "NETWORK");
    Same(broken.Asked.Count, 1);
    Same((await Client(new Fake(new Answer(503, "down"), new Answer(201, """{"transaction_id":"txn_2"}"""))).Transactions.RefundAsync("txn_1")).TransactionId, "txn_2");
    Same((await Client(new Fake(new Answer(502, "<html>"), new Answer(200, """{"ledger_id":"ldg_1"}"""))).Ledgers.GetAsync("ldg_1")).LedgerId, "ldg_1");
});
await Test("lists go on until a page comes short", async () =>
{
    var fake = new Fake(new Answer(200, """[{"transaction_id":"1"},{"transaction_id":"2"}]"""), new Answer(200, """[{"transaction_id":"3"}]"""));
    var ids = new List<string?>();
    await foreach (var t in Client(fake).Transactions.ListAllAsync(new TransactionsListQuery { Limit = 2, Filters = { ["status_eq"] = "APPLIED" } }))
    {
        ids.Add(t.TransactionId);
    }
    Same(string.Join(',', ids), "1,2,3");
    Same(fake.Asked[1].What, "GET /transactions?status_eq=APPLIED&limit=2&offset=2");
    Same((await Client(new Fake(new Answer(200, "null"))).Ledgers.ListAsync()).Count, 0);
});
await Test("money keeps every digit", async () =>
{
    Same(Money.Minor("1234.5"), 123450);
    Same(Money.Minor("10.0", 1), 10);
    Same(Money.Plain(-5), "-0.05");
    Same(Money.Plain(BigInteger.Parse("9007199254740993123")), "90071992547409931.23");
    foreach (var bad in new[] { "1,50", "-1", "1.", "", "abc", "1e3", "1.234", "1\n" })
    {
        await Refused<FormatException>(() => Task.FromResult(Money.Minor(bad)));
    }
    var huge = BigInteger.Parse("90071992547409931230000");
    var fake = new Fake(new Answer(201, """{"precise_amount":90071992547409931230000,"amount":0.10,"created_at":"2027-01-10T12:00:00Z","new_field":1}"""));
    var sale = Sale();
    sale.PreciseAmount = huge;
    var made = await Client(fake).Transactions.CreateAsync(sale);
    Same(made.PreciseAmount, huge);
    Same(made.Amount, 0.10m);
    Same(made.CreatedAt, new DateTimeOffset(2027, 1, 10, 12, 0, 0, TimeSpan.Zero));
    Same(made.More!["new_field"].GetInt32(), 1);
    Same(fake.Asked[0].Body.Contains("\"precise_amount\":90071992547409931230000,"), true);
    Same(fake.Asked[0].Body.Contains("null"), false);
});
await Test("files go as a form", async () =>
{
    var fake = new Fake(new Answer(201, """{"imported":1}"""));
    Same((await Client(fake).Book.UploadAsync(new Upload("ven\"das\r\n.csv", "data;valor"u8.ToArray()), new BookUploadForm { Currency = "BRL", Precision = 100 })).Imported, 1);
    foreach (var part in new[] { "name=\"currency\"", "\r\n\r\nBRL", "filename=\"ven_das__.csv\"", "data;valor" })
    {
        Same(fake.Asked[0].Body.Contains(part), true);
    }
});
await Test("the key only travels safely, and only to Tract", async () =>
{
    await Refused<ArgumentException>(() => Task.FromResult(new TractClient(new TractOptions { ApiKey = "k", Url = "http://example.com" })));
    await Refused<ArgumentException>(() => Task.FromResult(new TractClient(new TractOptions { ApiKey = "k", Url = "ftp://localhost" })));
    var fake = new Fake(new Answer(200, "{}"));
    await Client(fake).Ledgers.GetAsync("../api-keys?x=1");
    Same(fake.Asked[0].What, "GET /ledgers/..%2Fapi-keys%3Fx%3D1");
    await Refused<ArgumentException>(() => Client(fake).Ledgers.GetAsync(""));
    await Refused<ArgumentException>(() => Client(fake).Ledgers.GetAsync(".."));

    // The real one, in front of a server that sends it somewhere else.
    // A port picked at random may be taken, so a busy one is not the end of it.
    static (HttpListener, int) Listen()
    {
        for (var left = 20; ; left--)
        {
            var port = Random.Shared.Next(20000, 32000);
            var server = new HttpListener();
            server.Prefixes.Add($"http://localhost:{port}/");
            try
            {
                server.Start();
                return (server, port);
            }
            catch (HttpListenerException) when (left > 0)
            {
            }
        }
    }
    var (listener, port) = Listen();
    using var server = listener;
    var asked = 0;
    var serving = Task.Run(async () =>
    {
        while (true)
        {
            var context = await server.GetContextAsync();
            asked++;
            context.Response.Redirect($"http://localhost:{port}/elsewhere");
            context.Response.Close();
        }
    });
    var e = await Refused<TractException>(() => new TractClient(new TractOptions { ApiKey = "k", Url = $"http://localhost:{port}" }).Ledgers.ListAsync());
    Same((e.Code, asked), ("HTTP_302", 1));
});
await Test("a stopped request stops", async () =>
{
    using var stop = new CancellationTokenSource(50);
    await Refused<OperationCanceledException>(() => new TractClient(new TractOptions { ApiKey = "k", Url = "http://localhost:1", Handler = new Fake(Answer.Drop), MaxRetries = 50 }).Ledgers.ListAsync(cancel: stop.Token));
});
await Test("a notice is believed only when it is signed and recent", async () =>
{
    static string Sign(string payload, string at) => Convert.ToHexString(HMACSHA256.HashData("chave"u8, Encoding.UTF8.GetBytes($"{at}.{payload}"))).ToLowerInvariant();
    var payload = "{\"a\":1}"u8.ToArray();
    var now = DateTimeOffset.UtcNow.ToUnixTimeSeconds().ToString();
    var old = (DateTimeOffset.UtcNow.ToUnixTimeSeconds() - 600).ToString();
    Same(Webhooks.Verify(payload, Sign("{\"a\":1}", now), now, "chave"), true);
    Same(Webhooks.Verify("{\"a\":2}"u8.ToArray(), Sign("{\"a\":1}", now), now, "chave"), false);
    Same(Webhooks.Verify(payload, Sign("{\"a\":1}", now), now, "outra"), false);
    Same(Webhooks.Verify(payload, Sign("{\"a\":1}", old), old, "chave"), false);
    Same(Webhooks.Verify(payload, null, now, "chave"), false);
    await Refused<ArgumentException>(() => Task.FromResult(Webhooks.Verify(payload, "", now, "")));
});
await Test("an event is believed only when it is signed and recent", async () =>
{
    // The example of standardwebhooks.com, which is old on purpose.
    var body = "{\"test\": 2432232314}"u8.ToArray();
    const string id = "msg_p5jXN8AQM9LWM0D4loKWxJek", at = "1614265330", good = "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE=", secret = "whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw";
    var ever = TimeSpan.FromDays(365_000);
    Same(Webhooks.VerifyEvent(body, id, at, good, secret, ever), true);
    Same(Webhooks.VerifyEvent(body, id, at, "v1,AAAA " + good, secret, ever), true);
    Same(Webhooks.VerifyEvent(body, id, at, good, secret), false);
    Same(Webhooks.VerifyEvent("{}"u8.ToArray(), id, at, good, secret, ever), false);
    Same(Webhooks.VerifyEvent(body, "msg_x", at, good, secret, ever), false);
    Same(Webhooks.VerifyEvent(body, id, at, null, secret, ever), false);
    Same(Webhooks.VerifyEvent(body, id, at, good, "whsec_AAAA", ever), false);
    await Refused<ArgumentException>(() => Task.FromResult(Webhooks.VerifyEvent(body, id, at, good, "chave", ever)));
});

if (Environment.GetEnvironmentVariable("TRACT_URL") is null)
{
    Console.WriteLine("skip a real server: TRACT_URL is not set");
}
else
{
    await Test("a real server", async () =>
    {
        var tract = new TractClient();
        var run = $"net-{DateTimeOffset.UtcNow.ToUnixTimeMilliseconds()}";
        var box = $"@{run}-caixa";
        RecordTransaction Move(string reference, string value) => new()
        {
            PreciseAmount = Money.Minor(value), Precision = 100, Currency = "BRL", Source = $"@{run}-clientes", Destination = box,
            Reference = $"{run}-{reference}", Description = "Venda", SkipQueue = true, AllowOverdraft = true,
        };
        async Task Holds(BigInteger want) => Same((await tract.Balances.ByNameAsync(box, "BRL")).BalanceValue, want);

        var made = await tract.Transactions.CreateAsync(Move("a", "150.00"));
        Same((made.Status, made.PreciseAmount), ("APPLIED", 15000));
        Same((await Refused<TractException>(() => tract.Transactions.CreateAsync(Move("a", "150.00")))).Code, "TXN_DUPLICATE_REFERENCE");
        Same((await tract.Transactions.ByReferenceAsync($"{run}-a")).TransactionId, made.TransactionId);
        await Holds(15000);
        await tract.Transactions.RefundAsync(made.TransactionId!, new() { ["skip_queue"] = true });
        await Holds(0);

        var held = Move("b", "20.00");
        held.Inflight = true;
        var kept = await tract.Transactions.CreateAsync(held);
        Same(kept.Status, "INFLIGHT");
        await tract.Transactions.SettleAsync(kept.TransactionId!, new InflightUpdate { Status = "commit", SkipQueue = true });
        await Holds(2000);

        foreach (var n in new[] { 1, 2, 3 })
        {
            await tract.Transactions.CreateAsync(Move($"c{n}", "1.00"));
        }
        var found = new List<string?>();
        await foreach (var t in tract.Transactions.ListAllAsync(new TransactionsListQuery { Limit = 2, Filters = { ["reference_like"] = $"{run}-c%" } }))
        {
            found.Add(t.Reference);
        }
        Same(string.Join(',', found.Order()), $"{run}-c1,{run}-c2,{run}-c3");

        var sales = $"date;amount;reference;description\n2026-04-01;100.00;{run}-1;Venda 1\n2026-04-02;50.00;{run}-2;Venda 2\n";
        for (var i = 0; i < 2; i++) // The same files change nothing.
        {
            var check = await tract.CheckAsync(new Upload("extrato.csv", Encoding.UTF8.GetBytes(sales + $"2026-04-03;-3.50;{run}-t;Tarifa\n")), new Upload("vendas.csv", Encoding.UTF8.GetBytes(sales)), run, "plain");
            Same(check.Balanced, false);
            Same(string.Join(',', check.Findings.Select(f => $"{f.Kind} {f.Amount}")), "missing_in_ledger -3.50");
        }
    });
}
return failed == 0 ? 0 : 1;

internal sealed record Answer(int Status, string Body)
{
    public static readonly Answer Drop = new(0, "");
}

internal sealed record Asked(string What, string Key, string Body);

/// <summary>Answers each request with the next of the answers, and keeps what was asked.</summary>
internal sealed class Fake(params Answer[] answers) : HttpMessageHandler
{
    private readonly Queue<Answer> _left = new(answers);

    public List<Asked> Asked { get; } = [];

    protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage request, CancellationToken cancel)
    {
        var body = request.Content is null ? "" : await request.Content.ReadAsStringAsync(cancel);
        Asked.Add(new Asked($"{request.Method} {request.RequestUri!.PathAndQuery}", request.Headers.GetValues("X-Tract-Key").Single(), body));
        var answer = _left.Count > 1 ? _left.Dequeue() : _left.Peek();
        return answer == Answer.Drop
            ? throw new HttpRequestException("dropped")
            : new HttpResponseMessage((HttpStatusCode)answer.Status) { Content = new StringContent(answer.Body) };
    }
}
