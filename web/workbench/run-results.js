import { button, e, empty, status } from "./components.js";
import { dateLabel } from "./date-time.js";
import { rowsFor } from "./editor.js";

const labels = {
  subject:"主体", account:"科目", balance:"余额", line:"行号", count:"数量",
  checked:"已检查", exceptions:"异常明细", source:"来源", rule:"检查规则",
  fields:"字段", required:"所需材料", matched:"是否命中", type:"类型", content:"内容",
  text:"文本", summary:"摘要", message:"说明",
};
const isRecord = value => value !== null && typeof value === "object" && !Array.isArray(value);
const isScalar = value => value === null || typeof value !== "object";
const fieldName = (key, names) => names.get(key)?.label ?? (Object.hasOwn(labels,key) ? labels[key] : key);
const scalar = value => value === true ? "是" : value === false ? "否" : (value ?? "—");

const fieldValue = (key,value,names) => names.get(key)?.type==="date" && /^\d{4}-\d{2}-\d{2}$/.test(value) ? dateLabel(value) : value;

function rowsTable(rows, keys, names, title) {
  return `<div class="list result-table" role="region" tabindex="0" aria-label="${e(title)}"><table>
    <thead><tr>${keys.map(key => `<th scope="col">${e(fieldName(key,names))}</th>`).join("")}</tr></thead>
    <tbody>${rows.map(row => `<tr>${keys.map((key,index) => {
      const tag = index === 0 ? "th" : "td";
      const value = Object.hasOwn(row,key) ? fieldValue(key,row[key],names) : null;
      return `<${tag} ${index === 0 ? 'scope="row"' : ""} data-label="${e(fieldName(key,names))}">${e(scalar(value))}</${tag}>`;
    }).join("")}</tr>`).join("")}</tbody></table></div>`;
}

function formatValue(value, names, title = "结果明细") {
  if (Array.isArray(value)) {
    if (!value.length) return '<p class="muted">无记录</p>';
    if (value.every(item => isRecord(item) && Object.values(item).every(isScalar))) {
      const keys = [...new Set(value.flatMap(Object.keys))];
      if (keys.length && keys.length <= 8) return rowsTable(value,keys,names,title);
    }
    return `<ul class="result-values">${value.map(item => `<li>${formatValue(item,names,title)}</li>`).join("")}</ul>`;
  }
  if (isRecord(value)) {
    const fields = Object.entries(value);
    if (!fields.length) return '<p class="muted">结果为空</p>';
    const text = typeof value.text === "string" ? value.text : "";
    const rest = text ? fields.filter(([key]) => key !== "text") : fields;
    return (text ? `<p class="result-text">${e(text)}</p>` : "") +
      (rest.length ? `<dl class="result-fields">${rest.map(([key,item]) => {
        const label = fieldName(key,names);
        return `<dt>${e(label)}</dt><dd>${formatValue(fieldValue(key,item,names),names,label)}</dd>`;
      }).join("")}</dl>` : "");
  }
  return `<p class="result-text">${e(scalar(value))}</p>`;
}

function formatResult(value, fields) {
  const names = new Map(fields.map(field => [field.key,field]));
  // Recognize the built-in balance check while preserving other connector schemas.
  if (isRecord(value) && /^示例规则 BS-NEGATIVE-1$/.test(value.rule) &&
      Number.isInteger(value.checked) && Number.isInteger(value.count) && Array.isArray(value.exceptions)) {
    const {checked, count, exceptions, rule, source, ...rest} = value;
    const summary = count ? `发现 ${count} 条异常` : "未发现异常";
    return `<div class="result-metrics"><strong class="${count ? "result-issue" : ""}">${summary}</strong><span>已检查 ${checked} 条</span></div>
      <p class="result-source muted">${[source,rule].filter(Boolean).map(e).join(" · ")}</p>
      ${exceptions.length ? formatValue(exceptions,names,"异常明细") : ""}
      ${Object.keys(rest).length ? formatValue(rest,names) : ""}`;
  }
  return formatValue(value,names);
}

export function resultBody(entry, url, fields) {
  if (!entry || entry.loading) return '<p class="muted">正在加载…</p>';
  if (entry.error) return `<div class="row"><p>结果加载失败</p>${button("重试","retry-result",{id:url,kind:"text"})}</div>`;
  return formatResult(entry.data,fields);
}

function resultArtifacts(entries, run, view) {
  return entries.map(item => `<div class="result-item" data-result="${e(item.url)}">
    <div class="result-body" aria-live="polite">${resultBody(view.cache.get(item.url),item.url,run.fields || [])}</div>
  </div>`).join("");
}

function nodeDescription(node, entries, run, view) {
  const receipt = (label,value) => `<div class="row document-receipt">${label} <code>${e(value)}</code>
    ${button("复制","copy-receipt",{kind:"text",extra:`data-receipt="${e(value)}" aria-label="复制${label}"`})}</div>`;
  const note = node.note || (node.status === "waiting_approval" ? "等待审批" :
    node.status === "running" ? "正在执行" : "暂无结果");
  return (node.note || !entries.length ? `<p class="muted">${e(note)}</p>` : "") +
    (node.externalReceipt?.connection ? `<p class="muted">连接 ${e(node.externalReceipt.connection)}</p>` : "") +
    (node.externalReceipt?.jobId ? receipt("外部任务号",node.externalReceipt.jobId) : "") +
    (node.receipt ? receipt("外部请求编号",node.receipt) : "") +
    resultArtifacts(entries,run,view);
}

export function businessResults(run, view, selected, actions = "") {
  const evidence = run.evidence || [];
  const current = evidence.filter(item => item.attempt === run.attempt);
  const past = evidence.filter(item => item.attempt < run.attempt);
  const nodes = rowsFor(run.nodes || []).flat();
  const table = (entries, title) => {
    const ordered = new Map(nodes.map(node => [node.id,{name:node.name,outputs:[]}]));
    for (const item of entries) {
      const id = item.nodeId || item.name;
      if (!ordered.has(id)) ordered.set(id,{name:item.name,outputs:[]});
      ordered.get(id).outputs.push(item);
    }
    return `<table class="result-list" aria-label="${e(title)}">
      <colgroup><col class="result-node-column"><col></colgroup>
      <thead><tr><th scope="col">节点名称</th><th scope="col">结果描述</th></tr></thead>
      <tbody>${[...ordered.values()].filter(node => node.outputs.length).map(node => `<tr>
        <th scope="row">${e(node.name)}</th><td>${resultArtifacts(node.outputs,run,view)}</td>
      </tr>`).join("")}</tbody>
    </table>`;
  };
  const index = nodes.findIndex(node => node.id === selected?.id);
  const previous = index > 0 ? nodes.slice(0,index) : [];
  const expanded = view.expandedDescription === selected?.id;
  const attempts = [...new Set(past.map(item => item.attempt))].sort((a,b) => b - a);
  return `<div class="run-results">
    ${previous.length ? `<details class="result-history" id="result-previous" ${view.openPrevious === selected.id ? "open" : ""}>
      <summary>更多之前节点 <span class="muted">${previous.length} 个</span></summary>
      <ul class="previous-nodes">${previous.map(node => `<li>
        <header><strong>${e(node.name)}</strong>${status(node.status)}</header>
        ${nodeDescription(node,current.filter(item => item.nodeId === node.id),run,view)}
      </li>`).join("")}</ul>
    </details>` : ""}
    ${selected ? `<article class="run-entry">
      <header class="run-entry-heading"><h2>${e(selected.name)}</h2>${status(selected.status)}${actions}</header>
      <div id="run-node-description" class="run-entry-description" data-expanded="${expanded}">
        ${nodeDescription(selected,current.filter(item => item.nodeId === selected.id),run,view)}
      </div>
      <button type="button" class="button text run-entry-more" data-action="toggle-run-description" data-id="${e(selected.id)}"
        aria-controls="run-node-description" aria-expanded="${expanded}" hidden>${expanded ? "收起" : "展示全部"}</button>
    </article>` : (current.length ? table(current,"本次运行结果") : empty("本次暂无运行记录"))}
    ${attempts.length ? `<details class="result-history" id="result-history" ${view.historyOpen ? "open" : ""}>
      <summary>历史结果 <span class="muted">${past.length} 项</span></summary>
      ${attempts.map(attempt => `<section class="result-attempt"><h3>第 ${e(attempt)} 次运行</h3>
        ${table(past.filter(item => item.attempt === attempt),`第 ${attempt} 次运行结果`)}</section>`).join("")}</details>` : ""}
  </div>`;
}
