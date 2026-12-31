"""How a request is made: with a key, a time limit, and more than one try when that is safe."""

from __future__ import annotations

import http.client
import json
import os
import random
import re
import secrets
import ssl
import time
from collections.abc import Callable, Iterator, Mapping
from datetime import date, datetime
from decimal import Decimal
from pathlib import Path
from typing import Any, TypeVar, Union
from urllib.parse import quote, urlencode, urlsplit

T = TypeVar("T")

HOSTED = "https://tractledger.onrender.com"

Upload = Union[str, "os.PathLike[str]", "tuple[str, bytes]"]
"""A file to send: its path, or its name and what is in it."""


class TractError(Exception):
    """What the server answered when it did not do what was asked. ``code`` does not change between versions."""

    def __init__(self, status: int, code: str, message: str, details: Any = None, retry_after: float | None = None) -> None:
        super().__init__(f"{code}: {message}")
        self.status = status
        """0 when no answer came."""
        self.code = code
        """As in TXN_INSUFFICIENT_FUNDS. NETWORK and TIMEOUT are this library's."""
        self.message = message
        self.details = details
        self.retry_after = retry_after


def seg(value: str) -> str:
    """Makes one piece of a path out of an id, whatever is in it."""
    if not isinstance(value, str) or value in ("", ".", ".."):
        raise TypeError(f"{value!r} is not an id")
    return quote(value, safe="")


def _plain(value: Any) -> Any:
    if isinstance(value, (datetime, date)):
        return value.isoformat()
    if isinstance(value, Decimal):
        return str(value)
    raise TypeError(f"{type(value).__name__} does not go in a request")


def _search(query: Mapping[str, Any] | None) -> str:
    pairs: list[tuple[str, str]] = []
    for key, value in (query or {}).items():
        for one in value if isinstance(value, (list, tuple)) else [value]:
            if one is None:
                continue
            text = str(one).lower() if isinstance(one, bool) else one.isoformat() if isinstance(one, (datetime, date)) else str(one)
            pairs.append((key, text))
    return "?" + urlencode(pairs) if pairs else ""


def _form(file: Upload, fields: Mapping[str, Any] | None) -> tuple[bytes, str]:
    name, data = file if isinstance(file, tuple) else (Path(file).name, Path(file).read_bytes())
    edge = secrets.token_hex(16)
    parts = [
        f'--{edge}\r\nContent-Disposition: form-data; name="{key}"\r\n\r\n{value}\r\n'.encode()
        for key, value in (fields or {}).items()
        if value is not None
    ]
    safe = re.sub(r'["\r\n\\]', "_", name)
    parts.append(f'--{edge}\r\nContent-Disposition: form-data; name="file"; filename="{safe}"\r\nContent-Type: application/octet-stream\r\n\r\n'.encode())
    return b"".join(parts) + data + f"\r\n--{edge}--\r\n".encode(), f"multipart/form-data; boundary={edge}"


class Caller:
    """Makes the requests of one key."""

    def __init__(
        self, api_key: str | None = None, base_url: str | None = None, *, max_retries: int = 2, timeout: float = 60.0, allow_insecure: bool = False
    ) -> None:
        key = api_key or os.environ.get("TRACT_API_KEY")
        if not key:
            raise TypeError("Tract needs an API key: Tract(api_key=...) or TRACT_API_KEY")
        self.base_url = (base_url or os.environ.get("TRACT_URL") or HOSTED).rstrip("/")
        url = urlsplit(self.base_url)
        if url.scheme not in ("http", "https") or not url.hostname:
            raise TypeError(f"{self.base_url!r} is not an address")
        local = url.hostname in ("localhost", "127.0.0.1", "::1") or url.hostname.endswith(".localhost")
        if url.scheme != "https" and not local and not allow_insecure:
            raise TypeError(f"{self.base_url} is not HTTPS, and the key would be readable on the way. Pass allow_insecure=True if that is meant")
        self._url, self._key = url, key
        self._retries, self._timeout = max_retries, timeout

    def __repr__(self) -> str:  # The key must not end up in a log.
        return f"Caller({self.base_url!r})"

    def call(
        self, method: str, path: str, *, body: Any = None, file: Upload | None = None, form: Mapping[str, Any] | None = None, query: Mapping[str, Any] | None = None
    ) -> Any:
        return self.repeat(lambda: self.once(method, path, body=body, file=file, form=form, query=query), method != "POST")

    def repeat(self, once: Callable[[], T], repeatable: bool) -> T:
        """Tries again what failed, when that is safe."""
        attempt = 0
        while True:
            try:
                return once()
            except TractError as error:
                if attempt >= self._retries or not _worth_repeating(error, repeatable):
                    raise
                time.sleep(error.retry_after if error.retry_after is not None else 0.5 * 2**attempt * (0.5 + random.random() / 2))
                attempt += 1

    def once(
        self, method: str, path: str, *, body: Any = None, file: Upload | None = None, form: Mapping[str, Any] | None = None, query: Mapping[str, Any] | None = None
    ) -> Any:
        headers = {"X-Tract-Key": self._key, "Accept": "application/json"}
        data: bytes | None = None
        if file is not None:
            data, headers["Content-Type"] = _form(file, form)
        elif body is not None:
            data, headers["Content-Type"] = json.dumps(body, default=_plain).encode(), "application/json"
        elif method in ("POST", "PUT"):
            data = b""
        host, port = self._url.hostname or "", self._url.port
        connection: http.client.HTTPConnection
        if self._url.scheme == "https":
            connection = http.client.HTTPSConnection(host, port, timeout=self._timeout, context=ssl.create_default_context())
        else:
            connection = http.client.HTTPConnection(host, port, timeout=self._timeout)
        try:
            connection.request(method, self._url.path + path + _search(query), data, headers)
            response = connection.getresponse()
            text = response.read()
        except TimeoutError as cause:
            raise TractError(0, "TIMEOUT", "Tract took too long to answer") from cause
        except (OSError, http.client.HTTPException) as cause:
            raise TractError(0, "NETWORK", "Tract could not be reached") from cause
        finally:
            connection.close()
        fine = 200 <= response.status < 300
        answer: Any = None
        try:
            answer = json.loads(text) if text else None
        except ValueError:
            # Something in the middle answered. Its status still says what happened.
            if fine:
                raise TractError(response.status, "NETWORK", "the answer is not from Tract") from None
        if fine:
            return answer
        raise _failure(response, answer)


def _failure(response: http.client.HTTPResponse, answer: Any) -> TractError:
    body = answer if isinstance(answer, dict) else {}
    detail = body.get("error_detail") or {}
    message = detail.get("message") or (body["error"] if isinstance(body.get("error"), str) else f"HTTP {response.status}")
    after = response.headers.get("Retry-After") or ""
    return TractError(
        response.status, detail.get("code") or f"HTTP_{response.status}", message, detail.get("details") or answer, min(float(after), 30.0) if after.isdigit() else None
    )


def _worth_repeating(error: TractError, repeatable: bool) -> bool:
    # 429 and 503 say that nothing was done. After any other failure nobody knows, so only
    # what can be done twice is done again.
    return error.status in (429, 503) or (repeatable and error.status in (0, 500, 502, 504))


def pages(ask: Callable[[int, int], list[T]], limit: int | None) -> Iterator[T]:
    """Asks for one page after the other until one comes short."""
    size, start = limit or 100, 0
    while True:
        page = ask(size, start) or []
        yield from page
        if len(page) < size:
            return
        start += size
