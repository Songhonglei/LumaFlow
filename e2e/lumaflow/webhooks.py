"""UI-to-API acceptance for a Webhook pinned to a published monthly flow."""
from concurrent.futures import ThreadPoolExecutor
import json
from urllib.error import HTTPError
from urllib.request import Request, urlopen
import uuid

from browser import API, button, decide_ui, dialog, expect, get, nav_button, open_inbox, post, wait_run


def verify_webhook(owner, reviewer, base, project, output):
    flow_name = "月结异常检查"
    nav_button(owner, "触发器", "配置").click()
    trigger = button(owner, "新建 Webhook")
    trigger.press("Enter")
    expect(dialog(owner).get_by_label("名称")).to_be_focused()
    owner.keyboard.press("Escape")
    expect(trigger).to_be_focused()
    expect(nav_button(reviewer, "触发器", "配置")).to_have_count(0)

    trigger.click()
    dialog(owner).get_by_label("名称").fill("月末批次")
    dialog(owner).get_by_label("流程版本").select_option(label=flow_name + " · v1")
    manage = base + API + "/spaces/" + project + "/webhooks"
    with owner.expect_response(lambda response: response.url == manage and response.request.method == "POST") as response:
        dialog(owner).get_by_role("button", name="创建", exact=True).click()
    token = response.value.json()["token"]
    expect(dialog(owner)).to_have_accessible_name("Webhook 已创建")
    url = dialog(owner).get_by_label("接入地址").input_value()
    assert url.startswith(base + API + "/webhooks/") and token.startswith("lfwh_")
    masked = token[:9] + "…" * 4 + token[-4:]
    expect(dialog(owner).locator(".webhook-key-row code")).to_have_text(masked)
    assert token not in owner.content()
    owner.evaluate("""expected => {
        navigator.clipboard.writeText = async text => {
            if (text !== expected) throw new Error("unexpected clipboard content");
        };
    }""", token)
    dialog(owner).get_by_role("button", name="复制完整密钥", exact=True).click()
    expect(dialog(owner).get_by_role("status")).to_have_text("已复制")
    hook_id = url.rsplit("/", 1)[1]
    dialog(owner).get_by_role("button", name="完成", exact=True).click()
    expect(trigger).to_be_focused()
    row = owner.get_by_role("row").filter(has_text="月末批次")
    expect(row).to_contain_text("已启用")
    expect(row).to_contain_text(token[:9] + "…" + token[-4:])
    row.get_by_role("button", name="接入配置").click()
    expect(dialog(owner).get_by_label("接入地址")).to_have_value(url)
    sample = dialog(owner).get_by_label("请求示例").input_value()
    assert set(json.loads(sample)["input"]) == {"period", "entity", "file"}
    assert dialog(owner).get_by_role("columnheader").all_text_contents() == ["编码", "字段", "类型", "要求"]
    expect(dialog(owner).get_by_role("row").filter(has_text="period")).to_contain_text("必填")
    assert token not in owner.content()
    owner.evaluate("""expected => {
        navigator.clipboard.writeText = async text => {
            if (text !== expected) throw new Error("unexpected clipboard content");
        };
    }""", sample)
    dialog(owner).get_by_role("button", name="复制请求示例").click()
    expect(dialog(owner).locator(".toast")).to_have_class("toast visible")
    expect(dialog(owner).get_by_role("status")).to_have_text("已复制")
    expect(dialog(owner).locator(".toast")).to_be_hidden(timeout=5500)
    owner.screenshot(path=output / "Webhook接入配置.png", animations="disabled")
    dialog(owner).get_by_role("button", name="完成", exact=True).click()
    owner.screenshot(path=output / "触发器-PC.png", animations="disabled")
    assert not any("token" in hook for hook in get(owner, base, API + "/spaces/" + project + "/webhooks"))

    flow = next(flow for flow in get(owner, base, API + "/flows?projectId=" + project) if flow["name"] == flow_name)
    flow["nodes"][0]["name"] += "（新版）"
    flow["fields"].append({"key": "cost_center", "label": "成本中心", "type": "text", "required": False})
    saved = post(owner, base, API + "/flows", flow)
    release = post(owner, base, API + "/flows/" + flow["id"] + "/publish", {"revision": saved["revision"]})
    assert release["number"] == 2
    details = get(owner, base, API + "/spaces/" + project + "/webhooks/" + hook_id)
    assert details["version"] == 1 and {f["key"] for f in details["fields"]} == {"period", "entity", "file"}

    event = str(uuid.uuid4())
    values = {"period": "2026-10-31", "entity": "合成主体",
              "file": {"name": "sample.csv", "text": "entity,account,balance\nA,1001,-2.50\nA,1002,1\n"}}

    def deliver(data, code=202, key=event, credential=token):
        request = Request(url, data=json.dumps({"input": data}).encode(), headers={
            "Content-Type": "application/json", "Authorization": "Bearer " + credential, "Idempotency-Key": key,
        }, method="POST")
        try:
            response = urlopen(request, timeout=25)
        except HTTPError as error:
            response = error
        with response:
            result = json.load(response)
            assert response.code == code, (response.code, result)
            return result

    deliver(values, code=401, credential="lfwh_invalid")
    deliver({}, code=400)
    with ThreadPoolExecutor(max_workers=8) as pool:
        ids = set(pool.map(lambda _: deliver(values)["id"], range(16)))
    assert len(ids) == 1
    run_id = ids.pop()
    deliver({**values, "entity": "资料更新"}, code=409)
    run = wait_run(owner, base, run_id, {"waiting"})
    assert run["version"] == 1 and run["webhookId"] == hook_id
    assert "新版" not in run["nodes"][0]["name"]
    evidence = get(owner, base, run["evidence"][0]["url"])
    assert evidence["exceptions"] == [{"subject": "A", "account": "1001", "balance": "-2.50", "line": 2}]

    row.locator(".row-more > summary").click()
    row.get_by_role("button", name="作废密钥").click()
    expect(dialog(owner)).to_contain_text("现有密钥会立即失效")
    dialog(owner).get_by_role("button", name="作废密钥", exact=True).click()
    expect(row).to_contain_text("待生成密钥")
    deliver(values, code=401)
    row.locator(".row-more > summary").click()
    row.get_by_role("button", name="生成密钥").click()
    with owner.expect_response(lambda response: response.url == manage + "/" + hook_id + "/key") as response:
        dialog(owner).get_by_role("button", name="生成密钥", exact=True).click()
    new_token = response.value.json()["token"]
    expect(dialog(owner)).to_have_accessible_name("密钥已生成")
    expect(dialog(owner).get_by_label("接入地址")).to_have_value(url)
    new_masked = new_token[:9] + "…" * 4 + new_token[-4:]
    expect(dialog(owner).locator(".webhook-key-row code")).to_have_text(new_masked)
    assert new_token != token and new_token not in owner.content()
    dialog(owner).get_by_role("button", name="完成", exact=True).click()
    expect(row).to_contain_text(new_token[:9] + "…" + new_token[-4:])
    deliver(values, code=401)
    assert deliver(values, credential=new_token)["id"] == run_id

    row.locator(".row-more > summary").click()
    row.get_by_role("button", name="停用").click()
    expect(dialog(owner)).to_contain_text("已发起的任务会继续运行")
    dialog(owner).get_by_role("button", name="停用", exact=True).click()
    expect(row).to_contain_text("已停用")
    deliver(values, code=410, key=str(uuid.uuid4()), credential=new_token)
    open_inbox(reviewer, project, flow_name)
    expect(reviewer.get_by_text("Webhook · 流程版本 v1", exact=False)).to_be_visible()
    decide_ui(reviewer, "批准", "Webhook 月末批次已复核")
    result = wait_run(owner, base, run_id, {"succeeded"})
    assert result["decisions"][0]["note"] == "Webhook 月末批次已复核"
    print("Webhook：入参契约、掩码、原址换发、并发去重、停用、既有任务审批及对账结果回查通过")
