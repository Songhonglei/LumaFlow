import { request, e, path, button, icon, wordmark, status, time, empty, opt, field, selectContentTab } from "./components.js";
import { blankFlow, addNode, editorBody, connectCanvas, types } from "./editor.js";
import { outboundPage, workflowExtraActions } from "./workflow-extras.js";
import { flowTemplates } from "./flow-templates.js";
import { currentRunNode, runGraph } from "./run-graph.js";
import { businessResults, resultBody } from "./run-results.js";
import { bindSubmission, submissionForm, formField, readFields, fieldProblem, setFieldProblem, updateAttachment } from "./submission.js";
import { bindOverrides, bindPlatformResourceForm, overrideFields, parameterFields, readOverrides, readPlatformParameters, scopeFields } from "./resource-forms.js";
import { agentFields, connectionFields, resourceKinds, resourcePanels, showConnectionFields } from "./resources.js";
import { createToast } from "./toast.js";
import { userAvatar, membersView, platformUsersView, platformSpacesView,
  profileView, auditView, spaceSettingsView, governanceActions } from "./governance.js";

const app = document.getElementById("app");
const showReceipt = createToast(document.body);
const themeMeta = document.querySelector('meta[name="color-scheme"]');
const themeKey = "lumaflow.theme";
const spaceKey = "lumaflow.space";
const oldSpaceKey = "luma-space";
const supportsPopover = "popover" in HTMLElement.prototype;
const openAccount = () => document.querySelector(supportsPopover ? "#account-panel:popover-open" : "details.account[open]");
const state = { user:null, setup:null, spaces:[], space:null, view:"home", appId:"", runFlowId:"", historyComplete:false, historyLoaded:false, runs:[], flows:[], apps:[], webhooks:[], schedules:[], triggerTab:"webhook", notifications:[], outbound:[],
  catalog:{ members:[], agents:[], connections:[] }, resources:null, platformResources:null, resourceKind:"", resourceTab:"agent", draft:null, selected:"", tab:"nodes", submission:null, run:null, results:null, runNode:"", runBack:"", runDetailTab:"application", error:"", loading:false, query:"" };
const dailyNav = [["home","工作台","home"],["inbox","待办","inbox"],["runs","任务","files"]];
const platformNav = [["platform-users","平台成员","users"],["platform-spaces","空间","apps"],
  ["platform-resources","共享资源","link"],["platform-audit","审计","files"]];
const settingsNav = [["flows","流程","flow"],["webhooks","触发器","play"],["apps","工作台","apps"],["resources","流程资源","link"],["members","成员","users"],["space-settings","空间设置","apps"]];
const columnNames = { version:"版本", updatedAt:"更新时间", app:"工作台" };
const spaceParams = () => "?projectId=" + path(state.space?.id || "");
const runsPath = (before = "", view = state.view) => "/runs" + spaceParams() +
  (view === "runs" && state.runFlowId ? "&flowId=" + path(state.runFlowId) : "") +
  (view === "runs" && state.appId ? "&appId=" + path(state.appId) + "&includeTriggered=true" : "") +
  (before ? "&before=" + path(before) : "");
const currentApp = () => state.apps.find(item => item.id === state.appId);
const canDesign = () => Boolean(state.space?.design);
const managesSpace = () => Boolean(state.space?.manage);
const activeSpace = () => state.space?.state === "active";
const canStart = () => activeSpace() && (state.user.platformAdmin || state.space.role !== "viewer");
const draftContent = draft => JSON.stringify([draft.name,draft.fields,draft.nodes]);
let savedDraftContent = "";
let editorBusy = false;

function hasUnsavedDraft() {
  return state.view === "editor" && state.draft && draftContent(state.draft) !== savedDraftContent;
}

function warnUnsavedDraft(event) {
  if (!hasUnsavedDraft()) return;
  event.preventDefault();
  event.returnValue = true;
}

function setNotice(message, error = "") {
  state.error = error;
  const spot = document.querySelector("#notices");
  if (spot) spot.innerHTML = notices();
  if (message && !error) {
    const modal = document.querySelector("dialog[open]");
    if (modal) modal.addEventListener("close",() => showReceipt(message),{once:true});
    else showReceipt(message);
  }
}
function notices() {
  return state.error ? `<div class="notice error" role="alert">${e(state.error)}</div>` : "";
}

const heading = (title, caption = "", action = "") => `<header class="page-head"><div><h1>${e(title)}</h1>${caption ? `<p>${e(caption)}</p>` : ""}</div>${action}</header>`;
const panelHead = (title, right = "") => `<div class="panel-head"><h2>${e(title)}</h2>${right}</div>`;

function loginView() {
  const setup = state.setup?.needsSetup;
  const signup = state.view === "register" || setup;
  app.innerHTML = `<div class="login-shell">
    <header class="topbar">${wordmark("/work/")}${themeButton()}</header>
    <main id="content" class="login"><section class="panel" aria-labelledby="login-heading">
      <h1 id="login-heading">${setup ? "创建管理员账号" : signup ? "创建账号" : "登录工作台"}</h1>
      <div id="notices">${notices()}</div>
      <form id="login" method="post" data-register="${Boolean(signup)}">
        ${field("login-name", "账号", { required:true, extra:'autocomplete="username" maxlength="64"' })}
        ${field("login-password", "密码", { required:true, type:"password", extra:`autocomplete="${signup ? "new-password" : "current-password"}" ${signup ? 'minlength="10"' : ""}` })}
        <button class="button primary" type="submit">${signup ? "创建账号" : "登录"}</button>
      </form>
      ${state.setup?.signupEnabled && !setup ? button(signup ? "返回登录" : "创建账号", "toggle-login", { kind:"text" }) : ""}
    </section></main>
  </div>`;
}

function themeButton() {
  const dark = themeMeta.content === "dark";
  return `<button type="button" id="theme-toggle" class="button theme-button" data-action="toggle-theme" aria-label="深色主题"
    aria-pressed="${dark}" title="${dark ? "切换为浅色主题" : "切换为深色主题"}">
    <span class="theme-to-dark">${icon("moon")}</span><span class="theme-to-light">${icon("sun")}</span>
  </button>`;
}

function topbar() {
  const name = state.user.displayName || state.user.name;
  const avatar = userAvatar(state.user);
  const account = `<div class="account-panel" id="account-panel" ${supportsPopover ? 'popover="auto"' : ""}>
    <div class="account-name">${e(name)}</div>
    ${button("账户设置","navigate",{id:"profile",kind:"ghost account-logout"})}
    ${button("退出登录","logout",{glyph:"exit",kind:"ghost account-logout"})}
  </div>`;
  return `<header class="topbar">
    ${wordmark()}
    <div class="topbar-controls">
      <div class="space-control"><label for="space" class="sr-only">工作空间</label>
        <select id="space" title="${e(state.space?.name || "工作空间")}">${opt("", "选择空间", state.space?.id)}${state.spaces.map(item => opt(item.id,item.name,state.space?.id)).join("")}${state.user.canCreateSpace ? '<option value="new">新建工作空间</option>' : ""}<option value="join">加入空间</option></select>
      </div>
      ${state.space ? `<button type="button" class="button theme-button notification-button" data-action="navigate" data-id="notifications" aria-label="通知">
        ${icon("bell")}<span aria-hidden="true" class="notification-dot" ${state.notifications.some(item => !item.readAt) ? "" : "hidden"}></span></button>` : ""}
      ${themeButton()}
      ${supportsPopover
        ? `<button type="button" class="button account-trigger" popovertarget="account-panel" aria-label="账户">${avatar}</button>${account}`
        : `<details class="account"><summary class="account-trigger" aria-label="账户">${avatar}</summary>${account}</details>`}
    </div>
  </header>`;
}

function applyTheme(theme) {
  themeMeta.content = theme;
  const control = document.getElementById("theme-toggle");
  if (control) {
    const dark = theme === "dark";
    control.setAttribute("aria-pressed", String(dark));
    control.title = dark ? "切换为浅色主题" : "切换为深色主题";
  }
}

window.addEventListener("storage", event => {
  if (event.key === themeKey || event.key === null) {
    applyTheme(event.newValue === "dark" ? "dark" : "light");
  }
});

if (!supportsPopover) {
  document.addEventListener("click", event => {
    if (!event.target.closest(".account")) openAccount()?.removeAttribute("open");
  });
  document.addEventListener("keydown", event => {
    const account = event.key === "Escape" && openAccount();
    if (account) {
      account.open = false;
      account.querySelector("summary").focus();
    }
  });
}

function sidebar() {
  const tasks = state.runs.filter(run => run.canReview).length;
  const navButtons = items => items.map(([id,label,glyph]) => {
    const active = state.view === id || (state.view === "editor" && id === "flows");
    return `<button type="button" data-action="navigate" data-id="${id}" ${active ? 'aria-current="page"' : ""}>${icon(glyph)}${label}${id === "inbox" && tasks ? ` <span aria-hidden="true">(${tasks})</span><span class="sr-only"> ${tasks} 项</span>` : ""}</button>`;
  }).join("");
  const settings = state.space ? settingsNav.filter(([id]) => id === "flows" ? canDesign() : managesSpace()) : [];
  return `<aside class="sidebar">
      <nav class="nav" aria-label="工作台导航">
        <div class="nav-group" role="group" aria-label="日常">${navButtons(dailyNav)}</div>
        ${settings.length ? `<div class="sidebar-title" id="settings-label">配置</div>
          <div class="nav-group" role="group" aria-labelledby="settings-label">${navButtons(settings)}</div>` : ""}
        ${state.user.platformAdmin ? `<div class="sidebar-title" id="platform-label">平台管理</div>
          <div class="nav-group" role="group" aria-labelledby="platform-label">${navButtons(platformNav)}</div>` : ""}
      </nav>
    </aside>`;
}

function layout(content) {
  app.innerHTML = `<div class="app-shell">
    ${topbar()}
    ${sidebar()}
    <main id="content" class="page" tabindex="-1"><div id="notices">${notices()}</div>
      ${state.space?.state === "frozen" && !state.view.startsWith("platform-") && state.view !== "profile"
        ? '<p class="notice">当前空间已冻结。可以查看记录，配置和任务操作已暂停。</p>' : ""}${content}</main>
  </div>`;
}

function render() {
  if (!state.user) return loginView();
  if (state.view.startsWith("platform-") && !state.user.platformAdmin) state.view = "home";
  if (state.view === "profile") return layout(profileView(state.user,heading));
  if (state.view === "platform-users") return layout(platformUsersView(state.platformUsers,state.user,heading));
  if (state.view === "platform-spaces") return layout(platformSpacesView(state.platformSpaces,heading));
  if (state.view === "platform-audit") return layout(auditView(state.audit,heading,"older-platform-audit"));
  if (state.view === "platform-resources" && state.user.platformAdmin && state.platformResources) {
    const items = state.platformResources.items || [];
    return layout(heading("共享资源") + resourcePanels({
      agents:items.filter(item => item.kind === "agent").map(item => ({...item,voided:item.disabled})),
      connections:items.filter(item => item.kind !== "agent").map(item => ({...item,voided:item.disabled})),
      executors:state.platformResources.executors, canManageConnections:true, canManageAgents:true,
    },state.resourceTab,true));
  }
  if (!state.space) return layout(heading("工作空间", "", button("加入空间","join-space") + (state.user.canCreateSpace ? button("新建工作空间","new-space",{glyph:"plus",kind:"primary"}) : "")) +
    `<section class="panel">${empty("还没有工作空间", "加入开放空间，或请空间管理员添加你的账号。")}</section>`);
  if (state.view === "submission" && state.submission) {
    const view = state.submission;
    layout(`<div class="submission-page">
      <header class="page-head"><div><h1 id="submission-title">${e(view.title)}</h1><p>${e(view.caption)}</p></div>${button("返回","back-submission")}</header>
      ${view.note ? `<div class="note submission-note"><strong>退回原因</strong><p>${e(view.note)}</p></div>` : ""}
      ${submissionForm(view)}
    </div>`);
    bindSubmission(app.querySelector("#submission-form"), view, (release,values) => submitWorkflow(view,release,values));
    return;
  }
  if (state.view === "editor" && state.draft) {
    layout(editorPage());
    requestAnimationFrame(drawConnections);
    return;
  }
  if (state.view === "detail" && state.run) {
    if (state.results?.id !== state.run.id) {
      state.results = {id:state.run.id,cache:new Map(),historyOpen:false};
    }
    layout(detailPage());
    requestAnimationFrame(drawConnections);
    loadVisibleResults();
    return;
  }
  if (state.view === "notifications") return layout(notificationsPage());
  if (state.view === "flows" && canDesign()) return layout(flowsPage());
  if (state.view === "webhooks" && managesSpace()) return layout(webhooksPage());
  if (state.view === "apps" && managesSpace()) return layout(appsPage());
  if (state.view === "members" && managesSpace()) return layout(membersView(state.members,state.space,heading,state.user.platformAdmin));
  if (state.view === "outbound" && managesSpace()) return layout(outboundPage(state.outbound,state.flows,heading,activeSpace()));
  if (state.view === "space-settings" && managesSpace()) return layout(spaceSettingsView(state.space,state.approvals,heading));
  if (state.view === "space-audit" && managesSpace()) return layout(auditView(state.audit,heading,"older-space-audit"));
  if (state.view === "resources" && canDesign() && state.resources) return layout(resourcesPage());
  if (state.view === "inbox") return layout(heading("待办") +
    workbenchTabs(listPanel("待审批", filteredRuns().filter(run => run.canReview), "暂无待审批任务")));
  if (state.view === "runs") return layout(heading("任务", state.runFlowId ? state.flows.find(flow => flow.id === state.runFlowId)?.name : "", startButton() + (state.runFlowId ? button("查看全部","navigate",{id:"runs"}) : "")) +
    workbenchTabs(listPanel("任务列表", filteredRuns(), "暂无任务", true)));
  layout(homePage());
}

function workbenchTabs(content) {
  if (!state.apps.length) return content;
  const tabs = [{id:"", name:"全部工作台"}, ...state.apps];
  const selected = tabs.findIndex(item => item.id === state.appId);
  return `<div class="content-tabs workbench-tabs" role="tablist" aria-label="工作台">${tabs.map((item,index) => `
    <button id="workbench-tab-${index}" type="button" role="tab" aria-selected="${index === selected}" tabindex="${index === selected ? "0" : "-1"}"
      data-action="switch-app" data-id="${e(item.id)}">${e(item.name)}</button>`).join("")}</div>
    <div role="tabpanel" aria-labelledby="workbench-tab-${selected}">${content}</div>`;
}

function startButton() {
  const eligible = state.apps.filter(item => item.flows?.length);
  const active = currentApp() ?? (eligible.length === 1 ? eligible[0] : null);
  return active?.flows?.length ? button("发起任务","start",{id:active.id,kind:"primary",glyph:"plus"}) : "";
}

function filteredRuns() {
  const q = state.query.trim().toLowerCase();
  return state.runs.filter(run => (state.view === "runs" || !state.appId || run.appId === state.appId) &&
    (state.view !== "runs" || !state.runFlowId || run.flowId === state.runFlowId) &&
    (!q || run.name.toLowerCase().includes(q) || run.id.toLowerCase().includes(q)));
}

function listPanel(title, runs, emptyTitle, filter = false) {
  return `<section class="panel"><div class="panel-head"><h2>${e(title)}</h2>
    ${filter ? `<input id="run-search" type="search" aria-label="搜索任务" placeholder="搜索任务" value="${e(state.query)}" style="max-width:250px">` : ""}</div>
    <div id="run-results">${runTable(runs, emptyTitle, title)}</div>
    ${filter && !state.historyComplete && state.runs.length >= 200 ? `<div class="panel-head">${button("更早任务","older-runs",{kind:"text"})}</div>` : ""}</section>`;
}

function runTable(runs, emptyTitle, tableName) {
  if (!runs.length) return empty(emptyTitle);
  const extra = currentApp()?.columns || ["updatedAt"];
  const columns = ["name","status",...extra,"actions"];
  const header = { name:"任务", status:"状态", actions:"操作", ...columnNames };
  for (const key of extra.filter(id => id.startsWith("field:"))) {
    const fieldKey = key.slice(6);
    header[key] = runs.find(run => run.summaryLabels?.[fieldKey])?.summaryLabels?.[fieldKey] || fieldKey;
  }
  const cells = (run, key) => {
    if (key === "name") return `<th scope="row">${e(run.name)}${run.version === 0 ? " · 试跑" : ""}</th>`;
    let content = "";
    if (key === "status") content = status(run.status);
    if (key === "updatedAt") content = e(time(run.updatedAt || run.createdAt));
    if (key === "version") content = run.version ? "v" + run.version : "试跑";
    if (key === "app") content = e(state.apps.find(item => item.id === run.appId)?.name || "试跑");
    if (key.startsWith("field:")) content = e(run.summary?.[key.slice(6)] ?? "—");
    if (key === "actions") content = button(run.canReview ? "处理" : "查看","view-run",{id:run.id,kind:"text",glyph:"right"});
    return `<td ${key === "actions" ? 'class="actions"' : `data-label="${e(header[key])}"`}>${content}</td>`;
  };
  return `<div tabindex="0" role="region" aria-label="${e(tableName)}" class="list"><table>
    <thead><tr>${columns.map(key => `<th scope="col">${e(header[key])}</th>`).join("")}</tr></thead>
    <tbody>${runs.map(run => `<tr>${columns.map(key => cells(run,key)).join("")}</tr>`).join("")}</tbody>
  </table></div>`;
}

function homePage() {
  const pending = filteredRuns().filter(run => run.canReview);
  const recent = filteredRuns().filter(run => run.isOwner).slice(0,6);
  const apps = currentApp() ? [currentApp()] : state.apps;
  const appRows = apps.map(item => `<li class="start-item"><span class="tile-icon">${icon("apps")}</span><div><h3>${e(item.name)}</h3>
    <p class="muted">${e(item.description || `${item.flows?.length || 0} 条可发起流程`)}</p></div>
    ${canStart() && item.flows?.length ? button("发起","start",{id:item.id,kind:"text",glyph:"right"}) : ""}</li>`).join("");
  return heading("工作台", "", canStart() ? startButton() : "") + workbenchTabs(`<div class="workgrid"><div class="section-stack">
    ${listPanel("待办", pending, "暂无待审批任务")}
    ${listPanel("最近发起", recent, "还没有发起任务")}
  </div><section class="panel home-apps">${panelHead("业务入口",managesSpace() ? button("配置","navigate",{id:"apps",kind:"text"}) : "")}
    ${appRows ? `<ul class="start-list">${appRows}</ul>` : empty("还没有业务入口",managesSpace() ? "发布流程后，配置一个工作台。" : "请联系空间负责人配置工作台。")}
  </section></div>`);
}

function flowsPage() {
  const rows = state.flows.map(flow => {
    const draft = !flow.version || flow.revision !== flow.publishedRevision;
    return `<tr><th scope="row">${e(flow.name)}</th><td>${e(flow.ownerName || "待分配")}</td>
      <td>v${flow.version + Number(draft)}</td>
      <td><span class="status" data-status="${draft ? "pending" : "succeeded"}">${draft ? "草稿" : "已发布"}</span></td>
      <td>${flow.version ? `v${flow.version}` : "—"}</td>
      <td><div class="row">${activeSpace() ? button("编辑","edit-flow",{id:flow.id,kind:"text"}) : ""}${button("事项","flow-runs",{id:flow.id,kind:"text"})}${button("导出模板","export-template",{id:flow.id,kind:"text"})}</div></td></tr>`;
  }).join("");
  return heading("流程", "", activeSpace() ? `<div class="row">${button("从模板创建","template-flow")}${button("导入模板","import-template")}${button("新建","new-flow",{kind:"primary",glyph:"plus"})}</div>` : "") +
    `<section class="panel member-list" role="region" aria-label="流程列表" tabindex="0"><table class="flow-table">
      <thead><tr><th scope="col">流程名称</th><th scope="col">流程负责人</th><th scope="col">最新版本</th>
      <th scope="col">版本状态</th><th scope="col">生效版本</th><th scope="col">操作</th></tr></thead>
      <tbody>${rows || '<tr><td colspan="6" class="muted">还没有流程</td></tr>'}</tbody>
    </table></section>`;
}

const schedulesPath = projectID => "/spaces/" + path(projectID) + "/schedules";
const notificationsPath = projectID => "/spaces/" + path(projectID) + "/notifications";

function notificationsPage() {
  const rows = state.notifications.map(item => `<li class="notification-row">
    <div><strong>${e(item.name)}</strong><span class="muted">第 ${e(item.attempt)} 次运行 · ${e(time(item.createdAt))}</span></div>
    <div class="row">${status(item.status)}${item.readAt ? "" : '<span class="unread-label">未读</span>'}
    ${button("查看任务","read-notification",{id:item.id,kind:"text"})}</div>
  </li>`).join("");
  return heading("通知") + `<section class="panel">${rows ? `<ul class="notification-list">${rows}</ul>` : empty("暂无运行通知")}</section>`;
}

function scheduleTime(value, timeZone) {
  if (!value) return "—";
  return new Intl.DateTimeFormat("zh-CN",{timeZone,dateStyle:"short",timeStyle:"short"}).format(new Date(value));
}

function schedulePanel() {
  const rows = state.schedules.map(schedule => `<tr>
    <th scope="row">${e(schedule.name)}</th><td>${e(schedule.flowName)} · v${e(schedule.version)}</td>
    <td>${schedule.disabled ? "—" : e(scheduleTime(schedule.nextAt,schedule.timeZone))}
      <div class="muted">${e(schedule.timeZone)}</div></td>
    <td>${schedule.lastError ? `<span class="muted">${e(schedule.lastError)}</span>` :
       schedule.lastAt ? e(scheduleTime(schedule.lastAt,schedule.timeZone)) : "—"}</td>
    <td><span class="status" data-status="${schedule.disabled ? "disabled" : "succeeded"}">${schedule.disabled ? "已停用" : "已启用"}</span></td>
    <td>${schedule.lastRunId && schedule.ownerId === state.user.id ? button("查看任务","view-run",{id:schedule.lastRunId,kind:"text"}) : ""}
      ${button(schedule.disabled ? "启用" : "停用","schedule-status",{id:schedule.id,kind:"text"})}</td>
  </tr>`).join("");
  return `<section class="panel member-list" role="region" aria-label="定时触发列表" tabindex="0">${rows ?
    `<table class="webhook-table"><thead><tr><th scope="col">名称</th><th scope="col">流程版本</th><th scope="col">下次执行</th>
    <th scope="col">上次执行</th><th scope="col">状态</th><th scope="col">操作</th></tr></thead><tbody>${rows}</tbody></table>` :
    empty("还没有定时触发")}</section>`;
}

function newSchedule() {
  const projectID = state.space.id;
  const releases = new Map(state.flows.filter(flow => flow.version > 0).map(flow => [flow.id + "-v" + flow.version,flow]));
  const options = opt("","请选择","") + [...releases].map(([id,flow]) => opt(id,flow.name + " · v" + flow.version)).join("");
  let fields = [];
  const item = dialog("新建定时触发",field("schedule-name","名称",{required:true,extra:'maxlength="100" autofocus'})
    + field("schedule-flow","流程版本",{options,required:true})
    + `<div class="schedule-form-grid">${field("schedule-repeat","频率",{options:opt("day","每天","day") + opt("week","每周") + opt("month","每月") + opt("custom","自定义")})}
      <div data-schedule-time>${field("schedule-time","执行时间",{type:"time",value:"09:00",required:true})}</div></div>
    <div data-schedule-week hidden>${field("schedule-week","星期",{options:[1,2,3,4,5,6,0].map((day,index) => opt(day,`星期${"一二三四五六日"[index]}`,"1")).join("")})}</div>
    <div data-schedule-month hidden>${field("schedule-month","每月第几天",{type:"number",value:"1",extra:'min="1" max="31" step="1"'})}</div>
    <div data-schedule-custom hidden>${field("schedule-cron","Cron 表达式",{extra:'maxlength="100"',help:"分 时 日 月 周，例如 30 9 * * 1 表示每周一 09:30。"})}</div>`
    + field("schedule-zone","时区",{value:"Asia/Shanghai",required:true,extra:'maxlength="100"'})
    + '<div data-schedule-input></div>',
  "创建",async form => {
    const data = new FormData(form);
    const releaseId = data.get("schedule-flow");
    const repeat = data.get("schedule-repeat");
    let cron = data.get("schedule-cron");
    if (repeat !== "custom") {
      const [hour,minute] = data.get("schedule-time").split(":").map(Number);
      cron = `${minute} ${hour} ${repeat === "month" ? data.get("schedule-month") : "*"} * ${repeat === "week" ? data.get("schedule-week") : "*"}`;
    }
    if (releases.get(releaseId)?.fields?.some(field => field.type === "document" && field.required)) {
      throw new Error("此流程须上传合同原件，请使用工作台或 Webhook 发起。");
    }
    const panel = form.querySelector("[data-schedule-input]");
    for (const row of panel.children) {
      const problem = fieldProblem(row);
      setFieldProblem(row,problem);
      if (problem) { row.querySelector("input,select").focus(); return false; }
    }
    const values = await readFields(panel,fields);
    if (!values) return false;
    const saved = await request(schedulesPath(projectID),"POST",{
      releaseId, cron, name:data.get("schedule-name"), timeZone:data.get("schedule-zone"), input:values.input,
    });
    if (state.space?.id === projectID && state.view === "webhooks") {
      state.schedules = [saved,...state.schedules];
      render();
      setNotice("定时触发已创建");
    }
  },{blockDismissWhileSubmitting:true});
  const form = item.querySelector("form");
  const update = () => {
    const repeat = form.elements["schedule-repeat"].value;
    for (const [part,visible] of Object.entries({time:repeat !== "custom",week:repeat === "week",month:repeat === "month",custom:repeat === "custom"})) {
      const container = form.querySelector(`[data-schedule-${part}]`);
      container.hidden = !visible;
      const control = container.querySelector("input,select");
      control.disabled = !visible;
      control.required = visible;
    }
  };
  update();
  form.addEventListener("change",event => {
    if (event.target.name === "schedule-repeat") update();
    if (event.target.name === "schedule-flow") {
      fields = (releases.get(event.target.value)?.fields || []).filter(field => field.type !== "document");
      form.querySelector("[data-schedule-input]").innerHTML = fields.map(field => formField(field)).join("");
    }
    if (event.target.type === "file") updateAttachment(event.target);
  });
  form.querySelector("[data-schedule-input]").addEventListener("click",event => {
    const button = event.target.closest(".remove-file");
    if (!button) return;
    const input = button.closest(".attachment-area").querySelector("input");
    input.value = "";
    updateAttachment(input);
    input.focus();
  });
}

async function changeScheduleStatus(id) {
  const schedule = state.schedules.find(item => item.id === id);
  const update = async () => {
    const base = schedulesPath(schedule.projectId);
    await request(base + "/" + path(id) + (schedule.disabled ? "/enable" : "/disable"),"POST",{});
    const schedules = await request(base);
    if (state.space?.id === schedule.projectId && state.view === "webhooks") {
      state.schedules = schedules;
      render();
      setNotice(schedule.disabled ? "定时触发已启用" : "定时触发已停用");
    }
  };
  if (schedule.disabled) return update();
  dialog("停用定时触发",`<p>「${e(schedule.name)}」将停止发起新任务。已发起的任务继续运行。</p>`,"停用",update,
    {blockDismissWhileSubmitting:true});
}

const webhooksPath = projectID => "/spaces/" + path(projectID) + "/webhooks";
const webhookCopy = (id,label) => `<button type="button" class="button text" data-copy="${id}">${label}</button>`;
const webhookKeyHint = hint => e(hint.replace("…","…".repeat(4)));
const webhookReadonly = 'readonly autocomplete="off" spellcheck="false"';
const webhookFieldTypes = {text:"文本",number:"数字",date:"日期",boolean:"是／否",enum:"选项",attachment:"文本附件",document:"合同原件"};
const webhookExamples = {text:"示例",number:0,date:"2026-01-31",boolean:false,attachment:{name:"sample.txt",text:"示例内容"},document:{name:"合同.pdf",base64:"<原件 Base64>"}};

function webhookPanel() {
  const rows = state.webhooks.map(hook => `<tr>
    <th scope="row">${e(hook.name)}</th><td>${e(hook.flowName)} · v${e(hook.version)}</td>
    <td>${hook.keyHint ? `<code>${webhookKeyHint(hook.keyHint)}</code>` : (hook.hasKey ? "旧密钥" : "已作废")}</td>
    <td><span class="status" data-status="${!hook.disabled && hook.hasKey ? "succeeded" : "disabled"}">${hook.disabled ? "已停用" : hook.hasKey ? "已启用" : "待生成密钥"}</span></td>
    <td><div class="row">${button("接入配置","webhook-address",{id:hook.id,kind:"text"})}
      ${hook.disabled ? "" : button(hook.hasKey ? "作废密钥" : "生成密钥",hook.hasKey ? "revoke-webhook-key" : "issue-webhook-key",{id:hook.id,kind:"text"})
        + button("停用","disable-webhook",{id:hook.id,kind:"text"})}</div></td>
  </tr>`).join("");
  return `<section class="panel member-list" role="region" aria-label="Webhook 列表" tabindex="0">
    ${rows ? `<table class="webhook-table"><thead><tr><th scope="col">名称</th><th scope="col">流程版本</th><th scope="col">密钥</th><th scope="col">状态</th><th scope="col">操作</th></tr></thead>
    <tbody>${rows}</tbody></table>` : empty("还没有 Webhook")}</section>`;
}

function webhooksPage() {
  const published = state.flows.some(flow => flow.version > 0);
  const tabs = [
    {id:"webhook",label:"Webhook",content:webhookPanel()},
    {id:"schedule",label:"定时触发",content:schedulePanel()},
  ];
  return heading("触发器") + `<section class="panel trigger-panels">
    <div class="content-tabs trigger-tabs" role="tablist" aria-label="触发方式">
      ${tabs.map(({id,label}) => `<button type="button" role="tab" id="trigger-tab-${id}" data-id="${id}"
        aria-selected="${state.triggerTab === id}" tabindex="${state.triggerTab === id ? 0 : -1}">${label}</button>`).join("")}
    </div>
    ${tabs.map(({id,label,content}) => `<section class="trigger-panel" role="tabpanel" aria-labelledby="trigger-tab-${id}"${state.triggerTab === id ? "" : " hidden"}>
      ${activeSpace() ? `<div class="resource-tools trigger-tools">
        ${published ? button(id === "webhook" ? "新建 Webhook" : "新建定时触发","new-" + id,{kind:"primary",glyph:"plus"}) :
          `<p class="muted">当前空间还没有已发布的流程。</p>${button("去发布流程","navigate",{id:"flows",kind:"primary"})}`}
      </div>` : ""}
      ${content}
    </section>`).join("")}
  </section>`;
}

function webhookAddress(id) {
  const endpoint = new URL("/api/work/v1/webhooks/" + path(id),location.origin).href;
  return `<div class="field"><label for="webhook-address">接入地址</label>
    <div class="webhook-address-row">
      <input id="webhook-address" value="${e(endpoint)}" ${webhookReadonly}>
      ${webhookCopy("webhook-address","复制地址")}
    </div>
  </div>`;
}

function bindWebhookDetails(item, token) {
  const showCopyFeedback = createToast(item);
  item.querySelectorAll("[data-copy]").forEach(button => button.addEventListener("click",async () => {
    const input = item.querySelector("#" + button.dataset.copy);
    let message = "已复制";
    try { await navigator.clipboard.writeText(input ? input.value : token); }
    catch {
      if (item.open) input?.select();
      message = input ? "已选中，请手动复制" : "复制失败，请允许剪贴板访问后重试。";
    }
    if (item.open) showCopyFeedback(message);
  }));
  item.querySelector("#webhook-address").focus();
}

function showIssuedWebhookKey(form, item, hook, token, title) {
  item.querySelector("#dialog-title").textContent = title;
  form.innerHTML = webhookAddress(hook.id) + `<div class="field">
      <span>密钥</span>
      <div class="row webhook-key-row">
        <code>${webhookKeyHint(hook.keyHint)}</code>
        ${webhookCopy("webhook-token","复制完整密钥")}
      </div>
    </div>
    <p class="webhook-key-note">完整密钥仅能在此处复制，请保存到发送方的凭据配置。</p>
    <div class="row end"><button class="button primary" type="button" data-done>完成</button></div>`;
  form.querySelector("[data-done]").addEventListener("click",() => item.close());
  bindWebhookDetails(item,token);
}

function openWebhookDetails(id) {
  const hook = state.webhooks.find(item => item.id === id);
  const item = dialog("接入配置",'<div class="webhook-contract" role="status">正在加载</div>',"完成",() => {});
  item.querySelector("[data-close]").remove();
  const body = item.querySelector(".webhook-contract");
  request(webhooksPath(hook.projectId) + "/" + path(id)).then(details => {
    if (!item.open) return;
    const fields = details.fields;
    const rows = fields.map(field => `<tr><th scope="row"><code>${e(field.key)}</code></th><td>${e(field.label)}</td>
      <td>${e(webhookFieldTypes[field.type])}${field.type === "enum" ? `<div class="muted">${e(field.options.join("、"))}</div>` : ""}</td>
      <td>${field.required ? "必填" : "选填"}</td></tr>`).join("");
    const input = Object.fromEntries(fields.map(field => [field.key,field.type === "enum" ? field.options[0] : webhookExamples[field.type]]));
    body.removeAttribute("role");
    const sample = JSON.stringify({input},null,2);
    body.innerHTML = `<div class="webhook-guide">
        <p>用 <code>POST</code> 发起 <strong>${e(details.flowName)} · v${e(details.version)}</strong>。</p>
        <p>请求头带 Bearer 密钥和 <code>Idempotency-Key</code>。</p>
        <p>同一批次重试时，沿用原编号。</p>
      </div>
      ${webhookAddress(id)}
      <h3>入参</h3>${rows ? `<table class="webhook-fields"><thead><tr><th scope="col">编码</th><th scope="col">字段</th>
        <th scope="col">类型</th><th scope="col">要求</th></tr></thead><tbody>${rows}</tbody></table>` : '<p class="muted">该流程无需填写入参。</p>'}
      <div class="field">
        <div class="webhook-example-head">
          <label for="webhook-example">请求示例</label>
          ${webhookCopy("webhook-example","复制请求示例")}
        </div>
        <textarea id="webhook-example" rows="5" ${webhookReadonly}>${e(sample)}</textarea>
      </div>`;
    bindWebhookDetails(item);
  }).catch(error => {
    body.textContent = error.message;
    body.setAttribute("role","alert");
  });
}

function changeWebhookKey(id, issue) {
  if (issue && !navigator.clipboard) {
    setNotice("","请通过 HTTPS 或本机地址打开工作台后生成密钥。");
    return;
  }
  const hook = state.webhooks.find(item => item.id === id);
  const title = issue ? "生成密钥" : "作废密钥";
  dialog(title,issue ? "<p>新密钥仅在生成后可复制。接入地址保持不变。</p>"
    : "<p>现有密钥会立即失效，已发起的任务会继续运行。重新生成密钥后，发送方需要更新凭据。</p>",title,async (form,item) => {
    const {token,...updated} = await request(webhooksPath(hook.projectId) + "/" + path(id) + "/key","POST",{
      action:issue ? "issue" : "revoke",revision:hook.keyRevision,
    });
    if (state.view === "webhooks" && state.space?.id === hook.projectId) {
      state.webhooks = state.webhooks.map(hook => hook.id === id ? updated : hook);
      render();
      item.addEventListener("close",() => {
        app.querySelector(`[data-action="webhook-address"][data-id="${CSS.escape(id)}"]`)?.focus();
      },{once:true});
      if (!issue) setNotice("密钥已作废");
    }
    if (issue) {
      showIssuedWebhookKey(form,item,updated,token,"密钥已生成");
      return false;
    }
  },{blockDismissWhileSubmitting:true});
}

function newWebhook() {
  if (!navigator.clipboard) {
    setNotice("","请通过 HTTPS 或本机地址打开工作台后新建 Webhook。");
    return;
  }
  const projectID = state.space.id;
  const options = opt("","请选择","") + state.flows.filter(flow => flow.version > 0)
    .map(flow => opt(flow.id + "-v" + flow.version,flow.name + " · v" + flow.version)).join("");
  dialog("新建 Webhook",field("webhook-name","名称",{required:true,extra:'maxlength="100" autofocus'})
    + field("webhook-flow","流程版本",{options,required:true,help:"发布新版本后，此 Webhook 仍使用所选版本。"}),
  "创建",async (form,item) => {
    const data = new FormData(form);
    const {token,...hook} = await request(webhooksPath(projectID),"POST",{
      name:data.get("webhook-name"),releaseId:data.get("webhook-flow"),
    });
    if (state.view === "webhooks" && state.space?.id === projectID) {
      state.webhooks = [hook,...state.webhooks];
      render();
      item.addEventListener("close",() => {
        app.querySelector('[data-action="new-webhook"]')?.focus();
      },{once:true});
    }
    showIssuedWebhookKey(form,item,hook,token,"Webhook 已创建");
    return false;
  },{blockDismissWhileSubmitting:true});
}

function disableWebhook(id) {
  const hook = state.webhooks.find(item => item.id === id);
  dialog("停用 Webhook",`<p>「${e(hook.name)}」的密钥将失效。已发起的任务会继续运行。</p>`,"停用",async () => {
    await request(webhooksPath(hook.projectId) + "/" + path(id) + "/disable","POST",{});
    if (state.view === "webhooks" && state.space?.id === hook.projectId) {
      hook.disabled = true;
      render();
      setNotice("Webhook 已停用");
    }
  });
}

function editorPage() {
  const draft = state.draft;
  return heading(draft.id ? draft.name : "新建流程", draft.version ? `已发布 v${draft.version} · 正在编辑草稿` : "草稿",
    `<div class="row">${button("返回","navigate",{id:"flows",kind:"ghost"})}${button("试跑","trial",{glyph:"play"})}${button("保存草稿","save-flow")}${button("发布","publish",{kind:"primary"})}</div>`) +
    `<div class="panel form-pad flow-settings">${field("flow-name","流程名称",{value:draft.name,required:true,extra:'maxlength="100"'})}
      ${draft.id ? `<div class="row flow-owner"><span>流程负责人</span><strong>${e(draft.ownerName || (draft.ownerId === state.user.id ? state.user.displayName : "待分配"))}</strong>
        ${managesSpace() && activeSpace() ? button("调整","edit-flow-owner",{kind:"text"}) : ""}${activeSpace() ? button("流程管理员","edit-flow-admins",{kind:"text"}) : ""}</div>` : ""}</div>
    <div class="pilltabs" aria-label="流程配置">${button("节点画布","tab",{id:"nodes",kind:"ghost",extra:`aria-pressed="${state.tab === "nodes"}"`})}${button("发起表单","tab",{id:"form",kind:"ghost",extra:`aria-pressed="${state.tab === "form"}"`})}</div>
    ${editorBody(draft,state.selected,state.tab,state.catalog)}`;
}

function openFlowEditor(draft, selected = draft.nodes?.[0]?.id || "") {
  state.draft = {...draft, fields:draft.fields || [], nodes:draft.nodes || []};
  savedDraftContent = draftContent(draft.id ? state.draft : blankFlow(draft.projectId));
  state.selected = selected;
  state.tab = "nodes";
  frame("editor");
  loadSubflowConfig().catch(error => setNotice("",error.message));
}

async function refreshNewFlowCatalog(projectID) {
  const catalog = await request("/spaces/" + path(projectID) + "/catalog");
  if (state.space?.id !== projectID || state.view !== "flows") return false;
  state.catalog = catalog;
  return true;
}

function chooseFlowTemplate() {
  const projectID = state.space.id;
  const options = Object.entries(flowTemplates).map(([id, template]) => opt(id,template.name)).join("");
  dialog("从模板创建",field("flow-template","流程模板",{
    options:opt("","请选择","") + options, required:true, extra:"autofocus",
  }),"创建草稿",async (form, item) => {
    const template = structuredClone(flowTemplates[form.elements["flow-template"].value]);
    if (!await refreshNewFlowCatalog(projectID)) return false;
    item.close();
    openFlowEditor({...blankFlow(projectID), ...template}, template.nodes.find(node => node.type === "approval").id);
    document.querySelector("#node-assignee")?.focus();
    return false;
  },{blockDismissWhileSubmitting:true});
}

function appsPage() {
  const rows = state.apps.map(item => `<li class="start-item"><span class="tile-icon">${icon("apps")}</span>
    <div><h3>${e(item.name)}</h3><p class="muted">${e(item.description || `${item.flows?.length || 0} 条流程`)}</p></div>
    ${button("编辑","edit-app",{id:item.id,kind:"text",glyph:"right"})}</li>`).join("");
  return heading("工作台", "", button("新建","new-app",{kind:"primary",glyph:"plus"})) +
    `<section class="panel">${rows ? `<ul class="start-list">${rows}</ul>` : empty("还没有工作台")}</section>`;
}

function resourcesPage() {
  return heading("流程资源", "", state.resourceKind ? button("返回流程", "return-editor") : "") +
    resourcePanels(state.resources,state.resourceTab);
}

function detailTabs(info, decisions) {
  const tabs = [
    {id:"application", label:"申请详情", content:info ? `<dl>${info}</dl>` : empty("暂无申请信息")},
    {id:"decisions", label:"审批记录", content:decisions ? `<ul class="events">${decisions}</ul>` : empty("暂无审批记录")},
  ];
  const active = tab => tab.id === state.runDetailTab;
  return `<section class="panel detail">
    <div class="content-tabs detail-tabs" role="tablist" aria-label="任务详情">
      ${tabs.map(tab => `<button type="button" role="tab" id="detail-tab-${tab.id}" data-tab="${tab.id}"
        aria-selected="${active(tab)}" tabindex="${active(tab) ? 0 : -1}">${tab.label}</button>`).join("")}
    </div>
    ${tabs.map(tab => `<div id="detail-tab-${tab.id}-panel" role="tabpanel" aria-labelledby="detail-tab-${tab.id}"
      ${active(tab) ? 'tabindex="0"' : "hidden"}>${tab.content}</div>`).join("")}
  </section>`;
}

function selectDetailTab(selected) {
  state.runDetailTab = selected.dataset.tab;
  for (const tab of selected.parentElement.querySelectorAll('[role="tab"]')) {
    const active = tab === selected;
    tab.setAttribute("aria-selected",String(active));
    tab.tabIndex = active ? 0 : -1;
    const panel = document.getElementById(tab.id + "-panel");
    panel.hidden = !active;
    if (active) panel.tabIndex = 0;
    else panel.removeAttribute("tabindex");
  }
  selected.focus({preventScroll:true});
}

function detailPage() {
  const run = state.run;
  const info = (run.fields || []).map(f => {
    const docs = (run.documents || []).filter(doc => doc.fieldKey === f.key);
    const links = docs.map(doc => `<li><a class="document-link" download href="/api/work/v1/runs/${path(run.id)}/documents/${path(doc.fieldKey)}?attempt=${doc.attempt}">${e(doc.name)}</a>
      <span class="muted"> · ${Math.max(1,Math.ceil(doc.size / 1024))} KB${doc.attempt === run.attempt ? "" : ` · 第 ${doc.attempt} 次提交`}</span></li>`).join("");
    return `<dt>${e(f.label)}</dt><dd>${links ? `<ul class="document-list">${links}</ul>` : e(run.input?.[f.key] ?? "—")}</dd>`;
  }).join("");
  const nodes = run.nodes || [];
  const selected = currentRunNode(nodes,state.runNode);
  const activeNode = !canStart() && selected ? {...selected,canDecide:false} : selected;
  const decisions = (run.decisions || []).map(item => `<li><div><strong>${item.action === "approve" ? "批准" : "退回"} · 第 ${e(item.attempt)} 次</strong>
    <p class="muted">${e(item.note || "")}${item.applied ? "" : " 正在同步决定"}</p></div><span class="muted">${e(time(item.createdAt))}</span></li>`).join("");
  const actions = (run.isOwner || run.canManage) && canStart() ? (run.status === "needs_input" ? button("补充材料","resubmit",{kind:"primary"}) :
    run.status === "failed" && run.canRetry ? button("重试","retry",{kind:"primary"}) :
    ["running","waiting","queued"].includes(run.status) ? button("取消任务","cancel",{kind:"secondary"}) : "") : "";
  const bench = state.apps.find(item => item.id === run.appId)?.name;
  const reassignment = canStart() && run.canManage && run.assignments?.some(item => item.nodeId === selected?.id) ? button("转派审批","reassign-run",{kind:"text"}) : "";
  const caption = run.version ? [bench || (run.webhookId ? "Webhook 发起" : run.scheduleId ? "定时发起" : ""),`流程版本 v${run.version}`,`第 ${run.attempt} 次运行`].filter(Boolean).join(" · ") : "试跑";
  return heading(run.name, caption,`<div class="row">${status(run.status)}${actions}${button("返回","back-run")}</div>`)
    + (run.launchError ? `<p class="notice error">${e(run.launchError)}</p>` : "") +
    `<section class="panel run-flow">${panelHead("流程进度",reassignment)}${runGraph(nodes,activeNode)}</section>
    ${businessResults(run,state.results)}
    ${detailTabs(info,decisions)}`;
}

function loadVisibleResults() {
  for (const row of app.querySelectorAll(".result-item")) {
    if (!row.closest(".result-history:not([open])")) loadResult(row.dataset.result);
  }
}

async function loadResult(url) {
  const view = state.results;
  if (!view || view.cache.has(url)) return;
  const body = () => state.results === view ? app.querySelector(`[data-result="${CSS.escape(url)}"] > .result-body`) : null;
  view.cache.set(url,{loading:true});
  const loading = body();
  if (loading) loading.innerHTML = resultBody(view.cache.get(url),url,[]);
  try {
    view.cache.set(url,{data:await request(url)});
  } catch {
    view.cache.set(url,{error:true});
  }
  const target = body();
  if (target) target.innerHTML = resultBody(view.cache.get(url),url,state.run.fields || []);
}

app.addEventListener("toggle",event => {
  const details = event.target;
  if (details.id !== "result-history" || state.view !== "detail" || !details.isConnected) return;
  state.results.historyOpen = details.open;
  if (details.open) loadVisibleResults();
},true);

function dialog(title, markup, submitLabel, onSubmit, {resourceForm = false, blockDismissWhileSubmitting = false} = {}) {
  const previous = document.activeElement;
  const item = document.createElement("dialog");
  item.className = resourceForm ? "dialog resource-dialog" : "dialog";
  item.setAttribute("aria-labelledby","dialog-title");
  item.innerHTML = `<div class="panel-head"><h2 id="dialog-title">${e(title)}</h2><button type="button" class="button ghost" aria-label="关闭">${icon("close")}</button></div>
    <form method="post">${resourceForm ? '<div class="dialog-fields">' : ""}<div class="dialog-error" role="alert"></div>${markup}${resourceForm ? "</div>" : ""}<div class="row end"><button type="button" class="button secondary" data-close>取消</button><button class="button primary" type="submit">${e(submitLabel)}</button></div></form>`;
  document.body.append(item);
  const form = item.querySelector("form");
  const submit = form.querySelector('[type="submit"]');
  const closeButtons = item.querySelectorAll('button[type="button"][aria-label="关闭"], [data-close]');
  closeButtons.forEach(button => button.addEventListener("click",() => item.close()));
  if (blockDismissWhileSubmitting) item.addEventListener("cancel",event => {
    if (submit.disabled) event.preventDefault();
  });
  item.addEventListener("close",() => {
    item.remove();
    if (previous?.isConnected) previous.focus();
    else if (resourceForm) document.querySelector('.resource-tabs [aria-selected="true"]')?.focus();
  });
  form.addEventListener("submit", async event => {
    event.preventDefault();
    submit.disabled = true;
    if (blockDismissWhileSubmitting) closeButtons.forEach(button => { button.disabled = true; });
    form.querySelector(".dialog-error").textContent = "";
    try {
      if ((await onSubmit(form, item)) !== false) item.close();
    } catch (error) {
      const spot = form.querySelector(".dialog-error");
      spot.className = "dialog-error notice error";
      spot.textContent = error.message;
    } finally {
      submit.disabled = false;
      if (blockDismissWhileSubmitting) closeButtons.forEach(button => { button.disabled = false; });
    }
  });
  item.showModal();
  return item;
}

async function loadSpace(id) {
  const space = state.spaces.find(item => item.id === id) || state.spaces[0] || null;
  const q = "?projectId=" + path(space?.id || "");
  const emptyCatalog = {members:[],agents:[],connections:[]};
  const [apps, runs, flows, catalog, notifications] = space ? await Promise.all([
    request("/apps" + q), request("/runs" + q), space.design ? request("/flows" + q) : [],
    space.design ? request("/spaces/" + path(space.id) + "/catalog") : emptyCatalog,
    request(notificationsPath(space.id)),
  ]) : [[],[],[],emptyCatalog,[]];
  state.space = space;
  state.appId = "";
  state.runFlowId = "";
  state.historyComplete = false;
  state.historyLoaded = false;
  state.webhooks = [];
  state.schedules = [];
  state.triggerTab = "webhook";
  state.resourceKind = "";
  state.resources = null;
  state.draft = null;
  state.submission = null;
  state.run = null;
  state.results = null;
  state.query = "";
  if (space) {
    localStorage.setItem(spaceKey,space.id);
    localStorage.removeItem(oldSpaceKey);
  }
  state.apps = apps ?? [];
  state.runs = runs ?? [];
  state.flows = flows ?? [];
  state.catalog = catalog;
  state.notifications = notifications;
}

async function login() {
  try {
    state.user = await request("/session");
  } catch (error) {
    if (error.status !== 401) throw error;
    state.user = null;
    state.setup = await request("/api/auth/setup");
    frame("login");
    return;
  }
  state.view = "home";
  state.spaces = await request("/spaces");
  const link = new URLSearchParams(location.search);
  const linkedSpace = link.get("space");
  const selectedSpace = state.spaces.some(item => item.id === linkedSpace) ? linkedSpace : null;
  await loadSpace(selectedSpace || localStorage.getItem(spaceKey) || localStorage.getItem(oldSpaceKey));
  frame("home");
  if (link.get("task")) {
    try { await showRun(link.get("task"),"home"); }
    catch (error) { setNotice("",error.message); }
  }
}

let sessionRefresh;
function refreshSession() {
  const current = state.user;
  if (!current || sessionRefresh) return sessionRefresh;
  sessionRefresh = (async () => {
    try {
      const [next, spaces] = await Promise.all([request("/session"),request("/spaces")]);
      if (state.user !== current) return;
      const platformChanged = next.platformAdmin !== current.platformAdmin || next.superAdmin !== current.superAdmin ||
        next.canCreateSpace !== current.canCreateSpace;
      const spacesChanged = JSON.stringify(spaces) !== JSON.stringify(state.spaces);
      if (!platformChanged && !spacesChanged) return;
      const currentSpace = state.space;
      const visibleSpace = spaces.find(space => space.id === currentSpace?.id);
      const scopeChanged = currentSpace && (!visibleSpace || currentSpace.manage !== visibleSpace.manage ||
        currentSpace.design !== visibleSpace.design || currentSpace.role !== visibleSpace.role || currentSpace.state !== visibleSpace.state);
      state.user = next;
      state.spaces = spaces;
      if (!next.platformAdmin) {
        state.platformUsers = [];
        state.platformSpaces = [];
        state.platformResources = null;
        if (state.view.startsWith("platform-")) {
          state.audit = [];
          if (!visibleSpace || scopeChanged) await leaveRevokedScope(visibleSpace);
          else {
            document.querySelector("dialog[open]")?.close();
            frame("home");
          }
          return;
        }
      }
      if (scopeChanged) {
        const inEditor = state.view === "editor" && state.draft && visibleSpace?.design && visibleSpace.state === "active";
        if (inEditor) {
          const draft = state.draft;
          const allowed = !draft.id || (await request("/flows?projectId=" + path(visibleSpace.id))).some(flow => flow.id === draft.id);
          if (state.draft !== draft || state.view !== "editor") return;
          if (allowed) {
            state.space = visibleSpace;
          } else {
            await leaveRevokedScope(visibleSpace);
            return;
          }
        } else {
          await leaveRevokedScope(visibleSpace);
          return;
        }
      } else if (visibleSpace) state.space = visibleSpace;
      const navigation = app.querySelector(".sidebar");
      if (navigation) navigation.outerHTML = sidebar();
      const picker = app.querySelector("#space");
      if (picker && document.activeElement !== picker) picker.replaceWith(
        document.createRange().createContextualFragment(topbar()).querySelector("#space"));
    } catch (error) {
      if (error.status === 401 && state.user === current && !hasUnsavedDraft()) await login();
    }
  })().catch(() => {}).finally(() => { sessionRefresh = null; });
  return sessionRefresh;
}

async function leaveRevokedScope(space) {
  document.querySelector("dialog[open]")?.close();
  state.space = null;
  Object.assign(state,{draft:null,run:null,results:null,submission:null,runs:[],apps:[],flows:[],members:[],audit:[]});
  frame("home");
  await loadSpace(space?.id);
  if (state.view === "home") render();
}

window.addEventListener("work:forbidden",refreshSession);
document.addEventListener("visibilitychange",() => { if (!document.hidden) refreshSession(); });
setInterval(() => { if (!document.hidden) refreshSession(); },5000);

async function refreshLists() {
  if (!state.space) return;
  state.runs = await request("/runs" + spaceParams());
  state.apps = (await request("/apps" + spaceParams())) ?? [];
  if (state.appId && !currentApp()) state.appId = "";
  if (canDesign()) state.flows = (await request("/flows" + spaceParams())) ?? [];
}

async function showRun(id, source = state.view, submission = null) {
  const run = await request("/runs/" + path(id));
  if (submission && (state.view !== "submission" || state.submission !== submission)) return;
  if (source !== "detail") state.runBack = source;
  if (source !== "detail" || state.run?.id !== run.id) state.runDetailTab = "application";
  if (state.run?.id !== run.id || state.run?.attempt !== run.attempt) state.runNode = "";
  state.run = run;
  state.submission = null;
  state.view = "detail";
  render();
  if (submission) document.querySelector("#content")?.focus();
}

function drawConnections() {
  if (state.draft && state.view === "editor") connectCanvas(document.getElementById("flow-canvas"),state.draft);
  if (state.run && state.view === "detail") connectCanvas(document.getElementById("run-canvas"),state.run,true);
}
window.addEventListener("resize",drawConnections);

function frame(view) {
  if (view === "editor") window.addEventListener("beforeunload",warnUnsavedDraft);
  else window.removeEventListener("beforeunload",warnUnsavedDraft);
  state.view = view;
  state.query = "";
  state.error = "";
  render();
  document.querySelector("#content")?.focus();
}

async function saveDraft() {
  const saved = await request("/flows","POST",state.draft);
  const ownerName = state.draft.ownerName;
  state.draft = { ...saved, ownerName, fields:saved.fields || [], nodes:saved.nodes || [] };
  savedDraftContent = draftContent(state.draft);
  return saved;
}

async function withEditorOperation(operation) {
  if (editorBusy) return;
  editorBusy = true;
  const content = app.querySelector("#content");
  const opener = document.activeElement;
  app.inert = true;
  try {
    return await operation();
  } finally {
    app.inert = false;
    editorBusy = false;
    if (content?.isConnected) opener?.focus({preventScroll:true});
    else app.querySelector("#content")?.focus({preventScroll:true});
  }
}

function saveBeforeLeaving(next) {
  if (state.view !== "editor") return next();
  return withEditorOperation(async () => {
    if (hasUnsavedDraft()) {
      try {
        await saveDraft();
      } catch (error) {
        throw new Error(`草稿未保存。当前改动已保留。${error.message}`);
      }
    }
    return next();
  });
}

function appDialog(existing = {}) {
  const choices = {...columnNames};
  for (const flow of state.flows.filter(item => item.version)) {
    for (const field of flow.fields || []) if (field.type !== "attachment" && field.type !== "document") choices["field:" + field.key] = field.label;
  }
  dialog(existing.id ? "编辑工作台" : "新建工作台",
    field("app-name","工作台名称",{value:existing.name,required:true}) +
    field("app-description","说明",{value:existing.description, extra:'maxlength="200"'}) +
    `<fieldset><legend>可发起的流程</legend>${state.flows.filter(f => f.version).map(x => `<label class="check"><input type="checkbox" name="flow" value="${e(x.id)}" ${existing.flows?.includes(x.id) ? "checked" : ""}>${e(x.name)}</label>`).join("") || '<p class="muted">先发布流程。</p>'}</fieldset>
    <fieldset><legend>任务列表附加列</legend>${Object.entries(choices).map(([id,name]) => `<label class="check"><input type="checkbox" name="column" value="${e(id)}" ${(existing.columns ?? ["updatedAt"]).includes(id) ? "checked" : ""}>${e(name)}</label>`).join("")}</fieldset>`,
    "保存", async form => {
      const data = new FormData(form);
      await request("/apps","POST",{ id:existing.id || "", projectId:state.space.id, name:data.get("app-name"), description:data.get("app-description"), flows:data.getAll("flow"), columns:data.getAll("column") });
      await refreshLists();
      render();
      setNotice("工作台已保存");
    });
}

function openSubmission(view) {
  state.submission = {...view, from:state.view, keys:new Map()};
  frame("submission");
}

async function submitWorkflow(view, release, values) {
  if (!view.accepted) {
    if (!view.keys.has(release.id)) view.keys.set(release.id,crypto.randomUUID());
    const result = await view.send(release,values,view.keys.get(release.id));
    view.accepted = result.id;
  }
  try {
    await showRun(view.accepted,view.from,view);
  } catch {
    throw new Error("任务已提交，详情暂时无法打开。请重试查看任务。");
  }
}

async function startSubmission(appId) {
  const active = appId || state.appId;
  if (!active) throw new Error("请先选择可发起任务的工作台");
  const spaceId = state.space.id;
  const selected = await request("/apps/" + path(active) + "/workflows");
  if (spaceId !== state.space?.id) return;
  const releases = selected.workflows || [];
  if (!releases.length) throw new Error("该工作台暂无可发起的流程");
  const first = releases[0];
  openSubmission({
    title:"发起任务", submitLabel:"提交",
    caption:releases.length === 1 ? `${first.name} · v${first.version}` : selected.app.name,
    releases,
    send:(release,{input},key) => request("/runs","POST",{appId:selected.app.id, releaseId:release.id, input},key),
  });
}

const resourcePath = () => state.space ? "/spaces/" + path(state.space.id) : "";
const resourceScope = () => state.resourceKind && state.draft?.id ? "?flowId=" + path(state.draft.id) : "";
async function refreshResources(base) {
  const scope = resourceScope();
  const [resources,catalog] = await Promise.all([request(base + "/resources" + scope),request(base + "/catalog" + scope)]);
  if (base !== resourcePath() || scope !== resourceScope()) return false;
  state.resources = resources;
  state.catalog = catalog;
  return true;
}

async function openResources(kind = "") {
  state.resourceKind = state.view === "editor" && kind ? kind : "";
  if (!await refreshResources(resourcePath())) return;
  state.resourceTab = kind || "agent";
  frame("resources");
}

async function openPlatformResources() {
  state.platformResources = await request("/platform/resources");
  state.resourceTab = "agent";
  frame("platform-resources");
}

function platformResourceDialog(kind, existing = {}) {
  const agent = kind === "agent";
  const config = {...(agent ? existing.agent : existing.connection),kind,name:existing.name};
  const item = dialog((existing.id ? "编辑 " : "注册 ") + resourceKinds[kind],
    (agent ? agentFields(config,state.platformResources.executors) : connectionFields(config)) +
      scopeFields(existing,state.spaces) + parameterFields(existing.defaults),
    "保存",async form => {
      const formData = new FormData(form);
      if (formData.get("scope") === "selected" && !formData.getAll("projects").length) {
        form.querySelector('[name="projects"]')?.focus();
        throw new Error("至少选择一个空间");
      }
      const next = {
        id:existing.id || "", kind, name:formData.get("name"), revision:existing.revision || 0,
        disabled:existing.disabled || false, scope:formData.get("scope"), projects:formData.getAll("projects"),
        defaults:readPlatformParameters(form),
      };
      if (agent) next.agent = Object.fromEntries(["executorId","model","prompt"].map(key => [key,formData.get(key)]));
      else next.connection = Object.fromEntries(["endpoint","method","operation","model","secretEnv","statusEndpoint"]
        .filter(key => formData.has(key)).map(key => [key,formData.get(key)]));
      await request("/platform/resources","POST",next);
      state.platformResources = await request("/platform/resources");
      render();
      setNotice("共享资源已保存");
    },{resourceForm:true});
  const form = item.querySelector("form");
  if (!agent) showConnectionFields(form);
  bindPlatformResourceForm(form);
}

function managedResource(id) {
  return [...state.resources.agents,...state.resources.connections].find(item => item.id === id);
}

function selectAddedResource(item, confirmation) {
  const node = state.resourceKind && state.draft?.nodes.find(node => node.id === state.selected);
  if (node?.type !== item.kind) return false;
  node.config = item.id;
  frame("editor");
  confirmation.addEventListener("close",() => document.querySelector("#node-config")?.focus(),{once:true});
  return true;
}

async function changeWorkspaceResource(base, payload) {
  await request(base + "/resources/shared","POST",payload);
  return refreshResources(base);
}

function addSharedResource(kind) {
  const available = state.resources.sharedAvailable.filter(item => item.kind === kind);
  const base = resourcePath();
  const confirmation = dialog("添加共享资源",
    field("shared-choice","资源",{required:true,options:opt("","选择资源","") + available.map(item => opt(item.id,item.name,"")).join("")}),
    "启用",async form => {
      const id = form.elements["shared-choice"].value;
      if (!await changeWorkspaceResource(base,{id,action:"enable"})) return;
      if (!selectAddedResource({id,kind},confirmation)) render();
      setNotice("共享资源已启用");
    });
}

function configureSharedResource(id) {
  const resource = managedResource(id);
  if (!resource) return;
  const base = resourcePath();
  const confirmation = dialog("设置参数",overrideFields(resource),"保存",async form => {
    const overrides = readOverrides(form,resource.defaults);
    if (await changeWorkspaceResource(base,{id,action:"configure",revision:resource.revision,overrides})) {
      render();
      setNotice("空间参数已保存");
    }
  },{resourceForm:true});
  bindOverrides(confirmation.querySelector("form"));
}

function toggleSharedResource(id, enabled) {
  const resource = managedResource(id);
  if (!resource) return;
  const base = resourcePath();
  const apply = async () => {
    if (await changeWorkspaceResource(base,{id,action:enabled ? "enable" : "disable"})) {
      render();
      setNotice(enabled ? "共享资源已启用" : "共享资源已停用");
    }
  };
  if (enabled) return apply();
  dialog("停用共享资源",`<p>停用「${e(resource.name)}」后，本空间的新任务将无法使用它。</p>`,"停用",apply);
}

function togglePlatformResource(id) {
  const resource = state.platformResources.items.find(item => item.id === id);
  if (!resource) return;
  const action = resource.disabled ? "恢复" : "停用";
  dialog(action + "共享资源",`<p>${action}「${e(resource.name)}」？该操作适用于所有已授权空间。</p>`,action,async () => {
    await request("/platform/resources/status","POST",{id,revision:resource.revision,disabled:!resource.disabled});
    state.platformResources = await request("/platform/resources");
    render();
    setNotice("共享资源已" + action);
  });
}

function resourceDialog(type, existing = {}) {
  const agent = type === "agents";
  const title = (existing.id ? "编辑 " : "注册 ") + resourceKinds[agent ? "agent" : existing.kind];
  const base = resourcePath();
  const item = dialog(title, agent ? agentFields(existing,state.resources.executors) : connectionFields(existing,state.user.platformAdmin),
    "保存", async form => {
      const saved = await request(base + "/resources/" + type + resourceScope(),"POST",{ ...Object.fromEntries(new FormData(form)), id:existing.id || "" });
      if (!await refreshResources(base)) return;
      if (selectAddedResource(saved,item)) {
        setNotice("资源已保存，并选入当前节点");
      } else {
        render();
        setNotice("资源已保存");
      }
    });
  if (!agent) showConnectionFields(item.querySelector("form"));
}

function resourceLifecycle(type, id, action) {
  const items = type === "agent" ? state.resources.agents : state.resources.connections;
  const item = items.find(resource => resource.id === id);
  if (!item) return;
  const deleting = action === "delete";
  const label = deleting ? "删除" : "作废";
  const base = resourcePath();
  const description = deleting ? "资源将从当前空间的流程资源列表移除。" :
    "资源将停止用于新任务。已发起的任务可以继续处理。";
  const confirmation = dialog(label + "资源", `<p>${label}「${e(item.name)}」？${description}</p>`, label, async () => {
    await request(base + "/resources/lifecycle" + resourceScope(),"POST",{type,id,action});
    if (!await refreshResources(base)) return;
    render();
    confirmation.addEventListener("close",() => {
      const tab = document.querySelector('.resource-tabs [aria-selected="true"]');
      if (tab) selectContentTab(tab);
    },{once:true});
    setNotice("资源已" + label);
  });
  confirmation.querySelector("[data-close]").focus();
}

function activateResourceTab(tab) {
  state.resourceTab = tab.dataset.kind;
  selectContentTab(tab);
}

function activateTriggerTab(tab) {
  state.triggerTab = tab.dataset.id;
  selectContentTab(tab);
}

function stepDecision(action, nodeId) {
  const run = state.run;
  const node = run.nodes.find(item => item.id === nodeId);
  dialog(action === "approve" ? "批准任务" : "退回任务",
    field("decision-note",action === "return" ? "退回原因" : "审批意见",{type:"textarea",required:action === "return",extra:'maxlength="1000"'}),
    action === "approve" ? "批准" : "退回", async form => {
      await request("/runs/" + path(run.id) + "/decision","POST",{
        nodeId, action, note:new FormData(form).get("decision-note"), attempt:run.attempt, nodeAttempt:node.attempt,
      });
      await showRun(run.id);
      setNotice(action === "approve" ? "已记录批准决定" : "已记录退回原因");
    });
}

async function refreshGovernanceSpaces(source) {
  state.spaces = await request("/spaces");
  const current = state.spaces.find(item => item.id === state.space?.id);
  if (current) state.space = current;
  else await loadSpace(state.spaces[0]?.id);
  if (source === "platform") {
    state.platformSpaces = await request("/platform/spaces");
    frame("platform-spaces");
  } else {
    frame(current && current.manage ? "space-settings" : "home");
  }
}

const actions = {
  ...governanceActions({state,dialog,render,notice:setNotice,refreshSpaces:refreshGovernanceSpaces,login,saveDraft}),
  "older-platform-audit": async id => {
    state.audit = await request("/platform/audit?before=" + path(id));
    render();
  },
  "older-space-audit": async id => {
    state.audit = await request("/spaces/" + path(state.space.id) + "/audit?before=" + path(id));
    render();
  },
  "toggle-login": () => { frame(state.view === "register" ? "login" : "register"); },
  "toggle-theme": () => {
    const theme = themeMeta.content === "dark" ? "light" : "dark";
    applyTheme(theme);
    try { localStorage.setItem(themeKey,theme); } catch { /* This page still uses the chosen theme. */ }
  },
  logout: () => saveBeforeLeaving(async () => { await request("/api/auth/logout","POST",{}); await login(); }),
  navigate: id => saveBeforeLeaving(async () => {
    if (id === "resources") return openResources();
    if (id === "platform-resources") return openPlatformResources();
    if (id === "platform-users") state.platformUsers = await request("/platform/users");
    if (id === "platform-spaces") state.platformSpaces = await request("/platform/spaces");
    if (id === "platform-audit") state.audit = await request("/platform/audit");
    if (id === "members" && !managesSpace()) return;
    if (id === "members") state.members = await request("/spaces/" + path(state.space.id) + "/members");
    if (id === "space-settings") [state.members,state.approvals] = await Promise.all([
      request("/spaces/" + path(state.space.id) + "/members"),request("/spaces/" + path(state.space.id) + "/approvals"),
    ]);
    if (id === "outbound") {
      if (!managesSpace()) return;
      state.outbound = await request("/spaces/" + path(state.space.id) + "/outbound");
    }
    if (id === "space-audit") state.audit = await request("/spaces/" + path(state.space.id) + "/audit");
    if (id === "webhooks") {
      const projectID = state.space.id;
      const target = state.view;
      const [hooks,schedules,flows] = await Promise.all([
        request(webhooksPath(projectID)),request(schedulesPath(projectID)),request("/flows" + spaceParams()),
      ]);
      if (state.space?.id !== projectID || state.view !== target) return;
      state.webhooks = hooks;
      state.schedules = schedules;
      state.flows = flows ?? [];
    }
    if (id === "notifications" && state.space) {
      const projectID = state.space.id;
      const list = await request(notificationsPath(projectID));
      if (state.space?.id !== projectID) return;
      state.notifications = list;
    }
    if (id === "runs") {
      state.runFlowId = "";
      state.historyComplete = false;
      state.historyLoaded = false;
    }
    if (id === "flows") state.flows = (await request("/flows" + spaceParams())) ?? [];
    if (["home","inbox","runs"].includes(id) && state.space) state.runs = await request(runsPath("",id));
    frame(id);
  }),
  "switch-app": async id => {
    if (state.appId === id) return;
    state.appId = id;
    if (state.view === "runs") {
      state.historyComplete = false;
      state.historyLoaded = false;
      state.runs = await request(runsPath());
    }
    state.query = "";
    render();
    const selected = document.querySelector('.workbench-tabs [aria-selected="true"]');
    selected?.focus({preventScroll:true});
    selected?.scrollIntoView({block:"nearest",inline:"nearest",container:"nearest"});
  },
  "node-resources": kind => saveBeforeLeaving(async () => {
    if (!state.draft?.id) await saveDraft();
    await openResources(kind);
  }),
  "join-space": async () => {
    const available = await request("/spaces/joinable");
    if (available.length === 0) {
      setNotice("","暂无开放空间，请联系空间管理员。");
      return;
    }
    dialog("加入空间",field("join-space-id","空间",{required:true,options:available.map(space => opt(space.id,space.name)).join("")}),
      "加入",async form => {
        const id = form.elements["join-space-id"].value;
        await request("/spaces/" + path(id) + "/join","POST",{});
        state.spaces = await request("/spaces");
        await loadSpace(id);
        frame("home");
        setNotice("已加入空间");
      },{blockDismissWhileSubmitting:true});
  },
  "enter-space": id => saveBeforeLeaving(async () => {
    await loadSpace(id);
    frame("home");
    await actions.navigate("space-settings");
  }),
  "flow-runs": async id => {
    const list = await request("/runs" + spaceParams() + "&flowId=" + path(id));
    state.appId = "";
    state.runFlowId = id;
    state.historyComplete = false;
    state.historyLoaded = false;
    state.runs = list;
    frame("runs");
  },
  "older-runs": async () => {
    const list = state.runs;
    const last = list.at(-1);
    if (!last || state.view !== "runs") return;
    const query = runsPath(last.id);
    const earlier = await request(query);
    if (state.view !== "runs" || query !== runsPath(last.id)) return;
    state.historyLoaded = true;
    state.historyComplete = earlier.length < 200;
    const seen = new Set(state.runs.map(run => run.id));
    state.runs = [...state.runs,...earlier.filter(run => !seen.has(run.id))];
    render();
  },
  "reassign-run": async () => {
    const run = state.run;
    const item = run.assignments?.find(row => row.nodeId === currentRunNode(run.nodes,state.runNode)?.id);
    if (!item) return;
    const catalog = await request(resourcePath() + "/catalog");
    if (state.run !== run) return;
    const people = catalog.members.filter(user => user.id !== item.assigneeId && user.id !== run.ownerId);
    dialog("转派审批",field("userId","新审批人",{required:true,options:opt("","请选择") +
      people.map(user => opt(user.id,user.name)).join("")}) +
      field("reason","转派原因",{required:true,extra:'maxlength="100"'}),"转派",async form => {
      const data = new FormData(form);
      await request("/runs/" + path(run.id) + "/assignment","POST",{...item,userId:Number(data.get("userId")),reason:data.get("reason")});
      await showRun(run.id,"detail");
      setNotice("已转派审批");
    },{blockDismissWhileSubmitting:true});
  },
  "return-editor": () => frame("editor"),
  "platform-new": kind => platformResourceDialog(kind),
  "platform-edit": id => {
    const resource = state.platformResources.items.find(item => item.id === id);
    if (resource) platformResourceDialog(resource.kind,resource);
  },
  "platform-toggle": togglePlatformResource,
  "shared-add": addSharedResource,
  "shared-configure": configureSharedResource,
  "shared-enable": id => toggleSharedResource(id,true),
  "shared-disable": id => toggleSharedResource(id,false),
  "new-agent": () => resourceDialog("agents"),
  "edit-agent": id => resourceDialog("agents",state.resources.agents.find(item => item.id === id)),
  "new-connection": kind => resourceDialog("connections",{kind}),
  "edit-connection": id => resourceDialog("connections",state.resources.connections.find(item => item.id === id)),
  "void-agent": id => resourceLifecycle("agent",id,"void"),
  "delete-agent": id => resourceLifecycle("agent",id,"delete"),
  "void-connection": id => resourceLifecycle("connection",id,"void"),
  "delete-connection": id => resourceLifecycle("connection",id,"delete"),
  "select-run-node": id => {
    const scroll = document.getElementById("run-canvas")?.scrollLeft;
    state.runNode = id;
    render();
    const canvas = document.getElementById("run-canvas");
    if (canvas) canvas.scrollLeft = scroll;
    canvas?.querySelector('[aria-pressed="true"]')?.focus({preventScroll:true});
  },
  "back-run": () => {
    if (state.runBack === "editor" && state.draft) return frame("editor");
    if (state.runBack === "runs") return frame("runs");
    return actions.navigate(["home","runs","inbox","notifications","webhooks"].includes(state.runBack) ? state.runBack : (state.run.isOwner ? "runs" : "inbox"));
  },
  "new-space": () => dialog("新建工作空间",field("new-space-name","空间名称",{required:true}),"创建",form => saveBeforeLeaving(async () => {
    const source = state.view;
    const space = await request("/spaces","POST",{name:new FormData(form).get("new-space-name")});
    state.spaces = await request("/spaces");
    await loadSpace(space.id);
    if (source === "platform-spaces") await refreshGovernanceSpaces("platform");
    else frame("home");
  }),{blockDismissWhileSubmitting:true}),
  "new-flow": async () => {
    const projectID = state.space.id;
    if (await refreshNewFlowCatalog(projectID)) openFlowEditor(blankFlow(projectID));
  },
  "template-flow": chooseFlowTemplate,
  ...workflowExtraActions({state,dialog,render,notice:setNotice,openFlowEditor,refreshNewFlowCatalog}),
  "new-schedule": newSchedule,
  "schedule-status": changeScheduleStatus,
  "read-notification": async id => {
    const projectID = state.space.id;
    const notice = state.notifications.find(item => String(item.id) === id);
    if (!notice) return;
    if (!notice.readAt) await request(notificationsPath(projectID) + "/" + path(id) + "/read","POST",{});
    if (state.space?.id !== projectID) return;
    notice.readAt ||= new Date().toISOString();
    await showRun(notice.runId,"notifications");
  },
  "new-webhook": newWebhook,
  "disable-webhook": disableWebhook,
  "webhook-address": openWebhookDetails,
  "revoke-webhook-key": id => changeWebhookKey(id,false),
  "issue-webhook-key": id => changeWebhookKey(id,true),
  "edit-flow": async id => {
    const base = resourcePath();
    const flow = state.flows.find(item => item.id === id);
    if (!flow) return;
    const catalog = await request(base + "/catalog?flowId=" + path(id));
    if (base !== resourcePath() || state.view !== "flows") return;
    state.catalog = catalog;
    openFlowEditor(structuredClone(flow));
  },
  "save-flow": () => withEditorOperation(async () => { await saveDraft(); await refreshLists(); render(); setNotice("草稿已保存"); }),
  publish: () => withEditorOperation(async () => {
    const saved = await saveDraft();
    const release = await request("/flows/" + path(saved.id) + "/publish","POST",{revision:saved.revision});
    state.draft.version = release.number;
    await refreshLists();
    render(); setNotice(`已发布 v${release.number}`);
  }),
  trial: () => withEditorOperation(async () => {
    const saved = await saveDraft();
    openSubmission({
      title:"试跑草稿", caption:saved.name, submitLabel:"开始试跑", releases:[saved],
      send:(_,{input},key) => request("/flows/" + path(saved.id) + "/test","POST",{input},key),
    });
  }),
  tab: id => { state.tab = id; render(); },
  "add-field": () => {
    let n = state.draft.fields.length + 1;
    while (state.draft.fields.some(item => item.key === "field_" + n)) n++;
    state.draft.fields.push({key:"field_" + n, label:"新字段", type:"text", required:true});
    render(); document.querySelector(`#field-label-${state.draft.fields.length - 1}`)?.select();
  },
  "remove-field": id => { state.draft.fields.splice(Number(id),1); render(); },
  "add-node": id => { if (!types[id]) return; state.selected = addNode(state.draft,id); render(); document.querySelector("#node-name")?.select(); },
  "select-node": async id => {
    state.selected = id;
    render();
    requestAnimationFrame(() => document.querySelector(".node[aria-pressed=true]")?.focus());
    await loadSubflowConfig();
  },
  "add-output": () => {
    const node = state.draft.nodes.find(item => item.id === state.selected);
    node.outputs ||= {};
    let number = 1;
    while (Object.hasOwn(node.outputs,"out_" + number)) number++;
    node.outputs["out_" + number] = "";
    render();
  },
  "remove-output": key => {
    const node = state.draft.nodes.find(item => item.id === state.selected);
    delete node.outputs[key];
    render();
  },
  "remove-node": () => {
    state.draft.nodes = state.draft.nodes.filter(node => node.id !== state.selected).map(node => ({...node, after:node.after?.filter(id => id !== state.selected)}));
    state.selected = state.draft.nodes.at(-1)?.id || ""; render();
  },
  "add-map": () => {
    const node = state.draft.nodes.find(item => item.id === state.selected);
    node.mapping ||= {};
    let number = 1;
    while (Object.hasOwn(node.mapping,"param_" + number)) number++;
    node.mapping["param_" + number] = "";
    render();
  },
  "remove-map": id => {
    const node = state.draft.nodes.find(item => item.id === state.selected);
    delete node.mapping[id]; render();
  },
  "new-app": () => appDialog(),
  "edit-app": id => appDialog(state.apps.find(item => item.id === id)),
  start: startSubmission,
  "back-submission": () => {
    const from = state.submission.from;
    state.submission = null;
    frame(from);
  },
  "view-run": showRun,
  approve: id => stepDecision("approve",id),
  return: id => stepDecision("return",id),
  retry: async () => { await request("/runs/" + path(state.run.id) + "/retry","POST",{}); await showRun(state.run.id); },
  cancel: () => {
    const id = state.run.id;
    dialog("取消任务","<p>执行中的步骤会停止，已生成的结果可继续查看。</p>","确认取消",async () => {
      await request("/runs/" + path(id) + "/cancel","POST",{});
      await showRun(id);
    });
  },
  resubmit: () => {
    const run = state.run;
    const note = run.decisions?.findLast(decision => decision.attempt === run.attempt && decision.action === "return")?.note;
    openSubmission({
      title:"补充材料", caption:run.name, note, submitLabel:"重新提交", releases:[run], values:run.input,
      send:(_,values) => request("/runs/" + path(run.id) + "/resubmit","POST",{attempt:run.attempt,...values}),
    });
  },
  "retry-result": url => { state.results.cache.delete(url); return loadResult(url); },
};

app.addEventListener("keydown", event => {
  const list = event.target.closest(".content-tabs");
  if (!list || !["ArrowRight","ArrowLeft","Home","End"].includes(event.key)) return;
  const tabs = [...list.querySelectorAll('[role="tab"]')];
  const index = tabs.indexOf(event.target);
  if (index < 0) return;
  event.preventDefault();
  const next = event.key === "Home" ? 0 : event.key === "End" ? tabs.length - 1 :
    (index + (event.key === "ArrowRight" ? 1 : -1) + tabs.length) % tabs.length;
  if (list.classList.contains("detail-tabs")) selectDetailTab(tabs[next]);
  else if (list.classList.contains("resource-tabs")) activateResourceTab(tabs[next]);
  else if (list.classList.contains("trigger-tabs")) activateTriggerTab(tabs[next]);
  else actions["switch-app"](tabs[next].dataset.id).catch(error => setNotice("",error.message));
});

app.addEventListener("click", async event => {
  if (event.target.closest('.wordmark[href="#home"]') &&
      !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey) {
    event.preventDefault();
    try { await actions.navigate("home"); }
    catch (error) { setNotice("",error.message); }
    return;
  }
  const detailTab = event.target.closest('.detail-tabs [role="tab"]');
  if (detailTab) return selectDetailTab(detailTab);
  const resourceTab = event.target.closest('.resource-tabs [role="tab"]');
  if (resourceTab) return activateResourceTab(resourceTab);
  const triggerTab = event.target.closest('.trigger-tabs [role="tab"]');
  if (triggerTab) return activateTriggerTab(triggerTab);
  const element = event.target.closest("[data-action]");
  if (!element || element.disabled) return;
  const action = actions[element.dataset.action];
  if (!action) return;
  try {
    // Let a synchronous dialog capture its focused opener before disabling it.
    const result = action(element.dataset.id);
    element.disabled = true;
    await result;
  }
  catch (error) { setNotice("",error.message); }
  finally { element.disabled = false; }
});

app.addEventListener("submit", async event => {
  const form = event.target;
  if (form.id !== "login") return;
  event.preventDefault();
  const submit = form.querySelector('[type="submit"]');
  submit.disabled = true;
  const data = new FormData(form);
  try {
    await request(form.dataset.register === "true" ? "/api/auth/register" : "/api/auth/password","POST",{login:data.get("login-name"),password:data.get("login-password")});
    setNotice(""); await login();
  } catch (error) { setNotice("",error.message); }
  finally { submit.disabled = false; }
});

async function loadSubflowConfig(focus = "") {
  const draft = state.draft;
  const node = draft?.nodes.find(item => item.id === state.selected);
  if (node?.type !== "subflow" || !node.config) return;
  const release = node.config;
  state.catalog.subflowDetails ||= {};
  if (state.catalog.subflowDetails[release]) return;
  const details = await request("/spaces/" + path(draft.projectId) + "/subflows/" + path(release));
  if (state.draft !== draft || state.view !== "editor" || state.selected !== node.id || node.config !== release) return;
  state.catalog.subflowDetails[release] = details;
  const active = document.activeElement;
  render();
  if (focus) document.getElementById(focus)?.focus();
  else if (active?.classList.contains("node")) document.querySelector(".node[aria-pressed=true]")?.focus();
}

const nodeProps = {"node-name":"name","node-config":"config","node-assignee":"assignee","node-prompt":"prompt","node-field":"field","node-equals":"equals","node-route":"route"};
app.addEventListener("input", event => {
  const element = event.target;
  if (element.id === "run-search") {
    state.query = element.value;
    document.querySelector("#run-results").innerHTML = runTable(filteredRuns(),"没有符合条件的任务","任务列表");
  }
  if (!state.draft || state.view !== "editor") return;
  if (state.error && (element.id === "flow-name" || element.dataset.fieldIndex !== undefined || nodeProps[element.id])) {
    setNotice("");
  }
  if (element.id === "flow-name") state.draft.name = element.value;
  if (element.dataset.fieldIndex !== undefined) {
    const item = state.draft.fields[Number(element.dataset.fieldIndex)];
    item[element.dataset.key] = element.dataset.key === "options" ? element.value.split("\n").map(x => x.trim()).filter(Boolean) :
      element.type === "checkbox" ? element.checked : element.value;
  }
  const node = state.draft.nodes.find(item => item.id === state.selected);
  if (node && nodeProps[element.id]) node[nodeProps[element.id]] = element.id === "node-assignee" ? Number(element.value) : element.value;
});

app.addEventListener("change", async event => {
  const element = event.target;
  try {
    if (element.id === "space") {
      const nextSpace = element.value;
      element.value = state.space?.id || "";
      if (nextSpace === "new") { actions["new-space"](); return; }
      if (nextSpace === "join") { await saveBeforeLeaving(actions["join-space"]); return; }
      await saveBeforeLeaving(async () => { await loadSpace(nextSpace); frame("home"); });
    } else if (state.view === "editor") {
      if (element.dataset.fieldIndex !== undefined && element.dataset.key === "type") {
        render();
        document.querySelector("#" + CSS.escape(element.id))?.focus();
        return;
      }
      const node = state.draft.nodes.find(item => item.id === state.selected);
      if (!node) return;
      if (element.id === "node-subflow") {
        node.config = element.value;
        node.mapping = {};
        node.outputs = {};
        render();
        document.querySelector("#node-subflow")?.focus();
        await loadSubflowConfig("node-subflow");
      }
      if (element.dataset.childInput) {
        if (element.value) node.mapping[element.dataset.childInput] = element.value;
        else delete node.mapping[element.dataset.childInput];
      }
      if (element.dataset.outputKey) {
        const old = element.dataset.outputKey, next = element.value.trim();
        if (!/^[a-z][a-z0-9_]{0,39}$/.test(next) || (next !== old && Object.hasOwn(node.outputs,next))) {
          element.value = old;
          setNotice("","输出编码需要唯一，并以小写字母开头");
          return;
        }
        if (old !== next) {
          node.outputs = Object.fromEntries(Object.entries(node.outputs).map(([key,value]) => [key === old ? next : key,value]));
          render();
          document.querySelector(`[data-output-key="${CSS.escape(next)}"]`)?.focus();
        }
      }
      if (element.dataset.outputRef) node.outputs[element.dataset.outputRef] = element.value.trim();
      if (element.dataset.parent) {
        node.after = [...document.querySelectorAll("[data-parent]:checked")].map(item => item.dataset.parent);
        if (!state.draft.nodes.some(item => node.after.includes(item.id) && item.type === "condition")) node.route = "";
        render(); document.querySelector(`[data-parent="${CSS.escape(element.dataset.parent)}"]`)?.focus();
      }
      if (element.dataset.mapKey) {
        const previous = element.dataset.mapKey, next = element.value.trim();
        if (!/^[a-z][a-z0-9_]{0,39}$/.test(next) || (previous !== next && Object.hasOwn(node.mapping,next))) {
          element.value = previous; setNotice("","参数名需要唯一，并以小写字母开头"); return;
        }
        if (next === previous) return;
        node.mapping = Object.fromEntries(Object.entries(node.mapping).map(([key,value]) => [key === previous ? next : key,value]));
        render(); document.querySelector(`[data-map-key="${CSS.escape(next)}"]`)?.focus();
      }
      if (element.dataset.mapRef) node.mapping[element.dataset.mapRef] = element.value;
      if (element.id === "node-name") {
        const label = document.querySelector(".node[aria-pressed=true] span:nth-child(2)");
        if (label?.firstChild) label.firstChild.textContent = node.name;
      }
    }
  } catch (error) { setNotice("",error.message); }
});

app.addEventListener("dragstart",event => {
  const tool = event.target.closest('[data-action="add-node"]');
  if (tool) event.dataTransfer.setData("text/plain",tool.dataset.id);
});
app.addEventListener("dragover",event => { if (event.target.closest("#flow-canvas")) event.preventDefault(); });
app.addEventListener("drop",event => {
  if (!event.target.closest("#flow-canvas")) return;
  event.preventDefault();
  actions["add-node"](event.dataTransfer.getData("text/plain"));
});

window.addEventListener("hashchange",() => {
  if (location.hash === "#home" && state.user) actions.navigate("home").catch(error => setNotice("",error.message));
});

setInterval(async () => {
  if (!state.user || !state.space || openAccount() || document.querySelector("dialog[open]") || document.activeElement?.matches("input, select, textarea")) return;
  const view = state.view, spaceID = state.space.id;
  try {
    if (view === "detail" && state.run && !["succeeded","failed","cancelled","needs_input"].includes(state.run.status)) {
      const id = state.run.id;
      const next = await request("/runs/" + path(id));
      if (state.view === view && state.run?.id === id && !openAccount() && JSON.stringify(next) !== JSON.stringify(state.run)) {
        if (state.run.attempt !== next.attempt) state.runNode = "";
        const canvas = document.getElementById("run-canvas");
        const scroll = canvas?.scrollLeft || 0;
        const focused = canvas?.contains(document.activeElement) ? document.activeElement : null;
        const detailFocus = document.activeElement?.closest(".detail") ? document.activeElement.id : "";
        state.run = next; render();
        if (detailFocus) document.getElementById(detailFocus)?.focus({preventScroll:true});
        const updated = document.getElementById("run-canvas");
        if (updated) {
          updated.scrollLeft = scroll;
          if (focused) {
            const target = focused.dataset.id ? updated.querySelector(`[data-id="${CSS.escape(focused.dataset.id)}"]`) : updated;
            target?.focus({preventScroll:true});
          }
        }
      }
    } else if (view === "webhooks" && state.triggerTab === "schedule") {
      const list = app.querySelector('[aria-label="定时触发列表"]');
      if (!list || list.contains(document.activeElement)) return;
      const schedules = await request(schedulesPath(spaceID));
      if (state.view === view && state.space?.id === spaceID && state.triggerTab === "schedule" &&
          list.isConnected && !list.contains(document.activeElement) &&
          !document.querySelector("dialog[open]") && JSON.stringify(schedules) !== JSON.stringify(state.schedules)) {
        state.schedules = schedules;
        list.outerHTML = schedulePanel();
      }
    } else if (["home","inbox","runs"].includes(view) && !(view === "runs" && state.historyLoaded)) {
      const query = runsPath();
      const runs = await request(query);
      if (query === runsPath() && !(view === "runs" && state.historyLoaded) && state.view === view && state.space?.id === spaceID && !openAccount() && JSON.stringify(runs) !== JSON.stringify(state.runs)) {
        const focused = document.activeElement?.matches('.workbench-tabs [role="tab"]');
        state.runs = runs; render();
        if (focused) document.querySelector('.workbench-tabs [aria-selected="true"]')?.focus();
      }
    }
  } catch (error) {
    if (error.status === 401) await login().catch(() => {});
  }
},2200);


let refreshNotices = false;
setInterval(async () => {
  if (!state.user || !state.space || document.hidden || refreshNotices) return;
  const projectID = state.space.id;
  refreshNotices = true;
  try {
    const items = await request(notificationsPath(projectID));
    if (state.space?.id !== projectID || JSON.stringify(items) === JSON.stringify(state.notifications)) return;
    state.notifications = items;
    const dot = document.querySelector(".notification-dot");
    if (dot) dot.hidden = !items.some(item => !item.readAt);
    if (state.view === "notifications" && !document.activeElement?.closest(".notification-list")) render();
  } catch { /* The next refresh or opening Notifications will retry. */ }
  finally { refreshNotices = false; }
},10000);

login().catch(error => {
  app.innerHTML = `<main id="content" class="initial"><h1>暂时无法打开工作台</h1><p class="notice error" role="alert">${e(error.message)}</p><a href="/work/">刷新</a></main>`;
});
