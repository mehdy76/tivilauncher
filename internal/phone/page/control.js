// All that the TV can do besides playing: the sound, the rest of the PC, the radio, the
// news, the web, the assistant, the connections and the settings. The page "control" leads
// to the others. The names of the settings come from the TV, which words them itself.

import { el, icon } from "./dom.js";
import { ago } from "./format.js";
import { button, chips, heading, logo, message, openName, picture, round, row, tile } from "./screens.js";
import { chosen } from "./look.js";
import { carLine } from "./car.js";
import { language, words } from "./words.js";

const text = words.tv;
const { control: say } = text;

/** What each of these pages asks the PC for. */
export const looks = { control: "commands", radio: "radio", news: "news", web: "web", assistant: "assistant", wifi: "wifi", bluetooth: "bluetooth", settings: "settings", apps: "settings" };

// --- What they are made of

export const page = (name, ...children) => el("div", { class: "page", "data-at": name }, children.flat(2).filter(Boolean));
export const list = (...lines) => el("ul", { class: "list files" }, lines.flat().filter(Boolean));
export const section = (title, ...lines) => {
  const shown = lines.flat().filter(Boolean);
  return shown.length > 0 && el("section", { "data-at": title }, el("h2", {}, title), list(shown));
};
const facts = (name, details) => el("span", { class: "facts" }, el("b", {}, name), details && el("small", {}, details));
/** A line that does one thing. sign is a picture, more what comes after it. */
export function line(at, sign, name, details, onclick, { more, disabled, onward } = {}) {
  return el("li", { "data-at": at }, button("line", { onclick, disabled }, typeof sign === "string" ? icon(sign) : sign, facts(name, details), onward && el("span", { class: "onward" }, icon("arrow"))), more);
}
export function toggle(at, name, details, on, change, disabled) {
  return el("li", { "data-at": at }, el("button", { type: "button", class: "line", role: "switch", "aria-checked": String(on), disabled, onclick: () => change(!on) }, facts(name, details), el("span", { class: "knob" })));
}
/** A line to write in, which empties once sent. What send answers false to comes back. */
export const writing = (id, label, sign, send, attributes = {}) =>
  el("form", {
    class: "search", "data-at": id,
    onsubmit: (event) => {
      event.preventDefault();
      const input = event.target.querySelector("input");
      // A password may begin or end with a space.
      const value = attributes.type === "password" ? input.value : input.value.trim();
      if (!value) return input.focus();
      input.blur();
      input.value = "";
      void Promise.resolve(send(value)).then((done) => {
        if (done === false && !input.value) input.value = value;
      });
    },
  },
  el("input", { id, autocomplete: "off", maxlength: 300, enterkeyhint: "send", placeholder: label, "aria-label": label, ...attributes }),
  el("button", { type: "submit", class: "small", "aria-label": words.sendOrder }, icon(sign)));

/** Until the PC has answered, or when it does not. */
const waiting = (state, name, act) => (state.lost === name ? button("message", { onclick: act.again }, text.failed) : message(text.loading));

// --- The sound. The slider is built once and never leaves the page while it shows: a
// finger that holds it would lose it.

let sound;
function level(act) {
  if (sound) return sound;
  const line = el("input", { type: "range", min: 0, max: 100, step: 1, "aria-label": say.volume });
  const mute = button("round", { onclick: () => act.mute() }, icon("speaker"));
  const value = el("output", { "aria-hidden": "true" });
  let dragging = false;
  const paint = () => {
    line.style.setProperty("--share", `${line.value}%`);
    line.setAttribute("aria-valuetext", text.percent(Number(line.value)));
    value.textContent = text.percent(Number(line.value));
  };
  line.addEventListener("input", () => {
    dragging = true;
    paint();
    act.volume(Number(line.value));
  });
  for (const type of ["change", "pointerup", "pointercancel", "blur"]) line.addEventListener(type, () => (dragging = false));
  sound = {
    node: el("div", { class: "level", "data-at": "level" }, mute, line, value),
    show({ volume, muted }) {
      if (!dragging) line.value = String(Math.max(0, volume));
      line.disabled = volume < 0;
      mute.disabled = volume < 0;
      mute.setAttribute("aria-pressed", String(muted));
      mute.setAttribute("aria-label", muted ? say.unmute : words.mute);
      mute.querySelector("use").setAttribute("href", muted ? "#i-mute" : "#i-speaker");
      paint();
    },
  };
  return sound;
}

function deck({ tv, video, seen }, act) {
  const main = tv?.open.find(({ mode }) => mode === "main") ?? (tv?.radio ? null : tv?.open[0]);
  // What waits behind the home screen is not commanded from here: its sheet brings it back.
  const plays = main?.mode === "main" || Boolean(main?.music);
  const name = main ? openName(main) : tv?.radio;
  const told = level(act);
  told.show(seen.commands ?? { volume: -1, muted: false });
  return el("section", { class: "deck", "data-at": "deck" },
    // A video of the PC has its own card, with more.
    name && !video && el("div", { class: "playing-now", "data-at": "playing-now" },
      main ? button("facts", { onclick: () => act.show({ kind: "now" }) }, el("b", {}, name), el("small", {}, text.states[main.mode])) : el("div", { class: "facts" }, el("b", {}, name), el("small", {}, say.radio)),
      plays && round("previous", say.previous, () => act.playback("previous")),
      (plays || !main) && button("round main", { "aria-label": main ? say.toggle : say.stopRadio, onclick: () => (main ? act.playback("toggle") : act.radio("stop")) }, icon(main ? "playpause" : "stop")),
      plays && round("next", say.next, () => act.playback("next"))),
    told.node.isConnected ? el("div", { "data-at": "level", "data-own": true }) : told.node);
}

// --- The page that leads to the others

const sleeping = ({ tv }) => (tv?.sleep > 0 ? say.sleepIn(tv.sleep) : "");

export function controls(state, act) {
  const { tv, mode } = state;
  const go = (view, sign, name, details) => line(view, sign, name, details, () => act.go(view), { onward: true });
  // The other layouts have them already.
  const bare = ["simple", "swipe", "mouse"].includes(mode);
  const { seerr, qbittorrent } = tv?.modules ?? {};
  const warned = tv?.warning && el("section", { class: "deck", role: "alert", "data-at": "warning" }, el("p", {}, say.soon), button("cap wide", { onclick: () => act.stayOn() }, say.stayOn));
  return page("control",
    el("header", {}, act.backButton(), el("h1", {}, say.title), round("power", say.power, () => act.show({ kind: "power" }))),
    warned,
    deck(state, act),
    tv && row(text.applications, tv.apps.map((app) => button("app", { "--hue": app.hue, "data-at": app.id, "aria-label": text.openApp(app.name), onclick: () => act.open(app.id) }, logo(app), app.name))),
    section(say.onTV,
      bare && go("watch", "watch", text.watch, say.watchNote),
      bare && tv?.twitch.status === "ready" && go("twitch", icon("twitch", "logo"), "Twitch", tv.twitch.items?.length ? `${tv.twitch.items.length} · ${text.live}` : ""),
      go("games", icon("games", "logo"), text.games.title, text.games.text),
      go("car", icon("tesla", "logo"), text.car.title, carLine(tv)),
      go("radio", icon("radio", "logo"), say.radio, tv?.radio),
      go("news", icon("news", "logo"), say.news, ""),
      go("web", icon("browser", "logo"), say.web, say.webNote),
      go("assistant", icon("assistant", "logo"), say.assistant, say.assistantNote),
      bare && seerr?.status === "ready" && go("ask", "ask", text.ask, say.askNote),
      bare && qbittorrent?.status === "ready" && go("downloads", "down", text.downloads, ""),
      go("files", "folder", text.files.ofPC, "")),
    section(say.thePC,
      line("power", "power", say.power, sleeping(state) || say.powerNote, () => act.show({ kind: "power" }), { onward: true }),
      go("settings", "control", say.settings, say.settingsNote),
      go("apps", "layout", say.apps, say.appsNote),
      go("bluetooth", "bluetooth", "Bluetooth", ""),
      go("wifi", "wifi", say.network, ""),
      go("pc", "pc", say.load, "")),
    section(say.thisPhone, line("phone", "remote", words.choose, `${text.modes[mode][0]} · ${chosen() ? text.looks.names[chosen()] : text.looks.asTV}`, act.choose, { onward: true })));
}

// --- Rest: the sleep timer, and what stops the PC

const timers = [15, 30, 45, 60, 90];
const rests = [["screenoff", "tv-off"], ["black", "tv"], ["closeapps", "close"], ["sleep", "moon"], ["restart", "retry"], ["shutdown", "power"]];

export function powerSheet(_, state, act) {
  const minutes = state.tv?.sleep ?? 0;
  return page("power", top(say.power, act),
    el("section", {}, el("h2", {}, say.timer), el("p", { class: "summary" }, minutes > 0 ? say.timerLeft(minutes) : say.timerText),
      chips([...timers.map((n) => [n, text.minutes(n)]), ...(minutes > 0 ? [[0, say.timerOff]] : [])], -1, (n) => act.timer(n))),
    list(rests.map(([id, sign]) => line(id, sign, say.rest[id][0], say.rest[id][1], () => act.rest(id)))));
}

const top = (title, act) => el("header", {}, el("h1", {}, title), round("close", text.close, act.hide));

/** Asked before what cannot be taken back from here. */
export const sureSheet = ({ title, text: why, yes, sign = "check", back, done }, _, act) => page("sure", top(title, act), why && el("p", {}, why),
  button("cap wide", { onclick: () => (back ? act.show(back) : act.hide()) }, text.files.cancel),
  button("link danger", { onclick: done }, icon(sign), yes));

// --- The radio

export function tuning(state, act) {
  const radio = state.seen.radio;
  if (!radio) return page("radio", heading(say.radio, act, act.backButton()), waiting(state, "radio", act));
  const station = (one) => {
    const on = one.id === radio.playing;
    return line(one.id, on ? "stop" : "play", one.name, on ? el("span", {}, el("span", { class: "live" }), say.playing) : "", () => act.radio(on ? "stop" : "play", one.id), {
      more: button("round star", { "aria-pressed": String(one.favourite), "aria-label": `${say.favourite} : ${one.name}`, onclick: () => act.radio(one.favourite ? "unkeep" : "keep", one.id) }, icon("star")),
    });
  };
  const kept = radio.stations.filter(({ favourite }) => favourite);
  return page("radio", heading(say.radio, act, act.backButton()),
    section(say.favourites, kept.map(station)),
    section(kept.length ? say.others : say.stations, radio.stations.filter(({ favourite }) => !favourite).map(station)));
}

// --- The news

export function reading(state, act) {
  const { news } = state.seen;
  const head = heading(say.news, act, act.backButton());
  if (!news) return page("news", head, waiting(state, "news", act));
  const articles = news.articles ?? [];
  const topics = [...new Set(articles.map(({ topic }) => topic))];
  const topic = topics.includes(state.topic) ? state.topic : "";
  const problem = { offline: say.newsOffline, empty: say.newsEmpty, loading: articles.length ? "" : text.loading }[news.status];
  return page("news", head,
    topics.length > 1 && chips([["", text.all], ...topics.map((id) => [id, say.topics[id] ?? id])], topic, (id) => act.set({ topic: id })),
    problem && message(problem),
    el("ul", { class: "list articles" }, articles.filter((one) => !topic || one.topic === topic).slice(0, 80).map((one) =>
      el("li", { "data-at": one.id }, button("line", { onclick: () => act.show({ kind: "article", article: one }) },
        el("span", { class: "facts" }, el("b", {}, one.title), el("small", {}, [one.name, ago(one.published)].filter(Boolean).join(" · "))))))),
    el("div", { class: "links" },
      button("link", { onclick: () => act.news("refresh") }, icon("retry"), say.refresh),
      button("link", { onclick: () => act.show({ kind: "sources" }) }, icon("control"), say.sources)));
}

export const articleSheet = ({ article }, _, act) => page("article", top(article.title, act),
  el("p", { class: "summary" }, [article.name, ago(article.published)].filter(Boolean).join(" · ")),
  el("p", {}, article.summary || say.noSummary),
  button("cap wide", { onclick: () => act.read(article.id) }, icon("tv"), say.readOnTV),
  /^https?:/.test(article.url) && el("a", { class: "link", href: article.url, target: "_blank", rel: "noreferrer noopener" }, icon("remote"), say.readHere));

export function sourcesSheet(sheet, state, act) {
  const feeds = state.seen.news?.feeds ?? [];
  const topics = [...new Set(feeds.map(({ topic }) => topic))];
  return page("sources", top(say.sources, act),
    writing("feed", say.addSource, "plus", (value) => act.addFeed(sheet, value), { inputmode: "url", autocapitalize: "none" }),
    sheet.busy && message(text.loading),
    sheet.problem && el("p", { class: "message wrong", role: "alert" }, sheet.problem),
    ...topics.map((topic) => section(say.topics[topic] ?? topic, feeds.filter((one) => one.topic === topic).map((one) => {
      const node = toggle(one.id, one.name, "", one.enabled, (on) => act.feed(one, on));
      if (one.custom) node.append(round("trash", `${say.remove} : ${one.name}`, () => act.sure({ title: say.removeAsk(one.name), yes: say.remove, sign: "trash", back: sheet, done: () => act.feed(one, null, sheet) })));
      return node;
    }))));
}

// --- The web, in the browser of the TV

const hostOf = (address) => {
  try {
    return new URL(address).hostname.replace(/^www\./, "");
  } catch {
    return address;
  }
};

export function surfing(state, act) {
  const { web } = state.seen;
  const site = (kept) => (one) => line(`${kept}${one.url}`, one.image ? el("img", { class: "logo", src: one.image, alt: "" }) : "web", one.name || hostOf(one.url), hostOf(one.url), () => act.web("open", { text: one.url }), {
    more: round("more", `${text.files.options} : ${one.name || hostOf(one.url)}`, () => act.show({ kind: "site", site: one, kept })),
  });
  return page("web", heading(say.web, act, act.backButton()),
    writing("address", say.address, "send", (value) => act.web("open", { text: value }), { autocapitalize: "none" }),
    el("p", { class: "summary" }, say.webHelp),
    ...(web ? [section(say.favourites, (web.sites ?? []).map(site(true))), section(say.recent, (web.recent ?? []).slice(0, 20).map(site(false)))] : [waiting(state, "web", act)]));
}

export function siteSheet({ site, kept }, state, act) {
  const name = site.name || hostOf(site.url);
  const known = kept || state.seen.web?.sites?.some(({ url }) => url === site.url);
  const then = (method, argument = {}) => () => act.web(method, { text: site.url, ...argument }).then(act.hide);
  return page("site", top(name, act), el("p", { class: "summary name-of" }, site.url),
    button("cap wide", { onclick: then("open") }, icon("tv"), text.openOnTV),
    list(
      !known && line("keep", "star", say.keep, "", then("keep", { kind: name })),
      known && line("pin", "home", site.pinned ? say.unpin : say.pin, "", then(site.pinned ? "unpin" : "pin")),
      line("forget", "trash", kept ? say.unkeep : say.forgetPage, "", then("forget"))));
}

// --- The assistant

export function talking(state, act) {
  const talk = state.seen.assistant;
  const head = heading(say.assistant, act, act.backButton());
  if (!talk) return page("assistant", head, waiting(state, "assistant", act));
  const play = ({ source, id }) => ({ source, id, kind: source === "twitch" ? "channel" : undefined });
  const turns = [...talk.turns].slice(-6).reverse();
  return page("assistant", head,
    writing("question", say.question, "send", act.ask, { disabled: talk.busy }),
    turns.length === 0 && el("p", { class: "summary" }, say.examples),
    talk.busy && el("div", { class: "links" }, message(say.thinking), button("link", { onclick: () => act.stopAnswer() }, icon("stop"), say.stopAnswer)),
    talk.code && talk.code !== "ready" && el("p", { class: "message wrong", role: "alert" }, say.problems[talk.code] ?? say.problems.failed),
    talk.choices?.length > 0 && row(say.choices, talk.choices.map((one) => tile({ at: one.id, image: one.image, title: one.title, details: one.by, live: one.live && text.live, onclick: () => act.play(play(one)) }))),
    ...turns.map((turn, i) => el("article", { class: "turn", "data-at": `turn${talk.turns.length - i}` }, el("h2", {}, turn.question), turn.answer && el("p", {}, turn.answer))),
    turns.length > 0 && el("p", { class: "summary" }, say.mayBeWrong));
}

// --- The Bluetooth and the Wi-Fi of the PC

const radioState = ({ status }) => say.hardware[status] ?? "";
const failure = (state) => state.linkProblem && el("p", { class: "message wrong", role: "alert" }, say.answers[state.linkProblem] ?? say.answers.failed);

export function pairing(state, act) {
  const bluetooth = state.seen.bluetooth;
  const head = heading("Bluetooth", act, act.backButton());
  if (!bluetooth) return page("bluetooth", head, waiting(state, "bluetooth", act));
  const { status, devices, found, searching, pairing } = bluetooth;
  const on = status === "on";
  const parts = [failure(state)];
  if (on || status === "off") {
    parts.push(list(toggle("switch", say.bluetoothOf, radioState(bluetooth), on, (next) =>
      next ? act.connect("bluetooth-on") : act.sure({ title: say.cutBluetooth, text: say.cutBluetoothText, yes: say.cut, sign: "bluetooth", done: () => act.connect("bluetooth-off") }), state.linking)));
  } else parts.push(message(radioState(bluetooth) || text.loading));
  if (on) {
    if (pairing?.id) parts.push(answering(pairing, act));
    parts.push(
      section(say.paired, (devices ?? []).map((one) => el("li", { "data-at": one.id }, el("span", { class: "line" }, icon("bluetooth"), facts(one.name, one.connected ? say.connected : say.notConnected)),
        round("trash", `${say.forget} : ${one.name}`, () => act.sure({ title: say.forgetAsk(one.name), text: say.forgetDeviceText, yes: say.forget, sign: "trash", done: () => act.connect("forget-bluetooth", { id: one.id }) }))))),
      section(say.around, (found ?? []).map((one) => line(one.id, "plus", one.name, "", () => act.connect("pair", { id: one.id }), { disabled: state.linking }))),
      el("p", { class: "summary" }, say.searchHelp),
      button("cap wide", { disabled: searching || Boolean(pairing?.id), onclick: () => act.connect("search") }, icon("search"), searching ? say.searching : say.search));
  }
  return page("bluetooth", head, parts);
}

/** What a device asks for before it is added. */
function answering({ name, ask, code }, act) {
  const cancel = button("link", { onclick: () => act.connect("refuse") }, text.files.cancel);
  const body = ask === "match" ? [el("p", {}, code ? say.match(code) : say.matchPlain), button("cap wide", { onclick: () => act.connect("answer") }, icon("check"), say.pair)]
    : ask === "show" ? [el("p", {}, say.typeThere), el("strong", { class: "code" }, code)]
    : ask === "enter" ? [el("p", {}, say.typeHere), writing("pin", say.code, "check", (value) => act.connect("answer", { text: value }), { inputmode: "numeric" })]
    : [message(text.loading)];
  return el("section", { class: "deck", "data-at": "pairing", role: "status" }, el("h2", {}, say.pairing(name)), body, cancel);
}

export function wireless(state, act) {
  const known = state.seen.wifi;
  const head = heading(say.network, act, act.backButton());
  if (!known) return page("wifi", head, waiting(state, "wifi", act));
  const { wifi, ethernet } = known;
  const on = wifi.status === "on";
  const networks = wifi.networks ?? [];
  const signal = (one) => say.signals[Math.min(3, Math.floor(one.signal / 25))];
  const network = (one) => line(one.id, "wifi", one.name || say.unnamed, one.id === wifi.joining ? say.joining : [one.connected && say.connected, one.inReach ? signal(one) : say.outOfReach, one.known && !one.connected && say.known].filter(Boolean).join(" · "),
    () => act.show({ kind: "network", id: one.id }), { onward: true });
  return page("wifi", head, failure(state),
    section("Ethernet", (ethernet ?? []).map((card) => el("li", { "data-at": card.name }, el("span", { class: "line" }, icon("cable"), facts(card.name, [card.plugged ? say.plugged : say.unplugged, card.address].filter(Boolean).join(" · ")))))),
    el("section", { "data-at": "wifi" }, el("h2", {}, "Wi-Fi"),
      on || wifi.status === "off"
        ? list(toggle("switch", say.wifiOf, radioState(wifi), on, (next) => next ? act.connect("wifi-on") : act.sure({ title: say.cutWiFi, text: say.cutWiFiText, yes: say.cut, sign: "wifi", done: () => act.connect("wifi-off") }), state.linking))
        : message(radioState(wifi) || text.loading)),
    on && wifi.hidden && el("p", { class: "summary" }, say.hiddenNetworks),
    on && section(say.used, networks.filter(({ connected }) => connected).map(network)),
    on && section(say.inReach, networks.filter((one) => !one.connected && one.inReach).map(network)),
    on && section(say.saved, networks.filter((one) => !one.connected && !one.inReach).map(network)));
}

export function networkSheet(sheet, state, act) {
  const one = state.seen.wifi?.wifi.networks?.find(({ id }) => id === sheet.id);
  if (!one) return page("network", top(say.network, act), message(say.outOfReach));
  const join = (password = "") => act.connect("join", { id: one.id, text: password }, sheet);
  const asks = one.security === "key" && (!one.known || sheet.problem === "password");
  const forget = () => act.sure({ title: say.forgetAsk(one.name), text: say.forgetNetworkText, yes: say.forget, sign: "trash", back: sheet, done: () => act.connect("forget-wifi", { id: one.id }, sheet) });
  return page("network", top(one.name || say.unnamed, act),
    sheet.problem && el("p", { class: "message wrong", role: "alert" }, say.answers[sheet.problem] ?? say.answers.failed),
    sheet.busy ? message(say.joining)
      : one.connected ? button("link", { onclick: () => act.sure({ title: say.leaveAsk, text: say.cutWiFiText, yes: say.leave, sign: "wifi", back: sheet, done: () => act.connect("leave", {}, sheet) }) }, icon("close"), say.leave)
      : one.security === "other" ? message(say.notFromHere)
      : !one.inReach ? message(say.outOfReach)
      : asks ? [el("p", { class: "summary" }, say.joinText), writing("password", say.password, "check", join, { type: "password", minlength: 8, maxlength: 64, autocapitalize: "none" })]
      : [el("p", { class: "summary" }, one.security === "open" ? say.openText : say.joinText), button("cap wide", { onclick: () => join() }, icon("wifi"), say.join)],
    one.known && button("link danger", { onclick: forget }, icon("trash"), say.forget));
}

// --- The settings of the TV, as it names them

const isSwitch = ({ values }) => values.map(({ id }) => id).join() === "false,true";
const offOf = ({ value }) => value.split(",").filter(Boolean);
const optionOf = (state, id) => state.seen.settings?.pages.flatMap(({ options }) => options).find((one) => one.id === id);
const valueOf = (option) => (option.many ? say.shownOf(option.values.filter(({ id }) => !offOf(option).includes(id)).length, option.values.length) : option.values.find(({ id }) => id === option.value)?.name ?? option.value);

function setting(option, act) {
  if (option.screen) return line(option.id, "tv", option.name, option.state || say.onTheTV, () => act.showOnTV(option.screen), { onward: true });
  if (isSwitch(option)) return toggle(option.id, option.name, option.help, option.value === "true", (on) => act.option(option, String(on)));
  return line(option.id, el("span", { class: "none" }), option.name, valueOf(option), () => act.show({ kind: "option", id: option.id }), { onward: true });
}

export function setup(state, act) {
  const known = state.seen.settings;
  const at = known?.pages.find(({ id }) => id === state.settingsPage);
  const back = at ? round("back", text.back, () => act.set({ settingsPage: "" })) : act.backButton();
  const head = heading(at?.name ?? say.settings, act, back);
  if (!known) return page("settings", head, waiting(state, "settings", act));
  const unsaved = known.unsaved && el("p", { class: "message wrong" }, say.unsaved);
  const onTV = button("link", { onclick: () => act.showOnTV("settings") }, icon("tv"), say.openSettings);
  if (!at) {
    return page("settings", head, unsaved, known.pages.length === 0 && message(say.noSettings),
      list(known.pages.map(({ id, name, options }) => line(id, el("span", { class: "none" }), name, options.slice(0, 3).map((one) => one.name).join(", "), () => act.set({ settingsPage: id }), { onward: true }))),
      el("p", { class: "summary" }, say.keptOnTV), onTV);
  }
  const groups = [];
  for (const option of at.options) {
    if (groups.at(-1)?.name !== option.group) groups.push({ name: option.group, options: [] });
    groups.at(-1).options.push(option);
  }
  return page(`settings ${at.id}`, head, unsaved,
    at.id === "about" && updating(known.update, act),
    ...groups.map(({ name, options }) => { const lines = options.map((one) => setting(one, act)); return name ? section(name, lines) : list(lines); }),
    at.id === "cast" && button("link danger", { onclick: () => act.sure({ title: say.forgetCast, text: say.forgetCastText, yes: say.forget, sign: "trash", done: () => act.forgetCast() }) }, icon("trash"), say.forgetCastDo));
}

function updating({ status, current, available }, act) {
  const ready = status === "ready" || status === "failed";
  const can = ready || status === "current" || status === "offline";
  return el("section", { class: "deck", "data-at": "update" }, el("h2", {}, `TiviLauncher ${current ?? ""}`),
    el("p", { class: "summary", role: "status" }, say.update[status]?.(available) ?? ""),
    can && button("cap wide", { onclick: () => (ready ? act.sure({ title: say.installAsk(available), text: say.installText, yes: say.install, sign: "down", done: () => act.update() }) : act.update()) }, ready ? say.install : say.check));
}

export function optionSheet({ id }, state, act) {
  const option = optionOf(state, id);
  if (!option) return page("option", top(say.settings, act), message(text.loading));
  const off = offOf(option);
  return page(`option ${id}`, top(option.name, act), option.help && el("p", { class: "summary" }, option.help),
    option.many
      ? list(option.values.map((one) => toggle(one.id, one.name, one.note, !off.includes(one.id), (on) => act.option(option, (on ? off.filter((name) => name !== one.id) : [...off, one.id]).join(",")))))
      : el("ul", { class: "list files" }, option.values.map((one) => el("li", { "data-at": one.id }, button("line", { "aria-pressed": String(one.id === option.value), onclick: () => act.option(option, one.id) }, facts(one.name, one.note), one.id === option.value && icon("check"))))));
}

// --- The applications of the home screen

export function arranging(state, act) {
  const { tv, seen } = state;
  const head = heading(say.apps, act, act.backButton());
  if (!tv || !seen.settings) return page("apps", head, waiting(state, "settings", act));
  const ids = tv.apps.map(({ id }) => id);
  const moved = (at, to) => {
    const next = [...ids];
    next.splice(to, 0, ...next.splice(at, 1));
    return next;
  };
  const hidden = (seen.settings.apps ?? []).filter((app) => app.hidden && app.installed);
  return page("apps", head, el("p", { class: "summary" }, say.appsHelp),
    section(say.shownApps, tv.apps.map((app, i) => el("li", { "data-at": app.id }, el("span", { class: "line" }, logo(app), facts(app.name)),
      button("round", { "aria-label": `${say.up} : ${app.name}`, disabled: i === 0, onclick: () => act.sortApps(moved(i, i - 1)) }, icon("arrow")),
      button("round down", { "aria-label": `${say.down} : ${app.name}`, disabled: i === ids.length - 1, onclick: () => act.sortApps(moved(i, i + 1)) }, icon("arrow")),
      button("round", { "aria-label": `${say.hide} : ${app.name}`, disabled: ids.length < 2, onclick: () => act.hideApp(app.id, true) }, icon("hide"))))),
    section(say.hiddenApps, hidden.map((app) => line(app.id, "plus", app.name, "", () => act.hideApp(app.id, false)))));
}

// --- A channel of YouTube

export function tubeSheet({ channel, videos, failed }, _, act) {
  return page(`tube ${channel.id}`, el("header", {}, picture(channel.image, "avatar"), el("h1", {}, channel.name), round("close", text.close, act.hide)),
    failed ? button("message", { onclick: () => act.tube(channel) }, text.failed) : !videos ? message(text.loading) : videos.length === 0 ? message(text.noVideo)
      : el("div", { class: "grid streams" }, videos.map((one) => tile({ at: one.id, image: one.image, title: one.title, details: [one.live ? text.live : "", ago(one.published)].filter(Boolean).join(" · "), onclick: () => act.play({ source: "youtube", id: one.id }) }))));
}

// --- What a finger does

const wait = (ms) => new Promise((done) => setTimeout(done, ms));
/** After the volume is changed here, what the PC says is ignored for that long. */
const settling = 1500;

export function controlling({ state, draw, json, carryOut, note, act, follow }) {
  let wanted; // the latest volume, sent one at a time
  let sending = false;
  let touched = 0;
  const changed = new Map(); // settings, until the TV tells their new value
  const failed = () => note(text.notDone, true);
  const seen = (name, answer) => (state.seen[name] = answer);

  return {
    /** What the PC answers to a look, but not over what a finger is changing. */
    seen(name, answer) {
      if (name === "commands" && Date.now() - touched < settling) return;
      if (name === "settings") {
        for (const { options } of answer.pages) {
          for (const option of options) {
            const kept = changed.get(option.id);
            if (!kept) continue;
            if (option.value === kept.value || Date.now() > kept.until) changed.delete(option.id);
            else option.value = kept.value;
          }
        }
      }
      seen(name, answer);
    },

    async volume(value) {
      touched = Date.now();
      wanted = value;
      state.seen.commands = { volume: value, muted: value > 0 ? false : Boolean(state.seen.commands?.muted) };
      if (sending) return;
      sending = true;
      try {
        while (wanted !== undefined) {
          const now = wanted;
          wanted = undefined;
          await json("volume", { value: now });
        }
      } catch {
        wanted = undefined;
        failed();
      }
      sending = false;
      draw();
    },
    async mute() {
      touched = Date.now();
      if (state.seen.commands) state.seen.commands.muted = !state.seen.commands.muted;
      draw();
      if (!(await carryOut("volume", { method: "mute" }))) touched = 0;
    },
    async playback(method) {
      try {
        if (!(await json("control", { method })).done) note(say.nothingPlays, true);
        follow();
      } catch {
        failed();
      }
    },

    sure: (sheet) => act.show({ kind: "sure", ...sheet, done: () => {
      sheet.back ? act.show(sheet.back) : act.hide();
      sheet.done();
    } }),
    timer: (value) => carryOut("timer", { value }, value > 0 ? say.timerSet(value) : say.timerGone),
    async stayOn() {
      // The first only closes what the TV shows about it.
      if (await carryOut("timer", { method: "later" })) await act.timer(0);
    },
    async rest(id) {
      const ask = say.rest[id][2];
      const run = async () => {
        if (await carryOut("power", { method: id }, say.rest[id][3])) act.hide();
      };
      if (!ask) return run();
      act.sure({ title: ask, text: id === "sleep" ? say.sleepText : say.stopText, yes: say.rest[id][0], sign: "power", done: run });
    },

    radio: (method, id) => carryOut("radio", { method, id }),
    async news(method, id) {
      if (await carryOut("news", { method, id })) await wait(1200);
      state.newsAt = 0;
      follow();
    },
    async read(id) {
      if (await carryOut("news", { method: "read", id }, text.started)) act.hide();
    },
    async feed(one, on) {
      if (on === null) state.seen.news.feeds = state.seen.news.feeds.filter((feed) => feed !== one);
      else one.enabled = on;
      draw();
      await act.news(on === null ? "remove" : on ? "on" : "off", one.id);
    },
    async addFeed(sheet, value) {
      act.change(sheet, { busy: true, problem: "" });
      try {
        const answer = await json("news", { method: "add", text: value });
        act.change(sheet, { busy: false, problem: answer ? (say.feedAnswers[answer] ?? text.notDone) : "" });
        if (!answer) note(say.feedAdded);
        state.newsAt = 0;
        follow();
        return !answer;
      } catch {
        act.change(sheet, { busy: false, problem: text.notDone });
        return false;
      }
    },
    web: (method, argument) => carryOut("web", { method, ...argument }, method === "open" ? text.started : ""),
    async ask(value) {
      const now = new Date();
      try {
        const { asked } = await json("ask", { text: value, date: now.toLocaleDateString(language, { dateStyle: "full" }), time: now.toLocaleTimeString(language, { hour: "2-digit", minute: "2-digit" }) });
        if (!asked) note(say.obeyed);
        follow();
        return true;
      } catch {
        failed();
        return false;
      }
    },
    stopAnswer: () => carryOut("ask", { method: "stop" }),

    /** Changes a connection. The sheet, if any, tells how it went. */
    async connect(method, argument = {}, sheet) {
      const answers = method === "answer" || method === "refuse"; // while another change waits for it
      if (!answers) state.linking = true;
      state.linkProblem = "";
      if (sheet) act.change(sheet, { busy: true, problem: "" });
      else draw();
      follow();
      let problem;
      try {
        problem = await json("connection", { method, ...argument });
      } catch {
        problem = "failed";
      }
      if (!answers) state.linking = false;
      if (sheet) act.change(sheet, { busy: false, problem });
      else if (problem !== "cancelled") state.linkProblem = problem;
      if (sheet && !problem && state.sheet === sheet) act.hide();
      draw();
      follow();
    },

    async option(option, value) {
      const before = option.value;
      option.value = value;
      changed.set(option.id, { value, until: Date.now() + 4000 });
      draw();
      if (await carryOut("option", { id: option.id, text: value })) return;
      changed.delete(option.id);
      option.value = before;
      draw();
    },
    sortApps(ids) {
      state.tv.apps = ids.map((id) => state.tv.apps.find((app) => app.id === id));
      draw();
      return carryOut("app", { method: "sort", ids });
    },
    hideApp: (id, hidden) => carryOut("app", { method: hidden ? "hide" : "show", id }),
    showOnTV: (id) => carryOut("show", { id }, say.lookAtTV),
    update: () => carryOut("update", {}),
    forgetCast: () => carryOut("cast", { method: "forget" }, say.done),
    place: (id) => carryOut("place", { id }),
    undo: () => carryOut("undo", {}),

    async tube(channel) {
      const sheet = { kind: "tube", channel, videos: null, failed: false };
      act.show(sheet);
      try {
        act.change(sheet, { videos: (await json("youtube", { id: channel.id })) ?? [] });
      } catch {
        act.change(sheet, { failed: true });
      }
    },
    async everywhere() {
      const { found } = state;
      Object.assign(found, { wide: "busy" });
      draw();
      try {
        found.answer.youtube = (await json("search", { text: found.words, kind: "youtube" })).youtube ?? [];
        found.wide = "done";
      } catch {
        found.wide = "";
        failed();
      }
      if (state.found === found) draw();
    },
    async sayOnTwitch(channel, value) {
      try {
        const refusal = await json("twitch", { method: "say", id: channel, text: value });
        note(refusal ? (say.refusals[refusal] ?? say.refusals.unknown) : say.saidThere, Boolean(refusal));
        return !refusal;
      } catch {
        note(say.notSaid, true);
        return false;
      }
    },
  };
}
