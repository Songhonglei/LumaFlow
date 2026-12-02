import { button, e, empty, field, icon, opt } from "./components.js";
import { localFilterBar, matchesFilter, filterEmpty } from "./lists.js";

export const resourceKinds = {
  agent:"Agent 角色", external_agent:"外部 Agent", mcp:"MCP 工具", api:"业务 API", llm:"模型 API",
};

const scopeOf = item => item.managed || item.shared ? "shared" : item.flowScoped ? "flow" : item.preset ? "preset" : "space";
const scopeLabels = {space:"空间专用",flow:"流程专用",shared:"共享",preset:"部署预设"};
const stateOf = item => item.disabled || item.voided ? "inactive" : "active";

function list(items, glyph, describe, type, emptyLabel, platform) {
  if (!items.length) return empty(emptyLabel);
  return `<ul class="start-list">${items.map(item => {
    const info = describe(item);
    return `<li class="start-item resource-item">
      <span class="tile-icon">${icon(glyph)}</span>
      <div class="resource-name"><h3>${e(item.name)}</h3>${info ? `<p class="muted">${e(info)}</p>` : ""}
        ${item.referenced || item.voided ? `<details class="resource-detail"><summary>查看详情</summary>
          ${item.referenced ? "<p>流程正在引用此资源。</p>" : ""}
          ${item.voided ? `<p>${item.restricted ? "此空间的共享授权已停用。" : "此资源已停用，现有历史可查。"}${item.reason ? " " + e(item.reason) : ""}</p>` : ""}
        </details>` : ""}</div>
      <div class="resource-actions">
        ${item.voided ? `<span class="resource-state">${item.restricted ? "授权已停用" : item.managed || platform ? "已停用" : "已作废"}</span>` : ""}
        ${platform ? button("编辑","platform-edit",{id:item.id,kind:"text"}) +
          button(item.disabled ? "恢复" : "停用","platform-toggle",{id:item.id,kind:"text"}) : ""}
        ${item.managed && !item.voided && Object.keys(item.defaults || {}).length ? button("设置参数","shared-configure",{id:item.id,kind:"text"}) : ""}
        ${item.canEnable ? button("启用","shared-enable",{id:item.id,kind:"text"}) : ""}
        ${item.canDisable ? button("停用","shared-disable",{id:item.id,kind:"text"}) : ""}
        ${item.editable ? button("编辑", "edit-" + type, {id:item.id,kind:"text"}) : ""}
        ${item.canVoid ? button("作废", "void-" + type, {id:item.id,kind:"text"}) : ""}
        ${item.canDelete ? button("删除", "delete-" + type, {id:item.id,kind:"text error"}) : ""}
      </div>
    </li>`;
  }).join("")}</ul>`;
}

export function resourcePanels(resources, selected, platform = false, filters = {}) {
  const tabs = Object.entries(resourceKinds).map(([kind,label]) => ({
    kind, label, items:kind === "agent" ? resources.agents : resources.connections.filter(item => item.kind === kind),
  }));
  const scope = platform ? [["all","所有空间"],["projects","指定空间"]] : Object.entries(scopeLabels);
  const filterKey = platform ? "platform-resources" : "resources";
  return `<section class="panel resource-panels">
    ${localFilterBar(filterKey,filters,"搜索资源",[["scope","作用范围",scope,"全部范围"],
      ["status","状态",[["active","有效"],["inactive","已停用或作废"]],"全部状态"]])}
    <div class="content-tabs resource-tabs" role="tablist" aria-label="资源类型">
      ${tabs.map(({kind,label,items}) => {
        const count = items.filter(item => !item.voided).length;
        return `<button type="button" role="tab" id="resource-tab-${kind}" data-kind="${kind}"
          aria-selected="${selected === kind}" tabindex="${selected === kind ? 0 : -1}">
          ${label} <span class="resource-count" aria-label="${count} 项有效">${count}</span>
        </button>`;
      }).join("")}
    </div>
    ${tabs.map(({kind,label,items}) => {
      const agent = kind === "agent";
      const type = agent ? "agent" : "connection";
      const register = agent ? resources.canManageAgents : resources.canManageConnections;
      const describe = agent
        ? item => [resources.executors.find(executor => executor.id === item.executorId)?.name || item.executorId, item.model, item.managed ? "共享" : item.shared ? "共享角色" : item.flowScoped ? "流程专用" : "空间专用"].filter(Boolean).join(" · ")
        : item => [item.operation || item.model, item.managed ? "共享" : item.preset ? "部署预设" : item.flowScoped ? "流程专用" : "空间专用"].filter(Boolean).join(" · ");
      const metadata = platform ? item => item.scope === "all" ? "所有空间" : `指定空间 · ${item.projects?.length || 0} 个` : describe;
      const filtered = items.filter(item => matchesFilter(filters,[item.name,metadata(item)],{
        scope:platform ? item.scope === "all" ? "all" : "projects" : scopeOf(item),status:stateOf(item),
      }));
      const addShared = !platform && resources.sharedAvailable?.some(item => item.kind === kind);
      return `<section class="resource-panel" role="tabpanel" aria-labelledby="resource-tab-${kind}" tabindex="0"${selected === kind ? "" : " hidden"}>
        ${register || addShared ? `<div class="resource-tools">
          ${addShared ? button("添加共享资源","shared-add",{id:kind,glyph:"plus"}) : ""}
          ${register ? button("注册 " + label,platform ? "platform-new" : "new-" + type,{id:kind,glyph:"plus",kind:"primary"}) : ""}
        </div>` : '<p class="resource-note muted">请联系管理员配置资源。</p>'}
        ${list(filtered,agent ? "agent" : "link",metadata,type,filterEmpty(filters,"还没有资源"),platform)}
      </section>`;
    }).join("")}
  </section>`;
}

export function agentFields(agent, executors) {
  return field("name","角色名称",{value:agent.name,required:true,extra:'maxlength="100"'}) +
    field("executorId","执行器",{required:true,options:opt("","选择执行器",agent.executorId) + executors.map(item => opt(item.id,item.name,agent.executorId)).join("")}) +
    field("model","模型标识",{value:agent.model,help:"留空时使用执行器的默认模型。",extra:'maxlength="160"'}) +
    field("prompt","工作指令",{value:agent.prompt,type:"textarea",required:true,extra:'maxlength="10000"'});
}

export function connectionFields(connection, canConfigureCredential = true) {
  const kind = connection.kind || "mcp";
  return field("name","连接名称",{value:connection.name,required:true,extra:'maxlength="100"'}) +
    `<input type="hidden" name="kind" value="${e(kind)}">` +
    field("endpoint","服务地址",{value:connection.endpoint,type:"url",required:true,extra:'maxlength="2000"'}) +
    `<div data-connection-field="method">${field("method","请求方法",{options:opt("POST","POST",connection.method) + opt("GET","GET",connection.method)})}</div>
    <div data-connection-field="status">${field("statusEndpoint","状态查询地址",{value:connection.statusEndpoint,type:"url",
      extra:'maxlength="2000"',help:"启用异步 Agent 时填写与服务地址同源的 GET 地址。同步调用留空。"})}</div>
    <div data-connection-field="operation">${field("operation","MCP 工具名",{value:connection.operation,required:true,extra:'maxlength="160"'})}</div>
    <div data-connection-field="model">${field("model","模型标识",{value:connection.model,required:true,extra:'maxlength="160"'})}</div>` +
    (canConfigureCredential ? field("secretEnv","凭证环境变量",{value:connection.secretEnv,help:"例如 LUMAFLOW_SECRET_MCP_TOKEN。无需鉴权时留空。",extra:'pattern="LUMAFLOW_SECRET_[A-Z0-9_]+" maxlength="100"'}) : "");
}

export function showConnectionFields(form) {
  const kind = form.elements.kind.value;
  const visible = ({mcp:"operation",llm:"model"})[kind] || "method";
  for (const container of form.querySelectorAll("[data-connection-field]")) {
    const setting = container.dataset.connectionField;
    container.hidden = setting !== visible && !(setting === "status" && kind === "external_agent");
    container.querySelector("input,select").disabled = container.hidden;
  }
}
