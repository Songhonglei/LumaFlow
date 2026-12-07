import {button, e, field, opt, path, request, time} from "./components.js";

const channelPath = "/platform/notification-channels";
const direct = kind => kind.endsWith("_direct");
const channelLabels = {
  dingtalk_group:"钉钉群机器人",feishu_group:"飞书群机器人",wecom_group:"企业微信群机器人",
  feishu_direct:"飞书审批人私聊",wecom_direct:"企业微信审批人私聊",
};
const deliveryLabels = {pending:"待发送",sending:"发送中",sent:"平台已接受",failed:"发送失败",unknown:"结果不明",skipped:"已略过"};
const ruleLabels = {stalled:"节点无进展",approval_overdue:"审批超时",approval_apply:"审批生效异常",idle:"流程闲置"};
const alertLabels = {open:"待处理",acknowledged:"已确认",resolved:"已恢复",closed:"已结案",all:"全部状态"};
const severityLabels = {high:"高",medium:"中",low:"低"};
const scopeLabels = {read:"只读",submit:"查询和提单",approve:"查询和审批"};
const monitorPath = state => state.view === "platform-monitor" ? "/platform/monitor" : "/spaces/" + path(state.space.id) + "/monitor";
const choices = (labels,selected) => Object.entries(labels).map(([key,label]) => opt(key,label,selected)).join("");
const cell = value => '<td>' + e(value ?? "—") + '</td>';
const td = markup => "<td>" + markup + "</td>";

function table(label, columns, rows) {
  return `<div class="member-list operation-table" role="region" aria-label="${e(label)}" tabindex="0"><table class="flow-table">
    <thead><tr>${columns.map(column => `<th scope="col">${e(column)}</th>`).join("")}</tr></thead>
    <tbody>${rows.join("") || `<tr><td class="muted" colspan="${columns.length}">暂无记录</td></tr>`}</tbody></table></div>`;
}

export function channelsView(state, heading) {
  const rows = state.channels.map(channel => `<tr><th scope="row">${e(channel.name)}</th>
    ${cell(channelLabels[channel.kind])}${cell(channel.spaces?.length || 0)}${cell(channel.disabled ? "已停用" : "已启用")}<td><div class="row">
    ${!channel.disabled && channel.spaces?.length ? button("试发","test-channel",{id:channel.id,kind:"text"}) : ""}
    ${button("编辑","edit-channel",{id:channel.id,kind:"text"})}
    ${direct(channel.kind) ? button("成员绑定","channel-recipients",{id:channel.id,kind:"text"}) : ""}
  </div></td></tr>`);
  return heading("通知渠道","",button("新建渠道","edit-channel",{kind:"primary",glyph:"plus"})) +
    `<section class="panel">${table("通知渠道",["名称","类型","授权空间数","状态","操作"],rows)}</section>`;
}

export function monitorView(state, heading) {
  const data = state.monitor || {};
  const filters = state.monitorFilters || {};
  const idle = filters.kind === "idle";
  const platform = state.view === "platform-monitor";
  const spaces = new Map(state.monitorSpaces.map(space => [space.id,space.name]));
  const rows = (data.items || []).map(item => `<tr><th scope="row">${e(item.flowName || item.flowId)}</th>
    ${platform ? cell(spaces.get(item.projectId) || item.projectId) : ""}${cell(ruleLabels[item.kind])}${cell(severityLabels[item.severity])}
    ${cell(item.nodeName || item.nodeId || "—")}${cell(alertLabels[item.status])}${cell(time(item.observedSince,true))}
    <td>${button("查看","monitor-alert",{id:item.id,kind:"text"})}</td></tr>`);
  const columns = ["流程",...(platform ? ["空间"] : []),"类型","级别","节点","状态",idle ? "最近使用或首次发布" : "开始时间","操作"];
  const updated = data.scan?.lastAt ? "上次扫描 " + time(data.scan.lastAt,true) : "等待首次扫描";
  const scan = data.scan?.failedAt ? "最近扫描失败 · " + time(data.scan.failedAt,true) : updated;
  return heading("运行监控","",button("告警规则","monitor-rules")) +
    `<section class="panel"><div class="operation-toolbar">
      <div class="row">${button("运行告警","monitor-mode",{id:"alerts",kind:idle ? "ghost" : "secondary"})}
        ${button("闲置流程","monitor-mode",{id:"idle",kind:idle ? "secondary" : "ghost"})}</div>
      <span class="muted">${e(scan)}</span>
    </div>
    <search><form method="get" data-monitor-filters class="operation-filters" aria-label="告警筛选">
      ${platform ? field("spaceId","空间",{options:opt("","全部空间",filters.spaceId)+state.monitorSpaces.map(row => opt(row.id,row.name,filters.spaceId)).join("")}) : ""}
      ${field("flowName","流程名称",{type:"search",value:filters.flowName})}
      ${idle ? '<input type="hidden" name="kind" value="idle">' : field("kind","类型",{options:choices({runtime:"全部类型",stalled:ruleLabels.stalled,approval_overdue:ruleLabels.approval_overdue,approval_apply:ruleLabels.approval_apply},filters.kind || "runtime")})}
      ${field("severity","级别",{options:choices({"":"全部级别",...severityLabels},filters.severity)})}
      ${field("status","状态",{options:choices(alertLabels,filters.status || "open")})}
      ${field("from","开始日期",{type:"date",value:filters.from})}
      ${field("until","结束日期",{type:"date",value:filters.until})}
      <button class="button secondary" type="submit">筛选</button>
    </form></search>
    ${table("运行监控",columns,rows)}
    <div class="operation-toolbar"><span class="muted">第 ${state.monitorCursors.length} 页</span><div class="row">
      ${button("上一页","monitor-page",{id:"back",extra:state.monitorCursors.length < 2 ? "disabled" : ""})}
      ${button("下一页","monitor-page",{id:"next",extra:data.next ? "" : "disabled"})}
    </div></div></section>`;
}

const channelFields = {
  dingtalk_group:[["appId","应用 AppKey"],["secret","应用 AppSecret"],["robotCode","机器人编号"],["target","群会话 OpenConversationId"]],
  feishu_group:[["target","群机器人 Webhook"],["secret","签名密钥，可留空"]],
  wecom_group:[["target","群机器人 Webhook"]],
  feishu_direct:[["appId","应用 App ID"],["secret","应用 App Secret"]],
  wecom_direct:[["appId","企业 ID"],["secret","应用 Secret"],["target","应用 AgentId"]],
};

export function operationsActions({state,dialog,render,notice}) {
  async function channelForm(id) {
    const saved = state.channels.find(row => row.id === id);
    const panel = dialog(saved ? "编辑通知渠道" : "新建通知渠道",
      field("name","渠道名称",{value:saved?.name,required:true}) +
      field("kind","渠道类型",{options:choices(channelLabels,saved?.kind),extra:saved ? "disabled" : ""}) +
      `<div data-channel-credentials></div>
        <fieldset><legend>授权空间</legend>${state.platformSpaces.filter(space => space.state !== "archived").map(space =>
          `<label class="check"><input type="checkbox" name="spaces" value="${e(space.id)}" ${saved?.spaces?.includes(space.id) ? "checked" : ""}>${e(space.name)}</label>`).join("")}</fieldset>
        <label class="check"><input type="checkbox" name="disabled" ${saved?.disabled ? "checked" : ""}>停用渠道</label>`,
      "保存",async form => {
        const values = new FormData(form);
        const kind = saved?.kind || values.get("kind");
        const credential = Object.fromEntries(channelFields[kind].map(([key]) => [key,(values.get(key) || "").trim()]));
        const replace = !saved || Object.values(credential).some(Boolean);
        if (replace && direct(kind) && saved && !window.confirm("更换应用凭据后需要重新绑定成员。确认保存？")) return false;
        await request(channelPath,"POST",{id:saved?.id,kind,name:values.get("name"),spaces:values.getAll("spaces"),
          disabled:values.has("disabled"),credential:replace ? credential : undefined});
        state.channels = await request(channelPath);
        if (state.view === "platform-channels") render();
        notice("通知渠道已保存");
      },{resourceForm:true,blockDismissWhileSubmitting:true});
    const fields = panel.querySelector("[data-channel-credentials]");
    const kind = panel.querySelector("#kind");
    const update = () => {
      fields.innerHTML = (saved ? '<p class="muted">凭据留空时沿用已保存的配置。填写新凭据时请完整填写当前渠道。</p>' : "") +
        channelFields[kind.value].map(([key,label]) => field(key,label,{
          required:!saved && !label.endsWith("可留空"),
          type:key === "secret" || (key === "target" && ["feishu_group","wecom_group"].includes(kind.value)) ? "password" : "text",
          extra:'autocomplete="off" spellcheck="false" autocapitalize="none"',
        })).join("");
    };
    kind.addEventListener("change",update);
    update();
  }

  async function testChannel(id) {
    const saved = state.channels.find(row => row.id === id);
    if (!saved) return;
    const spaces = state.platformSpaces.filter(space => saved.spaces?.includes(space.id) && space.state === "active");
    const bindings = direct(saved.kind) ? await request(channelPath + "/" + path(id) + "/recipients") : [];
    const allowed = new Set(bindings.map(member => member.userId));
    const options = opt("","请选择") + state.platformUsers.filter(row => allowed.has(row.id)).map(row => opt(row.id,row.displayName || row.name)).join("");
    const body = field("spaceId","授权空间",{options:opt("","请选择") + spaces.map(space => opt(space.id,space.name)).join(""),required:true}) +
      (direct(saved.kind) ? field("userId","接收成员",{options,required:true}) : "");
    dialog("试发通知",body + '<p data-channel-test-result role="status"></p>',"发送试发消息",async (form,panel) => {
      const values = new FormData(form);
      const result = await request(channelPath + "/" + path(id) + "/test","POST",{spaceId:values.get("spaceId"),userId:Number(values.get("userId"))});
      panel.querySelector("[data-channel-test-result]").textContent =
        [deliveryLabels[result.status] || result.status,result.reason].filter(Boolean).join(" · ");
      return false;
    },{resourceForm:true,blockDismissWhileSubmitting:true});
  }

  async function recipients(id) {
    const saved = state.channels.find(row => row.id === id);
    if (!saved || !direct(saved.kind)) return;
    const target = channelPath + "/" + path(id) + "/recipients";
    const rows = await request(target);
    const users = state.platformUsers.filter(user => !user.disabled);
    const options = opt("","请选择") + users.map(user => opt(user.id,user.displayName || user.name)).join("");
    const panel = dialog("成员绑定",table("已绑定成员",["Luma Flow 成员","应用内编号"],
      rows.map(row => `<tr>${cell(users.find(user => user.id === row.userId)?.name || row.userId)}${cell(row.externalId)}</tr>`)) +
      field("userId","成员",{options,required:true}) +
      field("externalId",saved.kind === "feishu_direct" ? "飞书 Open ID" : "企业微信 UserID",{help:"填写该应用可见的成员编号。清空编号后保存可解除绑定。"}),
    "保存",async (form,item) => {
      const values = new FormData(form);
      await request(target,"PUT",{userId:Number(values.get("userId")),externalId:values.get("externalId")});
      item.close();
      await recipients(id);
      return false;
    },{resourceForm:true,blockDismissWhileSubmitting:true});
    panel.querySelector("#userId").addEventListener("change",event => {
      panel.querySelector("#externalId").value = rows.find(row => row.userId === Number(event.target.value))?.externalId || "";
    });
  }

  async function filterMonitor(filters,cursors) {
    const target = monitorPath(state);
    const query = new URLSearchParams();
    for (const [key,value] of Object.entries(filters)) {
      if (!value) continue;
      if (key === "from" || key === "until") {
        const [year,month,day] = value.split("-").map(Number);
        query.set(key,new Date(year,month-1,day+(key === "until" ? 1 : 0)).toISOString());
      } else query.set(key,value);
    }
    if (cursors.at(-1)) query.set("after",cursors.at(-1));
    const next = await request(target + "?" + query);
    if (!state.view.endsWith("-monitor") || target !== monitorPath(state)) return;
    state.monitor = next;
    state.monitorFilters = filters;
    state.monitorCursors = cursors;
    render();
  }

  async function alertForm(id) {
    const target = monitorPath(state) + "/alerts/" + path(id);
    const {alert,history,deliveries = []} = await request(target);
    const details = `<dl class="operation-summary"><dt>流程</dt><dd>${e(alert.flowName)}</dd>
      <dt>节点</dt><dd>${e(alert.nodeName || alert.nodeId || "—")}</dd>
      <dt>开始时间</dt><dd>${e(time(alert.observedSince,true))}</dd>
      <dt>状态</dt><dd>${e(alertLabels[alert.status])}</dd>
      <dt>静默至</dt><dd>${e(alert.snoozedUntil ? time(alert.snoozedUntil,true) : "—")}</dd></dl>
      ${alert.runId ? `<p><a href="/work/?space=${path(alert.projectId)}&amp;task=${path(alert.runId)}">查看任务</a></p>` : ""}
      ${deliveries.length ? "<h3>通知投递</h3>" + table("通知投递",["时间","状态","说明"],deliveries.map(row =>
        `<tr>${cell(time(row.createdAt,true))}${cell(deliveryLabels[row.status])}${cell(row.lastError || "—")}</tr>`)) : ""}
      ${history.length ? "<h3>处理记录</h3>" + table("处理记录",["时间","操作者","处理","说明"],history.map(event =>
        `<tr>${cell(time(event.createdAt,true))}${cell(event.actorId)}
        ${cell(({"monitor.acknowledge":"确认","monitor.snooze":"静默","monitor.resolve":"结案"})[event.action])}${cell(event.detail)}</tr>`)) : ""}`;
    if (["resolved","closed"].includes(alert.status)) {
      dialog(ruleLabels[alert.kind],details,"关闭",async () => {});
      return;
    }
    const panel = dialog(ruleLabels[alert.kind],details +
      field("action","处理",{options:choices({acknowledge:"确认告警",snooze:"静默提醒",resolve:"结案"})}) +
      field("snoozeMinutes","静默时长（分钟）",{type:"number",value:"60",extra:'min="1" max="43200"'}) +
      field("note","说明",{type:"textarea",extra:'maxlength="500"'}),
    "保存",async form => {
      const values = new FormData(form);
      await request(target,"POST",{action:values.get("action"),snoozeMinutes:Number(values.get("snoozeMinutes")),note:values.get("note") || ""});
      await filterMonitor(state.monitorFilters,[""]);
      notice("已更新告警");
    },{resourceForm:true});
    const action = panel.querySelector("#action");
    const duration = panel.querySelector("#snoozeMinutes");
    const sync = () => { duration.disabled = action.value !== "snooze"; duration.closest(".field").hidden = duration.disabled;
      panel.querySelector("#note").required = action.value === "resolve"; };
    action.addEventListener("change",sync);
    sync();
  }

  function rulesForm() {
    const platform = state.view === "platform-monitor";
    const all = state.monitorRules;
    const defaults = new Map(all.filter(rule => !rule.spaceId).map(rule => [rule.kind,rule]));
    const shown = platform ? all : [
      ...[...defaults.values()].map(rule => all.find(item => item.spaceId === state.space.id && !item.flowId && item.kind === rule.kind) || rule),
      ...all.filter(rule => rule.spaceId === state.space.id && rule.flowId),
    ];
    const scope = platform ? "" : state.space.id;
    const spaces = new Map(state.monitorSpaces.map(space => [space.id,space.name]));
    const target = monitorPath(state) + "/rules";
    const panel = dialog("告警规则",table("当前规则",[...(platform ? ["空间"] : []),"流程","规则","阈值（分钟）","状态"],shown.map(rule =>
      `<tr>${platform ? cell(rule.spaceId ? spaces.get(rule.spaceId) || rule.spaceId : "全部空间") : ""}${cell(rule.flowId || "全部")}
        ${cell(ruleLabels[rule.kind])}${cell(rule.minutes)}${cell(rule.enabled ? "已启用" : "已关闭")}</tr>`)) +
      (platform ? field("ruleSpaceId","适用空间",{options:opt("","全部空间","") + state.monitorSpaces.filter(row => row.state === "active").map(row => opt(row.id,row.name)).join("")}) : "") +
      `<div data-monitor-rule-flow></div>` +
      field("ruleKind","规则",{options:choices(ruleLabels)}) +
      field("ruleMinutes","阈值（分钟）",{type:"number",value:120,required:true,extra:'min="1" max="1051200"'}) +
      '<label class="check"><input type="checkbox" name="ruleEnabled" checked>启用规则</label>',
    "保存",async form => {
      const values = new FormData(form);
      await request(target,"PUT",{...(platform ? {spaceId:values.get("ruleSpaceId") || ""} : {}),flowId:values.get("ruleFlowId") || "",
        kind:values.get("ruleKind"),minutes:Number(values.get("ruleMinutes")),enabled:values.has("ruleEnabled")});
      state.monitorRules = await request(target);
      notice("告警规则已保存");
    },{resourceForm:true});
    const refresh = () => {
      const space = panel.querySelector("#ruleSpaceId")?.value ?? scope;
      const flow = panel.querySelector("#ruleFlowId")?.value ?? "";
      const kind = panel.querySelector("#ruleKind").value;
      const current = all.find(rule => rule.spaceId === space && rule.flowId === flow && rule.kind === kind) ||
        all.find(rule => rule.spaceId === space && !rule.flowId && rule.kind === kind) ||
        all.find(rule => !rule.spaceId && rule.kind === kind);
      panel.querySelector("#ruleMinutes").value = current.minutes;
      panel.querySelector("[name=ruleEnabled]").checked = current.enabled;
    };
    const flows = async () => {
      const space = panel.querySelector("#ruleSpaceId")?.value ?? scope;
      const target = panel.querySelector("[data-monitor-rule-flow]");
      const items = space ? await request("/flows?projectId=" + path(space)) : [];
      if (!panel.open || space !== (panel.querySelector("#ruleSpaceId")?.value ?? scope)) return;
      target.innerHTML = space ? field("ruleFlowId","适用流程",{options:opt("","全部流程") + items.map(row => opt(row.id,row.name)).join("")}) : "";
      target.querySelector("select")?.addEventListener("change",refresh);
      refresh();
    };
    const showFlows = () => flows().catch(error => { panel.querySelector(".dialog-error").textContent = error.message; });
    panel.querySelector("#ruleSpaceId")?.addEventListener("change",showFlows);
    panel.querySelector("#ruleKind").addEventListener("change",refresh);
    showFlows();
  }

  async function agentTokens() {
    const target = "/agent-tokens";
    const tokens = await request(target);
    const rows = tokens.map(row => `<tr>${cell(row.name)}${cell(scopeLabels[row.workScope])}
      ${cell(state.spaces.find(space => space.id === row.spaceId)?.name || row.spaceId)}
      ${cell(row.revokedAt ? "已撤销" : time(row.expiresAt,true))}
      ${td(row.revokedAt ? "—" : `<button type="button" class="button text" data-revoke-agent="${e(row.id)}">撤销</button>`)}</tr>`);
    const space = opt("","请选择") + state.spaces.filter(row => row.role && row.state === "active").map(row => opt(row.id,row.name)).join("");
    const panel = dialog("Agent 授权",table("Agent 授权",["名称","权限","空间","有效期","操作"],rows) +
      field("name","授权名称",{required:true,extra:'maxlength="128"'}) +
      field("spaceId","空间",{options:space,required:true}) +
      field("workScope","权限",{options:choices(scopeLabels)}) +
      field("expiresInDays","有效期（天）",{value:30,type:"number",required:true,extra:'min="1" max="365"'}),
    "创建授权",async (form,item) => {
      const values = new FormData(form);
      const created = await request(target,"POST",{...Object.fromEntries(values),expiresInDays:Number(values.get("expiresInDays"))});
      item.close();
      const reveal = dialog("保存 Token","<p>Token 只在创建时显示。请保存在 Agent 的凭据设置。</p>" +
        field("new-agent-token","Agent Token",{value:created.token,extra:'readonly autocomplete="off" spellcheck="false"'}),"完成",agentTokens);
      reveal.querySelector("#new-agent-token").select();
      return false;
    },{resourceForm:true,blockDismissWhileSubmitting:true});
    panel.addEventListener("click",async event => {
      const row = event.target.closest("[data-revoke-agent]");
      if (!row || !window.confirm("撤销后，使用此 Token 的 Agent 将无法继续操作。确认撤销？")) return;
      row.disabled = true;
      try {
        await request(target + "/" + path(row.dataset.revokeAgent),"DELETE");
        panel.close();
        await agentTokens();
      } catch (error) {
        panel.querySelector(".dialog-error").textContent = error.message;
        row.disabled = false;
      }
    });
  }

  return {
    "edit-channel":channelForm,"test-channel":testChannel,"channel-recipients":recipients,"agent-tokens":agentTokens,
    "monitor-alert":alertForm,"monitor-rules":rulesForm,
    "monitor-filter":data => filterMonitor(Object.fromEntries(data),[""]),
    "monitor-mode":id => filterMonitor(id === "idle" ? {kind:"idle"} : {kind:"runtime"},[""]),
    "monitor-page":id => filterMonitor(state.monitorFilters,id === "back" ? state.monitorCursors.slice(0,-1) : [...state.monitorCursors,state.monitor.next]),
  };
}
