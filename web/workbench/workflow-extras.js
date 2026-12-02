import { request, e, path, field, button, opt, time } from "./components.js";

const events = {
  "approval.waiting":"待审批",
  "run.needs_input":"退回补件",
  "run.succeeded":"任务完成",
  "run.failed":"任务失败",
  "subscription.test":"试发",
};
const deliveryStatus = {pending:"待发送",sending:"发送中",sent:"已送达",failed:"发送失败"};
const subscriptionPath = space => "/spaces/" + path(space) + "/outbound";

export function outboundPage(items, flows, heading, active) {
  const rows = items.map(item => `<tr><th scope="row">${e(item.name)}</th>
    <td>${e(item.flowId ? flows.find(flow => flow.id === item.flowId)?.name || item.flowId : "全部流程")}</td>
    <td>${item.events.map(event => e(events[event] || event)).join("、")}</td>
    <td>${item.disabled ? "已暂停" : "已启用"}</td>
    <td><div class="row">
      ${active && !item.disabled ? button("试发","outbound-test",{id:item.id,kind:"text"}) : ""}
      ${active ? button(item.disabled ? "启用" : "暂停","outbound-toggle",{id:item.id,kind:"text"}) : ""}
      ${button("投递记录","outbound-records",{id:item.id,kind:"text"})}
    </div></td></tr>`).join("");
  return heading("站外通知","",`<div class="row">
    ${button("返回空间设置","navigate",{id:"space-settings"})}
    ${active ? button("新建通知","new-outbound",{kind:"primary",glyph:"plus"}) : ""}
  </div>`) + `<section class="panel member-list" aria-label="站外通知列表"><table class="flow-table">
    <thead><tr>${["名称","流程","事件","状态","操作"].map(label => `<th scope="col">${label}</th>`).join("")}</tr></thead>
    <tbody>${rows || '<tr><td colspan="5" class="muted">还没有站外通知</td></tr>'}</tbody></table></section>`;
}

export function workflowExtraActions({state,dialog,render,notice,openFlowEditor,refreshNewFlowCatalog}) {
  async function reloadOutbound(project) {
    const items = await request(subscriptionPath(project));
    if (state.space?.id === project && state.view === "outbound") {
      state.outbound = items;
      render();
    }
  }

  function records(project, sub) {
    const target = subscriptionPath(project) + "/" + path(sub.id);
    const container = dialog("投递记录",'<div class="delivery-records" aria-live="polite">正在读取记录</div>',"刷新",async () => {
      await refresh();
      return false;
    },{resourceForm:true});
    const area = container.querySelector(".delivery-records");
    async function refresh() {
      const items = await request(target + "/deliveries");
      if (!container.open) return;
      area.innerHTML = items.length ? `<table><thead><tr><th scope="col">事件</th><th scope="col">时间</th><th scope="col">状态</th><th scope="col">操作</th></tr></thead>
        <tbody>${items.map(item => `<tr><th scope="row">${e(events[item.event] || item.event)}</th><td>${e(time(item.createdAt))}</td>
          <td>${e(deliveryStatus[item.status] || item.status)}
            ${item.lastCode || item.lastError ? `<small>${e([item.lastCode,item.lastError].filter(Boolean).join(" · "))}</small>` : ""}
          </td><td>${item.status === "failed" && !sub.disabled && state.space.state === "active" ?
            `<button type="button" class="button text" data-retry-delivery="${e(item.id)}">重投</button>` : "—"}</td></tr>`).join("")}</tbody></table>`
        : '<p class="muted">还没有投递记录</p>';
    }
    area.addEventListener("click",async event => {
      const trigger = event.target.closest("[data-retry-delivery]");
      if (!trigger) return;
      trigger.disabled = true;
      try {
        await request(target + "/retry","POST",{id:trigger.dataset.retryDelivery});
        await refresh();
      } catch (error) {
        container.querySelector(".dialog-error").textContent = error.message;
      } finally {
        trigger.disabled = false;
      }
    });
    return refresh().catch(error => { area.textContent = error.message; });
  }

  function newOutbound() {
    const project = state.space.id;
    dialog("新建站外通知",field("name","名称",{required:true}) +
      field("endpoint","HTTPS 接收地址",{type:"url",required:true,help:"使用部署方已开放的域名。"}) +
      field("keyId","签名密钥编号",{required:true,help:"由部署方提供。"}) +
      field("flowId","流程",{options:opt("","全部流程") + state.flows.filter(flow => flow.version > 0).map(flow => opt(flow.id,flow.name)).join("")}) +
      `<fieldset><legend>通知事件</legend>${Object.entries(events).filter(([id]) => id !== "subscription.test").map(([id,label]) =>
        `<label class="check"><input type="checkbox" name="events" value="${id}" checked>${label}</label>`).join("")}</fieldset>`,
      "创建",async form => {
        const data = new FormData(form);
        await request(subscriptionPath(project),"POST",{...Object.fromEntries(data),events:data.getAll("events")});
        await reloadOutbound(project);
        notice("已创建站外通知");
      },{blockDismissWhileSubmitting:true,resourceForm:true});
  }

  function importTemplate() {
    const project = state.space.id;
    dialog("导入模板",`<div class="field"><label for="template-file">Luma Flow 模板文件</label>
      <input id="template-file" name="template" type="file" accept=".json,application/json" required></div>`,
      "预览",async (form,item) => {
        const file = new FormData(form).get("template");
        if (!file.size || file.size > 175 * 1024) throw new Error("请选择不超过 175 KiB 的模板文件");
        let template;
        try { template = JSON.parse(await file.text()); }
        catch { throw new Error("无法读取模板，请选择有效的 JSON 文件"); }
        const target = "/spaces/" + path(project) + "/templates";
        const {draft,missing} = await request(target,"POST",{template,preview:true});
        if (!await refreshNewFlowCatalog(project)) return;
        const catalog = state.catalog;
        const optionsFor = node => {
          if (node.type === "approval") return catalog.members;
          if (node.type === "agent") return catalog.agents;
          if (node.type === "subflow") return catalog.subflows || [];
          return catalog.connections.filter(item => item.kind === node.type);
        };
        item.close();
        dialog("预览与资源映射",`<p><strong>${e(draft.name)}</strong> · ${draft.nodes?.length || 0} 个节点</p>` +
          (missing.length ? '<p class="muted">请选择目标空间的资源。暂未配置的项可在草稿中补齐。</p>' : "") +
          (draft.nodes || []).filter(node => missing.includes(node.id)).map(node => field(node.id,node.name,{
            options:opt("","稍后配置") + optionsFor(node).map(res => opt(res.id,res.name)).join(""),
          })).join(""),"保存草稿",async (mapping,preview) => {
            const result = await request(target,"POST",{template,mappings:Object.fromEntries(new FormData(mapping))});
            if (state.space?.id !== project || state.view !== "flows") return;
            preview.close();
            openFlowEditor(result.draft);
            notice(result.missing.length ? `草稿已保存，${result.missing.length} 项资源待配置` : "草稿已保存");
            return false;
          },{blockDismissWhileSubmitting:true,resourceForm:true});
        return false;
      },{blockDismissWhileSubmitting:true});
  }

  return {
    "new-outbound": newOutbound,
    "outbound-toggle": async id => {
      const project = state.space.id;
      const item = state.outbound.find(item => item.id === id);
      if (!item) return;
      await request(subscriptionPath(project) + "/" + path(id) + (item.disabled ? "/resume" : "/pause"),"POST",{});
      await reloadOutbound(project);
      notice(item.disabled ? "通知已启用" : "通知已暂停");
    },
    "outbound-test": async id => {
      const project = state.space.id;
      const sub = state.outbound.find(item => item.id === id);
      if (!sub) return;
      await request(subscriptionPath(project) + "/" + path(id) + "/test","POST",{});
      if (state.space?.id === project && state.view === "outbound") await records(project,sub);
    },
    "outbound-records": id => {
      const sub = state.outbound.find(item => item.id === id);
      if (sub) return records(state.space.id,sub);
    },
    "import-template": importTemplate,
    "export-template": async id => {
      const template = await request("/flows/" + path(id) + "/template");
      const href = URL.createObjectURL(new Blob([JSON.stringify(template,null,2)],{type:"application/json"}));
      const link = document.createElement("a");
      link.href = href;
      link.download = "lumaflow-template.json";
      link.click();
      setTimeout(() => URL.revokeObjectURL(href),1000);
    },
  };
}
