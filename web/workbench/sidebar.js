import { icon } from "./components.js";

const minWidth = 184;
const defaultWidth = 224;
const widthKey = "lumaflow.sidebar.width";
const collapsedKey = "lumaflow.sidebar.collapsed";

function preference(key, value) {
  try {
    if (value === undefined) return localStorage.getItem(key);
    localStorage.setItem(key,value);
  } catch { /* The current layout still works without storage. */ }
}

export const sidebarToggle = () => `<button type="button" class="button ghost sidebar-toggle sidebar-toggle-mobile"
  aria-label="打开导航" aria-expanded="false" aria-controls="work-navigation-drawer">${icon("menu")}</button>`;

function navItem([id,label,glyph,href], index) {
  const content = `${icon(glyph)}<span class="nav-label">${label}</span>`;
  const row = `class="nav-row nav-item" data-nav-id="${id}" aria-label="${label}" style="--nav-order:${index}"`;
  return href ? `<a ${row} href="${href}">${content}</a>` :
    `<button type="button" ${row} data-action="navigate" data-id="${id}">${content}</button>`;
}

function navGroup([id,label,glyph,items]) {
  return `<div class="nav-section" data-nav-group="${id}">
    <button type="button" class="nav-row nav-trigger" id="sidebar-${id}-trigger" aria-label="${label}" aria-expanded="false" aria-controls="sidebar-${id}">
      ${icon(glyph)}<span class="nav-label">${label}</span><span class="nav-chevron">${icon("chevron")}</span>
    </button>
    <div id="sidebar-${id}" class="nav-panel" inert>
      <div class="nav-panel-inner">
        <div class="nav-group" role="group" aria-labelledby="sidebar-${id}-trigger" style="--nav-last:${items.length - 1}">${items.map(navItem).join("")}</div>
      </div>
    </div>
  </div>`;
}

export function mountSidebar(shell, compact, onWidthChange) {
  const aside = document.createElement("aside");
  aside.className = "sidebar";
  aside.id = "work-sidebar";
  aside.innerHTML = `<div class="sidebar-scroll"><nav class="nav" aria-label="工作台导航">
    <span class="nav-indicator" aria-hidden="true" hidden></span><div class="nav-items"></div>
  </nav></div>
  <button type="button" class="button sidebar-toggle sidebar-edge-toggle" aria-controls="work-sidebar">${icon("chevron")}</button>
  <div class="sidebar-resize" role="separator" tabindex="0" aria-orientation="vertical" aria-label="调整侧边栏宽度" aria-controls="work-sidebar"></div>`;
  const drawer = document.createElement("dialog");
  drawer.className = "sidebar-drawer";
  drawer.id = "work-navigation-drawer";
  drawer.setAttribute("aria-labelledby","work-navigation-title");
  drawer.innerHTML = `<header class="sidebar-drawer-head"><h2 id="work-navigation-title">导航</h2>
    <button type="button" class="button ghost" aria-label="关闭导航" autofocus>${icon("close")}</button></header>`;
  shell.querySelector("main").before(aside,drawer);

  const scroll = aside.querySelector(".sidebar-scroll");
  const nav = aside.querySelector(".nav");
  const items = nav.querySelector(".nav-items");
  const indicator = nav.querySelector(".nav-indicator");
  const edgeToggle = aside.querySelector(".sidebar-edge-toggle");
  const separator = aside.querySelector(".sidebar-resize");
  const openGroups = new Set(["query"]);
  const lifetime = new AbortController();
  const {signal} = lifetime;
  let collapsed = preference(collapsedKey) === "true";
  let preferredWidth = Number(preference(widthKey)) || defaultWidth;
  let width, drag, flyout, current, navMarkup, frame, lastAsideWidth, revealPanel;
  const rail = () => collapsed && !compact.matches;
  const mobileToggle = () => shell.querySelector(".sidebar-toggle-mobile");
  const trigger = group => group.querySelector(".nav-trigger");
  const panel = group => aside.querySelector("#" + trigger(group).getAttribute("aria-controls"));
  const withinFlyout = target => flyout && (flyout.contains(target) || panel(flyout).contains(target));

  function syncToggle() {
    const label = collapsed ? "展开侧边栏" : "收起侧边栏";
    edgeToggle.setAttribute("aria-label",label);
    edgeToggle.title = label;
    edgeToggle.setAttribute("aria-expanded",String(!collapsed));
    mobileToggle().setAttribute("aria-label",drawer.open ? "关闭导航" : "打开导航");
    mobileToggle().setAttribute("aria-expanded",String(drawer.open));
  }

  function setWidth(value) {
    const max = Math.max(minWidth,Math.min(320,window.innerWidth - 480));
    width = Math.round(Math.min(max,Math.max(minWidth,value)));
    shell.style.setProperty("--sidebar-size",rail() ? "56px" : width + "px");
    separator.setAttribute("aria-valuemin",minWidth);
    separator.setAttribute("aria-valuemax",max);
    separator.setAttribute("aria-valuenow",width);
    separator.setAttribute("aria-valuetext",width + " 像素");
  }

  function currentRow() {
    const active = aside.querySelector("[aria-current]");
    const group = active && (active.closest(".nav-section") || flyout);
    if (group && (rail() || !openGroups.has(group.dataset.navGroup))) return trigger(group);
    return active;
  }

  function alignIndicator() {
    const row = currentRow();
    const bounds = row?.getBoundingClientRect();
    indicator.hidden = !bounds?.width || !bounds.height;
    if (indicator.hidden) return;
    const origin = nav.getBoundingClientRect();
    indicator.style.width = bounds.width + "px";
    indicator.style.height = bounds.height + "px";
    indicator.style.transform = `translate(${bounds.left - origin.left}px,${bounds.top - origin.top}px)`;
  }

  function repositionFlyout() {
    if (!flyout) return;
    const anchor = trigger(flyout).getBoundingClientRect();
    const bounds = aside.getBoundingClientRect();
    const menu = panel(flyout);
    if (anchor.bottom <= bounds.top || anchor.top >= bounds.bottom) return closeFlyout();
    menu.style.insetBlockStart = Math.max(6,Math.min(anchor.top - bounds.top,bounds.height - menu.offsetHeight - 8)) + "px";
  }

  function revealCurrent() {
    const bounds = currentRow()?.getBoundingClientRect();
    if (!bounds?.height) return;
    const area = scroll.getBoundingClientRect();
    if (bounds.bottom > area.bottom - 5) scroll.scrollTop += bounds.bottom - area.bottom + 5;
    else if (bounds.top < area.top + 5) scroll.scrollTop -= area.top + 5 - bounds.top;
  }

  function syncGroup(group) {
    const open = rail() ? group === flyout : openGroups.has(group.dataset.navGroup);
    const region = panel(group);
    if (!open && region.contains(document.activeElement)) trigger(group).focus({preventScroll:true});
    trigger(group).setAttribute("aria-expanded",String(open));
    region.inert = !open;
  }

  function syncTitles() {
    for (const row of nav.querySelectorAll(".nav-items > .nav-item,.nav-trigger")) {
      if (rail()) row.title = row.getAttribute("aria-label");
      else row.removeAttribute("title");
    }
  }

  function closeFlyout(restoreFocus = false) {
    if (!flyout) return;
    const group = flyout;
    flyout = null;
    if (restoreFocus) trigger(group).focus({preventScroll:true});
    syncGroup(group);
    group.append(panel(group));
  }

  function closeOverlay(restoreDrawerFocus = false) {
    closeFlyout();
    if (drawer.open) {
      drawer.close();
      if (restoreDrawerFocus) mobileToggle().focus({preventScroll:true});
    }
    syncToggle();
  }

  function syncLayout() {
    const focused = aside.contains(document.activeElement);
    closeOverlay();
    if (compact.matches && aside.parentElement !== drawer) drawer.append(aside);
    if (!compact.matches && aside.parentElement !== shell) drawer.before(aside);
    if (focused && compact.matches) mobileToggle().focus({preventScroll:true});
    shell.classList.toggle("sidebar-collapsed",rail());
    setWidth(preferredWidth);
    nav.querySelectorAll(".nav-section").forEach(syncGroup);
    syncTitles();
    alignIndicator();
    if (!compact.matches) revealCurrent();
  }

  function syncPosition() {
    if (frame) return;
    frame = requestAnimationFrame(() => {
      frame = 0;
      alignIndicator();
      repositionFlyout();
      const nextWidth = aside.offsetWidth;
      if (nextWidth !== lastAsideWidth && !compact.matches) onWidthChange();
      lastAsideWidth = nextWidth;
    });
  }

  const observer = new ResizeObserver(syncPosition);
  observer.observe(nav);
  observer.observe(aside);
  function update(daily, groups, selected) {
    const markup = daily.map(navItem).join("") + groups.filter(([, , , links]) => links.length).map(navGroup).join("");
    const changed = markup !== navMarkup;
    if (changed) {
      closeFlyout();
      observer.disconnect();
      items.innerHTML = markup;
      observer.observe(nav);
      observer.observe(aside);
      nav.querySelectorAll(".nav-section").forEach(section => observer.observe(section));
      navMarkup = markup;
      syncTitles();
    }
    if (changed || selected !== current) {
      closeFlyout();
      nav.querySelector("[aria-current]")?.removeAttribute("aria-current");
      nav.querySelector(".contains-current")?.classList.remove("contains-current");
      const active = nav.querySelector(`[data-nav-id="${CSS.escape(selected)}"]`);
      const group = active?.closest(".nav-section");
      active?.setAttribute("aria-current","page");
      revealPanel = null;
      if (group) {
        group.classList.add("contains-current");
        if (!openGroups.has(group.dataset.navGroup)) revealPanel = panel(group);
        openGroups.add(group.dataset.navGroup);
      }
      nav.querySelectorAll(".nav-section").forEach(syncGroup);
      current = selected;
      alignIndicator();
      revealCurrent();
    }
    syncToggle();
  }

  shell.addEventListener("click",event => {
    if (event.target.closest(".sidebar-toggle")) {
      if (compact.matches) {
        drawer.showModal();
        syncToggle();
        alignIndicator();
        revealCurrent();
      } else {
        collapsed = !collapsed;
        preference(collapsedKey,collapsed);
        syncLayout();
      }
      return;
    }
    const button = event.target.closest(".nav-trigger");
    if (!button) return;
    const group = button.closest(".nav-section");
    if (!rail()) {
      const key = group.dataset.navGroup;
      if (openGroups.has(key)) openGroups.delete(key);
      else openGroups.add(key);
      syncGroup(group);
      alignIndicator();
    } else if (flyout === group) closeFlyout(true);
    else {
      closeFlyout();
      flyout = group;
      // Keep the panel outside the scroller so it follows the sidebar edge as the grid animates.
      aside.append(panel(group));
      syncGroup(group);
      repositionFlyout();
      if (flyout) (panel(group).querySelector("[aria-current]") || panel(group).querySelector(".nav-item"))?.focus({preventScroll:true});
    }
  },{signal});
  drawer.addEventListener("click",event => {
    if (event.target === drawer || event.target.closest(".sidebar-drawer-head button")) closeOverlay(true);
  },{signal});
  drawer.addEventListener("cancel",event => {
    event.preventDefault();
    closeOverlay(true);
  },{signal});
  drawer.addEventListener("close",syncToggle,{signal});
  document.addEventListener("pointerdown",event => {
    if (flyout && !withinFlyout(event.target)) closeFlyout();
  },{signal});
  document.addEventListener("keydown",event => {
    if (flyout && event.key === "Escape") {
      event.preventDefault();
      closeFlyout(true);
    }
  },{signal});
  aside.addEventListener("focusout",event => {
    if (withinFlyout(event.target) && event.relatedTarget && !withinFlyout(event.relatedTarget)) closeFlyout();
  },{signal});
  scroll.addEventListener("scroll",repositionFlyout,{signal,passive:true});
  nav.addEventListener("transitionend",event => {
    if (event.propertyName !== "grid-template-rows") return;
    alignIndicator();
    if (event.target === revealPanel) {
      revealPanel = null;
      revealCurrent();
    }
  },{signal});
  compact.addEventListener("change",syncLayout,{signal});
  window.addEventListener("resize",() => {
    setWidth(preferredWidth);
    syncPosition();
  },{signal});

  separator.addEventListener("pointerdown",event => {
    if (event.button !== 0) return;
    drag = {id:event.pointerId,x:event.clientX,width};
    separator.focus({preventScroll:true});
    separator.setPointerCapture(event.pointerId);
    shell.classList.add("sidebar-resizing");
    event.preventDefault();
  },{signal});
  separator.addEventListener("pointermove",event => {
    if (drag?.id !== event.pointerId) return;
    setWidth(drag.width + event.clientX - drag.x);
  },{signal});
  separator.addEventListener("lostpointercapture",() => {
    drag = null;
    preferredWidth = width;
    preference(widthKey,width);
    shell.classList.remove("sidebar-resizing");
  },{signal});
  separator.addEventListener("keydown",event => {
    const change = {ArrowLeft:width - 12,ArrowRight:width + 12,Home:minWidth,End:320};
    if (!Object.hasOwn(change,event.key)) return;
    event.preventDefault();
    setWidth(change[event.key]);
    preferredWidth = width;
    preference(widthKey,width);
  },{signal});

  syncLayout();
  return {update,closeOverlay,dispose() {
    observer.disconnect();
    cancelAnimationFrame(frame);
    lifetime.abort();
  }};
}
