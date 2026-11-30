"""Browser acceptance of shared resources using synthetic workspaces and endpoints."""
import argparse
import os
from pathlib import Path
import uuid

from browser import API, button, create_app, create_flow, dialog, expect, get, nav_button, post, sign_up, sync_playwright, wait_run


def new_space(page, name):
    select = page.get_by_label("工作空间", exact=True)
    select.select_option("new")
    panel = dialog(page)
    panel.get_by_label("空间名称").fill(name)
    button(panel, "创建").click()
    expect(panel).to_be_hidden()
    expect(select.locator("option:checked")).to_have_text(name)
    return select.input_value()


def switch_space(page, id):
    page.get_by_label("工作空间", exact=True).select_option(id)
    expect(page.get_by_role("heading", name="工作台", exact=True)).to_be_visible()


def show_resources(page, kind, platform=False):
    nav_button(page, "共享资源" if platform else "流程资源", "平台管理" if platform else "配置").click()
    tab = page.locator("#resource-tab-" + kind)
    tab.click()
    expect(tab).to_have_attribute("aria-selected", "true")
    return tab


def add_shared(page, name):
    button(page, "添加共享资源").click()
    panel = dialog(page)
    panel.get_by_label("资源", exact=True).select_option(label=name)
    button(panel, "启用").click()
    expect(panel).to_be_hidden()
    return resource_row(page, name)


def resource_row(page, name):
    return page.get_by_role("listitem").filter(has=page.get_by_role("heading", name=name, exact=True))


def finished(page, base, app, flow, version):
    body = {"appId": app["id"], "releaseId": f'{flow["id"]}-v{version}', "input": {}}
    run = post(page,base,API + "/runs",body,key=str(uuid.uuid4()))
    run = wait_run(page,base,run["id"],{"succeeded"})
    evidence = get(page,base,run["evidence"][0]["url"])
    return run,evidence


def status(page, base, endpoint, body, expected):
    response = page.request.post(base + API + endpoint,data=body,
        headers={"Origin":base,"Idempotency-Key":str(uuid.uuid4())})
    assert response.status == expected, (endpoint,response.status,response.text())


def latest(page, base, endpoint="/platform/resources"):
    return get(page,base,API + endpoint)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--platform", default="http://127.0.0.1:18942")
    parser.add_argument("--fixtures", default="http://127.0.0.1:18943")
    parser.add_argument("--chromium")
    parser.add_argument("--output", required=True, type=Path)
    args = parser.parse_args()
    base = args.platform
    args.output.mkdir(parents=True,exist_ok=True)
    admin_login = os.environ["LUMAFLOW_TEST_ADMIN"]
    admin_password = os.environ["LUMAFLOW_TEST_ADMIN_PASSWORD"]

    with sync_playwright() as p:
        browser = p.chromium.launch(headless=True,executable_path=args.chromium)
        admin = browser.new_page(viewport={"width":1440,"height":900}, color_scheme="light")
        maintainer = browser.new_page(viewport={"width":1440,"height":900}, color_scheme="light")
        errors = []
        for page in (admin,maintainer):
            page.on("pageerror",lambda error: errors.append(str(error)))
        admin.goto(base + "/work/")
        admin.wait_for_load_state("networkidle")
        admin.get_by_label("账号", exact=True).fill(admin_login)
        admin.get_by_label("密码", exact=True).fill(admin_password)
        button(admin,"登录").click()
        expect(nav_button(admin,"共享资源","平台管理")).to_be_visible()
        suffix = uuid.uuid4().hex[:6]
        a_name,b_name,c_name = [name + suffix for name in ("验收财务","验收合同","验收新空间")]
        a,b = new_space(admin,a_name),new_space(admin,b_name)
        maintainer_name = "resource-owner-" + suffix
        sign_up(maintainer,base,maintainer_name)
        for space in (a,b):
            post(admin,base,API + f"/spaces/{space}/member",{"login":maintainer_name,"role":"maintainer"},method="PUT")
        assert maintainer.request.get(base + API + "/platform/resources").status == 403
        expect(nav_button(maintainer,"共享资源","平台管理")).to_have_count(0)

        # Default all spaces, with editable typed parameters.
        show_resources(admin,"api",True)
        button(admin,"注册 业务 API").click()
        panel = dialog(admin)
        expect(panel.get_by_role("radio",name="所有空间")).to_be_checked()
        api_name = "共享材料查询-" + suffix
        panel.get_by_label("连接名称").fill(api_name)
        panel.get_by_label("服务地址").fill(args.fixtures + "/material")
        for index,(key,kind,value) in enumerate([("kind","string","平台默认"),("limit","number","10"),("strict","boolean","true")]):
            button(panel,"添加参数").click()
            panel.locator(f"#param-key-{index}").fill(key)
            panel.locator(f"#param-type-{index}").select_option(kind)
            control = panel.locator(f"#param-value-{index}")
            if kind == "boolean":
                control.select_option(value)
            else:
                control.fill(value)
        expect(button(panel,"保存")).to_be_in_viewport(ratio=1)
        admin.screenshot(path=args.output / "共享资源-默认空间和参数.png",animations="disabled")
        button(panel,"保存").click()
        expect(panel).to_be_hidden()
        expect(resource_row(admin,api_name).get_by_text("所有空间",exact=True)).to_be_visible()
        shared_api = next(item for item in latest(admin,base)["items"] if item["name"] == api_name)
        assert shared_api["scope"] == "all"

        # A newly created space is automatically authorized for the default-all resource.
        c = new_space(admin,c_name)
        assert any(item["id"] == shared_api["id"] for item in latest(admin,base,f"/spaces/{c}/resources")["sharedAvailable"])
        show_resources(admin,"mcp",True)
        button(admin,"注册 MCP 工具").click()
        panel = dialog(admin)
        mcp_name = "共享核验工具-" + suffix
        panel.get_by_label("连接名称").fill(mcp_name)
        panel.get_by_label("服务地址").fill(args.fixtures + "/mcp")
        panel.get_by_label("MCP 工具名").fill("check")
        panel.get_by_role("radio",name="指定空间").check()
        panel.get_by_role("checkbox",name=a_name,exact=True).check()
        panel.get_by_role("checkbox",name=b_name,exact=True).check()
        admin.screenshot(path=args.output / "共享资源-指定多个空间.png",animations="disabled")
        button(panel,"保存").click()
        expect(panel).to_be_hidden()
        expect(resource_row(admin,mcp_name).get_by_text("指定空间 · 2 个",exact=True)).to_be_visible()
        shared_mcp = next(item for item in latest(admin,base)["items"] if item["name"] == mcp_name)
        assert set(shared_mcp["projects"]) == {a,b}
        assert all(item["id"] != shared_mcp["id"] for item in latest(admin,base,f"/spaces/{c}/resources")["sharedAvailable"])
        status(admin,base,f"/spaces/{c}/resources/shared",{"id":shared_mcp["id"],"action":"enable"},409)

        maintainer.reload()
        expect(maintainer.get_by_label("工作空间",exact=True).locator(f'option[value="{a}"]')).to_have_count(1)
        for space in (a,b):
            switch_space(maintainer,space)
            show_resources(maintainer,"api")
            assert all(item["id"] != shared_api["id"] for item in latest(maintainer,base,f"/spaces/{space}/catalog")["connections"])
            add_shared(maintainer,api_name)
            show_resources(maintainer,"mcp")
            add_shared(maintainer,mcp_name)

        switch_space(maintainer,a)
        show_resources(maintainer,"api")
        row = resource_row(maintainer,api_name)
        button(row,"设置参数").click()
        panel = dialog(maintainer)
        expect(panel.get_by_role("textbox",name="kind",exact=True)).to_be_disabled()
        for key,value in (("kind","财务专用"),("limit","0"),("strict","false")):
            panel.get_by_role("checkbox",name=f"覆盖 {key}",exact=True).check()
            control = panel.get_by_label(key,exact=True)
            if key == "strict":
                control.select_option(value)
            else:
                control.fill(value)
        maintainer.screenshot(path=args.output / "流程资源-覆盖参数.png",animations="disabled")
        button(panel,"保存").click()
        expect(panel).to_be_hidden()
        saved = next(item for item in latest(maintainer,base,f"/spaces/{a}/resources")["connections"] if item["id"] == shared_api["id"])
        assert saved["overrides"] == {"kind":"财务专用","limit":0,"strict":False}
        assert "connection" not in saved and "secretEnv" not in saved
        status(maintainer,base,f"/spaces/{a}/resources/shared",
               {"id":shared_api["id"],"action":"configure","revision":shared_api["revision"],"overrides":{"endpoint":"invalid"}},409)

        # End-to-end results reflect the two spaces' effective parameters.
        flow_a = create_flow(maintainer,base,a,"共享资源财务",[],[
            {"label":"业务 API","name":"查询材料","config":shared_api["id"]},
        ])
        app_a = create_app(maintainer,base,a,"财务工作台",[flow_a])
        _,result = finished(maintainer,base,app_a,flow_a,1)
        assert result["type"] == "财务专用"
        switch_space(maintainer,b)
        flow_b = create_flow(maintainer,base,b,"共享资源合同",[],[
            {"label":"业务 API","name":"查询材料","config":shared_api["id"]},
            {"label":"MCP 工具","name":"核验证据","config":shared_mcp["id"]},
        ])
        app_b = create_app(maintainer,base,b,"合同工作台",[flow_b])
        run_b,result = finished(maintainer,base,app_b,flow_b,1)
        outputs = [get(maintainer,base,item["url"]) for item in run_b["evidence"]]
        assert any(item.get("type") == "平台默认" for item in outputs)
        assert any(item.get("text") == "证据核验完成" for item in outputs)

        # Clear overrides. Existing releases keep their snapshot, and republishing
        # an unchanged draft adopts the effective defaults.
        switch_space(maintainer,a)
        show_resources(maintainer,"api")
        button(resource_row(maintainer,api_name),"设置参数").click()
        panel = dialog(maintainer)
        for key in ("kind","limit","strict"):
            panel.get_by_role("checkbox",name=f"覆盖 {key}",exact=True).uncheck()
        button(panel,"保存").click()
        expect(panel).to_be_hidden()
        historical,_ = finished(maintainer,base,app_a,flow_a,1)
        assert get(maintainer,base,historical["evidence"][0]["url"])["type"] == "财务专用"
        payload = {"revision":flow_a["revision"]}
        publish = API + f"/flows/{flow_a['id']}/publish"
        assert post(maintainer,base,publish,payload)["number"] == 2
        assert post(maintainer,base,publish,payload)["number"] == 2
        _,result = finished(maintainer,base,app_a,flow_a,2)
        assert result["type"] == "平台默认"

        # Publish an unchanged draft after updating platform defaults.
        show_resources(admin,"api",True)
        button(resource_row(admin,api_name),"编辑").click()
        panel = dialog(admin)
        panel.locator("#param-value-0").fill("平台新版")
        button(panel,"保存").click()
        expect(panel).to_be_hidden()
        assert post(maintainer,base,publish,payload)["number"] == 3
        _,result = finished(maintainer,base,app_a,flow_a,3)
        assert result["type"] == "平台新版"
        assert finished(maintainer,base,app_a,flow_a,2)[1]["type"] == "平台默认"

        # Dedicated registration and space-only lifecycle.
        dedicated = "财务专用角色-" + suffix
        show_resources(maintainer,"agent")
        button(maintainer,"注册 Agent 角色").click()
        panel = dialog(maintainer)
        panel.get_by_label("角色名称").fill(dedicated)
        panel.get_by_label("执行器").select_option("codex")
        panel.get_by_label("工作指令").fill("仅用于财务空间的合成验收。")
        button(panel,"保存").click()
        expect(resource_row(maintainer,dedicated).get_by_text("Codex · 空间专用",exact=True)).to_be_visible()
        assert all(item["name"] != dedicated for item in latest(maintainer,base,f"/spaces/{b}/catalog")["agents"])
        switch_space(admin,a)
        show_resources(admin,"api")
        button(admin,"注册 业务 API").click()
        panel = dialog(admin)
        private_api = "专用账务连接-" + suffix
        panel.get_by_label("连接名称").fill(private_api)
        panel.get_by_label("服务地址").fill(args.fixtures + "/material")
        button(panel,"保存").click()
        expect(resource_row(admin,private_api).get_by_text("空间专用",exact=True)).to_be_visible()
        assert all(item["name"] != private_api for item in latest(admin,base,f"/spaces/{b}/catalog")["connections"])

        tab = show_resources(maintainer,"api")
        counter = tab.locator(".resource-count")
        previous = int(counter.inner_text())
        button(resource_row(maintainer,api_name),"停用").click()
        button(dialog(maintainer),"停用").click()
        expect(counter).to_have_text(str(previous-1))
        body_a = {"appId":app_a["id"],"releaseId":f'{flow_a["id"]}-v2',"input":{}}
        status(maintainer,base,"/runs",body_a,409)
        finished(maintainer,base,app_b,flow_b,1)
        assert get(maintainer,base,API + "/runs/" + historical["id"])["status"] == "succeeded"
        button(resource_row(maintainer,api_name),"启用").click()
        expect(counter).to_have_text(str(previous))
        finished(maintainer,base,app_a,flow_a,2)

        # Lock down an already enabled resource and reject calls from an existing release.
        show_resources(admin,"mcp",True)
        row = resource_row(admin,mcp_name)
        button(row,"编辑").click()
        panel = dialog(admin)
        panel.get_by_role("checkbox",name=b_name,exact=True).uncheck()
        button(panel,"保存").click()
        expect(panel).to_be_hidden()
        status(maintainer,base,"/runs",{"appId":app_b["id"],"releaseId":f'{flow_b["id"]}-v1',"input":{}},409)
        assert get(maintainer,base,API + "/runs/" + run_b["id"])["status"] == "succeeded"
        button(row,"停用").click()
        button(dialog(admin),"停用").click()
        expect(row.get_by_text("已停用",exact=True)).to_be_visible()
        button(row,"恢复").click()
        button(dialog(admin),"恢复").click()
        expect(button(row,"停用")).to_be_visible()
        maintainer.set_viewport_size({"width":390,"height":844})
        show_resources(maintainer,"api")
        assert maintainer.evaluate("document.documentElement.scrollWidth <= window.innerWidth")
        assert not errors, errors
        # Keep synthetic resources out of the shared picker used by other workspaces.
        for item in latest(admin,base)["items"]:
            if item["id"] in (shared_api["id"],shared_mcp["id"]) and not item["disabled"]:
                post(admin,base,API + "/platform/resources/status",
                     {"id":item["id"],"revision":item["revision"],"disabled":True})
        browser.close()
    print("PASS 默认所有/指定多空间、未来空间、权限、参数覆盖与继承、实际 API/MCP、发布快照、停用与撤权、空间专用资源")


if __name__ == "__main__":
    main()
