import { pick } from "../registry";
import "./glass.css";
import "./graphite.css";
import "./velvet.css";

/**
 * To add a theme: copy velvet.css, change its selector and values, then import
 * and list it here. A theme only sets the variables that velvet.css documents.
 */
const themes = { velvet: "velvet", graphite: "graphite", glass: "glass" };

export const themeNames = Object.keys(themes);

export function applyTheme(theme: string): void {
  document.documentElement.dataset.theme = pick("theme", themes, theme, "velvet");
}
