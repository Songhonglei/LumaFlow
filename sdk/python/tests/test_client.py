import json
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from lumaflow import APIError, LumaFlowClient, ProtocolError, TransportError, trigger_webhook


class TestClient(unittest.TestCase):
    def setUp(self):
        self.calls = []
        self.status = 200
        self.payload = []
        self.redirect = None
        self.abort_response = False
        test = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def handle_request(self):
                raw = self.rfile.read(int(self.headers.get("Content-Length", "0")))
                test.calls.append((self.command, self.path, dict(self.headers), json.loads(raw) if raw else None))
                if test.abort_response:
                    self.close_connection = True
                    return
                self.send_response(test.status)
                if test.redirect:
                    self.send_header("Location", test.redirect)
                self.send_header("Content-Type", "application/json")
                self.end_headers()
                payload = test.payload if isinstance(test.payload, bytes) else json.dumps(test.payload).encode()
                self.wfile.write(payload)

            do_GET = do_POST = handle_request

        server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        worker = threading.Thread(target=server.serve_forever, kwargs={"poll_interval": 0.01})
        worker.start()
        self.addCleanup(server.server_close)
        self.addCleanup(worker.join)
        self.addCleanup(server.shutdown)
        self.base = f"http://127.0.0.1:{server.server_port}/platform"
        self.client = LumaFlowClient(self.base + "/", "personal-test-token")

    def test_list_spaces_apps_and_published_workflows(self):
        self.payload = [{"id": "财务 & A"}]
        self.assertEqual(self.client.list_spaces(), self.payload)
        self.payload = [{"id": "reviews #1"}]
        self.assertEqual(self.client.list_apps("财务 & A"), self.payload)
        self.payload = {"app": self.payload[0], "workflows": [{"id": "release", "fields": []}]}
        self.assertEqual(self.client.list_workflows("reviews #1"), self.payload["workflows"])
        self.assertEqual([call[1] for call in self.calls], [
            "/platform/api/work/v1/spaces",
            "/platform/api/work/v1/apps?projectId=%E8%B4%A2%E5%8A%A1+%26+A",
            "/platform/api/work/v1/apps/reviews%20%231/workflows",
        ])
        self.assertEqual(self.calls[0][2]["Authorization"], "Bearer personal-test-token")
        self.assertNotIn("Origin", self.calls[0][2])

    def test_start_and_read_run_and_evidence(self):
        self.status, self.payload = 202, {"id": "run", "status": "queued"}
        inputs = {"summary": "复核", "proof": {"name": "proof.txt", "text": "合成材料"}}
        self.assertEqual(self.client.start_run("app", "release", inputs, idempotency_key="case-1"), self.payload)
        method, path, headers, body = self.calls[0]
        self.assertEqual((method, path), ("POST", "/platform/api/work/v1/runs"))
        self.assertEqual(headers["Idempotency-Key"], "case-1")
        self.assertNotIn("Origin", headers)
        self.assertEqual(body, {"appId": "app", "releaseId": "release", "input": inputs})

        self.status, self.payload = 200, {"status": "succeeded", "evidence": [{"id": "artifact", "attempt": 2}]}
        self.assertEqual(self.client.get_run("run"), self.payload)
        self.payload = {"count": 2}
        self.assertEqual(self.client.get_evidence("run", "artifact", attempt=2), self.payload)
        self.assertEqual(self.calls[1][1], "/platform/api/work/v1/runs/run")
        self.assertEqual(self.calls[2][1], "/platform/api/work/v1/runs/run/evidence/artifact?attempt=2")

    def test_batch_decisions_and_reminders(self):
        gate = {"runId": "abc", "nodeId": "verify", "attempt": 1, "nodeAttempt": 2}
        self.payload = {"items": [{"status": "voted"}, {"status": "failed"}]}
        items = self.client.batch_decide("fin", [gate, {**gate,"runId":"other"}], action="approve")
        self.assertEqual(items, self.payload["items"])
        self.assertTrue(self.calls[0][1].endswith("/spaces/fin/decisions"))
        self.assertEqual(self.calls[0][3]["items"][0], gate)
        self.payload = {"notified": 2}
        self.assertEqual(self.client.remind("abc", node_id="verify", attempt=1,node_attempt=2), self.payload)
        self.assertTrue(self.calls[1][1].endswith("/runs/abc/remind"))
        with self.assertRaises(ValueError):
            self.client.batch_decide("fin", [gate], action="return")
        with self.assertRaises(ValueError):
            self.client.batch_decide("fin", [gate] * 51, action="approve")

    def test_webhook_documents_opt_in(self):
        self.status, self.payload = 202, {"id": "doc"}
        url = self.base + "/api/work/v1/webhooks/doc"
        trigger_webhook(url, "fixture", {}, idempotency_key="doc-1", documents=True)
        headers = {key.lower(): val for key, val in self.calls[0][2].items()}
        self.assertEqual(headers["x-lumaflow-documents"], "1")
        trigger_webhook(url, "fixture", {"doc": {"name": "a.pdf", "base64": "YQ=="}}, idempotency_key="doc-2")
        self.assertEqual({k.lower(): v for k, v in self.calls[1][2].items()}["x-lumaflow-documents"], "1")

    def test_webhook_uses_its_own_key_and_only_sends_input(self):
        self.status, self.payload = 202, {"id": "from-webhook"}
        delivery_url = self.base + "/api/work/v1/webhooks/example"
        self.assertEqual(trigger_webhook(delivery_url, "webhook-test-key", {}, idempotency_key="event-1"), "from-webhook")
        method, path, headers, body = self.calls[0]
        self.assertEqual((method, path), ("POST", "/platform/api/work/v1/webhooks/example"))
        self.assertEqual(headers["Authorization"], "Bearer webhook-test-key")
        self.assertEqual(headers["Idempotency-Key"], "event-1")
        self.assertEqual(body, {"input": {}})

    def test_api_error_keeps_status_and_sanitizes_message(self):
        for status in (400, 401, 403, 404, 409, 410, 413, 502):
            with self.subTest(status=status):
                self.status, self.payload = status, {"error": "rejected personal-test-token"}
                with self.assertRaises(APIError) as caught:
                    self.client.list_spaces()
                self.assertEqual(caught.exception.status_code, status)
                self.assertEqual(caught.exception.message, "rejected [redacted]")
        self.status, self.payload = 502, b"<html>upstream error</html>"
        with self.assertRaisesRegex(APIError, "^HTTP 502$"):
            self.client.list_spaces()

    def test_redirects_are_not_followed(self):
        self.redirect = self.base + "/other"
        self.status = 302
        with self.assertRaisesRegex(APIError, "HTTP 302"):
            self.client.list_spaces()
        with self.assertRaisesRegex(APIError, "HTTP 302"):
            self.client.start_run("app", "release", {}, idempotency_key="event-1")
        self.assertEqual(len(self.calls), 2)

    def test_protocol_errors(self):
        for payload in (b"bad JSON", {"unexpected": "shape"}, [True]):
            with self.subTest(payload=payload), self.assertRaises(ProtocolError):
                self.payload = payload
                self.client.list_spaces()
        self.status, self.payload = 202, {}
        with self.assertRaises(ProtocolError):
            self.client.start_run("app", "release", {}, idempotency_key="event-1")

    def test_transport_error_does_not_repeat_write(self):
        self.abort_response = True
        with self.assertRaises(TransportError):
            self.client.start_run("app", "release", {}, idempotency_key="event-1")
        self.assertEqual(len(self.calls), 1)

    def test_invalid_arguments_never_send_a_request(self):
        for key in ("", "a" * 101, "事件", " trial", "line\nbreak"):
            with self.subTest(key=key), self.assertRaises(ValueError):
                self.client.start_run("app", "release", {}, idempotency_key=key)
        for url in ("ftp://example.com", "https://user@example.com", "http://example.com?secret=no", "http://example.com:bad"):
            with self.subTest(url=url), self.assertRaises(ValueError):
                LumaFlowClient(url, "test-token")
        for run_id in ("", "..", "a/b"):
            with self.subTest(run_id=run_id), self.assertRaises(ValueError):
                self.client.get_run(run_id)
        with self.assertRaises(ValueError):
            self.client.get_evidence("run", "artifact", attempt=0)
        with self.assertRaises(ValueError):
            LumaFlowClient(self.base, "invalid\r\ntoken")
        with self.assertRaises(ValueError):
            LumaFlowClient(self.base, "test-token", timeout=float("nan"))
        self.assertEqual(self.calls, [])
