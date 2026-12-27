// Whether the pages move. The one place that reads the "Animation effects" of
// Windows: style sheets and components follow data-motion="reduced" on <html>.
import { pick } from "./registry";

/** The values of the setting "Animations", the default one first. */
export const motionNames = ["system", "full", "reduced"];

const known = Object.fromEntries(motionNames.map((name) => [name, name]));

/** The snapshot leaves out what was never chosen. */
export const motionOf = (motion?: string): string => (motion ? pick("motion", known, motion, "system") : "system");

// Tests have no window.
const query = typeof matchMedia === "function" ? matchMedia("(prefers-reduced-motion: reduce)") : undefined;

let windows = $state(query?.matches ?? false);
let chosen = $state("system");

/** Windows has its animations turned off. */
export const windowsReduces = (): boolean => windows;

export const motionReduced = (): boolean => chosen === "reduced" || (chosen === "system" && windows);

/** A page without the setting calls it with nothing, and follows Windows. */
export function applyMotion(motion?: string): void {
  chosen = motionOf(motion);
  mark();
}

function mark(): void {
  if (typeof document === "undefined") return;
  if (motionReduced()) document.documentElement.setAttribute("data-motion", "reduced");
  else document.documentElement.removeAttribute("data-motion");
}

query?.addEventListener("change", ({ matches }) => {
  windows = matches;
  mark();
});
