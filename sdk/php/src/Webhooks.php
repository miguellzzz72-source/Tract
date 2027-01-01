<?php

declare(strict_types=1);

namespace Tract;

/** Notices that Tract sends to your system. */
final class Webhooks
{
    /**
     * Says whether a notice is from Tract and recent. Do not act on one that is not.
     *
     * @param string $payload the body exactly as it came: file_get_contents('php://input')
     * @param string|null $signature $_SERVER['HTTP_X_TRACT_SIGNATURE']
     * @param string|null $timestamp $_SERVER['HTTP_X_TRACT_TIMESTAMP']
     */
    public static function verify(string $payload, ?string $signature, ?string $timestamp, #[\SensitiveParameter] string $secret, int $tolerance = 300): bool
    {
        if ($secret === '') {
            throw new \InvalidArgumentException('verify needs the secret, or anybody could sign');
        }
        if ($signature === null || $timestamp === null || preg_match('/^\d{1,12}\z/', $timestamp) !== 1 || abs(time() - (int) $timestamp) > $tolerance) {
            return false;
        }

        return hash_equals(hash_hmac('sha256', "{$timestamp}.{$payload}", $secret), $signature);
    }
}
