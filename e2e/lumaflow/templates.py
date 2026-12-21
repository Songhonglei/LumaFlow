"""First-use acceptance for both built-in workflow templates."""
import argparse
from pathlib import Path
import uuid

from browser import API, PASSWORD, button, create_app, decide_ui, dialog, expect, get, measure
from browser import nav_button, open_inbox, open_submission, sign_up, sync_playwright, wait_run
from webhooks import verify_webhook


def open_template(page, name):
    nav_button(page, "流程", "配置").click()
    trigger = button(page, "从模板创建")
    trigger.click()
    picker = dialog(page).get_by_label("流程模板")
    expect(picker).to_be_focused()
    picker.press("Escape")
    expect(dialog(page)).not_to_be_visible()
    expect(trigger).to_be_focused()
    trigger.click()
    picker.select_option(label=name)
    dialog(page).get_by_role("button", name="创建草稿").click()
    expect(page.get_by_label("流程名称")).to_have_value(name)
    expect(page.get_by_label("审批人")).to_be_focused()


def publish(page, base, project, name):
    button(page, "发布").click()
    expect(page.get_by_role("status")).to_contain_text("已发布 v1")
    return next(flow for flow in get(page, base, API + "/flows?projectId=" + project) if flow["name"] == name)


def submit(page, form, action="提交", endpoint="/runs"):
    with page.expect_response(lambda res: res.url.endswith(endpoint) and res.request.method == "POST") as call:
        form.get_by_role("button", name=action, exact=True).click()
    response = call.value
    assert response.status == 202, response.text()
    return response.json()["id"]


def monthly_input(form, csv):
    period = form.get_by_label("账期", exact=True)
    period.fill("2026-10-31")
    trigger = form.locator("#f-period + .date-trigger")
    expect(trigger).to_have_text("2026/10/31")
    trigger.click()
    expect(form.page.locator(".calendar-days button")).to_have_count(42)
    form.page.keyboard.press("ArrowRight")
    form.page.keyboard.press("Enter")
    expect(period).to_have_value("2026-11-01")
    trigger.click()
    form.page.keyboard.press("ArrowLeft")
    form.page.keyboard.press("Enter")
    expect(period).to_have_value("2026-10-31")
    form.get_by_label("主体", exact=True).fill("合成主体")
    form.get_by_label("科目余额", exact=True).set_input_files({
        "name": "sample.csv", "mimeType": "text/csv", "buffer": csv.encode(),
    })


def monthly_flow(owner, reviewer, base, project, reviewer_id, output):
    name = "月结异常检查"
    open_template(owner, name)
    button(owner, "发布").click()
    check = owner.get_by_role("dialog", name="发布前检查")
    check.get_by_role("button", name="选择可用的审批人", exact=False).click()
    expect(check).not_to_be_visible()
    expect(owner.get_by_label("审批人")).to_be_focused()
    owner.get_by_label("审批人").select_option(str(reviewer_id))
    expect(owner.get_by_role("alert")).to_have_count(0)
    for width in (1440, 1024, 800):
        owner.set_viewport_size({"width": width, "height": 900})
        bar, canvas, settings = [owner.locator(css).bounding_box() for css in
                                 (".designer .toolbox", "#flow-canvas", ".designer .inspector")]
        assert bar["y"] + bar["height"] <= canvas["y"]
        assert canvas["y"] == settings["y"] and canvas["height"] == settings["height"]
        assert abs(bar["x"] + bar["width"] - settings["x"] - settings["width"]) < 1
    owner.set_viewport_size({"width": 1440, "height": 900})
    owner.screenshot(path=output / "月结模板-PC.png", animations="disabled")
    owner.set_viewport_size({"width": 390, "height": 844})
    measure(owner)
    owner.set_viewport_size({"width": 1440, "height": 900})

    original = "entity,account,balance\nA,1001,-2.50\nA,1002,1\n"
    button(owner, "试跑").click()
    trial = owner.get_by_role("form", name="试跑草稿")
    monthly_input(trial, original)
    trial_id = submit(owner, trial, "开始试跑", "/test")
    assert wait_run(owner, base, trial_id, {"waiting"})["version"] == 0
    button(owner, "取消任务").click()
    panel = dialog(owner)
    panel.get_by_role("button", name="确认取消", exact=True).click()
    wait_run(owner, base, trial_id, {"cancelled"})
    button(owner, "返回").click()
    flow = publish(owner, base, project, name)
    create_app(owner, base, project, "月结工作台", [flow])

    nav_button(owner, "工作台").click()
    form = open_submission(owner, name)
    monthly_input(form, original)
    run = submit(owner, form)
    pending = wait_run(owner, base, run, {"waiting"})
    evidence = get(owner, base, pending["evidence"][0]["url"])
    assert evidence["exceptions"] == [{"subject": "A", "account": "1001", "balance": "-2.50", "line": 2}]
    open_inbox(reviewer, project, name)
    results = reviewer.get_by_role("tabpanel", name="运行记录", exact=True)
    previous = results.locator("#result-previous")
    expect(previous.get_by_role("cell", name="-2.50", exact=True)).not_to_be_visible()
    previous.locator("summary").click()
    expect(previous.get_by_role("cell", name="-2.50", exact=True)).to_be_visible()
    decide_ui(reviewer, "退回", "请更新科目余额")
    wait_run(owner, base, run, {"needs_input"})

    nav_button(owner, "工作台").click()
    owner.get_by_role("tab", name="我发起的").click()
    owner.locator(f'button[data-action="view-run"][data-id="{run}"]').click()
    button(owner, "补充材料").click()
    supplement = owner.get_by_role("form", name="补充材料")
    monthly_input(supplement, original.replace("-2.50", "2.50"))
    assert submit(owner, supplement, "重新提交", "/resubmit") == run
    pending = wait_run(owner, base, run, {"waiting"})
    current = next(item for item in pending["evidence"] if item["attempt"] == 2)
    assert get(owner, base, current["url"])["count"] == 0
    open_inbox(reviewer, project, name)
    decide_ui(reviewer, "批准", "余额已复核")
    result = wait_run(owner, base, run, {"succeeded"})
    assert result["version"] == 1 and [item["action"] for item in result["decisions"]] == ["return", "approve"]
    assert get(owner, base, evidence_url(result, 1)) == evidence
    print("月结模板：试跑、发布、合成 CSV 对账、退回补交、批准和首轮证据回查通过")


def evidence_url(run, attempt):
    return next(item["url"] for item in run["evidence"] if item["attempt"] == attempt)


def material_flow(owner, reviewer, external, base, example, project, owner_name, reviewer_id):
    name = "材料审核"
    open_template(owner, name)
    expect(owner.get_by_label("审批人")).to_have_value("")
    owner.get_by_label("审批人").select_option(str(reviewer_id))
    flow = publish(owner, base, project, name)
    create_app(owner, base, project, "材料工作台", [flow])
    external.goto(example + "/")
    external.wait_for_load_state("networkidle")
    external.get_by_label("平台账号").fill(owner_name)
    external.get_by_label("密码", exact=True).fill(PASSWORD)
    button(external, "登录").click()
    external.get_by_label("工作空间").select_option(project)
    external.get_by_role("tab", name="材料工作台").click()
    external.get_by_label("申请说明").fill("合成材料")
    external.get_by_label("材料类型").select_option("补件")
    run = submit(external, external, "提交申请")
    pending = wait_run(owner, base, run, {"waiting"})
    nodes = {node["id"]: node["status"] for node in pending["nodes"]}
    assert nodes["missing"] == "succeeded" and nodes["ready"] == "skipped", nodes
    open_inbox(reviewer, project, name)
    decide_ui(reviewer, "批准", "材料已复核")
    result = wait_run(owner, base, run, {"succeeded"})
    assert result["decisions"][0]["note"] == "材料已复核"
    button(external, "刷新任务").click()
    button(external, "查看 " + name).click()
    expect(external.locator("#details")).to_contain_text(run)
    expect(external.locator("#details")).to_contain_text("已批准 · 材料已复核")
    approval = get(external, example, API + "/runs/" + run)
    assert approval["id"] == run and approval["status"] == "succeeded"
    assert approval["decisions"][0]["note"] == "材料已复核"
    assert approval["evidence"]
    print("材料模板：独立前台发起、分支、默认工作台批准、原前台结果读回通过")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--platform", default="http://127.0.0.1:18942")
    parser.add_argument("--example", default="http://127.0.0.1:18944")
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("--chromium")
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=True)
    suffix = uuid.uuid4().hex[:9]
    maker_name, reviewer_name = ("template-" + role + "-" + suffix for role in ("maker", "reviewer"))
    with sync_playwright() as playwright:
        browser = playwright.chromium.launch(headless=True, executable_path=args.chromium)
        owner, reviewer, external = (browser.new_page(viewport={"width": 1440, "height": 900}) for _ in range(3))
        errors = []
        for page in (owner, reviewer, external):
            page.on("pageerror", lambda error: errors.append(str(error)))
        sign_up(owner, args.platform, maker_name)
        sign_up(reviewer, args.platform, reviewer_name)
        reviewer_id = get(reviewer, args.platform, API + "/session")["id"]
        workspace = owner.get_by_label("工作空间", exact=True)
        workspace.select_option("new")
        workspace_name = "模板验收 " + suffix
        dialog(owner).get_by_label("空间名称").fill(workspace_name)
        dialog(owner).get_by_role("button", name="创建", exact=True).click()
        expect(workspace.locator("option:checked")).to_have_text(workspace_name)
        project = workspace.input_value()
        nav_button(owner, "成员", "配置").click()
        button(owner, "添加").click()
        dialog(owner).get_by_label("成员账号").fill(reviewer_name)
        dialog(owner).get_by_role("button", name="保存", exact=True).click()
        expect(owner.get_by_text(reviewer_name, exact=True)).to_be_visible()
        monthly_flow(owner, reviewer, args.platform, project, reviewer_id, args.output)
        material_flow(owner, reviewer, external, args.platform, args.example, project, maker_name, reviewer_id)
        verify_webhook(owner, reviewer, args.platform, project, args.output)
        assert not errors, errors
        browser.close()


if __name__ == "__main__":
    main()
