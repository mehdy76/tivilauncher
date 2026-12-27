// An Xbox controller, read by the page itself: the launcher, which reads it
// elsewhere, does not have the focus while the player does.

/** Named as in ../input/pad.ts. */
export type PadKey =
  | "Enter" | "Escape" | "Erase" | "Menu" | "PreviousTab" | "NextTab" | "PageUp" | "PageDown"
  | "ArrowUp" | "ArrowDown" | "ArrowLeft" | "ArrowRight" | "ScrollUp" | "ScrollDown" | "ScrollLeft" | "ScrollRight";

/** The part of a Gamepad that is used. */
export interface PadReading {
  buttons: readonly { pressed: boolean }[];
  axes: readonly number[];
}

/** Keys held, with when each repeats next. */
export type Held = Map<PadKey, number>;

const deadZone = 0.5;
const repeatDelay = 400;
/** Those that repeat, and how often. */
const repeatEvery: Partial<Record<PadKey, number>> = {
  ArrowLeft: 150, ArrowRight: 150, PageUp: 250, PageDown: 250, ScrollUp: 80, ScrollDown: 80, ScrollLeft: 80, ScrollRight: 80,
};
// A browser shows a controller only once it is used. Seen this soon after the
// page opened, a button has been held since before; later, it is a press.
const openingTime = 3000;

// The standard mapping. Y is for the launcher, which reads it wherever it is.
const buttons: [number, PadKey][] = [
  [0, "Enter"], [1, "Escape"], [2, "Erase"], [4, "PreviousTab"], [5, "NextTab"], [6, "PageUp"], [7, "PageDown"], [9, "Menu"],
  [12, "ArrowUp"], [13, "ArrowDown"], [14, "ArrowLeft"], [15, "ArrowRight"],
];
/** With it, the other buttons are for the launcher: the volume, Home. */
const viewButton = 8;

/** What all controllers hold, as one. */
export function pressedKeys(pads: readonly (PadReading | null)[]): Set<PadKey> {
  const keys = new Set<PadKey>();
  for (const pad of pads) {
    if (!pad) continue;
    for (const [index, key] of buttons) if (pad.buttons[index]?.pressed) keys.add(key);
    const [x, y, scrollX, scrollY] = pad.axes;
    const [left, right] = [towards(x, y), towards(scrollX, scrollY)];
    if (left) keys.add(`Arrow${left}`);
    if (right) keys.add(`Scroll${right}`);
  }
  return keys;
}

/** A stick gives one direction at a time. */
function towards(x = 0, y = 0): "Up" | "Down" | "Left" | "Right" | undefined {
  if (Math.max(Math.abs(x), Math.abs(y)) < deadZone) return undefined;
  if (Math.abs(x) >= Math.abs(y)) return x < 0 ? "Left" : "Right";
  return y < 0 ? "Up" : "Down";
}

/**
 * Updates what is held and returns the presses it makes. With ignore, what is
 * newly held does nothing until released.
 */
export function advance(held: Held, pressed: Set<PadKey>, now: number, ignore: boolean): { key: PadKey; repeat: boolean }[] {
  for (const key of [...held.keys()]) if (!pressed.has(key)) held.delete(key);
  const presses: { key: PadKey; repeat: boolean }[] = [];
  for (const key of pressed) {
    const next = held.get(key);
    if (next === undefined) {
      held.set(key, ignore ? Infinity : now + repeatDelay);
      if (!ignore) presses.push({ key, repeat: false });
    } else if (now >= next && repeatEvery[key]) {
      held.set(key, now + repeatEvery[key]);
      presses.push({ key, repeat: true });
    }
  }
  return presses;
}

/** Calls press for the controllers, until the returned function is called. */
export function watchPads(press: (key: PadKey, repeat: boolean) => void): () => void {
  const held: Held = new Map();
  const seen = new Set<number>();
  let timer: ReturnType<typeof setInterval> | undefined;

  function poll(): void {
    const pads = navigator.getGamepads().filter((pad) => pad !== null);
    if (pads.length === 0) {
      clearInterval(timer);
      timer = undefined;
      held.clear();
      seen.clear();
      return;
    }
    const opening = performance.now() < openingTime && pads.some((pad) => !seen.has(pad.index));
    for (const pad of pads) seen.add(pad.index);
    const ignore = opening || !document.hasFocus() || pads.some((pad) => pad.buttons[viewButton]?.pressed);
    for (const { key, repeat } of advance(held, pressedKeys(pads), performance.now(), ignore)) press(key, repeat);
  }

  function start(): void {
    timer ??= setInterval(poll, 30);
    poll();
  }

  window.addEventListener("gamepadconnected", start);
  if (navigator.getGamepads().some((pad) => pad !== null)) start();
  return () => {
    window.removeEventListener("gamepadconnected", start);
    clearInterval(timer);
  };
}
