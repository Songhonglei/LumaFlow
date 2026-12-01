function bindTabs(tablist, open) {
  const tabs = [...tablist.querySelectorAll('[role="tab"]')];
  const panels = tabs.map(tab => document.getElementById(tab.dataset.panel));

  function select(index) {
    tabs.forEach((tab, position) => {
      const selected = position === index;
      tab.setAttribute("aria-selected", String(selected));
      tab.tabIndex = selected ? 0 : -1;
    });
  }

  tabs.forEach((tab, index) => {
    tab.addEventListener("click", () => open(index));
    tab.addEventListener("keydown", event => {
      const destinations = {
        ArrowLeft: (index + tabs.length - 1) % tabs.length,
        ArrowRight: (index + 1) % tabs.length,
        Home: 0,
        End: tabs.length - 1,
      };
      const next = destinations[event.key];
      if (!Number.isInteger(next)) return;
      event.preventDefault();
      open(next);
      tabs[next].focus();
    });
  });

  return { panels, select };
}

const carousel = document.getElementById("screens");
const track = carousel.querySelector(".preview-track");
const slides = [...track.querySelectorAll("figure")];
const slideTitle = document.getElementById("screens-title");
const rotationButton = carousel.querySelector("[data-rotate]");
const pauseIcon = rotationButton.querySelector("[data-pause]");
const playIcon = rotationButton.querySelector("[data-play]");
const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)");
let current = 0;
let playing = !reducedMotion.matches;
let hovering = false;
let rotationTimer;
let settleTimer;

function markSlide(index) {
  current = index;
  slideTitle.textContent = slides[index].getAttribute("aria-label");
  slides.forEach((panel, position) => {
    panel.inert = position !== index;
  });
}

function showSlide(index, wrap = false) {
  markSlide(index);
  track.scrollTo({
    left: slides[index].offsetLeft,
    behavior: reducedMotion.matches || wrap ? "auto" : "smooth",
  });
}

function stepSlide(direction) {
  const count = slides.length;
  const next = (current + direction + count) % count;
  showSlide(next, Math.abs(next - current) > 1);
}

function scheduleRotation() {
  clearTimeout(rotationTimer);
  if (!playing || hovering || document.hidden) return;
  rotationTimer = setTimeout(() => {
    stepSlide(1);
    scheduleRotation();
  }, 5000);
}

function setRotation(enabled) {
  playing = enabled;
  const label = enabled ? "暂停轮播" : "继续轮播";
  rotationButton.setAttribute("aria-label", label);
  rotationButton.title = label;
  pauseIcon.toggleAttribute("hidden", !enabled);
  playIcon.toggleAttribute("hidden", enabled);
  slideTitle.setAttribute("aria-live", enabled ? "off" : "polite");
  scheduleRotation();
}

markSlide(0);
slides.forEach(slide => { slide.hidden = false; });
carousel.querySelector(".preview-controls").hidden = false;
rotationButton.addEventListener("click", () => setRotation(!playing));
carousel.querySelectorAll("[data-step]").forEach(button => {
  button.addEventListener("click", () => {
    setRotation(false);
    stepSlide(Number(button.dataset.step));
  });
});
carousel.addEventListener("mouseenter", () => {
  hovering = true;
  scheduleRotation();
});
carousel.addEventListener("mouseleave", () => {
  hovering = false;
  scheduleRotation();
});
carousel.addEventListener("focusin", event => {
  if (event.target.matches(":focus-visible")) setRotation(false);
});
track.addEventListener("pointerdown", () => setRotation(false));
track.addEventListener("scroll", () => {
  clearTimeout(settleTimer);
  settleTimer = setTimeout(() => {
    const visible = Math.round(track.scrollLeft / track.clientWidth);
    if (visible !== current && slides[visible]) markSlide(visible);
  }, 130);
}, { passive: true });
let trackWidth = track.clientWidth;
new ResizeObserver(() => {
  if (track.clientWidth === trackWidth) return;
  trackWidth = track.clientWidth;
  clearTimeout(settleTimer);
  track.scrollTo({ left: slides[current].offsetLeft, behavior: "instant" });
}).observe(track);
document.addEventListener("visibilitychange", scheduleRotation);
reducedMotion.addEventListener("change", () => {
  if (reducedMotion.matches) setRotation(false);
});
setRotation(playing);

const installHead = document.querySelector(".install-head");
const copyButton = installHead.querySelector(".copy-button");
const copyStatus = document.querySelector(".copy-status");
let copyTimer;
const install = bindTabs(installHead.querySelector(".install-tabs"), index => {
  install.select(index);
  install.panels.forEach((panel, position) => { panel.hidden = position !== index; });
  copyButton.setAttribute("commandfor", install.panels[index].querySelector("code").id);
  copyButton.textContent = index === 0 ? "复制命令" : "复制指令";
  clearTimeout(copyTimer);
  copyStatus.textContent = "";
});
installHead.hidden = false;

async function copyInstall(target) {
  let message = "已复制";
  try {
    await navigator.clipboard.writeText(target.textContent);
  } catch {
    if (target.id !== copyButton.getAttribute("commandfor")) return;
    const range = document.createRange();
    range.selectNodeContents(target);
    const selection = window.getSelection();
    selection.removeAllRanges();
    selection.addRange(range);
    message = "已选中，请手动复制";
  }
  if (target.id !== copyButton.getAttribute("commandfor")) return;
  clearTimeout(copyTimer);
  copyStatus.textContent = message;
  copyTimer = setTimeout(() => { copyStatus.textContent = ""; }, 4000);
}

if ("CommandEvent" in window) {
  document.addEventListener("command", event => {
    if (event.source === copyButton && event.command === "--copy") copyInstall(event.target);
  }, true);
} else {
  copyButton.addEventListener("click", () => {
    copyInstall(document.getElementById(copyButton.getAttribute("commandfor")));
  });
}
