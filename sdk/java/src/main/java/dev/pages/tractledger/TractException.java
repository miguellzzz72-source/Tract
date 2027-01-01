package dev.pages.tractledger;

/** What the server answered when it did not do what was asked. */
public final class TractException extends RuntimeException {
    private static final long serialVersionUID = 1L;

    private final int status;
    private final String code;
    private final String body;
    final transient Long retryAfterMillis;

    TractException(int status, String code, String message, String body, Long retryAfterMillis, Throwable cause) {
        super(code + ": " + message, cause);
        this.status = status;
        this.code = code;
        this.body = body;
        this.retryAfterMillis = retryAfterMillis;
    }

    /** 0 when no answer came. */
    public int status() {
        return status;
    }

    /** It does not change between versions, as in TXN_INSUFFICIENT_FUNDS. NETWORK and TIMEOUT are this library's. */
    public String code() {
        return code;
    }

    /** The whole answer, or null. */
    public String body() {
        return body;
    }

    /** Nobody knows whether the server did it. */
    boolean unsure() {
        return status == 0 || status == 500 || status == 502 || status == 504;
    }
}
