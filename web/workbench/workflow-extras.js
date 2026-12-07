import { request, e, path, field, button, opt, time, empty } from "./components.js";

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

const outboundTabs = {settings:"通知设置",deliveries:"投递查询"};

function notificationTable(title,columns,rows,blank) {
  if (!rows.length) return empty(blank);
  return `<div class="member-list operation-table notification-table" role="region" aria-label="${e(title)}" tabindex="0">
    <table class="flow-table"><thead><tr>${columns.map(label => `<th scope="col">${e(label)}</th>`).join("")}</tr></thead>
    <tbody>${rows.join("")}</tbody></table></div>`;
}

function notificationSettings(state,active) {
  const rows = state.outbound.map(item => `<tr><th scope="row">${e(item.name)}</th>
    <td data-label="渠道">${e(state.allowedChannels.find(channel => channel.id === item.channelId)?.name || (item.channelId ? "渠道不可用" : "签名 Webhook"))}</td>
    <td data-label="流程">${e(item.flowId ? state.flows.find(flow => flow.id === item.flowId)?.name || item.flowId : "全部流程")}</td>
    <td data-label="事件">${item.events.map(event => e(events[event] || event)).join("、")}</td>
    <td data-label="状态">${item.disabled ? "已暂停" : "已启用"}</td>
    <td><div class="row">
      ${active ? button("编辑","edit-outbound",{id:item.id,kind:"text"}) : ""}
      ${active && !item.disabled ? button("试发","outbound-test",{id:item.id,kind:"text"}) : ""}
      ${active ? button(item.disabled ? "启用" : "暂停","outbound-toggle",{id:item.id,kind:"text"}) : ""}
      ${button("投递查询","outbound-records",{id:item.id,kind:"text"})}
    </div></td></tr>`);
  return notificationTable("通知设置",["名称","渠道","流程","事件","状态","操作"],rows,"还没有通知设置");
}

function deliveryQuery(state,active) {
  const {filters,cursors,result,loading,error,subscription,channels} = state.deliverySearch;
  const destinations = new Map([...state.allowedChannels,...channels].map(item => [item.id,item.name]));
  const channelChoices = opt("","全部渠道",filters.channelId) + opt("webhook","签名 Webhook",filters.channelId) +
    [...destinations].map(([id,label]) => opt(id,label,filters.channelId)).join("");
  const subscriptionName = state.outbound.find(item => item.id === subscription)?.name;
  const rows = (result?.items || []).map(item => `<tr>
    <th scope="row"><time datetime="${e(item.createdAt)}">${e(time(item.createdAt,true))}</time></th>
    <td data-label="渠道">${e(item.channelName || (item.channelId ? "渠道不可用" : "签名 Webhook"))}</td>
    <td data-label="流程">${e(item.flowName || item.flowId || "—")}</td>
    <td data-label="事件">${e(events[item.event] || item.event)}</td>
    <td data-label="状态">${e(deliveryStatus[item.status] || item.status)}</td>
    <td data-label="说明" ${!item.lastError && !(item.status === "pending" && item.tries) ? "data-no-detail" : ""}>${e([item.lastCode,item.lastError].filter(Boolean).join(" · ") || "—")}
      ${item.status === "pending" && item.tries ? `<small>下次尝试 ${e(time(item.dueAt,true))}</small>` : ""}</td>
    <td>${active && item.canRetry ? button("重投","outbound-retry",{id:item.id,kind:"text"}) : "—"}</td>
  </tr>`);
  return `<form class="operation-filters notification-filters" method="get" data-delivery-filters aria-label="投递筛选">
    <fieldset class="notification-filter-controls" ${loading ? "disabled" : ""}>
    ${field("channelId","通知渠道",{options:channelChoices})}
    ${field("flowName","流程名称",{type:"search",value:filters.flowName,extra:'maxlength="160"'})}
    ${field("start","开始时间",{type:"datetime-local",value:filters.start})}
    ${field("end","结束时间",{type:"datetime-local",value:filters.end})}
    ${field("pageSize","每页条数",{options:[30,50,100].map(size => opt(size,String(size) + " 条",filters.pageSize || 30)).join("")})}
    <div class="row"><button id="outbound-apply" class="button secondary" type="submit">筛选</button>
      ${button("清空","outbound-clear",{kind:"ghost"})}</div>
    </fieldset>
    <p class="delivery-filter-error muted" role="alert" hidden></p>
  </form>
  ${subscriptionName ? `<div class="notification-scope row"><span>通知设置 · ${e(subscriptionName)}</span>${button("查看全部通知","outbound-unscope",{kind:"text"})}</div>` : ""}
  <div aria-busy="${loading}" class="delivery-results">
  ${loading ? '<p class="muted notification-scope" role="status">正在查询…</p>' :
    error ? `<div class="notification-scope row" role="alert">${e(error)}${button("重试","outbound-refresh",{kind:"text"})}</div>` :
    notificationTable("投递查询结果",["投递时间","渠道","流程","事件","状态","说明","操作"],rows,"暂无匹配的投递记录")}
  </div>
  <div class="operation-toolbar notification-pager"><span class="muted">第 ${cursors.length} 页 · 每页 ${e(result?.pageSize || filters.pageSize || 30)} 条</span>
    <div class="row">${button("上一页","outbound-page",{id:"back",extra:cursors.length > 1 && !loading ? "" : "disabled"})}
    ${button("下一页","outbound-page",{id:"next",extra:result?.next && !loading ? "" : "disabled"})}</div>
  </div>`;
}

export function outboundPage(state, heading, active) {
  const settings = state.outboundTab !== "deliveries";
  return heading("通知管理") + `<section class="panel notification-management">
    <div class="notification-tab-head">
      <div class="content-tabs outbound-tabs" role="tablist" aria-label="通知管理">
        ${Object.entries(outboundTabs).map(([id,label]) => `<button type="button" role="tab" id="outbound-tab-${id}"
          aria-selected="${state.outboundTab === id}" tabindex="${state.outboundTab === id ? 0 : -1}"
          aria-controls="outbound-panel-${id}" data-action="outbound-tab" data-id="${id}">${label}</button>`).join("")}
      </div>
      ${settings && active ? button("新建通知","new-outbound",{kind:"primary",glyph:"plus"}) : ""}
    </div>
    <div id="outbound-panel-settings" role="tabpanel" aria-labelledby="outbound-tab-settings" ${settings ? "" : "hidden"}>
      ${settings ? notificationSettings(state,active) : ""}</div>
    <div id="outbound-panel-deliveries" role="tabpanel" aria-labelledby="outbound-tab-deliveries" ${settings ? "hidden" : ""}>
      ${settings ? "" : deliveryQuery(state,active)}</div>
  </section>`;
}

export function newDeliverySearch() {
  return {filters:{},cursors:[""],result:null,loading:false,error:"",subscription:"",channels:[]};
}

export function workflowExtraActions({state,dialog,render,notice,openFlowEditor,refreshNewFlowCatalog}) {
  async function reloadOutbound(project) {
    const items = await request(subscriptionPath(project));
    if (state.space?.id === project && state.view === "outbound") {
      state.outbound = items;
      render();
    }
  }

  async function searchDeliveries({filters,cursors,subscription} = state.deliverySearch) {
    const project = state.space.id;
    const search = state.deliverySearch;
    const query = new URLSearchParams();
    if (subscription) query.set("subscriptionId",subscription);
    if (cursors.at(-1)) query.set("before",cursors.at(-1));
    for (const [name,value] of Object.entries(filters)) {
      if (!value) continue;
      if (name === "start" || name === "end") query.set(name === "start" ? "from" : "until",new Date(value).toISOString());
      else query.set(name,value);
    }
    const ticket = Symbol();
    const requestedFocus = document.activeElement?.id;
    Object.assign(search,{filters,cursors,subscription,loading:true,error:"",ticket});
    render();
    try {
      const result = await request(subscriptionPath(project) + "/deliveries?" + query);
      if (search.ticket !== ticket || state.deliverySearch !== search) return;
      search.result = result;
      if (result.channels) search.channels = result.channels;
    } catch (error) {
      if (search.ticket === ticket) search.error = error.message;
    } finally {
      if (search.ticket === ticket && state.deliverySearch === search) {
        search.loading = false;
        if (state.view === "outbound" && state.space?.id === project && state.outboundTab === "deliveries") {
          const focused = document.activeElement?.id || requestedFocus;
          render();
          if (focused) document.getElementById(focused)?.focus({preventScroll:true});
        }
      }
    }
  }

  function records(id) {
    state.outboundTab = "deliveries";
    return searchDeliveries({filters:{},cursors:[""],subscription:id});
  }

  function editOutbound(id) {
    const project = state.space.id;
    const saved = state.outbound.find(item => item.id === id);
    const available = state.allowedChannels;
    const legacy = saved && !saved.channelId;
    if (!saved && !available.length) throw new Error("请联系平台管理员为此空间授权通知渠道");
    const channelOptions = opt("","请选择") +
      (legacy ? opt("webhook","签名 Webhook","webhook") : "") +
      available.map(channel => opt(channel.id,channel.name,saved?.channelId)).join("");
    const flows = state.flows.filter(flow => flow.version > 0);
    const unavailableFlow = saved?.flowId && !flows.some(flow => flow.id === saved.flowId);
    const flowOptions = opt("","全部流程",saved?.flowId || "") +
      (unavailableFlow ? opt(saved.flowId,"原流程不可用，请重新选择",saved.flowId) : "") +
      flows.map(flow => opt(flow.id,flow.name,saved?.flowId)).join("");
    const directEvents = ["approval.waiting","approval.reassigned","approval.overdue"];
    const item = dialog(saved ? "编辑通知" : "新建通知",field("name","名称",{required:true,value:saved?.name}) +
      field("channelId","通知渠道",{required:true,options:channelOptions}) +
      (legacy ? `<div data-signed-webhook>
        ${field("endpoint","接收地址",{type:"url",required:true,value:saved.endpoint})}
        ${field("keyId","签名密钥编号",{required:true,value:saved.keyId})}</div>` : "") +
      field("flowId","流程",{options:flowOptions}) +
      `<fieldset><legend>通知事件</legend>${Object.entries(events).filter(([key]) => key !== "subscription.test").map(([key,label]) =>
        `<label class="check"><input type="checkbox" name="events" value="${e(key)}" ${saved?.events.includes(key) ? "checked" : ""}>${e(label)}</label>`).join("")}</fieldset>`,
      saved ? "保存" : "创建",async form => {
        const data = new FormData(form);
        if (!data.getAll("events").length) throw new Error("请选择至少一个通知事件");
        const input = {...Object.fromEntries(data),events:data.getAll("events")};
        if (input.channelId === "webhook") input.channelId = "";
        const target = subscriptionPath(project) + (saved ? "/" + path(saved.id) : "");
        await request(target,saved ? "PUT" : "POST",input);
        await reloadOutbound(project);
        notice(saved ? "通知已保存" : "通知已创建");
      },{blockDismissWhileSubmitting:true,resourceForm:true});
    const channelControl = item.querySelector("#channelId");
    const sync = () => {
      const channel = available.find(row => row.id === channelControl.value);
      const direct = channel?.kind.endsWith("_direct");
      for (const box of item.querySelectorAll("[name=events]")) {
        box.disabled = Boolean(direct && !directEvents.includes(box.value));
        box.closest("label").hidden = box.disabled;
      }
      const webhook = item.querySelector("[data-signed-webhook]");
      if (webhook) {
        webhook.hidden = channelControl.value !== "webhook";
        for (const input of webhook.querySelectorAll("input")) input.disabled = webhook.hidden;
      }
    };
    channelControl.addEventListener("change",sync);
    sync();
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
    "new-outbound": () => editOutbound(""),
    "edit-outbound": editOutbound,
    "outbound-tab": async id => {
      if (state.outboundTab === id) return;
      state.outboundTab = id;
      if (id === "deliveries" && !state.deliverySearch.result && !state.deliverySearch.loading) {
        const pending = searchDeliveries();
        document.getElementById("outbound-tab-" + id)?.focus({preventScroll:true});
        await pending;
      } else {
        render();
      }
      document.getElementById("outbound-tab-" + id)?.focus({preventScroll:true});
    },
    "outbound-filter": form => {
      const filters = Object.fromEntries(new FormData(form));
      const error = form.querySelector(".delivery-filter-error");
      if (filters.start && filters.end && filters.start >= filters.end) {
        error.textContent = "结束时间需晚于开始时间。";
        error.hidden = false;
        form.elements.end.focus();
        return;
      }
      return searchDeliveries({filters,cursors:[""],subscription:state.deliverySearch.subscription});
    },
    "outbound-clear": () => searchDeliveries({filters:{},cursors:[""],subscription:state.deliverySearch.subscription}),
    "outbound-unscope": () => searchDeliveries({...state.deliverySearch,cursors:[""],subscription:""}),
    "outbound-refresh": () => searchDeliveries(),
    "outbound-page": direction => {
      const {filters,cursors,result,subscription} = state.deliverySearch;
      const pages = direction === "back" ? cursors.slice(0,-1) : [...cursors,result.next];
      return searchDeliveries({filters,cursors:pages,subscription});
    },
    "outbound-retry": async id => {
      const delivery = state.deliverySearch.result?.items.find(item => item.id === id && item.canRetry);
      if (!delivery) return;
      if (delivery.status === "unknown" && !window.confirm("请先核对接收方是否已收到消息。确认重投？")) return;
      const project = state.space.id;
      await request(subscriptionPath(project) + "/" + path(delivery.subscriptionId) + "/retry","POST",{id});
      if (state.view === "outbound" && state.space?.id === project) await searchDeliveries();
      notice("已提交重投");
    },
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
          if (state.space?.id === project && state.view === "outbound") await records(sub.id);
          return false;
        });
        return;
      }
      await request(target,"POST",{});
      if (state.space?.id === project && state.view === "outbound") await records(sub.id);
    },
    "outbound-records": records,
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
