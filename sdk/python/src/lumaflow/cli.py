"""Machine-readable Luma Flow workbench commands."""

import argparse
import base64
import json
import math
import os
from pathlib import Path
import sys
import time
from importlib.metadata import PackageNotFoundError, version
from urllib.parse import urlencode, urlsplit

from ._client import LumaFlowClient
from ._http import APIError, LumaFlowError, ProtocolError, TransportError, http_url


def _positive(value):
    number = int(value)
    if number < 1:
        raise argparse.ArgumentTypeError("expected a positive integer")
    return number


def _input_options(parser):
    parser.add_argument("--input", default="-", metavar="FILE", help="Path to a JSON object file. Use - for stdin.")
    parser.add_argument("--file", action="append", default=[], metavar="FIELD=FILE", help="Attach a local file.")


def _filters(parser):
    parser.add_argument("--space")
    parser.add_argument("--flow")
    parser.add_argument("--status")
    parser.add_argument("--originator")
    parser.add_argument("--handler")
    parser.add_argument("--from", dest="from_date", help="Inclusive RFC 3339 time")
    parser.add_argument("--until", help="Exclusive RFC 3339 time")
    parser.add_argument("--before", help="Cursor returned on the previous page")
    parser.add_argument("--page-size", type=_positive, default=20)


def _parser():
    parser = CLIParser(prog="lumaflow")
    try:
        sdk_version = version("lumaflow-sdk")
    except PackageNotFoundError:
        sdk_version = "(source checkout)"
    parser.add_argument("--version", action="version", version=f"%(prog)s {sdk_version}")
    parser.add_argument("--url", default=os.environ.get("LUMAFLOW_URL"))
    parser.add_argument("--timeout", type=float, default=30)
    groups = parser.add_subparsers(dest="group", required=True)
    groups.add_parser("whoami")
    groups.add_parser("spaces")
    apps = groups.add_parser("apps")
    apps.add_argument("--space")
    flows = groups.add_parser("flows").add_subparsers(dest="action", required=True)
    flows.add_parser("list").add_argument("--app", required=True)
    describe = flows.add_parser("describe")
    describe.add_argument("--app", required=True)
    describe.add_argument("release")
    runs = groups.add_parser("run").add_subparsers(dest="action", required=True)
    start = runs.add_parser("start")
    start.add_argument("--app", required=True)
    start.add_argument("--release", required=True)
    start.add_argument("--idempotency-key", required=True)
    _input_options(start)
    resubmit = runs.add_parser("resubmit")
    resubmit.add_argument("run_id")
    resubmit.add_argument("--attempt", required=True, type=_positive)
    resubmit.add_argument("--keep", action="append", default=[])
    _input_options(resubmit)
    _filters(runs.add_parser("list"))
    runs.add_parser("get").add_argument("run_id")
    evidence = runs.add_parser("evidence")
    evidence.add_argument("run_id")
    evidence.add_argument("artifact", help="Artifact ID from the evidence list returned by run get")
    evidence.add_argument("--attempt", required=True, type=_positive, help="Attempt from the same evidence entry")
    inbox = groups.add_parser("inbox").add_subparsers(dest="action", required=True)
    _filters(inbox.add_parser("list"))
    decisions = groups.add_parser("approval").add_subparsers(dest="action", required=True)
    decisions.add_parser("show").add_argument("run_id")
    for action in ("approve", "return"):
        decide = decisions.add_parser(action)
        decide.add_argument("run_id")
        decide.add_argument("--node", required=True)
        decide.add_argument("--attempt", required=True, type=_positive)
        decide.add_argument("--node-attempt", required=True, type=_positive)
        decide.add_argument("--note", default="", required=action == "return")
        decide.add_argument("--wait", type=float, default=0, help="Maximum seconds to wait for the decision to apply")
    return parser


def _space(args, client):
    if args.space:
        return args.space
    space = client.identity().get("spaceId")
    if not space:
        raise ValueError("Specify --space or use a credential assigned to a space")
    return space


def _inputs(args, fields):
    limit = 6 * 1024 * 1024
    if args.input == "-":
        raw = sys.stdin.buffer.read(limit + 1)
    else:
        try:
            with Path(args.input).open("rb") as source:
                raw = source.read(limit + 1)
        except OSError:
            raise ValueError("Could not read --input. Pass a readable JSON file path or use --input - for stdin.") from None
    if len(raw) > limit:
        raise ValueError("Input JSON exceeds 6 MiB")
    values = json.loads(raw)
    if not isinstance(values, dict):
        raise ValueError("Input must be a JSON object")
    attached = set()
    for spec in args.file:
        field, _, filename = spec.partition("=")
        if not field or not filename or field in values or field in attached:
            raise ValueError("Use --file FIELD=FILE once per field")
        path = Path(filename)
        with path.open("rb") as source:
            data = source.read(limit + 1)
        if len(data) > limit:
            raise ValueError("Attachments exceed the supported size")
        limit -= len(data)
        attached.add(field)
        field_type = next((item["type"] for item in fields if item["key"] == field), None)
        if field_type == "attachment":
            values[field] = {"name":path.name,"text":data.decode("utf-8")}
        elif field_type == "document":
            values[field] = {"name":path.name,"base64":base64.b64encode(data).decode("ascii")}
        else:
            raise ValueError(f"{field} is not a file field")
    return values


def _run_link(base, result, run_id=None):
    target = run_id or result.get("id")
    if not target or not result.get("projectId"):
        return result
    query = urlencode({"task": target, "space": result["projectId"]})
    return {**result, "url": base.rstrip("/") + "/work/?" + query}


def _decision(client, args):
    if not math.isfinite(args.wait) or not 0 <= args.wait <= 120:
        raise ValueError("--wait must be between 0 and 120 seconds")
    if args.action == "return" and not args.note.strip():
        raise ValueError("Returning a task requires a reason")
    decision_id = f"{args.run_id}:{args.attempt}:{args.node}:{args.node_attempt}"
    identity = client.identity()
    if identity.get("scope") not in {"approve", "personal"}:
        raise APIError(403, "The credential is not authorized for approval")
    actor = identity["id"]

    def lookup(run):
        for item in run.get("decisions", []):
            seat_id = f"{decision_id}@{item.get('principalId')}"
            partial = item.get("partial") and item.get("actorId") == actor and item.get("id") == seat_id
            if partial or item.get("id") == decision_id:
                if item.get("actorId") != actor or item.get("action") != args.action or item.get("note") != args.note.strip():
                    if run.get("attempt") != args.attempt:
                        raise APIError(409, "Run attempt changed. Read the current attempt with approval show.")
                    raise APIError(409, "This approval already has a different decision")
                return item
        return None

    run = client.get_run(args.run_id)
    decision = lookup(run)
    if decision is None:
        if run.get("attempt") != args.attempt:
            raise APIError(409, "Run attempt changed. Read the current attempt with approval show.")
        if run.get("ownerId") == actor and run.get("version", 0) > 0:
            raise APIError(403, "The submitter cannot approve or return their own task.")
        node = next((item for item in run.get("nodes", []) if item.get("id") == args.node), None)
        if node is None:
            raise APIError(409, "Approval node was not found. Check the node ID with approval show.")
        if node.get("status") != "waiting_approval":
            raise APIError(409, "This node is not waiting for approval.")
        if node.get("attempt") != args.node_attempt:
            raise APIError(409, "Node attempt changed. Read the current node attempt with approval show.")
        if not node.get("canDecide"):
            assignee = (node.get("assignee") or {}).get("account")
            if assignee and identity.get("account") and assignee != identity["account"]:
                raise APIError(403, "This approval is assigned to another account.")
            raise APIError(409, "This approval is no longer actionable. Check the current task with approval show.")
        try:
            client.decide(
                args.run_id, node_id=args.node, attempt=args.attempt, node_attempt=args.node_attempt,
                action=args.action, note=args.note,
            )
        except TransportError:
            # Never replay a write based on a network error alone.
            run = client.get_run(args.run_id)
            if lookup(run) is None:
                raise
    deadline = time.monotonic() + args.wait
    while True:
        run = client.get_run(args.run_id)
        decision = lookup(run)
        if decision is None:
            raise ProtocolError("Approval decision was not confirmed by readback")
        if decision.get("applied") or time.monotonic() >= deadline:
            break
        time.sleep(min(1.0, max(0.0, deadline - time.monotonic())))
    return {
        "runId": args.run_id, "projectId": run.get("projectId"), "runStatus": run.get("status"),
        "decision": decision, "status": "applied" if decision.get("applied") else "pending",
    }


def _execute(client, args):
    if args.group == "whoami":
        return {**client.identity(), "url": args.url, "spaces": client.list_spaces()}
    if args.group == "spaces":
        return client.list_spaces()
    if args.group == "apps":
        return client.list_apps(_space(args, client))
    if args.group == "flows":
        workflows = client.list_workflows(args.app)
        if args.action == "list":
            return workflows
        for flow in workflows:
            if flow["id"] == args.release:
                return flow
        raise APIError(404, "Published release was not found in this workbench")
    if args.action == "list":
        filters = {key: value for key, value in {
            "flowId": args.flow, "status": args.status, "originator": args.originator,
            "handler": args.handler, "before": args.before, "from": args.from_date, "until": args.until,
            "pageSize": args.page_size, "assigned": "true" if args.group == "inbox" else None,
        }.items() if value is not None}
        result = client.list_runs(_space(args, client), **filters)
        return {**result, "items": [_run_link(args.url, item) for item in result["items"]]}
    if args.action == "start":
        fields = []
        if args.file:
            release = next((flow for flow in client.list_workflows(args.app) if flow["id"] == args.release), None)
            if release is None:
                raise APIError(404, "Published release was not found in this workbench")
            fields = release["fields"]
        return _run_link(args.url, client.start_run(
            args.app, args.release, _inputs(args, fields), idempotency_key=args.idempotency_key, documents=True,
        ))
    if args.action == "resubmit":
        fields = client.get_run(args.run_id)["fields"] if args.file else []
        return _run_link(args.url, client.resubmit_run(
            args.run_id, args.attempt, _inputs(args, fields), keep=args.keep, documents=True,
        ))
    if args.action in {"get", "show"}:
        return _run_link(args.url, client.get_run(args.run_id))
    if args.action == "evidence":
        return client.get_evidence(args.run_id, args.artifact, attempt=args.attempt)
    return _run_link(args.url, _decision(client, args), args.run_id)


class CLIParser(argparse.ArgumentParser):
    def error(self, message):
        raise ValueError(message)


def main(argv=None):
    argv = sys.argv[1:] if argv is None else argv
    # Output is JSON by default. The flag can appear before or after the command.
    argv = [value for value in argv if value != "--json"]
    try:
        parser = _parser()
        args = parser.parse_args(argv)
        args.url = http_url(args.url or "")
        endpoint = urlsplit(args.url)
        if endpoint.scheme != "https" and endpoint.hostname not in {"localhost", "127.0.0.1", "::1"}:
            raise ValueError("Use HTTPS for a remote Luma Flow deployment")
        client = LumaFlowClient(args.url, os.environ.get("LUMAFLOW_TOKEN", ""), timeout=args.timeout)
        result = _execute(client, args)
        print(json.dumps(result, ensure_ascii=False, allow_nan=False))
        return 6 if args.group == "approval" and args.action in {"approve", "return"} and result["status"] == "pending" else 0
    except APIError as error:
        print(json.dumps({"error": str(error), "httpStatus": error.status_code}, ensure_ascii=False), file=sys.stderr)
        return 3 if error.status_code in {401, 403} else 4 if error.status_code == 409 else 1
    except (ValueError, OSError, LumaFlowError) as error:
        message = str(error)
        token = os.environ.get("LUMAFLOW_TOKEN")
        if token:
            message = message.replace(token, "[redacted]")
        print(json.dumps({"error": message}, ensure_ascii=False), file=sys.stderr)
        return 5 if isinstance(error, LumaFlowError) else 2


if __name__ == "__main__":
    sys.exit(main())
