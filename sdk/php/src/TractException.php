<?php

declare(strict_types=1);

namespace Tract;

/** What the server answered when it did not do what was asked. */
final class TractException extends \RuntimeException
{
    public function __construct(
        /** 0 when no answer came. */
        public readonly int $status,
        /** It does not change between versions, as in TXN_INSUFFICIENT_FUNDS. NETWORK and TIMEOUT are this library's. */
        public readonly string $errorCode,
        string $message,
        /** The whole answer. */
        public readonly ?string $body = null,
        public readonly ?float $retryAfter = null,
        ?\Throwable $previous = null,
    ) {
        parent::__construct("{$errorCode}: {$message}", $status, $previous);
    }

    /** Nobody knows whether the server did it. */
    public function unsure(): bool
    {
        return in_array($this->status, [0, 500, 502, 504], true);
    }
}
