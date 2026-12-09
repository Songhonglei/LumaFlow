"""MySQL run-boundary acceptance. Run prepare, restart Luma Flow, then resume."""
import argparse
from concurrent.futures import ThreadPoolExecutor
from http.cookiejar import CookieJar
import json
from pathlib import Path
import secrets
import time
from urllib.error import HTTPError
from urllib.request import build_opener, HTTPCookieProcessor, Request
import uuid

WORK = "/api/work/v1"


class Client:
    def __init__(self, base):
        self.base = base
        self.jar = CookieJar()
        self.opener = build_opener(HTTPCookieProcessor(self.jar))

    def call(self, path, body=None, method=None, key=None, expected=(200, 201, 202)):
        headers = {"Origin": self.base, "Content-Type": "application/json"}
        if key:
            headers["Idempotency-Key"] = key
        request = Request(self.base + path, data=None if body is None else json.dumps(body).encode(), headers=headers, method=method)
        try:
            response = self.opener.open(request, timeout=25)
        except HTTPError as error:
            response = error
        result = json.loads(response.read())
        assert response.code in expected, (path, response.code, result)
        return response.code, result

    def login(self, name, password, create=False):
        credentials = {"login": name, "password": password}
        if create:
            credentials["confirmPassword"] = password
        self.call("/api/auth/" + ("register" if create else "password"), credentials)
        return self.call(WORK + "/session")[1]


def wait(client, run_id, *statuses):
    for _ in range(160):
        _, result = client.call(WORK + "/runs/" + run_id)
        if result["status"] in statuses:
            return result
        time.sleep(0.15)
    raise AssertionError(result)


def prepare(base, checkpoint):
    owner, reviewer, outsider = (Client(base) for _ in range(3))
    suffix = uuid.uuid4().hex[:7]
    password = "synthetic-" + secrets.token_hex(12)
    names = ["runtime-" + role + "-" + suffix for role in ("owner", "review", "other")]
    for actor, name in zip((owner, reviewer, outsider), names):
        actor.login(name, password, create=True)
    reviewer_id = reviewer.call(WORK + "/session")[1]["id"]
    project = owner.call(WORK + "/spaces", {"name":"恢复与幂等验收"})[1]["id"]
    owner.call(WORK + "/spaces/" + project + "/member", {"login":names[1],"role":"member"}, method="PUT")
    flow = owner.call(WORK + "/flows", {"projectId":project,"name":"版本与并发","fields":[
        {"key":"file","label":"科目余额","type":"attachment","required":True}
    ],"nodes":[
        {"id":"check","name":"检查","type":"script","config":"negative_balances","mapping":{"file":"input.file"}},
        {"id":"review","name":"审批","type":"approval","assignee":reviewer_id,"after":["check"]}
    ]})[1]
    published = owner.call(WORK + "/flows/" + flow["id"] + "/publish",{"revision":flow["revision"]})[1]
    app_id = owner.call(WORK + "/apps",{"projectId":project,"name":"恢复验证入口","flows":[flow["id"]]})[1]["id"]
    csv = "entity,account,balance\nA,1001,-4\nA"
    csv += " " * (64 * 1024 - len(csv.encode()) - len(",1002,3\n")) + ",1002,3\n"
    input_data = {"file":{"name":"rows.csv","text":csv}}
    payload = {"appId":app_id,"releaseId":published["id"],"input":input_data}
    oversized = {"file":{"name":"rows.csv","text":csv + " "}}
    _, rejected = owner.call(WORK + "/runs",{**payload,"input":oversized},key=str(uuid.uuid4()),expected=(400,))
    assert "64 KB" in rejected["error"], rejected
    submit_key = str(uuid.uuid4())
    def submit_again(_):
        return owner.call(WORK + "/runs",payload,key=submit_key)[1]["id"]
    with ThreadPoolExecutor(max_workers=8) as pool:
        ids = set(pool.map(submit_again,range(16)))
    assert len(ids) == 1, ids
    run_id = ids.pop()
    owner.call(WORK + "/runs",{**payload,"input":{"file":{"name":"rows.csv","text":"different"}}},key=submit_key,expected=(409,))
    result = wait(owner,run_id,"waiting")
    invisible = outsider.call(WORK+"/runs/"+run_id,expected=(403,404))
    assert invisible[0] in (403,404)
    reviewer.call("/api/runs",expected=(403,))
    owner.call(WORK+"/runs/"+run_id+"/decision",{"action":"approve","nodeId":"review","attempt":1,"nodeAttempt":1,"note":""},expected=(403,))

    flow["name"] = "版本与并发 v2"
    flow["nodes"][0]["name"] = "新版检查"
    flow = owner.call(WORK+"/flows",flow)[1]
    released_v2 = owner.call(WORK+"/flows/"+flow["id"]+"/publish",{"revision":flow["revision"]})[1]
    assert released_v2["number"] == 2
    assert owner.call(WORK+"/flows/"+flow["id"]+"/publish",{"revision":flow["revision"]})[1]["number"] == 2
    assert owner.call(WORK+"/flows",flow)[1]["revision"] == flow["revision"]
    assert result["version"] == 1 and wait(owner,run_id,"waiting")["nodes"][0]["name"] == "检查"

    failed = owner.call(WORK+"/runs",{**payload,"releaseId":released_v2["id"],"input":{"file":{"name":"bad.csv","text":"bad\nline\n"}}},key=str(uuid.uuid4()))[1]
    assert wait(owner,failed["id"],"failed")["nodes"][0]["attempt"] == 1
    owner.call(WORK+"/runs/"+failed["id"]+"/retry",{})
    assert wait(owner,failed["id"],"failed")["nodes"][0]["attempt"] == 2

    cancel = owner.call(WORK+"/runs",{**payload,"releaseId":released_v2["id"]},key=str(uuid.uuid4()))[1]
    wait(owner,cancel["id"],"waiting")
    owner.call(WORK+"/runs/"+cancel["id"]+"/cancel",{})
    assert wait(owner,cancel["id"],"cancelled")["decisions"] == []

    fd = checkpoint.open("x")
    with fd:
        json.dump({"names":names[:2],"password":password,"run":run_id,"reviewer":reviewer_id},fd)
    checkpoint.chmod(0o600)
    print("通过：16 次并发发起去重、请求冲突、权限隔离、发布幂等、原版本固定、脚本失败重试、取消")


def resume(base, checkpoint):
    state = json.loads(checkpoint.read_text())
    owner, reviewer = Client(base), Client(base)
    for actor, name in zip((owner,reviewer), state["names"]):
        actor.login(name,state["password"])
    run_id = state["run"]
    waiting = wait(reviewer,run_id,"waiting")
    assert waiting["version"] == 1 and waiting["canReview"] and waiting["nodes"][0]["name"] == "检查"
    approve = {"action":"approve","nodeId":"review","attempt":1,"nodeAttempt":1,"note":"重启后已恢复"}
    def decide(body):
        return reviewer.call(WORK+"/runs/"+run_id+"/decision",body,expected=(200,409))[0]
    with ThreadPoolExecutor(max_workers=2) as pool:
        codes = list(pool.map(decide,[approve,{**approve,"action":"return"}]))
    assert sorted(codes) == [200,409], codes
    final = wait(owner,run_id,"succeeded","needs_input")
    assert len(final["decisions"]) == 1 and final["decisions"][0]["actorId"] == state["reviewer"]
    decision = final["decisions"][0]
    assert decide({**approve,"action":decision["action"]}) == 200
    assert len(wait(owner,run_id,final["status"])["decisions"]) == 1
    prior = final["evidence"][0]
    assert owner.call(prior["url"])[1]["count"] == 1
    print("通过：停机重启后保留旧版待办及证据、并发批准与退回只接受一次、重复决定返回原结果")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("stage", choices=["prepare","resume"])
    parser.add_argument("--platform", default="http://127.0.0.1:18942")
    parser.add_argument("--checkpoint", type=Path, required=True)
    args = parser.parse_args()
    globals()[args.stage](args.platform,args.checkpoint)
