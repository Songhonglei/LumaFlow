// Load the saved preference before the first paint under the same-origin CSP.
try {
  const key = "lumaflow.theme";
  const oldKey = "lumaloop.theme";
  const saved = localStorage.getItem(key);
  const theme = saved ?? localStorage.getItem(oldKey);
  if (theme === "dark") document.querySelector('meta[name="color-scheme"]').content = theme;
  if (saved === null && (theme === "light" || theme === "dark")) {
    localStorage.setItem(key, theme);
    localStorage.removeItem(oldKey);
  }
} catch {
  // Keep the light scheme when browser storage is unavailable.
}
