package business

import (
	"strings"

	"agentflow/internal/domain"
)

type scriptConfiguration struct {
	Node       domain.BusinessNode `json:"node"`
	Connection Connection          `json:"connection"`
	Defaults   map[string]any      `json:"defaults,omitempty"`
}

const ConnectionAcceptedMarker = "luma-connection-accepted"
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

// ConnectorScript applies the transport fix to previously generated scripts
// while retaining the release's frozen configuration and credential reference.
func ConnectorScript(script string) string {
	if !strings.HasPrefix(script, "config_b64 = \"") {
		return script
	}
	return strings.Replace(script, legacyAcceptedResponse, acceptedResponse, 1)
}

// The script is generated from validated definitions. User inputs and
// connection settings enter as encoded JSON data, never as Python syntax.
const nodeScript = `
import base64
import csv
from decimal import Decimal
import io
import json
import os
import sys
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

def exchange(payload, method="POST", extra=None):
    endpoint = connection["endpoint"]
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
` + acceptedResponse + `            if response.headers.get_content_type() == "text/event-stream":
                size = 0
                for line in response:
                    size += len(line)
                    if size > 262144:
                        raise ValueError("连接响应超出大小限制")
                    if line.startswith(b"data:"):
                        item = json.loads(line[5:])
                        if item.get("id") == payload.get("id") and ("result" in item or "error" in item):
                            return item, response.headers
                raise ValueError("连接未返回匹配的事件")
            raw = response.read(262145)
            if len(raw) > 262144:
                raise ValueError("连接响应超出大小限制")
            return (json.loads(raw) if raw else {}), response.headers
    except urllib.error.HTTPError as err:
        raise ValueError("连接返回 HTTP " + str(err.code)) from None
    except (urllib.error.URLError, TimeoutError):
        raise ValueError("无法连接，请检查连接或稍后重试") from None

def tool_call(fields):
    protocol = "2025-03-26"
    init = {"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {
        "protocolVersion": protocol, "capabilities": {}, "clientInfo": {"name": "Luma Flow", "version": "0.1"}}}
    response, headers = exchange(init)
    result = response.get("result") or {}
    if not result:
        raise ValueError("MCP 初始化失败")
    metadata = {"MCP-Protocol-Version": result.get("protocolVersion", protocol)}
    session = headers.get("Mcp-Session-Id")
    if session:
        metadata["Mcp-Session-Id"] = session
    exchange({"jsonrpc": "2.0", "method": "notifications/initialized"}, extra=metadata)
    response, _ = exchange({"jsonrpc": "2.0", "id": 2, "method": "tools/call",
                            "params": {"name": connection["operation"], "arguments": fields}}, extra=metadata)
    result = response.get("result")
    if not isinstance(result, dict) or result.get("isError"):
        raise ValueError("MCP 工具执行失败")
    return result.get("structuredContent") or {"content": result.get("content", [])}

fields = dict(config.get("defaults", {}))
fields.update({key: reference(ref) for key, ref in node.get("mapping", {}).items()})
kind = node["type"]
route = None
if kind == "script" and node["config"] == "negative_balances":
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
    result, _ = exchange({"model": connection["model"], "messages": messages, "stream": False, **options})
    try:
        output = {"text": result["choices"][0]["message"]["content"]}
        if not isinstance(output["text"], str):
            raise TypeError()
    except (IndexError, KeyError, TypeError):
        raise ValueError("模型响应缺少文本内容") from None
else:
    output, _ = exchange(fields, connection.get("method", "POST"))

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
