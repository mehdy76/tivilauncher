// The games of the TV: this phone chooses one, then becomes its pad. The TV plays, and
// tells what shows. The pad itself is drawn once: a finger stays on it while scores change.

import { el, icon } from "./dom.js";
import { words } from "./words.js";

const text = words.tv;
const say = text.games;

/** Those of the TV, in its order, and the buttons that each one needs. */
export const games = [
  { id: "snake", keys: ["up", "left", "right", "down"], shape: "cross" },
  { id: "pong", keys: ["up", "down"], shape: "column" },
  { id: "bricks", keys: ["left", "right"], shape: "line" },
  { id: "blocks", keys: ["up", "left", "right", "down", "ok"], shape: "cross drops" },
  { id: "numbers", keys: ["up", "left", "right", "down"], shape: "cross" },
];

const vibrate = (time) => navigator.vibrate?.(time);

// --- The connection, as long as the page of the games shows

const table = { ready: false, player: 0, game: null };
let wanted = false;
let socket, waiting, awake;
let draw = () => {};

const send = (message) => socket?.readyState === WebSocket.OPEN && socket.send(JSON.stringify(message));
const down = (what) => {
  vibrate(10);
  send({ do: "down", what });
};
const up = (what) => send({ do: "up", what });

function connect() {
  clearTimeout(waiting);
  if (!wanted || document.hidden || (socket && socket.readyState <= WebSocket.OPEN)) return;
  const opened = (socket = new WebSocket(new URL("play", location.href.replace(/^http/, "ws"))));
  opened.onmessage = ({ data }) => {
    if (socket !== opened) return;
    const before = table.game?.phase;
    Object.assign(table, JSON.parse(data), { ready: true });
    if (before === "playing" && table.game?.phase === "over") vibrate(60);
    draw();
  };
  opened.onclose = () => {
    if (socket !== opened) return;
    Object.assign(table, { ready: false, game: null });
    waiting = setTimeout(connect, 1500);
    draw();
  };
}

function disconnect() {
  clearTimeout(waiting);
  const last = socket;
  socket = undefined;
  last?.close();
  Object.assign(table, { ready: false, game: null });
}

/** Nobody touches the screen for a while in some games: it must stay lit. */
async function stayLit() {
  if (!wanted || document.hidden) {
    awake?.release().catch(() => {});
    awake = undefined;
    return;
  }
  const lock = await navigator.wakeLock?.request("screen").catch(() => undefined);
  if (wanted) awake = lock;
  else lock?.release().catch(() => {});
}

/** The page of the games shows, or not any more. */
export function playShows(shows) {
  if (shows === wanted) return;
  wanted = shows;
  if (wanted) connect();
  else disconnect();
  void stayLit();
}

/** redraw is called when the TV tells something. */
export function startGames(redraw) {
  draw = redraw;
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) disconnect();
    else connect();
    void stayLit();
  });
}

// --- The pad

const names = { up: words.up, down: words.down, left: words.left, right: words.right };

function pad({ id, keys, shape }) {
  const node = el("div", { class: `gamepad ${shape}`, "data-at": `pad-${id}`, "data-own": true },
    keys.map((key) => el("button", { type: "button", "data-what": key, "aria-label": names[key] ?? say.drop }, icon(key === "ok" ? "down" : "arrow"), key === "ok" && say.drop)));
  const fingers = new Map(); // what each one holds
  const move = (finger, what) => {
    const before = fingers.get(finger);
    if (before === what) return;
    const light = (key, on) => node.querySelector(`[data-what="${key}"]`).classList.toggle("held", on);
    if (what) fingers.set(finger, what);
    else fingers.delete(finger);
    const held = [...fingers.values()];
    // Another finger may still hold it.
    if (before && !held.includes(before)) {
      up(before);
      light(before, false);
    }
    if (what) {
      down(what);
      light(what, true);
    }
  };
  const under = ({ clientX, clientY }) => document.elementFromPoint(clientX, clientY)?.closest(".gamepad [data-what]")?.dataset.what;
  node.addEventListener("pointerdown", (event) => {
    const what = under(event);
    if (!what) return;
    event.preventDefault();
    node.setPointerCapture(event.pointerId);
    move(event.pointerId, what);
  });
  // A thumb slides from one arrow to another without leaving the glass.
  node.addEventListener("pointermove", (event) => {
    const what = fingers.has(event.pointerId) && under(event);
    if (what && what !== "ok") move(event.pointerId, what);
  });
  for (const type of ["pointerup", "pointercancel", "lostpointercapture"]) node.addEventListener(type, ({ pointerId }) => move(pointerId));
  // From a keyboard or a screen reader.
  node.addEventListener("click", ({ detail, target }) => {
    const what = detail === 0 && target.closest("[data-what]")?.dataset.what;
    if (!what) return;
    down(what);
    up(what);
  });
  for (const type of ["touchstart", "touchmove"]) node.addEventListener(type, (event) => event.preventDefault(), { passive: false });
  return node;
}

// --- The page

const tap = (what) => () => {
  down(what);
  up(what);
};
const button = (name, properties, ...children) => el("button", { type: "button", class: name, ...properties }, ...children);
const page = (...children) => el("div", { class: "page", "data-at": "games" }, children.flat().filter(Boolean));
const seatOf = (seat, name) => el("span", { class: "seat", "data-seat": seat }, el("i", {}, seat + 1), name);

function list(choose) {
  return el("ul", { class: "list" }, games.map(({ id }) =>
    el("li", { "data-at": id }, button("line", { onclick: () => choose(id) }, icon("games"), el("span", { class: "facts" }, el("b", {}, say.names[id]), el("small", {}, say.how[id])), el("span", { class: "onward" }, icon("arrow"))))));
}

const scoreOf = ({ scores }, seat) => scores.find(({ seats }) => seats.includes(seat))?.value;

function outcome({ seats, max, scores, winners, record }, seat) {
  if (max === 1 || seats.length < 2) {
    if (record) return say.record;
    return winners.length ? say.won : scores.length > 1 ? say.lost : say.over;
  }
  return winners.includes(seat) ? say.won : winners.length ? say.lost : say.draw;
}

/** told is what the TV said last, for the tests. */
export function playing(state, act, told = table) {
  const { ready, player, game } = told;
  const back = act.backButton();
  const choose = (id) => {
    vibrate(10);
    send({ do: "choose", what: id });
  };
  const head = (title, ...after) => el("header", {}, back, el("h1", {}, title), ...after);
  if (!ready) return page(head(say.title), el("p", { class: "message" }, text.loading));
  if (!player) return page(head(say.title), el("p", { class: "message" }, say.full));
  const kind = games.find(({ id }) => id === game?.id);
  if (!kind) return page(head(say.title), el("p", { class: "summary" }, say.text), list(choose));

  const { phase, seats, max } = game;
  const title = say.names[kind.id];
  const seat = seats.indexOf(player);
  const together = max > 1 && seats.length > 1;
  const leave = button("link", { onclick: tap("back") }, say.others);
  if (phase === "lobby") {
    return page(head(title), el("h2", {}, say.who),
      el("div", { class: "seats" }, seats.map((one, i) => seatOf(i, one === player ? say.you : say.player(i + 1)))),
      el("p", { class: "summary" }, say.join),
      button("cap wide", { onclick: tap("ok") }, say.start), leave);
  }
  const points = scoreOf(game, max === 1 ? 0 : seat);
  const mine = el("p", { class: "mine" }, together && seat >= 0 && seatOf(seat, say.you), points !== undefined && el("b", {}, say.score(points)));
  if (phase === "playing") {
    // Those who came after the start play the next one.
    if (max > 1 && seat < 0) return page(head(title), el("p", { class: "message" }, say.next));
    const view = page(head(title, button("round", { "aria-label": say.pause, onclick: tap("back") }, icon("pause"))), mine, pad(kind));
    view.classList.add("plays");
    return view;
  }
  const over = phase === "over";
  return page(head(title), el("h2", { class: "verdict" }, over ? outcome(game, seat) : say.paused), mine,
    button("cap wide", { onclick: tap("ok") }, over ? say.again : say.resume), leave);
}
