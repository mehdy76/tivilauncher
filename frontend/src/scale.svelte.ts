// How large everything is drawn, in percent. All the sizes are in units of --u, which
// app.css multiplies by it: the screen then has room for more units, or for fewer.

/** The values of the setting "Display size". */
export const scales = [80, 90, 100, 110, 120, 130];
const usual = 100;

/** The snapshot leaves out what was never chosen. */
export const scaleOf = (scale?: number): number => (scale && scales.includes(scale) ? scale : usual);

let chosen = $state(usual);

/** The screen, in units of --u. */
export const pageWidth = (): number => (1920 * 100) / chosen;
export const pageHeight = (): number => (1080 * 100) / chosen;

/** The same for what never gets larger: see .fits in app.css. */
export const fitWidth = (): number => Math.max(1920, pageWidth());
export const fitHeight = (): number => Math.max(1080, pageHeight());

/** For the list of a floating panel, between its title and its help. */
export const panelRoom = (): number => Math.min(900, pageHeight() - 80) - 300;

export function applyScale(scale?: number): void {
  chosen = scaleOf(scale);
  if (typeof document !== "undefined") document.documentElement.style.setProperty("--scale", String(chosen / 100));
}
