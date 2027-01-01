#nullable enable

using System.Globalization;
using System.Numerics;
using System.Security.Cryptography;
using System.Text;
using System.Text.RegularExpressions;

namespace TractLedger;

/// <summary>
/// The client. It can be used by many threads at once.
/// <code>
/// var tract = new TractClient(key);
/// await tract.Transactions.CreateAsync(new RecordTransaction {
///     PreciseAmount = Money.Minor("150.00"), Precision = 100, Currency = "BRL",
///     Source = "@clientes", Destination = "@caixa", Reference = "pedido-1", Description = "Venda" });
/// </code>
/// </summary>
public sealed class TractClient : Groups
{
    /// <summary>Where Tract runs for whoever does not run their own.</summary>
    public const string Hosted = "https://tractledger.onrender.com";

    /// <summary>Transactions that can be sent again without moving the money twice.</summary>
    public new SafeTransactions Transactions { get; }

    public TractClient(string? apiKey = null)
        : this(new TractOptions { ApiKey = apiKey })
    {
    }

    public TractClient(TractOptions options)
        : this(new Caller(options))
    {
    }

    private TractClient(Caller api)
        : base(api) => Transactions = new SafeTransactions(api);

    /// <summary>
    /// Compares a bank statement with your sales, and says what does not match. The same files twice
    /// change nothing. The account is where the statement is from, and is created when there is none
    /// with this name. amountFormat is plain for 1234.56, br for 1.234,56 and us for 1,234.56.
    /// </summary>
    public async Task<Checked> CheckAsync(Upload statement, Upload sales, string account, string? amountFormat = null, string currency = "BRL", long precision = 100, CancellationToken cancel = default)
    {
        Source? source = null;
        await foreach (var s in Sources.ListAllAsync(new SourcesListQuery { Active = "true" }, cancel).ConfigureAwait(false))
        {
            if (s.Name == account && s.Kind == "file")
            {
                source = s;
                break;
            }
        }
        source ??= await Sources.CreateAsync(new SourceRequest { Name = account, Kind = "file", Currency = currency, Precision = precision, Active = true, Config = new SourceConfig { AmountFormat = amountFormat } }, cancel).ConfigureAwait(false);
        var ingest = await Sources.UploadAsync(source.SourceId!, statement, cancel).ConfigureAwait(false);
        await Book.UploadAsync(sales, new BookUploadForm { Currency = currency, Precision = precision, Label = sales.Name, AmountFormat = amountFormat }, cancel).ConfigureAwait(false);
        var run = await Sources.MatchAsync(source.SourceId!, ingest.RecordCount > 0 ? new RunRequest { IngestId = ingest.IngestId } : new RunRequest(), cancel).ConfigureAwait(false);
        var findings = new List<Finding>();
        await foreach (var finding in Runs.FindingsAllAsync(run.RunId!, new RunsFindingsQuery { Status = "open" }, cancel).ConfigureAwait(false))
        {
            findings.Add(finding);
        }
        return new Checked(run, [.. findings.OrderBy(f => f.Severity switch { "high" => 0, "medium" => 1, _ => 2 })]);
    }
}

/// <summary>What a check found. The findings are what does not match, the worst first.</summary>
public sealed record Checked(Run Run, IReadOnlyList<Finding> Findings)
{
    public bool Balanced => Findings.Count == 0;
}

public sealed class SafeTransactions : Transactions
{
    internal SafeTransactions(Caller api)
        : base(api)
    {
    }

    /// <summary>
    /// Records a transaction. The reference is yours and is taken once, so when the network fails on
    /// the way this sends it again, and answers with the first one if that had arrived.
    /// </summary>
    public override Task<Transaction> CreateAsync(RecordTransaction body, CancellationToken cancel = default)
    {
        var unsure = false;
        return Api.RepeatAsync(true, async () =>
        {
            try
            {
                return await Api.OnceAsync<Transaction>("POST", "/transactions", null, body, null, null, null, cancel).ConfigureAwait(false);
            }
            catch (TractException e) when (unsure && e.Code == "TXN_DUPLICATE_REFERENCE" && body.DryRun != true)
            {
                return await ByReferenceAsync(body.Reference!, cancel).ConfigureAwait(false);
            }
            catch (TractException e) when (e.Unsure)
            {
                unsure = true;
                throw;
            }
        }, cancel);
    }
}

/// <summary>Amounts in minor units, as cents are.</summary>
public static partial class Money
{
    [GeneratedRegex(@"^[0-9]+(\.[0-9]+)?\z")]
    private static partial Regex Amount();

    /// <summary>Reads a decimal text: Money.Minor("150.00") is 15000. It takes a text because 0.1 + 0.2 is not 0.3 in a double.</summary>
    public static BigInteger Minor(string value, int precision = 100)
    {
        if (!Amount().IsMatch(value))
        {
            throw new FormatException($"\"{value}\" is not an amount. Write it as \"1234.56\"");
        }
        var parts = value.Split('.');
        var places = precision.ToString(CultureInfo.InvariantCulture).Length - 1;
        var fraction = parts.Length > 1 ? parts[1].TrimEnd('0') : "";
        if (fraction.Length > places)
        {
            throw new FormatException($"\"{value}\" has more than {places} decimal places");
        }
        return BigInteger.Parse(parts[0] + fraction.PadRight(places, '0'), CultureInfo.InvariantCulture);
    }

    /// <summary>Writes minor units as a decimal text: Money.Plain(15000) is "150.00".</summary>
    public static string Plain(BigInteger minor, int precision = 100)
    {
        var places = precision.ToString(CultureInfo.InvariantCulture).Length - 1;
        var digits = BigInteger.Abs(minor).ToString(CultureInfo.InvariantCulture).PadLeft(places + 1, '0');
        return (minor.Sign < 0 ? "-" : "") + digits[..^places] + (places > 0 ? "." + digits[^places..] : "");
    }
}

/// <summary>Notices that Tract sends to your system.</summary>
public static class Webhooks
{
    /// <summary>
    /// Says whether a notice of a server you run is from it and recent: at most five minutes old, unless told otherwise. Do not act on one
    /// that is not. payload is the body exactly as it came, and the other two are the headers
    /// X-Tract-Signature and X-Tract-Timestamp.
    /// </summary>
    public static bool Verify(byte[] payload, string? signature, string? timestamp, string secret, TimeSpan? tolerance = null)
    {
        ArgumentException.ThrowIfNullOrEmpty(secret); // Without one, anybody could sign.
        if (signature is not { Length: 64 } || !signature.All(char.IsAsciiHexDigitLower)
            || timestamp is not { Length: > 0 and < 13 } || !timestamp.All(char.IsAsciiDigit))
        {
            return false;
        }
        var age = DateTimeOffset.UtcNow.ToUnixTimeSeconds() - long.Parse(timestamp, CultureInfo.InvariantCulture);
        if (Math.Abs(age) > (tolerance ?? TimeSpan.FromMinutes(5)).TotalSeconds)
        {
            return false;
        }
        var signed = Encoding.ASCII.GetBytes(timestamp + ".").Concat(payload).ToArray();
        return CryptographicOperations.FixedTimeEquals(HMACSHA256.HashData(Encoding.UTF8.GetBytes(secret), signed), Convert.FromHexString(signature));
    }

    /// <summary>
    /// Says whether an event sent to an address of your account is from Tract and recent: at most five minutes old, unless
    /// told otherwise. Do not act on one that is not. payload is the body exactly as it came, the next three are the headers
    /// webhook-id, webhook-timestamp and webhook-signature, and secret is what the address got when it was created.
    /// </summary>
    public static bool VerifyEvent(byte[] payload, string? id, string? timestamp, string? signature, string secret, TimeSpan? tolerance = null)
    {
        const string prefix = "whsec_";
        if (secret is null || secret.Length == prefix.Length || !secret.StartsWith(prefix, StringComparison.Ordinal))
        {
            throw new ArgumentException("VerifyEvent needs the secret of the address, which starts with whsec_", nameof(secret));
        }
        if (string.IsNullOrEmpty(id) || signature is null || timestamp is not { Length: > 0 and < 13 } || !timestamp.All(char.IsAsciiDigit))
        {
            return false;
        }
        var age = DateTimeOffset.UtcNow.ToUnixTimeSeconds() - long.Parse(timestamp, CultureInfo.InvariantCulture);
        if (Math.Abs(age) > (tolerance ?? TimeSpan.FromMinutes(5)).TotalSeconds)
        {
            return false;
        }
        var signed = Encoding.UTF8.GetBytes($"{id}.{timestamp}.").Concat(payload).ToArray();
        var expected = Encoding.UTF8.GetBytes("v1," + Convert.ToBase64String(HMACSHA256.HashData(Convert.FromBase64String(secret[prefix.Length..]), signed)));
        // There may be more than one, as when a secret is being replaced.
        return signature.Split(' ').Count(one => CryptographicOperations.FixedTimeEquals(expected, Encoding.UTF8.GetBytes(one))) > 0;
    }
}
