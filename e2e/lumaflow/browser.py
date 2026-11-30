"""PC-first Chromium acceptance against an actual LoopForge-based Luma Flow server."""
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


def nav_button(page, name, group="日常", exact=True):
    return page.get_by_role("navigation",name="工作台导航").get_by_role("group",name=group).get_by_role("button",name=name,exact=exact)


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
    nav_button(page, "流程", "配置").click()
    button(page, "新建").click()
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
        page.screenshot(path=out / "LumaFlow流程设计-PC.png", full_page=True, animations="disabled")
    flows = get(page, base, API + "/flows?projectId=" + project)
    return next(flow for flow in flows if flow["name"] == name)


def create_app(page, base, project, name, flows, columns=()):
    nav_button(page, "工作台", "配置").click()
    button(page, "新建").click()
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
    nav_button(page, "待办", exact=False).click()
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
        nav_button(owner, "成员", "配置").click()
        button(owner, "添加").click()
        panel = dialog(owner)
        panel.get_by_label("成员账号").fill(reviewer_name)
        panel.get_by_role("button",name="保存",exact=True).click()
        expect(owner.get_by_text(reviewer_name,exact=True)).to_be_visible()

        nav_button(owner, "流程", "配置").click()
        button(owner, "新建").click()
        owner.get_by_label("流程名称").fill("Agent 配置验收")
        button(owner, "Agent 角色").click()
        button(owner, "注册 Agent 角色").click()
        button(owner, "注册 Agent 角色").click()
        panel = dialog(owner)
        panel.get_by_label("角色名称").fill("发票复核样例")
        panel.get_by_label("执行器").select_option("codex")
        panel.get_by_label("工作指令").fill("汇总发票字段，标出待人工核实的内容。")
        panel.get_by_role("button",name="保存",exact=True).click()
        expect(owner.get_by_label("流程名称")).to_have_value("Agent 配置验收")
        expect(owner.get_by_role("option",name="发票复核样例")).to_have_count(1)
        assert owner.locator("#node-config").input_value().startswith("luma-agent-")
        button(owner, "发布").click()
        expect(owner.get_by_role("status").get_by_text("已发布 v1")).to_be_visible()
        nav_button(owner, "流程资源", "配置").click()
        resource_tabs = owner.get_by_role("tablist", name="资源类型")
        expect(resource_tabs.get_by_role("tab")).to_have_count(5)
        agent_tab = resource_tabs.locator("#resource-tab-agent")
        mcp_tab = resource_tabs.locator("#resource-tab-mcp")
        expect(agent_tab).to_have_attribute("aria-selected", "true")
        prior_count = int(agent_tab.locator(".resource-count").inner_text())
        agent_tab.press("ArrowRight")
        expect(resource_tabs.locator("#resource-tab-external_agent")).to_be_focused()
        owner.keyboard.press("ArrowRight")
        expect(mcp_tab).to_have_attribute("aria-selected", "true")
        expect(owner.get_by_role("tabpanel").get_by_text("请联系平台管理员注册连接。")).to_be_visible()
        mcp_tab.press("Home")
        expect(agent_tab).to_be_focused()
        resources = get(owner,base,API + "/spaces/" + project + "/resources")
        assert not resources["canManageConnections"]
        assert all("endpoint" not in item and "secretEnv" not in item for item in resources["connections"])
        assert reviewer.request.get(base + API + "/spaces/" + project + "/resources").status == 403
        assert owner.request.post(base + API + "/spaces/" + project + "/resources/connections",
                                  data={}, headers={"Origin":base}).status == 403
        base_resources = API + "/spaces/" + project + "/resources"
        bound = next(item for item in resources["agents"] if item["name"] == "发票复核样例")
        bound_row = owner.get_by_role("listitem").filter(has_text=bound["name"])
        expect(bound_row.get_by_role("button",name="删除",exact=True)).to_have_count(0)
        refused = owner.request.post(base + base_resources + "/lifecycle",
            data={"type":"agent","id":bound["id"],"action":"delete"}, headers={"Origin":base})
        assert refused.status == 409 and "只能作废" in refused.json()["error"]
        forbidden = reviewer.request.post(base + base_resources + "/lifecycle",
            data={"type":"agent","id":bound["id"],"action":"void"}, headers={"Origin":base})
        assert forbidden.status == 403

        disposable = post(owner,base,base_resources + "/agents",{
            "name":"临时复核角色","executorId":"codex","prompt":"仅用于删除验收",
        })
        nav_button(owner, "流程资源", "配置").click()
        expect(agent_tab.locator(".resource-count")).to_have_text(str(prior_count + 1))
        temporary_row = owner.get_by_role("listitem").filter(has_text=disposable["name"])
        button(temporary_row,"删除").click()
        button(dialog(owner),"取消").click()
        expect(temporary_row).to_be_visible()
        button(temporary_row,"删除").click()
        button(dialog(owner),"删除").click()
        expect(temporary_row).to_have_count(0)
        expect(agent_tab.locator(".resource-count")).to_have_text(str(prior_count))

        button(bound_row,"作废").click()
        button(dialog(owner),"作废").click()
        expect(bound_row.get_by_text("已作废",exact=True)).to_be_visible()
        expect(agent_tab.locator(".resource-count")).to_have_text(str(prior_count - 1))
        expect(agent_tab).to_be_focused()
        owner.screenshot(path=out / "LumaFlow流程资源-PC.png",full_page=True,animations="disabled")
        owner.set_viewport_size({"width":390,"height":844})
        agent_tab.press("End")
        expect(resource_tabs.locator("#resource-tab-llm")).to_be_focused()
        expect(resource_tabs.locator("#resource-tab-llm")).to_be_in_viewport()
        measure(owner)
        owner.screenshot(path=out / "LumaFlow流程资源-移动端.png",full_page=True,animations="disabled")
        owner.set_viewport_size({"width":1440,"height":900})
        owner.reload()
        expect(owner.get_by_label("工作空间",exact=True)).to_have_value(project)
        nav_button(owner, "流程资源", "配置").click()
        expect(bound_row.get_by_text("已作废",exact=True)).to_be_visible()
        catalog = get(owner,base,API + "/spaces/" + project + "/catalog")
        assert all(item["id"] not in (bound["id"],disposable["id"]) for item in catalog["agents"])
        checks.append("分类标签及键盘切换、有效数量、Agent 注册和引用保护、作废及删除、刷新保留、空间资源权限")

        monthly = create_flow(owner,base,project,"月结异常检查",[
            ("账期","period","date"),("主体","entity","text"),("科目余额","file","attachment")
        ],[
            {"label":"脚本","name":"检查负余额","config":"negative_balances","mapping":[("file","input.file")]},
            {"label":"人工审批","name":"财务复核","assignee":review_id},
        ],out)
        monthly_app = create_app(owner,base,project,"月结工作台",[monthly],["账期","主体"])
        nav_button(owner,"工作台").click()
        button(owner,"发起任务").click()
        panel = owner.get_by_role("form",name="发起任务")
        expect(panel.get_by_label("账期",exact=True)).to_have_attribute("aria-invalid","false")
        expect(panel.get_by_label("流程",exact=True)).to_have_count(0)
        panel.get_by_role("button",name="提交",exact=True).click()
        period = panel.get_by_label("账期",exact=True)
        expect(period).to_have_attribute("aria-invalid","true")
        expect(period).to_be_focused()
        expect(panel.get_by_text("请选择账期。")).to_be_visible()
        period.fill("2026-10-31")
        expect(period).to_have_attribute("aria-invalid","false")
        panel.get_by_label("主体",exact=True).fill("SYNTHETIC-A")
        upload = panel.get_by_label("科目余额",exact=True)
        upload.set_input_files({"name":"too-large.csv","mimeType":"text/csv","buffer":b"x" * (64 * 1024 + 1)})
        expect(panel.get_by_text("文件超过 64 KB",exact=False)).to_be_visible()
        panel.get_by_role("button",name="移除科目余额").click()
        expect(panel.get_by_text("too-large.csv",exact=False)).to_have_count(0)
        transfer = owner.evaluate_handle(r"""() => {
          const transfer = new DataTransfer();
          transfer.items.add(new File(["entity,account,balance\nA,1001,-2.50\nA,1002,1\nA,1003,0\n"], "sample.csv", {type:"text/csv"}));
          return transfer;
        }""")
        panel.locator(".attachment-area").dispatch_event("drop",{"dataTransfer":transfer})
        expect(panel.get_by_text("sample.csv · 1 KB")).to_be_visible()
        expect(panel.get_by_role("status").last).to_contain_text("已填写 3 / 3 项必填")
        owner.screenshot(path=out/"LumaFlow提交流程-PC.png",animations="disabled")
        owner.set_viewport_size({"width":390,"height":844})
        measure(owner)
        owner.evaluate("window.scrollTo(0,0)")
        owner.evaluate("new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))")
        owner.screenshot(path=out/"LumaFlow提交流程-移动端.png",animations="disabled")
        owner.set_viewport_size({"width":1440,"height":900})
        start_route = "**/api/work/v1/runs"
        owner.route(start_route,lambda route: route.fulfill(status=503,json={"error":"服务暂时不可用，请重试。"}))
        panel.get_by_role("button",name="提交",exact=True).click()
        expect(panel.get_by_role("alert")).to_have_text("服务暂时不可用，请重试。")
        expect(panel.get_by_label("主体",exact=True)).to_have_value("SYNTHETIC-A")
        expect(panel.get_by_text("sample.csv · 1 KB")).to_be_visible()
        owner.unroute(start_route)
        with owner.expect_response(lambda response: response.url.endswith(API+"/runs") and response.request.method == "POST") as launched:
            panel.get_by_role("button",name="提交",exact=True).click()
        start = launched.value.json()
        assert launched.value.status == 202, start
        monthly_run = wait_run(owner,base,start["id"],{"waiting"})
        evidence = get(reviewer,base,monthly_run["evidence"][0]["url"])
        assert evidence["count"] == 1 and evidence["exceptions"] == [{"subject":"A","account":"1001","balance":"-2.50","line":2}]
        assert outsider.request.get(base + API + "/runs/" + start["id"]).status in (403,404)
        assert reviewer.request.get(base + "/api/runs").status == 403
        route_pattern = "**/evidence/**"
        reviewer.route(route_pattern, lambda route: route.fulfill(status=503,json={"error":"synthetic failure"}))
        open_inbox(reviewer,project,"月结异常检查")
        detail_tabs = reviewer.get_by_role("tablist",name="任务详情")
        expect(detail_tabs.get_by_role("tab")).to_have_text(["申请详情","审批记录"])
        application = detail_tabs.get_by_role("tab",name="申请详情")
        approval = detail_tabs.get_by_role("tab",name="审批记录")
        expect(application).to_have_attribute("aria-selected","true")
        expect(reviewer.get_by_role("tabpanel",name="申请详情")).to_contain_text("SYNTHETIC-A")
        expect(reviewer.get_by_role("tabpanel",name="审批记录")).to_have_count(0)
        application.press("ArrowRight")
        expect(approval).to_be_focused()
        expect(reviewer.get_by_role("tabpanel",name="审批记录")).to_contain_text("暂无审批记录")
        approval.press("Home")
        expect(application).to_be_focused()
        expect(application).to_have_attribute("aria-selected","true")
        results = reviewer.get_by_role("region",name="运行结果",exact=True)
        expect(results.get_by_text("结果加载失败")).to_be_visible()
        reviewer.unroute(route_pattern)
        results.get_by_role("button",name="重试").click()
        expect(results.get_by_text("发现 1 条异常")).to_be_visible()
        expect(results.get_by_text("已检查 3 条")).to_be_visible()
        table = results.get_by_role("region",name="异常明细").get_by_role("table")
        expect(table.get_by_role("columnheader",name="余额")).to_be_visible()
        expect(table.get_by_role("cell",name="-2.50")).to_be_visible()
        assert results.get_by_role("link",name="下载").count() == 0
        expect(results.get_by_text("JSON",exact=False)).to_have_count(0)
        reviewer.screenshot(path=out / "LumaFlow待办详情-PC.png",full_page=True,animations="disabled")
        decide_ui(reviewer,"批准","抽查样例证据一致")
        monthly_run = wait_run(owner,base,start["id"],{"succeeded"})
        assert monthly_run["decisions"][0]["actorId"] == review_id
        button(owner,"我的任务").click()
        owner.get_by_role("tab",name="月结工作台").click()
        expect(owner.get_by_role("columnheader",name="账期")).to_be_visible()
        expect(owner.get_by_role("cell",name="SYNTHETIC-A")).to_be_visible()
        owner.get_by_role("tab",name="月结工作台").press("Home")
        expect(owner.get_by_role("tab",name="全部工作台")).to_have_attribute("aria-selected","true")
        checks.extend(["alpha.1 从空白搭建、发布、工作台配置、表单校验和上传", "alpha.1 真实脚本、角色分离、审批与合成月结对账"])

        material = create_flow(owner,base,project,"通用材料审核",[("材料类型","kind","enum",["补件","已补齐"]),("证明材料","proof","attachment")],[
            {"label":"业务 API","name":"查材料清单","config":"materials","mapping":[("kind","input.kind")]},
            {"label":"条件","name":"补件分流","field":"input.kind","equals":"补件"},
            {"label":"脚本","name":"首轮材料摘要","config":"summary","parents":[2],"route":"true","mapping":[("kind","input.kind")]},
            {"label":"外部 Agent","name":"外部审核","config":"remote_review","parents":[2],"route":"false","mapping":[("kind","input.kind")]},
            {"label":"MCP 工具","name":"证据核验","config":"review_tool","parents":[3,4],"mapping":[("kind","input.kind")]},
            {"label":"模型 API","name":"生成说明","config":"review_model","mapping":[("evidence","step_5.text")]},
            {"label":"人工审批","name":"材料复核","assignee":review_id},
        ])
        material_app = create_app(owner,base,project,"材料审核工作台",[material,monthly])
        nav_button(owner,"工作台").click()
        owner.get_by_role("tab",name="材料审核工作台").click()
        button(owner,"发起任务").click()
        multi = owner.get_by_role("form",name="发起任务")
        picker = multi.get_by_label("流程")
        picker.select_option(label="月结异常检查 · v1")
        multi.get_by_label("主体",exact=True).fill("保留的输入")
        picker.select_option(label="通用材料审核 · v1")
        multi.get_by_role("radio",name="已补齐",exact=True).check()
        picker.select_option(label="月结异常检查 · v1")
        expect(multi.get_by_label("主体",exact=True)).to_have_value("保留的输入")
        picker.select_option(label="通用材料审核 · v1")
        expect(multi.get_by_role("radio",name="已补齐",exact=True)).to_be_checked()
        button(owner,"返回").click()
        external.goto(args.example + "/")
        external.wait_for_load_state("networkidle")
        if external.get_by_label("平台账号").is_visible():
            external.get_by_label("平台账号").fill(owner_name)
            external.get_by_label("密码",exact=True).fill(PASSWORD)
            button(external,"登录").click()
        external.get_by_label("工作空间").select_option(project)
        external.wait_for_load_state("networkidle")
        external.get_by_role("tab",name="材料审核工作台").click()
        external.wait_for_load_state("networkidle")
        expect(external.get_by_role("heading",name="申请详情",exact=True)).to_be_visible()
        external.get_by_label("流程",exact=True).select_option(label="通用材料审核")
        external.get_by_label("材料类型").select_option("补件")
        external.get_by_label("证明材料").set_input_files({"name":"proof.txt","mimeType":"text/plain","buffer":b"synthetic evidence"})
        with external.expect_response(lambda response: response.url.endswith(API+"/runs") and response.request.method == "POST") as submitted:
            button(external,"提交申请").click()
        submitted_run = submitted.value.json()
        assert submitted.value.status == 202, submitted_run
        run_id = submitted_run["id"]
        first = wait_run(owner,base,run_id,{"waiting"})
        states = {node["name"]:node["status"] for node in first["nodes"]}
        assert states["首轮材料摘要"] == "succeeded" and states["外部审核"] == "skipped", states
        assert first["nodes"][4]["after"] == ["step_3","step_4"]
        assert first["nodes"][3]["route"] == "false"
        open_inbox(reviewer,project,"通用材料审核")
        expect(application).to_have_attribute("aria-selected","true")
        expect(results.get_by_text("请核对证明材料与提交部门。")).to_be_visible()
        result_table = results.get_by_role("table",name="本次运行结果")
        expect(result_table.locator(":scope > thead th")).to_have_text(["节点名称","结果描述"])
        current_order = ["查材料清单","补件分流","首轮材料摘要","证据核验","生成说明"]
        expect(result_table.locator(":scope > tbody > tr > th")).to_have_text(current_order)
        expect(results.get_by_text("证据核验完成",exact=True)).to_be_visible()
        expect(results.get_by_text("所需材料",exact=True)).to_be_visible()
        expect(results.get_by_text("证明材料",exact=True)).to_be_visible()
        graph = reviewer.get_by_role("region",name="任务流程图")
        expect(graph.locator(".canvas-links > path")).to_have_count(7)
        expect(graph.locator(".canvas-links > path[data-route=false]")).to_have_count(1)
        skipped = graph.get_by_role("button",name="外部审核",exact=False)
        expect(skipped).to_contain_text("已跳过")
        skipped.click()
        expect(skipped).to_have_attribute("aria-pressed","true")
        graph.get_by_role("button",name="材料复核",exact=False).click()
        reviewer.screenshot(path=out / "LumaFlow任务流程图-PC.png",full_page=True,animations="disabled")
        reviewer.set_viewport_size({"width":390,"height":844})
        measure(reviewer)
        approval.click()
        expect(reviewer.get_by_role("tabpanel",name="审批记录")).to_be_visible()
        application.click()
        expect(reviewer.get_by_role("tabpanel",name="申请详情")).to_contain_text("proof.txt")
        expect(result_table.locator(":scope > thead th")).to_have_text(["节点名称","结果描述"])
        assert result_table.evaluate("(table) => table.scrollWidth <= table.clientWidth")
        assert graph.evaluate("(element) => element.scrollWidth > element.clientWidth")
        reviewer.set_viewport_size({"width":1440,"height":900})
        decide_ui(reviewer,"退回","请补交证明材料")
        wait_run(owner,base,run_id,{"needs_input"})
        nav_button(owner,"我的任务").click()
        owner.get_by_role("row").filter(has_text="通用材料审核").get_by_role("button",name="查看").click()
        button(owner,"补充材料").click()
        supplement = owner.get_by_role("form",name="补充材料")
        expect(owner.get_by_text("请补交证明材料",exact=True)).to_be_visible()
        expect(supplement.get_by_role("radio",name="补件",exact=True)).to_be_checked()
        expect(supplement.get_by_text("沿用 proof.txt",exact=True)).to_be_visible()
        supplement.get_by_role("radio",name="已补齐",exact=True).check()
        with owner.expect_response(lambda response: response.url.endswith("/resubmit")) as submitted_again:
            supplement.get_by_role("button",name="重新提交").click()
        assert submitted_again.value.status == 202, submitted_again.value.text()
        assert submitted_again.value.json()["input"]["proof"] == "proof.txt"
        assert submitted_again.value.request.post_data_json["keepAttachments"] == ["proof"]
        second = wait_run(owner,base,run_id,{"waiting"})
        states = {node["name"]:node["status"] for node in second["nodes"]}
        assert states["首轮材料摘要"] == "skipped" and states["外部审核"] == "succeeded", states
        assert second["attempt"] == 2 and len(second["decisions"]) == 1
        assert {i["attempt"] for i in second["evidence"]} == {1,2}
        open_inbox(reviewer,project,"通用材料审核")
        expect(application).to_have_attribute("aria-selected","true")
        approval.click()
        expect(reviewer.get_by_role("tabpanel",name="审批记录")).to_contain_text("请补交证明材料")
        reviewer.locator(".detail").screenshot(path=out / "LumaFlow审批记录标签-PC.png",animations="disabled")
        history = results.locator("#result-history")
        expect(history.locator("summary").first).to_contain_text("历史结果")
        assert history.get_attribute("open") is None
        history.locator("summary").first.click()
        archived = history.get_by_role("table",name="第 1 次运行结果")
        expect(archived.locator(":scope > tbody > tr > th")).to_have_text(current_order)
        expect(result_table.locator(":scope > tbody > tr > th")).to_have_text(
            ["查材料清单","补件分流","外部审核","证据核验","生成说明"]
        )
        summary_result = archived.get_by_role("row").filter(has=reviewer.get_by_role("rowheader",name="首轮材料摘要",exact=True))
        expect(summary_result.get_by_text("补件",exact=True)).to_be_visible()
        decide_ui(reviewer,"批准","补充材料已核对")
        expect(approval).to_have_attribute("aria-selected","true")
        expect(reviewer.get_by_role("tabpanel",name="审批记录")).to_contain_text("补充材料已核对")
        final = wait_run(owner,base,run_id,{"succeeded"})
        assert [(x["action"],x["attempt"]) for x in final["decisions"]] == [("return",1),("approve",2)]
        button(external,"刷新任务").click()
        button(external,"查看 通用材料审核").click()
        expect(external.locator("#details")).to_contain_text(run_id)
        expect(external.locator("#details")).to_contain_text("已批准 · 补充材料已核对")
        external.screenshot(path=out / "LumaFlow自定义前台-PC.png",full_page=True,animations="disabled")
        checks.extend(["alpha.2 从空白配置 API、条件、外部 Agent、MCP、模型 API 和人工审批",
                       "alpha.2 真实协议调用合成连接，命中和默认路线及汇合",
                       "alpha.2 自定义前台提交，默认工作台退回与审批，跨前台查同一运行和证据",
                       "任务流程图显示真实分支、汇合与跳过状态，移动端画布可独立滚动"])

        nav_button(owner,"工作台").click()
        tabs = owner.get_by_role("tablist",name="工作台")
        topbar = owner.get_by_role("banner")
        expect(topbar.get_by_role("link",name="Luma Flow")).to_be_visible()
        expect(topbar.get_by_text("工作台",exact=True)).to_have_count(0)
        expect(owner.locator(".sidebar .wordmark")).to_have_count(0)
        owner.evaluate("window.scrollTo(0,0)")
        assert topbar.bounding_box()["width"] == 1440
        assert owner.locator(".sidebar").bounding_box()["y"] == topbar.bounding_box()["height"]
        assert float(owner.locator("h1").evaluate("(element) => parseFloat(getComputedStyle(element).fontSize)")) <= 25
        workspace = topbar.get_by_role("combobox",name="工作空间")
        expect(workspace).to_have_value(project)
        assert topbar.get_by_role("combobox").count() == 1
        assert owner.locator(".sidebar select, .sidebar .avatar").count() == 0
        assert 150 <= workspace.bounding_box()["width"] <= 185
        account = topbar.get_by_role("button",name="账户")
        account_panel = topbar.locator("#account-panel")
        logout = account_panel.get_by_role("button",name="退出登录")
        expect(account_panel).to_be_hidden()
        account.press("Enter")
        expect(account_panel.get_by_text(owner_name,exact=True)).to_be_visible()
        expect(logout).to_be_visible()
        avatar_box, panel_box = account.bounding_box(), account_panel.bounding_box()
        assert panel_box["y"] >= avatar_box["y"] + avatar_box["height"]
        assert abs(panel_box["x"] + panel_box["width"] - avatar_box["x"] - avatar_box["width"]) <= 2
        owner.screenshot(path=out / "LumaFlow账户菜单-PC.png",animations="disabled")
        owner.keyboard.press("Tab")
        expect(logout).to_be_focused()
        owner.keyboard.press("Escape")
        expect(account_panel).to_be_hidden()
        expect(account).to_be_focused()
        account.click()
        owner.get_by_role("heading",name="工作台",exact=True).click()
        expect(account_panel).to_be_hidden()
        expect(tabs.get_by_role("tab")).to_have_count(3)
        tabs.get_by_role("tab",name="全部工作台").press("ArrowRight")
        selected = tabs.locator('[aria-selected="true"]')
        first_name = selected.inner_text()
        assert first_name in ("月结工作台","材料审核工作台")
        expect(owner.get_by_role("tabpanel").get_by_role("heading",name=first_name)).to_be_visible()
        tabs.get_by_role("tab",name=first_name).press("Home")
        expect(tabs.get_by_role("tab",name="全部工作台")).to_have_attribute("aria-selected","true")
        assert "linear-gradient" in owner.locator(".sidebar").evaluate("(element) => getComputedStyle(element).backgroundImage")
        checks.append("蓝色渐变侧栏、内容标签和键盘切换、对应工作台内容")
        measure(owner)
        owner.screenshot(path=out / "LumaFlow工作台-PC.png",full_page=True,animations="disabled")
        owner.set_viewport_size({"width":390,"height":844})
        measure(owner)
        owner.evaluate("window.scrollTo(0,0)")
        owner.screenshot(path=out / "LumaFlow工作台-移动端.png",animations="disabled")
        owner.set_viewport_size({"width":1024,"height":768})
        measure(owner)
        owner.emulate_media(color_scheme="dark",reduced_motion="reduce")
        theme = topbar.get_by_role("button",name="深色主题")
        expect(theme).to_have_attribute("aria-pressed","false")
        assert workspace.evaluate("(element) => getComputedStyle(element).colorScheme") == "light"
        tabs.get_by_role("tab",name="材料审核工作台").click()
        theme.press("Enter")
        expect(theme).to_have_attribute("aria-pressed","true")
        expect(tabs.get_by_role("tab",name="材料审核工作台")).to_have_attribute("aria-selected","true")
        assert workspace.evaluate("(element) => getComputedStyle(element).colorScheme") == "dark"
        owner.set_viewport_size({"width":1440,"height":900})
        owner.screenshot(path=out / "LumaFlow工作台-深色.png",full_page=True,animations="disabled")
        owner.reload()
        owner.wait_for_load_state("networkidle")
        expect(theme).to_have_attribute("aria-pressed","true")
        second_tab = owner_context.new_page()
        second_tab.goto(base + "/work/")
        second_tab.wait_for_load_state("networkidle")
        second_theme = second_tab.get_by_role("button",name="深色主题")
        expect(second_theme).to_have_attribute("aria-pressed","true")
        theme.click()
        expect(second_theme).to_have_attribute("aria-pressed","false")
        second_tab.close()
        owner.set_viewport_size({"width":390,"height":844})
        workspace.select_option("new")
        panel = dialog(owner)
        panel.get_by_label("空间名称").fill("财务月结与业务核算入账综合验收工作空间")
        panel.get_by_role("button",name="创建",exact=True).click()
        expect(panel).not_to_be_visible()
        expect(workspace).to_have_attribute("title","财务月结与业务核算入账综合验收工作空间")
        expect(workspace.locator("option:checked")).to_have_text("财务月结与业务核算入账综合验收工作空间")
        measure(owner)
        workspace.select_option(project)
        expect(workspace).to_have_attribute("title","财务与共享服务")
        owner.set_viewport_size({"width":320,"height":740})
        measure(owner)
        assert topbar.bounding_box()["y"] < owner.locator(".sidebar").bounding_box()["y"]
        account.click()
        expect(logout).to_be_visible()
        narrow_panel = account_panel.bounding_box()
        assert narrow_panel["x"] >= 0 and narrow_panel["x"] + narrow_panel["width"] <= 320
        logout.click()
        expect(owner.get_by_role("heading",name="登录工作台")).to_be_visible()
        assert not errors, errors
        checks.extend(["通栏品牌、去掉重复页名、缩小标题、两个工作台入口按分组区分",
                       "运行结果固定两列，按流程图排序，历史各次沿用相同顺序，加载失败可重试",
                       "申请详情默认显示、审批记录居右、键盘切换及审批更新后保留标签",
                       "发起表单：定位必填项、附件大小校验、拖入与移除、失败保留、切换流程保留输入、补交沿用附件",
                       "紧凑空间选择，长名称可完整读取；头像打开账户弹层，支持键盘、外部点击关闭和退出登录",
                       "浅色默认、键盘切换深色、原生控件主题同步、刷新保留、跨标签同步",
                       "PC 1440、1024 与移动端 390、320 无页面横向溢出，无 JavaScript 异常"])
        print(json.dumps({"checks":checks,"application":monthly_app["id"],"run":run_id},ensure_ascii=False,indent=2))
        browser.close()


if __name__ == "__main__":
    main()
