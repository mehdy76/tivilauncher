// What the TV shows, on the phone. Six layouts share the same screens:
//   simple  the keys alone
//   swipe   the keys, with a touch surface for the arrows
//   mouse   the keys, with a touch surface for the mouse
//   tabs    the keys, then a tab for each screen
//   drawer  the keys, and everything else in a drawer
//   doors   the applications as on the TV, above small keys
// mode and view are written on <html>: phone.css decides what shows.

import { el, fill, icon } from "./dom.js";
import { choose, followTV } from "./look.js";
import { words } from "./words.js";
import { asking, downloading, everything, doors, openName, round, watching, sheets } from "./screens.js";
import { browsing, channelSheet } from "./twitch.js";
import { exploring, fileSheet, filing, fresh } from "./files.js";
import { articleSheet, arranging, controlling, controls, looks, networkSheet, optionSheet, pairing, powerSheet, reading, setup, siteSheet, sourcesSheet, sureSheet, surfing, talking, tubeSheet, tuning, wireless } from "./control.js";
import { carSetup, driving, steering } from "./car.js";
import { playing as gaming, playShows, startGames } from "./games.js";
import { padShows, startPad } from "./pad.js";
import { looked, machine } from "./pc.js";
import { followed, ordered, run, videoCard, videoSheet } from "./video.js";

const text = words.tv;
const $ = (id) => document.getElementById(id);
const wait = (ms) => new Promise((done) => setTimeout(done, ms));
const page = document.documentElement;

export const modes = ["simple", "swipe", "mouse", "tabs", "drawer", "doors"];
const homes = { simple: "remote", swipe: "remote", mouse: "remote", tabs: "remote", drawer: "remote", doors: "doors" };
const often = 2500;
const rarely = 5000; // next to the keys: for the downloads, and for a video that starts
const closely = 1000; // under the sheet of a video

let order; // of phone.js

/** Everything that the screens draw. They change it through act. */
export const state = {
  mode: "simple",
  view: "remote",
  tv: null, // the last answer of the TV
  video: null, // that plays on the TV, see video.js
  source: "", // that Regarder is limited to
  door: undefined, // open one; undefined until the TV has answered
  found: null, // { words, busy, failed, answer }
  ask: { list: "trending", words: "", items: null, page: 0, pages: 1, busy: false, failed: false },
  twitch: { list: "live", category: null, words: "", items: null, cursor: "", busy: false, failed: false },
  files: fresh(),
  back: {}, // what led to each screen
  car: { draft: {}, problem: "", said: "", page: "", file: "" }, // see car.js
  seen: {}, // the last answers of the PC to the pages of control.js
  lost: "", // the one that failed
  newsAt: 0,
  topic: "", // that the news are limited to
  settingsPage: "",
  linking: false, // a connection is being changed
  linkProblem: "",
  filter: "all",
  pc: null, // what was last seen of the PC, see pc.js
  pcFailed: false,
  busy: new Set(), // torrents being changed
  sheet: null,
};

const saved = () => {
  try {
    return localStorage.getItem("mode");
  } catch {
    return null; // a private window
  }
};

// --- The TV

const json = async (name, argument) => (await order(`do/${name}`, JSON.stringify(argument))).json();
const twitch = (method, argument) => json("twitch", { method, ...argument });
const module = (id, method, argument) => json("module", { id, method, argument });

/** The module that the TV must ask about often. */
const looksAt = () =>
  state.view === "downloads" || state.view === "all" || (state.view === "doors" && doorIs("qbittorrent")) ? "qbittorrent" : ["car", "carsetup"].includes(state.view) || (state.view === "doors" && doorIs("tesla")) ? "tesla" : "";
const doorIs = (view) => state.tv?.apps.find(({ id }) => id === state.door)?.view === view;

let asked = 0;
async function refresh() {
  const mine = ++asked;
  const response = await fetch(`tv?module=${looksAt()}`);
  if (!response.ok) return;
  const next = await response.json();
  if (mine !== asked) return;
  state.tv = next;
  followTV(next.theme);
  state.video = followed(state.video, next.video, Date.now());
  state.door ??= next.apps[0]?.id ?? "";
  draw();
  const look = state.sheet?.kind === "sources" ? "news" : looks[state.view];
  // The news are long, and change slowly.
  if (look && !(look === "news" && Date.now() - state.newsAt < 60_000)) {
    try {
      const answer = await json("look", { id: look });
      if (mine !== asked) return;
      state.lost = "";
      if (look === "news") state.newsAt = answer.status === "loading" ? 0 : Date.now();
      act.seen(look, answer);
    } catch {
      if (mine !== asked) return;
      state.lost = look;
    }
    draw();
  }
  if (state.view !== "pc") return;
  // The TV only looks at the PC while it is asked to.
  try {
    const sample = await json("stats", {});
    if (mine !== asked) return;
    [state.pc, state.pcFailed] = [looked(state.pc, sample, Date.now()), false];
  } catch {
    state.pcFailed = true;
  }
  draw();
}

/** Something goes on that the user waits for. */
const lively = () => (state.view === "assistant" && state.seen.assistant?.busy) || (state.view === "car" && Boolean(state.tv?.modules.tesla?.busy)) || (state.view === "carsetup" && state.tv?.modules.tesla?.signing) || (state.view === "bluetooth" && Boolean(state.seen.bluetooth?.pairing?.id || state.linking));
const pause = () => (state.sheet?.kind === "video" || lively() ? closely : state.video || state.sheet?.kind === "now" || state.view !== "remote" ? often : rarely);

let turn = 0; // changes to ask again at once
async function follow() {
  const mine = ++turn;
  while (mine === turn && !document.hidden && !$("paired").hidden) {
    // The line that phone.js follows tells when the TV is silent.
    await refresh().catch(() => {});
    await wait(pause());
  }
}
document.addEventListener("visibilitychange", () => {
  if (!order) return;
  run(state.video);
  if (!document.hidden) follow();
});

// --- What a finger does

let noting;
/** Says something for a moment, over everything. */
export function note(message, wrong = false) {
  clearTimeout(noting);
  const place = document.querySelector("dialog[open]") ?? document.body;
  place.append($("note"));
  $("note").textContent = message;
  $("note").classList.toggle("wrong", wrong);
  $("note").hidden = !message;
  noting = setTimeout(() => ($("note").hidden = true), 4000);
}

/** Runs an order of the TV, and reports whether it was carried out. */
async function carryOut(name, argument, done = "") {
  try {
    await json(name, argument);
  } catch {
    note(text.notDone, true);
    return false;
  }
  if (done) note(done);
  follow();
  return true;
}

export const act = {
  go(view) {
    if (state.view === view) return void $("screen").scrollTo({ top: 0, behavior: "smooth" });
    tops[state.view] = $("screen").scrollTop;
    // On the way back, what led here stays the same.
    if (!cameThrough(view)) state.back[view] = state.view;
    if (view === "settings") state.settingsPage = "";
    state.linkProblem = "";
    state.view = view;
    if (view === "ask" && !state.ask.items) act.list(state.ask.list);
    // Who is live changes too fast to be kept.
    if (view === "twitch") act.browse("live");
    if (view === "files") act.openFiles();
    if (view === "car") act.openCar();
    if (view === "carsetup") act.openCarSetup();
    draw();
    $("screen").scrollTop = tops[view] ?? 0;
    follow();
  },
  home: () => act.go(homes[state.mode]),
  /** Out of a screen that the drawer or a door opened. */
  leave: () => act.go(state.back[state.view] ?? homes[state.mode]),
  /** The button to leave, or nothing where a bar leads elsewhere. */
  backButton: () => !heads[state.mode]?.includes(state.view) && round("back", text.back, act.leave),
  again: () => follow(),
  choose: () => act.show({ kind: "modes" }),
  /** A theme for this phone, or "" for that of the TV. The sheet stays, to show it. */
  look(name) {
    choose(name);
    draw();
  },
  use(mode) {
    try {
      localStorage.setItem("mode", mode);
    } catch {
      // It lasts until the page is closed.
    }
    [state.mode, state.view, state.back] = [mode, homes[mode], {}];
    act.hide();
    draw();
    follow();
  },
  show(sheet) {
    state.sheet = sheet;
    draw();
  },
  hide() {
    state.sheet = null;
    draw();
  },
  change(sheet, changes) {
    Object.assign(sheet, changes);
    if (state.sheet === sheet) draw();
  },
  set(changes) {
    Object.assign(state, changes);
    draw();
    follow();
  },

  door(id) {
    act.set({ door: id });
    document.querySelector(".door.opened")?.scrollIntoView({ block: "nearest" });
  },

  async play(argument) {
    if (await carryOut("play", argument, text.started)) act.hide();
  },
  async open(id) {
    if (!(await carryOut("open", { id }, text.started))) return;
    act.hide();
    // What comes next is played from here.
    if (state.tv?.apps.find((app) => app.id === id)?.view === "games") act.go("games");
  },
  arrange: (name, id) => carryOut(name, { id }),
  /** For one of the channels that share the player of Twitch. */
  async stream(id, method) {
    if (!(await carryOut("stream", { id, method }))) return;
    await wait(900); // for the player to have told what it shows
    follow();
  },

  /** Plays a file of the PC, and tells what became of it. */
  async onTV(path) {
    const answer = await json("watch", { id: "files", path });
    follow();
    return answer;
  },
  watchVideo() {
    act.show({ kind: "video" });
    follow();
  },
  /** Gives an order to the video, and shows its effect at once. */
  async video(order, value) {
    if (!state.video) return;
    state.video = ordered(state.video, order, value, Date.now());
    draw();
    if (await carryOut("video", { do: order, value })) return;
    // The next answer tells what is true.
    if (state.video) state.video.asked = {};
    follow();
  },

  async search(value) {
    const search = { words: value.trim(), busy: true, failed: false, answer: null };
    if (!search.words) return act.set({ found: null });
    act.set({ found: search });
    const [media, titles] = await Promise.allSettled([
      json("search", { text: search.words }),
      state.tv?.modules.seerr?.status === "ready" ? module("seerr", "search", { text: search.words, page: 1 }) : { items: [] },
    ]);
    if (state.found !== search) return;
    search.busy = false;
    search.failed = media.status === "rejected";
    search.answer = { ...(media.value ?? {}), seerr: titles.value?.items ?? [] };
    draw();
  },

  /** Shows another list of Seerr, or the titles found with words. */
  list(list, value = "") {
    state.ask = { list, words: value.trim(), items: null, page: 0, pages: 1, busy: false, failed: false };
    return act.more();
  },
  async more() {
    const { ask } = state;
    if (ask.busy || ask.page >= ask.pages) return;
    [ask.busy, ask.failed] = [true, false];
    draw();
    try {
      const number = ask.page + 1;
      const answer = await (ask.words ? module("seerr", "search", { text: ask.words, page: number })
        : ask.list === "requests" ? module("seerr", "requests", { page: number })
        : module("seerr", "browse", { list: ask.list, page: number }));
      // A list that moves gives a title twice.
      const known = new Set(ask.items?.map(keyOf));
      ask.items = [...(ask.items ?? []), ...answer.items.filter((item) => !known.has(keyOf(item)))];
      [ask.page, ask.pages] = [number, answer.pages];
    } catch {
      ask.failed = true;
    }
    ask.busy = false;
    if (state.ask === ask) draw();
  },

  /** Shows another list of Twitch: a category, or what is found with words. */
  browse(list, { category = null, words: value = "" } = {}) {
    // Back from a category finds what led to it, as it was.
    const before = category && { list: state.twitch, top: $("screen").scrollTop };
    state.twitch = { before, list, category, words: value.trim(), items: null, cursor: "", busy: false, failed: false };
    $("screen").scrollTop = 0;
    return act.browseMore();
  },
  unbrowse() {
    const { list, top } = state.twitch.before;
    state.twitch = list;
    draw();
    $("screen").scrollTop = top;
  },
  async browseMore() {
    const list = state.twitch;
    // Those that are followed and live are in the state of the TV.
    if (list.busy || (list.items && !list.cursor) || (list.list === "following" && !list.words)) return void draw();
    [list.busy, list.failed] = [true, false];
    draw();
    try {
      if (list.words) list.items = await twitch("search", { text: list.words });
      else {
        const { cursor } = list;
        const method = { live: "streams", categories: "categories", channels: "followed" }[list.list];
        const answer = await twitch(method, { id: list.category?.id ?? "", cursor });
        const known = new Set(list.items?.map(channelOf));
        list.items = [...(list.items ?? []), ...(answer.items ?? []).filter((item) => !known.has(channelOf(item)))];
        // The same one again would never end.
        list.cursor = answer.cursor === cursor ? "" : answer.cursor;
      }
    } catch {
      list.failed = true;
    }
    list.busy = false;
    if (state.twitch === list) draw();
  },
  /** The page of a channel. known is what a list told of it. */
  async channel(known) {
    const sheet = { kind: "channel", known, channel: null, videos: null, clips: null, failed: false, way: "" };
    act.show(sheet);
    try {
      const channel = await twitch("channel", { id: known.login });
      act.change(sheet, { channel });
      // One may fail without the other.
      await Promise.all(["videos", "clips"].map((name) =>
        twitch(name, { id: channel.id }).then(({ items }) => act.change(sheet, { [name]: items ?? [] }), () => act.change(sheet, { [name]: [] }))));
    } catch {
      act.change(sheet, { failed: true });
    }
  },

  async title(title) {
    const sheet = { kind: "title", title, detail: null, ratings: null, qualities: [], quality: null, seasons: null, failed: false, sending: false, sent: false, refusal: "" };
    act.show(sheet);
    const argument = { kind: title.kind, id: title.id };
    // Without the qualities, the server still chooses one.
    module("seerr", "qualities", argument).then((qualities) => act.change(sheet, { qualities: qualities ?? [] }), () => {});
    // From other sites, later or never.
    module("seerr", "ratings", argument).then((ratings) => act.change(sheet, { ratings }), () => {});
    try {
      act.change(sheet, { detail: await module("seerr", "title", argument) });
    } catch {
      act.change(sheet, { failed: true });
    }
  },
  async request(sheet, seasons) {
    act.change(sheet, { sending: true, refusal: "" });
    const { kind, id } = sheet.title;
    const quality = sheet.quality && { server: sheet.quality.server, profile: sheet.quality.profile, fourK: sheet.quality.fourK };
    try {
      const refusal = await module("seerr", "request", { kind, id, seasons, quality });
      if (!refusal && !quality?.fourK) {
        // The lists say so without being read again.
        for (const one of [...(state.ask.items ?? []), ...(state.found?.answer?.seerr ?? [])]) if (one.kind === kind && one.id === id) one.availability = "processing";
      }
      act.change(sheet, { sending: false, sent: !refusal, refusal: refusal && (text.refusals[refusal] ?? text.notDone) });
    } catch {
      act.change(sheet, { sending: false, refusal: text.notDone });
    }
  },

  async torrent({ id }, method) {
    if (state.busy.has(id)) return;
    state.busy.add(id);
    draw();
    try {
      await module("qbittorrent", method, id);
      await wait(700); // for the TV to have asked again
      await refresh();
    } catch {
      note(text.notDone, true);
    }
    state.busy.delete(id);
    draw();
  },
};
Object.assign(act, filing({ state, draw, module, note, act }), {
  sortFiles(sort) {
    state.files.sort = sort;
    draw();
  },
});
Object.assign(act, steering({ state, draw, module, note, act, follow }));
Object.assign(act, controlling({ state, draw, json, carryOut, note, act, follow }));
const channelOf = (item) => item.channelId ?? item.id;
const keyOf = (item) => (item.state ? `request${item.id}` : `${item.kind}${item.id}`);

// --- From one screen to another

/** The screens that the bar of a layout leads to. */
const heads = { tabs: ["remote", "watch", "ask", "downloads", "control"], doors: ["watch", "doors", "files", "control"], drawer: ["all"] };

/** Whether a screen is among those that led to this one. */
function cameThrough(view) {
  const seen = new Set();
  for (let at = state.view; at && !seen.has(at); at = state.back[at]) {
    if (at === view) return true;
    seen.add(at);
  }
  return false;
}

/** The place of the bar that this screen belongs to. */
function headOf(ids) {
  const seen = new Set();
  let at = state.view;
  while (at && !ids.includes(at) && !seen.has(at)) {
    seen.add(at);
    at = state.back[at];
  }
  return at;
}

// --- Drawing

const tops = {}; // how far each screen was scrolled
const drawings = { watch: watching, ask: asking, downloads: downloading, all: everything, doors, twitch: browsing, files: exploring, pc: machine,
  control: controls, radio: tuning, news: reading, web: surfing, assistant: talking, bluetooth: pairing, wifi: wireless, settings: setup, apps: arranging, car: driving, carsetup: carSetup, games: gaming };
const sheetsOf = { ...sheets, channel: channelSheet, file: fileSheet, video: videoSheet,
  power: powerSheet, sure: sureSheet, article: articleSheet, sources: sourcesSheet, site: siteSheet, network: networkSheet, option: optionSheet, tube: tubeSheet };
let shown; // the sheet that is drawn

function draw() {
  const { mode, view } = state;
  Object.assign(page.dataset, { mode, view });
  padShows(mode, view);
  playShows(view === "games");
  // One microphone and one sign: they go where the keys are.
  const small = view !== "remote";
  (small ? $("voice") : $("middle")).insertBefore($("enable"), small ? null : $("home"));
  (small ? $("voice") : $("middle")).insertBefore($("talk"), small ? null : $("home"));
  if (small !== ($("sign").parentElement === document.body)) small ? document.body.append($("sign")) : $("top").insertBefore($("sign"), $("control"));
  fill($("bar"), bar());
  const drawing = drawings[view];
  fill($("screen"), drawing ? [drawing(state, act)] : []);
  // A line shows what was searched, until something else is typed.
  for (const form of $("screen").querySelectorAll(".search")) {
    if (form.shown !== form.dataset.words) form.querySelector("input").value = form.shown = form.dataset.words;
  }
  drawVideo();
  drawSheet();
}

/** The card of a video is by the thumb: above what leads elsewhere, or in the strip of the tabs. */
function drawVideo() {
  const { mode, view, video } = state;
  const card = videoCard(video, act);
  const strip = mode === "tabs" && view !== "remote";
  // The page of the controls has it already, with more.
  const line = card || view === "control" ? [] : playing();
  page.toggleAttribute("data-video", Boolean(card) || (!strip && line.length > 0));
  if (!strip && card && card.parentElement !== $("paired")) $("paired").insertBefore(card, $("bar"));
  if (!card) document.querySelector("#video")?.remove();
  fill($("now"), !strip ? [] : card ? [card] : line);
  fill($("opened"), strip ? [] : line);
  $("strip").hidden = view === "control" && !card;
  run(video);
}

/** What leads from one screen to the others. */
function bar() {
  const { mode, view, tv } = state;
  const torrents = tv?.modules.qbittorrent?.torrents ?? [];
  const wrong = torrents.some(({ state }) => state === "error" || state === "missing");
  if (mode === "tabs") {
    const tabs = [["remote", "remote", text.remote], ["watch", "watch", text.watch], ["ask", "ask", text.ask], ["downloads", "down", text.downloadsShort], ["control", "control", text.control.short]];
    const shown = headOf(heads.tabs);
    return tabs.map(([id, picture, name]) =>
      el("button", { type: "button", class: "tab", "aria-current": shown === id && "page", onclick: () => act.go(id) },
        el("span", { class: id === "downloads" && wrong ? "wrong" : undefined }, icon(picture)), name));
  }
  if (mode === "drawer" && view === "remote") {
    const active = torrents.filter(({ state }) => ["downloading", "metadata", "stalled", "queued", "checking", "moving"].includes(state)).length;
    return [el("button", { type: "button", class: "handle", "aria-label": text.open, onclick: () => act.go("all") },
      el("span", { class: "grip" }),
      el("span", { class: "peek" },
        el("span", {}, icon("watch"), text.watch), el("span", {}, icon("ask"), text.ask),
        el("span", { class: wrong ? "wrong" : undefined }, icon("down"), active ? text.active(active) : text.downloads)))];
  }
  if (mode === "drawer") return [el("button", { type: "button", class: "handle", "aria-label": text.shut, onclick: () => act.go("remote") }, el("span", { class: "grip" }))];
  if (mode === "doors" && view === "remote") return [el("button", { type: "button", class: "return", onclick: act.home }, icon("doors"), text.toDoors)];
  if (mode === "doors") {
    const here = headOf(heads.doors);
    const names = { files: text.files.ofPC, control: text.control.title };
    const head = (id, ...children) =>
      el("button", { type: "button", class: names[id] ? "head narrow" : "head", "aria-current": here === id && "page", "aria-label": names[id], onclick: () => act.go(id) }, ...children);
    // The door of the files may be hidden on the TV: they are here too.
    return [head("watch", text.discover), head("doors", text.apps), head("files", icon("folder")), head("control", icon("control"))];
  }
  return [];
}

/** What is on the TV: in the strip above the tabs, or in a line of its own by the thumb. */
function playing() {
  if (state.view === "games") return []; // the pad takes all the room
  if (state.tv?.games) {
    return [el("div", { class: "playing-line" }, el("button", { type: "button", class: "playing", onclick: () => act.go("games") }, el("b", {}, text.games.title), el("small", {}, text.games.open)), round("games", text.games.open, () => act.go("games")))];
  }
  const [first, ...others] = state.tv?.open ?? [];
  if (!first && state.tv?.radio) {
    return [el("div", { class: "playing-line" }, el("button", { type: "button", class: "playing", onclick: () => act.go("radio") }, el("b", {}, state.tv.radio), el("small", {}, el("span", { class: "live" }), text.control.radio)), round("stop", text.control.stopRadio, () => act.radio("stop")))];
  }
  if (!first) return [];
  const names = first.streams?.length > 1 ? first.streams.map(({ name }) => name).join(", ") : text.states[first.mode];
  return [el("div", { class: "playing-line" }, el("button", { type: "button", class: "playing", onclick: () => act.show({ kind: "now" }) },
    el("b", {}, openName(first)),
    el("small", {}, first.mode !== "paused" && el("span", { class: "live" }), [names, others.length > 0 && text.others(others.length)].filter(Boolean).join(" · "))),
    // The rest stays paused or silent.
    (first.mode === "main" || first.music) && round("playpause", text.control.toggle, () => act.playback("toggle")))];
}

function drawSheet() {
  const dialog = $("sheet");
  // The video ended, or was closed.
  if (state.sheet?.kind === "video" && !state.video) state.sheet = null;
  const { sheet } = state;
  if (!sheet) {
    if (dialog.open) {
      document.body.append($("note")); // it is still being read
      dialog.close();
    }
    return;
  }
  // The note is not one of the drawn children.
  fill($("content"), [sheetsOf[sheet.kind](sheet, state, act)]);
  if (!dialog.open) dialog.showModal();
  if (shown !== sheet) dialog.scrollTop = 0;
  shown = sheet;
}

// --- Start

/** Called once the phone is paired, and maybe again later. */
export function startTV(given, press) {
  if (order) return void follow();
  order = given;
  const mode = saved();
  state.mode = modes.includes(mode) ? mode : "simple";
  state.view = homes[state.mode];
  startPad(press);
  startGames(() => state.view === "games" && draw());
  $("folder").addEventListener("click", () => act.go("files"));
  $("games").addEventListener("click", () => act.go("games"));
  $("control").addEventListener("click", () => act.go("control"));
  $("whole").addEventListener("click", () => act.go("remote"));
  $("sheet").addEventListener("close", () => {
    // By the key of the phone that goes back. This may come late, when another sheet is open.
    if (state.sheet && !$("sheet").open) {
      if (state.sheet.kind === "modes" && !saved()) act.use("simple");
      else act.hide();
    }
  });
  $("sheet").addEventListener("click", ({ target }) => target === $("sheet") && $("sheet").close());
  $("screen").addEventListener("scroll", ({ target }) => {
    if (target.scrollHeight - target.scrollTop - target.clientHeight > 600) return;
    if (state.view === "ask" && !state.ask.failed) act.more();
    if (state.view === "files") act.moreFiles();
    if (state.view === "twitch" && !state.twitch.failed && !state.twitch.busy && state.twitch.cursor) act.browseMore();
  });
  // The drawer also follows a finger that slides.
  let from = 0;
  $("bar").addEventListener("pointerdown", ({ clientY }) => (from = clientY));
  $("bar").addEventListener("pointerup", ({ clientY }) => {
    if (state.mode !== "drawer" || Math.abs(clientY - from) < 24) return;
    act.go(clientY < from ? "all" : "remote");
  });
  draw();
  if (!mode) act.choose(); // once: nobody would look for it
  follow();
}
