"""HTTP transport shared by the two authentication modes."""

import json
import math
from http.client import HTTPException
from urllib.error import HTTPError
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener


class LumaFlowError(Exception):
    """Base class for errors encountered while calling Luma Flow."""


class APIError(LumaFlowError):
    """A non-success HTTP response with its status and optional API message."""

    def __init__(self, status_code: int, message: str | None = None):
        self.status_code = status_code
        self.message = message
        super().__init__(f"HTTP {status_code}" + (f": {message}" if message else ""))


class TransportError(LumaFlowError):
    """The HTTP exchange failed. The server may already have accepted a write."""


class ProtocolError(LumaFlowError):
    """A success response did not match the expected API contract."""


class _NoRedirects(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def http_url(value: str) -> str:
    if any(char.isspace() for char in value) or any(char in value for char in "?#\\"):
        raise ValueError("Use an HTTP(S) URL without whitespace, query, or fragment")
    parts = urlsplit(value)
    if parts.scheme not in {"http", "https"} or not parts.hostname or parts.username is not None:
        raise ValueError("Use an HTTP(S) URL without embedded credentials")
    _ = parts.port  # Reject malformed ports before making a request.
    return value


def bearer(token: str) -> str:
    if not token or any(not 33 <= ord(char) <= 126 for char in token):
        raise ValueError("Supply a non-empty bearer credential without whitespace")
    return "Bearer " + token


def timeout_seconds(timeout: float) -> float:
    if not math.isfinite(timeout) or timeout <= 0:
        raise ValueError("timeout must be a positive, finite number of seconds")
    return timeout


def request_json(url, authorization, timeout, expected_status, *, body=None, idempotency_key=None, require_idempotency=False, documents=False):
    headers = {"Accept": "application/json", "Authorization": authorization}
    data = None
    if body is not None:
        if require_idempotency or idempotency_key is not None:
            if (not idempotency_key or len(idempotency_key) > 100
                    or any(not 32 <= ord(char) <= 126 for char in idempotency_key)
                    or idempotency_key != idempotency_key.strip()):
                raise ValueError("idempotency_key must be 1–100 printable ASCII bytes without surrounding spaces")
            headers["Idempotency-Key"] = idempotency_key
        headers["Content-Type"] = "application/json"
        if documents:
            headers["X-LumaFlow-Documents"] = "1"
        data = json.dumps(body, ensure_ascii=False, allow_nan=False).encode("utf-8")
    request = Request(url, data=data, headers=headers)
    try:
        with build_opener(_NoRedirects()).open(request, timeout=timeout) as response:
            if response.status != expected_status:
                raise ProtocolError(f"Expected HTTP {expected_status}, got HTTP {response.status}")
            return json.load(response)
    except HTTPError as error:
        message = None
        try:
            with error:
                payload = json.loads(error.read(8192))
            if isinstance(payload, dict) and isinstance(payload.get("error"), str):
                message = payload["error"].replace(authorization[7:], "[redacted]")
        except (HTTPException, OSError, ValueError):
            pass
        raise APIError(error.code, message) from None
    except (HTTPException, OSError):
        raise TransportError("Luma Flow request failed or timed out") from None
    except ValueError:
        raise ProtocolError("Luma Flow returned invalid JSON") from None
