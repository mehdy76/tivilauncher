import { pick } from "../registry";
import "./cinema.css";
import "./console.css";
import "./contrast.css";
import "./daylight.css";
import "./glass.css";
import "./gothic.css";
import "./graphite.css";
import "./miami.css";
import "./nordic.css";
import "./oled.css";
import "./synthwave.css";
import "./velvet.css";

/**
 * To add a theme: copy velvet.css, change its selector and values, then import
 * and list it here. A theme only sets the variables that velvet.css documents.
 */
export const themeNames = ["velvet", "graphite", "glass", "oled", "cinema", "nordic", "synthwave", "miami", "gothic", "console", "daylight", "contrast"];

const themes = Object.fromEntries(themeNames.map((name) => [name, name]));

/** The values of the setting "Highlight", from the lightest, and how strong each is. */
const highlights: Record<string, number> = { faintest: 0.2, fainter: 0.33, faint: 0.46, soft: 0.6, normal: 1, strong: 1.4, brightest: 1.8 };
export const highlightNames = Object.keys(highlights);

/** The snapshot leaves out what was never chosen. */
export const highlightOf = (highlight?: string): string => (highlight && highlight in highlights ? highlight : "normal");

/** How much what has the focus stands out, in every theme. */
export function applyHighlight(highlight?: string): void {
  document.documentElement.style.setProperty("--highlight", String(highlights[highlightOf(highlight)]));
}

export function applyTheme(theme: string): void {
  document.documentElement.dataset.theme = pick("theme", themes, theme, "velvet");
}
