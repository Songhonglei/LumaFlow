import { e, empty, icon, status } from "./components.js";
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
    const current = group.find(item => item.canDecide) ||
      priorities.map(state => group.find(item => item.status === state)).find(Boolean);
    return {...node,after,status:current?.status || node.status,handler:current?.handler || node.handler};
  });
}

export function runGraph(nodes, selected, automatic = new Set()) {
  if (!selected) return empty("这次任务没有流程节点");
  const groups = rowsFor(nodes).map(group => `<div class="run-level">${group.map(node => {
    const [label, glyph] = types[node.type] || ["步骤","flow"];
    const autoApproved = node.type === "approval" && node.status === "succeeded" && automatic.has(node.id);
    const before = (node.after || []).map(id => nodes.find(step => step.id === id)?.name).filter(Boolean);
    return `<button class="node run-node" type="button" data-action="select-run-node" data-id="${e(node.id)}"
      aria-pressed="${node.id === selected.id}" title="${e(before.length ? "前置节点：" + before.join("、") : "起始节点")}">
      <span class="tile-icon">${icon(glyph)}</span><span class="run-node-label">
      <strong>${e(node.name)}</strong><small>${autoApproved ? "自动通过" : label}${node.route ? (node.route === "true" ? " · 命中" : " · 默认") : ""}</small>
      <small class="run-node-handler">${autoApproved ? "处理人 · 系统" : "处理人 · " + e(node.handler || node.assignee?.name || node.assignee?.account || (node.type === "approval" ? "待指定审批人" : "系统执行"))}</small>
      ${status(node.status)}</span>
    </button>`;
  }).join("")}</div>`).join("");
  return `<div id="run-canvas" class="canvas run-canvas" role="region" tabindex="0" aria-label="任务流程图">
    <svg class="canvas-links" aria-hidden="true"><defs><marker id="run-edge-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path d="M 1 1 L 9 5 L 1 9"/></marker></defs></svg>
    <div class="run-levels">${groups}</div>
  </div>`;
}
