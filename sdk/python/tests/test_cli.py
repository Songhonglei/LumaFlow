import contextlib
import io
import json
import os
import unittest
from unittest.mock import Mock, patch

from lumaflow.cli import main


class TestCLI(unittest.TestCase):
    def setUp(self):
        self.client = Mock()
        self.client.identity.return_value = {"id": 7, "account": "test-reviewer", "scope": "approve"}
        self.run = {
            "id": "run", "projectId": "space", "ownerId": 8, "attempt": 2, "version": 1,
            "status": "waiting",
            "nodes": [{"id": "review", "attempt": 1, "status": "waiting_approval", "canDecide": True}],
        }
        self.client.get_run.return_value = self.run
        self.decision = {"id": "run:2:review:1", "actorId": 7, "action": "approve", "note": "", "applied": False}

    def invoke(self, *args):
        stdout, stderr = io.StringIO(), io.StringIO()
        with (
            patch.dict(os.environ, {"LUMAFLOW_URL": "http://127.0.0.1"}),
            patch("lumaflow.cli.LumaFlowClient", return_value=self.client),
            contextlib.redirect_stdout(stdout),
            contextlib.redirect_stderr(stderr),
        ):
            code = main(list(args))
        return code, json.loads(stdout.getvalue() or stderr.getvalue())

    def approve(self, attempt="2", node_attempt="1"):
        return self.invoke("approval", "approve", "run", "--node", "review", "--attempt", attempt,
                           "--node-attempt", node_attempt)

    def test_countersignature_replay_recognizes_my_partial_vote(self):
        self.run["decisions"] = [{**self.decision, "id": "run:2:review:1@12",
                                 "principalId": 12, "partial": True, "applied": True}]
        code, result = self.approve()
        self.assertEqual(code, 0)
        self.assertTrue(result["decision"]["partial"])
        self.client.decide.assert_not_called()

    def test_self_approval_reports_permission_failure_without_writing(self):
        self.run["ownerId"] = 7
        self.run["nodes"][0]["canDecide"] = False
        code, result = self.approve()
        self.assertEqual((code, result["httpStatus"]), (3, 403))
        self.assertIn("their own task", result["error"])
        self.client.decide.assert_not_called()

    def test_approval_conflicts_distinguish_stale_attempts_and_saved_decisions(self):
        self.run["decisions"] = [
            {**self.decision, "id": "run:1:review:1", "action": "return"},
            {**self.decision, "action": "return"},
        ]
        for attempt, message in (("1", "Run attempt changed"), ("2", "different decision")):
            with self.subTest(attempt=attempt):
                code, result = self.approve(attempt)
                self.assertEqual((code, result["httpStatus"]), (4, 409))
                self.assertIn(message, result["error"])
        code, result = self.approve(node_attempt="2")
        self.assertEqual((code, result["httpStatus"]), (4, 409))
        self.assertIn("Node attempt changed", result["error"])
        self.client.decide.assert_not_called()

    def test_non_assignee_permission_is_distinct_from_a_blocked_approval(self):
        node = self.run["nodes"][0]
        node["canDecide"] = False
        for assignee, expected in (
            ("another-reviewer", (3, 403)),
            ("test-reviewer", (4, 409)),
        ):
            with self.subTest(assignee=assignee):
                node["assignee"] = {"account": assignee}
                code, result = self.approve()
                self.assertEqual((code, result["httpStatus"]), expected)
        self.client.decide.assert_not_called()

    def test_pending_decision_is_read_back_without_resubmitting(self):
        pending = {**self.run, "decisions": [self.decision]}
        applied = {**self.run, "status": "succeeded", "decisions": [{**self.decision, "applied": True}]}
        self.client.get_run.side_effect = [self.run, pending, applied, applied]

        code, result = self.approve()
        self.assertEqual((code, result["status"]), (6, "pending"))
        code, result = self.approve()
        self.assertEqual((code, result["status"], result["runStatus"]), (0, "applied", "succeeded"))
        self.client.decide.assert_called_once()

    def test_inline_input_explains_file_and_stdin_without_echoing_values(self):
        code, result = self.invoke("run", "start", "--app", "app", "--release", "rel",
                                   "--input", '{"memo":"input-value"}', "--idempotency-key", "event")
        self.assertEqual(code, 2)
        self.assertIn("JSON file path", result["error"])
        self.assertIn("--input -", result["error"])
        self.assertNotIn("input-value", result["error"])
        self.client.start_run.assert_not_called()
