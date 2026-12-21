// Calendar dates are civil values. Never parse a bare YYYY-MM-DD as midnight UTC.
const pad = n => String(n).padStart(2,"0");
const stamp = d => [String(d.getFullYear()).padStart(4,"0"),pad(d.getMonth()+1),pad(d.getDate())].join("-");
const formatters = new Map();

export function dateLabel(value) {
  return /^\d{4}-\d{2}-\d{2}$/.test(value) && !value.startsWith("0001-") ? value.replaceAll("-","/") : "—";
}

export function time(value, zone) {
  if (value == null || value === "" || String(value).startsWith("0001-")) return "—";
  if (/^\d{4}-\d{2}-\d{2}$/.test(value)) return dateLabel(value);
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return "—";
  if (!zone) return dateLabel(stamp(date)) + " " + [date.getHours(),date.getMinutes(),date.getSeconds()].map(pad).join(":");
  try {
    if (!formatters.has(zone)) formatters.set(zone,new Intl.DateTimeFormat("en-GB",{
      timeZone:zone,year:"numeric",month:"2-digit",day:"2-digit",hour:"2-digit",minute:"2-digit",second:"2-digit",hourCycle:"h23",
    }));
    const parts = Object.fromEntries(formatters.get(zone).formatToParts(date).map(part=>[part.type,part.value]));
    return [parts.year,parts.month,parts.day].join("/") + " " + [parts.hour,parts.minute,parts.second].join(":");
  } catch { return "—"; }
}

export function localInput(value) {
  const display = time(value);
  return display === "—" ? "" : display.replaceAll("/","-").replace(" ","T");
}

const nativeSelector = 'input:is([type=date],[type=datetime-local],[type=time])';
const calendarIcon = '<rect x="3" y="5" width="18" height="16" rx="3"/><path d="M7 3v4m10-4v4M3 10h18M8 14h2m4 0h2m-8 3h2"/>';
const clockIcon = '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l4 2"/>';
const clockText = raw => (raw.length === 5 ? raw + ":00" : raw.slice(0,8));

function sync(input) {
  const button = input.nextElementSibling;
  if (!button?.matches(".date-trigger")) return;
  const [day,clock] = input.value.split("T");
  const text = !day ? (input.type==="time" ? "选择时间" : input.type==="date" ? "选择日期" : "选择日期和时间") :
    input.type==="time" ? day.slice(0,5) : dateLabel(day) + (clock ? " " + clockText(clock) : "");
  button.firstElementChild.textContent = text;
  button.disabled = input.disabled || input.readOnly;
  button.classList.toggle("is-empty",!input.value);
  const label = input.labels?.[0]?.textContent.trim() || input.getAttribute("aria-label") || "";
  button.setAttribute("aria-label",label + "，" + text);
  for (const name of ["aria-invalid","aria-describedby","aria-required"]) {
    if (input.hasAttribute(name)) button.setAttribute(name,input.getAttribute(name));
    else button.removeAttribute(name);
  }
}

function enhance(input) {
  if (input.nextElementSibling?.matches(".date-trigger")) return;
  const button = document.createElement("button");
  button.type = "button";
  button.className = "date-trigger";
  button.setAttribute("aria-haspopup","dialog");
  button.setAttribute("aria-expanded","false");
  button.innerHTML = `<span></span><svg viewBox="0 0 24 24" aria-hidden="true">${input.type==="time"?clockIcon:calendarIcon}</svg>`;
  if (input.type==="datetime-local" && !input.hasAttribute("step")) input.step = "1";
  input.tabIndex = -1;
  input.classList.add("date-source");
  input.after(button);
  sync(input);
  input.addEventListener("focus",()=>button.focus({preventScroll:true}));
  input.addEventListener("click",event=>{event.preventDefault(); button.click();});
  button.addEventListener("click",()=>openCalendar(input,button));
}

let active;
function openCalendar(input,button) {
  if (active?.input === input) return active.close();
  active?.close();
  const hasDate = input.type!=="time", hasTime = input.type!=="date";
  const now = new Date(), today = stamp(now);
  const original = hasDate ? input.value.split("T")[0] : "";
  const clock = hasDate ? input.value.split("T")[1] : input.value;
  const [hour,minute,second] = clockText(clock || "00:00").split(":");
  const min = input.min.slice(0,10), max = input.max.slice(0,10);
  const clamp = iso => min && iso<min ? min : max && iso>max ? max : iso;
  const civil = iso => new Date(iso+"T12:00:00");
  let selected = clamp(original || today), cursor = civil(selected);
  const panel = document.createElement("div");
  panel.className = "work-calendar";
  panel.setAttribute("popover","auto");
  panel.setAttribute("role","dialog");
  panel.setAttribute("aria-label",hasDate ? "选择日期" : "选择执行时间");
  const segment = (label,value,limit) => `<input type="text" inputmode="numeric" aria-label="${label}" maxlength="2" data-max="${limit}" value="${value}">`;
  panel.innerHTML = (hasDate ? `<div class="calendar-head">
    <button type="button" data-move="-12" aria-label="上一年">«</button>
    <button type="button" data-move="-1" aria-label="上个月">‹</button>
    <strong aria-live="polite"></strong>
    <button type="button" data-move="1" aria-label="下个月">›</button>
    <button type="button" data-move="12" aria-label="下一年">»</button></div>
    <div class="calendar-week" aria-hidden="true">${[..."一二三四五六日"].map(day=>`<span>${day}</span>`).join("")}</div>
    <div class="calendar-days"></div>` : "") +
    (hasTime ? `<div class="clock-fields"><span>24 小时制</span>${segment("小时",hour,23)}:${segment("分钟",minute,59)}${hasDate?":"+segment("秒",second,59):""}</div>` : "") +
    `<p role="alert" hidden></p><div class="calendar-foot">
      ${input.required?"":'<button type="button" data-clear>清除</button>'}
      <button type="button" data-today>${hasDate?"今天":"现在"}</button>
      ${hasTime?'<button type="button" data-ok class="button primary">确定</button>':""}</div>`;
  const host = input.closest("dialog") || document.body;
  host.append(panel);
  button.setAttribute("aria-expanded","true");
  const listeners = new AbortController();
  const close = (focus=true) => {
    if (active?.input!==input) return;
    active=null;
    listeners.abort();
    panel.remove();
    button.setAttribute("aria-expanded","false");
    if (focus && button.isConnected) button.focus({preventScroll:true});
  };
  active={input,close};
  const place = () => {
    const rect=button.getBoundingClientRect(), viewport=window.visualViewport;
    const x=viewport?.offsetLeft||0, y=viewport?.offsetTop||0;
    const right=x+(viewport?.width||innerWidth)-8, bottom=y+(viewport?.height||innerHeight)-8;
    panel.style.maxHeight=Math.max(120,bottom-y-8)+"px";
    panel.style.left=Math.max(x+8,Math.min(rect.left,right-panel.offsetWidth))+"px";
    const above=rect.top-panel.offsetHeight-5, below=rect.bottom+5;
    panel.style.top=Math.max(y+8,Math.min(below+panel.offsetHeight<=bottom ? below : above>=y+8 ? above : bottom-panel.offsetHeight,bottom-panel.offsetHeight))+"px";
  };
  const fields=[...panel.querySelectorAll("input")];
  const error=panel.querySelector("[role=alert]");
  const fail=message=>{error.hidden=false;error.textContent=message;place();};
  const commit = clear => {
    if (!clear) {
      const invalid=fields.find(f=>!/^\d{1,2}$/.test(f.value)||Number(f.value)>Number(f.dataset.max));
      if (invalid) { invalid.select();return fail("请填写有效的 24 小时时间"); }
    }
    const hhmm=fields.map(field=>pad(Number(field.value))).join(":");
    const value=clear?"":[hasDate?selected:"",hhmm].filter(Boolean).join("T");
    const probe=input.cloneNode();
    probe.value=value;
    if (!probe.validity.valid || (value && !probe.value)) return fail("超出可选范围，请重新选择");
    if (value && hasDate && hasTime && localInput(value)!==value) return fail("当前时区不存在这个时间，请重新选择");
    const previous=input.value;
    input.value=value;
    sync(input);
    close();
    if (previous!==input.value) for (const type of ["input","change"]) input.dispatchEvent(new Event(type,{bubbles:true}));
  };
  function draw(focus) {
    if (!hasDate) return;
    const first=new Date(cursor);
    first.setDate(1);
    const month=first.getMonth();
    panel.querySelector("strong").textContent=stamp(first).slice(0,7).replace("-","/");
    first.setDate(1-(first.getDay()+6)%7);
    const days=panel.querySelector(".calendar-days");
    days.replaceChildren();
    for(let i=0;i<42;i++,first.setDate(first.getDate()+1)){
      const key=stamp(first),day=document.createElement("button");
      day.type="button";
      day.dataset.day=key;
      day.setAttribute("aria-label",dateLabel(key));
      day.setAttribute("aria-pressed",String(key===selected));
      if (key===today) day.setAttribute("aria-current","date");
      day.disabled=key!==clamp(key)||first.getFullYear()<1||first.getFullYear()>9999;
      day.classList.toggle("outside",first.getMonth()!==month);
      day.tabIndex=key===stamp(cursor)?0:-1;
      day.textContent=first.getDate();
      days.append(day);
    }
    panel.querySelector("[data-today]").disabled=clamp(today)!==today;
    if(focus) days.querySelector('[tabindex="0"]')?.focus({preventScroll:true});
  }
  const moveMonth = amount => {
    const next=new Date(cursor);
    next.setMonth(next.getMonth()+amount+1,0);
    next.setDate(Math.min(cursor.getDate(),next.getDate()));
    if(next.getFullYear()>=1 && next.getFullYear()<=9999) cursor=civil(clamp(stamp(next)));
  };
  panel.addEventListener("click",event=>{
    const target=event.target.closest("button");
    if(!target) return;
    const {day,move}=target.dataset;
    if(move){moveMonth(Number(move));draw(false);return;}
    if(target.hasAttribute("data-clear"))return commit(true);
    if(target.hasAttribute("data-ok"))return commit(false);
    if(day||target.hasAttribute("data-today")){
      if(!hasDate){
        const current=new Date();
        fields[0].value=pad(current.getHours());
        fields[1].value=pad(current.getMinutes());
        return;
      }
      selected=day||today;
      cursor=civil(selected);
      if(!hasTime)return commit(false);
      draw(true);
    }
  });
  panel.addEventListener("keydown",event=>{
    const key=event.key;
    if(key==="Escape"){event.preventDefault();event.stopPropagation();close();return;}
    if(event.target.matches("input")){
      if(key==="Enter"){event.preventDefault();commit(false);}
      return;
    }
    if(!event.target.dataset.day)return;
    const offset=(cursor.getDay()+6)%7;
    const delta={ArrowLeft:-1,ArrowRight:1,ArrowUp:-7,ArrowDown:7,Home:-offset,End:6-offset};
    if(key==="PageUp"||key==="PageDown")moveMonth((key==="PageUp"?-1:1)*(event.shiftKey?12:1));
    else if(Object.hasOwn(delta,key)){
      const next=new Date(cursor);
      next.setDate(next.getDate()+delta[key]);
      if(next.getFullYear()>=1&&next.getFullYear()<=9999)cursor=civil(clamp(stamp(next)));
    } else return;
    event.preventDefault();
    draw(true);
  });
  for(const field of fields){
    field.onfocus=()=>field.select();
    field.onblur=()=>{if(/^\d$/.test(field.value))field.value=pad(field.value);};
  }
  panel.addEventListener("toggle",event=>{if(event.newState==="closed")close(false);});
  document.addEventListener("pointerdown",event=>{
    if(!panel.contains(event.target)&&!button.contains(event.target))close(false);
  },{capture:true,signal:listeners.signal});
  document.addEventListener("focusin",event=>{
    if(!panel.contains(event.target)&&!button.contains(event.target))close(false);
  },{signal:listeners.signal});
  document.addEventListener("scroll",event=>{
    if(!panel.contains(event.target))close(false);
  },{capture:true,signal:listeners.signal});
  window.addEventListener("resize",place,{signal:listeners.signal});
  window.visualViewport?.addEventListener("resize",place,{signal:listeners.signal});
  draw(false);
  panel.showPopover?.();
  place();
  (panel.querySelector('[tabindex="0"]')||fields[0])?.focus({preventScroll:true});
}

export function installCalendars() {
  const scan = root => {
    if (root.matches?.(nativeSelector)) enhance(root);
    root.querySelectorAll?.(nativeSelector).forEach(enhance);
  };
  scan(document);
  new MutationObserver(records=>{
    for(const record of records) {
      if(record.type==="childList") record.addedNodes.forEach(scan);
      else if(record.target.matches(nativeSelector))sync(record.target);
    }
    if(active && (!active.input.isConnected || active.input.disabled || active.input.closest("dialog:not([open])")))active.close(false);
  }).observe(document.body,{subtree:true,childList:true,attributes:true,attributeFilter:["disabled","readonly","aria-invalid","aria-describedby","required","open"]});
  for(const type of ["input","change"])document.addEventListener(type,event=>{
    if(event.target.matches(nativeSelector))sync(event.target);
  },true);
  document.addEventListener("reset",event=>queueMicrotask(()=>event.target.querySelectorAll(nativeSelector).forEach(sync)));
}
