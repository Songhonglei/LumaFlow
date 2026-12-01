export function createToast(container) {
  const toast = document.createElement("div");
  toast.className = "toast";
  toast.setAttribute("aria-hidden", "true");
  const usePopover = typeof toast.showPopover === "function";
  if (usePopover) toast.popover = "manual";

  const announcement = document.createElement("p");
  announcement.className = "sr-only";
  announcement.setAttribute("role", "status");
  container.append(toast, announcement);

  let timer;
  return message => {
    clearTimeout(timer);
    toast.textContent = message;
    announcement.textContent = message;
    if (usePopover && !toast.matches(":popover-open")) toast.showPopover();
    toast.classList.add("visible");
    timer = setTimeout(() => {
      toast.classList.remove("visible");
      announcement.textContent = "";
      timer = setTimeout(() => {
        if (usePopover && toast.matches(":popover-open")) toast.hidePopover();
        toast.textContent = "";
      }, 180);
    }, 4000);
  };
}
