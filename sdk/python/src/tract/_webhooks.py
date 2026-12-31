from __future__ import annotations

import hashlib
import hmac
import time


def verify_webhook(payload: bytes | str, signature: str | None, timestamp: str | None, secret: str, tolerance: float = 300) -> bool:
    """Says whether a notice is from Tract and is recent. Do not act on one that is not.

    ``payload`` is the body exactly as it came, before anything reads it as JSON. The other two
    are the headers X-Tract-Signature and X-Tract-Timestamp.
    """
    if not secret:
        raise TypeError("verify_webhook needs the secret, or anybody could sign")
    if not signature or not timestamp or not (timestamp.isascii() and timestamp.isdigit()):
        return False
    if abs(time.time() - int(timestamp)) > tolerance:
        return False
    body = payload.encode() if isinstance(payload, str) else payload
    expected = hmac.new(secret.encode(), timestamp.encode() + b"." + body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(expected.encode(), signature.encode())
