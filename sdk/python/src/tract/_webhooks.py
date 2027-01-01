from __future__ import annotations

import base64
import hashlib
import hmac
import time


def verify_webhook(payload: bytes | str, signature: str | None, timestamp: str | None, secret: str, tolerance: float = 300) -> bool:
    """Says whether a notice of a server you run is from it and is recent. Do not act on one that is not.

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


def verify_event(
    payload: bytes | str, id: str | None, timestamp: str | None, signature: str | None, secret: str, tolerance: float = 300
) -> bool:
    """Says whether an event sent to an address of your account is from Tract and is recent.

    Do not act on one that is not. ``payload`` is the body exactly as it came, before anything
    reads it as JSON. The next three are the headers webhook-id, webhook-timestamp and
    webhook-signature, and ``secret`` is what the address got when it was created.
    """
    if not secret.startswith("whsec_") or len(secret) < 10:
        raise TypeError("verify_event needs the secret of the address, which starts with whsec_")
    if not id or not signature or not timestamp or not (timestamp.isascii() and timestamp.isdigit()):
        return False
    if abs(time.time() - int(timestamp)) > tolerance:
        return False
    body = payload.encode() if isinstance(payload, str) else payload
    mac = hmac.new(base64.b64decode(secret[6:]), f"{id}.{timestamp}.".encode() + body, hashlib.sha256)
    expected = b"v1," + base64.b64encode(mac.digest())
    # There may be more than one, as when a secret is being replaced.
    return any([hmac.compare_digest(expected, one.encode()) for one in signature.split(" ")])
