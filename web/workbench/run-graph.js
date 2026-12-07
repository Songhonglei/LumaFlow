import { button, e, empty, icon, status } from "./components.js";
import { rowsFor, types } from "./editor.js";

export function currentRunNode(nodes, id) {
  return nodes.find(node => node.id === id) ?? nodes.find(node => node.canDecide) ??
    nodes.find(node => ["failed","running","waiting_approval","pending_input"].includes(node.status)) ??
    nodes.findLast(node => node.status === "succeeded") ?? nodes[0];
}

export function collapseSubflowNodes(nodes) {
  const parents = new Map(nodes.filter(node => node.subflowId).map(node => [node.id,node.subflowId]));
  const children = new Map();
  for (const node of nodes) {
    if (!node.subflowId) continue;
    if (!children.has(node.subflowId)) children.set(node.subflowId,[]);
    children.get(node.subflowId).push(node);
  }
  const priorities = ["failed","waiting_approval","pending_input","running"];
  return nodes.filter(node => !node.subflowId).map(node => {
    const group = children.get(node.id) || [];
    const after = [...new Set([...(node.after || []),...group.flatMap(item => item.after || [])]
      .map(id => parents.get(id) || id).filter(id => id !== node.id))];
    const current = priorities.find(status => group.some(item => item.status === status));
    return {...node,after,status:current || node.status};
  });
}

const receipt = (label,value) => `<div class="row document-receipt">${label} <code>${e(value)}</code>
  ${button("复制","copy-receipt",{kind:"text",extra:`data-receipt="${e(value)}" aria-label="复制${label}"`})}</div>`;

export function runGraph(nodes, selected, primaryNode = "") {
  if (!selected) return empty("这次任务没有流程节点");
  const metrics = nodes.filter(node => node.status === "succeeded").length;
  const groups = rowsFor(nodes).map(group => `<div class="run-level">${group.map(node => {
    const [label, glyph] = types[node.type] || ["步骤","flow"];
    const before = (node.after || []).map(id => nodes.find(step => step.id === id)?.name).filter(Boolean);
    return `<button class="node run-node" type="button" data-action="select-run-node" data-id="${e(node.id)}"
      aria-pressed="${node.id === selected.id}" title="${e(before.length ? "前置节点：" + before.join("、") : "起始节点")}">
      <span class="tile-icon">${icon(glyph)}</span><span class="run-node-label">
      <strong>${e(node.name)}</strong><small>${label}${node.route ? (node.route === "true" ? " · 命中" : " · 默认") : ""}</small>
      ${status(node.status)}</span>
    </button>`;
  }).join("")}</div>`).join("");
  return `<div id="run-canvas" class="canvas run-canvas" role="region" tabindex="0" aria-label="任务流程图">
    <svg class="canvas-links" aria-hidden="true"><defs><marker id="run-edge-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path d="M 1 1 L 9 5 L 1 9"/></marker></defs></svg>
    <div class="run-levels">${groups}</div>
  </div><div class="run-inspect"><div class="run-selected">
    <h3>${e(selected.name)}</h3>${status(selected.status)}
    ${selected.note ? `<p class="muted">${e(selected.note)}</p>` : ""}
    ${selected.externalReceipt?.connection ? `<p class="muted">连接 ${e(selected.externalReceipt.connection)}</p>` : ""}
    ${selected.externalReceipt?.jobId ? receipt("外部任务号",selected.externalReceipt.jobId) : ""}
    ${selected.receipt ? receipt("外部请求编号",selected.receipt) : ""}
  </div>
  ${selected.canDecide && selected.id !== primaryNode ? `<div class="row">${button("批准","approve",{id:selected.id,kind:"primary",glyph:"check"})}${button("退回","return",{id:selected.id})}</div>` :
     `<span class="muted run-count">${metrics} / ${nodes.length} 个节点已完成</span>`}</div>`;
}
