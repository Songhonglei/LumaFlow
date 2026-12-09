export const API = "/api/work/v1";

export async function request(url, method = "GET", body, key) {
  const headers = { Accept: "application/json" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (key) headers["Idempotency-Key"] = key;
  if (body?.input && Object.values(body.input).some(value => typeof value?.base64 === "string")) {
    headers["X-LumaFlow-Documents"] = "1";
  }
  const response = await fetch(url.startsWith("/api/") ? url : API + url, {
    method, headers, body: body === undefined ? undefined : JSON.stringify(body),
  });
  const data = await response.json().catch(() => ({}));
  if (response.status === 403 && url !== "/session") window.dispatchEvent(new Event("work:forbidden"));
  if (!response.ok) throw Object.assign(new Error(data.error || "操作未完成，请重试"), { status: response.status });
  return data;
}

export const escapeHTML = (value = "") => String(value ?? "").replace(/[&<>"']/g, char => ({
  "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
})[char]);
export const e = escapeHTML;
export const path = encodeURIComponent;

const paths = {
  home:'<rect x="3.5" y="3.5" width="7" height="7" rx="1.4"/><rect x="13.5" y="3.5" width="7" height="7" rx="1.4"/><rect x="3.5" y="13.5" width="7" height="7" rx="1.4"/><rect x="13.5" y="13.5" width="7" height="7" rx="1.4"/>',
  taskList:'<rect x="5" y="5" width="14" height="16" rx="2"/><path d="M9 5V3h6v2M9 10h6m-6 4h6m-6 4h4"/>',
  database:'<ellipse cx="12" cy="5.5" rx="7" ry="2.5"/><path d="M5 5.5v13a7 2.5 0 0 0 14 0v-13M5 12a7 2.5 0 0 0 14 0"/>',
  pulse:'<path d="M2.5 12H7l3-6 4 12 3-6h4.5"/>',
  handover:'<path d="M3 8h17m-4-4 4 4-4 4m5 4H4m4-4-4 4 4 4"/>',
  clipboardCheck:'<rect x="5" y="5" width="14" height="16" rx="2"/><path d="M9 5V3h6v2m-6 8 2.5 2.5L16 11"/>',
  building:'<path d="M4 21h16M6 21V4h9v17m0-12h3v12M9 8h3m-3 4h3m-3 4h3"/>',
  userBadge:'<rect x="3" y="5" width="18" height="14" rx="2"/><circle cx="9" cy="10" r="2"/><path d="M6 15a3 3 0 0 1 6 0m3-5h3m-3 4h3"/>',
  shared:'<path d="m12 3 9 5-9 5-9-5 9-5ZM3 12l9 5 9-5M3 16l9 5 9-5"/>',
  send:'<path d="m3 10 18-7-7 18-3-8-8-3Zm8 3L21 3"/>',
  dashboard:'<rect x="3" y="4" width="18" height="15" rx="2"/><path d="M8 14v-3m4 3V7m4 7V9m-8 13h8"/>',
  archive:'<rect x="3" y="4" width="18" height="5" rx="1.5"/><path d="M5 9v11h14V9m-9 4h4"/>',
  gear:'<circle cx="12" cy="12" r="3"/><path d="M10 3h4l.7 2.4 1.9 1.1 2.4-.7 2 3.4-1.7 1.7v2.2l1.7 1.7-2 3.4-2.4-.7-1.9 1.1L14 21h-4l-.7-2.4-1.9-1.1-2.4.7-2-3.4 1.7-1.7v-2.2L3 9.2l2-3.4 2.4.7 1.9-1.1Z"/>',
  bell:'<path d="M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9m-8 12a2 2 0 0 0 4 0"/>',
  inbox:'<path d="M4 5h16l2 10v4H2v-4zM2 15h6l2 2h4l2-2h6"/>',
  files:'<path d="M7 4h10l3 3v13H7zM4 7v13M10 12h7m-7 4h5"/>',
  flow:'<rect x="9" y="3" width="6" height="5" rx="1"/><rect x="3" y="16" width="6" height="5" rx="1"/><rect x="15" y="16" width="6" height="5" rx="1"/><path d="M12 8v4H6v4m6-4h6v4"/>',
  apps:'<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18m-12 0v11"/>',
  sidebar:'<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M9 4v16"/>',
  menu:'<path d="M4 6h16M4 12h16M4 18h16"/>',
  chevron:'<path d="m7 10 5 5 5-5"/>',
  info:'<circle cx="12" cy="12" r="9"/><path d="M12 11v5m0-8h.01"/>',
  search:'<circle cx="10.5" cy="10.5" r="5.5"/><path d="m15 15 4 4"/>',
  settings:'<path d="M5 5v14m7-14v14m7-14v14M3 9h4m3 6h4m3-7h4"/>',
  shield:'<path d="M12 3 5 6v5c0 4 2.5 7.3 7 10 4.5-2.7 7-6 7-10V6l-7-3Z"/><path d="m9 12 2 2 4-4"/>',
  users:'<circle cx="9" cy="8" r="3"/><path d="M3 20v-2a5 5 0 0 1 5-5h2a5 5 0 0 1 5 5v2m1-7a5 5 0 0 1 5 5v2m-5-15a3 3 0 0 1 0 6"/>',
  plus:'<path d="M12 5v14M5 12h14"/>',
  right:'<path d="M4 12h15m-6-5 6 5-6 5"/>',
  down:'<path d="M12 4v15m-5-6 5 6 5-6"/>',
  check:'<path d="m5 12 4 4L19 6"/>',
  play:'<path d="m8 5 12 7-12 7z"/>',
  link:'<path d="M10 13a3 3 0 0 0 5 .5l4-4a3 3 0 0 0-4-4l-2 2m1 3a3 3 0 0 0-5-.5l-4 4a3 3 0 0 0 4 4l2-2"/>',
  branch:'<path d="M6 4v12m0-4c2-5 9-1 12-5m-12 5c2 5 9 1 12 5"/><circle cx="6" cy="4" r="2"/><circle cx="18" cy="5" r="2"/><circle cx="18" cy="19" r="2"/>',
  agent:'<rect x="4" y="7" width="16" height="12" rx="3"/><path d="M12 4v3m-4 6h1m6 0h1m-6 3h4"/>',
  moon:'<path d="M20.9 13.3A9 9 0 0 1 10.7 3.1a9 9 0 1 0 10.2 10.2Z"/>',
  sun:'<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19m0-14-1.5 1.5m-11 11L5 19"/>',
  code:'<path d="m8 7-5 5 5 5m8-10 5 5-5 5m-3-13-2 16"/>',
  exit:'<path d="M11 5H5v14h6m-1-7h11m-4-4 4 4-4 4"/>',
  close:'<path d="m6 6 12 12M18 6 6 18"/>',
  download:'<path d="M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4"/>',
  // Eye icons from web/app/harness-motion.js (MIT).
  eye:'<path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8S1 12 1 12z"/><circle cx="12" cy="12" r="3"/>',
  "eye-off":'<path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19M14.12 14.12a3 3 0 1 1-4.24-4.24M1 1l22 22"/>',
};
export const icon = name => `<svg class="icon" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">${paths[name] || paths.files}</svg>`;
export const brandName = "Luma Flow";
export const wordmark = (href = "#home") => `<a class="wordmark" href="${e(href)}" aria-label="${brandName}">
  <img class="brand-mark" src="/work/lumaskill-mark.svg" alt="" width="32" height="32">
  <span class="brand-name"><span>Luma</span> <span>Flow</span></span>
</a>`;
export function button(label, action, { kind = "secondary", id = "", glyph = "", extra = "" } = {}) {
  return `<button type="button" class="button ${kind}" data-action="${action}" ${id ? `data-id="${e(id)}"` : ""} ${extra}>${glyph ? icon(glyph) : ""}${e(label)}</button>`;
}

export function revealContentTab(tab) {
  const list = tab.parentElement;
  const bounds = list.getBoundingClientRect();
  const {left,right} = tab.getBoundingClientRect();
  if (right > bounds.right) list.scrollLeft += right - bounds.right;
  else if (left < bounds.left) list.scrollLeft += left - bounds.left;
}

export function selectContentTab(tab) {
  const list = tab.closest('[role="tablist"]');
  for (const item of list.querySelectorAll('[role="tab"]')) {
    item.setAttribute("aria-selected", String(item === tab));
    item.tabIndex = item === tab ? 0 : -1;
  }
  for (const panel of list.parentElement.querySelectorAll('[role="tabpanel"]')) {
    panel.hidden = panel.getAttribute("aria-labelledby") !== tab.id;
  }
  for (const actions of list.parentElement.querySelectorAll("[data-tab-actions]")) {
    actions.hidden = actions.dataset.tabActions !== tab.id;
  }
  tab.focus({preventScroll:true});
  revealContentTab(tab);
}

export const statusLabels = {
  queued:"待执行", running:"执行中", waiting:"待审批", waiting_approval:"待审批", needs_input:"待补充",
  succeeded:"已完成", failed:"执行失败", cancelled:"已取消", pending:"待执行", skipped:"已跳过",
  pending_input:"等待输入", cancelling:"正在取消",
};
export const status = v => `<span class="status" data-status="${e(v)}">${e(statusLabels[v] || v || "待执行")}</span>`;
export const time = (value, full = false) => value && !value.startsWith("0001") ? new Intl.DateTimeFormat("zh-CN", {
  ...(full ? {year:"numeric",second:"2-digit"} : {}), month:"2-digit", day:"2-digit", hour:"2-digit", minute:"2-digit",
}).format(new Date(value)) : "—";
export const empty = (title, help = "") => `<div class="empty"><strong>${e(title)}</strong>${help ? `<p>${e(help)}</p>` : ""}</div>`;
export const opt = (value, text, chosen) => `<option value="${e(value)}" ${String(value) === String(chosen) ? "selected" : ""}>${e(text)}</option>`;

export function field(id, label, { value = "", type = "text", required = false, options, help = "", extra = "", hideLabel = false, trailingAction = "", name: fieldName = id } = {}) {
  const name = e(id);
  const helpId = name + "-help";
  const attr = `id="${name}" name="${e(fieldName)}" aria-invalid="false" data-error="${name}-error" ${help ? `aria-describedby="${helpId}"` : ""} ${required ? "required" : ""} ${extra}`;
  const control = options ? `<select ${attr}>${options}</select>` : type === "textarea" ?
    `<textarea ${attr}>${e(value)}</textarea>` : `<input ${attr} type="${type}" ${type === "file" ? "" : `value="${e(value)}"`}>`;
  const content = trailingAction ? `<div class="field-with-action">${control}${trailingAction}</div>` : control;
  return `<div class="field"><label for="${name}"${hideLabel ? ' class="sr-only"' : ""}>${e(label)}</label>${content}<span id="${name}-error" class="field-error">请检查「${e(label)}」</span>${help ? `<span id="${helpId}" class="field-help">${e(help)}</span>` : ""}</div>`;
}

function markValidity(control) {
  if (!control.matches?.("[data-error]")) return;
  const invalid = control.matches(":user-invalid");
  const errorId = control.dataset.error;
  const descriptions = (control.getAttribute("aria-describedby") || "").split(/\s+/).filter(id => id && id !== errorId);
  if (invalid) descriptions.push(errorId);
  control.setAttribute("aria-invalid", String(invalid));
  if (descriptions.length) control.setAttribute("aria-describedby", descriptions.join(" "));
  else control.removeAttribute("aria-describedby");
}
for (const name of ["blur", "invalid", "input", "change"]) {
  document.addEventListener(name, event => markValidity(event.target), true);
}


export const passwordVisibility = id => `<button type="button" class="button ghost password-visibility"
  aria-controls="${e(id)}" aria-label="显示密码" title="显示密码">${icon("eye")}</button>`;

document.addEventListener("click",event => {
  const control = event.target.closest?.(".password-visibility");
  if (!control) return;
  const input = document.getElementById(control.getAttribute("aria-controls"));
  if (!input || control.closest("form") !== input.form) return;
  const visible = input.type === "password";
  input.type = visible ? "text" : "password";
  const label = visible ? "隐藏密码" : "显示密码";
  control.setAttribute("aria-label",label);
  control.title = label;
  control.innerHTML = icon(visible ? "eye-off" : "eye");
});

export function verifyPasswordConfirmation(form, fieldName, confirmName) {
  const confirm = form.elements[confirmName];
  if (form.elements[fieldName].value === confirm.value) return;
  confirm.focus();
  throw new Error("两次输入的密码不一致");
}

export const duplicateMessage = '<p class="config-conflict" data-config-conflict role="status" hidden></p>';
export const duplicateFieldMessage = (id, field = "") => `<p id="${e(id)}" class="config-conflict"
  data-config-conflict="${e(field)}" role="status" hidden></p>`;

export function bindDuplicateCheck(panel, url, selector, values) {
  const form = panel.querySelector("form");
  const spots = form.querySelectorAll("[data-config-conflict]");
  let ticket = 0, timer;
  function show(result = {}) {
    for (const spot of spots) {
      const key = spot.dataset.configConflict;
      const message = (key ? result.conflicts?.[key] : result.message) || "";
      spot.hidden = !message;
      spot.textContent = message;
    }
  }
  async function check() {
    clearTimeout(timer);
    const next = ++ticket;
    const body = values(form);
    if (!body) { show(); return true; }
    const result = await request(url,"POST",body);
    if (!panel.open || next !== ticket) return false;
    show(result);
    return !result.duplicate;
  }
  function schedule(event) {
    if (!event.target.matches(selector)) return;
    show();
    ticket++;
    clearTimeout(timer);
    timer = setTimeout(() => {
      check().catch(() => { /* Saving checks again and displays any request error. */ });
    },180);
  }
  form.addEventListener("input",schedule);
  form.addEventListener("change",schedule);
  panel.addEventListener("close",() => { clearTimeout(timer); ticket++; },{once:true});
  return check;
}
