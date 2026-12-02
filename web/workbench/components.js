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
  logo:'<path d="M14 5a4 4 0 0 0-6 1L5 12a4 4 0 0 0 6 4l3-4"/><path d="M10 19a4 4 0 0 0 6-1l3-6a4 4 0 0 0-6-4l-3 4"/>',
  home:'<rect x="3.5" y="3.5" width="7" height="7" rx="1.4"/><rect x="13.5" y="3.5" width="7" height="7" rx="1.4"/><rect x="3.5" y="13.5" width="7" height="7" rx="1.4"/><rect x="13.5" y="13.5" width="7" height="7" rx="1.4"/>',
  bell:'<path d="M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9m-8 12a2 2 0 0 0 4 0"/>',
  inbox:'<path d="M4 5h16l2 10v4H2v-4zM2 15h6l2 2h4l2-2h6"/>',
  files:'<path d="M7 4h10l3 3v13H7zM4 7v13M10 12h7m-7 4h5"/>',
  flow:'<rect x="9" y="3" width="6" height="5" rx="1"/><rect x="3" y="16" width="6" height="5" rx="1"/><rect x="15" y="16" width="6" height="5" rx="1"/><path d="M12 8v4H6v4m6-4h6v4"/>',
  apps:'<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18m-12 0v11"/>',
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
};
export const icon = name => `<svg class="icon" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">${paths[name] || paths.files}</svg>`;
export const wordmark = (href = "#home") => `<a class="wordmark" href="${e(href)}"><span class="brand-icon">${icon("logo")}</span>Luma Flow</a>`;
export function button(label, action, { kind = "secondary", id = "", glyph = "", extra = "" } = {}) {
  return `<button type="button" class="button ${kind}" data-action="${action}" ${id ? `data-id="${e(id)}"` : ""} ${extra}>${glyph ? icon(glyph) : ""}${e(label)}</button>`;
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
  tab.focus({preventScroll:true});
  tab.scrollIntoView({block:"nearest",inline:"nearest",container:"nearest"});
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

export function field(id, label, { value = "", type = "text", required = false, options, help = "", extra = "", hideLabel = false } = {}) {
  const attr = `id="${e(id)}" name="${e(id)}" aria-invalid="false" data-error="${e(id)}-error" ${required ? "required" : ""} ${extra}`;
  const control = options ? `<select ${attr}>${options}</select>` : type === "textarea" ?
    `<textarea ${attr}>${e(value)}</textarea>` : `<input ${attr} type="${type}" ${type === "file" ? "" : `value="${e(value)}"`}>`;
  return `<div class="field"><label for="${e(id)}"${hideLabel ? ' class="sr-only"' : ""}>${e(label)}</label>${control}<span id="${e(id)}-error" class="field-error">请检查「${e(label)}」</span>${help ? `<span class="field-help">${e(help)}</span>` : ""}</div>`;
}

function markValidity(control) {
  if (!control.matches?.("[data-error]")) return;
  const invalid = control.matches(":user-invalid");
  control.setAttribute("aria-invalid", String(invalid));
  if (invalid) control.setAttribute("aria-describedby", control.dataset.error);
  else control.removeAttribute("aria-describedby");
}
for (const name of ["blur", "invalid", "input", "change"]) {
  document.addEventListener(name, event => markValidity(event.target), true);
}
