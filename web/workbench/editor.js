import { e, field, button, opt, icon, empty } from "./components.js";

const nodeTypes = {
  script:["脚本", "code"], approval:["人工审批", "check"], condition:["条件", "branch"], api:["业务 API", "link"],
  subflow:["子流程", "flow"], external_agent:["Agent", "agent"], mcp:["MCP 工具", "link"], llm:["模型 API", "agent"],
};
export const types = nodeTypes;
const fieldTypes = { text:"文本", number:"数字", date:"日期", boolean:"是／否", enum:"下拉选项", attachment:"文本附件", document:"合同原件" };
export const blankFlow = projectId => ({ projectId, id:"", name:"", revision:0, version:0, fields:[], nodes:[] });

export function addNode(draft, type) {
  const config = { script:"summary" };
  const last = draft.nodes.at(-1);
  let suffix = draft.nodes.length + 1;
  while (draft.nodes.some(x => x.id === "step_" + suffix)) suffix++;
  const node = { id:"step_" + suffix, name:nodeTypes[type][0], type, config:config[type] || "", mapping:{}, after:last ? [last.id] : [] };
  draft.nodes.push(node);
  return node.id;
}

export function rowsFor(nodes) {
  const byId = new Map(nodes.map(node => [node.id, node]));
  const levels = new Map();
  const visiting = new Set();
  function level(node) {
    if (levels.has(node.id)) return levels.get(node.id);
    if (visiting.has(node.id)) return 0;
    visiting.add(node.id);
    const parents = (node.after || []).map(id => byId.get(id)).filter(Boolean);
    const value = parents.length ? 1 + Math.max(...parents.map(level)) : 0;
    visiting.delete(node.id);
    levels.set(node.id, value);
    return value;
  }
  const grouped = [];
  for (const node of nodes) (grouped[level(node)] ||= []).push(node);
  return grouped.filter(Boolean);
}

function flowCanvas(draft, selected) {
  if (!draft.nodes.length) return empty("还没有节点", "从上方选择第一个节点。");
  return `<svg class="canvas-links" aria-hidden="true"></svg><div class="node-rows">${rowsFor(draft.nodes).map(row => `

    <div class="node-row">${row.map(node => `<button class="node" type="button" data-action="select-node" data-id="${e(node.id)}" title="${e((node.after || []).map(id => draft.nodes.find(step => step.id === id)?.name).filter(Boolean).join("、") || "起始节点")}" aria-pressed="${node.id === selected}">
      <span class="tile-icon">${icon(nodeTypes[node.type]?.[1])}</span>
      <span>${e(node.name)}<small>${e(nodeTypes[node.type]?.[0])}${node.route ? (node.route === "true" ? " · 命中" : " · 默认") : ""}</small></span>
    </button>`).join("")}</div>`).join("")}</div>`;
}

function references(draft, node) {
  return [
    ...draft.fields.map(f => [`input.${f.key}`, `表单 · ${f.label}`]),
    ...(node.after || []).flatMap(id => {
      const step = draft.nodes.find(n => n.id === id);
      if (step?.type === "subflow") return Object.keys(step.outputs || {}).map(key => [`${id}.${key}`,`${step.name} · ${key}`]);
      return step ? [[`${id}.count`, `${step.name} · count`], [`${id}.matched`, `${step.name} · matched`], [`${id}.text`, `${step.name} · text`]] : [];
    }),
  ];
}

function mappingFields(draft, node) {
  const refs = references(draft, node);
  return `<section id="mapping" tabindex="-1"><h3>输入映射</h3>
    ${Object.entries(node.mapping || {}).map(([key, value], i) => {
      const items = refs.some(x => x[0] === value) || !value ? refs : [...refs, [value, value]];
      return `<div class="row mapping">
        ${field(`map-key-${i}`, "参数名", { value:key, extra:`data-map-key="${e(key)}" pattern="[a-z][a-z0-9_]{0,39}"` })}
        ${field(`map-ref-${i}`, "来源", { extra:`data-map-ref="${e(key)}"`, options: opt("", "请选择", value) + items.map(([id, name]) => opt(id, name, value)).join("") })}
        ${button("移除映射", "remove-map", { id:key, kind:"text error" })}
      </div>`;
    }).join("")}
    ${button("添加映射", "add-map", { glyph:"plus", kind:"text" })}
  </section>`;
}

function resourceOptions(items, selected, hint) {
  const missing = selected && !items.some(item => item.id === selected);
  return opt("",hint,selected) + (missing ? opt(selected,"原资源不可用，请重新选择",selected) : "") +
    items.map(item => opt(item.id,item.name,selected)).join("");
}

function subflowMappingSources(draft, node, fieldType) {
  return references(draft,node).filter(([ref]) => {
    const [scope, key] = ref.split(".");
    if (scope === "input") {
      const source = draft.fields.find(item => item.key === key);
      return source?.type === fieldType || fieldType === "text" && ["date","enum"].includes(source?.type);
    }
    const upstream = draft.nodes.find(item => item.id === scope);
    if (upstream?.type === "subflow") return true;
    const types = {count:"number",matched:"boolean",text:"text"};
    const supported = {script:"count",condition:"matched",llm:"text"};
    return (supported[upstream?.type] === key || !supported[upstream?.type]) && types[key] === fieldType &&
      !["approval","agent"].includes(upstream?.type);
  });
}

function subflowMappings(draft, node, details) {
  if (!details) return "";
  const mappings = item => {
    const fixed = Object.hasOwn(node.constants || {},item.key);
    const selected = fixed ? "__constant" : node.mapping?.[item.key] || "";
    const refs = subflowMappingSources(draft,node,item.type);
    const options = refs.some(([ref]) => ref === selected) || !selected || fixed ? refs : [...refs,[selected,"需重新选择 · " + selected]];
    const help = !fixed && !selected && options.find(([key]) => key === "input." + item.key) ? "可使用同名表单字段。" : "";
    let constantChoices;
    if (item.type === "enum") constantChoices = opt("","请选择") + (item.options || []).map(value => opt(value,value,node.constants?.[item.key])).join("");
    if (item.type === "boolean") constantChoices = opt("","请选择",String(node.constants?.[item.key] ?? "")) + opt("true","是",String(node.constants?.[item.key])) + opt("false","否",String(node.constants?.[item.key]));
    return field("child-in-" + item.key,item.label + (item.required ? "（必填）" : ""),{
      options:opt("","请选择",selected) + options.map(([ref,label]) => opt(ref,label,selected)).join("") +
        (["document","attachment"].includes(item.type) ? "" : opt("__constant","固定值",selected)),
      help,extra:`data-child-input="${e(item.key)}"`,
    }) + (fixed ? field("child-fixed-" + item.key,"固定值",{
      value:node.constants[item.key] == null ? "" : String(node.constants[item.key]),options:constantChoices,
      type:item.type === "text" ? "text" : item.type,
      extra:`data-child-fixed="${e(item.key)}" data-value-type="${e(item.type)}" ${item.type === "number" ? 'step="any"' : ""}`,
    }) : "");
  };
  const required = (details.fields || []).filter(item => item.required).map(mappings).join("");
  const optional = (details.fields || []).filter(item => !item.required).map(mappings).join("");
  const sources = (details.outputs || []).flatMap(item => Object.entries(item.results || {}).map(([result,type]) =>
    [item.id + "." + result,item.name + " · " + result]));
  const dynamic = (details.outputs || []).some(item => !item.results);
  const outputs = Object.entries(node.outputs || {}).map(([key,value],i) => {
    const known = sources.some(([ref]) => ref === value);
    const options = opt("","请选择",known ? value : (value ? "__custom" : "")) +
      sources.map(([ref,label]) => opt(ref,label,value)).join("") +
      (dynamic || value && !known ? opt("__custom","指定连接的结果字段",value && !known ? "__custom" : "") : "");
    return `<div class="row mapping">
      ${field("child-out-key-" + i,"输出编码",{value:key,extra:`data-output-key="${e(key)}" pattern="[a-z][a-z0-9_]{0,39}"`})}
      ${field("child-out-source-" + i,"结果来自",{options,extra:`data-output-source="${e(key)}"`})}
      ${value && !known ? field("child-out-ref-" + i,"节点编码.结果字段",{value:value === "__custom" ? "" : value,extra:`data-output-ref="${e(key)}"`}) : ""}
      ${button("移除","remove-output",{id:key,kind:"text"})}
    </div>`;
  }).join("");
  return `<section><h3>输入映射</h3>${required || (optional ? "" : '<p class="muted">无需输入</p>')}
    ${optional ? `<details data-optional-mapping><summary>可选输入</summary>${optional}</details>` : ""}</section>
    <section><h3>输出映射</h3>${outputs}
    ${sources.length || dynamic ? button("添加输出","add-output",{glyph:"plus",kind:"text"}) : '<p class="muted">子流程没有可映射的输出节点</p>'}</section>`;
}

function inspector(draft, node, catalog) {
  if (!node) return `<aside class="panel inspector">${empty("选择一个节点", "在画布上选择节点以配置参数。")}</aside>`;
  const others = draft.nodes.filter(n => n.id !== node.id);
  const chosen = node.after || [];
  const branch = others.some(n => chosen.includes(n.id) && n.type === "condition");
  let config = "";
  if (node.type === "script") {
    config = field("node-config", "脚本模板", { options:opt("summary", "汇总字段", node.config) + opt("negative_balances", "负余额检查（示例）", node.config) });
  } else if (node.type === "subflow") {
    const selected = (catalog.subflows || []).find(item => item.id === node.config && item.flowId !== draft.id);
    const placeholder = node.config && !selected ? "原子流程不可用，请重新搜索" : "输入至少 2 个字符";
    config = `<search><form id="subflow-search-form" aria-label="搜索子流程" data-selected-name="${e(selected?.flowName || "")}">
      <div class="field"><label for="subflow-search">子流程</label>
      <div class="subflow-picker">
        <input id="subflow-search" name="subflow-search" type="text" role="combobox" aria-autocomplete="list"
          aria-expanded="false" aria-controls="subflow-options" autocomplete="off"
          placeholder="${placeholder}" value="${e(selected?.flowName || "")}">
        <button type="submit" class="button icon subflow-search-button" aria-label="搜索子流程" title="搜索子流程"
          tabindex="-1">${icon("search")}</button>
        <ul id="subflow-options" class="subflow-options" role="listbox" aria-label="匹配的子流程" hidden></ul>
      </div>
      <p id="subflow-search-status" class="field-help" role="status"></p></div>
    </form></search>`;
  } else if (node.type === "approval") {
    const method = node.approvalSource || node.approvalMode || "single";
    const modes = {single:"指定成员", all:"会签 · 全员通过", any:"或签 · 一人通过", space_owner:"动态 · 空间负责人", flow_owner:"动态 · 主流程负责人", initiator:"动态 · 发起人"};
    config = field("approval-method","审批方式",{options:Object.entries(modes).map(([key,name])=>opt(key,name,method)).join("")});
    if (method === "single") {
      config += field("node-assignee","审批人",{options:opt("","选择空间成员",node.assignee) + catalog.members.map(user=>opt(user.id,user.name,node.assignee)).join("")});
    } else if (["all","any"].includes(method)) {
      config += `<fieldset class="approval-options" id="node-assignees" tabindex="-1"><legend>审批人（2–20 人）</legend>
        ${catalog.members.map(user=>`<label class="check"><input type="checkbox" data-reviewer value="${e(user.id)}" ${node.assignees?.includes(user.id)?"checked":""}>${e(user.name)}</label>`).join("")}</fieldset>
        <p class="field-help">任一人退回即结束本轮。${method==="all"?"本人自动审核后，其他人仍需审核。":"首个决定生效。"}</p>`;
    } else {
      config += '<p class="field-help">发起任务时确定审批人，后续人员变化不影响已有任务。</p>';
    }
    config += '<p class="field-help">正式运行时，审批人与发起人相同会自动通过。需要独立复核时，请指定其他人。</p>';
  } else if (node.type !== "condition") {
    config = field("node-config", node.type === "mcp" ? "MCP 工具" : "连接", { options:resourceOptions(catalog.connections.filter(item => item.kind === node.type), node.config, "选择已授权连接") });
    config += `<div class="row end">${button(node.type === "mcp" ? "查看 MCP 工具" : "查看连接", "node-resources", { id:node.type, kind:"text", glyph:"right" })}</div>`;
  }
  if (["llm","approval"].includes(node.type)) {
    config += field("node-prompt", node.type === "approval" ? "审批说明" : "任务说明", { type:"textarea", value:node.prompt });
  }
  if (node.type === "condition") {
    const refs = references(draft, node);
    config = field("node-field", "比较字段", { options:opt("", "请选择", node.field) + refs.map(([id, name]) => opt(id, name, node.field)).join("") })
      + field("node-equals", "等于", { value:node.equals, help:"命中时走命中路线，其余走默认路线。" });
  }
  return `<aside class="panel inspector"><header class="inspector-head"><h2>节点设置</h2>
    ${button("移除节点", "remove-node", { kind:"text error" })}</header><section>
    ${field("node-name", "节点名称", { value:node.name, required:true })}${config}
    ${branch ? field("node-route", "分支路线", { options:opt("", "请选择", node.route) + opt("true", "命中", node.route) + opt("false", "默认", node.route) }) : ""}
    <details ${chosen.length || branch ? "open" : ""}><summary id="dependencies">前置节点${chosen.length ? ` · ${chosen.length}` : ""}</summary>
      ${others.length ? others.map(other => `<label class="check"><input type="checkbox" data-parent="${e(other.id)}" ${chosen.includes(other.id) ? "checked" : ""}>${e(other.name)}</label>`).join("") : '<p class="muted">当前没有其他节点。</p>'}
    </details></section>
    ${node.type === "subflow" ? subflowMappings(draft,node,catalog.subflowDetails?.[node.config]) : ""}
    ${["script","api","external_agent","mcp","llm"].includes(node.type) ? mappingFields(draft, node) : ""}
    </aside>`;
}

export function flowProblems(draft, catalog) {
  const issues = [];
  if (!draft.name.trim()) issues.push({label:"填写流程名称",target:"name"});
  if (!draft.nodes.length) issues.push({label:"添加至少一个节点",target:"canvas"});
  const keys = new Set();
  for (const [index,field] of draft.fields.entries()) {
    if (!field.label?.trim()) issues.push({label:`为第 ${index + 1} 个字段填写名称`,target:"field-label-" + index});
    if (!/^[a-z][a-z0-9_]{0,39}$/.test(field.key) || keys.has(field.key)) {
      issues.push({label:`检查字段「${field.label || index + 1}」的标识，须唯一且以小写字母开头`,target:"field-key-" + index});
    }
    keys.add(field.key);
    if (field.type === "enum" && !field.options?.length) issues.push({label:`给「${field.label || index + 1}」添加选项`,target:"field-options-" + index});
  }
  const nodes = new Map(draft.nodes.map(node => [node.id,node]));
  const visited = new Set();
  const visiting = new Set();
  function hasCycle(node) {
    if (visited.has(node.id)) return false;
    if (visiting.has(node.id)) return true;
    visiting.add(node.id);
    const cycle = (node.after || []).some(id => nodes.has(id) && hasCycle(nodes.get(id)));
    visiting.delete(node.id);
    if (!cycle) visited.add(node.id);
    return cycle;
  }
  for (const node of draft.nodes) {
    const add = (problem,target) => issues.push({label:`${node.name || node.id} · ${problem}`,node:node.id,target});
    if (!node.name?.trim()) add("填写节点名称","node-name");
    if (hasCycle(node)) add("检查前置节点，流程中有循环依赖","dependencies");
    if (node.type === "approval" && ["all","any"].includes(node.approvalMode)) {
      const ids = node.assignees || [];
      if (ids.length<2 || ids.length>20 || ids.some(id=>!catalog.members.some(user=>user.id===id))) add("选择 2–20 位可审批成员","node-assignees");
    } else if (node.type === "approval" && !node.approvalSource && !catalog.members.some(user => String(user.id) === String(node.assignee))) {
      add("选择可用的审批人","node-assignee");
    }
    if (node.type === "condition" && !node.field) add("选择比较字段","node-field");
    if (["api","llm","mcp","external_agent"].includes(node.type) &&
        !catalog.connections.some(connection => connection.kind === node.type && connection.id === node.config)) {
      add("选择可用的连接","node-config");
    }
    if (Object.values(node.mapping || {}).some(ref => !ref || (ref.startsWith("input.") && !keys.has(ref.slice(6))))) {
      add("检查输入映射","mapping");
    }
  }
  return issues;
}

export function editorBody(draft, selected, tab, catalog) {
  if (tab === "form") {
    return `<div class="panel editor-fields">
      ${draft.fields.length ? draft.fields.map((item, i) => `<fieldset>
        <legend class="sr-only">字段 ${i + 1}</legend>
        ${field(`field-label-${i}`, "字段名称", { value:item.label, extra:`data-field-index="${i}" data-key="label"` })}
        ${field(`field-key-${i}`, "字段标识", { value:item.key, extra:`data-field-index="${i}" data-key="key" pattern="[a-z][a-z0-9_]{0,39}"` })}
        ${field(`field-type-${i}`, "类型", { extra:`data-field-index="${i}" data-key="type"`, options:Object.entries(fieldTypes).map(([value,label]) => opt(value,label,item.type)).join("") })}
        ${field(`field-width-${i}`, "字段宽度", { extra:`data-field-index="${i}" data-key="width"`, options:opt("full","整行（默认）",item.width || "full") + opt("half","半行",item.width) })}
        <div class="row field-operations">
          <label class="check"><input type="checkbox" data-field-index="${i}" data-key="required" ${item.required ? "checked" : ""}>必填</label>
          ${button("上移","move-field",{id:String(i),kind:"text",extra:i === 0 ? 'disabled data-step="-1"' : 'data-step="-1"'})}
          ${button("下移","move-field",{id:String(i),kind:"text",extra:i + 1 === draft.fields.length ? 'disabled data-step="1"' : 'data-step="1"'})}
          ${button("移除", "remove-field", { id:String(i), kind:"text error" })}</div>
        ${item.type === "enum" ? '<div class="enum-options">' + field(`field-options-${i}`, "选项，每行一个", { type:"textarea", value:(item.options || []).join("\n"), extra:`data-field-index="${i}" data-key="options"` }) + '</div>' : ""}
      </fieldset>`).join("") : empty("还没有表单字段", "添加经办人发起流程时需要填写的内容。")}</div>`;
  }
  return `<div class="designer"><section class="panel toolbox" aria-labelledby="add-node-title"><h2 id="add-node-title">添加节点</h2>
    ${Object.entries(nodeTypes).map(([type,[label,glyph]]) => button(label, "add-node", { id:type, glyph, kind:"ghost", extra:'draggable="true"' })).join("")}
    </section>
    <section class="canvas" id="flow-canvas" aria-label="流程画布"><div class="row"><h2>流程画布</h2>${draft.nodes.length ? button("定位当前节点","locate-node",{kind:"text"}) : ""}</div>${flowCanvas(draft, selected)}</section>
    ${inspector(draft, draft.nodes.find(n => n.id === selected), catalog)}</div>`;
}

export function connectCanvas(canvas, draft, horizontal = false) {
  const svg = canvas?.querySelector(".canvas-links");
  if (!svg) return;
  const ns = "http://www.w3.org/2000/svg";
  // A previous SVG size must not keep a smaller canvas scrollable.
  svg.setAttribute("width","0");
  svg.setAttribute("height","0");
  const stage = canvas.getBoundingClientRect();
  svg.setAttribute("viewBox", `0 0 ${canvas.scrollWidth} ${canvas.scrollHeight}`);
  svg.setAttribute("width", canvas.scrollWidth);
  svg.setAttribute("height", canvas.scrollHeight);
  for (const edge of svg.querySelectorAll(":scope > path")) edge.remove();
  const cards = new Map([...canvas.querySelectorAll(".node")].map(element => [element.dataset.id, element.getBoundingClientRect()]));
  for (const node of draft.nodes) {
    const child = cards.get(node.id);
    if (!child) continue;
    for (const source of node.after || []) {
      const parent = cards.get(source);
      if (!parent || (horizontal ? child.left <= parent.right : child.top <= parent.bottom)) continue;
      const x = rect => Math.round(rect.left + rect.width / 2 - stage.left + canvas.scrollLeft);
      const start = Math.round(parent.bottom - stage.top + canvas.scrollTop);
      const end = Math.round(child.top - stage.top + canvas.scrollTop);
      const middle = Math.round((start + end) / 2);
      const path = document.createElementNS(ns,"path");
      if (horizontal) {
        const y = rect => Math.round(rect.top + rect.height / 2 - stage.top + canvas.scrollTop);
        const left = Math.round(parent.right - stage.left + canvas.scrollLeft);
        const right = Math.round(child.left - stage.left + canvas.scrollLeft);
        const center = Math.round((left + right) / 2);
        path.setAttribute("d", `M ${left} ${y(parent)} C ${center} ${y(parent)}, ${center} ${y(child)}, ${right} ${y(child)}`);
        path.setAttribute("marker-end", "url(#run-edge-arrow)");
      } else {
        path.setAttribute("d", `M ${x(parent)} ${start} C ${x(parent)} ${middle}, ${x(child)} ${middle}, ${x(child)} ${end}`);
      }
      if (node.route) path.dataset.route = node.route;
      svg.append(path);
    }
  }
}
