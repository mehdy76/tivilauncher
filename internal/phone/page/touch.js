// What fingers on a touch surface ask for. It is fed with positions, in pixels of
// the page, and times, in milliseconds, and touches nothing: pad.js does.
//
// Each method returns what to do at once. due() is when to call tick().

export const longTime = 500; // held still: a long OK
export const dragTime = 450; // held still: the button of the mouse goes down
export const tapGap = 180; // a second tap within it drags or clicks twice
const slop = 8; // a finger is never quite still
const stepInterval = 90; // between two arrows: the TV gets real keys
const notch = 28; // of two fingers, for one notch of the wheel

const far = (a, x, y) => Math.hypot(x - a.x, y - a.y);

/** Arrows and OK. It returns "up", "down", "left", "right", "ok" and "ok-long". */
export function swiper() {
  const fingers = new Set();
  let first = null;

  const due = () => (first && !first.moved && !first.done ? first.at + longTime : null);
  const lift = (id) => {
    fingers.delete(id);
    if (!fingers.size) first = null;
  };

  return {
    down(id, x, y, t) {
      // A second finger is a mistake: nothing more comes of this touch.
      if (fingers.size) {
        if (first) first.done = true;
      } else first = { id, x, y, start: { x, y }, last: { x, y, t }, at: t, stepped: -Infinity, speed: 0, moved: false, done: false };
      fingers.add(id);
      return [];
    },
    move(id, x, y, t) {
      if (first?.id !== id || first.done) return [];
      const { last } = first;
      // Pixels per millisecond, smoothed: a faster slide takes shorter steps.
      first.speed = (first.speed + far(last, x, y) / Math.max(1, t - last.t)) / 2;
      first.last = { x, y, t };
      if (far(first.start, x, y) > slop) first.moved = true;
      const [dx, dy] = [x - first.x, y - first.y];
      const step = Math.max(26, Math.min(44, 46 - 14 * first.speed));
      if (Math.max(Math.abs(dx), Math.abs(dy)) < step) return [];
      // The next step starts here, in any direction. What comes too soon is lost, not kept for later.
      [first.x, first.y] = [x, y];
      if (t - first.stepped < stepInterval) return [];
      first.stepped = t;
      return [Math.abs(dx) > Math.abs(dy) ? (dx > 0 ? "right" : "left") : dy > 0 ? "down" : "up"];
    },
    up(id, t) {
      const tapped = first?.id === id && !first.moved && !first.done;
      const long = tapped && t - first.at >= longTime;
      lift(id);
      return tapped ? [long ? "ok-long" : "ok"] : [];
    },
    cancel(id) {
      if (first) first.done = true;
      lift(id);
      return [];
    },
    due,
    tick(t) {
      if (due() === null || t < due()) return [];
      first.done = true;
      return ["ok-long"];
    },
    reset() {
      fingers.clear();
      first = null;
      return [];
    },
  };
}

/** Pixels of the PC for a pixel of the phone: more for a faster finger. */
export const gain = (speed) => 1.2 + 1.8 * Math.min(1, speed / 1.5);

/**
 * The mouse. It returns {x, y} to move by, {w} or {h} for the wheel, {click} of
 * "left" or "right", and {hold} for the left button going down or up.
 */
export function mouser() {
  const fingers = new Map();
  let touch = null; // from the first finger down to the last one up
  let tapped = null; // a tap whose click waits for a second one

  const click = (button = "left") => ({ click: button });
  const release = () => {
    if (!touch?.held) return [];
    touch.held = false;
    return [{ hold: false }];
  };
  /** The click of the tap before, which turned out to be alone. */
  const settle = () => {
    if (!tapped) return [];
    tapped = null;
    return [click()];
  };
  const due = () => {
    if (!fingers.size) return tapped ? tapped.until : null;
    return !touch.moved && !touch.two && !touch.held && !touch.spoiled ? touch.at + dragTime : null;
  };
  const end = (id) => {
    fingers.delete(id);
    if (!fingers.size) touch = null;
  };

  function slide(dx, dy) {
    // Across or along, chosen once.
    touch.sum.x += dx / 2;
    touch.sum.y += dy / 2;
    touch.axis ??= Math.max(Math.abs(touch.sum.x), Math.abs(touch.sum.y)) < notch ? undefined : Math.abs(touch.sum.x) > Math.abs(touch.sum.y) ? "x" : "y";
    if (!touch.axis) return [];
    const notches = Math.trunc(touch.sum[touch.axis] / notch);
    if (!notches) return [];
    touch.sum[touch.axis] -= notches * notch;
    // What is under the fingers follows them, as on the phone.
    return [touch.axis === "y" ? { w: notches * 120 } : { h: -notches * 120 }];
  }

  return {
    down(id, x, y, t) {
      const actions = [];
      if (!fingers.size) {
        const second = tapped !== null && t <= tapped.until && far(tapped, x, y) < 60;
        if (!second) actions.push(...settle());
        touch = { at: t, second, two: false, moved: false, held: false, spoiled: false, rest: { x: 0, y: 0 }, sum: { x: 0, y: 0 }, axis: undefined };
      } else if (!touch.held) {
        actions.push(...settle());
        touch.second = false;
        touch.two = true;
        if (fingers.size > 1) touch.spoiled = true;
      }
      fingers.set(id, { x, y, t, start: { x, y } });
      return actions;
    },
    move(id, x, y, t) {
      const finger = fingers.get(id);
      if (!finger) return [];
      const [dx, dy] = [x - finger.x, y - finger.y];
      const time = Math.max(1, t - finger.t);
      Object.assign(finger, { x, y, t });
      if (far(finger.start, x, y) > slop) touch.moved = true;
      if (!touch.moved || touch.spoiled) return [];
      if (touch.two) return touch.held ? [] : slide(dx, dy);
      const actions = [];
      if (touch.second && !touch.held) {
        // Tap, then slide: drag.
        tapped = null;
        touch.held = true;
        actions.push({ hold: true });
      }
      const by = gain(Math.hypot(dx, dy) / time);
      const { rest } = touch;
      rest.x += dx * by;
      rest.y += dy * by;
      const move = { x: Math.trunc(rest.x), y: Math.trunc(rest.y) };
      rest.x -= move.x;
      rest.y -= move.y;
      if (move.x || move.y) actions.push(move);
      return actions;
    },
    up(id, t) {
      if (!fingers.has(id)) return [];
      if (fingers.size > 1) {
        fingers.delete(id);
        return [];
      }
      const { at, two, moved, held, spoiled, second } = touch;
      const { start } = fingers.get(id);
      let actions = release();
      end(id);
      if (held || moved || spoiled) return actions;
      if (two) return t - at < 400 ? [click("right")] : [];
      if (second) actions = [...settle(), click()];
      else tapped = { x: start.x, y: start.y, until: t + tapGap };
      return actions;
    },
    /** The finger was taken from the page. */
    cancel(id) {
      if (!fingers.has(id)) return [];
      touch.spoiled = true;
      const actions = release();
      end(id);
      return actions;
    },
    due,
    tick(t) {
      if (due() === null || t < due()) return [];
      if (!fingers.size) return settle();
      // Held still: drag.
      const before = settle();
      touch.held = true;
      return [...before, { hold: true }];
    },
    reset() {
      const actions = release();
      fingers.clear();
      touch = null;
      tapped = null;
      return actions;
    },
  };
}
