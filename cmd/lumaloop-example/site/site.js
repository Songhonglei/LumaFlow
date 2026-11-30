const prefix = "/api/work/v1";
const signIn = document.querySelector("#sign-in");
const submit = document.querySelector("#submit");
const results = document.querySelector("#results");
const message = document.querySelector("#message");
const fieldArea = document.querySelector("#fields");
const taskList = document.querySelector("#tasks");
const details = document.querySelector("#details");
let schema = [], requestKey = crypto.randomUUID();
let spaceRevision = 0, appRevision = 0;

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
  const apps = space ? await api(prefix + "/apps?projectId=" + encodeURIComponent(space)) : [];
  if (revision !== spaceRevision) return;
  options(submit.elements.app,(apps || []).filter(item => item.flows?.length));
  await showFlows();
  if (revision === spaceRevision) await refresh();
}

async function showFlows() {
  const revision = ++appRevision;
  const app = submit.elements.app.value;
  const loading = app ? (await api(prefix + "/apps/" + encodeURIComponent(app) + "/workflows")).workflows : [];
  if (revision !== appRevision || app !== submit.elements.app.value) return;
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
  if (!submit.elements.app.value) {
    taskList.replaceChildren();
    return;
  }
  const records = await api(prefix + "/runs?" + new URLSearchParams({projectId:submit.elements.space.value, appId:submit.elements.app.value}));
  taskList.replaceChildren(...(records || []).map(record => {
    const item = document.createElement("li");
    const link = document.createElement("button");
    link.type = "button";
    link.textContent = "查看 " + record.name;
    link.addEventListener("click",() => showDetails(record.id).catch(showError));
    item.append(link, " " + (statuses[record.status] || record.status));
    return item;
  }));
}

async function showDetails(id) {
  const record = await api(prefix + "/runs/" + encodeURIComponent(id));
  const title = document.createElement("h3");
  title.textContent = record.name;
  const state = document.createElement("p");
  state.textContent = (statuses[record.status] || record.status) + " · " + record.id;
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
}

const showError = error => { message.textContent = error.message; };

async function boot() {
  try { await api(prefix + "/session"); }
  catch (error) { if (error.status !== 401) throw error; signIn.hidden = false; return; }
  signIn.hidden = true;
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
submit.elements.app.addEventListener("change",async () => {
  try { await showFlows(); await refresh(); } catch (error) { showError(error); }
});
submit.elements.flow.addEventListener("change",showFields);
document.querySelector("#refresh").addEventListener("click",() => refresh().catch(showError));
submit.addEventListener("submit", async event => {
  event.preventDefault();
  const button = submit.querySelector("button");
  button.disabled = true;
  try {
    const release = schema.find(item => item.id === submit.elements.flow.value);
    if (!release) throw new Error("请选择流程");
    const input = {};
    for (const field of release.fields || []) {
      const control = submit.elements["field_" + field.key];
      if (field.type === "attachment") {
        const file = control.files[0];
        if (file) input[field.key] = {name:file.name,text:await file.text()};
      } else if (control.value !== "") {
        input[field.key] = field.type === "number" ? Number(control.value) : field.type === "boolean" ? control.value === "true" : control.value;
      }
    }
    const run = await api(prefix + "/runs",{appId:submit.elements.app.value,releaseId:release.id,input},requestKey);
    requestKey = crypto.randomUUID();
    message.textContent = "任务已提交";
    await refresh();
    await showDetails(run.id);
  } catch (error) { showError(error); }
  finally { button.disabled = false; }
});
boot().catch(showError);
