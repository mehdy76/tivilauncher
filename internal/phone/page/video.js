// The video of the PC that plays on the TV: a card while it is open, and a sheet
// with all its controls. The nodes are built once and painted again, for a finger
// on the timeline or in a list to stay where it is.

import { el, icon } from "./dom.js";
import { clock } from "./format.js";
import { button, round } from "./screens.js";
import { language, words } from "./words.js";

const text = words.tv.video;
const speeds = [0.5, 0.75, 1, 1.25, 1.5, 2];
/** How long the answer to an order is waited for, before the TV is believed again. */
const patience = 4000;
const tick = 500;

// --- What is shown: the last answer of the TV, with what was just asked on top

/** In seconds: it goes on by itself between two answers. */
export function positionOf({ position, at, paused, loading, speed, duration }, now) {
  const gone = paused || loading ? 0 : (Math.max(0, now - at) / 1000) * speed;
  return Math.max(0, duration > 0 ? Math.min(duration, position + gone) : position + gone);
}

/** A new answer of the TV. What it does not tell yet stays as asked, for nothing to jump back. */
export function followed(before, told, now) {
  if (!told) return null;
  const video = { ...told, at: now, asked: {} };
  for (const [name, wish] of Object.entries(before?.asked ?? {})) {
    if (now >= wish.until) continue;
    if (name === "title") {
      // Another video: nothing asked of the one before counts.
      if (told.title !== wish.from) return { ...told, at: now, asked: {} };
      video.loading = true;
    } else if (name === "position") {
      const expected = positionOf(before, now);
      if (Math.abs(told.position - expected) < 3) continue;
      video.position = expected;
    } else if (told[name] === wish.value) continue;
    else video[name] = wish.value;
    video.asked[name] = wish;
  }
  return video;
}

/** What an order will do, shown before the TV has done it. */
export function ordered(video, order, value, now) {
  const position = positionOf(video, now);
  const shown = { ...video, position, at: now, asked: { ...video.asked } };
  const ask = (name, wanted) => {
    shown[name] = wanted;
    shown.asked[name] = { value: wanted, until: now + patience };
  };
  const within = (seconds) => Math.max(0, video.duration > 0 ? Math.min(video.duration, seconds) : seconds);
  if (order === "play" || order === "pause") {
    ask("position", position);
    ask("paused", order === "pause");
  } else if (order === "seek") ask("position", within(value));
  else if (order === "skip") ask("position", within(position + value));
  else if (order === "next" || order === "previous") {
    shown.asked.title = { from: video.title, until: now + patience };
    shown.loading = true;
  } else ask(order, value);
  return shown;
}

// --- Names

const languages = new Intl.DisplayNames(language, { type: "language", fallback: "none" });
// Undetermined, several, none, or not coded: no name to give.
const unnamed = ["", "und", "mul", "mis", "zxx"];

function languageName(code = "") {
  if (unnamed.includes(code.toLowerCase())) return "";
  try {
    // "fre" and "ger" of the files are "fr" and "de".
    const name = languages.of(new Intl.Locale(code.replace("_", "-")).toString()) ?? "";
    return name.slice(0, 1).toLocaleUpperCase(language) + name.slice(1);
  } catch {
    return ""; // not a code
  }
}

/** "Français · 5.1": what tells a track from the others. */
export function trackName(track) {
  const name = languageName(track.language);
  // That of a file next to the video is its name, which says nothing.
  const title = !track.external && track.title?.trim();
  const channels = track.channels > 0 ? (text.channels[track.channels] ?? text.otherChannels(track.channels)) : "";
  const parts = [
    name || title || text.track(track.id),
    name && title && title.toLocaleLowerCase(language) !== name.toLocaleLowerCase(language) && title,
    channels,
    track.forced && text.forced,
    track.external && text.external,
  ];
  return parts.filter(Boolean).join(" · ");
}

/** Two tracks that read the same are numbered. */
export function trackNames(tracks) {
  const seen = new Map();
  return tracks.map((track) => {
    const name = trackName(track);
    const count = (seen.get(name) ?? 0) + 1;
    seen.set(name, count);
    return [track.id, count > 1 ? `${name} (${count})` : name];
  });
}

const speedName = (speed) => `${new Intl.NumberFormat(language).format(speed)}×`;
const time = (seconds) => clock(Math.floor(seconds));

// --- Painting

const write = (node, value) => {
  if (node.textContent !== value) node.textContent = value;
};
const mark = (node, name, value) => {
  if (node.getAttribute(name) !== value) node.setAttribute(name, value);
};
const sign = (node, picture) => mark(node.querySelector("use"), "href", `#i-${picture}`);

let current = null; // the video that is shown
let calls; // act of tv.js
let openApps = [];
let dragging = false;
let timer;

const playPause = () => calls.video(current.paused ? "play" : "pause");

function playing(node) {
  sign(node, current.paused ? "play" : "pause");
  mark(node, "aria-label", current.paused ? text.play : text.pause);
}

let card;
function buildCard() {
  const title = el("b");
  const state = el("small");
  const bar = el("span", { class: "bar", "aria-hidden": "true" });
  const open = button("open", { onclick: () => calls.watchVideo() }, title, state, bar);
  const play = round("pause", text.pause, playPause);
  const node = el("div", { id: "video", "data-at": "video-card" }, open, play);
  return { node, title, state, bar, open, play };
}

function paintCard(now) {
  if (!card) return;
  const position = positionOf(current, now);
  write(card.title, current.title);
  write(card.state, current.loading ? words.tv.loading : current.duration > 0 ? `${time(position)} / ${time(current.duration)}` : time(position));
  card.bar.style.setProperty("--share", `${current.duration > 0 ? (position / current.duration) * 100 : 0}%`);
  mark(card.open, "aria-label", `${text.controls} : ${current.title}`);
  playing(card.play);
}

/** The card of the video, or null when none is open. */
export function videoCard(video, act) {
  [current, calls] = [video, act];
  if (!video) return null;
  card ??= buildCard();
  paintCard(Date.now());
  return card.node;
}

let panel;
function buildPanel() {
  const title = el("h1");
  const state = el("p", { class: "summary", role: "status" });
  const target = el("output", { class: "target", "aria-hidden": "true" });
  const line = el("input", { type: "range", min: 0, step: 1, "aria-label": text.position });
  const elapsed = el("span");
  const remaining = el("span");

  const release = () => {
    dragging = false;
    paintPanel(Date.now());
  };
  line.addEventListener("input", () => {
    dragging = true;
    paintPanel(Date.now());
  });
  // Once, when the finger leaves.
  line.addEventListener("change", () => {
    dragging = false;
    calls.video("seek", Number(line.value));
  });
  // A finger that comes back where it started changes nothing.
  for (const type of ["pointerup", "pointercancel", "blur"]) line.addEventListener(type, () => setTimeout(release));

  const skip = (seconds, name) => button("skip", { "aria-label": name, onclick: () => calls.video("skip", seconds) }, `${seconds > 0 ? "+" : "−"}${Math.abs(seconds)}`);
  const previous = round("previous", text.previous, () => calls.video("previous"));
  const next = round("next", text.next, () => calls.video("next"));
  const play = round("pause", text.pause, playPause);
  play.classList.add("main");

  const list = (name, order) => {
    const select = el("select", { onchange: ({ target }) => calls.video(order, Number(target.value)) });
    return { select, node: el("label", { class: "choice" }, name, select) };
  };
  const audio = list(text.audio, "audio");
  const subtitle = list(text.subtitles, "subtitle");
  const speed = list(text.speed, "speed");

  const place = (name, picture, label) =>
    button("link", { onclick: () => calls.arrange(name, current.app) }, icon(picture), label);
  const fill = place("fill", "fill", words.tv.fill);
  const corner = place("corner", "corner", words.tv.corner);
  const close = place("close", "close", words.tv.stop);

  const more = button("link", { onclick: () => calls.show({ kind: "now" }) }, icon("watch"), words.tv.allOpen);

  const node = el("div", { class: "page playback", "data-at": "video" },
    el("header", {}, el("div", { class: "facts" }, title, state), round("close", words.tv.close, () => calls.hide())),
    el("div", { class: "timeline" }, target, line, el("div", { class: "times", "aria-hidden": "true" }, elapsed, remaining)),
    el("div", { class: "transport" }, previous, skip(-10, text.back10), play, skip(10, text.forward10), next),
    button("link more", { "aria-label": text.forward30, onclick: () => calls.video("skip", 30) }, "+30 s"),
    audio.node, subtitle.node, speed.node,
    el("div", { class: "places" }, fill, corner, close), more);
  return { node, title, state, target, line, elapsed, remaining, previous, next, play, audio, subtitle, speed, fill, corner, more };
}

/** Replaces the choices only when they change: an open list would close. */
function options({ select, node }, choices, chosen) {
  const drawn = JSON.stringify(choices);
  if (select.dataset.drawn !== drawn) {
    select.replaceChildren(...choices.map(([value, name]) => el("option", { value }, name)));
    select.dataset.drawn = drawn;
  }
  if (select.value !== String(chosen)) select.value = String(chosen);
  node.hidden = choices.length === 0;
}

function paintPanel(now) {
  if (!panel) return;
  const { line, target } = panel;
  const { duration } = current;
  write(panel.title, current.title);
  write(panel.state, current.loading ? words.tv.loading : current.paused ? text.paused : "");
  mark(line, "max", String(Math.floor(duration)));
  line.disabled = !(duration > 0);
  if (!dragging) line.value = String(Math.floor(positionOf(current, now)));
  const position = dragging ? Number(line.value) : positionOf(current, now);
  const said = duration > 0 ? text.at(time(position), time(duration)) : time(position);
  mark(line, "aria-valuetext", said);
  line.style.setProperty("--share", `${duration > 0 ? (position / duration) * 100 : 0}%`);
  write(target, time(position));
  target.classList.toggle("shown", dragging);
  write(panel.elapsed, time(position));
  write(panel.remaining, duration > 0 ? `−${time(duration - position)}` : "");
  panel.previous.disabled = !current.previous;
  panel.next.disabled = !current.next;
  playing(panel.play);
  const audios = trackNames(current.audios ?? []);
  options(panel.audio, audios, current.audio);
  const subtitles = current.subtitles ?? [];
  options(panel.subtitle, subtitles.length ? [[0, text.none], ...trackNames(subtitles)] : [], current.subtitle);
  options(panel.speed, speeds.map((speed) => [speed, speedName(speed)]), current.speed);
  const mode = openApps.find(({ id }) => id === current.app)?.mode;
  panel.fill.hidden = !mode || mode === "main";
  panel.corner.hidden = !mode || mode === "corner";
  panel.more.hidden = openApps.length < 2;
}

export function videoSheet(_, state, act) {
  [current, calls, openApps] = [state.video, act, state.tv?.open ?? []];
  panel ??= buildPanel();
  paintPanel(Date.now());
  return panel.node;
}

// --- Time goes by

function stop() {
  clearInterval(timer);
  timer = undefined;
}

/** Keeps the card and the sheet going while a video is open and the page shows. */
export function run(video) {
  current = video;
  if (!video || document.hidden) return stop();
  timer ??= setInterval(() => {
    if (document.hidden) return stop();
    const now = Date.now();
    if (card?.node.isConnected) paintCard(now);
    if (panel?.node.isConnected) paintPanel(now);
  }, tick);
}
