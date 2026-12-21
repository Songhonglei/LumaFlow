import { button, e, empty, field, opt, statusLabels } from "./components.js";

export const sourceLabels = {manual:"手动发起", webhook:"Webhook", schedule:"定时触发", trial:"试跑"};
export const runSource = run => run.source || (run.version === 0 ? "trial" : run.webhookId ? "webhook" : run.scheduleId ? "schedule" : "manual");
export const personName = (person, id) => person?.name || person?.account || (id ? `编号 ${id}` : "—");
export const waitTime = stamp => {
  if (!stamp) return "—";
  const minutes = Math.max(0, Math.floor((Date.now() - new Date(stamp).getTime()) / 60000));
  if (minutes < 1) return "不足 1 分钟";
  if (minutes < 60) return `${minutes} 分钟`;
  const hours = Math.floor(minutes / 60);
  return hours < 24 ? `${hours} 小时` : `${Math.floor(hours / 24)} 天 ${hours % 24} 小时`;
};

const pageSizes = [[20,"20 条 / 页"],[50,"50 条 / 页"],[100,"100 条 / 页"]];
const choices = (items, selected, first) => opt("",first,selected) + items.map(([id,label]) => opt(id,label,selected)).join("");
const inControl = {hideLabel:true};
const picker = (key,label,items,value,first,options = {}) => field(key,label,{
  ...options,
  options:first ? choices(items,value,first) : items.map(([id,text]) => opt(id,text,value)).join(""),
});
const search = (key,label,value,prefix = "") => field(prefix + key,label,{name:key,type:"search",value,hideLabel:true,
  extra:`maxlength="160" placeholder="${e(label)}"`});
const dateFields = filters => field("start","开始日期",{type:"date",value:filters.start}) +
  field("end","结束日期",{type:"date",value:filters.end});

const taskFields = ["q","mine","status","flowId","flowName","originator","handler","source","spaceId","start","end","pageSize"];
const personalFields = ["flowId","status","start","end","pageSize"];
export const listFields = {
  runs:taskFields, inbox:taskFields,
  "home-todo":personalFields, "home-mine":personalFields,
  "platform-audit":["start","end","action","actor","target","spaceId","pageSize"],
  "space-audit":["start","end","action","actor","target","pageSize"],
  notifications:["unread","pageSize"],
};

export function listQuery(filters, before) {
  const params = new URLSearchParams();
  for (const [key,value] of Object.entries(filters)) {
    if (!value) continue;
    if (key === "start" || key === "end") {
      const date = new Date(value + "T00:00:00");
      if (!Number.isFinite(date.getTime())) continue;
      if (key === "end") date.setDate(date.getDate() + 1);
      params.set(key === "start" ? "from" : "until",date.toISOString());
    } else {
      params.set(key,value);
    }
  }
  if (before) params.set("before",before);
  return params;
}

export function listForm(view, filters, {flows = [], actions = {}, spaces = [], loading = false, compact = false} = {}) {
  const size = picker("pageSize","每页条数",pageSizes,filters.pageSize, "",inControl);
  let quick, advanced = "", advancedKeys = [];
  const pending = ["inbox","home-todo"].includes(view);
  const personal = view.startsWith("home-");
  const statuses = Object.entries(statusLabels).filter(([key]) => pending ? ["waiting","needs_input"].includes(key) :
    !["pending","skipped","disabled","waiting_approval","reminder"].includes(key));
  if (personal) {
    quick = picker("flowId","流程",flows,filters.flowId,"全部流程",inControl) +
      picker("status","状态",statuses,filters.status,"全部状态",inControl) + dateFields(filters);
  } else if (view === "runs" || view === "inbox") {
    quick = search("q","搜索任务",filters.q) +
      search("originator","发起人",filters.originator) + search("handler","当前处理人",filters.handler) +
      picker("status","状态",statuses,filters.status,"全部状态",inControl);
    advanced = (filters.flowId ? picker("flowId","流程",flows,filters.flowId,"全部流程") : "") +
      search("flowName","流程名称",filters.flowName) +
      picker("spaceId","空间",spaces,filters.spaceId,"全部空间") +
      (view === "runs" ? picker("mine","任务范围",[["true","我发起的"]],filters.mine,"全部可见任务") : "") +
      picker("source","来源",Object.entries(sourceLabels),filters.source,"全部来源") + dateFields(filters);
    advancedKeys = ["flowId","flowName","spaceId","mine","source","start","end"];
  } else if (view === "notifications") {
    quick = picker("unread","阅读状态",[["true","未读"]],filters.unread,"全部通知",inControl) + size;
  } else {
    quick = picker("action","操作类型",Object.entries(actions),filters.action,"全部操作",inControl) +
      search("actor","操作者",filters.actor) + search("target","对象关键词",filters.target);
    advanced = dateFields(filters) +
      (view === "platform-audit" ? picker("spaceId","空间",spaces,filters.spaceId,"全部空间") : "");
    advancedKeys = ["start","end","spaceId"];
  }
  const advancedCount = advancedKeys.filter(key => filters[key]).length;
  const more = advanced ? button(`更多筛选${advancedCount ? ` · ${advancedCount}` : ""}`,"toggle-review-advanced",{
    kind:"ghost review-more",glyph:"down",extra:'aria-expanded="false" aria-controls="review-advanced"',
  }) : "";
  const form = `<form class="list-filters review-filter-form${personal ? " personal-filter-form" : ""}" data-review-filter aria-busy="${loading}" novalidate><fieldset ${loading ? "disabled" : ""}>
    <legend class="sr-only">筛选条件</legend>
    <div class="review-quick">${quick}</div>
    ${advanced ? `<div class="review-advanced" id="review-advanced">${advanced}
      ${picker("pageSize","每页条数",pageSizes,filters.pageSize)}</div>` : ""}
    <p id="list-filter-error" class="list-filter-error" role="alert" hidden></p>
    <div class="list-filter-actions">${more}<button class="button secondary" type="submit">筛选</button>
      ${button("清空","clear-review",{kind:"ghost"})}</div></fieldset></form>`;
  if (view === "notifications") return form;
  const count = listFields[view].filter(key => key !== "pageSize" && filters[key]).length;
  return `<details class="review-filters" ${compact ? "" : "open"}>
    <summary>筛选条件${count ? ` <span class="muted">· 已选 ${count} 项</span>` : ""}</summary>${form}</details>`;
}

export function listPage(result, content, emptyText, {filtered = false, page = 1, previous = false, loading = false, error = ""} = {}) {
  if (loading) return '<p class="list-message" role="status">正在加载…</p>';
  if (error) return `<div class="list-message row" role="alert"><span>${e(error)}</span>${button("重试","reload-review",{kind:"text"})}</div>`;
  if (!result?.items.length) return `<div class="list-message" role="status">
    ${empty(filtered ? "没有符合条件的记录" : emptyText)}
    ${previous ? button("上一页","review-previous") : ""}</div>`;
  return content + `<nav class="pagination" aria-label="分页"><span class="muted">第 ${page} 页 · ${result.items.length} 条</span>
    ${button("上一页","review-previous",{extra:previous ? "" : "disabled"})}
    ${button("下一页","review-next",{extra:result.next ? "" : "disabled"})}</nav>`;
}

export function localFilterBar(key, filters, searchLabel, facets = [], prefix = "") {
  return `<form class="list-filters compact" data-local-filter="${e(key)}">
    ${search("q",searchLabel,filters.q,prefix)}${facets.map(([id,label,values,first]) => picker(prefix + id,label,values,filters[id],first,{...inControl,name:id})).join("")}
    <div class="list-filter-actions"><button type="submit" class="button secondary">筛选</button>${button("清空","clear-local",{id:key,kind:"ghost"})}</div></form>`;
}

export function matchesFilter(filters, values, facets = {}) {
  const query = filters.q?.trim().toLocaleLowerCase();
  return (!query || values.some(value => String(value ?? "").toLocaleLowerCase().includes(query))) &&
    Object.entries(facets).every(([key,value]) => !filters[key] || filters[key] === String(value));
}

export const filterActive = filters => Object.entries(filters).some(([key,value]) => key !== "pageSize" && value);
export const filterEmpty = (filters, label) => filterActive(filters) ? "没有符合条件的记录" : label;

export function mobileDetails(fields) {
  if (!fields.length) return "";
  return `<details class="mobile-details"><summary>更多信息</summary><dl>
    ${fields.map(([label,value]) => `<dt>${e(label)}</dt><dd>${e(value)}</dd>`).join("")}</dl></details>`;
}
