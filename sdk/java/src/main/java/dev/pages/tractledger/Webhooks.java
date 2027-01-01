package dev.pages.tractledger;

import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.MessageDigest;
import java.time.Duration;
import java.time.Instant;
import java.util.HexFormat;
import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;

/** Notices that Tract sends to your system. */
public final class Webhooks {
    private Webhooks() {}

    /** Says whether a notice is from Tract and at most five minutes old. Do not act on one that is not. */
    public static boolean verify(byte[] payload, String signature, String timestamp, String secret) {
        return verify(payload, signature, timestamp, secret, Duration.ofMinutes(5));
    }

    /**
     * @param payload the body exactly as it came, before anything reads it as JSON
     * @param signature the X-Tract-Signature header
     * @param timestamp the X-Tract-Timestamp header
     */
    public static boolean verify(byte[] payload, String signature, String timestamp, String secret, Duration tolerance) {
        if (secret == null || secret.isEmpty()) throw new IllegalArgumentException("verify needs the secret, or anybody could sign");
        if (signature == null || !signature.matches("[0-9a-f]{64}") || timestamp == null || !timestamp.matches("\\d{1,12}")) return false;
        if (Duration.between(Instant.ofEpochSecond(Long.parseLong(timestamp)), Instant.now()).abs().compareTo(tolerance) > 0) return false;
        try {
            Mac mac = Mac.getInstance("HmacSHA256");
            mac.init(new SecretKeySpec(secret.getBytes(StandardCharsets.UTF_8), "HmacSHA256"));
            mac.update((timestamp + ".").getBytes(StandardCharsets.UTF_8));
            return MessageDigest.isEqual(mac.doFinal(payload), HexFormat.of().parseHex(signature));
        } catch (GeneralSecurityException e) {
            throw new IllegalStateException(e);
        }
    }
}
