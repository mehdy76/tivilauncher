// The theme of the page: that of the TV, unless this phone chose its own. Its
// colours are in phone.css, one block for each.

export const themes = ["velvet", "graphite", "glass", "oled", "cinema", "nordic", "synthwave", "miami", "gothic", "console", "daylight", "contrast"];

const known = (name) => (themes.includes(name) ? name : "");

/** What shows, for the choice of this phone ("" follows the TV) and the theme of the TV. */
export const shown = (own, tv) => known(own) || known(tv) || themes[0];

// What theme.js reads at the next start. A private window keeps it for this one.
const kept = {};
function read(key) {
  try {
    return localStorage.getItem(key) ?? "";
  } catch {
    return kept[key] ?? "";
  }
}
function write(key, value) {
  kept[key] = value;
  try {
    localStorage.setItem(key, value);
  } catch {
    // Until the page is closed.
  }
}

export const chosen = () => known(read("theme"));
export const tvTheme = () => shown("", read("tvTheme"));

export function choose(name) {
  write("theme", name);
  apply();
}

/** The TV told its theme, which changes in the evening too. */
export function followTV(name) {
  if (!name || name === read("tvTheme")) return;
  write("tvTheme", name);
  apply();
}

/** Writes the theme on the page, and gives its ground to the bars of the browser. */
export function apply() {
  const page = document.documentElement;
  page.dataset.theme = shown(read("theme"), read("tvTheme"));
  // Not every browser reads oklch() there: the canvas turns it into what all do.
  const paint = document.createElement("canvas").getContext("2d");
  if (!paint) return;
  paint.fillStyle = getComputedStyle(page).getPropertyValue("--ground").trim();
  paint.fillRect(0, 0, 1, 1);
  const hex = [...paint.getImageData(0, 0, 1, 1).data.slice(0, 3)].map((part) => part.toString(16).padStart(2, "0"));
  document.querySelector('meta[name="theme-color"]').content = `#${hex.join("")}`;
}
