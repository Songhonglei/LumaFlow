import { button, e, empty } from "./components.js";
import { rowsFor } from "./editor.js";

const labels = {
  subject:"主体", account:"科目", balance:"余额", line:"行号", count:"数量",
  checked:"已检查", exceptions:"异常明细", source:"来源", rule:"检查规则",
  fields:"字段", required:"所需材料", matched:"是否命中", type:"类型", content:"内容",
  text:"文本", summary:"摘要", message:"说明",
};
const isRecord = value => value !== null && typeof value === "object" && !Array.isArray(value);
const isScalar = value => value === null || typeof value !== "object";
const fieldName = (key, names) => names.get(key) ?? (Object.hasOwn(labels,key) ? labels[key] : key);
const scalar = value => value === true ? "是" : value === false ? "否" : (value ?? "—");

function rowsTable(rows, keys, names, title) {
  return `<div class="list result-table" role="region" tabindex="0" aria-label="${e(title)}"><table>
    <thead><tr>${keys.map(key => `<th scope="col">${e(fieldName(key,names))}</th>`).join("")}</tr></thead>
    <tbody>${rows.map(row => `<tr>${keys.map((key,index) => {
      const tag = index === 0 ? "th" : "td";
      const value = Object.hasOwn(row,key) ? row[key] : null;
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
        return `<dt>${e(label)}</dt><dd>${formatValue(item,names,label)}</dd>`;
      }).join("")}</dl>` : "");
  }
  return `<p class="result-text">${e(scalar(value))}</p>`;
}

function formatResult(value, fields) {
  const names = new Map(fields.map(field => [field.key,field.label]));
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

export function businessResults(run, view) {
  const items = run.evidence || [];
  const current = items.filter(item => item.attempt === run.attempt);
  const past = items.filter(item => item.attempt < run.attempt);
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
        <th scope="row">${e(node.name)}</th>
        <td>${node.outputs.map(item => `<div class="result-item" data-result="${e(item.url)}">
          <div class="result-body" aria-live="polite">${resultBody(view.cache.get(item.url),item.url,run.fields || [])}</div>
        </div>`).join("")}</td>
      </tr>`).join("")}</tbody>
    </table>`;
  };
  const attempts = [...new Set(past.map(item => item.attempt))].sort((a,b) => b - a);
  return `<section class="panel run-results" aria-labelledby="results-title">
    <header class="panel-head"><h2 id="results-title">运行结果</h2></header>
    ${current.length ? table(current,"本次运行结果") : empty("本次暂无结果")}
    ${past.length ? `<details class="result-history" id="result-history" ${view.historyOpen ? "open" : ""}>
      <summary>历史结果 <span class="muted">${past.length} 项</span></summary>
      ${attempts.map(attempt => `<section class="result-attempt"><h3>第 ${e(attempt)} 次运行</h3>
        ${table(past.filter(item => item.attempt === attempt),`第 ${attempt} 次运行结果`)}</section>`).join("")}</details>` : ""}
  </section>`;
}
