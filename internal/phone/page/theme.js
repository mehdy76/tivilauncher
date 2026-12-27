// Before the first paint, for it not to flash another theme: what was last shown.
// look.js does the rest.

try {
  const theme = localStorage.getItem("theme") || localStorage.getItem("tvTheme");
  if (theme) document.documentElement.dataset.theme = theme;
} catch {
  // A private window: the usual one.
}
