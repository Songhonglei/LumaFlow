import { request, e, path, field, button, opt, time } from "./components.js";

const events = {
  "approval.waiting":"待审批",
  "run.needs_input":"退回补件",
  "run.succeeded":"任务完成",
  "run.failed":"任务失败",
  "subscription.test":"试发",
  "approval.reassigned":"审批转派",
  "approval.overdue":"审批超时",
  "monitor.opened":"告警触发",
  "monitor.recovered":"告警恢复",
};
const deliveryStatus = {pending:"待发送",sending:"发送中",sent:"平台已接受",failed:"发送失败",unknown:"结果不明",skipped:"已略过"};
const subscriptionPath = space => "/spaces/" + path(space) + "/outbound";

export function outboundPage(items, flows, channels = [], heading, active) {
  const rows = items.map(item => `<tr><th scope="row">${e(item.name)}</th>
    <td>${e(channels.find(channel => channel.id === item.channelId)?.name || (item.channelId ? "渠道不可用" : "签名 Webhook"))}</td>
    <td>${e(item.flowId ? flows.find(flow => flow.id === item.flowId)?.name || item.flowId : "全部流程")}</td>
    <td>${item.events.map(event => e(events[event] || event)).join("、")}</td>
    <td>${item.disabled ? "已暂停" : "已启用"}</td>
    <td><div class="row">
      ${active && !item.disabled ? button("试发","outbound-test",{id:item.id,kind:"text"}) : ""}
      ${active ? button(item.disabled ? "启用" : "暂停","outbound-toggle",{id:item.id,kind:"text"}) : ""}
      ${button("投递记录","outbound-records",{id:item.id,kind:"text"})}
    </div></td></tr>`).join("");
  return heading("站外通知","",`<div class="row">
    ${active ? button("新建通知","new-outbound",{kind:"primary",glyph:"plus"}) : ""}
  </div>`) + `<section class="panel member-list" aria-label="站外通知列表"><table class="flow-table">
    <thead><tr>${["名称","渠道","流程","事件","状态","操作"].map(label => `<th scope="col">${label}</th>`).join("")}</tr></thead>
    <tbody>${rows || '<tr><td colspan="6" class="muted">还没有站外通知</td></tr>'}</tbody></table></section>`;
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
    const filters = {event:"",status:""};
    const pages = [""];
    let next = "";
    const container = dialog("投递记录",`<div class="operation-filters">
      ${field("status","投递状态",{options:opt("","全部状态") + Object.entries(deliveryStatus).map(([id,label]) => opt(id,label)).join("")})}
      ${field("event","事件",{options:opt("","全部事件") + Object.entries(events).map(([id,label]) => opt(id,label)).join("")})}
      </div><div class="delivery-records" aria-live="polite"></div>`,"筛选",async form => {
      const fields = new FormData(form);
      filters.status = fields.get("status");
      filters.event = fields.get("event");
      pages.splice(1);
      await refresh();
      return false;
    },{resourceForm:true});
    const area = container.querySelector(".delivery-records");
    async function refresh() {
      const query = new URLSearchParams({paged:"true",before:pages.at(-1),...filters});
      const result = await request(target + "/deliveries?" + query);
      if (!container.open) return;
      const {items} = result;
      next = result.next;
      area.innerHTML = items.length ? `<div class="member-list" role="region" aria-label="投递记录" tabindex="0">
        <table><thead><tr><th scope="col">事件</th><th scope="col">时间</th><th scope="col">状态</th><th scope="col">操作</th></tr></thead>
        <tbody>${items.map(item => `<tr><th scope="row">${e(events[item.event] || item.event)}</th><td>${e(time(item.createdAt))}</td>
          <td>${e(deliveryStatus[item.status] || item.status)}
            ${item.lastCode || item.lastError ? `<small>${e([item.lastCode,item.lastError].filter(Boolean).join(" · "))}</small>` : ""}
            ${item.status === "pending" && item.tries ? `<small>下次尝试 ${e(time(item.dueAt,true))}</small>` : ""}
          </td><td>${["failed","unknown"].includes(item.status) && !sub.disabled && state.space.state === "active" ?
            `<button type="button" class="button text" data-retry-delivery="${e(item.id)}" data-unknown="${item.status === "unknown"}">重投</button>` : "—"}</td></tr>`).join("")}</tbody></table></div>`
        : '<p class="muted">暂无投递记录</p>';
      if (next || pages.length > 1) area.insertAdjacentHTML("beforeend",`<div class="row">
        <button type="button" class="button" data-delivery-page="back" ${pages.length > 1 ? "" : "disabled"}>上一页</button>
        <button type="button" class="button" data-delivery-page="next" ${next ? "" : "disabled"}>下一页</button></div>`);
    }
    area.addEventListener("click",async event => {
      const page = event.target.closest("[data-delivery-page]");
      if (page) {
        if (page.dataset.deliveryPage === "back") pages.pop();
        else pages.push(next);
        try { await refresh(); }
        catch (error) { container.querySelector(".dialog-error").textContent = error.message; }
        return;
      }
      const trigger = event.target.closest("[data-retry-delivery]");
      if (!trigger) return;
      if (trigger.dataset.unknown === "true" && !window.confirm("请先核对接收方是否已收到消息。确认重投？")) return;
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
    const available = state.allowedChannels || [];
    const channelOptions = opt("","请选择") + available.map(channel => opt(channel.id,channel.name)).join("");
    const flowOptions = opt("","全部流程") + state.flows.filter(flow => flow.version > 0).map(flow => opt(flow.id,flow.name)).join("");
    if (!available.length) throw new Error("请联系平台管理员为此空间授权一个通知渠道");
    const directEvents = ["approval.waiting","approval.reassigned","approval.overdue"];
    const item = dialog("新建站外通知",field("name","名称",{required:true}) +
      field("channelId","渠道",{required:true,options:channelOptions}) +
      field("flowId","流程",{options:flowOptions}) +
      `<fieldset><legend>通知事件</legend>${Object.entries(events).filter(([id]) => id !== "subscription.test").map(([id,label]) =>
        `<label class="check"><input type="checkbox" name="events" value="${id}">${label}</label>`).join("")}</fieldset>`,
      "创建",async form => {
        const data = new FormData(form);
        if (!data.getAll("events").length) throw new Error("请选择至少一个通知事件");
        await request(subscriptionPath(project),"POST",{...Object.fromEntries(data),events:data.getAll("events")});
        await reloadOutbound(project);
        notice("已创建站外通知");
      },{blockDismissWhileSubmitting:true,resourceForm:true});
    item.querySelector("#channelId").addEventListener("change",event => {
      const channel = available.find(channel => channel.id === event.target.value);
      const direct = channel?.kind.endsWith("_direct");
      for (const box of item.querySelectorAll("[name=events]")) {
        box.disabled = direct && !directEvents.includes(box.value);
        box.closest("label").hidden = box.disabled;
      }
    });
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
          if (node.type === "agent") return [];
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
      const target = subscriptionPath(project) + "/" + path(id) + "/test";
      const channel = state.allowedChannels.find(channel => channel.id === sub.channelId);
      if (channel?.kind.endsWith("_direct")) {
        const options = opt("","请选择") + (state.members || []).map(member => opt(member.id,member.displayName || member.name)).join("");
        dialog("试发审批卡片",field("userId","接收成员",{options,required:true}),"试发",async (form,panel) => {
          await request(target,"POST",{userId:Number(new FormData(form).get("userId"))});
          panel.close();
          if (state.space?.id === project && state.view === "outbound") await records(project,sub);
          return false;
        });
        return;
      }
      await request(target,"POST",{});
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
