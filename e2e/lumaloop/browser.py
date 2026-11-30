"""PC-first Chromium acceptance against an actual LoopForge-based LumaLoop server."""
import argparse
import json
from pathlib import Path
import secrets
import uuid

from playwright.sync_api import sync_playwright, expect

API = "/api/work/v1"
PASSWORD = "synthetic-" + secrets.token_hex(10)


def button(page, name):
    return page.get_by_role("button", name=name, exact=True)


def dialog(page):
    return page.get_by_role("dialog")


def sign_up(page, base, name):
    page.goto(base + "/work/")
    page.wait_for_load_state("networkidle")
    title = page.locator("h1").inner_text()
    if title == "登录工作台":
        button(page, "创建账号").click()
    page.get_by_label("账号", exact=True).fill(name)
    page.get_by_label("密码", exact=True).fill(PASSWORD)
    button(page, "创建账号").click()
    expect(page.get_by_label("工作空间", exact=True)).to_be_visible()


def post(page, base, endpoint, body, method="POST", key=None):
    headers = {"Origin": base}
    if key:
        headers["Idempotency-Key"] = key
    response = page.request.fetch(base + endpoint, method=method, data=body, headers=headers)
    assert response.ok, (endpoint, response.status, response.text())
    return response.json()


def get(page, base, endpoint):
    response = page.request.get(base + endpoint)
    assert response.ok, (endpoint, response.status, response.text())
    return response.json()


def add_mapping(page, key, ref):
    button(page, "添加映射").click()
    control = page.get_by_label("参数名", exact=True).last
    control.fill(key)
    control.press("Tab")
    page.get_by_label("来源", exact=True).last.select_option(ref)


def create_flow(page, base, project, name, fields, nodes, out=None):
    button(page, "流程设计").click()
    button(page, "新建流程").click()
    page.get_by_label("流程名称").fill(name)
    button(page, "发起表单").click()
    for i, (label, key, kind, *extra) in enumerate(fields):
        button(page, "添加字段").click()
        page.locator(f"#field-label-{i}").fill(label)
        page.locator(f"#field-key-{i}").fill(key)
        page.locator(f"#field-type-{i}").select_option(kind)
        if kind == "enum":
            page.locator(f"#field-options-{i}").fill("\n".join(extra[0]))
    button(page, "节点画布").click()
    for i, node in enumerate(nodes):
        button(page, node["label"]).click()
        page.get_by_label("节点名称").fill(node["name"])
        page.get_by_label("节点名称").press("Tab")
        if "config" in node:
            page.locator("#node-config").select_option(node["config"])
        if "assignee" in node:
            page.get_by_label("审批人").select_option(str(node["assignee"]))
        if "field" in node:
            page.get_by_label("比较字段").select_option(node["field"])
            page.get_by_label("等于", exact=True).fill(node["equals"])
        expected = node.get("parents", [i] if i else [])
        if i and expected != [i]:
            for j in range(1, i + 1):
                checkbox = page.locator(f'[data-parent="step_{j}"]')
                checkbox.set_checked(j in expected)
        if "route" in node:
            page.get_by_label("分支路线").select_option(node["route"])
        for key, ref in node.get("mapping", []):
            add_mapping(page, key, ref)
    button(page, "发布").click()
    expect(page.get_by_role("status").get_by_text("已发布 v1")).to_be_visible(timeout=15000)
    if out:
        page.screenshot(path=out / "LumaLoop流程设计-PC.png", full_page=True, animations="disabled")
    flows = get(page, base, API + "/flows?projectId=" + project)
    return next(flow for flow in flows if flow["name"] == name)


def create_app(page, base, project, name, flows, columns=()):
    button(page, "工作台配置").click()
    button(page, "新建工作台").click()
    panel = dialog(page)
    panel.get_by_label("工作台名称").fill(name)
    for flow in flows:
        panel.get_by_label(flow["name"], exact=True).check()
    panel.get_by_label("版本", exact=True).check()
    for column in columns:
        panel.get_by_label(column, exact=True).check()
    panel.get_by_role("button", name="保存", exact=True).click()
    expect(page.get_by_role("status").get_by_text("工作台已保存")).to_be_visible()
    return next(app for app in get(page, base, API + "/apps?projectId=" + project) if app["name"] == name)


def wait_run(page, base, run_id, states):
    for _ in range(100):
        run = get(page, base, API + "/runs/" + run_id)
        if run["status"] in states:
            return run
        if run["status"] == "failed":
            raise AssertionError(json.dumps(run, ensure_ascii=False))
        page.wait_for_timeout(150)
    raise AssertionError(run)


def open_inbox(page, project, name):
    if page.get_by_label("工作空间", exact=True).locator(f'option[value="{project}"]').count() == 0:
        page.reload()
        page.wait_for_load_state("networkidle")
    page.get_by_label("工作空间", exact=True).select_option(project)
    page.get_by_role("button", name="待我处理", exact=False).click()
    row = page.get_by_role("row").filter(has_text=name)
    expect(row).to_be_visible(timeout=15000)
    row.get_by_role("button", name="处理").click()


def decide_ui(page, action, note):
    button(page, action).click()
    panel = dialog(page)
    panel.get_by_label("审批意见" if action == "批准" else "退回原因").fill(note)
    panel.get_by_role("button", name=action, exact=True).click()
    expect(panel).not_to_be_visible(timeout=10000)


def measure(page):
    assert page.evaluate("document.documentElement.scrollWidth <= window.innerWidth")
    assert page.locator("h1").count() == 1


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--platform", default="http://127.0.0.1:18942")
    parser.add_argument("--example", default="http://localhost:18944")
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--chromium", default=None)
    args = parser.parse_args()
    base, out = args.platform, args.output
    out.mkdir(parents=True, exist_ok=True)
    errors, checks = [], []
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch(headless=True, executable_path=args.chromium)
        owner_context = browser.new_context(viewport={"width":1440,"height":900},color_scheme="light")
        owner = owner_context.new_page()
        reviewer = browser.new_context(viewport={"width":1440,"height":900}, color_scheme="light").new_page()
        external = browser.new_context(viewport={"width":1280,"height":900}, color_scheme="light").new_page()
        outsider = browser.new_context().new_page()
        for client in (owner, reviewer, external, outsider):
            client.on("pageerror", lambda error: errors.append(str(error)))
        token = uuid.uuid4().hex[:9]
        owner_name, reviewer_name = "luma-maker-" + token, "luma-review-" + token
        sign_up(owner, base, owner_name)
        sign_up(reviewer, base, reviewer_name)
        sign_up(outsider, base, "luma-other-" + token)
        review_id = get(reviewer, base, API + "/session")["id"]
        owner.get_by_label("工作空间", exact=True).select_option("new")
        panel = dialog(owner)
        panel.get_by_label("空间名称").fill("财务与共享服务")
        panel.get_by_role("button", name="创建", exact=True).click()
        expect(owner.get_by_role("heading",name="工作台",exact=True)).to_be_visible()
        project = owner.get_by_label("工作空间", exact=True).input_value()
        button(owner, "空间成员").click()
        button(owner, "添加成员").click()
        panel = dialog(owner)
        panel.get_by_label("成员账号").fill(reviewer_name)
        panel.get_by_role("button",name="保存",exact=True).click()
        expect(owner.get_by_text(reviewer_name,exact=True)).to_be_visible()

        monthly = create_flow(owner,base,project,"月结异常检查",[
            ("账期","period","date"),("主体","entity","text"),("科目余额","file","attachment")
        ],[
            {"label":"脚本","name":"检查负余额","config":"negative_balances","mapping":[("file","input.file")]},
            {"label":"人工审批","name":"财务复核","assignee":review_id},
        ],out)
        monthly_app = create_app(owner,base,project,"月结工作台",[monthly],["账期","主体"])
        button(owner,"工作台").click()
        button(owner,"发起任务").click()
        panel = dialog(owner)
        panel.get_by_role("button",name="提交",exact=True).click()
        expect(panel.get_by_label("账期",exact=True)).to_have_attribute("aria-invalid","true")
        panel.get_by_label("账期",exact=True).fill("2026-10-31")
        panel.get_by_label("主体",exact=True).fill("SYNTHETIC-A")
        panel.get_by_label("科目余额",exact=True).set_input_files({"name":"sample.csv","mimeType":"text/csv","buffer":b"entity,account,balance\nA,1001,-2.50\nA,1002,1\nA,1003,0\n"})
        with owner.expect_response(lambda response: response.url.endswith(API+"/runs") and response.request.method == "POST") as launched:
            panel.get_by_role("button",name="提交",exact=True).click()
        start = launched.value.json()
        assert launched.value.status == 202, start
        monthly_run = wait_run(owner,base,start["id"],{"waiting"})
        evidence = get(reviewer,base,monthly_run["evidence"][0]["url"])
        assert evidence["count"] == 1 and evidence["exceptions"] == [{"subject":"A","account":"1001","balance":"-2.50","line":2}]
        assert outsider.request.get(base + API + "/runs/" + start["id"]).status in (403,404)
        assert reviewer.request.get(base + "/api/runs").status == 403
        open_inbox(reviewer,project,"月结异常检查")
        reviewer.screenshot(path=out / "LumaLoop待办详情-PC.png",full_page=True,animations="disabled")
        with reviewer.expect_download() as downloaded:
            reviewer.get_by_role("link",name="下载",exact=True).click()
        assert downloaded.value.suggested_filename == "step_1-result.json"
        decide_ui(reviewer,"批准","抽查样例证据一致")
        monthly_run = wait_run(owner,base,start["id"],{"succeeded"})
        assert monthly_run["decisions"][0]["actorId"] == review_id
        button(owner,"我的任务").click()
        owner.get_by_label("筛选工作台").select_option(monthly_app["id"])
        expect(owner.get_by_role("columnheader",name="账期")).to_be_visible()
        expect(owner.get_by_role("cell",name="SYNTHETIC-A")).to_be_visible()
        owner.get_by_label("筛选工作台").select_option("")
        checks.extend(["alpha.1 从空白搭建、发布、工作台配置、表单校验和上传", "alpha.1 真实脚本、角色分离、审批与合成月结对账"])

        material = create_flow(owner,base,project,"通用材料审核",[("材料类型","kind","enum",["补件","已补齐"])],[
            {"label":"业务 API","name":"查材料清单","config":"materials","mapping":[("kind","input.kind")]},
            {"label":"条件","name":"补件分流","field":"input.kind","equals":"补件"},
            {"label":"脚本","name":"首轮材料摘要","config":"summary","parents":[2],"route":"true","mapping":[("kind","input.kind")]},
            {"label":"外部 Agent","name":"外部审核","config":"remote_review","parents":[2],"route":"false","mapping":[("kind","input.kind")]},
            {"label":"MCP 工具","name":"证据核验","config":"review_tool","parents":[3,4],"mapping":[("kind","input.kind")]},
            {"label":"模型 API","name":"生成说明","config":"review_model","mapping":[("evidence","step_5.text")]},
            {"label":"人工审批","name":"材料复核","assignee":review_id},
        ])
        material_app = create_app(owner,base,project,"材料审核工作台",[material])
        external.goto(args.example + "/")
        external.wait_for_load_state("networkidle")
        if external.get_by_label("平台账号").is_visible():
            external.get_by_label("平台账号").fill(owner_name)
            external.get_by_label("密码",exact=True).fill(PASSWORD)
            button(external,"登录").click()
        external.get_by_label("工作空间").select_option(project)
        external.wait_for_load_state("networkidle")
        external.get_by_label("工作台").select_option(material_app["id"])
        external.wait_for_load_state("networkidle")
        external.get_by_label("材料类型").select_option("补件")
        with external.expect_response(lambda response: response.url.endswith(API+"/runs") and response.request.method == "POST") as submitted:
            button(external,"提交材料").click()
        submitted_run = submitted.value.json()
        assert submitted.value.status == 202, submitted_run
        run_id = submitted_run["id"]
        first = wait_run(owner,base,run_id,{"waiting"})
        states = {node["name"]:node["status"] for node in first["nodes"]}
        assert states["首轮材料摘要"] == "succeeded" and states["外部审核"] == "skipped", states
        open_inbox(reviewer,project,"通用材料审核")
        decide_ui(reviewer,"退回","请补交证明材料")
        wait_run(owner,base,run_id,{"needs_input"})
        post(owner,base,API + "/runs/" + run_id + "/resubmit",{"attempt":1,"input":{"kind":"已补齐"}})
        second = wait_run(owner,base,run_id,{"waiting"})
        states = {node["name"]:node["status"] for node in second["nodes"]}
        assert states["首轮材料摘要"] == "skipped" and states["外部审核"] == "succeeded", states
        assert second["attempt"] == 2 and len(second["decisions"]) == 1
        assert {i["attempt"] for i in second["evidence"]} == {1,2}
        open_inbox(reviewer,project,"通用材料审核")
        decide_ui(reviewer,"批准","补充材料已核对")
        final = wait_run(owner,base,run_id,{"succeeded"})
        assert [(x["action"],x["attempt"]) for x in final["decisions"]] == [("return",1),("approve",2)]
        button(external,"刷新任务").click()
        button(external,"查看 通用材料审核").click()
        expect(external.locator("#details")).to_contain_text(run_id)
        expect(external.locator("#details")).to_contain_text("已批准 · 补充材料已核对")
        external.screenshot(path=out / "LumaLoop自定义前台-PC.png",full_page=True,animations="disabled")
        checks.extend(["alpha.2 从空白配置 API、条件、外部 Agent、MCP、模型 API 和人工审批",
                       "alpha.2 真实协议调用合成连接，命中和默认路线及汇合",
                       "alpha.2 自定义前台提交，默认工作台退回与审批，跨前台查同一运行和证据"])

        button(owner,"工作台").click()
        expect(owner.get_by_text("月结工作台",exact=True).last).to_be_visible()
        measure(owner)
        owner.screenshot(path=out / "LumaLoop工作台-PC.png",full_page=True,animations="disabled")
        owner.set_viewport_size({"width":390,"height":844})
        measure(owner)
        owner.screenshot(path=out / "LumaLoop工作台-移动端.png",full_page=True,animations="disabled")
        owner.set_viewport_size({"width":1024,"height":768})
        measure(owner)
        owner.emulate_media(color_scheme="dark",reduced_motion="reduce")
        owner.screenshot(path=out / "LumaLoop工作台-深色.png",full_page=True,animations="disabled")
        assert not errors, errors
        checks.append("PC 1440、1024 与移动端 390 无页面横向溢出，深色与减弱动效可渲染，无 JavaScript 异常")
        print(json.dumps({"checks":checks,"application":monthly_app["id"],"run":run_id},ensure_ascii=False,indent=2))
        browser.close()


if __name__ == "__main__":
    main()
