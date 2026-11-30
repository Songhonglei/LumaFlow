"""Synthetic, loopback-only business, Agent, MCP and model endpoints."""
import argparse
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


class Fixtures(BaseHTTPRequestHandler):
    def do_POST(self):
        try:
            data = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        except (KeyError, ValueError):
            self.reply(400, {"error": "invalid JSON"})
            return
        if self.path == "/material":
            self.reply(200, {"count": 2, "required": ["申请说明", "证明材料"], "type": data.get("kind")})
        elif self.path == "/agent":
            self.reply(200, {"text": "外部审核已收件", "count": 1})
        elif self.path == "/mcp":
            self.mcp(data)
        elif self.path == "/llm":
            if self.headers.get("Authorization") != "Bearer local-synthetic-token":
                self.reply(401, {"error": "missing test credential"})
            elif data.get("model") == "test-model" and data.get("messages"):
                self.reply(200, {"choices": [{"message": {"content": "请核对证明材料与提交部门。"}}]})
            else:
                self.reply(400, {"error": "invalid request"})
        else:
            self.reply(404, {})

    def mcp(self, data):
        method = data.get("method")
        if method == "initialize":
            self.reply(200, {"jsonrpc": "2.0", "id": data["id"], "result": {
                "protocolVersion": "2025-03-26", "capabilities": {"tools": {}},
                "serverInfo": {"name": "test", "version": "1"},
            }}, session="fixture-session")
        elif self.headers.get("Mcp-Session-Id") != "fixture-session":
            self.reply(400, {"error": "missing session"})
        elif method == "notifications/initialized":
            self.reply(202)
        elif method == "tools/call" and data.get("params", {}).get("name") == "check":
            self.reply(200, {"jsonrpc": "2.0", "id": data["id"], "result": {
                "structuredContent": {"text": "证据核验完成", "count": 1},
                "content": [{"type": "text", "text": "核验完成"}],
            }})
        else:
            self.reply(400, {"error": "unsupported method"})

    def reply(self, status, payload=None, session=None):
        content = json.dumps(payload, ensure_ascii=False).encode() if payload is not None else b""
        self.send_response(status)
        if session:
            self.send_header("Mcp-Session-Id", session)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(content)))
        self.end_headers()
        self.wfile.write(content)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--port", default=18943, type=int)
    args = parser.parse_args()
    ThreadingHTTPServer(("127.0.0.1", args.port), Fixtures).serve_forever()
