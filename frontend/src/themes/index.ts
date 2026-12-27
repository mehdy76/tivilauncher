import { pick } from "../registry";
import "./cinema.css";
import "./contrast.css";
import "./daylight.css";
import "./glass.css";
import "./graphite.css";
import "./nordic.css";
import "./oled.css";
import "./synthwave.css";
import "./velvet.css";

/**
 * To add a theme: copy velvet.css, change its selector and values, then import
 * and list it here. A theme only sets the variables that velvet.css documents.
 */
export const themeNames = ["velvet", "graphite", "glass", "oled", "cinema", "nordic", "synthwave", "daylight", "contrast"];

const themes = Object.fromEntries(themeNames.map((name) => [name, name]));

export function applyTheme(theme: string): void {
  document.documentElement.dataset.theme = pick("theme", themes, theme, "velvet");
}
