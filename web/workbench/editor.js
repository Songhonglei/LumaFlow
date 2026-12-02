import { e, field, button, opt, icon, empty } from "./components.js";

const nodeTypes = {
  script:["脚本", "code"], approval:["人工审批", "check"], condition:["条件", "branch"], api:["业务 API", "link"],
  subflow:["子流程", "flow"], agent:["Agent 角色", "agent"], external_agent:["外部 Agent", "agent"], mcp:["MCP 工具", "link"], llm:["模型 API", "agent"],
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
  if (!draft.nodes.length) return empty("还没有节点", "从左侧选择第一个节点。");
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
  return `<section><h3>输入映射</h3>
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

function subflowMappings(draft, node, details) {
  if (!details) return "";
  const refs = references(draft,node);
  const mappings = (details.fields || []).map(item => {
    const selected = node.mapping?.[item.key] || "";
    const entries = refs.some(([ref]) => ref === selected) || !selected ? refs : [...refs,[selected,selected]];
    return field("child-in-" + item.key,item.label + (item.required ? "（必填）" : ""),{
      options:opt("","请选择",selected) + entries.map(([ref,label]) => opt(ref,label,selected)).join(""),
      extra:`data-child-input="${e(item.key)}"`,
    });
  }).join("");
  const sources = (details.outputs || []).map(item => `${item.name}（${item.id}）`).join("、");
  const outputs = Object.entries(node.outputs || {}).map(([key,value],i) => `<div class="row mapping">
    ${field("child-out-key-" + i,"输出编码",{value:key,extra:`data-output-key="${e(key)}" pattern="[a-z][a-z0-9_]{0,39}"`})}
    ${field("child-out-ref-" + i,"节点编码.结果字段",{value,extra:`data-output-ref="${e(key)}"`})}
    ${button("移除","remove-output",{id:key,kind:"text"})}
  </div>`).join("");
  return `<section><h3>输入映射</h3>${mappings || '<p class="muted">无需输入</p>'}</section>
    <section><h3>输出映射</h3>${outputs && sources ? `<p class="muted">${e(sources)}</p>` : ""}${outputs}
    ${sources ? button("添加输出","add-output",{glyph:"plus",kind:"text"}) : '<p class="muted">子流程没有可映射的输出节点</p>'}</section>`;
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
    config = field("node-subflow", "子流程版本", {options:resourceOptions(catalog.subflows || [],node.config,"选择已发布版本")});
  } else if (node.type === "approval") {
    config = field("node-assignee", "审批人", { options:opt("", "选择空间成员", node.assignee) + catalog.members.map(user => opt(user.id, user.name, node.assignee)).join("") });
  } else if (node.type === "agent") {
    config = field("node-config", "Agent 角色", { options:resourceOptions(catalog.agents, node.config, "选择已配置角色") });
    config += `<div class="row end">${button(catalog.agents.length ? "管理 Agent 角色" : "注册 Agent 角色", "node-resources", { id:node.type, kind:"text", glyph:"right" })}</div>`;
  } else if (node.type !== "condition") {
    config = field("node-config", node.type === "mcp" ? "MCP 工具" : "连接", { options:resourceOptions(catalog.connections.filter(item => item.kind === node.type), node.config, "选择已授权连接") });
    config += `<div class="row end">${button(node.type === "mcp" ? "查看 MCP 工具" : "查看连接", "node-resources", { id:node.type, kind:"text", glyph:"right" })}</div>`;
  }
  if (["llm","approval","agent"].includes(node.type)) {
    config += field("node-prompt", node.type === "approval" ? "审批说明" : "任务说明", { type:"textarea", value:node.prompt });
  }
  if (node.type === "condition") {
    const refs = references(draft, node);
    config = field("node-field", "比较字段", { options:opt("", "请选择", node.field) + refs.map(([id, name]) => opt(id, name, node.field)).join("") })
      + field("node-equals", "等于", { value:node.equals, help:"命中时走命中路线，其余走默认路线。" });
  }
  return `<aside class="panel inspector"><h2>节点设置</h2><section>
    ${field("node-name", "节点名称", { value:node.name, required:true })}${config}
    ${branch ? field("node-route", "分支路线", { options:opt("", "请选择", node.route) + opt("true", "命中", node.route) + opt("false", "默认", node.route) }) : ""}
    <details ${chosen.length || branch ? "open" : ""}><summary>前置节点${chosen.length ? ` · ${chosen.length}` : ""}</summary>
      ${others.length ? others.map(other => `<label class="check"><input type="checkbox" data-parent="${e(other.id)}" ${chosen.includes(other.id) ? "checked" : ""}>${e(other.name)}</label>`).join("") : '<p class="muted">当前没有其他节点。</p>'}
    </details></section>
    ${node.type === "subflow" ? subflowMappings(draft,node,catalog.subflowDetails?.[node.config]) : ""}
    ${["script","api","external_agent","mcp","llm"].includes(node.type) ? mappingFields(draft, node) : ""}
    ${button("移除节点", "remove-node", { kind:"text error" })}
    </aside>`;
}

export function editorBody(draft, selected, tab, catalog) {
  if (tab === "form") {
    return `<div class="panel editor-fields"><div class="row"><h2>发起表单</h2>${button("添加字段", "add-field", { glyph:"plus", kind:"text" })}</div>
      ${draft.fields.length ? draft.fields.map((item, i) => `<fieldset>
        <legend class="sr-only">字段 ${i + 1}</legend>
        ${field(`field-label-${i}`, "字段名称", { value:item.label, extra:`data-field-index="${i}" data-key="label"` })}
        ${field(`field-key-${i}`, "字段标识", { value:item.key, extra:`data-field-index="${i}" data-key="key" pattern="[a-z][a-z0-9_]{0,39}"` })}
        ${field(`field-type-${i}`, "类型", { extra:`data-field-index="${i}" data-key="type"`, options:Object.entries(fieldTypes).map(([value,label]) => opt(value,label,item.type)).join("") })}
        <label class="check"><input type="checkbox" data-field-index="${i}" data-key="required" ${item.required ? "checked" : ""}>必填</label>
        ${button("移除", "remove-field", { id:i.toString(), kind:"text error" })}
        ${item.type === "enum" ? '<div class="enum-options">' + field(`field-options-${i}`, "选项，每行一个", { type:"textarea", value:(item.options || []).join("\n"), extra:`data-field-index="${i}" data-key="options"` }) + '</div>' : ""}
      </fieldset>`).join("") : empty("还没有表单字段", "添加经办人发起流程时需要填写的内容。")}</div>`;
  }
  return `<div class="designer"><section class="panel toolbox"><h2>添加节点</h2>
    ${Object.entries(nodeTypes).map(([type,[label,glyph]]) => button(label, "add-node", { id:type, glyph, kind:"ghost", extra:'draggable="true"' })).join("")}
    </section>
    <section class="canvas" id="flow-canvas" aria-label="流程画布"><h2>流程画布</h2>${flowCanvas(draft, selected)}</section>
    ${inspector(draft, draft.nodes.find(n => n.id === selected), catalog)}</div>`;
}

export function connectCanvas(canvas, draft, horizontal = false) {
  const svg = canvas?.querySelector(".canvas-links");
  if (!svg) return;
  const ns = "http://www.w3.org/2000/svg";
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
