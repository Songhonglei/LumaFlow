import { request, e, path, button, icon, wordmark, status, time, empty, opt, field, inputFields, readInput } from "./components.js";
import { blankFlow, addNode, editorBody, connectCanvas, types } from "./editor.js";

const app = document.getElementById("app");
const state = { user:null, setup:null, spaces:[], space:null, view:"home", appId:"", runs:[], flows:[], apps:[],
  catalog:{ members:[], agents:[], connections:[] }, draft:null, selected:"", tab:"nodes", run:null, message:"", error:"", loading:false, query:"" };
const nav = [["home","工作台","home"],["inbox","待我处理","inbox"],["runs","我的任务","files"],["flows","流程设计","flow"],["apps","工作台配置","apps"],["members","空间成员","users"]];
const labels = Object.fromEntries(nav.map(([id,label]) => [id,label]));
const columnNames = { version:"版本", updatedAt:"更新时间", app:"工作台" };
const spaceParams = () => "?projectId=" + path(state.space?.id || "");
const currentApp = () => state.apps.find(item => item.id === state.appId);
const canDesign = () => Boolean(state.space?.design);

function setNotice(message, error = "") {
  state.message = message;
  state.error = error;
  const spot = document.querySelector("#notices");
  if (spot) spot.innerHTML = notices();
}
function notices() {
  return state.error ? `<div class="notice error" role="alert">${e(state.error)}</div>`
    : state.message ? `<div class="notice" role="status">${e(state.message)}</div>` : "";
}

const heading = (title, caption = "", action = "") => `<header class="page-head"><div><h1>${e(title)}</h1>${caption ? `<p>${e(caption)}</p>` : ""}</div>${action}</header>`;
const panelHead = (title, right = "") => `<div class="panel-head"><h2>${e(title)}</h2>${right}</div>`;

function loginView() {
  const setup = state.setup?.needsSetup;
  const signup = state.view === "register" || setup;
  app.innerHTML = `<main id="content" class="login"><section class="panel">${wordmark()}
    <h1>${setup ? "创建管理员账号" : signup ? "创建账号" : "登录工作台"}</h1>
    <div id="notices">${notices()}</div>
    <form id="login" data-register="${Boolean(signup)}">
      ${field("login-name", "账号", { required:true, extra:'autocomplete="username" maxlength="64"' })}
      ${field("login-password", "密码", { required:true, type:"password", extra:`autocomplete="${signup ? "new-password" : "current-password"}" ${signup ? 'minlength="10"' : ""}` })}
      <button class="button primary" type="submit">${signup ? "创建账号" : "登录"}</button>
    </form>
    ${state.setup?.signupEnabled && !setup ? button(signup ? "返回登录" : "创建账号", "toggle-login", { kind:"text" }) : ""}
  </section></main>`;
}

function layout(content) {
  const items = nav.filter(([id]) => ["home","inbox","runs"].includes(id) || canDesign());
  const tasks = state.runs.filter(run => run.canReview).length;
  app.innerHTML = `<div class="app-shell">
    <aside class="sidebar">
      ${wordmark()}
      <div class="space-control"><label for="space">工作空间</label>
        <select id="space">${opt("", "选择空间", state.space?.id)}${state.spaces.map(item => opt(item.id,item.name,state.space?.id)).join("")}<option value="new">新建工作空间</option></select>
      </div>
      <nav class="nav" aria-label="工作台导航">${items.map(([id,label,glyph]) => {
        const active = state.view === id || (state.view === "editor" && id === "flows");
        const group = id === "flows" ? '<div class="sidebar-title">配置</div>' : "";
        return group + `<button type="button" data-action="navigate" data-id="${id}" ${active ? 'aria-current="page"' : ""}>${icon(glyph)}${label}${id === "inbox" && tasks ? ` <span aria-label="${tasks} 项待办">(${tasks})</span>` : ""}</button>`;
      }).join("")}</nav>
      <div class="side-footer"><span class="avatar" aria-hidden="true">${e(state.user.name.slice(0,1).toUpperCase())}</span><span>${e(state.user.name)}</span>
        ${button("", "logout", { glyph:"exit", extra:'aria-label="退出登录"' , kind:"ghost"})}</div>
    </aside>
    <div class="screen">
      <header class="topbar"><p>${e(state.space?.name || "工作空间")} <span aria-hidden="true">/</span> <span class="crumb">${e(labels[state.view] || (state.view === "editor" ? "流程设计" : "任务详情"))}</span></p>
        <div class="row">${state.apps.length ? `<select id="active-app" aria-label="筛选工作台">${opt("", "全部工作台", state.appId)}${state.apps.map(item => opt(item.id,item.name,state.appId)).join("")}</select>` : ""}
        ${button("", "logout", { glyph:"exit", extra:'aria-label="退出登录"', kind:"ghost mobile-logout" })}</div>
      </header>
      <main id="content" class="page" tabindex="-1"><div id="notices">${notices()}</div>${content}</main>
    </div></div>`;
}

function render() {
  if (!state.user) return loginView();
  if (!state.space) return layout(heading("工作空间", "", button("新建工作空间","new-space",{glyph:"plus",kind:"primary"})) +
    `<section class="panel">${empty("还没有工作空间", "创建一个工作空间，或请已有空间负责人添加你的账号。")}</section>`);
  if (state.view === "editor" && state.draft) {
    layout(editorPage());
    requestAnimationFrame(drawConnections);
    return;
  }
  if (state.view === "detail" && state.run) return layout(detailPage());
  if (state.view === "flows" && canDesign()) return layout(flowsPage());
  if (state.view === "apps" && canDesign()) return layout(appsPage());
  if (state.view === "members" && canDesign()) return layout(membersPage());
  if (state.view === "inbox") return layout(heading("待我处理", "查看已分配给你的审批。") + listPanel("待审批任务", filteredRuns().filter(run => run.canReview), "当前没有需要你审批的任务"));
  if (state.view === "runs") return layout(heading("我的任务", "", startButton()) + listPanel("任务列表", filteredRuns().filter(run => run.isOwner), "还没有发起任务", true));
  layout(homePage());
}

function startButton() {
  return state.apps.some(a => a.flows?.length) ? button("发起任务","start",{kind:"primary",glyph:"plus"}) : "";
}

function filteredRuns() {
  const q = state.query.trim().toLowerCase();
  return state.runs.filter(run => (!state.appId || run.appId === state.appId) &&
    (!q || run.name.toLowerCase().includes(q) || run.id.toLowerCase().includes(q)));
}

function listPanel(title, runs, emptyTitle, filter = false) {
  return `<section class="panel"><div class="panel-head"><h2>${e(title)}</h2>
    ${filter ? `<input id="run-search" type="search" aria-label="搜索任务" placeholder="搜索任务" value="${e(state.query)}" style="max-width:250px">` : ""}</div>
    <div id="run-results">${runTable(runs, emptyTitle, title)}</div></section>`;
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
    ${item.flows?.length ? button("发起","start",{id:item.id,kind:"text",glyph:"right"}) : ""}</li>`).join("");
  return heading("工作台", "", startButton()) + `<div class="workgrid"><div class="section-stack">
    ${listPanel("待我处理", pending, "今天没有待审批的任务")}
    ${listPanel("最近发起", recent, "还没有发起任务")}
  </div><section class="panel home-apps">${panelHead("业务入口",canDesign() ? button("配置","navigate",{id:"apps",kind:"text"}) : "")}
    ${appRows ? `<ul class="start-list">${appRows}</ul>` : empty("还没有业务入口",canDesign() ? "发布流程后，配置一个工作台。" : "请联系空间负责人配置工作台。")}
  </section></div>`;
}

function flowsPage() {
  const rows = state.flows.map(flow => `<li class="start-item"><span class="tile-icon">${icon("flow")}</span>
    <div><h3>${e(flow.name)}</h3><p class="muted">${flow.version ? `已发布 v${flow.version}` : "草稿"} · ${flow.nodes?.length || 0} 个节点</p></div>
    ${button("编辑","edit-flow",{id:flow.id,kind:"text",glyph:"right"})}</li>`).join("");
  return heading("流程设计", "", button("新建流程","new-flow",{kind:"primary",glyph:"plus"})) +
    `<section class="panel">${panelHead("流程列表")}${rows ? `<ul class="start-list">${rows}</ul>` : empty("还没有流程", "创建一个流程，用表单和节点定义业务步骤。")}</section>`;
}

function editorPage() {
  const draft = state.draft;
  return heading(draft.id ? draft.name : "新建流程", draft.version ? `已发布 v${draft.version} · 正在编辑草稿` : "草稿",
    `<div class="row">${button("返回","navigate",{id:"flows",kind:"ghost"})}${button("试跑","trial",{glyph:"play"})}${button("保存草稿","save-flow")}${button("发布","publish",{kind:"primary"})}</div>`) +
    `<div class="panel form-pad" style="margin-bottom:14px">${field("flow-name","流程名称",{value:draft.name,required:true,extra:'maxlength="100"'})}</div>
    <div class="pilltabs" aria-label="流程配置">${button("节点画布","tab",{id:"nodes",kind:"ghost",extra:`aria-pressed="${state.tab === "nodes"}"`})}${button("发起表单","tab",{id:"form",kind:"ghost",extra:`aria-pressed="${state.tab === "form"}"`})}</div>
    ${editorBody(draft,state.selected,state.tab,state.catalog)}`;
}

function appsPage() {
  const rows = state.apps.map(item => `<li class="start-item"><span class="tile-icon">${icon("apps")}</span>
    <div><h3>${e(item.name)}</h3><p class="muted">${e(item.description || `${item.flows?.length || 0} 条流程`)}</p></div>
    ${button("配置","edit-app",{id:item.id,kind:"text",glyph:"right"})}</li>`).join("");
  return heading("工作台配置", "为业务入口选择流程和列表字段。", button("新建工作台","new-app",{kind:"primary",glyph:"plus"})) +
    `<section class="panel">${panelHead("工作台列表")}${rows ? `<ul class="start-list">${rows}</ul>` : empty("还没有工作台")}</section>`;
}

function membersPage() {
  return heading("空间成员", "", state.catalog.canManageMembers ? button("添加成员","add-member",{kind:"primary",glyph:"plus"}) : "") +
    `<section class="panel">${panelHead("可分配的成员")}<ul class="start-list">${state.catalog.members.map(u =>
      `<li class="start-item"><span class="tile-icon">${icon("users")}</span>${e(u.name)}</li>`).join("")}</ul></section>`;
}

function detailPage() {
  const run = state.run;
  const info = (run.fields || []).map(f => `<dt>${e(f.label)}</dt><dd>${e(run.input?.[f.key] ?? "—")}</dd>`).join("");
  const steps = (run.nodes || []).map(node => `<li><div><h3>${e(node.name)}</h3>
    ${node.note ? `<p class="muted">${e(node.note)}</p>` : ""}</div><div class="row">${status(node.status)}
    ${node.canDecide ? button("批准","approve",{id:node.id,kind:"primary",glyph:"check"}) + button("退回","return",{id:node.id}) : ""}</div></li>`).join("");
  const evidence = (run.evidence || []).map(item => `<li><div><strong>${e((run.nodes || []).find(node => node.id === item.nodeId)?.name || item.name)}</strong>
    <p class="muted">第 ${e(item.attempt)} 次 · JSON</p></div><div class="row">
    ${button("查看","preview-evidence",{id:item.url,kind:"text"})}<a class="button text" href="${e(item.url)}">${icon("download")}下载</a></div></li>`).join("");
  const decisions = (run.decisions || []).map(item => `<li><div><strong>${item.action === "approve" ? "批准" : "退回"} · 第 ${e(item.attempt)} 次</strong>
    <p class="muted">${e(item.note || "")}${item.applied ? "" : " 正在同步决定"}</p></div><span class="muted">${e(time(item.createdAt))}</span></li>`).join("");
  const actions = run.isOwner ? (run.status === "needs_input" ? button("补充材料","resubmit",{kind:"primary"}) :
    run.status === "failed" ? button("重试","retry",{kind:"primary"}) :
    ["running","waiting","queued"].includes(run.status) ? button("取消任务","cancel",{kind:"secondary"}) : "") : "";
  return heading(run.name, run.version ? `流程版本 v${run.version} · 第 ${run.attempt} 次运行` : "试跑",`<div class="row">${status(run.status)}${actions}${button("返回","navigate",{id:run.isOwner ? "runs" : "inbox"})}</div>`)
    + (run.launchError ? `<p class="notice error">${e(run.launchError)}</p>` : "") +
    `<div class="detail"><div class="section-stack">
      <section class="panel">${panelHead("流程进度")}<ul class="steps">${steps}</ul></section>
      <section class="panel">${panelHead("审批记录")}${decisions ? `<ul class="events">${decisions}</ul>` : empty("暂无审批记录")}</section>
      </div><div class="section-stack">
      <section class="panel">${panelHead("提交材料")}${info ? `<dl>${info}</dl>` : empty("未提交表单字段")}</section>
      <section class="panel">${panelHead("运行产物")}${evidence ? `<ul class="events">${evidence}</ul>` : empty("暂无产物")}</section>
      </div></div>`;
}

function dialog(title, markup, submitLabel, onSubmit) {
  const previous = document.activeElement;
  const item = document.createElement("dialog");
  item.className = "dialog";
  item.setAttribute("aria-labelledby","dialog-title");
  item.innerHTML = `<div class="panel-head"><h2 id="dialog-title">${e(title)}</h2><button type="button" class="button ghost" aria-label="关闭">${icon("close")}</button></div>
    <form><div class="dialog-error" role="alert"></div>${markup}<div class="row end"><button type="button" class="button secondary" data-close>取消</button><button class="button primary" type="submit">${e(submitLabel)}</button></div></form>`;
  document.body.append(item);
  const form = item.querySelector("form");
  item.querySelectorAll('button[type="button"][aria-label="关闭"], [data-close]').forEach(button => button.addEventListener("click",() => item.close()));
  item.addEventListener("close",() => { item.remove(); if (previous?.isConnected) previous.focus(); });
  form.addEventListener("submit", async event => {
    event.preventDefault();
    const submit = form.querySelector('[type="submit"]');
    submit.disabled = true;
    form.querySelector(".dialog-error").textContent = "";
    try {
      if ((await onSubmit(form, item)) !== false) item.close();
    } catch (error) {
      const spot = form.querySelector(".dialog-error");
      spot.className = "dialog-error notice error";
      spot.textContent = error.message;
    } finally { submit.disabled = false; }
  });
  item.showModal();
  return item;
}

async function loadSpace(id) {
  state.space = state.spaces.find(space => space.id === id) || state.spaces[0] || null;
  state.appId = "";
  state.draft = null;
  state.run = null;
  state.query = "";
  if (!state.space) {
    state.flows = []; state.apps = []; state.runs = [];
    return;
  }
  localStorage.setItem("luma-space",state.space.id);
  const q = spaceParams();
  const [apps, runs, flows, catalog] = await Promise.all([
    request("/apps" + q), request("/runs" + q), canDesign() ? request("/flows" + q) : [],
    canDesign() ? request("/spaces/" + path(state.space.id) + "/catalog") : {members:[],agents:[],connections:[]},
  ]);
  state.apps = apps ?? [];
  state.runs = runs ?? [];
  state.flows = flows ?? [];
  state.catalog = catalog;
}

async function login() {
  try {
    state.user = await request("/session");
  } catch (error) {
    if (error.status !== 401) throw error;
    state.user = null;
    state.setup = await request("/api/auth/setup");
    render();
    return;
  }
  state.view = "home";
  state.spaces = await request("/spaces");
  await loadSpace(localStorage.getItem("luma-space"));
  render();
}

async function refreshLists() {
  if (!state.space) return;
  state.runs = await request("/runs" + spaceParams());
  state.apps = (await request("/apps" + spaceParams())) ?? [];
  if (canDesign()) state.flows = (await request("/flows" + spaceParams())) ?? [];
}

async function showRun(id) {
  state.run = await request("/runs/" + path(id));
  state.view = "detail";
  render();
}

function drawConnections() {
  if (state.draft && state.view === "editor") connectCanvas(document.getElementById("flow-canvas"),state.draft);
}
window.addEventListener("resize",drawConnections);

function frame(view) {
  state.view = view;
  state.query = "";
  state.message = "";
  state.error = "";
  render();
  document.querySelector("#content")?.focus();
}

async function saveDraft() {
  const saved = await request("/flows","POST",state.draft);
  state.draft = { ...saved, fields:saved.fields || [], nodes:saved.nodes || [] };
  return saved;
}

function appDialog(existing = {}) {
  const choices = {...columnNames};
  for (const flow of state.flows.filter(item => item.version)) {
    for (const field of flow.fields || []) if (field.type !== "attachment") choices["field:" + field.key] = field.label;
  }
  dialog(existing.id ? "配置工作台" : "新建工作台",
    field("app-name","工作台名称",{value:existing.name,required:true}) +
    field("app-description","说明",{value:existing.description, extra:'maxlength="200"'}) +
    `<fieldset><legend>可发起的流程</legend>${state.flows.filter(f => f.version).map(x => `<label class="check"><input type="checkbox" name="flow" value="${e(x.id)}" ${existing.flows?.includes(x.id) ? "checked" : ""}>${e(x.name)}</label>`).join("") || '<p class="muted">先在流程设计中发布流程。</p>'}</fieldset>
    <fieldset><legend>任务列表附加列</legend>${Object.entries(choices).map(([id,name]) => `<label class="check"><input type="checkbox" name="column" value="${e(id)}" ${(existing.columns ?? ["updatedAt"]).includes(id) ? "checked" : ""}>${e(name)}</label>`).join("")}</fieldset>`,
    "保存", async form => {
      const data = new FormData(form);
      await request("/apps","POST",{ id:existing.id || "", projectId:state.space.id, name:data.get("app-name"), description:data.get("app-description"), flows:data.getAll("flow"), columns:data.getAll("column") });
      await refreshLists();
      render();
      setNotice("工作台已保存");
    });
}

async function startDialog(appId) {
  const options = state.apps.filter(item => item.flows?.length);
  const active = appId || state.appId || options[0]?.id;
  if (!active) throw new Error("请先配置可发起的业务流程");
  let selected = await request("/apps/" + path(active) + "/workflows");
  let release = selected.workflows[0];
  const key = crypto.randomUUID();
  const item = dialog("发起任务", field("launch-app","工作台",{options:options.map(x => opt(x.id,x.name,active)).join("")})
    + '<div id="launch-form"></div>',"提交", async form => {
    if (!release) throw new Error("请选择一个流程");
    const data = await readInput(form,release.fields || []);
    const run = await request("/runs","POST",{ appId:selected.app.id, releaseId:release.id, input:data },key);
    await showRun(run.id);
  });
  const content = item.querySelector("#launch-form");
  function draw() {
    content.innerHTML = field("launch-flow","流程",{required:true,options:selected.workflows.map(x => opt(x.id,`${x.name} · v${x.version}`,release?.id)).join("")})
      + `<div id="launch-fields" class="launch-fields">${inputFields(release?.fields || [])}</div>`;
    content.querySelector("#launch-flow").addEventListener("change", event => {
      release = selected.workflows.find(x => x.id === event.target.value);
      content.querySelector("#launch-fields").innerHTML = inputFields(release?.fields || []);
    });
  }
  draw();
  item.querySelector("#launch-app").addEventListener("change", async event => {
    try {
      selected = await request("/apps/" + path(event.target.value) + "/workflows");
      release = selected.workflows[0];
      draw();
    } catch (err) { item.querySelector(".dialog-error").textContent = err.message; }
  });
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

const actions = {
  "toggle-login": () => { frame(state.view === "register" ? "login" : "register"); },
  logout: async () => { await request("/api/auth/logout","POST",{}); await login(); },
  navigate: async id => {
    if (["home","inbox","runs"].includes(id) && state.space) state.runs = await request("/runs" + spaceParams());
    frame(id);
  },
  "new-space": () => dialog("新建工作空间",field("new-space-name","空间名称",{required:true}),"创建",async form => {
    const space = await request("/spaces","POST",{name:new FormData(form).get("new-space-name")});
    state.spaces = await request("/spaces");
    await loadSpace(space.id);
    frame("home");
  }),
  "add-member": () => dialog("添加成员",field("member-login","成员账号",{required:true}) +
    field("member-role","权限",{options:opt("member","成员","member") + opt("maintainer","流程负责人","member") + opt("viewer","仅查看","member")}),"保存",async form => {
      const data = new FormData(form);
      await request("/spaces/" + path(state.space.id) + "/member","PUT",{login:data.get("member-login"),role:data.get("member-role")});
      state.catalog = await request("/spaces/" + path(state.space.id) + "/catalog");
      render(); setNotice("成员已保存");
    }),
  "new-flow": () => { state.draft = blankFlow(state.space.id); state.selected = ""; state.tab = "nodes"; frame("editor"); },
  "edit-flow": id => {
    const flow = structuredClone(state.flows.find(item => item.id === id));
    state.draft = {...flow, fields:flow.fields || [], nodes:flow.nodes || []};
    state.selected = state.draft.nodes[0]?.id || "";
    state.tab = "nodes";
    frame("editor");
  },
  "save-flow": async () => { await saveDraft(); await refreshLists(); render(); setNotice("草稿已保存"); },
  publish: async () => {
    const saved = await saveDraft();
    const release = await request("/flows/" + path(saved.id) + "/publish","POST",{revision:saved.revision});
    state.draft.version = release.number;
    await refreshLists();
    render(); setNotice(`已发布 v${release.number}`);
  },
  trial: async () => {
    const saved = await saveDraft();
    dialog("试跑草稿", inputFields(saved.fields || []) || '<p class="muted">这条流程无需填写表单。</p>', "开始试跑", async form => {
      const result = await request("/flows/" + path(saved.id) + "/test","POST",{input:await readInput(form,saved.fields || [])},crypto.randomUUID());
      await showRun(result.id);
    });
  },
  tab: id => { state.tab = id; render(); },
  "add-field": () => {
    let n = state.draft.fields.length + 1;
    while (state.draft.fields.some(item => item.key === "field_" + n)) n++;
    state.draft.fields.push({key:"field_" + n, label:"新字段", type:"text", required:true});
    render(); document.querySelector(`#field-label-${state.draft.fields.length - 1}`)?.select();
  },
  "remove-field": id => { state.draft.fields.splice(Number(id),1); render(); },
  "add-node": id => { if (!types[id]) return; state.selected = addNode(state.draft,id); render(); document.querySelector("#node-name")?.select(); },
  "select-node": id => { state.selected = id; render(); requestAnimationFrame(() => document.querySelector(".node[aria-pressed=true]")?.focus()); },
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
  start: startDialog,
  "view-run": showRun,
  approve: id => stepDecision("approve",id),
  return: id => stepDecision("return",id),
  retry: async () => { await request("/runs/" + path(state.run.id) + "/retry","POST",{}); await showRun(state.run.id); },
  cancel: () => {
    const id = state.run.id;
    dialog("取消任务","<p>执行中的步骤会停止，已生成的产物可继续查看。</p>","确认取消",async () => {
      await request("/runs/" + path(id) + "/cancel","POST",{});
      await showRun(id);
    });
  },
  resubmit: () => {
    const run = state.run;
    dialog("补充材料", inputFields(run.fields || [],run.input || {}),"重新提交",async form => {
      await request("/runs/" + path(run.id) + "/resubmit","POST",{attempt:run.attempt,input:await readInput(form,run.fields || [])});
      await showRun(run.id);
    });
  },
  "preview-evidence": async url => {
    const data = await request(url);
    const item = dialog("运行产物",`<pre class="artifact-preview">${e(JSON.stringify(data,null,2))}</pre>`,"关闭",async () => {});
    item.querySelector("[data-close]").hidden = true;
  },
};

app.addEventListener("click", async event => {
  const element = event.target.closest("[data-action]");
  if (!element || element.disabled) return;
  const action = actions[element.dataset.action];
  if (!action) return;
  element.disabled = true;
  try { await action(element.dataset.id); }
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

const nodeProps = {"node-name":"name","node-config":"config","node-assignee":"assignee","node-prompt":"prompt","node-field":"field","node-equals":"equals","node-route":"route"};
app.addEventListener("input", event => {
  const element = event.target;
  if (element.id === "run-search") {
    state.query = element.value;
    document.querySelector("#run-results").innerHTML = runTable(filteredRuns().filter(run => run.isOwner),"没有符合条件的任务","任务列表");
  }
  if (!state.draft || state.view !== "editor") return;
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
      if (element.value === "new") { element.value = state.space?.id || ""; actions["new-space"](); return; }
      await loadSpace(element.value); frame("home");
    } else if (element.id === "active-app") {
      state.appId = element.value;
      if (["detail","editor"].includes(state.view)) frame("home"); else render();
    } else if (state.view === "editor") {
      if (element.dataset.fieldIndex !== undefined && element.dataset.key === "type") {
        render();
        document.querySelector("#" + CSS.escape(element.id))?.focus();
        return;
      }
      const node = state.draft.nodes.find(item => item.id === state.selected);
      if (!node) return;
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
  if (location.hash === "#home" && state.user) frame("home");
});

setInterval(async () => {
  if (!state.user || !state.space || document.querySelector("dialog[open]") || document.activeElement?.matches("input, select, textarea")) return;
  const view = state.view, spaceID = state.space.id;
  try {
    if (view === "detail" && state.run && !["succeeded","failed","cancelled","needs_input"].includes(state.run.status)) {
      const id = state.run.id;
      const next = await request("/runs/" + path(id));
      if (state.view === view && state.run?.id === id && JSON.stringify(next) !== JSON.stringify(state.run)) {
        state.run = next; render();
      }
    } else if (["home","inbox","runs"].includes(view)) {
      const runs = await request("/runs" + spaceParams());
      if (state.view === view && state.space?.id === spaceID && JSON.stringify(runs) !== JSON.stringify(state.runs)) {
        state.runs = runs; render();
      }
    }
  } catch (error) {
    if (error.status === 401) await login().catch(() => {});
  }
},2200);

login().catch(error => {
  app.innerHTML = `<main id="content" class="initial"><h1>暂时无法打开工作台</h1><p class="notice error" role="alert">${e(error.message)}</p><a href="/work/">刷新</a></main>`;
});
