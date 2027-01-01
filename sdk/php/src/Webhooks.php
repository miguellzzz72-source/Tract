<?php

declare(strict_types=1);

namespace Tract;

/** Notices that Tract sends to your system. */
final class Webhooks
{
    /**
     * Says whether a notice of a server you run is from it and recent. Do not act on one that is not.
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

    /**
     * Says whether an event sent to an address of your account is from Tract and recent. Do not act on one that is not.
     *
     * @param string $payload the body exactly as it came: file_get_contents('php://input')
     * @param string|null $id $_SERVER['HTTP_WEBHOOK_ID']
     * @param string|null $timestamp $_SERVER['HTTP_WEBHOOK_TIMESTAMP']
     * @param string|null $signature $_SERVER['HTTP_WEBHOOK_SIGNATURE']
     * @param string $secret what the address got when it was created, which starts with whsec_
     */
    public static function verifyEvent(string $payload, ?string $id, ?string $timestamp, ?string $signature, #[\SensitiveParameter] string $secret, int $tolerance = 300): bool
    {
        $key = str_starts_with($secret, 'whsec_') ? base64_decode(substr($secret, 6), true) : false;
        if ($key === false || $key === '') {
            throw new \InvalidArgumentException('verifyEvent needs the secret of the address, which starts with whsec_');
        }
        if ($id === null || $signature === null || $timestamp === null || preg_match('/^\d{1,12}\z/', $timestamp) !== 1 || abs(time() - (int) $timestamp) > $tolerance) {
            return false;
        }
        $expected = 'v1,' . base64_encode(hash_hmac('sha256', "{$id}.{$timestamp}.{$payload}", $key, true));
        $believed = false;
        // There may be more than one, as when a secret is being replaced.
        foreach (explode(' ', $signature) as $one) {
            $believed = hash_equals($expected, $one) || $believed;
        }

        return $believed;
    }
}
