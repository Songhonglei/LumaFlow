import { e, icon, opt } from "./components.js";

const fileLimit = 64 * 1024;
const documentLimit = 5 * 1024 * 1024;
const encoder = new TextEncoder();
const fileText = new TextDecoder("utf-8",{fatal:true,ignoreBOM:true});

export function submissionForm(view) {
  const release = view.releases[0];
  const picker = view.releases.length > 1 ? `<div class="submission-picker field">
      <label for="submit-flow">流程</label>
      <select id="submit-flow">${view.releases.map(item => opt(item.id,`${item.name} · v${item.version}`,release.id)).join("")}</select>
    </div>` : "";
  return `<form id="submission-form" class="panel submission-form" aria-labelledby="submission-title" method="post" ${view.note ? 'aria-describedby="submission-return-note"' : ""} novalidate>
    <div class="submission-content">
      ${picker}
      <div id="submission-fields"></div>
      <p class="notice error submission-error" role="alert" tabindex="-1" hidden></p>
    </div>
    <div class="submission-actions">
      <span class="muted" data-required-progress role="status"></span>
      <button type="submit" class="button primary">${e(view.submitLabel)}</button>
    </div>
  </form>`;
}

export function renderSubmissionFields(fields, values) {
  const controls = [];
  for (let index = 0; index < fields.length; index++) {
    const field = fields[index], next = fields[index + 1];
    const paired = field.width === "half" && next?.width === "half";
    controls.push(formField(field, values?.[field.key], paired));
    if (paired) {
      controls.push(formField(next, values?.[next.key], true));
      index++;
    }
  }
  return controls.join("");
}

export function formField(field, value, paired = false) {
  const id = "f-" + field.key;
  const name = e(id);
  const error = `<p class="submission-field-error" id="${name}-error" hidden></p>`;
  const label = e(field.label);
  const fieldAttrs = `data-field="${name}" data-label="${label}" ${paired ? "data-half" : ""}`;
  const mark = field.required ? ' <span class="required-mark" aria-hidden="true">*</span>' : "";
  const required = field.required ? "required" : "";
  const options = field.type === "boolean" ? [["true","是"],["false","否"]] : (field.options || []).map(option => [option,option]);

  if (options.length && options.length <= 5) {
    const visible = field.required ? options : [...options,["","未选择"]];
    return `<fieldset class="field answer-field" ${fieldAttrs}>
      <legend>${label}${mark}</legend>
      <div class="answer-options">${visible.map(([key,text],index) => `<label class="answer-option" for="${name}-${index}">
        <input type="radio" id="${name}-${index}" name="${name}" value="${e(key)}" aria-invalid="false"
          ${required} ${String(value ?? "") === key ? "checked" : ""}><span>${e(text)}</span>
      </label>`).join("")}</div>${error}</fieldset>`;
  }

  if (field.type === "attachment" || field.type === "document") {
    const original = field.type === "document";
    const prior = typeof value === "string" ? value : "";
    return `<div class="field attachment-field" ${fieldAttrs}>
      <div class="submission-label"><span id="${name}-label">${label}</span>${mark}</div>
      <span id="${name}-help" class="field-help">${original ? "支持 PDF 或 DOCX。合同原件合计不超过 5 MiB。" : "支持 UTF-8 文本或 CSV，单文件不超过 64 KiB。"}</span>
      <div class="attachment-area">
        <input type="file" class="sr-only" id="${name}" name="${name}" aria-invalid="false" aria-labelledby="${name}-label"
          aria-describedby="${name}-help" accept="${original ? ".pdf,.docx" : ".csv,.txt,.md,.json,text/plain,text/csv"}"
          data-original="${original}" data-existing="${e(prior)}" data-required="${Boolean(field.required)}" ${prior ? "" : required}>
        <label class="button secondary pick-file" for="${name}">${icon("files")}<span>${prior ? "更换文件" : "选择文件"}</span></label>
        <span class="file-status muted" aria-live="polite">${prior ? `沿用 ${e(prior)}` : "也可以拖到这里"}</span>
        <button class="button text remove-file" type="button" aria-label="移除${e(field.label)}" ${prior ? "" : "hidden"}>移除</button>
      </div>${error}</div>`;
  }

  const attrs = `id="${name}" name="${name}" aria-invalid="false" ${required}`;
  const control = options.length
    ? `<select ${attrs}>${opt("","请选择",value)}${options.map(([key,text]) => opt(key,text,value)).join("")}</select>`
    : `<input ${attrs} type="${e(field.type)}" value="${e(value)}" ${field.type === "number" ? 'step="any" inputmode="decimal"' : field.type === "text" ? 'maxlength="12000"' : ""}>`;
  const fieldControl = field.type === "date" ? `<div class="submission-date" ${value ? "" : "data-empty"}>
    ${control}<span aria-hidden="true">选择日期</span></div>` : control;
  return `<div class="field submission-field" ${fieldAttrs}>
    <div class="submission-label"><label for="${name}">${label}</label>${mark}</div>${fieldControl}${error}</div>`;
}

for (const event of ["input","change"]) {
  document.addEventListener(event, ({target}) => {
    if (target.matches?.(".submission-date > input")) target.parentElement.toggleAttribute("data-empty",!target.value);
  });
}

export function fieldProblem(field) {
  const input = field.querySelector("input,select");
  const label = field.dataset.label;
  if (input.validity.badInput) return input.type === "number" ? "请输入有效的数字。" : "请选择有效的日期。";
  if (input.validity.valueMissing) return `${input.type === "file" ? "请添加" : input.type === "radio" || input.type === "date" || input.tagName === "SELECT" ? "请选择" : "请填写"}${label}。`;
  if (input.type === "file" && input.files.length) {
    const file = input.files[0];
    if (input.dataset.original === "true") {
      if (file.size > documentLimit) return "文件超过 5 MiB，请选用较小的文件。";
      if (!/\.(pdf|docx)$/i.test(file.name.trim())) return "请选择 PDF 或 DOCX 原件。";
    } else {
      if (file.size > fileLimit) return "文件超过 64 KiB，请选用较小的文件。";
      if (/\.(pdf|docx?)$/i.test(file.name.trim())) return "仅支持 UTF-8 文本或 CSV。";
    }
    if (encoder.encode(file.name).length > 160) return "文件名太长，请缩短文件名后重新选择。";
  }
  if (input.type === "text" && encoder.encode(input.value).length > 12000) return "内容过长，请精简后提交。";
  return "";
}

export function setFieldProblem(field, problem, announce = false) {
  const error = field.querySelector(".submission-field-error");
  if (announce && problem && error.textContent !== problem) {
    document.getElementById("announce").textContent = problem;
  }
  error.textContent = problem;
  error.hidden = !problem;
  for (const control of field.querySelectorAll("input,select")) {
    const ids = [control.type === "file" ? control.id + "-help" : "",problem ? error.id : ""].filter(Boolean);
    control.setAttribute("aria-invalid",String(Boolean(problem)));
    if (ids.length) control.setAttribute("aria-describedby",ids.join(" "));
    else control.removeAttribute("aria-describedby");
  }
}

export function updateAttachment(input) {
  const file = input.files[0];
  const prior = input.dataset.existing;
  const area = input.closest(".attachment-area");
  input.required = input.dataset.required === "true" && !prior;
  area.querySelector(".pick-file span").textContent = file || prior ? "更换文件" : "选择文件";
  area.querySelector(".file-status").textContent = file ? `${file.name} · ${Math.max(1,Math.ceil(file.size / 1024))} KB` : prior ? `沿用 ${prior}` : "也可以拖到这里";
  area.querySelector(".remove-file").hidden = !file && !prior;
}

export async function readFields(panel, schema) {
  const input = {}, keepAttachments = [];
  let documentBytes = 0;
  for (const [index,field] of schema.entries()) {
    const row = panel.children[index];
    const control = row.querySelector("input,select");
    if (field.type === "attachment" || field.type === "document") {
      const file = control.files[0];
      if (!file) {
        if (control.dataset.existing) keepAttachments.push(field.key);
        continue;
      }
      try {
        const buffer = await file.arrayBuffer();
        if (field.type === "document") {
          documentBytes += buffer.byteLength;
          if (documentBytes > documentLimit) {
            setFieldProblem(row,"合同原件合计不能超过 5 MiB。");
            control.focus();
            return null;
          }
          const bytes = new Uint8Array(buffer);
          const fragments = [];
          for (let offset = 0; offset < bytes.length; offset += 8192) {
            fragments.push(String.fromCharCode(...bytes.subarray(offset,offset + 8192)));
          }
          input[field.key] = {name:file.name,base64:btoa(fragments.join(""))};
          continue;
        }
        const text = fileText.decode(buffer);
        const pdfHeader = text.indexOf("%PDF-");
        if ((pdfHeader >= 0 && pdfHeader < 1024 && encoder.encode(text.slice(0,pdfHeader)).length < 1024) ||
            /[\x00-\x08\x0b\x0c\x0e-\x1f]/.test(text)) {
          throw new Error("仅支持 UTF-8 文本或 CSV。");
        }
        input[field.key] = {name:file.name,text};
      } catch {
        setFieldProblem(row,field.type === "document" ? "无法读取文件，请重新选择 PDF 或 DOCX。" : "无法读取文件，请重新选择 UTF-8 文本或 CSV。");
        control.focus();
        return null;
      }
      continue;
    }
    const value = control.type === "radio" ? row.querySelector("input:checked")?.value : control.value;
    if (value !== undefined && value !== "") {
      input[field.key] = field.type === "number" ? Number(value) : field.type === "boolean" ? value === "true" : value;
    }
  }
  return {input,keepAttachments};
}

export function bindSubmission(form, view, submitRun) {
  const panels = new Map();
  const container = form.querySelector("#submission-fields");
  const alert = form.querySelector(".submission-error");
  const button = form.querySelector('[type="submit"]');
  const status = form.querySelector("[data-required-progress]");
  let active = view.releases[0], pending = false;
  const fields = () => panels.get(active.id);
  const focusError = (control, context = control) => {
    control.focus({preventScroll:true});
    context.scrollIntoView({block:"center",inline:"nearest"});
  };
  const showAlert = message => {
    alert.textContent = message;
    alert.hidden = !message;
    if (message) focusError(alert);
  };

  function progress() {
    const required = [...fields().children].filter(row => row.querySelector("input,select").required ||
      row.querySelector('input[type="file"][data-required="true"]'));
    const done = required.filter(row => !fieldProblem(row)).length;
    const label = required.length ? `已填写 ${done} / ${required.length} 项必填` : "";
    if (status.textContent !== label) status.textContent = label;
  }

  function showFields(release) {
    active = release;
    if (!panels.has(release.id)) {
      const panel = document.createElement("div");
      panel.className = "submission-fields";
      panel.innerHTML = renderSubmissionFields(release.fields || [], view.values);
      panels.set(release.id,panel);
    }
    const panel = fields();
    container.replaceChildren(panel);
    if (!panel.children.length) container.append(Object.assign(document.createElement("p"),{
      className:"muted submission-empty",textContent:"此流程无需填写内容。",
    }));
    progress();
  }

  form.querySelector("#submit-flow")?.addEventListener("change",event => {
    showAlert("");
    showFields(view.releases.find(release => release.id === event.target.value));
  });
  form.addEventListener("input",event => {
    const row = event.target.closest("[data-field]");
    if (!row) return;
    row.dataset.edited = "";
    if (event.target.getAttribute("aria-invalid") === "true" && !fieldProblem(row)) setFieldProblem(row,"");
    progress();
  });
  form.addEventListener("focusout",event => {
    const row = event.target.closest("[data-field][data-edited]");
    if (row && !row.contains(event.relatedTarget)) setFieldProblem(row,fieldProblem(row),true);
  });
  form.addEventListener("change",event => {
    if (event.target.type !== "file") return;
    const input = event.target;
    const row = input.closest("[data-field]");
    updateAttachment(input);
    setFieldProblem(row,fieldProblem(row),true);
    progress();
  });
  form.addEventListener("click",event => {
    const remove = event.target.closest(".remove-file");
    if (!remove || pending) return;
    const row = remove.closest("[data-field]");
    const input = row.querySelector("input");
    input.value = "";
    input.dataset.existing = "";
    view.dirty = true;
    updateAttachment(input);
    setFieldProblem(row,"");
    progress();
    input.focus();
  });
  for (const type of ["dragover","dragleave","drop"]) {
    form.addEventListener(type,event => {
      const area = event.target.closest(".attachment-area");
      if (!area) return;
      event.preventDefault();
      area.classList.toggle("dragging",type === "dragover" && !pending);
      if (type !== "drop" || pending) return;
      const row = area.closest("[data-field]");
      const file = area.querySelector("input");
      if (event.dataTransfer.files.length !== 1) {
        setFieldProblem(row,"一次只能添加一个文件。",true);
        return;
      }
      try {
        file.files = event.dataTransfer.files;
        file.dispatchEvent(new Event("change",{bubbles:true}));
      } catch {
        setFieldProblem(row,"请使用「选择文件」添加附件。",true);
      }
    });
  }

  form.addEventListener("submit",async event => {
    event.preventDefault();
    if (pending) return;
    showAlert("");
    let firstInvalid;
    for (const row of view.accepted ? [] : fields().children) {
      const problem = fieldProblem(row);
      setFieldProblem(row,problem);
      if (problem && !firstInvalid) firstInvalid = row.querySelector("input,select");
    }
    if (firstInvalid) {
      focusError(firstInvalid,firstInvalid.closest("[data-field]"));
      return;
    }
    pending = button.disabled = true;
    container.inert = true;
    const picker = form.querySelector("#submit-flow");
    if (picker) picker.disabled = true;
    button.textContent = view.accepted ? "正在查看…" : "正在提交…";
    try {
      const values = view.accepted ? {input:{}} : await readFields(fields(),active.fields || []);
      if (!values) return;
      const ordinary = Object.fromEntries(Object.entries(values.input).filter(([,value]) => !value?.base64));
      if (encoder.encode(JSON.stringify(ordinary)).length > 180 * 1024) {
        throw new Error("表单超过 180 KiB，请缩小附件后重试。");
      }
      await submitRun(active,values);
    } catch (error) {
      showAlert(error.message || "提交未完成，请重试。");
    } finally {
      pending = button.disabled = false;
      container.inert = Boolean(view.accepted);
      if (picker) picker.disabled = Boolean(view.accepted);
      button.textContent = view.accepted ? "查看任务" : view.submitLabel;
      const invalidFile = form.querySelector('input[type="file"][aria-invalid="true"]');
      if (invalidFile && alert.hidden) focusError(invalidFile,invalidFile.closest("[data-field]"));
    }
  });
  showFields(active);
}
