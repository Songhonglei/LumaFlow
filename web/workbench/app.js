import { dateLabel, installCalendars, localInput } from "./date-time.js";
import { request, e, path, button, icon, brandName, wordmark, status, time, empty, opt, field, revealContentTab, selectContentTab, verifyPasswordConfirmation, passwordVisibility } from "./components.js";
import { blankFlow, addNode, editorBody, connectCanvas, types, flowProblems } from "./editor.js";
import { outboundPage, newDeliverySearch, workflowExtraActions } from "./workflow-extras.js";
import { channelsView, monitorView, operationsActions } from "./operations.js";
import { flowTemplates } from "./flow-templates.js";
import { currentRunNode, runGraph, collapseSubflowNodes } from "./run-graph.js";
import { businessResults, resultBody } from "./run-results.js";
import { bindSubmission, submissionForm, renderSubmissionFields, formField, readFields, fieldProblem, setFieldProblem, updateAttachment } from "./submission.js";
import { bindOverrides, bindPlatformResourceForm, overrideFields, parameterFields, readOverrides, readPlatformParameters, scopeFields } from "./resource-forms.js";
import { connectionFields, resourceKinds, resourcePanels, showConnectionFields } from "./resources.js";
import { createToast } from "./toast.js";
import { mountSidebar, sidebarToggle } from "./sidebar.js";
import { userAvatar, membersView, platformUsersView, platformSpacesView,
  profileView, auditActions, auditTable, spaceSettingsView, spaceHandoverView, governanceActions } from "./governance.js";

import { sourceLabels, runSource, personName, waitTime, listFields, listQuery, listForm, listPage,
  localFilterBar, matchesFilter, filterActive, filterEmpty, mobileDetails } from "./lists.js";

installCalendars();
const app = document.getElementById("app");
const showReceipt = createToast(document.body);
const themeMeta = document.querySelector('meta[name="color-scheme"]');
const themeKey = "lumaflow.theme";
const spaceKey = "lumaflow.space";
const oldSpaceKey = "luma-space";
const compactViewport = matchMedia("(max-width: 690px)");
const supportsPopover = "popover" in HTMLElement.prototype;
const openAccount = () => document.querySelector(supportsPopover ? "#account-panel:popover-open" : "details.account[open]");
const state = { user:null, setup:null, spaces:[], space:null, view:"home", homeTab:"todo", appId:"", recentFlows:[], review:{}, localFilters:{}, unread:0, flows:[], apps:[], webhooks:[], schedules:[], triggerTab:"webhook", notifications:[], outbound:[],
  catalog:{ members:[], connections:[], subflows:[] }, resources:null, platformResources:null, resourceKind:"", resourceTab:"external_agent", draft:null, selected:"", tab:"nodes", submission:null, run:null, results:null, runNode:"", runBack:"", runDetailTab:"records", error:"", loading:false, query:"" };
const dailyNav = [["home","工作台","home"]];
const queryNav = [["inbox","待办查询","inbox"],["runs","任务查询","taskList"]];
const platformNav = [["platform-users","平台成员","userBadge"],["platform-spaces","空间","building"],
  ["platform-resources","共享资源","shared"],["platform-channels","通知渠道","send"],["platform-monitor","运行监控","dashboard"],["platform-audit","平台审计","archive"]];
const settingsNav = [["flows","流程","flow"],["webhooks","触发器","play"],["apps","工作台配置","apps"],["resources","流程资源","database"],
  ["outbound","通知管理","bell"],["space-monitor","运行监控","pulse"],["members","成员","users"],["space-handover","待办交接","handover"],["space-audit","空间审计","clipboardCheck"],["space-settings","空间设置","gear"]];
let workSidebar, headerMarkup;
const columnNames = { version:"版本", updatedAt:"更新时间", app:"工作台" };
const spaceParams = () => "?projectId=" + path(state.space?.id || "");
const reviewViews = Object.keys(listFields);
const recentFlowsPath = id => "/spaces/" + path(id) + "/recent-flows";
const currentReview = () => state.view === "home" ? "home-" + state.homeTab : state.view;
const runReview = view => ["runs","inbox","home-todo","home-mine"].includes(view);
const listState = (view = currentReview()) => state.review[view] ||= {
  filters:{pageSize:"20"}, cursors:[""], result:null, error:"", loading:false,
};
const localFilters = key => state.localFilters[key] || {};
const localFilterKey = (view,tab = state.triggerTab) => view === "webhooks" ? tab : view;
const localFilterKeys = ["q","owner","role","status","scope","flow","assignee"];

function reviewEndpoint(view) {
  if (runReview(view)) return "/runs";
  if (view === "notifications") return notificationsPath(state.space.id);
  if (view === "space-audit") return "/spaces/" + path(state.space.id) + "/audit";
  return "/platform/audit";
}

async function loadReview(view = currentReview(), background = false) {
  const page = listState(view);
  const params = listQuery(page.filters,page.cursors.at(-1));
  if (view === "runs" || view === "inbox") {
    params.set("scope","all");
    if (view === "inbox") params.set("todo","true");
    if (params.has("spaceId")) params.set("projectId",params.get("spaceId"));
    params.delete("spaceId");
  } else if (view.startsWith("home-")) {
    params.set("projectId",state.space?.id || "");
    params.set(view === "home-todo" ? "assigned" : "mine","true");
    if (state.appId) {
      params.set("appId",state.appId);
      params.set("includeTriggered","true");
    }
  }
  const fetchID = Symbol();
  page.fetchID = fetchID;
  if (!background) {
    page.loading = true;
    page.error = "";
    if (currentReview() === view) render();
  }
  try {
    const result = await request(reviewEndpoint(view) + "?" + params);
    if (page.fetchID !== fetchID || page !== listState(view)) return;
    if (background) {
      if (currentReview() !== view || !canRefreshHome() || JSON.stringify(result) === JSON.stringify(page.result)) return;
      page.result = result;
      render();
      return;
    }
    page.result = result;
    if (view === "notifications") state.unread = result.unread;
  } catch (error) {
    if (!background && page.fetchID === fetchID) page.error = error.message;
  } finally {
    if (!background && page.fetchID === fetchID) {
      page.loading = false;
      if (currentReview() === view && page === listState(view)) render();
    }
  }
}

function reviewList(view, body, emptyTitle) {
  const page = listState(view);
  const content = listPage(page.result,body,emptyTitle,{
    filtered:filterActive(page.filters), page:page.cursors.length, previous:page.cursors.length > 1,
    loading:page.loading, error:page.error,
  });
  return `<div class="review-results" role="region" aria-label="列表结果" tabindex="-1">${content}</div>`;
}

function flowFilters(view) {
  const page = listState(view);
  const labels = new Map((page.result?.items || []).map(run => [run.flowId,run.name]));
  for (const app of state.apps) for (const [id,name] of Object.entries(app.flowNames || {})) labels.set(id,name);
  for (const flow of state.flows) labels.set(flow.id,flow.name);
  const selected = page.filters.flowId;
  if (selected && !labels.has(selected)) labels.set(selected,selected);
  return [...labels].filter(([id]) => id).sort((a,b) => a[1].localeCompare(b[1],"zh-CN"));
}

function auditPage(platform) {
  const view = platform ? "platform-audit" : "space-audit";
  const spaces = platform ? new Map((state.platformSpaces || state.spaces).map(space => [space.id,space.name])) : null;
  const page = listState(view);
  return heading(platform ? "平台审计" : "空间审计") +
    `<section class="panel">${listForm(view,page.filters,{actions:auditActions,spaces:spaces ? [...spaces] : [],loading:page.loading,compact:compactViewport.matches})}
    ${reviewList(view,auditTable(page.result?.items || [],spaces),"暂无审计记录")}</section>`;
}

const currentApp = () => state.apps.find(item => item.id === state.appId);
const canDesign = () => Boolean(state.space?.design);
const managesSpace = () => Boolean(state.space?.manage);
const activeSpace = () => state.space?.state === "active";
const canStart = () => activeSpace() && (state.user?.platformAdmin || state.space.role !== "viewer");
const canRefreshHome = () => !document.hidden && !openAccount() && !document.querySelector("dialog[open], .work-calendar, .review-filter-form[data-edited]") &&
  (!compactViewport.matches || !app.querySelector(".review-filters[open]")) &&
  !document.activeElement?.closest(".page") && !listState().loading && !listState().error;
const draftContent = draft => JSON.stringify([draft.name,draft.fields,draft.nodes]);
let savedDraftContent = "";
let editorBusy = false;

function hasUnsavedDraft() {
  return state.view === "editor" && state.draft && draftContent(state.draft) !== savedDraftContent;
}

const hasUnsavedSubmission = () => state.view === "submission" && state.submission?.dirty && !state.submission?.accepted;

function warnUnsavedDraft(event) {
  if (!hasUnsavedDraft() && !hasUnsavedSubmission()) return;
  event.preventDefault();
  event.returnValue = true;
}

function setNotice(message, error = "") {
  state.retryNavigation = "";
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
  return state.error ? `<div class="notice error row" role="alert"><span>${e(state.error)}</span>
    ${state.retryNavigation ? button("重试","navigate",{id:state.retryNavigation,kind:"text"}) : ""}</div>` : "";
}

const heading = (title, caption = "", action = "") => `<header class="page-head"><div><h1>${e(title)}</h1>${caption ? `<p>${e(caption)}</p>` : ""}</div>${action}</header>`;
const panelHead = (title, right = "") => `<div class="panel-head"><h2>${e(title)}</h2>${right}</div>`;

function loginView() {
  workSidebar?.dispose();
  workSidebar = null;
  const setup = state.setup?.needsSetup;
  const signup = state.view === "register" || setup;
  const title = setup ? "创建管理员账号" : signup ? "创建账号" : "登录工作台";
  document.title = `${title} · ${brandName}`;
  app.innerHTML = `<div class="login-shell">
    <header class="topbar">${wordmark("/work/")}${themeButton()}</header>
    <main id="content" class="login"><section class="panel" aria-labelledby="login-heading">
      <h1 id="login-heading">${title}</h1>
      <div id="notices">${notices()}</div>
      <form id="login" method="post" data-register="${Boolean(signup)}">
        ${field("login-name", "账号", { required:true, extra:'autocomplete="username" maxlength="64"' })}
        ${field("login-password", "密码", {
          required:true, type:"password",
          extra:`autocomplete="${signup ? "new-password" : "current-password"}" autocapitalize="none" autocorrect="off" spellcheck="false" ${signup ? 'minlength="10" maxlength="72"' : ""}`,
          trailingAction:passwordVisibility("login-password"),
        })}
        ${signup ? field("login-password-confirm","确认密码",{type:"password",required:true,
          extra:'autocomplete="new-password" minlength="10" maxlength="72"',trailingAction:passwordVisibility("login-password-confirm")}) : ""}
        <button class="button primary" type="submit">${signup ? "创建账号" : "登录"}</button>
      </form>
      ${state.setup?.signupEnabled && !setup ? button(signup ? "返回登录" : "创建账号", "toggle-login", { kind:"text login-switch" }) : ""}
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
    <div class="topbar-brand">${sidebarToggle()}${wordmark()}</div>
    <div class="topbar-controls">
      <div class="space-control"><label for="space" class="sr-only">工作空间</label>
        <select id="space" title="${e(state.space?.name || "工作空间")}">${opt("", "选择空间", state.space?.id)}${state.spaces.map(item => opt(item.id,item.name,state.space?.id)).join("")}${state.user.canCreateSpace ? '<option value="new">新建工作空间</option>' : ""}<option value="join">加入空间</option></select>
      </div>
      ${state.space ? `<button type="button" class="button theme-button notification-button" data-action="navigate" data-id="notifications" aria-label="通知" aria-describedby="unread-count">
        ${icon("bell")}<span aria-hidden="true" class="notification-dot" ${state.unread > 0 ? "" : "hidden"}></span>
        <span id="unread-count" class="sr-only">${state.unread ? `${state.unread} 条未读` : ""}</span></button>` : ""}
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

function syncSidebar() {
  const settings = state.space ? settingsNav.filter(([id]) => id === "flows" ? canDesign() : managesSpace()) : [];
  const view = state.view === "submission" ? state.submission?.from : state.view;
  const parent = view === "detail" ? state.runBack || "runs" : view;
  workSidebar?.update(dailyNav,[
    ["query","综合查询","search",queryNav],
    ["settings","配置","settings",settings],
    ["platform","平台管理","shield",state.user.platformAdmin ? platformNav : []],
  ],parent === "editor" ? "flows" : parent || "home");
}

function layout(content) {
  const header = topbar();
  const main = `<main id="content" class="page" tabindex="-1"><div id="notices">${notices()}</div>
    ${state.space?.state === "frozen" && !state.view.startsWith("platform-") && state.view !== "profile"
      ? '<p class="notice">当前空间已冻结。可以查看记录，配置和任务操作已暂停。</p>' : ""}${content}</main>`;
  const shell = app.querySelector(".app-shell");
  if (shell) {
    if (header !== headerMarkup) shell.querySelector(".topbar").outerHTML = header;
    shell.querySelector("main").outerHTML = main;
  } else {
    app.innerHTML = `<div class="app-shell">${header}${main}</div>`;
    workSidebar = mountSidebar(app.firstElementChild,compactViewport,drawConnections);
  }
  headerMarkup = header;
  const title = app.querySelector("#content h1")?.textContent.trim();
  document.title = title ? `${title} · ${brandName}` : brandName;
  syncSidebar();
  const resourceTab = app.querySelector('.resource-tabs [aria-selected="true"]');
  if (resourceTab) revealContentTab(resourceTab);
}

function render() {
  if (!state.user) return loginView();
  if (state.view.startsWith("platform-") && !state.user.platformAdmin) state.view = "home";
  if (state.view === "profile") return layout(profileView(state.user,heading));
  if (state.view === "platform-users") return layout(platformUsersView(state.platformUsers,state.user,heading,localFilters("platform-users")));
  if (state.view === "platform-spaces") return layout(platformSpacesView(state.platformSpaces,heading,localFilters("platform-spaces")));
  if (state.view === "platform-audit") return layout(auditPage(true));
  if (state.view === "platform-resources" && state.user.platformAdmin && state.platformResources) {
    const items = state.platformResources.items || [];
    return layout(heading("共享资源") + resourcePanels({
      connections:items.map(item => ({...item,voided:item.disabled})),
      canManageConnections:true,
    },state.resourceTab,true,localFilters("platform-resources")));
  }
  if (!state.space) return layout(heading("工作空间", "", button("加入空间","join-space") + (state.user.canCreateSpace ? button("新建工作空间","new-space",{glyph:"plus",kind:"primary"}) : "")) +
    `<section class="panel">${empty("还没有工作空间", "加入开放空间，或请空间管理员添加你的账号。")}</section>`);
  if (state.view === "submission" && state.submission) {
    const view = state.submission;
    layout(`<div class="submission-page">
      <header class="page-head"><div><h1 id="submission-title">${e(view.title)}</h1><p>${e(view.caption)}</p></div>${button("返回","back-submission",{kind:"ghost"})}</header>
      ${view.note ? `<div class="note submission-note" id="submission-return-note"><strong>退回原因</strong><p>${e(view.note)}</p></div>` : ""}
      ${submissionForm(view)}
    </div>`);
    bindSubmission(app.querySelector("#submission-form"), view, (release,values) => submitWorkflow(view,release,values));
    return;
  }
  if (state.view === "editor" && state.draft) {
    const old = document.getElementById("flow-canvas");
    const scroll = old?.scrollTop || 0;
    layout(editorPage());
    const canvas = document.getElementById("flow-canvas");
    if (canvas) {
      canvas.scrollTop = scroll;
      const current = canvas.querySelector('[aria-pressed="true"]');
      if (current) {
        const rect = current.getBoundingClientRect(), bounds = canvas.getBoundingClientRect();
        if (rect.bottom > bounds.bottom || rect.top < bounds.top + 55)
          canvas.scrollTop += rect.top - bounds.top - (canvas.clientHeight - rect.height)/2;
      }
    }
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
  if (state.view === "members" && managesSpace()) return layout(membersView(state.members,state.space,heading,state.user.platformAdmin,localFilters("members")));
  if (state.view === "space-settings" && managesSpace()) return layout(spaceSettingsView(state.space,state.members,heading,state.user.platformAdmin));
  if (state.view === "space-handover" && managesSpace()) return layout(spaceHandoverView(state.space,state.approvals,heading,localFilters("space-handover")));
  if (state.view === "space-audit" && managesSpace()) return layout(auditPage(false));
  if (state.view === "outbound" && managesSpace()) return layout(outboundPage(state,heading,activeSpace()));
  if (state.view === "platform-channels" && state.user.platformAdmin) return layout(channelsView(state,heading,localFilters("platform-channels")));
  if (state.view === "platform-monitor" || state.view === "space-monitor") return layout(monitorView(state,heading));
  if (state.view === "resources" && canDesign() && state.resources) return layout(resourcesPage());
  if (state.view === "inbox" || state.view === "runs") return layout(queryPage());
  layout(homePage());
}

function queryPage() {
  const pending = state.view === "inbox";
  const title = pending ? "待办查询" : "任务查询";
  return heading(title,"",pending ? "" : startButton()) + taskList(state.view,title,{
    pending, history:!pending, aggregate:true,
  });
}

function taskList(view, title, options) {
  const page = listState(view);
  const emptyTitle = options.pending ? "暂无待办" : "暂无任务";
  return `<section class="panel" aria-label="${title}">
    ${listForm(view,page.filters,{flows:flowFilters(view),spaces:state.spaces.map(space => [space.id,space.name]),
      loading:page.loading,compact:compactViewport.matches})}
    ${reviewList(view,runTable(page.result?.items || [],emptyTitle,title,options),emptyTitle)}
  </section>`;
}

function launchFlows() {
  const flows = new Map();
  for (const app of state.apps) {
    for (const [id,name] of Object.entries(app.flowNames || {})) {
      if (!flows.has(id) || app.id === state.appId) flows.set(id,{id,name,appId:app.id});
    }
  }
  const recent = new Map(state.recentFlows.map((id,index) => [id,index]));
  return [...flows.values()].sort((a,b) =>
    (recent.get(a.id) ?? recent.size) - (recent.get(b.id) ?? recent.size) || a.name.localeCompare(b.name,"zh-CN"));
}

function startButton() {
  return canStart() && launchFlows().length ? button("发起任务","start",{kind:"primary",glyph:"plus"}) : "";
}

function workbenchColumns(workbench) {
  const fields = new Map();
  const selected = [];
  for (const key of workbench?.columns || ["updatedAt"]) {
    if (!key.startsWith("field:")) { selected.push(key); continue; }
    const [,first,scoped] = key.split(":");
    const matches = Object.entries(workbench.columnFields || {}).flatMap(([flowId,items]) =>
      items.filter(field => scoped ? flowId === first && field.key === scoped : field.key === first)
        .map(field => ({...field,flowId})));
    if (!matches.length) continue;
    const sameMeaning = matches.every(item => item.label === matches[0].label && item.type === matches[0].type);
    if (!scoped && sameMeaning) fields.set(key,{label:matches[0].label,matches});
    else for (const match of matches) {
      fields.set("field:" + match.flowId + ":" + match.key,{
        label:match.label + " · " + workbench.flowNames[match.flowId],matches:[match],
      });
    }
    selected.push(...(!scoped && sameMeaning ? [key] : matches.map(item => "field:" + item.flowId + ":" + item.key)));
  }
  return {fields,extra:[...new Set(selected)]};
}

function workbenchFieldValue(run, column) {
  const field = column?.matches.find(item => item.flowId === run.flowId);
  if (!field || run.summaryLabels?.[field.key] !== field.label ||
      (run.summaryTypes?.[field.key] && run.summaryTypes[field.key] !== field.type)) return "—";
  const value = run.summary?.[field.key];
  return field.type === "date" ? dateLabel(value) : value ?? "—";
}

function runTable(runs, emptyTitle, tableName, {history = false, pending = false, aggregate = false, workbench = null} = {}) {
  if (!runs.length) return empty(emptyTitle);
  const {fields,extra} = workbenchColumns(workbench);
  const columns = [...new Set(["name","status",...(aggregate ? ["project"] : []),
    ...(aggregate || pending ? ["originator","handler"] : []),...(pending ? ["waiting"] : []),...(history ? ["source"] : []),...extra,"actions"])];
  const header = { name:"任务", status:"状态", actions:"操作", source:"来源", originator:"发起人",
    handler:"当前处理人", waiting:"已等待", project:"空间", ...columnNames };
  for (const [key,column] of fields) header[key] = column.label;
  const cells = (run, key) => {
    const handlers = (run.currentHandlers || []).map(person => personName(person)).join("、") || "—";
    if (key === "name") {
      const values = extra.filter(id => id !== "source" && id !== "waiting").map(id => [
        header[id], id === "app" ? state.apps.find(item => item.id === run.appId)?.name || "—" :
          id === "updatedAt" ? time(run.updatedAt || run.createdAt) :
          id === "version" ? run.version ? "v" + run.version : "试跑" : workbenchFieldValue(run,fields.get(id)),
      ]);
      if (history) values.unshift(["来源",sourceLabels[runSource(run)]]);
      if (pending || aggregate) values.unshift(["当前处理人",handlers]);
      if (aggregate) values.unshift(["空间",run.projectName]);
      if (aggregate && !pending) values.unshift(["发起人",personName(run.originator,run.ownerId)]);
      const meta = pending ? `<p class="inbox-meta"><span>发起人 ${e(personName(run.originator,run.ownerId))}</span>
        <span>已等待 ${e(waitTime(run.pendingSince))}</span></p>` : "";
      return `<th scope="row">${e(run.name)}${run.version === 0 && !history ? " · 试跑" : ""}${meta}${mobileDetails(values)}</th>`;
    }
    let content = "";
    if (key === "status") content = status(run.status);
    if (key === "updatedAt") content = e(time(run.updatedAt || run.createdAt));
    if (key === "version") content = run.version ? "v" + run.version : "试跑";
    if (key === "app") content = e(state.apps.find(item => item.id === run.appId)?.name || "—");
    if (key === "source") content = e(sourceLabels[runSource(run)]);
    if (key === "originator") content = e(personName(run.originator,run.ownerId));
    if (key === "handler") content = e(handlers);
    if (key === "project") content = e(run.projectName || "—");
    if (key === "waiting") content = e(waitTime(run.pendingSince));
    if (key.startsWith("field:")) content = e(workbenchFieldValue(run,fields.get(key)));
    if (key === "actions") {
      const canResubmit = pending && run.isOwner && run.status === "needs_input" &&
        state.spaces.some(space => space.id === run.projectId && space.state === "active");
      content = button(run.canReview || canResubmit ? "处理" : "查看","view-run",{id:run.id,kind:"text",glyph:"right"});
    }
    return `<td ${key === "actions" ? 'class="actions"' : `data-label="${e(header[key])}" ${key === "status" ? "" : 'data-secondary'}`}>${content}</td>`;
  };
  return `<div tabindex="0" role="region" aria-label="${e(tableName)}" class="list run-list"><table>
    <thead><tr>${columns.map(key => `<th scope="col" ${["name","status","actions"].includes(key) ? "" : "data-secondary"}>${e(header[key])}</th>`).join("")}</tr></thead>
    <tbody>${runs.map(run => `<tr>${columns.map(key => cells(run,key)).join("")}</tr>`).join("")}</tbody>
  </table></div>`;
}

function homePage() {
  const pending = state.homeTab === "todo";
  const title = pending ? "待我处理" : "我发起的";
  const tabs = [["todo","待我处理"],["mine","我发起的"]].map(([id,label]) =>
    `<button id="home-tab-${id}" type="button" role="tab" aria-selected="${id === state.homeTab}"
      tabindex="${id === state.homeTab ? 0 : -1}" aria-controls="home-task-panel" data-action="home-tab" data-id="${id}">${label}</button>`).join("");
  const picker = state.apps.length ? `<div class="home-workbench-picker">
    ${field("workbench-picker","工作台",{hideLabel:true,options:opt("","全部工作台",state.appId) +
      state.apps.map(app => opt(app.id,app.name,state.appId)).join("")})}</div>` : "";
  const flows = canStart() ? launchFlows() : [];
  const entries = flows.slice(0,6).map(flow => `<li>
    <button type="button" class="shortcut" data-action="start-quick" data-id="${e(flow.id)}" aria-label="发起 ${e(flow.name)}">
      ${icon("flow")}<span class="shortcut-name" title="${e(flow.name)}">${e(flow.name)}</span>${icon("right")}
    </button></li>`).join("");
  const entryPanel = canStart() ? `<section class="panel home-shortcuts" aria-label="快捷入口">${panelHead("快捷入口",flows.length > 4 ? button("查看全部","start",{kind:"text",extra:`aria-label="查看全部 ${flows.length} 个流程"`}) : "")}
    ${entries ? `<ul class="shortcut-list" aria-label="最近使用的流程" tabindex="0">${entries}</ul>` : empty("暂无可发起流程")}</section>` : "";
  return `<header class="page-head home-title"><h1>工作台</h1>${picker}</header>
  <div class="workgrid${entryPanel ? "" : " single"}">
    <div class="home-tasks">
      <div class="home-list-head">
        <div class="content-tabs home-tabs" role="tablist" aria-label="个人任务">${tabs}</div>
        ${startButton()}
      </div>
      <div id="home-task-panel" role="tabpanel" aria-labelledby="home-tab-${state.homeTab}">
        ${pending && canStart() ? `<div class="row end approval-commands">
          ${state.space.role && state.space.role !== "viewer" ? button("审批代理","edit-delegation",{kind:"text"}) : ""}
          ${reviewChoices().length ? button("批量审批","batch-approval") : ""}</div>` : ""}
        ${taskList(currentReview(),title,{pending,history:!pending,workbench:currentApp()})}</div>
    </div>${entryPanel}</div>`;
}

const flowStates = {draft:"草稿", published:"已发布", changes:"有未发布修改"};
const flowStatus = flow => !flow.version ? "draft" : flow.revision === flow.publishedRevision ? "published" : "changes";

function flowsPage() {
  const filters = localFilters("flows");
  const owners = [...new Map(state.flows.filter(flow => flow.ownerId).map(flow => [String(flow.ownerId),flow.ownerName || "编号 " + flow.ownerId]))];
  const rows = state.flows.filter(flow => matchesFilter(filters,[flow.name,flow.ownerName],{owner:flow.ownerId,status:flowStatus(flow)})).map(flow => {
    const stateLabel = flowStatus(flow);
    const version = flow.version ? `v${flow.version}` : "—";
    return `<tr><th scope="row">${e(flow.name)}${mobileDetails([["流程负责人",flow.ownerName || "待分配"],["生效版本",version],["更新时间",time(flow.updatedAt)]])}</th>
      <td data-secondary>${e(flow.ownerName || "待分配")}</td>
      <td><span class="status" data-status="${stateLabel === "published" ? "succeeded" : "pending"}">${flowStates[stateLabel]}</span></td>
      <td data-secondary>${version}</td><td data-secondary>${e(time(flow.updatedAt))}</td>
      <td><div class="row">${activeSpace() ? button("编辑","edit-flow",{id:flow.id,kind:"text"}) : ""}${button("查看任务","flow-runs",{id:flow.id,kind:"text"})}${button("导出模板","export-template",{id:flow.id,kind:"text"})}</div></td></tr>`;
  }).join("");
  return heading("流程", "", activeSpace() ? `<div class="row">${button("从模板创建","template-flow")}${button("导入模板","import-template")}${button("新建","new-flow",{kind:"primary",glyph:"plus"})}</div>` : "") +
    `<section class="panel">${localFilterBar("flows",filters,"搜索流程",[
      ["owner","负责人",owners,"全部负责人"],["status","状态",Object.entries(flowStates),"全部状态"],
    ])}<div class="member-list" role="region" aria-label="流程列表" tabindex="0"><table class="flow-table">
      <thead><tr><th scope="col">流程名称</th><th scope="col" data-secondary>流程负责人</th>
      <th scope="col">版本状态</th><th scope="col" data-secondary>生效版本</th><th scope="col" data-secondary>更新时间</th><th scope="col">操作</th></tr></thead>
      <tbody>${rows || `<tr><td colspan="6" class="muted">${filterEmpty(filters,"还没有流程")}</td></tr>`}</tbody>
    </table></div></section>`;
}

const schedulesPath = projectID => "/spaces/" + path(projectID) + "/schedules";
const notificationsPath = projectID => "/spaces/" + path(projectID) + "/notifications";

function notificationsPage() {
  const page = listState();
  const rows = (page.result?.items || []).map(item => `<li class="notification-row">
    <div><strong>${e(item.name)}</strong><span class="muted">第 ${e(item.attempt)} 次运行 · ${e(time(item.createdAt))}</span></div>
    <div class="row">${status(item.status)}${item.readAt ? "" : '<span class="unread-label">未读</span>'}
    ${button("查看任务","read-notification",{id:String(item.id),kind:"text"})}</div>
  </li>`).join("");
  return heading("通知",state.unread ? `${state.unread} 条未读` : "", state.unread && activeSpace()
    ? button("全部标为已读","read-all-notifications") : "") +
    `<section class="panel">${listForm("notifications",page.filters,{loading:page.loading})}
      ${reviewList("notifications",`<ul class="notification-list">${rows}</ul>`,"暂无运行通知")}</section>`;
}

function scheduleFrequency(cron = "") {
  const [minute,hour,day,month,week] = cron.split(/\s+/);
  if (!/^\d+$/.test(minute) || !/^\d+$/.test(hour) || month !== "*") return cron || "—";
  const clock = hour.padStart(2,"0") + ":" + minute.padStart(2,"0");
  if (day === "*" && week === "*") return "每天 " + clock;
  if (day === "*" && /^[0-6]$/.test(week)) return `每周${"日一二三四五六"[Number(week)]} ${clock}`;
  if (/^\d+$/.test(day) && week === "*") return `每月 ${day} 日 ${clock}`;
  return cron;
}

function schedulePanel() {
  const filters = localFilters("schedule");
  const rows = state.schedules.filter(item => matchesFilter(filters,[item.name,item.flowName],{
    status:item.disabled ? "disabled" : "enabled",
  })).map(schedule => {
    const frequency = scheduleFrequency(schedule.cron);
    const next = schedule.disabled ? "—" : time(schedule.nextAt,schedule.timeZone);
    const version = schedule.flowName + " · v" + schedule.version;
    return `<tr><th scope="row">${e(schedule.name)}
      ${mobileDetails([["流程版本",version],["频率",frequency],["时区",schedule.timeZone],["下次执行",next]])}</th>
      <td data-secondary>${e(version)}</td><td data-secondary>${e(frequency)}</td><td data-secondary>${e(schedule.timeZone)}</td>
      <td data-secondary>${e(next)}</td><td><span class="status" data-status="${schedule.disabled ? "disabled" : "succeeded"}">${schedule.disabled ? "已停用" : "已启用"}</span></td>
      <td><div class="row">${button("执行详情","schedule-detail",{id:schedule.id,kind:"text"})}
        ${schedule.lastRunId ? button("查看任务","view-run",{id:schedule.lastRunId,kind:"text"}) : ""}
        ${activeSpace() ? button(schedule.disabled ? "启用" : "停用","schedule-status",{id:schedule.id,kind:"text"}) : ""}</div></td></tr>`;
  }).join("");
  return `<section class="panel member-list" role="region" aria-label="定时触发列表" tabindex="0">${rows ?
    `<table class="webhook-table"><thead><tr><th scope="col">名称</th><th scope="col" data-secondary>流程版本</th><th scope="col" data-secondary>频率</th><th scope="col" data-secondary>时区</th>
    <th scope="col" data-secondary>下次执行</th><th scope="col">状态</th><th scope="col">操作</th></tr></thead><tbody>${rows}</tbody></table>` :
    empty(filterEmpty(filters,"还没有定时触发"))}</section>`;
}

function showScheduleDetail(id) {
  const schedule = state.schedules.find(item => item.id === id);
  if (!schedule) return;
  dialog("定时触发执行详情",`<dl class="review-details"><dt>名称</dt><dd>${e(schedule.name)}</dd>
    <dt>时区</dt><dd>${e(schedule.timeZone)}</dd>
    <dt>上次触发</dt><dd>${e(time(schedule.lastAt,schedule.timeZone))}</dd>
    <dt>触发结果</dt><dd>${e(schedule.lastError || (schedule.lastRunId ? "已发起任务" : "暂无执行记录"))}</dd>
    <dt>规则</dt><dd><code>${e(schedule.cron)}</code></dd></dl>`,"关闭",() => {});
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
    if (releases.get(releaseId)?.publishedFields?.some(field => field.type === "document" && field.required)) {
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
      fields = (releases.get(event.target.value)?.publishedFields || []).filter(field => field.type !== "document");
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
  const filters = localFilters("webhook");
  const states = {active:"已启用",disabled:"已停用",no_key:"待生成密钥"};
  const hookStatus = hook => hook.disabled ? "disabled" : hook.hasKey ? "active" : "no_key";
  const flows = [...new Set(state.webhooks.map(hook => hook.flowName))].map(name => [name,name]);
  const rows = state.webhooks.filter(hook => matchesFilter(filters,[hook.name,hook.flowName],{flow:hook.flowName,status:hookStatus(hook)})).map(hook => {
    const version = hook.flowName + " · v" + hook.version;
    const hint = hook.keyHint ? hook.keyHint : hook.hasKey ? "旧密钥" : "已作废";
    return `<tr><th scope="row">${e(hook.name)}${mobileDetails([["流程版本",version],["密钥",hint]])}</th>
      <td data-secondary>${e(version)}</td><td data-secondary><code>${e(hint)}</code></td>
      <td><span class="status" data-status="${hookStatus(hook) === "active" ? "succeeded" : "disabled"}">${states[hookStatus(hook)]}</span></td>
      <td><div class="row">${button("接入配置","webhook-address",{id:hook.id,kind:"text"})}
        ${activeSpace() && !hook.disabled ? `<details class="row-more"><summary>更多</summary><div class="row">
          ${button(hook.hasKey ? "作废密钥" : "生成密钥",hook.hasKey ? "revoke-webhook-key" : "issue-webhook-key",{id:hook.id,kind:"text"})}
          ${button("停用","disable-webhook",{id:hook.id,kind:"text"})}</div></details>` : ""}</div></td></tr>`;
  }).join("");
  return localFilterBar("webhook",filters,"搜索触发器",[
    ["flow","流程",flows,"全部流程"],["status","状态",Object.entries(states),"全部状态"],
  ]) + `<section class="panel member-list" role="region" aria-label="Webhook 列表" tabindex="0">
    ${rows ? `<table class="webhook-table"><thead><tr><th scope="col">名称</th><th scope="col" data-secondary>流程版本</th><th scope="col" data-secondary>密钥</th><th scope="col">状态</th><th scope="col">操作</th></tr></thead>
    <tbody>${rows}</tbody></table>` : empty(filterEmpty(filters,"还没有 Webhook"))}</section>`;
}

function webhooksPage() {
  const published = state.flows.some(flow => flow.version > 0);
  const tabs = [
    {id:"webhook",label:"Webhook",createLabel:"新建 Webhook",content:webhookPanel()},
    {id:"schedule",label:"定时触发",createLabel:"新建定时触发",content:localFilterBar("schedule",localFilters("schedule"),"搜索定时触发",[
      ["status","状态",[["enabled","已启用"],["disabled","已停用"]],"全部状态"],
    ],"schedule-")+schedulePanel()},
  ];
  return heading("触发器") + `<section class="panel tabbed-panel trigger-panels">
    <div class="content-tabs trigger-tabs" role="tablist" aria-label="触发方式">
      ${tabs.map(({id,label}) => `<button type="button" role="tab" id="trigger-tab-${id}" data-id="${id}"
        aria-selected="${state.triggerTab === id}" tabindex="${state.triggerTab === id ? 0 : -1}">${label}</button>`).join("")}
    </div>
    ${activeSpace() ? published ? tabs.map(({id,createLabel}) => `
      <div class="tab-actions" data-tab-actions="trigger-tab-${id}"${state.triggerTab === id ? "" : " hidden"}>
        ${button(createLabel,"new-" + id,{kind:"primary",glyph:"plus"})}
      </div>`).join("") : `<div class="tab-actions">
        ${button("去发布流程","navigate",{id:"flows",kind:"primary",extra:'title="当前空间还没有已发布的流程。"'})}
      </div>` : ""}
    ${tabs.map(({id,content}) => `<section class="trigger-panel" role="tabpanel" aria-labelledby="trigger-tab-${id}"${state.triggerTab === id ? "" : " hidden"}>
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
    `<div class="row">${button("返回","navigate",{id:"flows",kind:"ghost"})}${button("试跑","trial",{glyph:"play"})}${button("保存草稿","save-flow")}${button("发布","check-publish",{kind:"primary"})}</div>`) +
    `<div class="panel form-pad flow-settings">${field("flow-name","流程名称",{value:draft.name,required:true,extra:'maxlength="100"'})}
      ${draft.id ? `<div class="row flow-owner"><span>流程负责人</span><strong>${e(draft.ownerName || (draft.ownerId === state.user.id ? state.user.displayName : "待分配"))}</strong>
        ${managesSpace() && activeSpace() ? button("调整","edit-flow-owner",{kind:"text"}) : ""}${activeSpace() ? button("流程管理员","edit-flow-admins",{kind:"text"}) : ""}</div>` : ""}</div>
    <div class="editor-tab-row">
      <div class="pilltabs" aria-label="流程配置">${button("节点画布","tab",{id:"nodes",kind:"ghost",extra:`aria-pressed="${state.tab === "nodes"}"`})}${button("发起表单","tab",{id:"form",kind:"ghost",extra:`aria-pressed="${state.tab === "form"}"`})}</div>
      ${state.tab === "form" ? `<div class="editor-form-actions">
        ${button("预览表单","preview-form",{kind:"text"})}${button("添加字段","add-field",{kind:"text",glyph:"plus"})}
      </div>` : ""}
    </div>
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
  const options = Object.entries(flowTemplates).map(([id,template]) => opt(id,template.name)).join("");
  const item = dialog("从模板创建",field("flow-template","流程模板",{
    options:opt("","请选择","") + options, required:true, extra:"autofocus",
  }) + '<div data-template-preview></div>',"创建草稿",async (form,item) => {
    const {description,...template} = structuredClone(flowTemplates[form.elements["flow-template"].value]);
    if (!await refreshNewFlowCatalog(projectID)) return false;
    item.close();
    openFlowEditor({...blankFlow(projectID), ...template},(template.nodes.find(node => node.type === "approval") || template.nodes[0]).id);
    document.querySelector("#node-assignee")?.focus();
    return false;
  },{blockDismissWhileSubmitting:true});
  item.querySelector("#flow-template").addEventListener("change",event => {
    const preview = item.querySelector("[data-template-preview]");
    const template = flowTemplates[event.target.value];
    preview.innerHTML = template ? `<p>${e(template.description)}</p>
      <dl class="review-details"><dt>所需材料</dt><dd>${e(template.fields.filter(field => field.required).map(field => field.label).join("、"))}</dd>
      <dt>需配置角色</dt><dd>${e(template.nodes.filter(node => node.type === "approval").map(node => node.name).join("、"))}</dd></dl>` : "";
  });
}

function appsPage() {
  const filters = localFilters("apps");
  const rows = state.apps.filter(item => matchesFilter(filters,[item.name])).map(item => `<li class="start-item"><span class="tile-icon">${icon("apps")}</span>
    <div><h3>${e(item.name)}</h3><p class="muted">${e(item.description || `${item.flows?.length || 0} 条流程`)}</p></div>
    ${activeSpace() ? button("编辑","edit-app",{id:item.id,kind:"text",glyph:"right"}) : ""}</li>`).join("");
  return heading("工作台配置", "", activeSpace() ? button("新建","new-app",{kind:"primary",glyph:"plus"}) : "") +
    `<section class="panel">${localFilterBar("apps",filters,"搜索工作台")}
      ${rows ? `<ul class="start-list">${rows}</ul>` : empty(filterEmpty(filters,"还没有工作台"))}</section>`;
}

function resourcesPage() {
  return heading("流程资源", "", state.resourceKind ? button("返回流程", "return-editor") : "") +
    resourcePanels(state.resources,state.resourceTab,false,localFilters("resources"));
}

function detailTabs(records, info, decisions) {
  const tabs = [
    {id:"records", label:"运行记录", content:records},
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
  writeRoute(true);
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
  revealContentTab(selected);
  loadVisibleResults();
}

function detailPage() {
  const run = state.run;
  const info = (run.fields || []).map(f => {
    const docs = (run.documents || []).filter(doc => doc.fieldKey === f.key);
    const links = docs.map(doc => `<li><a class="document-link" download href="/api/work/v1/runs/${path(run.id)}/documents/${path(doc.fieldKey)}?attempt=${doc.attempt}">${e(doc.name)}</a>
      <span class="muted"> · ${Math.max(1,Math.ceil(doc.size / 1024))} KB${doc.attempt === run.attempt ? "" : ` · 第 ${doc.attempt} 次提交`}</span></li>`).join("");
    return `<dt>${e(f.label)}</dt><dd>${links ? `<ul class="document-list">${links}</ul>` : e(f.type==="date" ? dateLabel(run.input?.[f.key]) : run.input?.[f.key] ?? "—")}</dd>`;
  }).join("");
  const nodes = run.nodes || [];
  const hasSubflows = nodes.some(node => node.subflowId);
  const expandSubflows = state.expandedSubflowRun === run.id;
  const visibleNodes = hasSubflows && !expandSubflows ? collapseSubflowNodes(nodes) : nodes;
  const selected = currentRunNode(nodes,state.runNode);
  const nextNode = currentRunNode(nodes,"");
  const writable = canStart() && (!run.spaceState || run.spaceState === "active") &&
    (!run.projectId || run.projectId === state.space?.id);
  const nodeActions = writable && selected?.canDecide && selected.id !== nextNode?.id ?
    `<div class="row">${button("批准","approve",{id:selected.id,kind:"primary"})}${button("退回","return",{id:selected.id})}</div>` : "";
  const automatic = new Set((run.decisions || []).filter(item =>
    item.automatic && !item.partial && item.applied && item.attempt === run.attempt).map(item => item.nodeId));
  const decisions = decisionHistory(run);
  const actions = (run.isOwner || run.canManage) && writable ? (run.status === "needs_input" ? button("补充材料","resubmit",{kind:"primary"}) :
    run.status === "failed" && run.canRetry ? button("重试","retry",{kind:"primary"}) :
    ["running","waiting","queued"].includes(run.status) ? button("取消任务","cancel",{kind:"secondary"}) : "") : "";
  const bench = state.apps.find(item => item.id === run.appId)?.name;
  const remind = writable && run.version && (run.isOwner || run.canManage) && selected?.pendingIds?.length ?
    button("催办","remind-approval",{kind:"text",id:selected.id}) : "";
  const reassignment = writable && run.canManage && run.assignments?.some(item => item.nodeId === selected?.id) ? button("转派审批","reassign-run",{kind:"text"}) : "";
  const caption = run.version ? [bench,sourceLabels[runSource(run)],`流程版本 v${run.version}`,`第 ${run.attempt} 次运行`].filter(Boolean).join(" · ") : "试跑";
  const canDecide = nextNode?.canDecide && writable;
  const share = run.version ? button("复制链接","copy-run-link",{kind:"ghost"}) : "";
  return heading(run.name, caption,`<div class="row">${status(run.status)}${actions}${share}${button("返回","back-run")}</div>`)
    + (run.launchError ? `<p class="notice error">${e(run.launchError)}</p>` : "")
    + (nextNode && ["waiting_approval","running","failed","pending_input"].includes(nextNode.status)
      ? `<section class="panel run-current" aria-label="当前节点">
        <div><h2>${e(nextNode.name)}${nextNode.approvalMode==="all" ? " · 会签" : nextNode.approvalMode==="any" ? " · 或签" : ""}${nextNode.principalId && nextNode.principalId!==state.user.id ? " · 代理审批" : ""}</h2>${nextNode.assignee?.name || nextNode.assignee?.account
          ? `<p class="muted">${e(personName(nextNode.assignee))}</p>` : ""}</div>${status(nextNode.status)}
        <div class="row">${canDecide ? button("批准","approve",{id:nextNode.id,kind:"primary"}) +
          button("退回","return",{id:nextNode.id}) : button("定位节点","locate-run-node",{id:nextNode.id,kind:"text"})}</div>
      </section>` : "") +
    `<section class="panel run-flow">${panelHead("流程进度",remind + reassignment + (hasSubflows ?
      button(expandSubflows ? "收起子流程" : "展开子流程","toggle-run-subflow",{kind:"text",extra:`aria-expanded="${expandSubflows}"`}) : ""))}
      ${runGraph(visibleNodes,currentRunNode(visibleNodes,expandSubflows ? selected?.id : (selected?.subflowId || selected?.id)),automatic)}</section>
    ${detailTabs(businessResults(run,state.results,selected,nodeActions),info,decisions)}`;
}

function updateRunDescription() {
  const content = document.getElementById("run-node-description");
  const toggle = app.querySelector(".run-entry-more");
  if (!content || !toggle || content.closest("[hidden]")) return;
  toggle.hidden = content.dataset.expanded !== "true" && content.scrollHeight <= content.clientHeight + 1;
}

function loadVisibleResults() {
  for (const row of app.querySelectorAll(".result-item")) {
    if (!row.closest("[hidden], .result-history:not([open])")) loadResult(row.dataset.result);
  }
  updateRunDescription();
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
  if (target) {
    target.innerHTML = resultBody(view.cache.get(url),url,state.run.fields || []);
    updateRunDescription();
  }
}

app.addEventListener("toggle",event => {
  const details = event.target;
  if (!["result-previous","result-history"].includes(details.id) || state.view !== "detail" || !details.isConnected) return;
  if (details.id === "result-history") state.results.historyOpen = details.open;
  else state.results.openPrevious = details.open ? currentRunNode(state.run.nodes || [],state.runNode)?.id : "";
  if (details.open) loadVisibleResults();
},true);

function dialog(title, markup, submitLabel, onSubmit, {resourceForm = false, blockDismissWhileSubmitting = false, pendingLabel} = {}) {
  const previous = document.activeElement;
  const item = document.createElement("dialog");
  item.className = resourceForm ? "dialog resource-dialog" : "dialog";
  item.setAttribute("aria-labelledby","dialog-title");
  item.innerHTML = `<div class="panel-head"><h2 id="dialog-title">${e(title)}</h2><button type="button" class="button ghost" aria-label="关闭">${icon("close")}</button></div>
    <form method="post">${resourceForm ? '<div class="dialog-fields">' : ""}<div class="dialog-error" role="alert"></div>${markup}${resourceForm ? "</div>" : ""}${onSubmit ? `<div class="row end"><button type="button" class="button secondary" data-close>取消</button><button class="button primary" type="submit">${e(submitLabel)}</button></div>` : ""}</form>`;
  document.body.append(item);
  const form = item.querySelector("form");
  const submit = form.querySelector('[type="submit"]');
  const closeButtons = item.querySelectorAll('button[type="button"][aria-label="关闭"], [data-close]');
  closeButtons.forEach(button => button.addEventListener("click",() => item.close()));
  if (blockDismissWhileSubmitting) item.addEventListener("cancel",event => {
    if (submit?.disabled) event.preventDefault();
  });
  item.addEventListener("close",() => {
    item.remove();
    if (previous?.isConnected) previous.focus();
    else if (resourceForm) document.querySelector('.resource-tabs [aria-selected="true"]')?.focus();
  });
  form.addEventListener("submit", async event => {
    event.preventDefault();
    if (!submit) return;
    submit.disabled = true;
    if (pendingLabel) submit.textContent = pendingLabel;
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
      if (pendingLabel) submit.textContent = submitLabel;
      if (blockDismissWhileSubmitting) closeButtons.forEach(button => { button.disabled = false; });
    }
  });
  item.showModal();
  return item;
}

async function loadSpace(id) {
  const space = state.spaces.find(item => item.id === id) || state.spaces[0] || null;
  const q = "?projectId=" + path(space?.id || "");
  const emptyCatalog = {members:[],connections:[]};
  const [apps, flows, catalog, recent, notices] = space ? await Promise.all([
    request("/apps" + q), space.design ? request("/flows" + q) : [],
    space.design ? request("/spaces/" + path(space.id) + "/catalog") : emptyCatalog,
    space.design ? request(recentFlowsPath(space.id)) : [],
    request(notificationsPath(space.id) + "?pageSize=1"),
  ]) : [[],[],emptyCatalog,[],{unread:0}];
  state.space = space;
  state.appId = "";
  state.homeTab = "todo";
  state.recentFlows = recent || [];
  state.review = {};
  state.localFilters = {};
  state.webhooks = [];
  state.schedules = [];
  state.triggerTab = "webhook";
  state.resourceKind = "";
  state.resources = null;
  state.draft = null;
  state.submission = null;
  state.run = null;
  state.results = null;
  if (space) {
    localStorage.setItem(spaceKey,space.id);
    localStorage.removeItem(oldSpaceKey);
  }
  state.apps = apps ?? [];
  state.flows = flows ?? [];
  state.catalog = catalog;
  state.unread = notices.unread || 0;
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
  const route = readRoute();
  await loadSpace(route.params.get("space") || localStorage.getItem(spaceKey) || localStorage.getItem(oldSpaceKey));
  await restoreRoute(route);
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
          delete state.review["platform-audit"];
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
      syncSidebar();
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
  Object.assign(state,{draft:null,run:null,results:null,submission:null,recentFlows:[],apps:[],flows:[],members:[],review:{}});
  frame("home");
  await loadSpace(space?.id);
  if (state.view === "home") render();
}

window.addEventListener("work:forbidden",refreshSession);
document.addEventListener("visibilitychange",() => { if (!document.hidden) refreshSession(); });
setInterval(() => { if (!document.hidden) refreshSession(); },5000);

async function refreshLists() {
  if (!state.space) return;
  state.apps = (await request("/apps" + spaceParams())) ?? [];
  if (state.appId && !currentApp()) state.appId = "";
  if (canDesign()) state.flows = (await request("/flows" + spaceParams())) ?? [];
}

async function showRun(id, source = state.view, submission = null, tab = "records") {
  const run = await request("/runs/" + path(id));
  if (submission && (state.view !== "submission" || state.submission !== submission)) return;
  if (["runs","inbox"].includes(source) && run.projectId && run.projectId !== state.space?.id) await loadSpace(run.projectId);
  if (source !== "detail") state.runBack = source;
  if (submission || source !== "detail" || state.run?.id !== run.id) state.runDetailTab = tab;
  if (state.run?.id !== run.id || state.run?.attempt !== run.attempt) state.runNode = "";
  state.run = run;
  state.submission = null;
  if (source !== "detail") {
    frame("detail",{from:state.draft?.id || source !== "editor" ? source : "",push:true});
  } else if (submission) {
    frame("detail",{push:false});
  } else render();
  if (source !== "detail" || submission) requestAnimationFrame(() => {
    if (state.view !== "detail" || state.run?.id !== id) return;
    const canvas = document.getElementById("run-canvas");
    const node = canvas?.querySelector("[aria-pressed=true]");
    if (!node || canvas.scrollWidth <= canvas.clientWidth) return;
    const outer = canvas.getBoundingClientRect();
    const selected = node.getBoundingClientRect();
    canvas.scrollLeft += selected.left + selected.width / 2 - (outer.left + outer.width / 2);
  });
}

function drawConnections() {
  if (state.draft && state.view === "editor") connectCanvas(document.getElementById("flow-canvas"),state.draft);
  if (state.run && state.view === "detail") {
    const nodes = state.run.nodes || [];
    connectCanvas(document.getElementById("run-canvas"),{
      nodes:state.expandedSubflowRun === state.run.id ? nodes : collapseSubflowNodes(nodes),
    },true);
  }
}
window.addEventListener("resize",() => {
  drawConnections();
  updateRunDescription();
});
compactViewport.addEventListener("change",() => {
  const filters = app.querySelector(".review-filters");
  if (filters) {
    filters.open = !compactViewport.matches || filters.contains(document.activeElement);
    if (!compactViewport.matches && document.activeElement?.closest(".review-advanced")) {
      filters.querySelector(".review-more")?.setAttribute("aria-expanded","true");
    }
  }
});

const routes = new Set(["home","inbox","runs","flows","editor","detail","apps","webhooks","resources","members",
  "space-settings","space-handover","space-audit","platform-users","platform-spaces","platform-resources","platform-audit","notifications","profile","outbound","platform-channels","platform-monitor","space-monitor"]);
const deliveryFilterKeys = ["channelId","flowName","status","start","end","pageSize"];
const monitorFilterKeys = ["spaceId","flowName","kind","severity","status","from","until"];
const routeFilters = (params,keys) => Object.fromEntries(keys.filter(key => params.has("filter-" + key))
  .map(key => [key,params.get("filter-" + key)]));
let restoringRoute = false;
history.scrollRestoration = "manual";

function readRoute() {
  const [view,query] = location.hash.slice(1).split("?");
  const link = new URLSearchParams(location.search);
  if (!view && link.get("task")) return {view:"detail",params:new URLSearchParams({id:link.get("task"),space:link.get("space") || ""}),saved:history.state};
  return {view:routes.has(view) ? view : "home",params:new URLSearchParams(query),saved:history.state};
}

function writeRoute(replace = false, from = "") {
  if (restoringRoute || !state.user || !routes.has(state.view)) return;
  if (state.view === "editor" && !state.draft?.id) return;
  const params = new URLSearchParams();
  const project = state.view === "detail" ? state.run.projectId || state.space?.id : state.space?.id;
  if (project) params.set("space",project);
  if (state.view === "home") {
    if (state.appId) params.set("app",state.appId);
    if (state.homeTab === "mine") params.set("tab","mine");
  }
  if (state.view === "editor") params.set("id",state.draft.id);
  if (state.view === "detail") params.set("id",state.run.id);
  for (const [key,value] of Object.entries(localFilters(localFilterKey(state.view)))) {
    if (value) params.set("list-" + key,value);
  }
  if (state.view === "webhooks" && state.triggerTab !== "webhook") params.set("tab",state.triggerTab);
  if (["resources","platform-resources"].includes(state.view) && state.resourceTab !== Object.keys(resourceKinds)[0]) params.set("tab",state.resourceTab);
  let operationFilters;
  if (state.view === "outbound" && state.outboundTab === "deliveries") {
    params.set("tab","deliveries");
    operationFilters = state.deliverySearch?.filters;
  }
  if (state.view.endsWith("-monitor")) {
    if (state.monitorTab !== "alerts") params.set("tab",state.monitorTab);
    if (state.monitorTab !== "rules") operationFilters = state.monitorFilters;
  }
  if (state.view === "detail" && state.runDetailTab !== "records") params.set("tab",state.runDetailTab);
  for (const [key,value] of Object.entries(operationFilters || {})) if (value) params.set("filter-" + key,value);
  const page = reviewViews.includes(currentReview()) ? listState() : null;
  if (page) {
    for (const [key,value] of Object.entries(page.filters)) if (value) params.set(key,value);
    const before = page.cursors.at(-1);
    if (before) params.set("before",before);
  }
  const hash = "#" + state.view + (params.size ? "?" + params : "");
  const current = history.state;
  const same = hash === location.hash;
  const previousSource = state.view === "detail" && (replace || same) && current?.route?.startsWith("#detail")
    ? current.from : "";
  const data = {route:hash,cursors:page?.cursors,from:from || previousSource,scroll:0,tableScroll:0};
  if (replace || same) history.replaceState(data,"",hash);
  else {
    if (current?.route === location.hash) history.replaceState({...current,scroll:scrollY,tableScroll:app.querySelector(".list,.member-list")?.scrollTop || 0},"");
    history.pushState(data,"",hash);
  }
}

async function restoreRoute({view, params, saved}) {
  restoringRoute = true;
  try {
    const project = params.get("space");
    const authorizedSpace = !project || state.spaces.some(space => space.id === project);
    if (project && authorizedSpace && state.space?.id !== project) await loadSpace(project);
    if (!authorizedSpace && view !== "detail" && !view.startsWith("platform-")) throw new Error("无法打开此空间，请检查访问权限。");
    const appID = params.get("app");
    if (view === "home") {
      state.appId = state.apps.some(app => app.id === appID) ? appID : "";
      state.homeTab = params.get("tab") === "mine" ? "mine" : "todo";
    }
    const review = view === "home" ? "home-" + state.homeTab : view;
    if (reviewViews.includes(review)) {
      const page = state.review[review] = {cursors:[""],result:null,error:"",loading:false};
      page.filters = {pageSize:"20"};
      for (const key of listFields[review]) if (params.has(key)) page.filters[key] = params.get(key);
      const before = params.get("before");
      page.cursors = saved?.route === location.hash && saved.cursors?.length ? [...saved.cursors] : before ? ["",before] : [""];
    }
    const filters = {};
    for (const key of localFilterKeys) if (params.has("list-" + key)) filters[key] = params.get("list-" + key);
    if (view === "webhooks") state.triggerTab = params.get("tab") === "schedule" ? "schedule" : "webhook";
    state.localFilters[localFilterKey(view)] = filters;
    if (view === "detail" && params.has("id")) {
      const tab = params.get("tab");
      await showRun(params.get("id"),saved?.from || "home",null,["application","decisions"].includes(tab) ? tab : "records");
    }
    else if (view === "editor" && params.has("id")) {
      await navigateTo("flows");
      await actions["edit-flow"](params.get("id"));
      if (state.view !== "editor") throw new Error("无法打开此流程，请检查访问权限。");
    } else {
      await navigateTo(view);
      if (view.endsWith("-monitor") && params.has("alert")) await actions["monitor-alert"](params.get("alert"));
      const tab = params.get("tab");
      if (view === "outbound" && tab === "deliveries") await actions["outbound-restore"](routeFilters(params,deliveryFilterKeys));
      if (view.endsWith("-monitor")) {
        const filters = routeFilters(params,monitorFilterKeys);
        if (tab || Object.keys(filters).length) await actions["monitor-restore"]({tab,filters});
      }
      if (["resources","platform-resources"].includes(view) && Object.hasOwn(resourceKinds,tab)) {
        state.resourceTab = tab;
        render();
      }
    }
    if (saved?.scroll || saved?.tableScroll) requestAnimationFrame(() => {
      window.scrollTo(0,saved.scroll || 0);
      const table = app.querySelector(".list,.member-list");
      if (table) table.scrollTop = saved.tableScroll || 0;
    });
  } catch (error) {
    frame("home");
    setNotice("",error.message);
  } finally {
    restoringRoute = false;
    if (history.state?.route !== location.hash || !location.hash.startsWith("#" + state.view)) writeRoute(true);
  }
}

function frame(view, {from = "", push = true} = {}) {
  if (view === "editor" || view === "submission") window.addEventListener("beforeunload",warnUnsavedDraft);
  else window.removeEventListener("beforeunload",warnUnsavedDraft);
  state.view = view;
  state.error = "";
  state.retryNavigation = "";
  workSidebar?.closeOverlay();
  writeRoute(!push,from);
  render();
  document.querySelector("#content")?.focus();
  if (view === "home" && state.space) {
    const page = listState();
    if (!page.result && !page.loading) return loadReview();
  }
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

function saveBeforeLeaving(next, onCancel) {
  if (hasUnsavedSubmission()) {
    const view = state.submission;
    const item = dialog("离开表单？","<p>离开后，本次填写和选中的附件会清空。</p>","放弃并离开",async () => {
      view.dirty = false;
      await next();
    });
    item.addEventListener("close",() => { if (view.dirty) onCancel?.(); },{once:true});
    return;
  }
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
  const flows = state.flows.filter(flow => flow.version);
  const selected = new Set(existing.columns ?? ["updatedAt"]);
  const item = dialog(existing.id ? "编辑工作台" : "新建工作台",
    field("app-name","工作台名称",{value:existing.name,required:true}) +
    field("app-description","说明",{value:existing.description, extra:'maxlength="200"'}) +
    `<fieldset><legend>可发起的流程</legend>${flows.map(flow => `<label class="check"><input type="checkbox" name="flow" value="${e(flow.id)}" ${existing.flows?.includes(flow.id) ? "checked" : ""}>${e(flow.publishedName || flow.name)}</label>`).join("") || '<p class="muted">先发布流程。</p>'}</fieldset>
    <fieldset><legend>任务列表附加列</legend>
      <p class="field-help">切换到此工作台后显示。可选系统字段和已选流程的表单字段。</p>
      <div data-app-columns></div><p class="field-help" data-column-limit role="status"></p>
      <p class="muted" data-column-preview></p></fieldset>`,
    "保存", async form => {
      const data = new FormData(form);
      const columns = [...selected].filter(key => data.getAll("column").includes(key));
      await request("/apps","POST",{id:existing.id || "",projectId:state.space.id,name:data.get("app-name"),
        description:data.get("app-description"),flows:data.getAll("flow"),columns});
      const apps = await request("/apps" + spaceParams());
      state.apps = apps;
      render();
      setNotice("工作台已保存");
    });
  const form = item.querySelector("form");
  const choices = () => {
    const ids = new FormData(form).getAll("flow");
    const columns = new Map(Object.entries(columnNames));
    const legacy = new Map();
    for (const flow of flows.filter(flow => ids.includes(flow.id))) {
      for (const field of flow.publishedFields || []) {
        if (["document","attachment"].includes(field.type)) continue;
        columns.set("field:" + flow.id + ":" + field.key,field.label + " · " + (flow.publishedName || flow.name));
        const key = "field:" + field.key;
        if (selected.has(key)) {
          const labels = legacy.get(key) || new Set();
          labels.add(field.label);
          legacy.set(key,labels);
        }
      }
    }
    for (const [key,labels] of legacy) columns.set(key,[...labels].join(" / ") + "（原配置）");
    return columns;
  };
  const controls = form.querySelector("[data-app-columns]");
  function updatePreview(columns) {
    const count = selected.size;
    form.querySelector("[data-column-limit]").textContent = `已选 ${count} / 8 列`;
    form.querySelector("[data-column-preview]").textContent = ["任务","状态","来源",...[...selected].map(id => columns.get(id)),"操作"].join(" → ");
    for (const input of controls.querySelectorAll("input")) input.disabled = count >= 8 && !input.checked;
  }
  function updateColumns() {
    const columns = choices();
    for (const id of selected) if (!columns.has(id)) selected.delete(id);
    controls.innerHTML = [...columns].map(([key,name]) => `<label class="check"><input type="checkbox" name="column"
      value="${e(key)}" ${selected.has(key) ? "checked" : ""}>${e(name)}</label>`).join("");
    updatePreview(columns);
  }
  form.addEventListener("change",event => {
    if (event.target.name === "flow") updateColumns();
    if (event.target.name === "column") {
      if (event.target.checked) selected.add(event.target.value);
      else selected.delete(event.target.value);
      updatePreview(choices());
    }
  });
  updateColumns();
}

function openSubmission(view) {
  state.submission = {...view,from:state.view,keys:new Map(),route:location.hash,history:history.state};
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

async function startSubmission(flow) {
  if (!canStart() || !flow) return;
  const spaceId = state.space.id;
  const selected = await request("/apps/" + path(flow.appId) + "/workflows");
  if (spaceId !== state.space?.id) return;
  const release = (selected.workflows || []).find(item => item.id === flow.id + "-v" + item.version);
  if (!release) throw new Error("此流程暂时无法发起，请刷新后重试。");
  openSubmission({
    title:"发起任务", submitLabel:"提交", caption:`${release.name} · v${release.version}`, releases:[release],
    send:async (_, {input}, key) => {
      const created = await request("/runs","POST",{appId:flow.appId,releaseId:release.id,input},key);
      if (state.space?.id === spaceId) {
        state.recentFlows = [flow.id,...state.recentFlows.filter(id => id !== flow.id)];
        delete state.review["home-mine"];
      }
      return created;
    },
  });
}

function launchDialog() {
  if (!canStart()) return;
  const flows = launchFlows();
  let choices = flows, chosen;
  const item = dialog("发起任务",field("workflow-search","搜索流程",{type:"search",hideLabel:true,
    extra:'placeholder="搜索流程名称" maxlength="160" autofocus'}) +
    '<ul class="launch-choices" aria-label="可发起的流程"></ul>',
  "继续",() => (chosen || choices.length === 1) ? startSubmission(chosen || choices[0]) : false,
  {blockDismissWhileSubmitting:true});
  const form = item.querySelector("form");
  const submit = form.querySelector('[type="submit"]');
  submit.hidden = true;
  const search = form.elements["workflow-search"];
  const list = form.querySelector(".launch-choices");
  const update = () => {
    const query = search.value.trim().toLocaleLowerCase().split(/\s+/);
    choices = flows.filter(flow => query.every(word => flow.name.toLocaleLowerCase().includes(word)));
    list.innerHTML = choices.map(flow => `<li><button type="button" data-flow="${e(flow.id)}">${e(flow.name)}${icon("right")}</button></li>`).join("") ||
      '<li class="muted">没有符合条件的流程</li>';
  };
  search.addEventListener("input",() => {
    chosen = null;
    update();
  });
  list.addEventListener("click",event => {
    const button = event.target.closest("[data-flow]");
    if (!button || submit.disabled) return;
    chosen = choices.find(flow => flow.id === button.dataset.flow);
    form.requestSubmit(submit);
  });
  update();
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
  state.resourceTab = kind || Object.keys(resourceKinds)[0];
  frame("resources");
}

function platformResourceDialog(kind, existing = {}) {
  const config = {...existing.connection,kind,name:existing.name};
  const item = dialog((existing.id ? "编辑 " : "注册 ") + resourceKinds[kind],
    connectionFields(config) +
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
      next.connection = Object.fromEntries(["endpoint","method","operation","model","secretEnv","statusEndpoint"]
        .filter(key => formData.has(key)).map(key => [key,formData.get(key)]));
      await request("/platform/resources","POST",next);
      state.platformResources = await request("/platform/resources");
      render();
      setNotice("共享资源已保存");
    },{resourceForm:true});
  const form = item.querySelector("form");
  showConnectionFields(form);
  bindPlatformResourceForm(form);
}

function managedResource(id) {
  return state.resources.connections.find(item => item.id === id);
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
  const title = (existing.id ? "编辑 " : "注册 ") + resourceKinds[existing.kind];
  const base = resourcePath();
  const item = dialog(title, connectionFields(existing,state.user.platformAdmin),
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
  showConnectionFields(item.querySelector("form"));
}

function resourceLifecycle(type, id, action) {
  const item = state.resources.connections.find(resource => resource.id === id);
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
  writeRoute(true);
}

function activateTriggerTab(tab) {
  state.triggerTab = tab.dataset.id;
  selectContentTab(tab);
  writeRoute(true);
}

function reviewChoices() {
  const page = listState("home-todo");
  if (page.loading || page.error) return [];
  return (page.result?.items || []).flatMap(run =>
    run.version && run.canReview && run.projectId === state.space?.id
      ? (run.reviewItems || []).map(gate => ({run,gate})) : []);
}

// Keep personal review, node outcome and workflow completion distinct.
function approvalOutcome(item) {
  const returned = item.action === "return";
  if (item.status === "voted") return {
    label:"已审核", tone:"reviewed",
    detail:item.remaining > 0 ? `会签还需 ${item.remaining} 人审核` : "会签意见已记录",
  };
  if (item.status === "applied") return {label:returned ? "已退回补件" : "节点已通过",tone:returned ? "returned" : "passed"};
  if (item.status === "pending") return {label:returned ? "退回待生效" : "批准待生效",tone:"pending",detail:"决定已保存，无需重复提交"};
  if (item.status === "failed") return {label:"未完成",tone:"failed",detail:item.error || "请刷新待办后核对"};
  return {label:"待核对",tone:"pending",detail:"未收到明确结果，请先查看审批记录"};
}

function showBatchReceipt(choices,items,action) {
  const counts = new Map();
  const rows = choices.map(({run,gate},i) => {
    const result = items?.[i];
    const item = result?.runId===run.id && result.nodeId===gate.nodeId ? result : {};
    const outcome = approvalOutcome({action,...item});
    counts.set(outcome.label,(counts.get(outcome.label)||0)+1);
    const principal = state.catalog.members.find(user=>user.id===gate.principalId)?.name || "成员 " + gate.principalId;
    return `<li>
      <div class="receipt-line"><strong>${e(run.name)}</strong><span data-outcome="${outcome.tone}">${outcome.label}</span></div>
      <div>${e(gate.name)} · 发起人 ${e(personName(run.originator,run.ownerId))}</div>
      ${gate.proxy ? `<div class="muted">代 ${e(principal)} 审批</div>` : ""}
      ${outcome.detail ? `<div class="receipt-note">${e(outcome.detail)}</div>` : ""}
      <div class="receipt-line muted"><a href="?task=${path(run.id)}&amp;space=${path(run.projectId)}" target="_blank" rel="noopener" aria-label="查看任务 ${e(run.id)}">任务 …${e(run.id.slice(-8))}</a>
      ${item.decidedAt ? `<time datetime="${e(item.decidedAt)}">${e(time(item.decidedAt))}</time>` : ""}</div>
    </li>`;
  });
  const summary = [...counts].map(([label,n])=>`<span>${label} ${n} 项</span>`).join("");
  const receipt = dialog("审批结果",`<p class="receipt-summary">${summary}</p>
    <ul class="approval-receipt">${rows.join("")}</ul>`,"关闭",()=>{});
  receipt.querySelector("[data-close]").remove();
}

function decisionHistory(run) {
  return (run.decisions || []).map(item => {
    const node = run.nodes?.find(n=>n.id===item.nodeId);
    const outcome = approvalOutcome({...item,status:item.partial?"voted":item.applied?"applied":"pending"});
    const label = item.automatic ? (item.partial ? "已自动审核" : item.applied ? "自动通过" : "自动审批中") : outcome.label;
    const acting = item.principalId && item.principalId!==item.actorId ? " 代 " + personName(item.principal,item.principalId) : "";
    return `<li><div><strong>${e(node?.name || item.nodeId)} · ${label}</strong>
      <p class="muted">第 ${e(item.attempt)} 次运行 · ${e(personName(item.actor,item.actorId)+acting)}</p>
      ${item.note ? `<p>${e(item.note)}</p>` : ""}</div>
      <time class="muted" datetime="${e(item.createdAt)}">${e(time(item.createdAt))}</time></li>`;
  }).join("");
}

function batchApproval() {
  const choices = reviewChoices(), project = state.space.id;
  if (!choices.length) return;
  const labels = choices.map(({run,gate}) =>
    `${run.name} · ${gate.name} · ${personName(run.originator,run.ownerId)} · ${run.id.slice(-8)}${gate.proxy ? " · 代 " + (state.catalog.members.find(user=>user.id===gate.principalId)?.name || "成员 " + gate.principalId) + " 审批" : ""}`);
  const panel = dialog("批量审批",
    `<p class="muted">当前页共 ${choices.length} 个审批节点，每次最多 50 个。各项独立处理。</p>
     <label class="check"><input type="checkbox" id="batch-all">全选本页</label>
     <div class="approval-options">${labels.map((text,i) =>
        `<label class="check"><input type="checkbox" name="gate" value="${i}">${e(text)}</label>`).join("")}</div>` +
    field("batch-action","处理方式",{options:opt("approve","批准")+opt("return","退回")}) +
    field("batch-note","统一意见",{type:"textarea",extra:'maxlength="1000"',help:"退回时须填写原因，相关任务将退回补件。"}),
    "确认批准",async (form,modal) => {
      const data = new FormData(form), indexes = data.getAll("gate").map(Number);
      const action = data.get("batch-action"), note = data.get("batch-note").trim();
      if (!indexes.length || indexes.length > 50) throw new Error("请选择 1–50 个节点");
      if (action === "return" && !note) throw new Error("请填写退回原因");
      let result;
      try {
        result = await request("/spaces/" + path(project) + "/decisions","POST",{
          action,note,items:indexes.map(i => choices[i].gate),
        });
      } catch (error) {
        // A disconnected request can leave only some decisions committed.
        if (error.status && error.status < 500) throw error;
      }
      modal.close();
      showBatchReceipt(indexes.map(i=>choices[i]),result?.items,action);
      if (state.space?.id === project) await loadReview("home-todo");
      return false;
    },{blockDismissWhileSubmitting:true,pendingLabel:"正在处理…"});
  const all = panel.querySelector("#batch-all"), inputs = [...panel.querySelectorAll('[name="gate"]')];
  all.disabled = inputs.length > 50;
  const update = event => {
    if (event?.target === all) for (const input of inputs) input.checked = all.checked;
    const count = inputs.filter(input=>input.checked).length;
    all.indeterminate = count > 0 && count < inputs.length;
    all.checked = count === inputs.length;
    const submit = panel.querySelector('[type="submit"]');
    submit.disabled = !count || count > 50;
    submit.textContent = "确认" + (panel.querySelector("#batch-action").value === "return" ? "退回" : "批准") + " " + count + " 项";
  };
  panel.addEventListener("change",update);
  update();
}

async function editDelegation() {
  const space = state.space;
  const endpoint = "/spaces/" + path(space.id) + "/delegation";
  const [saved,catalog] = await Promise.all([request(endpoint),request("/spaces/" + path(space.id) + "/catalog")]);
  if (state.space?.id !== space.id) return;
  const active = saved.delegateId && Date.parse(saved.endsAt)>Date.now();
  const people = catalog.members.filter(user => user.id !== state.user.id);
  const panel = dialog("审批代理",`<p class="muted">${e(space.name)} · 有效期内，代理人可以查看和处理你的正式待办。你仍可处理，首个决定生效。代理权不能转授。</p>` +
    field("proxy-person","代理人",{options:opt("","请选择") + people.map(user => opt(user.id,user.name,saved.delegateId)).join(""),required:true}) +
    field("proxy-start","开始时间",{type:"datetime-local",value:localInput(active?saved.startsAt:Date.now()),required:true}) +
    field("proxy-end","结束时间",{type:"datetime-local",value:localInput(active?saved.endsAt:Date.now()+86400000),required:true,help:"使用当前设备时区。到期后自动失效。"}) +
    (active ? button("撤销代理","revoke-proxy",{kind:"text"}) : ""),
    active ? "保存修改" : "设置代理", async form => {
      const data = new FormData(form);
      await request(endpoint,"PUT",{delegateId:Number(data.get("proxy-person")),
        startsAt:new Date(data.get("proxy-start")).toISOString(),endsAt:new Date(data.get("proxy-end")).toISOString()});
      setNotice("已保存审批代理");
    },{blockDismissWhileSubmitting:true});
  panel.querySelector('[data-action="revoke-proxy"]')?.addEventListener("click",async event => {
    const submit = panel.querySelector('[type="submit"]');
    if (submit.disabled) return;
    event.target.disabled = submit.disabled = true;
    try {
      await request(endpoint,"DELETE");
      panel.close();
      setNotice("已撤销代理，已处理记录保留");
    } catch (error) {
      panel.querySelector(".dialog-error").textContent = error.message;
      event.target.disabled = submit.disabled = false;
    }
  });
}

function remindApproval(id) {
  const run = state.run, node = run.nodes.find(item=>item.id===id);
  if (!node?.pendingIds?.length) return;
  dialog("催办审批",`<p>${e(run.name)} · ${e(node.name)}</p><p class="muted">向尚未处理的审批人和有效代理人发送站内通知。同一节点每 10 分钟可催办一次。</p>`,
    "发送催办",async () => {
      const result = await request("/runs/" + path(run.id) + "/remind","POST",{attempt:run.attempt,nodeId:id,nodeAttempt:node.attempt});
      setNotice(`已向 ${result.notified} 人发送站内催办`);
    },{blockDismissWhileSubmitting:true,pendingLabel:"正在发送…"});
}

function stepDecision(action, nodeId) {
  const run = state.run;
  const node = run.nodes.find(item => item.id === nodeId);
  dialog(action === "approve" ? "批准任务" : "退回任务",
    `<p class="decision-context">${e(run.name)} · ${e(node.name)}</p>` +
    field("decision-note",action === "return" ? "退回原因（必填）" : "审批意见（选填）",{type:"textarea",required:action === "return",extra:'maxlength="1000"'}),
    action === "approve" ? "批准" : "退回", async form => {
      let saved;
      try {
        saved = await request("/runs/" + path(run.id) + "/decision","POST",{
          nodeId, action, principalId:node.principalId, note:new FormData(form).get("decision-note"), attempt:run.attempt, nodeAttempt:node.attempt,
        });
      } catch (error) {
        if (error.status && error.status < 500) throw error;
        throw new Error("暂时无法确认审批是否生效，请先查看审批记录再决定是否重试。");
      }
      const decision = saved?.decisions?.find(item => item.actorId===state.user.id && item.action===action &&
        (item.id===`${run.id}:${run.attempt}:${nodeId}:${node.attempt}` || item.id?.startsWith(`${run.id}:${run.attempt}:${nodeId}:${node.attempt}@`)));
      const updated = saved?.nodes?.find(n=>n.id===nodeId);
      const outcome = approvalOutcome({action,status:decision?.partial?"voted":decision?.applied?"applied":decision?"pending":"unknown",
        remaining:updated?.pendingIds?.length});
      const feedback = [outcome.label,outcome.detail].filter(Boolean).join("，");
      try { await showRun(run.id); }
      catch { setNotice("",feedback + "。详情刷新失败，请重新打开任务核对。"); return; }
      setNotice(feedback);
    },{blockDismissWhileSubmitting:true,pendingLabel:action === "approve" ? "正在批准…" : "正在退回…"});
}

async function refreshGovernanceSpaces(source) {
  state.spaces = await request("/spaces");
  const current = state.spaces.find(item => item.id === state.space?.id);
  if (current) {
    state.space = current;
  }
  else await loadSpace(state.spaces[0]?.id);
  if (source === "platform") {
    state.platformSpaces = await request("/platform/spaces");
    frame("platform-spaces");
  } else {
    if (current?.manage) state.members = await request("/spaces/" + path(current.id) + "/members");
    frame(current && current.manage ? "space-settings" : "home");
  }
}

let navigationID = 0;

async function navigateTo(id) {
  const ticket = ++navigationID;
  if (id.startsWith("platform-") && !state.user.platformAdmin) throw new Error("需要平台管理员权限。");
  if (["members","space-settings","space-handover","space-audit","apps","webhooks","resources","outbound","space-monitor"].includes(id) && !managesSpace()) {
    throw new Error("需要空间管理员权限。");
  }
  if (id === "flows" && !canDesign()) throw new Error("没有流程设计权限。");
  if (!state.space && !id.startsWith("platform-") && id !== "profile") return frame("home");
  const space = state.space?.id;
  const base = "/spaces/" + path(space || "");
  const next = {};
  try {
    if (id === "outbound") {
      [next.outbound,next.allowedChannels,next.flows,next.members] = await Promise.all([
        request(base + "/outbound"),request(base + "/notification-channels"),request("/flows" + spaceParams()),request(base + "/members"),
      ]);
      next.outboundTab = "settings";
      next.deliverySearch = newDeliverySearch();
    }
    if (id === "platform-channels") [next.channels,next.platformSpaces] = await Promise.all([
      request("/platform/notification-channels"),request("/platform/spaces"),
    ]);
    if (id === "platform-monitor" || id === "space-monitor") {
      const monitor = id === "platform-monitor" ? "/platform/monitor" : base + "/monitor";
      [next.monitor,next.monitorSpaces] = await Promise.all([
        request(monitor + "?kind=runtime"),id === "platform-monitor" ? request("/platform/spaces") : state.spaces,
      ]);
      next.monitorTab = "alerts";
      next.monitorRules = null;
      next.monitorFilters = {kind:"runtime"};
      next.monitorTabFilters = {};
      next.monitorCursors = [""];
    }
    if (id === "resources") {
      [next.resources,next.catalog] = await Promise.all([request(base + "/resources"),request(base + "/catalog")]);
      next.resourceKind = "";
      next.resourceTab = Object.keys(resourceKinds)[0];
    }
    if (id === "platform-resources") {
      next.platformResources = await request("/platform/resources");
      next.resourceTab = Object.keys(resourceKinds)[0];
    }
    if (id === "platform-users") next.platformUsers = await request("/platform/users");
    if (id === "platform-spaces" || id === "platform-audit") next.platformSpaces = await request("/platform/spaces");
    if (["members","space-settings","space-handover"].includes(id)) {
      [next.members,next.approvals] = await Promise.all([
        request(base + "/members"), id === "space-handover" ? request(base + "/approvals") : [],
      ]);
    }
    if (id === "webhooks") [next.webhooks,next.schedules,next.flows] = await Promise.all([
      request(webhooksPath(space)),request(schedulesPath(space)),request("/flows" + spaceParams() + "&publishedFields=true"),
    ]);
    if (id === "apps" && activeSpace()) next.flows = await request("/flows" + spaceParams() + "&publishedFields=true");
    if (id === "flows") next.flows = (await request("/flows" + spaceParams())) ?? [];
  } catch (error) {
    if (ticket === navigationID) throw error;
    return;
  }
  if (ticket !== navigationID || space !== state.space?.id) return;
  Object.assign(state,next);
  await frame(id);
  if (reviewViews.includes(id)) await loadReview(id);
}

async function navigateWithFeedback(id) {
  const current = state.view;
  const notice = document.querySelector("#notices");
  if (notice) notice.innerHTML = '<p class="notice" role="status">正在加载…</p>';
  try {
    await navigateTo(id);
  } catch (error) {
    if (state.view !== current) return;
    state.error = error.message;
    state.retryNavigation = id;
    const spot = document.querySelector("#notices");
    if (spot) spot.innerHTML = notices();
  }
}

async function copyText(value, label) {
  try {
    await navigator.clipboard.writeText(value);
    setNotice(label + "已复制");
  } catch {
    const item = dialog("复制" + label,field("copy-value",label,{value,extra:"readonly"}),"关闭",() => {});
    const input = item.querySelector("#copy-value");
    input.select();
  }
}

async function changeReview(update, reveal = false) {
  const view = currentReview();
  const page = listState(view);
  update(page);
  writeRoute(true);
  await loadReview(view);
  if (reveal && compactViewport.matches && currentReview() === view && listState(view) === page) {
    const results = app.querySelector(".review-results");
    results?.focus({preventScroll:true});
    results?.scrollIntoView({block:"start"});
  }
}

const actions = {
  "batch-approval": batchApproval,
  "edit-delegation": editDelegation,
  "remind-approval": remindApproval,
  ...governanceActions({state,dialog,render,notice:setNotice,refreshSpaces:refreshGovernanceSpaces,login,saveDraft}),
  "copy-receipt": (_,element) => copyText(element.dataset.receipt,"编号"),
  "copy-run-link": () => copyText(location.href,"链接"),
  "toggle-review-advanced": (_,control) => {
    const open = control.getAttribute("aria-expanded") !== "true";
    control.setAttribute("aria-expanded",String(open));
    if (open) app.querySelector(".review-advanced :is(input,select)")?.focus({preventScroll:true});
  },
  "clear-review": () => changeReview(page => { page.filters = {pageSize:page.filters.pageSize}; page.cursors = [""]; }, true),
  "reload-review": () => loadReview(),
  "review-previous": () => changeReview(page => { if (page.cursors.length > 1) page.cursors.pop(); }, true),
  "review-next": () => changeReview(page => { if (page.result?.next) page.cursors.push(page.result.next); }, true),
  "clear-local": id => { delete state.localFilters[id]; writeRoute(true); render(); },
  "toggle-login": () => { frame(state.view === "register" ? "login" : "register"); },
  "toggle-theme": () => {
    const theme = themeMeta.content === "dark" ? "light" : "dark";
    applyTheme(theme);
    try { localStorage.setItem(themeKey,theme); } catch { /* This page still uses the chosen theme. */ }
  },
  logout: () => saveBeforeLeaving(async () => {
    await request("/api/auth/logout","POST",{});
    history.replaceState(null,"",location.pathname + location.search);
    await login();
  }),
  navigate: id => saveBeforeLeaving(() => navigateWithFeedback(id)),
  "home-tab": async id => {
    if (id === state.homeTab) return;
    state.homeTab = id;
    await frame("home");
    if (state.view === "home" && state.homeTab === id) app.querySelector('.home-tabs [aria-selected="true"]')?.focus({preventScroll:true});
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
  "flow-runs": id => {
    listState("runs").filters = {pageSize:"20",flowId:id,spaceId:state.space.id};
    listState("runs").cursors = [""];
    return navigateTo("runs");
  },
  "reassign-run": async () => {
    const run = state.run;
    const seats = (run.assignments || []).filter(row => row.nodeId === currentRunNode(run.nodes,state.runNode)?.id);
    if (!seats.length) return;
    const catalog = await request(resourcePath() + "/catalog");
    if (state.run !== run) return;
    const people = catalog.members.filter(user => !seats.some(item => item.assigneeId === user.id) && user.id !== run.ownerId);
    const target = seats.length < 2 ? "" : field("seat","原审批人",{options:seats.map((seat,i)=>opt(i,catalog.members.find(user=>user.id===seat.assigneeId)?.name || String(seat.assigneeId))).join("")});
    dialog("转派审批",target + field("userId","新审批人",{required:true,options:opt("","请选择") +
      people.map(user => opt(user.id,user.name)).join("")}) +
      field("reason","转派原因",{required:true,extra:'maxlength="100"'}),"转派",async form => {
      const data = new FormData(form);
      const item = seats[Number(data.get("seat") || 0)];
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
  "new-connection": kind => resourceDialog("connections",{kind}),
  "edit-connection": id => resourceDialog("connections",state.resources.connections.find(item => item.id === id)),
  "void-connection": id => resourceLifecycle("connection",id,"void"),
  "delete-connection": id => resourceLifecycle("connection",id,"delete"),
  "locate-run-node": id => {
    if (state.run?.nodes?.find(node => node.id === id)?.subflowId) state.expandedSubflowRun = state.run.id;
    actions["select-run-node"](id);
    document.querySelector('#run-canvas .node[aria-pressed="true"]')?.scrollIntoView({block:"nearest",inline:"center"});
  },
  "select-run-node": id => {
    const scroll = document.getElementById("run-canvas")?.scrollLeft;
    state.runNode = id;
    state.runDetailTab = "records";
    writeRoute(true);
    state.results.openPrevious = "";
    state.results.expandedDescription = "";
    render();
    const canvas = document.getElementById("run-canvas");
    if (canvas) canvas.scrollLeft = scroll;
    canvas?.querySelector('[aria-pressed="true"]')?.focus({preventScroll:true});
  },
  "back-run": () => {
    if (state.runBack === "editor" && state.draft) {
      if (history.state?.from === "editor") return history.back();
      return frame("editor");
    }
    if (history.state?.from && history.length > 1) return history.back();
    return actions.navigate(["home","runs","inbox","notifications","webhooks","space-handover","outbound"].includes(state.runBack) ? state.runBack : (state.run.isOwner ? "runs" : "inbox"));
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
  ...workflowExtraActions({state,dialog,render,notice:setNotice,openFlowEditor,refreshNewFlowCatalog,writeRoute}),
  ...operationsActions({state,dialog,render,notice:setNotice,writeRoute}),
  "new-schedule": newSchedule,
  "schedule-detail": showScheduleDetail,
  "schedule-status": changeScheduleStatus,
  "read-notification": async id => {
    const projectID = state.space.id;
    const page = listState("notifications");
    const notice = page.result?.items.find(item => String(item.id) === id);
    if (!notice) return;
    const markRead = !notice.readAt && activeSpace();
    if (markRead) await request(notificationsPath(projectID) + "/" + path(id) + "/read","POST",{});
    if (state.space?.id !== projectID || state.view !== "notifications") return;
    if (markRead) {
      notice.readAt = new Date().toISOString();
      state.unread = Math.max(0,state.unread - 1);
    }
    await showRun(notice.runId,"notifications");
  },
  "read-all-notifications": async () => {
    await request(notificationsPath(state.space.id) + "/read-all","POST",{});
    await changeReview(page => { page.cursors = [""]; });
    setNotice("通知已全部标为已读");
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
  "save-flow": () => withEditorOperation(async () => {
    await saveDraft();
    writeRoute();
    await refreshLists();
    render();
    setNotice("草稿已保存");
  }),
  "check-publish": () => {
    const issues = flowProblems(state.draft,state.catalog);
    if (!issues.length) return actions.publish();
    const item = dialog("发布前检查",`<ul class="flow-issues">${issues.map((issue,index) =>
      `<li><button type="button" class="button text" data-issue="${index}">${e(issue.label)}</button></li>`).join("")}</ul>`,
    "关闭",() => {});
    item.addEventListener("click",event => {
      const control = event.target.closest("[data-issue]");
      if (!control) return;
      const issue = issues[Number(control.dataset.issue)];
      if (issue.node) state.selected = issue.node;
      state.tab = issue.target.startsWith("field-") ? "form" : "nodes";
      item.close();
      render();
      requestAnimationFrame(() => {
        const target = document.getElementById(issue.target === "name" ? "flow-name" : issue.target) ||
          (issue.target === "canvas" ? document.querySelector(".toolbox button") : null);
        target?.focus();
      });
    });
  },
  publish: () => withEditorOperation(async () => {
    const saved = await saveDraft();
    const release = await request("/flows/" + path(saved.id) + "/publish","POST",{revision:saved.revision});
    state.draft.version = release.number;
    state.draft.publishedRevision = state.draft.revision;
    writeRoute();
    await refreshLists();
    render(); setNotice(`已发布 v${release.number}`);
  }),
  trial: () => withEditorOperation(async () => {
    const saved = await saveDraft();
    writeRoute();
    openSubmission({
      title:"试跑草稿", caption:saved.name, submitLabel:"开始试跑", releases:[saved],
      send:(_,{input},key) => request("/flows/" + path(saved.id) + "/test","POST",{input},key),
    });
  }),
  tab: id => { state.tab = id; render(); },
  "locate-node": () => {
    const node = document.querySelector('.node[aria-pressed="true"]');
    node?.scrollIntoView({block:"nearest",inline:"center"});
    node?.focus({preventScroll:true});
  },
  "preview-form": () => {
    const content = state.draft.fields.length ? `<fieldset class="form-preview-modes">
      <legend class="sr-only">预览尺寸</legend>
      <label><input type="radio" name="preview-size" value="desktop" checked>桌面</label>
      <label><input type="radio" name="preview-size" value="mobile">手机</label>
    </fieldset>
    <div class="form-preview-body"><div class="submission-fields">${renderSubmissionFields(state.draft.fields)}</div></div>` :
      empty("此流程无需填写内容");
    const item = dialog("发起表单预览",content,"关闭",() => {});
    item.classList.add("form-preview");
    item.querySelector("[data-close]").remove();
    item.querySelector('button[type="submit"]').formNoValidate = true;
  },
  "move-field": (id,element) => {
    const index = Number(id), next = index + Number(element.dataset.step);
    const fields = state.draft.fields;
    if (next < 0 || next >= fields.length) return;
    [fields[index],fields[next]] = [fields[next],fields[index]];
    render();
    document.querySelector("#field-label-" + next)?.focus({preventScroll:true});
  },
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
    const draft = state.draft;
    const node = draft?.nodes.find(item => item.id === state.selected);
    if (!node) return;
    const panel = dialog("移除节点",`<p>移除「${e(node.name)}」会同时断开与它相连的连线。</p>`,"移除",() => {
      if (state.draft !== draft || state.view !== "editor") return;
      draft.nodes = draft.nodes.filter(item => item.id !== node.id)
        .map(item => ({...item, after:item.after?.filter(id => id !== node.id)}));
      state.selected = draft.nodes.at(-1)?.id || "";
      render();
      panel.addEventListener("close",() => {
        const target = app.querySelector(".node[aria-pressed=true]") || app.querySelector(".toolbox button");
        target?.focus();
      },{once:true});
      loadSubflowConfig().catch(error => setNotice("",error.message));
    });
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
  start: launchDialog,
  "start-quick": id => startSubmission(launchFlows().find(flow => flow.id === id)),
  "back-submission": () => saveBeforeLeaving(() => {
    const from = state.submission.from;
    state.submission = null;
    frame(from);
  }),
  "view-run": id => showRun(id),
  "toggle-run-subflow": () => {
    if (!state.run) return;
    state.expandedSubflowRun = state.expandedSubflowRun === state.run.id ? "" : state.run.id;
    render();
    app.querySelector('[data-action="toggle-run-subflow"]')?.focus();
  },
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
  "toggle-run-description": (id,toggle) => {
    const content = document.getElementById("run-node-description");
    const expanded = content.dataset.expanded !== "true";
    state.results.expandedDescription = expanded ? id : "";
    content.dataset.expanded = String(expanded);
    toggle.setAttribute("aria-expanded",String(expanded));
    toggle.textContent = expanded ? "收起" : "展示全部";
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
  else if (list.classList.contains("monitor-tabs")) actions["monitor-tab"](tabs[next].dataset.id).catch(error => setNotice("",error.message));
  else if (list.classList.contains("outbound-tabs")) actions["outbound-tab"](tabs[next].dataset.id).catch(error => setNotice("",error.message));
  else if (list.classList.contains("home-tabs")) actions["home-tab"](tabs[next].dataset.id).catch(error => setNotice("",error.message));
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
    const result = action(element.dataset.id,element);
    element.disabled = true;
    await result;
  }
  catch (error) { setNotice("",error.message); }
  finally { element.disabled = false; }
});

app.addEventListener("submit", async event => {
  if (event.target.matches("[data-monitor-filters]")) {
    event.preventDefault();
    try { await actions["monitor-filter"](event.target); }
    catch (error) { setNotice("",error.message); }
    return;
  }
  const form = event.target;
  if (form.matches("[data-delivery-filters]")) {
    event.preventDefault();
    try { await actions["outbound-filter"](form); }
    catch (error) { setNotice("",error.message); }
    return;
  }
  if (form.id === "subflow-search-form") {
    event.preventDefault();
    await searchSubflows(form);
    return;
  }
  if (form.matches("[data-review-filter]")) {
    event.preventDefault();
    const filters = Object.fromEntries(new FormData(form));
    filters.pageSize ||= listState().filters.pageSize;
    const invalidDate = [form.elements.start, form.elements.end].find(input => input?.validity.badInput);
    const reversed = filters.start && filters.end && filters.start > filters.end;
    if (invalidDate || reversed) {
      const control = invalidDate || form.elements.end;
      const error = form.querySelector(".list-filter-error");
      form.querySelector(".review-more")?.setAttribute("aria-expanded","true");
      error.hidden = false;
      error.textContent = invalidDate ? "请填写有效的日期。" : "结束日期不能早于开始日期。";
      control.setAttribute("aria-invalid","true");
      control.setAttribute("aria-describedby",error.id);
      control.focus();
      return;
    }
    setNotice("");
    await changeReview(page => { page.filters = filters; page.cursors = [""]; },true);
    if (!compactViewport.matches) app.querySelector("[data-review-filter] [type=submit]")?.focus({preventScroll:true});
    return;
  }
  if (form.dataset.localFilter) {
    event.preventDefault();
    state.localFilters[form.dataset.localFilter] = Object.fromEntries(new FormData(form));
    writeRoute(true);
    render();
    document.querySelector(`[data-local-filter="${CSS.escape(form.dataset.localFilter)}"] [type="submit"]`)?.focus();
    return;
  }
  if (form.id !== "login") return;
  event.preventDefault();
  const submit = form.querySelector('[type="submit"]');
  submit.disabled = true;
  const data = new FormData(form);
  try {
    const signup = form.dataset.register === "true";
    if (signup) verifyPasswordConfirmation(form,"login-password","login-password-confirm");
    const credentials = {login:data.get("login-name"),password:data.get("login-password")};
    if (signup) credentials.confirmPassword = data.get("login-password-confirm");
    await request(signup ? "/api/auth/register" : "/api/auth/password","POST",credentials);
    setNotice(""); await login();
  } catch (error) { setNotice("",error.message); }
  finally { submit.disabled = false; }
});

const validSubflowQuery = value => [...value.trim()].length >= 2;

function closeSubflowOptions(form, restore = false) {
  const input = form.elements["subflow-search"];
  form.querySelector("#subflow-options").hidden = true;
  input.setAttribute("aria-expanded","false");
  input.removeAttribute("aria-activedescendant");
  if (restore) {
    input.value = form.dataset.selectedName;
    form.querySelector("[role=status]").textContent = "";
    form.querySelector("[type=submit]").disabled = form.getAttribute("aria-busy") === "true";
  }
}

async function searchSubflows(form) {
  const input = form.elements["subflow-search"];
  const query = input.value.trim();
  if (form.getAttribute("aria-busy") === "true") return;
  const status = form.querySelector("[role=status]");
  if (!validSubflowQuery(query)) {
    closeSubflowOptions(form);
    status.textContent = "输入至少 2 个字符后再搜索。";
    input.focus({preventScroll:true});
    return;
  }
  const draft = state.draft;
  const selected = state.selected;
  const submit = form.querySelector('[type="submit"]');
  const list = form.querySelector("#subflow-options");
  closeSubflowOptions(form);
  input.focus({preventScroll:true});
  form.setAttribute("aria-busy","true");
  submit.disabled = true;
  status.textContent = "搜索中…";
  const current = () => form.isConnected && state.draft === draft && state.selected === selected &&
    input.value.trim() === query && form.contains(document.activeElement);
  try {
    const scope = draft.id ? "?flowId=" + path(draft.id) : "";
    const catalog = await request("/spaces/" + path(draft.projectId) + "/catalog" + scope);
    if (!current()) return;
    const options = (catalog.subflows || []).filter(item =>
      item.active && item.flowId !== draft.id && item.flowName.toLowerCase().includes(query.toLowerCase()));
    state.catalog.subflows = catalog.subflows || [];
    list.innerHTML = options.map((item,index) => `<li id="subflow-option-${index}" role="option"
      aria-selected="false" data-release="${e(item.id)}">${e(item.flowName)}</li>`).join("");
    list.hidden = !options.length;
    input.setAttribute("aria-expanded",String(options.length > 0));
    const picker = list.parentElement;
    const bounds = picker.getBoundingClientRect();
    const viewportBottom = window.visualViewport ? window.visualViewport.offsetTop + window.visualViewport.height : innerHeight;
    picker.toggleAttribute("data-open-above",viewportBottom - bounds.bottom < list.offsetHeight + 8 && bounds.top > list.offsetHeight + 8);
    status.textContent = options.length ? `找到 ${options.length} 个流程` : "没有匹配的子流程";
  } catch (error) {
    if (current()) status.textContent = error.message;
  } finally {
    form.removeAttribute("aria-busy");
    submit.disabled = false;
  }
}

async function chooseSubflow(form, id) {
  if (form.getAttribute("aria-busy") === "true") return;
  const draft = state.draft;
  const node = draft?.nodes.find(item => item.id === state.selected);
  const target = state.catalog.subflows?.find(item => item.id === id);
  if (node?.type !== "subflow" || !target?.active || target.flowId === draft.id) return;
  const input = form.elements["subflow-search"];
  const status = form.querySelector("[role=status]");
  closeSubflowOptions(form);
  input.focus({preventScroll:true});
  form.setAttribute("aria-busy","true");
  status.textContent = "正在读取子流程…";
  try {
    const details = state.catalog.subflowDetails?.[id] ||
      await request("/spaces/" + path(draft.projectId) + "/subflows/" + path(id));
    if (!form.isConnected || state.draft !== draft || state.selected !== node.id) return;
    const previous = node.config;
    const previousFlow = state.catalog.subflows?.find(item => item.id === previous)?.flowId;
    node.config = id;
    if (previousFlow !== target.flowId) {
      node.mapping = {};
      node.constants = {};
      node.outputs = {};
    }
    (state.catalog.subflowDetails ||= {})[id] = details;
    await loadSubflowConfig(input.id,previous);
  } catch (error) {
    if (form.isConnected) status.textContent = error.message;
  } finally {
    form.removeAttribute("aria-busy");
    form.querySelector("[type=submit]").disabled = false;
  }
}

app.addEventListener("keydown", event => {
  const input = event.target;
  if (input.id !== "subflow-search" || event.isComposing) return;
  const form = input.form;
  const list = form.querySelector("#subflow-options");
  const options = list.hidden ? [] : [...list.children];
  const active = options.findIndex(item => item.id === input.getAttribute("aria-activedescendant"));
  if (event.key === "Tab") {
    closeSubflowOptions(form,true);
  } else if (event.key === "Escape" && (!list.hidden || input.value !== form.dataset.selectedName)) {
    event.preventDefault();
    closeSubflowOptions(form,true);
  } else if (event.key === "Enter" && active >= 0) {
    event.preventDefault();
    chooseSubflow(form,options[active].dataset.release);
  } else if (["ArrowDown","ArrowUp"].includes(event.key) && validSubflowQuery(input.value)) {
    event.preventDefault();
    if (!options.length) {
      searchSubflows(form);
      return;
    }
    const next = event.key === "ArrowDown" ? (active + 1) % options.length :
      active <= 0 ? options.length - 1 : active - 1;
    options.forEach((item,index) => item.setAttribute("aria-selected",String(next === index)));
    input.setAttribute("aria-activedescendant",options[next].id);
    options[next].scrollIntoView({block:"nearest"});
  }
});
document.addEventListener("pointerdown",event => {
  const form = app.querySelector("#subflow-search-form");
  if (!form) return;
  if (!form.contains(event.target)) closeSubflowOptions(form,true);
  else if (event.pointerType === "mouse" && event.target.closest("#subflow-options [role=option], .subflow-search-button")) {
    event.preventDefault();
  }
});
app.addEventListener("click",event => {
  const entry = event.target.closest("#subflow-options [role=option]");
  if (entry) chooseSubflow(entry.closest("form"),entry.dataset.release);
});
async function loadSubflowConfig(focus = "", previous = "") {
  const draft = state.draft;
  const node = draft?.nodes.find(item => item.id === state.selected);
  if (node?.type !== "subflow" || !node.config) return;
  const release = node.config;
  state.catalog.subflowDetails ||= {};
  const stored = state.catalog.subflowDetails[release];
  if (stored && !previous && !focus) return;
  const details = stored || await request("/spaces/" + path(draft.projectId) + "/subflows/" + path(release));
  if (state.draft !== draft || state.view !== "editor" || state.selected !== node.id || node.config !== release) return;
  state.catalog.subflowDetails[release] = details;
  if (focus) {
    const previousFields = state.catalog.subflowDetails[previous]?.fields || [];
    const changed = previousFields.filter(item => !details.fields?.some(field => field.key === item.key && field.type === item.type));
    for (const field of changed) {
      delete node.mapping?.[field.key];
      delete node.constants?.[field.key];
    }
    for (const field of details.fields || []) {
      if (field.required && !node.mapping?.[field.key] && !Object.hasOwn(node.constants || {},field.key) &&
          draft.fields.some(item => item.key === field.key && item.type === field.type)) {
        (node.mapping ||= {})[field.key] = "input." + field.key;
      }
    }
    if (previous && changed.length) setNotice("请检查变更的输入字段及输出映射");
  }
  const active = document.activeElement;
  render();
  if (focus) document.getElementById(focus)?.focus();
  else if (active?.classList.contains("node")) document.querySelector(".node[aria-pressed=true]")?.focus();
}

const nodeProps = {"node-name":"name","node-config":"config","node-assignee":"assignee","node-prompt":"prompt","node-field":"field","node-equals":"equals","node-route":"route"};
app.addEventListener("input", event => {
  const element = event.target;
  if (element.matches('[data-monitor-filters] input[type="date"]')) actions["monitor-date-edited"](element.form);
  if (element.form?.matches("[data-review-filter]")) element.form.dataset.edited = "";
  if (element.matches('[data-review-filter] input[type="date"]')) {
    const error = element.form.querySelector(".list-filter-error");
    error.hidden = true;
    error.textContent = "";
    for (const date of element.form.querySelectorAll('input[type="date"]')) {
      date.setAttribute("aria-invalid","false");
      date.removeAttribute("aria-describedby");
    }
  }
  if (state.view === "submission" && element.closest("#submission-fields")) state.submission.dirty = true;
  if (!state.draft || state.view !== "editor") return;
  if (state.error && (element.id === "flow-name" || element.dataset.fieldIndex !== undefined || nodeProps[element.id])) {
    setNotice("");
  }
  if (element.id === "flow-name") state.draft.name = element.value;
  if (element.id === "subflow-search") {
    element.form.querySelector('[type="submit"]').disabled = element.form.getAttribute("aria-busy") === "true";
    closeSubflowOptions(element.form);
    element.form.querySelector("[role=status]").textContent = "";
  }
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
    if (state.view === "submission" && element.closest("#submission-fields")) state.submission.dirty = true;
    if (element.id === "workbench-picker") {
      state.appId = element.value;
      for (const key of ["home-todo","home-mine"]) {
        const filters = {...listState(key).filters,flowId:""};
        state.review[key] = {filters,cursors:[""],result:null,error:"",loading:false};
      }
      writeRoute(true);
      await loadReview();
      app.querySelector("#workbench-picker")?.focus({preventScroll:true});
    } else if (element.id === "space") {
      const nextSpace = element.value;
      element.value = state.space?.id || "";
      if (nextSpace === "new") { await saveBeforeLeaving(actions["new-space"]); return; }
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
      if (element.id === "approval-method") {
        const value = element.value;
        node.approvalMode = ["all","any"].includes(value) ? value : "single";
        node.approvalSource = ["space_owner","flow_owner","initiator"].includes(value) ? value : "";
        if (node.approvalMode === "single") node.assignees = [];
        else node.assignees ||= node.assignee ? [node.assignee] : [];
        node.assignee = 0;
        render();
        document.getElementById("approval-method")?.focus();
        return;
      }
      if (element.matches("[data-reviewer]")) {
        node.assignees = [...app.querySelectorAll("[data-reviewer]:checked")].map(input => Number(input.value));
        return;
      }
      if (element.dataset.childInput) {
        const key = element.dataset.childInput;
        node.constants ||= {};
        node.mapping ||= {};
        if (element.value === "__constant") {
          node.constants[key] = null;
          delete node.mapping[key];
        } else {
          delete node.constants[key];
          if (element.value) node.mapping[key] = element.value;
          else delete node.mapping[key];
        }
        const expanded = !!document.querySelector("[data-optional-mapping][open]");
        render();
        if (expanded) document.querySelector("[data-optional-mapping]").open = true;
        document.getElementById(element.value === "__constant" ? "child-fixed-" + key : element.id)?.focus();
      }
      if (element.dataset.childFixed) {
        const type = element.dataset.valueType;
        node.constants[element.dataset.childFixed] = element.value === "" ? null :
          type === "boolean" ? element.value === "true" : type === "number" ? Number(element.value) : element.value;
      }
      if (element.dataset.outputSource) {
        node.outputs[element.dataset.outputSource] = element.value;
        render();
        document.getElementById(element.id)?.focus();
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

document.querySelector(".skip")?.addEventListener("click",event => {
  event.preventDefault();
  document.querySelector("#content")?.focus();
});

window.addEventListener("popstate",() => {
  if (!state.user || location.hash === "#content") return;
  const route = readRoute();
  const reopen = () => {
    if (state.view === "submission" && state.submission.route) {
      history.pushState(state.submission.history,"",state.submission.route);
    } else writeRoute(true);
  };
  Promise.resolve(saveBeforeLeaving(() => restoreRoute(route),reopen)).catch(error => {
    reopen();
    setNotice("",error.message);
  });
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
    const notices = await request(notificationsPath(projectID) + "?pageSize=1");
    if (state.space?.id !== projectID) return;
    const unreadChanged = notices.unread !== state.unread;
    state.unread = notices.unread;
    const dot = document.querySelector(".notification-dot");
    if (dot) {
      dot.hidden = !state.unread;
      dot.parentElement.querySelector("#unread-count").textContent = state.unread ? `${state.unread} 条未读` : "";
    }
    if (state.view === "home" && canRefreshHome()) await loadReview(currentReview(),true);
    if (unreadChanged && state.view === "notifications" && !document.activeElement?.closest(".notification-list,.list-filters")) await loadReview();
  } catch { /* The next refresh or opening Notifications will retry. */ }
  finally { refreshNotices = false; }
},10000);

login().catch(error => {
  app.innerHTML = `<main id="content" class="initial"><h1>暂时无法打开工作台</h1><p class="notice error" role="alert">${e(error.message)}</p><a href="/work/">刷新</a></main>`;
});
