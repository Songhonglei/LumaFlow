import { e, field, icon, opt } from "./components.js";

const typeNames = {string:"文本", number:"数字", boolean:"开关"};

export function scopeFields(resource, spaces) {
  const restricted = resource.scope === "selected";
  const chosen = resource.projects || [];
  const items = [...spaces, ...chosen.filter(id => !spaces.some(space => space.id === id)).map(id => ({id,name:"已归档空间 · " + id}))];
  const names = new Map();
  for (const {name} of items) names.set(name,(names.get(name) || 0) + 1);
  return `<fieldset class="resource-form-group"><legend>可用空间</legend>
    <div class="resource-choices">
      <label><input type="radio" name="scope" value="all"${restricted ? "" : " checked"}> 所有空间</label>
      <label><input type="radio" name="scope" value="selected"${restricted ? " checked" : ""}> 指定空间</label>
    </div>
    <div class="scope-spaces" data-scope-spaces${restricted ? "" : " hidden"}>
      ${items.map(space => `<label><input type="checkbox" name="projects" value="${e(space.id)}"${chosen.includes(space.id) ? " checked" : ""}> <span>${e(space.name)}${names.get(space.name) > 1 ? ` <small class="muted">· ${e(space.id.slice(-8))}</small>` : ""}</span></label>`).join("") || "<p>还没有可选空间。</p>"}
    </div>
  </fieldset>`;
}

function parameterValue(id, label, type, value, hideLabel = false) {
  if (type === "boolean") {
    return field(id,label,{options:opt("true","是",value) + opt("false","否",value),hideLabel});
  }
  return field(id,label,{value,type:type === "number" ? "number" : "text",required:type === "number",hideLabel,
    extra:type === "number" ? 'step="any"' : 'maxlength="1000"'});
}

function parameterRow(index, key = "", value = "") {
  const type = typeof value;
  return `<tr data-param-index="${index}">
    <td>${field("param-key-" + index,"参数名",{value:key,required:true,hideLabel:true,extra:'pattern="[a-z][a-z0-9_]{0,39}"'})}</td>
    <td>${field("param-type-" + index,"类型",{options:Object.entries(typeNames).map(([id,label]) => opt(id,label,type)).join(""),hideLabel:true})}</td>
    <td data-param-value>${parameterValue("param-value-" + index,"默认值",type,value,true)}</td>
    <td><button type="button" class="button text" data-remove-param>移除</button></td>
  </tr>`;
}

export function parameterFields(defaults = {}) {
  return `<fieldset class="resource-form-group"><legend>默认参数</legend>
    <p class="muted">空间可覆盖这些值。参数名示例 region_code。凭证请在连接中配置。</p>
    <div class="parameter-list" role="region" aria-label="默认参数列表" tabindex="0">
      <table class="parameter-table">
        <thead><tr><th scope="col">参数名</th><th scope="col">类型</th><th scope="col">默认值</th><th scope="col">操作</th></tr></thead>
        <tbody data-parameter-rows>${Object.entries(defaults || {}).map(([key,value],index) => parameterRow(index,key,value)).join("")}</tbody>
      </table>
    </div>
    <button type="button" class="button text parameter-add" data-add-param>${icon("plus")}添加参数</button>
  </fieldset>`;
}

export function bindPlatformResourceForm(form) {
  const scope = form.querySelector("[data-scope-spaces]");
  const rows = form.querySelector("[data-parameter-rows]");
  const add = form.querySelector("[data-add-param]");
  let next = rows.children.length;
  const refreshScope = () => {
    scope.hidden = form.elements.scope.value !== "selected";
    for (const item of scope.querySelectorAll("input")) item.disabled = scope.hidden;
  };
  const refreshAdd = () => { add.disabled = rows.children.length >= 24; };
  form.addEventListener("change", event => {
    const control = event.target;
    if (control.name === "scope") refreshScope();
    if (!control.name.startsWith("param-type-")) return;
    const row = control.closest("[data-param-index]");
    const id = row.dataset.paramIndex;
    const initial = {string:"",number:"",boolean:false}[control.value];
    row.querySelector("[data-param-value]").innerHTML = parameterValue("param-value-" + id,"默认值",control.value,initial,true);
  });
  form.addEventListener("click", event => {
    if (event.target.closest("[data-add-param]")) {
      const index = next++;
      rows.insertAdjacentHTML("beforeend",parameterRow(index));
      refreshAdd();
      form.elements["param-key-" + index].focus();
    }
    const remove = event.target.closest("[data-remove-param]");
    if (remove) {
      const row = remove.closest("[data-param-index]");
      const nextRow = row.nextElementSibling || row.previousElementSibling;
      row.remove();
      refreshAdd();
      (nextRow?.querySelector("input") || add).focus();
    }
  });
  refreshScope();
  refreshAdd();
}

function typedValue(control, type) {
  if (type === "number") return control.valueAsNumber;
  if (type === "boolean") return control.value === "true";
  return control.value;
}

export function readPlatformParameters(form) {
  const params = Object.create(null);
  for (const row of form.querySelectorAll("[data-param-index]")) {
    const id = row.dataset.paramIndex;
    const key = form.elements["param-key-" + id].value.trim();
    if (Object.hasOwn(params,key)) throw new Error("默认参数名重复：" + key);
    params[key] = typedValue(form.elements["param-value-" + id],form.elements["param-type-" + id].value);
  }
  return params;
}

export function overrideFields(resource) {
  return `<fieldset class="resource-form-group"><legend>空间参数</legend>
    <p class="muted">勾选覆盖后可修改。发布流程时使用保存的值。</p>
    ${Object.entries(resource.defaults || {}).map(([key,defaultValue], index) => {
      const overridden = Object.hasOwn(resource.overrides || {},key);
      const displayed = overridden ? resource.overrides[key] : defaultValue;
      return `<div class="override-row">
        <label><input type="checkbox" name="override-${index}" data-override="${index}"${overridden ? " checked" : ""}> 覆盖 ${e(key)}</label>
        ${parameterValue("override-value-" + index,key,typeof defaultValue,displayed)}
        <p class="muted">平台默认值：${e(typeof defaultValue === "boolean" ? defaultValue ? "是" : "否" : defaultValue === "" ? "空文本" : defaultValue)}</p>
      </div>`;
    }).join("")}
  </fieldset>`;
}

export function bindOverrides(form) {
  const toggle = checkbox => { form.elements["override-value-" + checkbox.dataset.override].disabled = !checkbox.checked; };
  for (const checkbox of form.querySelectorAll("[data-override]")) {
    toggle(checkbox);
    checkbox.addEventListener("change",() => toggle(checkbox));
  }
}

export function readOverrides(form, defaults) {
  const result = Object.create(null);
  Object.entries(defaults || {}).forEach(([key,defaultValue],index) => {
    if (form.elements["override-" + index].checked) {
      result[key] = typedValue(form.elements["override-value-" + index],typeof defaultValue);
    }
  });
  return result;
}
