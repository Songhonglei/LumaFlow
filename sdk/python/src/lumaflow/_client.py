"""Business workflow and Webhook clients."""

from typing import Any, Mapping
from urllib.parse import quote, urlencode

from ._http import ProtocolError, bearer, http_url, request_json, timeout_seconds

JSONObject = dict[str, Any]


def _segment(value: str) -> str:
    if value in {"", ".", ".."} or "/" in value or "\\" in value:
        raise ValueError("Expected a non-empty resource ID")
    return quote(value, safe="")


def _object(payload: Any) -> JSONObject:
    if not isinstance(payload, dict):
        raise ProtocolError("Expected a JSON object")
    return payload


def _objects(payload: Any) -> list[JSONObject]:
    if not isinstance(payload, list):
        raise ProtocolError("Expected a JSON array")
    return [_object(item) for item in payload]


def _run_id(payload: JSONObject) -> str:
    run_id = payload.get("id")
    if not isinstance(run_id, str) or not run_id:
        raise ProtocolError("Task acceptance response is missing a run ID")
    return run_id


class LumaFlowClient:
    """Call the business API using a personal API Token."""

    def __init__(self, base_url: str, token: str, *, timeout: float = 30.0):
        self._base = http_url(base_url).rstrip("/") + "/api/work/v1"
        self._authorization = bearer(token)
        self._timeout = timeout_seconds(timeout)

    def _get(self, path: str) -> Any:
        return request_json(self._base + path, self._authorization, self._timeout, 200)

    def list_spaces(self) -> list[JSONObject]:
        """List workspaces accessible to the token owner."""
        return _objects(self._get("/spaces"))

    def list_apps(self, space_id: str) -> list[JSONObject]:
        """List workbenches in a workspace."""
        return _objects(self._get("/apps?" + urlencode({"projectId": space_id})))

    def list_workflows(self, app_id: str) -> list[JSONObject]:
        """List published workflows and their input fields for a workbench."""
        payload = _object(self._get(f"/apps/{_segment(app_id)}/workflows"))
        return _objects(payload.get("workflows"))

    def start_run(
        self, app_id: str, release_id: str, inputs: Mapping[str, Any], *, idempotency_key: str, documents: bool = False
    ) -> JSONObject:
        """Submit a task and return its run summary. Persist the key for retries."""
        payload = request_json(
            self._base + "/runs", self._authorization, self._timeout, 202,
            body={"appId": app_id, "releaseId": release_id, "input": dict(inputs)},
            idempotency_key=idempotency_key, require_idempotency=True, documents=documents,
        )
        run = _object(payload)
        _run_id(run)
        return run

    def get_run(self, run_id: str) -> JSONObject:
        """Return task status, nodes, approval history and evidence references."""
        return _object(self._get(f"/runs/{_segment(run_id)}"))

    def get_evidence(self, run_id: str, artifact_id: str, *, attempt: int) -> JSONObject:
        """Read one JSON result using its evidence ID and recorded attempt."""
        if type(attempt) is not int or attempt < 1:
            raise ValueError("attempt must be a positive integer")
        return _object(self._get(f"/runs/{_segment(run_id)}/evidence/{_segment(artifact_id)}?attempt={attempt}"))


    def identity(self) -> JSONObject:
        return _object(self._get("/agent"))

    def list_runs(self, space_id: str, **filters: Any) -> JSONObject:
        query = {"projectId": space_id, "pageSize": 20, **filters}
        return _object(self._get("/runs?" + urlencode(query)))

    def resubmit_run(
        self, run_id: str, attempt: int, inputs: Mapping[str, Any], *,
        keep: list[str] | None = None, documents: bool = False,
    ) -> JSONObject:
        return _object(request_json(
            self._base + f"/runs/{_segment(run_id)}/resubmit",
            self._authorization, self._timeout, 202,
            body={"attempt": attempt, "input": dict(inputs), "keepAttachments": keep or []},
            documents=documents,
        ))

    def batch_decide(
        self, space_id: str, items: list[JSONObject], *, action: str, note: str = "",
    ) -> list[JSONObject]:
        """Process up to 50 published gates. Inspect each result independently."""
        if not 1 <= len(items) <= 50 or action not in {"approve", "return"} or (action == "return" and not note.strip()):
            raise ValueError("Select 1–50 approvals and provide a reason for returns.")
        result = _object(request_json(
            self._base + f"/spaces/{_segment(space_id)}/decisions", self._authorization,
            self._timeout, 200, body={"items": items, "action": action, "note": note},
        ))
        return _objects(result.get("items"))

    def remind(self, run_id: str, *, node_id: str, attempt: int, node_attempt: int) -> JSONObject:
        """Send an in-app reminder for one waiting gate."""
        return _object(request_json(
            self._base + f"/runs/{_segment(run_id)}/remind", self._authorization,
            self._timeout, 200, body={"nodeId": node_id, "attempt": attempt, "nodeAttempt": node_attempt},
        ))

    def decide(
        self, run_id: str, *, node_id: str, attempt: int, node_attempt: int, action: str, note: str,
    ) -> JSONObject:
        if action not in {"approve", "return"} or (action == "return" and not note.strip()):
            raise ValueError("Use approve or return. Returning a task requires a reason.")
        return _object(request_json(
            self._base + f"/runs/{_segment(run_id)}/decision",
            self._authorization, self._timeout, 200,
            body={"nodeId": node_id, "attempt": attempt, "nodeAttempt": node_attempt, "action": action, "note": note},
        ))

def trigger_webhook(
    url: str, token: str, inputs: Mapping[str, Any], *, idempotency_key: str, timeout: float = 30.0, documents: bool | None = None
) -> str:
    """Deliver an event using a scoped Webhook key and return the accepted run ID."""
    if documents is None:
        documents = any(isinstance(value, Mapping) and isinstance(value.get("base64"), str)
                        for value in inputs.values())
    payload = request_json(
        http_url(url), bearer(token), timeout_seconds(timeout), 202,
        body={"input": dict(inputs)}, idempotency_key=idempotency_key, require_idempotency=True, documents=documents,
    )
    return _run_id(_object(payload))
