import {button, e, field, opt, path, request, revealContentTab, time, icon, bindDuplicateCheck, duplicateMessage, duplicateFieldMessage} from "./components.js";
import { localFilterBar, matchesFilter, filterEmpty } from "./lists.js";

const channelPath = "/platform/notification-channels";
const publicURLPath = "/platform/public-url";
const canTestChannel = kind => kind.endsWith("_direct") || kind === "dingtalk_group";
const channelLabels = {
  dingtalk_group:"钉钉群机器人",feishu_group:"飞书群机器人",wecom_group:"企业微信群机器人",
  feishu_direct:"飞书应用私聊",wecom_direct:"企业微信应用私聊",dingtalk_direct:"钉钉应用私聊",
};
const deliveryLabels = {pending:"待发送",sending:"发送中",sent:"平台已接受",failed:"发送失败",unknown:"结果不明",skipped:"已略过"};
const ruleLabels = {stalled:"节点无进展",approval_overdue:"审批超时",approval_apply:"审批生效异常",idle:"流程闲置"};
const ruleHelp = {
  stalled:"节点开始执行后，超过阈值仍无进展时告警。等待人工审批由「审批超时」单独计算。",
  approval_overdue:"进入待审批后，超过阈值仍未提交审批决定时告警。转派后重新计时。",
  approval_apply:"审批决定已保存，超过阈值仍未生效时告警。",
  idle:"每天扫描一次。超过阈值未实际使用的流程在扫描时告警，试跑不计入使用。",
};
const alertLabels = {open:"待处理",acknowledged:"已确认",resolved:"已恢复",closed:"已结案",all:"全部状态"};
const severityLabels = {high:"高",medium:"中",low:"低"};
const scopeLabels = {read:"只读",submit:"查询和提单",approve:"查询和审批"};
const monitorPath = state => state.view === "platform-monitor" ? "/platform/monitor" : "/spaces/" + path(state.space.id) + "/monitor";
const choices = (labels,selected) => Object.entries(labels).map(([key,label]) => opt(key,label,selected)).join("");
const cell = (value,label = "") => `<td ${label ? `data-label="${e(label)}"` : ""}>${e(value ?? "—")}</td>`;
const td = markup => "<td>" + markup + "</td>";

function monitorHelp(id, label, message) {
  return `<span class="monitor-help"><button type="button" class="button ghost icon" aria-label="${e(label)}"
    aria-controls="${id}" aria-expanded="false">${icon("info")}</button><span id="${id}" class="monitor-help-text"
    role="tooltip" hidden>${e(message)}</span></span>`;
}

function bindMonitorHelp(panel) {
  let active;
  function show(control) {
    if (active === control) return;
    if (active) {
      active.querySelector("[role=tooltip]").hidden = true;
      active.querySelector("button").setAttribute("aria-expanded","false");
    }
    active = control;
    if (!control) return;
    control.querySelector("[role=tooltip]").hidden = false;
    control.querySelector("button").setAttribute("aria-expanded","true");
  }
  for (const control of panel.querySelectorAll(".monitor-help")) {
    const trigger = control.querySelector("button");
    const close = () => { if (active === control) show(); };
    trigger.addEventListener("focus",() => show(control));
    trigger.addEventListener("click",() => show(control));
    trigger.addEventListener("blur",close);
    control.addEventListener("pointerenter",event => { if (event.pointerType !== "touch") show(control); });
    control.addEventListener("pointerleave",() => { if (document.activeElement !== trigger) close(); });
  }
  panel.addEventListener("pointerdown",event => { if (active && !active.contains(event.target)) show(); });
  panel.addEventListener("keydown",event => {
    if (event.key === "Escape" && active) {
      show();
      event.preventDefault();
    }
  });
}

function table(label, columns, rows, compact = false, emptyText = "暂无记录") {
  return `<div class="member-list operation-table${compact ? " notification-table" : ""}" role="region" aria-label="${e(label)}" tabindex="0"><table class="flow-table">
    <thead><tr>${columns.map(column => `<th scope="col">${e(column)}</th>`).join("")}</tr></thead>
    <tbody>${rows.join("") || `<tr><td class="muted" colspan="${columns.length}">${e(emptyText)}</td></tr>`}</tbody></table></div>`;
}

export function channelsView(state, heading, filters = {}) {
  const rows = state.channels.filter(channel => matchesFilter(filters,[channel.name],{
    status:channel.disabled ? "disabled" : "enabled",
  })).map(channel => `<tr><th scope="row">${e(channel.name)}</th>
    ${cell(channelLabels[channel.kind],"类型")}${cell(channel.spaces?.length || 0,"授权空间数")}
    ${cell(channel.disabled ? "已停用" : "已启用","状态")}<td><div class="row">
    ${!channel.disabled && canTestChannel(channel.kind) ? button("试发","test-channel",{id:channel.id,kind:"text"}) : ""}
    ${button("编辑","edit-channel",{id:channel.id,kind:"text"})}
    ${button(channel.disabled ? "启用" : "停用","channel-status",{id:channel.id,kind:"text"})}
    ${channel.disabled ? button("删除","channel-delete",{id:channel.id,kind:"text error"}) : ""}
  </div></td></tr>`);
  return heading("通知渠道","",`<div class="row">
    ${button("外部访问地址","notification-public-url")}
    ${button("新建渠道","edit-channel",{kind:"primary",glyph:"plus"})}
  </div>`) +
    `<section class="panel">${localFilterBar("platform-channels",filters,"搜索渠道",[
      ["status","状态",[["enabled","已启用"],["disabled","已停用"]],"全部状态"],
    ])}${table("通知渠道",["名称","类型","授权空间数","状态","操作"],rows,true,filterEmpty(filters,"还没有通知渠道"))}</section>`;
}

function monitorAlerts(state) {
  const data = state.monitor || {};
  const filters = state.monitorFilters || {};
  const idle = state.monitorTab === "idle";
  const platform = state.view === "platform-monitor";
  const spaces = new Map(state.monitorSpaces.map(space => [space.id,space.name]));
  const timestamp = idle ? "最近使用或首次发布" : "开始时间";
  const rows = (data.items || []).map(item => `<tr><th scope="row">${e(item.flowName || item.flowId)}</th>
    ${platform ? cell(spaces.get(item.projectId) || item.projectId,"空间") : ""}
    ${cell(ruleLabels[item.kind],"类型")}${cell(severityLabels[item.severity],"级别")}
    ${cell(item.nodeName || item.nodeId || "—","节点")}${cell(alertLabels[item.status],"状态")}${cell(time(item.observedSince,true),timestamp)}
    <td>${button("查看","monitor-alert",{id:item.id,kind:"text"})}</td></tr>`);
  const columns = ["流程",...(platform ? ["空间"] : []),"类型","级别","节点","状态",timestamp,"操作"];
  return `    <search><form method="get" novalidate data-monitor-filters class="operation-filters" aria-label="告警筛选">
      ${platform ? field("spaceId","空间",{options:opt("","全部空间",filters.spaceId)+state.monitorSpaces.map(row => opt(row.id,row.name,filters.spaceId)).join("")}) : ""}
      ${field("flowName","流程名称",{type:"search",value:filters.flowName})}
      ${idle ? '<input type="hidden" name="kind" value="idle">' : field("kind","类型",{options:choices({runtime:"全部类型",stalled:ruleLabels.stalled,approval_overdue:ruleLabels.approval_overdue,approval_apply:ruleLabels.approval_apply},filters.kind || "runtime")})}
      ${field("severity","级别",{options:choices({"":"全部级别",...severityLabels},filters.severity)})}
      ${field("status","状态",{options:choices(alertLabels,filters.status || "open")})}
      ${field("from","开始日期",{type:"date",value:filters.from})}
      <div class="monitor-date-end">${field("until","结束日期",{type:"date",value:filters.until})}
        <p id="monitor-filter-error" class="config-conflict" role="alert" hidden></p></div>
      <div class="row"><button class="button secondary" id="monitor-apply" type="submit">筛选</button>
        ${button("清空","monitor-clear",{kind:"ghost",extra:'id="monitor-clear"'})}</div>
    </form></search>
    ${table("运行监控",columns,rows,true)}
    <div class="operation-toolbar"><span class="muted">第 ${state.monitorCursors.length} 页</span><div class="row">
      ${button("上一页","monitor-page",{id:"back",extra:state.monitorCursors.length < 2 ? "disabled" : ""})}
      ${button("下一页","monitor-page",{id:"next",extra:data.next ? "" : "disabled"})}
    </div></div>`;
}

export function monitorView(state, heading) {
  const tabs = {alerts:"运行告警",idle:"闲置流程"};
  if (state.view === "platform-monitor") tabs.rules = "告警规则";
  const selected = state.monitorTab;
  const rules = selected === "rules";
  const scan = state.monitor?.scan;
  const lastScan = selected === "idle" ? scan?.idleAt : scan?.lastAt;
  const scanDate = scan?.failedAt || lastScan;
  const scanLabel = scan?.failedAt ? "最近扫描失败" : lastScan ? "上次扫描" : "等待首次扫描";
  const scanText = full => scanLabel + (scanDate ? " " + time(scanDate,full) : "");
  const scope = state.view === "platform-monitor" ? "平台 · 全部空间" : "当前空间 · " + state.space.name;
  return heading("运行监控",scope) + `<section class="panel">
    <div class="notification-tab-head monitor-tab-head">
      <div class="content-tabs monitor-tabs" role="tablist" aria-label="运行监控">
        ${Object.entries(tabs).map(([id,label]) => `<button type="button" role="tab" id="monitor-tab-${id}"
          aria-selected="${id === selected}" tabindex="${id === selected ? 0 : -1}"
          data-action="monitor-tab" data-id="${id}">${label}</button>`).join("")}
      </div>
      ${rules ? button("新增规则","monitor-rule-edit",{kind:"primary",glyph:"plus"}) :
        `<span class="muted monitor-scan" title="${e(scanText(true))}"><span>${e(scanText(true))}</span>
          <span class="monitor-scan-compact">${e(scanText(false))}</span></span>`}
    </div>
    ${Object.keys(tabs).map(id => `<div role="tabpanel" aria-labelledby="monitor-tab-${id}" ${id === selected ? "" : "hidden"}>
      ${id === selected ? (rules ? monitorRules(state) : monitorAlerts(state)) : ""}</div>`).join("")}
  </section>`;
}

function monitorRules(state) {
  const {items = [],page = 1,hasNext} = state.monitorRules || {};
  const spaces = new Map(state.monitorSpaces.map(space => [space.id,space.name]));
  const rows = items.map((rule,index) => `<tr>
    <th scope="row">${e(ruleLabels[rule.kind])}</th>
    ${cell(rule.spaceId ? spaces.get(rule.spaceId) || rule.spaceId : "全部空间","空间")}
    ${cell(rule.flowName || rule.flowId || "全部流程","流程")}${cell(rule.minutes,"阈值（分钟）")}
    ${cell(rule.enabled ? "已启用" : "已停用","状态")}
    <td><div class="row">${button("编辑","monitor-rule-edit",{id:String(index),kind:"text"})}
      ${button(rule.enabled ? "停用" : "启用","monitor-rule-status",{id:String(index),kind:"text"})}
      ${rule.enabled ? "" : button("删除","monitor-rule-delete",{id:String(index),kind:"text error"})}</div></td></tr>`);
  return table("告警规则",["规则","空间","流程","阈值（分钟）","状态","操作"],rows,true) +
    `<div class="operation-toolbar"><span class="muted">第 ${page} 页</span><div class="row">
      ${button("上一页","monitor-rule-page",{id:page-1,extra:page > 1 ? "" : "disabled"})}
      ${button("下一页","monitor-rule-page",{id:page+1,extra:hasNext ? "" : "disabled"})}
    </div></div>`;
}

const channelFields = {
  dingtalk_group:[["appId","应用 AppKey"],["secret","应用 AppSecret"],["robotCode","机器人编号"],["target","群会话 OpenConversationId"]],
  feishu_group:[["target","群机器人 Webhook"],["secret","签名密钥，可留空"]],
  wecom_group:[["target","群机器人 Webhook"]],
  dingtalk_direct:[["appId","应用 AppKey"],["secret","应用 AppSecret"],["robotCode","机器人编号"]],
  feishu_direct:[["appId","应用 App ID"],["secret","应用 App Secret"]],
  wecom_direct:[["appId","企业 ID"],["secret","应用 Secret"],["target","应用 AgentId"]],
};

export function operationsActions({state,dialog,render,notice,writeRoute}) {
  async function editPublicURL() {
    const address = await request(publicURLPath);
    if (state.view !== "platform-channels") return;
    const source = {settings:"平台设置",env:"部署配置"}[address.source];
    dialog("外部访问地址",
      `<dl class="operation-summary"><dt>当前地址</dt><dd>${e(address.value || "未配置")}</dd>
        ${source ? `<dt>配置来源</dt><dd>${e(source)}</dd>` : ""}</dl>` +
      field("notification-address","外部访问地址",{
        value:address.stored,type:"url",extra:'maxlength="512" placeholder="https://flow.example.com" autocomplete="off" spellcheck="false"',
        help:"通知中的单据链接使用此地址。请填写收件人可访问的域名或 IP，留空时沿用部署配置。",
      }) + (address.warning ? `<p class="muted">${e(address.warning)}</p>` : ""),
      "保存",async form => {
        const value = form.elements.namedItem("notification-address").value;
        const saved = await request(publicURLPath,"PUT",{value});
        notice(saved.warning ? "已保存。" + saved.warning : "外部访问地址已保存");
      },{resourceForm:true,blockDismissWhileSubmitting:true});
  }

  async function channelForm(id) {
    const saved = state.channels.find(row => row.id === id);
    const panel = dialog(saved ? "编辑通知渠道" : "新建通知渠道",
      field("name","渠道名称",{value:saved?.name,required:true,extra:'aria-describedby="channel-conflict-name"'}) +
      duplicateFieldMessage("channel-conflict-name") +
      field("kind","渠道类型",{options:choices(channelLabels,saved?.kind),extra:saved ? "disabled" : ""}) +
      `<div data-channel-credentials></div>
        <fieldset><legend>授权空间</legend>${state.platformSpaces.filter(space => space.state !== "archived").map(space =>
          `<label class="check"><input type="checkbox" name="spaces" value="${e(space.id)}" ${saved?.spaces?.includes(space.id) ? "checked" : ""}>${e(space.name)}</label>`).join("")}</fieldset>`,
      "保存",async form => {
        if (!await checkDuplicate()) return false;
        const values = new FormData(form);
        const kind = saved?.kind || values.get("kind");
        const credential = Object.fromEntries(channelFields[kind].map(([key]) => [key,(values.get(key) || "").trim()]));
        const replace = !saved || Object.values(credential).some(Boolean);
        await request(channelPath,"POST",{id:saved?.id,kind,name:values.get("name"),spaces:values.getAll("spaces"),
          credential:replace ? credential : undefined});
        state.channels = await request(channelPath);
        if (state.view === "platform-channels") render();
        notice("通知渠道已保存");
      },{resourceForm:true,blockDismissWhileSubmitting:true});
    const checkDuplicate = bindDuplicateCheck(panel,channelPath + "/check","#name",form => {
      const name = form.elements.name.value.trim();
      return name ? {name,id:saved?.id} : null;
    });
    const fields = panel.querySelector("[data-channel-credentials]");
    const kind = panel.querySelector("#kind");
    const update = () => {
      fields.innerHTML = (saved ? '<p class="muted">凭据留空时沿用已保存的配置。填写新凭据时请完整填写当前渠道。</p>' : "") +
        channelFields[kind.value].map(([key,label]) => field(key,label,{
          required:!saved && !label.endsWith("可留空"),
          type:key === "secret" || (key === "target" && ["feishu_group","wecom_group"].includes(kind.value)) ? "password" : "text",
          extra:'autocomplete="off" spellcheck="false" autocapitalize="none"',
        })).join("") + (canTestChannel(kind.value) ? "" : '<p class="muted">群机器人向已配置的群发送通知。向自己试发请选择应用私聊渠道。</p>');
    };
    kind.addEventListener("change",update);
    update();
  }

  function channelStatus(id) {
    const channel = state.channels.find(row => row.id === id);
    if (!channel) return;
    const disabled = !channel.disabled;
    const apply = async () => {
      await request(channelPath + "/" + path(id) + "/status","POST",{disabled});
      state.channels = await request(channelPath);
      if (state.view === "platform-channels") render();
      notice(disabled ? "渠道已停用" : "渠道已启用");
    };
    if (!disabled) return apply();
    dialog("停用通知渠道",`<p>停用「${e(channel.name)}」后，使用此渠道的通知将停止投递。</p>`,
      "停用",apply,{blockDismissWhileSubmitting:true});
  }

  function deleteChannel(id) {
    const channel = state.channels.find(row => row.id === id);
    if (!channel?.disabled) return;
    dialog("删除通知渠道",`<p>删除「${e(channel.name)}」后，使用它的通知需要改选渠道。历史投递记录仍可查询。</p>`,
      "删除",async () => {
        await request(channelPath + "/" + path(id),"DELETE");
        state.channels = await request(channelPath);
        if (state.view === "platform-channels") render();
        notice("渠道已删除");
      },{blockDismissWhileSubmitting:true});
  }

  function testChannel(id) {
    const saved = state.channels.find(row => row.id === id);
    if (!saved || saved.disabled || !canTestChannel(saved.kind)) return;
    dialog("试发通知",field("text","消息内容",{type:"textarea",required:true,help:"收件人为当前登录账号。",extra:'maxlength="500" rows="4"'}) +
      '<p data-channel-test-result role="status"></p>',"发送给自己",async (form,panel) => {
      const text = new FormData(form).get("text");
      const result = await request(channelPath + "/" + path(id) + "/test","POST",{text});
      panel.querySelector("[data-channel-test-result]").textContent =
        [deliveryLabels[result.status] || result.status,result.reason].filter(Boolean).join(" · ");
      return false;
    },{resourceForm:true,blockDismissWhileSubmitting:true});
  }

  async function filterMonitor(filters,cursors,tab = state.monitorTab,current = () => state.monitorTab === tab) {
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
    if (!state.view.endsWith("-monitor") || target !== monitorPath(state) || !current()) return;
    state.monitorTab = tab;
    state.monitor = next;
    state.monitorFilters = filters;
    state.monitorTabFilters[tab] = filters;
    state.monitorCursors = cursors;
    const focus = document.querySelector("[data-monitor-filters]")?.contains(document.activeElement) ? document.activeElement.id : "";
    writeRoute(true);
    render();
    if (focus) document.getElementById(focus)?.focus({preventScroll:true});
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
    if (!state.user.platformAdmin || ["resolved","closed"].includes(alert.status)) {
      dialog(ruleLabels[alert.kind],details);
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

  async function loadRules(page,current = () => state.monitorTab === "rules") {
    const next = await request("/platform/monitor/rules?page=" + page);
    if (state.view !== "platform-monitor" || !current()) return;
    state.monitorRules = next;
    state.monitorTab = "rules";
    writeRoute(true);
    render();
  }

  let tabTicket = 0;
  async function selectMonitorTab(id) {
    const ticket = ++tabTicket;
    if (state.monitorTab === id) return;
    const stillCurrent = () => ticket === tabTicket;
    if (id === "rules") await loadRules(state.monitorRules?.page || 1,stillCurrent);
    else await filterMonitor(state.monitorTabFilters[id] || {kind:id === "idle" ? "idle" : "runtime"},[""],id,stillCurrent);
    if (stillCurrent() && state.view.endsWith("-monitor")) {
      const tab = document.getElementById("monitor-tab-" + id);
      if (tab) {
        revealContentTab(tab);
        tab.focus({preventScroll:true});
      }
    }
  }

  function monitorDateError(form, error = "", control = form.elements.until) {
    const spot = form.querySelector("#monitor-filter-error");
    spot.hidden = !error;
    spot.textContent = error;
    for (const input of [form.elements.from,form.elements.until]) {
      input.setAttribute("aria-invalid",String(Boolean(error) && input === control));
      if (error && input === control) input.setAttribute("aria-describedby",spot.id);
      else input.removeAttribute("aria-describedby");
    }
    if (error) control.focus();
  }

  function applyMonitorFilters(form) {
    const filters = Object.fromEntries(new FormData(form));
    const invalid = [form.elements.from,form.elements.until].find(input => input.validity.badInput);
    if (invalid) return monitorDateError(form,"请填写有效的日期。",invalid);
    if (filters.from && filters.until && filters.from > filters.until) {
      return monitorDateError(form,"结束日期不能早于开始日期。");
    }
    monitorDateError(form);
    return filterMonitor(filters,[""]);
  }

  function restoreMonitor({tab,filters}) {
    if (tab === "rules" && state.view === "platform-monitor") return loadRules(1,() => true);
    const id = tab === "idle" ? "idle" : "alerts";
    for (const name of ["from","until"]) {
      if (!/^\d{4}-\d{2}-\d{2}$/.test(filters[name] || "")) delete filters[name];
    }
    filters.kind = id === "idle" ? "idle" : filters.kind && filters.kind !== "idle" ? filters.kind : "runtime";
    return filterMonitor(filters,[""],id,() => true);
  }

  function editMonitorRule(id) {
    if (state.view !== "platform-monitor" || state.monitorTab !== "rules" || !state.monitorRules) return;
    const {items,defaults,page} = state.monitorRules;
    const saved = id ? items[Number(id)] : null;
    if (id && !saved) return;
    const initial = saved || defaults[0];
    const previous = saved ? {spaceId:saved.spaceId,flowId:saved.flowId,kind:saved.kind} : undefined;
    const inputs = form => ({
      spaceId:form.elements.ruleSpaceId.value,
      flowId:form.elements.ruleFlowId?.value || "",
      kind:form.elements.ruleKind.value,
      previous,
    });
    const panel = dialog(saved ? "编辑规则" : "新增规则",
      field("ruleSpaceId","适用空间",{options:opt("","全部空间",initial.spaceId) +
        state.monitorSpaces.filter(row => row.state === "active" || row.id === initial.spaceId)
          .map(row => opt(row.id,row.name,initial.spaceId)).join("")}) +
      '<div data-monitor-rule-flow></div>' +
      field("ruleKind","规则",{
        options:choices(ruleLabels,initial.kind),trailingAction:monitorHelp("monitor-rule-help","规则说明",ruleHelp[initial.kind]),
      }) + duplicateMessage +
      field("ruleMinutes","阈值（分钟）",{
        type:"number",value:initial.minutes,required:true,extra:'min="1" max="1051200"',
        trailingAction:monitorHelp("monitor-threshold-help","阈值说明","达到阈值后，在下一次扫描时生成告警"),
      }),
      "保存",async form => {
        if (!await checkDuplicate()) return false;
        await request("/platform/monitor/rules",saved ? "PUT" : "POST",{
          ...inputs(form),minutes:Number(form.elements.ruleMinutes.value),
        });
        try { await loadRules(page); }
        catch (error) { notice("",error.message); return; }
        panel.addEventListener("close",() => document.getElementById("monitor-tab-rules")?.focus(),{once:true});
        notice("告警规则已保存");
      },{resourceForm:true,blockDismissWhileSubmitting:true});

    panel.classList.add("monitor-rule-dialog");
    const form = panel.querySelector("form");
    const space = form.elements.ruleSpaceId;
    const kind = form.elements.ruleKind;
    const slot = form.querySelector("[data-monitor-rule-flow]");
    const submit = form.querySelector("[type=submit]");
    const errorSpot = form.querySelector(".dialog-error");
    const checkDuplicate = bindDuplicateCheck(panel,"/platform/monitor/rules/check","#ruleSpaceId,#ruleKind",inputs);
    let flowTicket = 0;
    async function loadFlows(selected = "") {
      const ticket = ++flowTicket;
      const target = space.value;
      slot.replaceChildren();
      submit.disabled = Boolean(target);
      errorSpot.textContent = "";
      try {
        const flows = target ? await request("/flows?projectId=" + path(target)) : [];
        if (!panel.open || ticket !== flowTicket) return;
        if (target) {
          const unavailable = selected && !flows.some(row => row.id === selected);
          slot.innerHTML = field("ruleFlowId","适用流程",{options:opt("","全部流程",selected) +
            (unavailable ? opt(selected,initial.flowName || "原流程",selected) : "") +
            flows.map(row => opt(row.id,row.name,selected)).join("")});
        }
        submit.disabled = false;
      } catch (error) {
        if (panel.open && ticket === flowTicket) errorSpot.textContent = error.message;
      }
    }
    space.addEventListener("change",() => loadFlows(space.value === initial.spaceId ? initial.flowId : ""));
    loadFlows(initial.flowId);

    bindMonitorHelp(panel);
    const tip = form.querySelector("#monitor-rule-help");
    kind.addEventListener("change",() => {
      tip.textContent = ruleHelp[kind.value];
      if (!saved) form.elements.ruleMinutes.value = defaults.find(rule => rule.kind === kind.value).minutes;
    });
    if (!saved) checkDuplicate().catch(() => {});
  }

  async function monitorRuleStatus(id) {
    const rule = state.monitorRules?.items[Number(id)];
    if (state.view !== "platform-monitor" || state.monitorTab !== "rules" || !rule) return;
    const {spaceId,flowId,kind,enabled} = rule;
    const page = state.monitorRules.page;
    await request("/platform/monitor/rules/status","POST",{spaceId,flowId,kind,enabled:!enabled});
    await loadRules(page);
    notice(enabled ? "规则已停用" : "规则已启用");
  }

  function deleteMonitorRule(id) {
    const rule = state.monitorRules?.items[Number(id)];
    if (!rule || rule.enabled) return;
    const {spaceId,flowId,kind} = rule;
    const space = state.monitorSpaces.find(row => row.id === spaceId)?.name || "全部空间";
    const {page,items} = state.monitorRules;
    dialog("删除告警规则",`<p>删除「${e(space)}」的「${e(ruleLabels[kind])}」规则。历史告警仍可查询。</p>`,
      "删除",async () => {
        await request("/platform/monitor/rules","DELETE",{spaceId,flowId,kind});
        await loadRules(items.length === 1 ? Math.max(1,page-1) : page);
        notice("告警规则已删除");
      },{blockDismissWhileSubmitting:true});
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
    "notification-public-url":editPublicURL,
    "edit-channel":channelForm,"test-channel":testChannel,"channel-status":channelStatus,"channel-delete":deleteChannel,"agent-tokens":agentTokens,
    "monitor-alert":alertForm,"monitor-tab":selectMonitorTab,
    "monitor-rule-edit":editMonitorRule,"monitor-rule-status":monitorRuleStatus,"monitor-rule-delete":deleteMonitorRule,
    "monitor-rule-page":id => loadRules(Number(id)),
    "monitor-filter":applyMonitorFilters,"monitor-restore":restoreMonitor,
    "monitor-date-edited":form => monitorDateError(form),
    "monitor-clear":() => filterMonitor({kind:state.monitorTab === "idle" ? "idle" : "runtime"},[""]),
    "monitor-page":id => filterMonitor(state.monitorFilters,id === "back" ? state.monitorCursors.slice(0,-1) : [...state.monitorCursors,state.monitor.next]),
  };
}
