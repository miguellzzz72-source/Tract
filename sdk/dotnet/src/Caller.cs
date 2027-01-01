#nullable enable

using System.Globalization;
using System.Net.Http.Headers;
using System.Numerics;
using System.Reflection;
using System.Runtime.CompilerServices;
using System.Text;
using System.Text.Json;
using System.Text.Json.Serialization;

namespace TractLedger;

/// <summary>How to reach Tract. What is not said has a default.</summary>
public sealed class TractOptions
{
    /// <summary>A key created at "Chaves de API" in the app. Read from TRACT_API_KEY when left out.</summary>
    public string? ApiKey { get; set; }

    /// <summary>Where Tract is. Read from TRACT_URL when left out, and then the hosted app.</summary>
    public string? Url { get; set; }

    /// <summary>How many times a request is made again when the server could not take it.</summary>
    public int MaxRetries { get; set; } = 2;

    /// <summary>How long one try may take.</summary>
    public TimeSpan Timeout { get; set; } = TimeSpan.FromSeconds(60);

    /// <summary>Lets the key travel without HTTPS to a server that is not this computer.</summary>
    public bool AllowInsecure { get; set; }

    /// <summary>What makes the requests, for tests or a proxy. It must not follow redirects.</summary>
    public HttpMessageHandler? Handler { get; set; }
}

/// <summary>A file to send.</summary>
public sealed record Upload(string Name, byte[] Data)
{
    public static Upload From(string path) => new(Path.GetFileName(path), File.ReadAllBytes(path));
}

/// <summary>What the server answered when it did not do what was asked.</summary>
public sealed class TractException : Exception
{
    internal TractException(int status, string code, string message, string? body = null, TimeSpan? retryAfter = null, Exception? inner = null)
        : base($"{code}: {message}", inner)
    {
        Status = status;
        Code = code;
        Body = body;
        RetryAfter = retryAfter;
    }

    /// <summary>0 when no answer came.</summary>
    public int Status { get; }

    /// <summary>It does not change between versions, as in TXN_INSUFFICIENT_FUNDS. NETWORK and TIMEOUT are this library's.</summary>
    public string Code { get; }

    /// <summary>The whole answer.</summary>
    public string? Body { get; }

    internal TimeSpan? RetryAfter { get; }

    /// <summary>Nobody knows whether the server did it.</summary>
    internal bool Unsure => Status is 0 or 500 or 502 or 504;
}

/// <summary>An amount in minor units has no largest value, and JSON writes it as a number.</summary>
internal sealed class WholeNumber : JsonConverter<BigInteger>
{
    public override BigInteger Read(ref Utf8JsonReader reader, Type type, JsonSerializerOptions options)
    {
        using var number = JsonDocument.ParseValue(ref reader);
        return BigInteger.Parse(number.RootElement.GetRawText(), NumberStyles.AllowLeadingSign, CultureInfo.InvariantCulture);
    }

    public override void Write(Utf8JsonWriter writer, BigInteger value, JsonSerializerOptions options) =>
        writer.WriteRawValue(value.ToString(CultureInfo.InvariantCulture));
}

/// <summary>Makes the requests of one key: with a time limit, and more than one try when that is safe.</summary>
internal sealed class Caller
{
    internal static readonly JsonSerializerOptions Json = new()
    {
        DefaultIgnoreCondition = JsonIgnoreCondition.WhenWritingNull,
        Converters = { new WholeNumber() },
    };

    private readonly HttpClient _http;
    private readonly string _url;
    private readonly string _key;
    private readonly int _retries;
    private readonly TimeSpan _timeout;

    internal Caller(TractOptions options)
    {
        _key = First(options.ApiKey, Environment.GetEnvironmentVariable("TRACT_API_KEY"))
            ?? throw new ArgumentException("Tract needs an API key: new TractClient(key) or TRACT_API_KEY");
        _url = First(options.Url, Environment.GetEnvironmentVariable("TRACT_URL"), TractClient.Hosted)!.TrimEnd('/');
        if (!Uri.TryCreate(_url, UriKind.Absolute, out var address) || address.Scheme is not ("http" or "https"))
        {
            throw new ArgumentException($"{_url} is not an address");
        }
        if (address.Scheme != "https" && !address.IsLoopback && !address.Host.EndsWith(".localhost", StringComparison.Ordinal) && !options.AllowInsecure)
        {
            throw new ArgumentException($"{_url} is not HTTPS, and the key would be readable on the way. Set AllowInsecure if that is meant");
        }
        _retries = options.MaxRetries;
        _timeout = options.Timeout;
        // The key goes to the address it was given for and to no other.
        _http = new HttpClient(options.Handler ?? new SocketsHttpHandler { AllowAutoRedirect = false, UseCookies = false, PooledConnectionLifetime = TimeSpan.FromMinutes(5) })
        {
            Timeout = System.Threading.Timeout.InfiniteTimeSpan,
        };
    }

    private static string? First(params string?[] values) => Array.Find(values, v => !string.IsNullOrWhiteSpace(v));

    /// <summary>One piece of a path, out of an id with whatever is in it.</summary>
    internal static string Seg(string id) =>
        id is null or "" or "." or ".." ? throw new ArgumentException($"\"{id}\" is not an id") : Uri.EscapeDataString(id);

    internal Task CallAsync(string method, string path, object? query = null, object? body = null, Upload? file = null, object? form = null, CancellationToken cancel = default) =>
        CallAsync<JsonElement?>(method, path, query, body, file, form, null, cancel);

    internal Task<T> CallAsync<T>(string method, string path, object? query = null, object? body = null, Upload? file = null, object? form = null, (long Limit, long Offset)? page = null, CancellationToken cancel = default) =>
        RepeatAsync(method != "POST", () => OnceAsync<T>(method, path, query, body, file, form, page, cancel), cancel);

    /// <summary>Tries again what failed, when that is safe.</summary>
    internal async Task<T> RepeatAsync<T>(bool repeatable, Func<Task<T>> once, CancellationToken cancel)
    {
        for (var attempt = 0; ; attempt++)
        {
            try
            {
                return await once().ConfigureAwait(false);
            }
            // 429 and 503 say that nothing was done. After any other failure nobody knows, so only
            // what can be done twice is done again.
            catch (TractException e) when (attempt < _retries && (e.Status is 429 or 503 || (repeatable && e.Unsure)))
            {
                var wait = e.RetryAfter ?? TimeSpan.FromMilliseconds(500 * Math.Pow(2, attempt) * (0.5 + (Random.Shared.NextDouble() / 2)));
                await Task.Delay(wait, cancel).ConfigureAwait(false);
            }
        }
    }

    internal async Task<T> OnceAsync<T>(string method, string path, object? query, object? body, Upload? file, object? form, (long Limit, long Offset)? page, CancellationToken cancel)
    {
        using var request = new HttpRequestMessage(new HttpMethod(method), _url + path + Search(query, page));
        request.Headers.Add("X-Tract-Key", _key);
        request.Headers.Accept.Add(new MediaTypeWithQualityHeaderValue("application/json"));
        if (file is not null)
        {
            request.Content = Multipart(file, form);
        }
        else if (body is not null)
        {
            request.Content = new StringContent(JsonSerializer.Serialize(body, body.GetType(), Json), Encoding.UTF8, "application/json");
        }

        using var limit = CancellationTokenSource.CreateLinkedTokenSource(cancel);
        limit.CancelAfter(_timeout);
        HttpResponseMessage response;
        string text;
        try
        {
            response = await _http.SendAsync(request, limit.Token).ConfigureAwait(false);
            text = await response.Content.ReadAsStringAsync(limit.Token).ConfigureAwait(false);
        }
        catch (OperationCanceledException e) when (!cancel.IsCancellationRequested)
        {
            throw new TractException(0, "TIMEOUT", "Tract took too long to answer", inner: e);
        }
        catch (Exception e) when (e is HttpRequestException or IOException)
        {
            throw new TractException(0, "NETWORK", "Tract could not be reached", inner: e);
        }

        using (response)
        {
            var status = (int)response.StatusCode;
            if (status is < 200 or >= 300)
            {
                throw Failure(response, status, text);
            }
            try
            {
                var answer = string.IsNullOrWhiteSpace(text) ? default : JsonSerializer.Deserialize<T>(text, Json);
                return answer ?? Nothing<T>();
            }
            catch (JsonException e)
            {
                throw new TractException(status, "NETWORK", "the answer is not what Tract sends", text, inner: e);
            }
        }
    }

    /// <summary>A list that is null in the answer is an empty one.</summary>
    private static T Nothing<T>() => typeof(T).IsGenericType && typeof(T).GetGenericTypeDefinition() == typeof(List<>) ? Activator.CreateInstance<T>() : default!;

    private static TractException Failure(HttpResponseMessage response, int status, string text)
    {
        string? code = null, message = null;
        try
        {
            using var body = JsonDocument.Parse(text);
            if (body.RootElement.ValueKind == JsonValueKind.Object)
            {
                if (body.RootElement.TryGetProperty("error_detail", out var detail) && detail.ValueKind == JsonValueKind.Object)
                {
                    code = Text(detail, "code");
                    message = Text(detail, "message");
                }
                message ??= Text(body.RootElement, "error");
            }
        }
        catch (JsonException)
        {
            // Something in the middle answered. Its status still says what happened.
        }
        TimeSpan? after = response.Headers.RetryAfter?.Delta is { } delta ? TimeSpan.FromSeconds(Math.Min(delta.TotalSeconds, 30)) : null;
        return new TractException(status, code ?? $"HTTP_{status}", message ?? $"HTTP {status}", text, after);
    }

    private static string? Text(JsonElement of, string name) => of.TryGetProperty(name, out var value) && value.ValueKind == JsonValueKind.String ? value.GetString() : null;

    /// <summary>The fields of a query or a form that were set, by their names in the API.</summary>
    private static IEnumerable<(string Name, string Value)> Fields(object? from)
    {
        if (from is null)
        {
            yield break;
        }
        foreach (var property in from.GetType().GetProperties())
        {
            var value = property.GetValue(from);
            if (property.GetCustomAttribute<JsonPropertyNameAttribute>()?.Name is { } name && value is not null)
            {
                foreach (var one in value is IEnumerable<string> many ? many : [Plain(value)])
                {
                    yield return (name, one);
                }
            }
            else if (value is Dictionary<string, object> filters)
            {
                foreach (var (field, wanted) in filters)
                {
                    yield return (field, Plain(wanted));
                }
            }
        }
    }

    private static string Plain(object value) => value switch
    {
        bool b => b ? "true" : "false",
        DateTimeOffset t => t.ToString("O", CultureInfo.InvariantCulture),
        DateTime t => t.ToUniversalTime().ToString("O", CultureInfo.InvariantCulture),
        IFormattable f => f.ToString(null, CultureInfo.InvariantCulture),
        _ => value.ToString() ?? "",
    };

    private static string Search(object? query, (long Limit, long Offset)? page)
    {
        var fields = Fields(query).Where(f => page is null || f.Name is not ("limit" or "offset")).ToList();
        if (page is { } p)
        {
            fields.Add(("limit", Plain(p.Limit)));
            fields.Add(("offset", Plain(p.Offset)));
        }
        return fields.Count == 0 ? "" : "?" + string.Join('&', fields.Select(f => $"{Uri.EscapeDataString(f.Name)}={Uri.EscapeDataString(f.Value)}"));
    }

    /// <summary>Written by hand, because .NET puts quotes inside the file's name that others do not take off.</summary>
    private static ByteArrayContent Multipart(Upload file, object? form)
    {
        var edge = Guid.NewGuid().ToString("N");
        var head = new StringBuilder();
        foreach (var (name, value) in Fields(form))
        {
            head.Append(CultureInfo.InvariantCulture, $"--{edge}\r\nContent-Disposition: form-data; name=\"{name}\"\r\n\r\n{value}\r\n");
        }
        var safe = new string(file.Name.Select(c => c is '"' or '\\' or '\r' or '\n' ? '_' : c).ToArray());
        head.Append(CultureInfo.InvariantCulture, $"--{edge}\r\nContent-Disposition: form-data; name=\"file\"; filename=\"{safe}\"\r\nContent-Type: application/octet-stream\r\n\r\n");
        var content = new ByteArrayContent([.. Encoding.UTF8.GetBytes(head.ToString()), .. file.Data, .. Encoding.UTF8.GetBytes($"\r\n--{edge}--\r\n")]);
        content.Headers.ContentType = MediaTypeHeaderValue.Parse($"multipart/form-data; boundary={edge}");
        return content;
    }

    /// <summary>Asks for one page after the other until one comes short.</summary>
    internal static async IAsyncEnumerable<T> PagesAsync<T>(long? limit, Func<long, long, Task<List<T>>> ask, [EnumeratorCancellation] CancellationToken cancel)
    {
        var size = limit ?? 100;
        for (long offset = 0; ; offset += size)
        {
            cancel.ThrowIfCancellationRequested();
            var page = await ask(size, offset).ConfigureAwait(false);
            foreach (var one in page)
            {
                yield return one;
            }
            if (page.Count < size)
            {
                yield break;
            }
        }
    }
}
