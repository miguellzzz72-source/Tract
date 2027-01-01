<?php

declare(strict_types=1);

namespace Tract;

/** Makes the requests of one key: with a time limit, and more than one try when that is safe. */
final class Caller
{
    private readonly string $url;

    private readonly string $key;

    /** @var \Closure(string, string, list<string>, ?string): array{int, array<string, string>, string} */
    private readonly \Closure $send;

    /** @var \Closure(float): void */
    private readonly \Closure $sleep;

    /**
     * @param (\Closure(string, string, list<string>, ?string): array{int, array<string, string>, string})|null $send makes a request, for tests
     * @param (\Closure(float): void)|null $sleep
     */
    public function __construct(
        #[\SensitiveParameter] ?string $apiKey = null,
        ?string $url = null,
        private readonly int $maxRetries = 2,
        private readonly float $timeout = 60.0,
        bool $allowInsecure = false,
        ?\Closure $send = null,
        ?\Closure $sleep = null,
    ) {
        $this->key = $apiKey ?: (getenv('TRACT_API_KEY') ?: throw new \InvalidArgumentException('Tract needs an API key: new Tract($key) or TRACT_API_KEY'));
        $this->url = rtrim($url ?: (getenv('TRACT_URL') ?: Tract::HOSTED), '/');
        $address = parse_url($this->url);
        $host = $address['host'] ?? '';
        if ($host === '' || !in_array($address['scheme'] ?? '', ['http', 'https'], true)) {
            throw new \InvalidArgumentException("{$this->url} is not an address");
        }
        $local = in_array($host, ['localhost', '127.0.0.1', '[::1]'], true) || str_ends_with($host, '.localhost');
        if ($address['scheme'] !== 'https' && !$local && !$allowInsecure) {
            throw new \InvalidArgumentException("{$this->url} is not HTTPS, and the key would be readable on the way. Pass allowInsecure: true if that is meant");
        }
        $this->send = $send ?? $this->curl(...);
        $this->sleep = $sleep ?? static fn (float $seconds) => usleep((int) ($seconds * 1e6));
    }

    /** @return array<string, string> What a log or var_dump may show: not the key. */
    public function __debugInfo(): array
    {
        return ['url' => $this->url];
    }

    /** One piece of a path, out of an id with whatever is in it. */
    public static function seg(string $id): string
    {
        if (in_array($id, ['', '.', '..'], true)) {
            throw new \InvalidArgumentException("\"{$id}\" is not an id");
        }

        return rawurlencode($id);
    }

    /**
     * @param array<array-key, mixed>|null $body
     * @param array<string, mixed> $form
     * @param array<string, mixed> $query
     */
    public function call(string $method, string $path, ?array $body = null, ?Upload $file = null, array $form = [], array $query = []): mixed
    {
        return $this->repeat($method !== 'POST', fn (): mixed => $this->once($method, $path, $body, $file, $form, $query));
    }

    /**
     * Tries again what failed, when that is safe.
     *
     * @template T
     *
     * @param \Closure(): T $once
     *
     * @return T
     */
    public function repeat(bool $repeatable, \Closure $once): mixed
    {
        for ($attempt = 0;; ++$attempt) {
            try {
                return $once();
            } catch (TractException $e) {
                // 429 and 503 say that nothing was done. After any other failure nobody knows,
                // so only what can be done twice is done again.
                $worth = in_array($e->status, [429, 503], true) || ($repeatable && $e->unsure());
                if ($attempt >= $this->maxRetries || !$worth) {
                    throw $e;
                }
                ($this->sleep)($e->retryAfter ?? 0.5 * 2 ** $attempt * (0.5 + mt_rand() / mt_getrandmax() / 2));
            }
        }
    }

    /**
     * @param array<array-key, mixed>|null $body
     * @param array<string, mixed> $form
     * @param array<string, mixed> $query
     */
    public function once(string $method, string $path, ?array $body = null, ?Upload $file = null, array $form = [], array $query = []): mixed
    {
        $headers = ['X-Tract-Key: ' . $this->key, 'Accept: application/json', 'Expect:'];
        $data = null;
        if ($file !== null) {
            $edge = bin2hex(random_bytes(16));
            $headers[] = "Content-Type: multipart/form-data; boundary={$edge}";
            $data = self::multipart($edge, $file, $form);
        } elseif ($body !== null) {
            $headers[] = 'Content-Type: application/json';
            $data = json_encode($body === [] ? new \stdClass() : $body, JSON_THROW_ON_ERROR | JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES | JSON_PRESERVE_ZERO_FRACTION);
        } elseif ($method !== 'GET') {
            $data = '';
        }
        [$status, $answered, $text] = ($this->send)($method, $this->url . $path . self::search($query), $headers, $data);
        $fine = $status >= 200 && $status < 300;
        $answer = null;
        if (trim($text) !== '') {
            try {
                // A whole number that does not fit in an int stays a text, with all its digits.
                $answer = json_decode($text, true, 512, JSON_THROW_ON_ERROR | JSON_BIGINT_AS_STRING);
            } catch (\JsonException $e) {
                // Something in the middle answered. Its status still says what happened.
                if ($fine) {
                    throw new TractException($status, 'NETWORK', 'the answer is not from Tract', $text, null, $e);
                }
            }
        }
        if ($fine) {
            return $answer;
        }
        $answer = is_array($answer) ? $answer : [];
        $detail = is_array($answer['error_detail'] ?? null) ? $answer['error_detail'] : [];
        $code = is_string($detail['code'] ?? null) ? $detail['code'] : "HTTP_{$status}";
        $message = is_string($detail['message'] ?? null) ? $detail['message'] : (is_string($answer['error'] ?? null) ? $answer['error'] : "HTTP {$status}");
        $after = $answered['retry-after'] ?? '';

        throw new TractException($status, $code, $message, $text, ctype_digit($after) ? min((float) $after, 30.0) : null);
    }

    /**
     * @param list<string> $headers
     *
     * @return array{int, array<string, string>, string}
     */
    private function curl(string $method, string $url, array $headers, ?string $data): array
    {
        $answered = [];
        $curl = curl_init();
        curl_setopt_array($curl, [
            CURLOPT_URL => $url,
            CURLOPT_CUSTOMREQUEST => $method,
            CURLOPT_HTTPHEADER => $headers,
            CURLOPT_RETURNTRANSFER => true,
            CURLOPT_FOLLOWLOCATION => false, // The key goes to the address it was given for and to no other.
            CURLOPT_PATH_AS_IS => true,
            CURLOPT_TIMEOUT_MS => (int) ($this->timeout * 1000),
            CURLOPT_HEADERFUNCTION => static function (\CurlHandle $curl, string $line) use (&$answered): int {
                [$name, $value] = explode(':', $line, 2) + [1 => ''];
                $answered[strtolower(trim($name))] = trim($value);

                return strlen($line);
            },
        ]);
        if ($data !== null) {
            curl_setopt($curl, CURLOPT_POSTFIELDS, $data);
        }
        $text = curl_exec($curl);
        if (!is_string($text)) {
            throw curl_errno($curl) === CURLE_OPERATION_TIMEDOUT
                ? new TractException(0, 'TIMEOUT', 'Tract took too long to answer')
                : new TractException(0, 'NETWORK', 'Tract could not be reached: ' . curl_error($curl));
        }

        return [curl_getinfo($curl, CURLINFO_RESPONSE_CODE), $answered, $text];
    }

    /** @param array<string, mixed> $query */
    private static function search(array $query): string
    {
        $pairs = [];
        foreach ($query as $name => $value) {
            foreach (is_array($value) ? $value : [$value] as $one) {
                if ($one !== null) {
                    $pairs[] = rawurlencode($name) . '=' . rawurlencode(self::plain($one));
                }
            }
        }

        return $pairs === [] ? '' : '?' . implode('&', $pairs);
    }

    private static function plain(mixed $value): string
    {
        return match (true) {
            is_bool($value) => $value ? 'true' : 'false',
            $value instanceof \DateTimeInterface => $value->format(\DateTimeInterface::RFC3339_EXTENDED),
            is_scalar($value), $value instanceof \Stringable => (string) $value,
            default => throw new \InvalidArgumentException(get_debug_type($value) . ' does not go in a request'),
        };
    }

    /** @param array<string, mixed> $form */
    private static function multipart(string $edge, Upload $file, array $form): string
    {
        $out = '';
        foreach ($form as $name => $value) {
            if ($value !== null) {
                $out .= "--{$edge}\r\nContent-Disposition: form-data; name=\"{$name}\"\r\n\r\n" . self::plain($value) . "\r\n";
            }
        }
        $name = str_replace(['"', '\\', "\r", "\n"], '_', $file->name);

        return $out . "--{$edge}\r\nContent-Disposition: form-data; name=\"file\"; filename=\"{$name}\"\r\nContent-Type: application/octet-stream\r\n\r\n{$file->data}\r\n--{$edge}--\r\n";
    }

    /**
     * Asks for one page after the other until one comes short.
     *
     * @template T
     *
     * @param \Closure(array{limit: int, offset: int}): list<T> $ask
     *
     * @return \Generator<int, T>
     */
    public static function pages(mixed $limit, \Closure $ask): \Generator
    {
        $size = is_int($limit) && $limit > 0 ? $limit : 100;
        for ($offset = 0;; $offset += $size) {
            $page = $ask(['limit' => $size, 'offset' => $offset]);
            foreach ($page as $one) {
                yield $one;
            }
            if (count($page) < $size) {
                return;
            }
        }
    }
}
