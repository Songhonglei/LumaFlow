export const API = "/api/work/v1";

export async function request(url, method = "GET", body, key) {
  const headers = { Accept: "application/json" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (key) headers["Idempotency-Key"] = key;
  const response = await fetch(url.startsWith("/api/") ? url : API + url, {
    method, headers, body: body === undefined ? undefined : JSON.stringify(body),
  });
  const data = await response.json().catch(() => ({}));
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
  code:'<path d="m8 7-5 5 5 5m8-10 5 5-5 5m-3-13-2 16"/>',
  exit:'<path d="M11 5H5v14h6m-1-7h11m-4-4 4 4-4 4"/>',
  close:'<path d="m6 6 12 12M18 6 6 18"/>',
  download:'<path d="M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4"/>',
};
export const icon = name => `<svg class="icon" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">${paths[name] || paths.files}</svg>`;
export const wordmark = () => `<a class="wordmark" href="#home"><span class="brand-icon">${icon("logo")}</span>LumaLoop</a>`;
export function button(label, action, { kind = "secondary", id = "", glyph = "", extra = "" } = {}) {
  return `<button type="button" class="button ${kind}" data-action="${action}" ${id ? `data-id="${e(id)}"` : ""} ${extra}>${glyph ? icon(glyph) : ""}${e(label)}</button>`;
}

const statuses = {
  queued:"待执行", running:"执行中", waiting:"待审批", waiting_approval:"待审批", needs_input:"待补充",
  succeeded:"已完成", failed:"执行失败", cancelled:"已取消", pending:"待执行", skipped:"已跳过",
  pending_input:"等待输入", cancelling:"正在取消",
};
export const status = v => `<span class="status" data-status="${e(v)}">${e(statuses[v] || v || "待执行")}</span>`;
export const time = value => value && !value.startsWith("0001") ? new Intl.DateTimeFormat("zh-CN", {
  month:"2-digit", day:"2-digit", hour:"2-digit", minute:"2-digit",
}).format(new Date(value)) : "—";
export const empty = (title, help = "") => `<div class="empty"><strong>${e(title)}</strong>${help ? `<p>${e(help)}</p>` : ""}</div>`;
export const opt = (value, text, chosen) => `<option value="${e(value)}" ${String(value) === String(chosen) ? "selected" : ""}>${e(text)}</option>`;

export function field(id, label, { value = "", type = "text", required = false, options, help = "", extra = "" } = {}) {
  const attr = `id="${e(id)}" name="${e(id)}" aria-invalid="false" data-error="${e(id)}-error" ${required ? "required" : ""} ${extra}`;
  const control = options ? `<select ${attr}>${options}</select>` : type === "textarea" ?
    `<textarea ${attr}>${e(value)}</textarea>` : `<input ${attr} type="${type}" ${type === "file" ? "" : `value="${e(value)}"`}>`;
  return `<div class="field"><label for="${e(id)}">${e(label)}</label>${control}<span id="${e(id)}-error" class="field-error">请检查「${e(label)}」</span>${help ? `<span class="field-help">${e(help)}</span>` : ""}</div>`;
}

export function inputFields(fields, values = {}) {
  return fields.map(item => {
    const id = "f-" + item.key;
    if (item.type === "enum") {
      return field(id,item.label,{required:item.required,options:opt("", "请选择", values[item.key]) + (item.options || []).map(option => opt(option,option,values[item.key])).join("")});
    }
    if (item.type === "boolean") {
      return field(id, item.label, { required:item.required, options: opt("", "请选择", values[item.key]) + opt("true", "是", values[item.key]) + opt("false", "否", values[item.key]) });
    }
    return field(id, item.label, {
      value:values[item.key], required:item.required, type:item.type === "attachment" ? "file" : item.type,
      extra:item.type === "number" ? 'step="any"' : item.type === "attachment" ? 'accept=".csv,.txt,.md,.json,text/plain,text/csv"' : 'maxlength="12000"',
      help:item.type === "attachment" ? "支持文本和 CSV，单文件不超过 64 KB。" : "",
    });
  }).join("");
}

export async function readInput(form, fields) {
  const data = new FormData(form);
  const pairs = [];
  for (const item of fields) {
    const value = data.get("f-" + item.key);
    if (item.type === "attachment") {
      if (!(value instanceof File) || !value.name) continue;
      if (value.size > 64 * 1024) throw new Error(`「${item.label}」超过 64 KB`);
      pairs.push([item.key, { name:value.name, text:await value.text() }]);
    } else if (value !== undefined && value !== null && value !== "") {
      pairs.push([item.key, item.type === "number" ? Number(value) : item.type === "boolean" ? value === "true" : value]);
    }
  }
  return Object.fromEntries(pairs);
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
