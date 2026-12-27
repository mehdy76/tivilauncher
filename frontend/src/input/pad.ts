import type { Press } from "../screens/entry.svelte";

/**
 * What a controller sends besides arrows, Enter and Escape: see padKeys in
 * cmd/tivilauncher/gamepad_windows.go.
 */
export const padKeys = {
  /** X */ erase: "Erase",
  /** Y */ voice: "Voice",
  /** LB and RB */ previous: "PreviousTab", next: "NextTab",
  /** LT and RT */ pageUp: "PageUp", pageDown: "PageDown",
  /** Another button, that acted without the page. */ used: "Pad",
} as const;

/** How many places a trigger goes over. */
const page = 4;

const scrolls: Record<string, string> = {
  ScrollUp: "ArrowUp", ScrollDown: "ArrowDown", ScrollLeft: "ArrowLeft", ScrollRight: "ArrowRight",
};

/**
 * The arrows that the right stick and the triggers stand for. They count as an arrow
 * that is held: nothing is left or opened by going too far. In a line, the triggers go
 * sideways.
 */
export function arrowsOf(key: string, sideways: boolean): Press[] {
  const scrolled = scrolls[key];
  if (scrolled) return [{ key: scrolled, repeat: true }];
  if (key !== padKeys.pageUp && key !== padKeys.pageDown) return [];
  const back = key === padKeys.pageUp;
  const arrow = sideways ? (back ? "ArrowLeft" : "ArrowRight") : back ? "ArrowUp" : "ArrowDown";
  return Array.from({ length: page }, () => ({ key: arrow, repeat: true }));
}

/** -1 for LB, 1 for RB, 0 for the others. */
export const turnOf = (key: string): -1 | 0 | 1 => (key === padKeys.previous ? -1 : key === padKeys.next ? 1 : 0);
