// The touch surface of the remote: fingers go to touch.js, and what comes back
// goes to the TV, as arrows and OK or as a mouse.

import { mouser, swiper } from "./touch.js";
import { words } from "./words.js";

const often = 20; // moves are sent 50 times a second at most
const alive = 500; // while the button is held: the PC releases it after a silence

let surface, press;
let gestures = null; // of the mode that shows
let kind = "";
let socket, mover, keeper, waiting;
let held = false;
let moved = { x: 0, y: 0 }; // not sent yet: it merges while the network is slow

const vibrate = (time) => navigator.vibrate?.(time);

// --- Arrows and OK: one order at a time, and only the latest one waits

let sending = false;
let next;
async function key(name) {
  if (sending) return void (next = name);
  sending = true;
  while (name) {
    next = undefined;
    if (!(await press(name))) next = undefined;
    name = next;
  }
  sending = false;
}

// --- The mouse

const open = () => socket?.readyState === WebSocket.OPEN;
const send = (message) => open() && socket.send(JSON.stringify(message));
const bounded = (value) => Math.max(-2000, Math.min(2000, value));

function flush(always = false) {
  if (!moved.x && !moved.y) return;
  if (!open()) moved = { x: 0, y: 0 }; // lost: it would come too late
  else if (always || !socket.bufferedAmount) {
    send({ x: bounded(moved.x), y: bounded(moved.y) });
    moved = { x: 0, y: 0 };
  }
}

function connect() {
  clearTimeout(waiting);
  if (kind !== "mouse" || document.hidden || document.getElementById("paired").hidden || (socket && socket.readyState <= WebSocket.OPEN)) return;
  const opened = (socket = new WebSocket(new URL("mouse", location.href.replace(/^http/, "ws"))));
  opened.onclose = () => {
    if (socket !== opened) return;
    // The PC has released the button.
    apply(gestures?.reset() ?? []);
    waiting = setTimeout(connect, 1500);
  };
}

function hold(down) {
  held = down;
  clearInterval(keeper);
  if (down) keeper = setInterval(() => send({ hold: true }), alive);
  surface.classList.toggle("dragging", down);
}

function apply(actions) {
  for (const action of actions) {
    if (typeof action === "string") {
      vibrate(action === "ok-long" ? 30 : 10);
      if (action !== "ok" && action !== "ok-long") flash(action);
      key(action);
    } else if ("x" in action) {
      moved = { x: moved.x + action.x, y: moved.y + action.y };
    } else {
      if ("click" in action || action.hold) vibrate(action.hold ? 30 : 10);
      flush(true); // before it, where the pointer is meant to be
      send(action);
      if ("hold" in action) hold(action.hold);
    }
  }
}

// --- Fingers

let timer;
function plan() {
  clearTimeout(timer);
  const due = gestures?.due();
  if (due === null || due === undefined) return;
  timer = setTimeout(() => {
    apply(gestures.tick(performance.now()));
    plan();
  }, Math.max(0, due - performance.now()));
}

const spots = new Map();
function spot(event) {
  let dot = spots.get(event.pointerId);
  if (!dot) {
    dot = document.createElement("span");
    dot.className = "spot";
    spots.set(event.pointerId, dot);
    surface.append(dot);
  }
  const box = surface.getBoundingClientRect();
  dot.style.translate = `${event.clientX - box.left}px ${event.clientY - box.top}px`;
}
const lift = (id) => {
  spots.get(id)?.remove();
  spots.delete(id);
};

let flashing;
function flash(direction) {
  clearTimeout(flashing);
  surface.dataset.step = direction;
  flashing = setTimeout(() => delete surface.dataset.step, 180);
}

function touched(event) {
  if (!gestures) return;
  const { type, pointerId: id, clientX: x, clientY: y, timeStamp: t } = event;
  if (type === "pointerdown") {
    if (event.pointerType === "mouse" && event.button !== 0) return;
    surface.setPointerCapture(id);
    spot(event);
    apply(gestures.down(id, x, y, t));
  } else if (!spots.has(id)) return;
  else if (type === "pointermove") {
    spot(event);
    apply(gestures.move(id, x, y, t));
  } else {
    lift(id);
    apply(type === "pointerup" ? gestures.up(id, t) : gestures.cancel(id));
  }
  plan();
}

/** Lets go of everything, the button of the mouse too. */
function drop() {
  apply(gestures?.reset() ?? []);
  clearTimeout(timer);
  for (const id of [...spots.keys()]) lift(id);
}

/** The surface of this mode shows, or none. */
export function padShows(mode, view) {
  const wanted = view === "remote" && (mode === "swipe" || mode === "mouse") ? mode : "";
  if (!surface || wanted === kind) return;
  drop();
  kind = wanted;
  moved = { x: 0, y: 0 };
  gestures = kind === "swipe" ? swiper() : kind === "mouse" ? mouser() : null;
  if (kind) surface.ariaLabel = words.surface[kind];
  clearInterval(mover);
  if (kind === "mouse") {
    mover = setInterval(flush, often);
    connect();
  } else {
    socket?.close();
    socket = undefined;
    if (held) hold(false);
  }
}

/** press sends a key, and reports whether the TV took it. */
export function startPad(given) {
  press = given;
  surface = document.getElementById("surface");
  for (const type of ["pointerdown", "pointermove", "pointerup", "pointercancel", "lostpointercapture"]) surface.addEventListener(type, touched);
  // The page must not scroll, zoom or go back under the fingers.
  for (const type of ["touchstart", "touchmove", "gesturestart"]) surface.addEventListener(type, (event) => event.preventDefault(), { passive: false });
  // From a keyboard or a screen reader, which cannot slide: OK, or a click.
  surface.addEventListener("click", (event) => {
    if (event.detail !== 0) return;
    if (kind === "swipe") key("ok");
    else send({ click: "left" });
  });
  window.addEventListener("resize", drop);
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) drop();
    else connect();
  });
}
