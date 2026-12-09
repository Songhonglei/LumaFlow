package business

import (
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"agentflow/internal/domain"
)

type scriptConfiguration struct {
	Node        domain.BusinessNode    `json:"node"`
	Connection  Connection             `json:"connection"`
	Defaults    map[string]any         `json:"defaults,omitempty"`
	InputScope  string                 `json:"inputScope,omitempty"`
	InputFields []domain.BusinessField `json:"inputFields,omitempty"`
}

const ConnectionAcceptedMarker = "luma-connection-accepted"
const ConnectionFailureMarker = "luma-connection-failed"
const ConnectionUncertainMarker = "luma-connection-uncertain"
const ConnectionJobPrefix = "luma-connection-job:"
const ConnectionReceiptPrefix = "luma-connection-receipt:"
const ConnectionFailureNote = "Agent 已报告处理失败"
const ConnectionUncertainNote = "连接结果待核对，请使用外部请求编号查询业务系统"
const ConnectionAcceptedNote = "外部服务已受理，结果待核对。请到业务系统确认处理结果"

const legacyAcceptedResponse = `            if response.status == 202:
                return {}, response.headers
`

const acceptedResponse = `            if response.status == 202:
                if node["type"] == "mcp" and payload.get("method") == "notifications/initialized" and "id" not in payload:
                    return {}, response.headers
                print("` + ConnectionAcceptedMarker + `", flush=True)
                raise SystemExit(1)
`

const configuredAcceptedResponse = `            if response.status == 202 and not asynchronous:
                if node["type"] == "mcp" and payload.get("method") == "notifications/initialized" and "id" not in payload:
                    return {}, response.headers, response.status
                pending_connection()
`

// ExternalAgentScript upgrades the transport of generated Agent connector nodes
// while keeping the release's encoded connection, credentials and mappings.
func ExternalAgentScript(script string) (string, string, bool) {
	cfg, header, ok := decodeBusinessNodeScript(script)
	if !ok || cfg.Node.Type != "external_agent" {
		return script, "", false
	}
	return header + "\n" + nodeScript, cfg.Connection.Name, true
}

// NodeConnectionName reads the public label frozen into a connector step.
func NodeConnectionName(script string) string {
	cfg, _, ok := decodeBusinessNodeScript(script)
	if !ok {
		return ""
	}
	return cfg.Connection.Name
}

func decodeBusinessNodeScript(script string) (scriptConfiguration, string, bool) {
	header, _, _ := strings.Cut(script, "\n")
	cfg := scriptConfiguration{}
	value, ok := strings.CutPrefix(header, "config_b64 = ")
	if !ok {
		return cfg, "", false
	}
	encoded, err := strconv.Unquote(value)
	if err != nil {
		return cfg, "", false
	}
	body, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || json.Unmarshal(body, &cfg) != nil {
		return cfg, "", false
	}
	return cfg, header, true
}

func businessNodeScript(cfg scriptConfiguration) string {
	data, _ := json.Marshal(cfg)
	return "config_b64 = " + strconv.Quote(base64.StdEncoding.EncodeToString(data)) + "\n" + nodeScript
}

// ConnectorScript retains the legacy 202 fix for non-Agent connectors.
func ConnectorScript(script string) string {
	if !strings.HasPrefix(script, "config_b64 = \"") {
		return script
	}
	return strings.Replace(script, legacyAcceptedResponse, acceptedResponse, 1)
}

var requestIDPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
var externalJobPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)

// ReadExternalAgentReceipt accepts only the small protocol emitted by the
// generated script. Endpoint URLs and raw response bodies are never stored.
func ReadExternalAgentReceipt(line string) (requestID, jobID string) {
	line = strings.TrimSpace(line)
	if value, ok := strings.CutPrefix(line, ConnectionReceiptPrefix); ok && requestIDPattern.MatchString(value) {
		return value, ""
	}
	if value, ok := strings.CutPrefix(line, ConnectionJobPrefix); ok && externalJobPattern.MatchString(value) {
		return "", value
	}
	return "", ""
}

// The script is generated from validated definitions. User inputs and
// connection settings enter as encoded JSON data, never as Python syntax.
const nodeScript = `
import base64
import csv
from decimal import Decimal
import hashlib
import io
import json
import os
import re
import sys
import time
from pathlib import Path
import urllib.error
import urllib.parse
import urllib.request

config = json.loads(base64.b64decode(config_b64))
node = config["node"]
connection = config["connection"]
form = json.load(sys.stdin)
directory = Path("luma")
directory.mkdir(exist_ok=True)

def reference(path):
    scope, key = path.split(".", 1)
    if scope == "input":
        scope = config.get("inputScope")
        if not scope:
            return form.get(key)
    source = directory / (scope + ".json")
    if source.is_file():
        return json.loads(source.read_text(encoding="utf-8")).get(key)
    return None

def negative_balances(fields):
    file = fields.get("file") or {}
    rows = csv.DictReader(io.StringIO(file.get("text", "").lstrip("\ufeff")))
    required = {"entity", "account", "balance"}
    if not required.issubset(set(rows.fieldnames or [])):
        raise ValueError("CSV 需要 entity、account 和 balance 列")
    exceptions = []
    total = 0
    for row in rows:
        total += 1
        amount = Decimal(row["balance"])
        if not amount.is_finite() or not row["entity"] or not row["account"]:
            raise ValueError("CSV 第 " + str(rows.line_num) + " 行数据无效")
        if amount < 0:
            exceptions.append({"subject": row["entity"], "account": row["account"], "balance": str(amount), "line": rows.line_num})
    return {"count": len(exceptions), "checked": total, "exceptions": exceptions, "source": file.get("name", ""), "rule": "示例规则 BS-NEGATIVE-1"}

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, new_url):
        return None

def exchange(payload, method="POST", extra=None, endpoint=None, asynchronous=False):
    endpoint = endpoint or connection["endpoint"]
    if method == "GET" and payload:
        endpoint += ("&" if "?" in endpoint else "?") + urllib.parse.urlencode(payload, doseq=True)
    headers = {"Accept": "application/json, text/event-stream", "Content-Type": "application/json", **(extra or {})}
    secret = os.getenv("LUMAFLOW_CONNECTOR_TOKEN")
    if secret:
        headers["Authorization"] = "Bearer " + secret
    body = None if method == "GET" else json.dumps(payload, ensure_ascii=False).encode("utf-8")
    req = urllib.request.Request(endpoint, data=body, headers=headers, method=method)
    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())
    try:
        with opener.open(req, timeout=20) as response:
` + configuredAcceptedResponse + `            if response.headers.get_content_type() == "text/event-stream":
                size = 0
                for line in response:
                    size += len(line)
                    if size > 262144:
                        raise ValueError("连接响应超出大小限制")
                    if line.startswith(b"data:"):
                        item = json.loads(line[5:])
                        if item.get("id") == payload.get("id") and ("result" in item or "error" in item):
                            return item, response.headers, response.status
                raise ValueError("连接未返回匹配的事件")
            raw = response.read(262145)
            if len(raw) > 262144:
                raise ValueError("连接响应超出大小限制")
            return (json.loads(raw) if raw else {}), response.headers, response.status
    except urllib.error.HTTPError as err:
        raise ValueError("连接返回 HTTP " + str(err.code)) from None
    except (urllib.error.URLError, TimeoutError):
        raise ValueError("无法连接，请检查连接或稍后重试") from None

def pending_connection():
    print("` + ConnectionAcceptedMarker + `", flush=True)
    raise SystemExit(1)

def uncertain_connection():
    print("` + ConnectionUncertainMarker + `", flush=True)
    raise SystemExit(1)

def save_receipt(path, state):
    temporary = path.with_suffix(".tmp")
    with temporary.open("w", encoding="utf-8") as receipt:
        json.dump(state, receipt, ensure_ascii=False)
        receipt.flush()
        os.fsync(receipt.fileno())
    temporary.replace(path)
    descriptor = os.open(path.parent, os.O_RDONLY)
    try:
        os.fsync(descriptor)
    finally:
        os.close(descriptor)

def external_agent(fields):
    # Persist submission intent before POST. After an uncertain response only
    # a saved receipt can be queried. No restart automatically repeats a POST.
    receipts = Path(".luma-connection-receipts")
    receipts.mkdir(mode=0o700, exist_ok=True)
    path = receipts / (node["id"] + ".receipt")
    request_id = hashlib.sha256((business_run_id + "/" + node["id"]).encode()).hexdigest()
    print("` + ConnectionReceiptPrefix + `" + request_id, flush=True)
    if path.is_file():
        state = json.loads(path.read_text(encoding="utf-8"))
    elif "recorded_external_job" in globals():
        # The platform persisted intent while the script was running. Even if
        # the execution directory is lost, a stored receipt is lookup-only.
        state = {"deadline": external_request_started + 900, "jobId": recorded_external_job}
    else:
        state = {"deadline": time.time() + 900}
        save_receipt(path, state)
        try:
            response, _, http_status = exchange(fields, connection.get("method", "POST"), extra={"Idempotency-Key": request_id}, asynchronous=True)
        except (OSError, ValueError):
            uncertain_connection()
        if http_status != 202:
            state["result"] = response
            save_receipt(path, state)
            return response
        job = response.get("jobId") if isinstance(response, dict) else None
        if not isinstance(job, str) or not re.fullmatch(r"[A-Za-z0-9_.:-]{1,128}", job):
            pending_connection()
        state["jobId"] = job
        save_receipt(path, state)
    if "result" in state:
        return state["result"]
    if not state.get("jobId"):
        uncertain_connection()
    print("` + ConnectionJobPrefix + `" + state["jobId"], flush=True)
    if not connection.get("statusEndpoint"):
        pending_connection()
    while time.time() < state["deadline"]:
        try:
            data, _, http_status = exchange({"jobId": state["jobId"]}, "GET", endpoint=connection["statusEndpoint"], asynchronous=True)
        except (OSError, ValueError):
            time.sleep(5)
            continue
        status = data.get("status") if isinstance(data, dict) else None
        if http_status != 202:
            if status == "succeeded" and "result" in data:
                state["result"] = data["result"]
                save_receipt(path, state)
                return state["result"]
            if status == "failed":
                print("` + ConnectionFailureMarker + `", flush=True)
                raise SystemExit(1)
        time.sleep(5)
    pending_connection()

def tool_call(fields):
    protocol = "2025-03-26"
    init = {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {
        "protocolVersion": protocol, "capabilities": {}, "clientInfo": {"name": "Luma Flow", "version": "0.1"}}}
    response, headers, _ = exchange(init)
    result = response.get("result") or {}
    if not result:
        raise ValueError("MCP 初始化失败")
    metadata = {"MCP-Protocol-Version": result.get("protocolVersion", protocol)}
    session = headers.get("Mcp-Session-Id")
    if session:
        metadata["Mcp-Session-Id"] = session
    exchange({"jsonrpc": "2.0", "method": "notifications/initialized"}, extra=metadata)
    response, _, _ = exchange({"jsonrpc": "2.0", "id": 2, "method": "tools/call",
                            "params": {"name": connection["operation"], "arguments": fields}}, extra=metadata)
    result = response.get("result")
    if not isinstance(result, dict) or result.get("isError"):
        raise ValueError("MCP 工具执行失败")
    return result.get("structuredContent") or {"content": result.get("content", [])}

fields = dict(config.get("defaults", {}))
fields.update({key: reference(ref) for key, ref in node.get("mapping", {}).items()})
kind = node["type"]
route = None
if kind == "subflow":
    output = fields
elif kind == "subflow_input":
    output = {}
    for field in config.get("inputFields", []):
        key, field_type = field["key"], field["type"]
        value = fields.get(key)
        if value is None or value == "":
            if field["required"]:
                raise ValueError("子流程缺少必填输入：" + field["label"])
            continue
        valid = ((field_type in ("text", "date", "enum") and isinstance(value, str))
                 or (field_type == "boolean" and type(value) is bool)
                 or (field_type == "number" and type(value) in (int, float))
                 or (field_type in ("attachment", "document") and isinstance(value, dict)))
        if field_type == "enum":
            valid = valid and value in field["options"]
        if field_type == "date" and valid:
            from datetime import date
            try:
                valid = date.fromisoformat(value).isoformat() == value
            except ValueError:
                valid = False
        if not valid:
            raise ValueError("子流程输入格式无效：" + field["label"])
        output[key] = value
elif kind == "script" and node["config"] == "negative_balances":
    output = negative_balances(fields)
elif kind == "script":
    output = {"fields": fields, "count": sum(value is not None and value != "" for value in fields.values())}
elif kind == "condition":
    value = reference(node["field"])
    value_text = str(value).lower() if isinstance(value, bool) else str(value)
    route = "true" if value is not None and value_text == node["equals"] else "false"
    output = {"matched": route == "true"}
elif kind == "mcp":
    output = tool_call(fields)
elif kind == "llm":
    options = {key: fields.pop(key) for key in ("temperature", "top_p", "max_tokens") if key in config.get("defaults", {})}
    messages = [{"role": "system", "content": node.get("prompt") or "仅根据输入数据给出简洁的审核说明。"},
                {"role": "user", "content": json.dumps(fields, ensure_ascii=False)}]
    result, _, _ = exchange({"model": connection["model"], "messages": messages, "stream": False, **options})
    try:
        output = {"text": result["choices"][0]["message"]["content"]}
        if not isinstance(output["text"], str):
            raise TypeError()
    except (IndexError, KeyError, TypeError):
        raise ValueError("模型响应缺少文本内容") from None
elif kind == "external_agent":
    output = external_agent(fields)
else:
    output, _, _ = exchange(fields, connection.get("method", "POST"))

if not isinstance(output, dict):
    output = {"value": output}
encoded = json.dumps(output, ensure_ascii=False)
if len(encoded.encode("utf-8")) > 262144:
    raise ValueError("节点结果超出大小限制")
target = directory / (node["id"] + ".json")
temporary = target.with_suffix(".tmp")
temporary.write_text(encoded, encoding="utf-8")
temporary.replace(target)
if route:
    print("luma-route:" + route)
`
