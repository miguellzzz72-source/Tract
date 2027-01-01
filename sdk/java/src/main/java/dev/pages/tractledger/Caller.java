package dev.pages.tractledger;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.net.http.HttpTimeoutException;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.NoSuchElementException;
import java.util.UUID;
import java.util.concurrent.ThreadLocalRandom;
import java.util.function.Supplier;

/** Makes the requests of one key: with a time limit, and more than one try when that is safe. */
final class Caller {
    private final String url;
    private final String key;
    private final int retries;
    private final Duration timeout;
    private final HttpClient http;

    Caller(Tract.Config config) {
        key = first(config.apiKey, System.getenv("TRACT_API_KEY"));
        if (key == null) throw new IllegalArgumentException("Tract needs an API key: new Tract(key) or TRACT_API_KEY");
        url = first(config.url, System.getenv("TRACT_URL"), Tract.HOSTED).replaceAll("/+$", "");
        URI address = URI.create(url);
        String host = address.getHost();
        if (host == null || !List.of("http", "https").contains(address.getScheme())) throw new IllegalArgumentException(url + " is not an address");
        boolean local = List.of("localhost", "127.0.0.1", "[::1]").contains(host) || host.endsWith(".localhost");
        if (!address.getScheme().equals("https") && !local && !config.allowInsecure) {
            throw new IllegalArgumentException(url + " is not HTTPS, and the key would be readable on the way. Call allowInsecure() if that is meant");
        }
        retries = config.maxRetries;
        timeout = config.timeout;
        // The key goes to the address it was given for and to no other.
        http = HttpClient.newBuilder().connectTimeout(timeout).followRedirects(HttpClient.Redirect.NEVER).version(HttpClient.Version.HTTP_1_1).build();
    }

    private static String first(String... values) {
        for (String v : values) if (v != null && !v.isBlank()) return v;
        return null;
    }

    /** One piece of a path, out of an id with whatever is in it. */
    static String seg(String id) {
        if (id == null || id.isEmpty() || id.equals(".") || id.equals("..")) throw new IllegalArgumentException("\"" + id + "\" is not an id");
        return encode(id);
    }

    private static String encode(String text) {
        return URLEncoder.encode(text, StandardCharsets.UTF_8).replace("+", "%20");
    }

    Object call(String method, String path, Item query, Object body, Upload file, Item form) {
        return repeat(!method.equals("POST"), () -> once(method, path, query, body, file, form));
    }

    /** Tries again what failed, when that is safe. */
    <T> T repeat(boolean repeatable, Supplier<T> once) {
        for (int attempt = 0; ; attempt++) {
            try {
                return once.get();
            } catch (TractException e) {
                // 429 and 503 say that nothing was done. After any other failure nobody knows,
                // so only what can be done twice is done again.
                boolean worth = e.status() == 429 || e.status() == 503 || repeatable && e.unsure();
                if (attempt >= retries || !worth || Thread.currentThread().isInterrupted()) throw e;
                long wait = e.retryAfterMillis != null ? e.retryAfterMillis : (long) (500 * (1L << attempt) * ThreadLocalRandom.current().nextDouble(0.5, 1));
                try {
                    Thread.sleep(wait);
                } catch (InterruptedException stopped) {
                    Thread.currentThread().interrupt();
                    throw e;
                }
            }
        }
    }

    Object once(String method, String path, Item query, Object body, Upload file, Item form) {
        HttpRequest.Builder request = HttpRequest.newBuilder(URI.create(url + path + search(query))).timeout(timeout)
                .header("X-Tract-Key", key).header("Accept", "application/json");
        HttpRequest.BodyPublisher sent = HttpRequest.BodyPublishers.noBody();
        if (file != null) {
            String edge = UUID.randomUUID().toString();
            request.header("Content-Type", "multipart/form-data; boundary=" + edge);
            sent = HttpRequest.BodyPublishers.ofByteArray(multipart(edge, file, form));
        } else if (body != null) {
            request.header("Content-Type", "application/json");
            sent = HttpRequest.BodyPublishers.ofString(Json.write(body));
        }
        HttpResponse<String> response;
        try {
            response = http.send(request.method(method, sent).build(), HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8));
        } catch (HttpTimeoutException e) {
            throw new TractException(0, "TIMEOUT", "Tract took too long to answer", null, null, e);
        } catch (IOException e) {
            throw new TractException(0, "NETWORK", "Tract could not be reached", null, null, e);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new TractException(0, "NETWORK", "the request was stopped", null, null, e);
        }
        int status = response.statusCode();
        String text = response.body();
        Object answer = null;
        try {
            if (!text.isBlank()) answer = Json.read(text);
        } catch (IllegalArgumentException e) {
            // Something in the middle answered. Its status still says what happened.
            if (status < 300) throw new TractException(status, "NETWORK", "the answer is not from Tract", text, null, e);
        }
        if (status >= 200 && status < 300) return answer;
        throw failure(response, answer);
    }

    private static TractException failure(HttpResponse<String> response, Object answer) {
        Map<?, ?> body = answer instanceof Map<?, ?> m ? m : Map.of();
        Map<?, ?> detail = body.get("error_detail") instanceof Map<?, ?> m ? m : Map.of();
        String code = detail.get("code") instanceof String s ? s : "HTTP_" + response.statusCode();
        String message = detail.get("message") instanceof String s ? s : body.get("error") instanceof String e ? e : "HTTP " + response.statusCode();
        Long after = response.headers().firstValue("Retry-After").filter(v -> v.matches("\\d{1,9}")).map(v -> Math.min(Long.parseLong(v), 30) * 1000).orElse(null);
        return new TractException(response.statusCode(), code, message, response.body(), after, null);
    }

    private static String search(Item query) {
        if (query == null) return "";
        StringBuilder out = new StringBuilder();
        query.asMap().forEach((name, value) -> {
            for (Object one : value instanceof Iterable<?> list ? list : List.of(value)) {
                out.append(out.isEmpty() ? '?' : '&').append(encode(name)).append('=').append(encode(one.toString()));
            }
        });
        return out.toString();
    }

    private static byte[] multipart(String edge, Upload file, Item form) {
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        StringBuilder head = new StringBuilder();
        if (form != null) {
            form.asMap().forEach((name, value) -> head.append("--").append(edge).append("\r\nContent-Disposition: form-data; name=\"").append(name).append("\"\r\n\r\n").append(value).append("\r\n"));
        }
        head.append("--").append(edge).append("\r\nContent-Disposition: form-data; name=\"file\"; filename=\"").append(file.name().replaceAll("[\"\\\\\r\n]", "_"))
                .append("\"\r\nContent-Type: application/octet-stream\r\n\r\n");
        out.writeBytes(head.toString().getBytes(StandardCharsets.UTF_8));
        out.writeBytes(file.data());
        out.writeBytes(("\r\n--" + edge + "--\r\n").getBytes(StandardCharsets.UTF_8));
        return out.toByteArray();
    }

    /** The same query for another page. */
    static Map<String, Object> page(Item query, long limit, long offset) {
        Map<String, Object> fields = new LinkedHashMap<>(query.asMap());
        fields.put("limit", limit);
        fields.put("offset", offset);
        return fields;
    }

    interface Page<T> {
        List<T> ask(long limit, long offset);
    }

    /** Asks for one page after the other until one comes short. */
    static <T> Iterable<T> pages(Long limit, Page<T> page) {
        long size = limit == null ? 100 : limit;
        return () -> new Iterator<>() {
            private List<T> now = List.of();
            private int at;
            private long offset;
            private boolean last;

            @Override
            public boolean hasNext() {
                if (at < now.size()) return true;
                if (last) return false;
                now = page.ask(size, offset);
                at = 0;
                offset += size;
                last = now.size() < size;
                return !now.isEmpty();
            }

            @Override
            public T next() {
                if (!hasNext()) throw new NoSuchElementException();
                return now.get(at++);
            }
        };
    }
}
