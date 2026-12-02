const prefix = "/api/work/v1";
const signIn = document.querySelector("#sign-in");
const submit = document.querySelector("#submit");
const results = document.querySelector("#results");
const message = document.querySelector("#message");
const tabs = document.querySelector("#app-tabs");
const panel = document.querySelector("#app-form");
const emptyApps = document.querySelector("#no-app");
const fieldArea = document.querySelector("#fields");
const taskList = document.querySelector("#tasks");
const details = document.querySelector("#details");
let schema = [], requestKey = crypto.randomUUID();
let spaceRevision = 0, appRevision = 0, activeApp = "";

async function api(endpoint, body, idempotencyKey) {
  const headers = {Accept:"application/json"};
  if (body) headers["Content-Type"] = "application/json";
  if (idempotencyKey) headers["Idempotency-Key"] = idempotencyKey;
  const response = await fetch(endpoint, {method:body ? "POST" : "GET", headers, body:body ? JSON.stringify(body) : undefined});
  const data = await response.json().catch(() => ({}));
  if (!response.ok) throw Object.assign(new Error(data.error || "连接失败"), {status:response.status});
  return data;
}

function options(select, list) {
  select.replaceChildren(...list.map(item => new Option(item.name,item.id)));
}

async function showApps() {
  const revision = ++spaceRevision;
  const space = submit.elements.space.value;
  activeApp = "";
  tabs.hidden = panel.hidden = emptyApps.hidden = true;
  details.replaceChildren();
  document.querySelector("#task-detail").hidden = true;
  taskList.replaceChildren();
  const apps = space ? await api(prefix + "/apps?projectId=" + encodeURIComponent(space)) : [];
  if (revision !== spaceRevision) return;
  const entries = (apps || []).filter(item => item.flows?.length);
  tabs.replaceChildren(...entries.map((entry,index) => {
    const tab = document.createElement("button");
    tab.type = "button";
    tab.id = "app-tab-" + index;
    tab.dataset.app = entry.id;
    tab.setAttribute("role","tab");
    tab.textContent = entry.name;
    tab.addEventListener("click",() => selectApp(tab).catch(showError));
    return tab;
  }));
  emptyApps.hidden = entries.length > 0;
  if (tabs.firstElementChild) {
    tabs.hidden = panel.hidden = false;
    await selectApp(tabs.firstElementChild);
  }
}

async function selectApp(tab) {
  if (tab.dataset.app === activeApp) return;
  activeApp = tab.dataset.app;
  for (const item of tabs.children) {
    item.setAttribute("aria-selected",String(item === tab));
    item.tabIndex = item === tab ? 0 : -1;
  }
  panel.setAttribute("aria-labelledby",tab.id);
  details.replaceChildren();
  document.querySelector("#task-detail").hidden = true;
  taskList.replaceChildren();
  schema = [];
  options(submit.elements.flow,[]);
  showFields();
  await Promise.all([showFlows(),refresh()]);
}

async function showFlows() {
  const revision = ++appRevision;
  const app = activeApp;
  const loading = (await api(prefix + "/apps/" + encodeURIComponent(app) + "/workflows")).workflows;
  if (revision !== appRevision || app !== activeApp) return;
  schema = loading;
  options(submit.elements.flow,schema);
  showFields();
}

function showFields() {
  requestKey = crypto.randomUUID();
  fieldArea.replaceChildren();
  const fields = schema.find(item => item.id === submit.elements.flow.value)?.fields || [];
  for (const field of fields) {
    const label = document.createElement("label");
    const input = document.createElement(["boolean","enum"].includes(field.type) ? "select" : "input");
    label.append(field.label);
    if (field.type === "boolean") options(input,[{id:"",name:"请选择"},{id:"true",name:"是"},{id:"false",name:"否"}]);
    else if (field.type === "enum") options(input,[{id:"",name:"请选择"},...(field.options || []).map(item => ({id:item,name:item}))]);
    else input.type = field.type === "attachment" ? "file" : field.type;
    if (field.type === "number") input.step = "any";
    input.name = "field_" + field.key;
    input.required = field.required;
    label.append(input);
    fieldArea.append(label);
  }
}

const statuses = {waiting:"待处理",running:"执行中",succeeded:"已完成",failed:"执行失败",needs_input:"待补充",cancelled:"已取消"};
async function refresh() {
  const appId = activeApp, projectId = submit.elements.space.value;
  if (!appId) return;
  const records = await api(prefix + "/runs?" + new URLSearchParams({projectId,appId,includeTriggered:"true"}));
  if (activeApp !== appId || submit.elements.space.value !== projectId) return;
  taskList.replaceChildren(...(records || []).map(record => {
    const item = document.createElement("li");
    const link = document.createElement("button");
    link.type = "button";
    link.textContent = "查看 " + record.name;
    link.addEventListener("click",() => showDetails(record.id).catch(showError));
    const source = record.webhookId ? " · Webhook" : record.scheduleId ? " · 定时发起" : "";
    item.append(link, " " + (statuses[record.status] || record.status) + source);
    return item;
  }));
}

async function showDetails(id) {
  const app = activeApp;
  const record = await api(prefix + "/runs/" + encodeURIComponent(id));
  if (app !== activeApp) return;
  const title = document.createElement("h3");
  title.textContent = record.name;
  const state = document.createElement("p");
  const source = record.webhookId ? "Webhook 发起" : record.scheduleId ? "定时发起" : "";
  state.textContent = [(statuses[record.status] || record.status),source,record.id].filter(Boolean).join(" · ");
  const actions = (record.decisions || []).map(decision => {
    const item = document.createElement("p");
    item.textContent = (decision.action === "approve" ? "已批准" : "已退回") + " · " + (decision.note || "");
    return item;
  });
  const evidence = (record.evidence || []).map(item => {
    const link = document.createElement("a");
    link.href = item.url;
    link.textContent = "下载 " + (record.nodes || []).find(node => node.id === item.nodeId)?.name + " · 第 " + item.attempt + " 次";
    const row = document.createElement("p");
    row.append(link);
    return row;
  });
  details.replaceChildren(title,state,...actions,...evidence);
  document.querySelector("#task-detail").hidden = false;
}

const showError = error => { message.textContent = error.message; };

async function boot() {
  try { await api(prefix + "/session"); }
  catch (error) { if (error.status !== 401) throw error; signIn.hidden = false; return; }
  signIn.hidden = true;
  document.querySelector("#refresh").hidden = false;
  submit.hidden = results.hidden = false;
  options(submit.elements.space,await api(prefix + "/spaces"));
  await showApps();
}

signIn.addEventListener("submit",async event => {
  event.preventDefault();
  try { await api("/api/auth/password",Object.fromEntries(new FormData(signIn))); await boot(); }
  catch (error) { showError(error); }
});
submit.elements.space.addEventListener("change",() => showApps().catch(showError));
tabs.addEventListener("keydown",event => {
  const items = [...tabs.children];
  const index = items.indexOf(event.target);
  if (index < 0 || !["ArrowRight","ArrowLeft","Home","End"].includes(event.key)) return;
  event.preventDefault();
  const next = event.key === "Home" ? 0 : event.key === "End" ? items.length - 1 :
    (index + (event.key === "ArrowRight" ? 1 : -1) + items.length) % items.length;
  items[next].focus();
});
submit.elements.flow.addEventListener("change",showFields);
document.querySelector("#refresh").addEventListener("click",() => refresh().catch(showError));
submit.addEventListener("submit", async event => {
  event.preventDefault();
  const button = submit.querySelector('button[type="submit"]');
  button.disabled = true;
  try {
    const app = activeApp;
    const release = schema.find(item => item.id === submit.elements.flow.value);
    if (!release) throw new Error("请选择流程");
    const input = {};
    for (const field of release.fields || []) {
      const control = submit.elements["field_" + field.key];
      if (field.type === "attachment") {
        const file = control.files[0];
        if (!file) continue;
        if (file.size > 64 * 1024) throw new Error("文件超过 64 KiB，请选用较小的文件。");
        let text;
        try {
          text = new TextDecoder("utf-8",{fatal:true,ignoreBOM:true}).decode(await file.arrayBuffer());
        } catch {
          throw new Error("无法读取文件，请选择 UTF-8 文本或 CSV。");
        }
        input[field.key] = {name:file.name,text};
      } else if (control.value !== "") {
        input[field.key] = field.type === "number" ? Number(control.value) : field.type === "boolean" ? control.value === "true" : control.value;
      }
    }
    const run = await api(prefix + "/runs",{appId:app,releaseId:release.id,input},requestKey);
    requestKey = crypto.randomUUID();
    message.textContent = "任务已提交";
    await refresh();
    if (app === activeApp) await showDetails(run.id);
  } catch (error) { showError(error); }
  finally { button.disabled = false; }
});
boot().catch(showError);
