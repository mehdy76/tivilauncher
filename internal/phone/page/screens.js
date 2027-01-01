// The screens and the sheets, but those of Twitch: see twitch.js. Each one draws the state that it is given, and calls act
// for the rest. The names of the applications are those of the TV.

import { carLine } from "./car.js";
import { el, icon } from "./dom.js";
import { clock, date, duration, left, many, percent, release, score, size, speed } from "./format.js";
import { chosen, themes, tvTheme } from "./look.js";
import { words } from "./words.js";

const text = words.tv;
export const button = (name, properties, ...children) => el("button", { type: "button", class: name, ...properties }, ...children);
export const round = (picture, label, onclick) => button("round", { "aria-label": label, onclick }, icon(picture));
export const message = (...children) => el("p", { class: "message" }, ...children);
export const picture = (address, name = "wide") =>
  address ? el("img", { class: name, src: address, alt: "", loading: "lazy", decoding: "async" }) : el("span", { class: `${name} blank` });
const bar = (share, name = "bar") => el("span", { class: name, "--share": `${Math.max(0, Math.min(1, share)) * 100}%` });

const logos = ["youtube", "jellyfin", "twitch", "qbittorrent", "seerr", "weather", "radio", "news", "browser", "photos", "videos", "assistant", "files", "tesla", "games", "tiktok", "instagram"];
export function logo(app) {
  if (app.image) return el("img", { class: "logo", src: app.image, alt: "" });
  return logos.includes(app.icon) ? icon(app.icon, "logo") : el("span", { class: "logo letter" }, app.name.slice(0, 1));
}

/** What is at the top of a screen. The button leads to all that can be controlled. */
export function heading(title, act, ...before) {
  return el("header", {}, ...before, el("h1", {}, title), round("control", text.control.title, () => act.go("control")));
}

export function searching(id, label, value, search) {
  return el("form", {
    class: "search", role: "search", "data-words": value?.words ?? value ?? "",
    onsubmit: (event) => {
      event.preventDefault();
      const input = event.target.querySelector("input");
      input.blur(); // puts the keys of the phone away
      search(input.value);
    },
  },
  icon("search"),
  el("input", { id, type: "search", enterkeyhint: "search", autocomplete: "off", maxlength: 100, placeholder: label, "aria-label": label }),
  value && button("small", {
    "aria-label": text.clear,
    onclick: () => search(""),
  }, icon("close")));
}

export const chips = (items, chosen, choose) =>
  el("div", { class: "chips" }, items.map(([id, name, count]) =>
    button("chip", {
      "aria-pressed": String(id === chosen),
      onclick: ({ currentTarget }) => {
        currentTarget.scrollIntoView({ inline: "center", block: "nearest" }); // it may be cut by the edge
        choose(id);
      },
    }, name, count > 0 && el("small", {}, count))));

export const row = (title, tiles, all) => tiles.length > 0 && el("section", { "data-at": title },
  el("div", { class: "title" }, el("h2", {}, title), all && button("all", { "aria-label": `${text.seeAll} : ${title}`, onclick: all }, text.seeAll)), el("div", { class: "row" }, tiles));

export function tile({ image, title, details, progress, live, onclick, at, kind = "wide" }) {
  return button(`tile ${kind === "wide" ? "" : "tall"}`, { onclick, "data-at": at },
    el("span", { class: "frame" }, picture(image, kind),
      live && el("small", { class: "badge" }, el("span", { class: "live" }), live),
      progress > 0 && bar(progress)),
    el("b", {}, title), el("small", {}, details));
}

// --- What can be watched

const itemDetails = (item) =>
  [item.season > 0 && item.episode > 0 ? text.episode(item.season, item.episode) : item.year || "", item.minutes > 0 ? left(item.minutes * 60) : ""].filter(Boolean).join(" · ");
const videoDetails = (video) => [video.live ? text.live : clock(video.seconds), video.channel].join(" · ");

const items = (list, act) =>
  (list ?? []).map((item) => tile({ at: item.id, image: item.image, title: item.title, details: itemDetails(item), progress: item.progress, onclick: () => act.show({ kind: "media", source: "jellyfin", item, details: itemDetails(item) }) }));
const videos = (list, act) =>
  (list ?? []).map((item) => tile({ at: item.id, image: item.image, title: item.title, details: videoDetails(item), onclick: () => act.show({ kind: "media", source: "youtube", item, details: videoDetails(item) }) }));
export const streams = (list, act) =>
  (list ?? []).map((stream) => tile({ at: stream.login, image: stream.thumbnail, title: stream.name, details: stream.title, live: many(stream.viewers), onclick: () => act.show({ kind: "live", stream, way: "" }) }));
/** Those that are live come first. */
export const channels = (list, act) =>
  [...(list ?? [])].sort((a, b) => Boolean(b.live) - Boolean(a.live)).map((channel) =>
    button("person", { "data-at": channel.login, onclick: () => act.channel(channel) }, picture(channel.avatar, "avatar"), el("b", {}, channel.name),
      el("small", {}, channel.live && el("span", { class: "live" }), channel.live ? text.live : text.offline)));
const tubes = (list, act) =>
  (list ?? []).map((channel) => button("person", { "data-at": channel.id, onclick: () => act.tube(channel) }, picture(channel.image, "avatar"), el("b", {}, channel.name)));
const titles = (list, act) => (list ?? []).map((title) => poster(title, act));

const recent = ({ recent, earlier }) => [...(recent ?? []), ...(earlier ?? [])].slice(0, 20);

/** The first thing to go on with, large. */
function hero(item, act) {
  return el("section", { class: "hero" }, picture(item.image),
    el("div", {}, el("small", {}, text.toResume), el("h2", {}, item.title), el("small", {}, itemDetails(item)), bar(item.progress)),
    button("cap", { "aria-label": text.resumeOnTV, onclick: () => act.play({ source: "jellyfin", id: item.id }) }, icon("play")));
}

function found({ found, tv }, act) {
  if (found.busy) return [message(text.loading)];
  if (found.failed) return [button("message", { onclick: () => act.search(found.words) }, text.failed)];
  const { wide, answer: { twitch, jellyfin, youtube, seerr } } = found;
  const rows = [
    row(text.found.jellyfin, items(jellyfin, act)), row(text.channels, channels(twitch, act)),
    row(text.found.youtube, videos(youtube, act)), row(text.found.seerr, titles(seerr, act)),
  ].filter(Boolean);
  if (!rows.length) rows.push(message(text.noResult));
  // The subscriptions come first: YouTube allows few searches a day.
  if (tv?.youtube.status === "ready" && wide !== "done") rows.push(button("link", { disabled: wide === "busy", onclick: () => act.everywhere() }, icon("search"), wide === "busy" ? text.loading : text.control.everywhere));
  return rows;
}

const sourcesOf = ({ tv }) => [["jellyfin", "Jellyfin"], ["twitch", "Twitch"], ["youtube", "YouTube"]].filter(([id]) => tv[id].status === "ready" || hasItems(tv[id].items));
const hasItems = (items) => (Array.isArray(items) ? items.length > 0 : Object.values(items ?? {}).some((list) => list?.length > 0));

function rowsOf({ tv }, act, only) {
  const { jellyfin, twitch, youtube } = tv;
  const all = {
    jellyfin: () => [row(text.resume, items(jellyfin.items.resume, act)), row(text.suggested, items(jellyfin.items.suggested, act)), row(text.latest, items(jellyfin.items.latest, act))],
    twitch: () => [row(text.twitch, streams(twitch.items, act), () => act.go("twitch"))],
    youtube: () => [row(text.videos, videos(recent(youtube.items), act)), row(text.ideas, videos(youtube.items.suggested, act)), row(text.control.tubes, tubes(youtube.items.channels, act))],
  };
  if (only) return all[only]().filter(Boolean);
  const [resume, suggested, latest] = all.jellyfin();
  const [subscriptions, ideas, channelsOfTube] = all.youtube();
  return [all.twitch()[0], resume, subscriptions, suggested, latest, ideas, channelsOfTube].filter(Boolean);
}

export function watching(state, act) {
  const { tv, mode, source } = state;
  const parts = [
    heading(mode === "doors" ? text.discover : text.watch, act, act.backButton()),
    searching("find", text.search, state.found, act.search),
  ];
  if (state.found) parts.push(el("h2", { class: "alone" }, text.results(state.found.words)), ...found(state, act));
  else if (!tv) parts.push(message(text.loading));
  else {
    const sources = sourcesOf(state);
    const only = sources.some(([id]) => id === source) ? source : "";
    const first = !only || only === "jellyfin" ? tv.jellyfin.items.resume?.[0] : undefined;
    const rows = rowsOf(state, act, only);
    if (sources.length > 1) parts.push(chips([["", text.all], ...sources], only, (id) => (id === "twitch" ? act.go("twitch") : act.set({ source: id }))));
    if (first) parts.push(hero(first, act));
    parts.push(...(rows.length ? rows : [message(text.nothing)]));
    if (mode === "tabs") parts.push(filesLink(act), applications(state, act));
  }
  return el("div", { class: "page", "data-at": "watch" }, parts);
}

const filesLink = (act) => button("link", { onclick: () => act.go("files") }, icon("folder"), text.files.ofPC);
const applications = ({ tv }, act) =>
  row(text.applications, tv.apps.map((app) => button("app", { "--hue": app.hue, "aria-label": text.openApp(app.name), onclick: () => act.open(app.id) }, logo(app), app.name)));

// --- What can be asked for

const mark = ({ availability }) => text.marks[availability] ?? "";
const titleDetails = ({ kind, year }) => [text.kinds[kind], year || ""].filter(Boolean).join(" · ");

function poster(title, act) {
  return button("tile tall", { "data-at": `${title.kind}${title.id}`, onclick: () => act.title(title) },
    el("span", { class: "frame" }, picture(title.poster, "poster"), mark(title) && el("small", { class: "badge low" }, mark(title))),
    el("b", {}, title.title || text.unnamed), el("small", {}, titleDetails(title)));
}

function request(one, act) {
  const state = one.progress >= 0 ? `${text.torrents.downloading} · ${percent(one.progress)}` : text.requestStates[one.state];
  const seasons = one.seasons?.length ? `${text.seasons} ${one.seasons.join(", ")}` : "";
  return el("li", {}, button("line", { onclick: () => act.title(one.title), disabled: !one.title.title },
    picture(one.title.poster, "poster"),
    el("span", { class: "facts" }, el("b", {}, one.title.title || text.unnamed),
      el("small", {}, [seasons, one.fourK && text.in4k, one.by && text.by(one.by)].filter(Boolean).join(" · ")),
      one.progress >= 0 && bar(one.progress), el("small", { class: one.state === "failed" || one.state === "declined" ? "wrong" : undefined }, state))));
}

export function asking(state, act) {
  const { ask, tv } = state;
  const status = tv?.modules.seerr?.status;
  const parts = [heading(text.ask, act, act.backButton())];
  const problem = text.seerr[status];
  if (problem) parts.push(message(problem));
  if (tv && status !== "unconfigured" && status !== "refused") {
    parts.push(searching("title", text.searchTitles, ask.words, (value) => act.list(ask.list, value)));
    if (ask.words) parts.push(el("h2", { class: "alone" }, text.results(ask.words)));
    else parts.push(chips(Object.entries(text.lists), ask.list, (id) => act.list(id)));
    const requests = ask.list === "requests" && !ask.words;
    if (ask.items?.length) parts.push(requests ? el("ul", { class: "list" }, ask.items.map((one) => request(one, act))) : el("div", { class: "grid" }, titles(ask.items, act)));
    if (ask.busy) parts.push(message(text.loading));
    else if (ask.failed) parts.push(button("message", { onclick: act.more }, text.failed));
    else if (ask.items?.length === 0) parts.push(message(requests ? text.noRequests : text.noResult));
    else if (ask.page < ask.pages) parts.push(button("message", { onclick: act.more }, text.more));
  } else if (!tv) parts.push(message(text.loading));
  return el("div", { class: "page", "data-at": "ask" }, parts);
}

// --- What is coming

const isWrong = ({ state }) => state === "error" || state === "missing";
const isOver = ({ state, progress }) => state === "seeding" || state === "done" || (state === "unknown" && progress >= 1);
const filters = {
  all: () => true,
  active: (torrent) => !isOver(torrent) && !isWrong(torrent),
  attention: (torrent) => isWrong(torrent) || torrent.state === "stalled",
  finished: isOver,
};
/** Problems first. The TV gives the rest in its order, which does not move. */
const arranged = (torrents) => [...torrents].sort((a, b) => isOver(a) - isOver(b) || isWrong(b) - isWrong(a));

function torrent(one, state, act) {
  const { title, more } = release(one.name);
  const [over, wrong, paused] = [isOver(one), isWrong(one), one.state === "paused"];
  const moving = one.state === "downloading";
  const status = moving ? [speed(one.down), left(one.eta)].filter(Boolean).join(" · ") : (text.torrents[one.state] ?? text.torrents.unknown);
  const [method, label, sign] = wrong ? ["resume", text.retry, "retry"] : paused ? ["resume", text.go, "play"] : ["pause", text.pause, "pause"];
  return el("li", { class: over ? "over" : undefined, "data-at": one.id },
    el("span", { class: "facts" },
      el("span", { class: "name" }, el("b", {}, title), !over && one.state !== "missing" && el("strong", {}, percent(one.progress))),
      el("small", {}, [more, one.size > 0 && size(one.size)].filter(Boolean).join(" · ")),
      !over && bar(one.progress, wrong ? "bar wrong" : "bar"),
      el("small", { class: wrong ? "wrong" : undefined }, wrong && icon("alert"), status)),
    over ? icon("check") : button("round", { "aria-label": `${label} : ${title}`, disabled: state.busy.has(one.id), onclick: () => act.torrent(one, method) }, icon(sign)));
}

const torrentList = (list, state, act) => el("ul", { class: "list" }, list.map((one) => torrent(one, state, act)));

export function downloading(state, act) {
  const known = state.tv?.modules.qbittorrent;
  const parts = [heading(text.downloads, act, act.backButton())];
  if (!known) parts.push(message(text.loading));
  else {
    const all = known.torrents ?? [];
    const problem = text.qbittorrent[known.status];
    if (problem) parts.push(message(problem));
    if (known.status === "ready" || all.length) {
      const count = (id) => all.filter(filters[id]).length;
      const active = count("active");
      parts.push(el("p", { class: "summary" }, [text.active(active), active > 0 && known.status === "ready" && speed(known.down)].filter(Boolean).join(" · ")));
      parts.push(chips(Object.entries(text.filters).filter(([id]) => id === "all" || id === state.filter || count(id)).map(([id, name]) => [id, name, id === "attention" ? count(id) : 0]), state.filter, (id) => act.set({ filter: id })));
      const list = arranged(all.filter(filters[state.filter]));
      parts.push(list.length ? torrentList(list, state, act) : message(text.noDownload));
    }
  }
  return el("div", { class: "page", "data-at": "downloads" }, parts);
}

// --- The drawer: a little of everything

const latest = (state, act) => {
  const list = arranged((state.tv.modules.qbittorrent?.torrents ?? []).filter((one) => !isOver(one))).slice(0, 3);
  return list.length > 0 && torrentList(list, state, act);
};

export function everything(state, act) {
  const { tv } = state;
  const parts = [el("div", { class: "beside" }, searching("everywhere", text.search, state.found, act.search), round("control", text.control.title, () => act.go("control")))];
  if (state.found) parts.push(el("h2", { class: "alone" }, text.results(state.found.words)), ...found(state, act));
  else if (!tv) parts.push(message(text.loading));
  else {
    const { seerr, qbittorrent } = tv.modules;
    const rows = rowsOf(state, act, "");
    parts.push(
      el("div", { class: "links" },
        button("link", { onclick: () => act.go("ask") }, icon("ask"), text.ask),
        button("link", { onclick: () => act.go("downloads") }, icon("down"), text.downloadsShort),
        tv.twitch.status !== "unconfigured" && button("link", { onclick: () => act.go("twitch") }, icon("twitch", "logo"), "Twitch")),
      el("div", { class: "links" }, filesLink(act), button("link", { onclick: () => act.go("games") }, icon("games"), text.games.title)),
      ...rows.slice(0, 2),
      qbittorrent?.status === "ready" && latest(state, act),
      ...rows.slice(2),
      row(text.seerrMovies, titles(seerr?.ideas?.movies, act)), row(text.seerrSeries, titles(seerr?.ideas?.series, act)),
      applications(state, act),
      el("div", { class: "links" }, tv.modules.tesla?.signedIn && button("link", { onclick: () => act.go("car") }, icon("tesla", "logo"), text.car.title), button("link", { onclick: () => act.go("control") }, icon("control"), text.control.title)),
    );
  }
  return el("div", { class: "page", "data-at": "all" }, parts.filter(Boolean));
}

// --- The doors: the home screen of the TV, lying down

function inside(app, state, act) {
  const { tv } = state;
  const { seerr, qbittorrent } = tv.modules;
  const open = button("cap wide", { onclick: () => act.open(app.id) }, text.openOnTV);
  const first = (rows) => rows.find(Boolean);
  switch (app.source || app.view) {
    case "jellyfin":
    case "youtube":
      return [first(rowsOf(state, act, app.source || app.view)), open];
    case "twitch":
      if (text.twitchStatus[tv.twitch.status]) return [message(text.twitchStatus[tv.twitch.status]), open];
      return [first(rowsOf(state, act, "twitch")),
        el("div", { class: "links" }, button("cap wide", { onclick: () => act.go("twitch") }, text.seeTwitch), button("link", { onclick: () => act.open(app.id) }, text.openOnTV))];
    // The TV has its own screens for these: here, they are files of the PC.
    case "videos":
    case "photos":
    case "files":
      return [el("div", { class: "links" }, button("cap wide", { onclick: () => act.go("files") }, text.files.look), button("link", { onclick: () => act.open(app.id) }, text.openOnTV))];
    case "tesla":
      return [el("p", { class: "summary" }, carLine(tv)),
        el("div", { class: "links" }, button("cap wide", { onclick: () => act.go("car") }, text.car.open), button("link", { onclick: () => act.open(app.id) }, text.openOnTV))];
    case "games":
      return [el("p", { class: "summary" }, text.games.text), button("cap wide", { onclick: () => act.go("games") }, text.games.play)];
    case "seerr":
      if (seerr?.status !== "ready") return [message(text.seerr[seerr?.status] ?? text.loading), open];
      return [first([row(text.seerrMovies, titles(seerr?.ideas?.movies, act)), row(text.seerrSeries, titles(seerr?.ideas?.series, act))]),
        el("div", { class: "links" }, button("cap wide", { onclick: () => act.go("ask") }, text.find), button("link", { onclick: () => act.open(app.id) }, text.openOnTV))];
    case "qbittorrent":
      if (qbittorrent?.status !== "ready") return [message(text.qbittorrent[qbittorrent?.status] ?? text.loading), open];
      return [latest(state, act) || message(text.active(0)),
        el("div", { class: "links" }, button("cap wide", { onclick: () => act.go("downloads") }, text.seeAll), button("link", { onclick: () => act.open(app.id) }, text.openOnTV))];
  }
  return [open];
}

/** What a closed door tells. */
function glimpse(app, { tv }) {
  if (tv.open.some((one) => one.app === app.id)) return text.onTV;
  const { seerr, qbittorrent } = tv.modules;
  if (app.view === "twitch" && tv.twitch.items?.length) return `${tv.twitch.items.length} · ${text.live}`;
  if (app.view === "qbittorrent" && qbittorrent?.status === "ready") return text.active((qbittorrent.torrents ?? []).filter(filters.active).length);
  if (app.view === "seerr" && seerr?.status === "ready") return text.ask;
  if (app.view === "tesla" && tv.modules.tesla?.signedIn) return carLine(tv);
  return "";
}

export function doors(state, act) {
  const { tv, door } = state;
  if (!tv) return el("div", { class: "page" }, message(text.loading));
  return el("div", { class: "doors", "data-at": "doors" }, tv.apps.map((app) => {
    const opened = app.id === door;
    return el("section", { class: opened ? "door opened" : "door", "--hue": app.hue, "data-at": app.id },
      button("name", { "aria-expanded": String(opened), onclick: () => act.door(opened ? "" : app.id) }, logo(app), el("b", {}, app.name), !opened && el("small", {}, glimpse(app, state))),
      opened && inside(app, state, act).filter(Boolean));
  }));
}

// --- The sheets, over everything

const closing = (act) => round("close", text.close, act.hide);
const top = (title, act) => el("header", {}, el("h1", {}, title), closing(act));

/** How a live channel starts: alone, or next to what plays. */
export function starting(sheet, login, tv, act) {
  // Next to itself makes no sense.
  const room = tv?.beside && !tv.open.some(({ streams }) => streams?.some((one) => one.login === login));
  const way = room ? sheet.way || "full" : "full";
  return [
    room && el("div", { class: "ways" }, ["full", "beside"].map((id) =>
      button("way", { "aria-pressed": String(id === way), onclick: () => act.change(sheet, { way: id }) }, icon(`way-${id}`, "shape"), text.ways[id]))),
    room && el("p", { class: "summary" }, text.wayNotes[way]),
    button("cap wide", { onclick: () => act.play({ source: "twitch", kind: "channel", id: login, beside: way === "beside" }) }, icon("play"), way === "beside" ? text.beside : text.play),
  ];
}

/** A theme of the chooser, drawn with itself. name is "" for that of the TV. */
function look(name, act) {
  const { looks } = text;
  return button("theme", { "aria-pressed": String(name === chosen()), onclick: () => act.look(name) },
    el("span", { class: "swatch", "data-theme": name || tvTheme(), "aria-hidden": "true" },
      el("b", {}, "Aa"), el("i"), el("span", {}, el("i"), el("i"))),
    name ? looks.names[name] : looks.asTV);
}

/** What is open, with the channel that the player of Twitch shows. */
export function openName({ name, music, streams = [] }) {
  if (music?.title) return `${name} · ${music.title}`;
  if (streams.length > 1) return `${name} · ${text.streams(streams.length)}`;
  return streams.length > 0 ? `${name} · ${streams[0].name}` : name;
}

/** The streams that share the player of Twitch, the main one first, below its line. */
function several({ id, mode, heard, streams = [] }, act) {
  if (streams.length < 2) return [];
  const { streamStates: states } = text;
  const state = (first) => (mode === "paused" ? states.paused : !first ? states.other : heard ? states.heard : states.first);
  return [
    ...streams.map(({ login, name, thumbnail }, i) => el("li", { class: "stream", "data-at": `${id}:${login}` },
      picture(thumbnail),
      el("span", { class: "facts" }, el("b", {}, name), el("small", {}, state(i === 0))),
      round("fill", `${text.fill} : ${name}`, () => act.stream(login, "full")),
      round("close", `${text.stop} : ${name}`, () => act.stream(login, "close")))),
    el("li", { class: "stream", "data-at": `${id}:` }, button("link", { onclick: () => act.stream(streams[0].login, "together") }, icon("way-beside", "shape"), text.together)),
  ];
}

/** Where the small picture is: a small TV, with its four corners. */
const cornerChoice = ({ place }, act) => el("section", {}, el("h2", {}, text.control.corner),
  el("div", { class: "corners" }, ["top-left", "top-right", "bottom-left", "bottom-right"].map((id) =>
    button("", { "aria-pressed": String(id === place), "aria-label": text.control.corners[id], onclick: () => act.place(id) }, el("span")))));

export const sheets = {
  /** How this phone looks. */
  modes: (_, state, act) => el("div", { class: "page" }, top(text.modes.title, act), el("p", { class: "summary" }, text.modes.text),
    ["simple", "swipe", "mouse", "tabs", "drawer", "doors"].map((mode) =>
      button("mode", { "aria-pressed": String(mode === state.mode), onclick: () => act.use(mode) }, icon(`mode-${mode}`, "shape"),
        el("span", { class: "facts" }, el("b", {}, text.modes[mode][0]), el("small", {}, text.modes[mode][1])), mode === state.mode && icon("check"))),
    el("h2", {}, text.looks.title), el("div", { class: "themes" }, ["", ...themes].map((name) => look(name, act)))),

  media: ({ source, what, item, details }, _, act) => el("div", { class: "page" }, el("span", { class: "frame" }, picture(item.image), closing(act)),
    el("div", {}, el("h1", {}, item.title), el("p", { class: "summary" }, [item.subtitle, details].filter(Boolean).join(" · "))),
    item.progress > 0 && bar(item.progress),
    button("cap wide", { onclick: () => act.play({ source, kind: what, id: item.id }) }, icon("play"), item.progress > 0 ? text.resumeOnTV : text.play)),

  live(sheet, { tv }, act) {
    const { stream } = sheet;
    return el("div", { class: "page" },
      el("span", { class: "frame" }, picture(stream.thumbnail), el("small", { class: "badge" }, el("span", { class: "live" }), stream.viewers ? `${text.live} · ${many(stream.viewers)}` : text.live), closing(act)),
      el("div", {}, el("h1", {}, stream.name), el("p", {}, stream.title), el("p", { class: "summary" }, stream.game)),
      starting(sheet, stream.login, tv, act),
      button("link", { onclick: () => act.channel(stream) }, text.seeChannel));
  },

  now: (_, { tv }, act) => el("div", { class: "page" }, top(text.nowOnTV, act),
    tv.open.length === 0 && message(text.nothingOnTV),
    el("ul", { class: "list" }, tv.open.flatMap((app) => [el("li", { "data-at": app.id },
      el("span", { class: "facts" }, el("b", {}, openName(app)), el("small", {}, text.states[app.mode])),
      app.mode !== "main" && round("fill", `${text.fill} : ${app.name}`, () => act.arrange("fill", app.id)),
      app.mode !== "corner" && !app.music && round("corner", `${text.corner} : ${app.name}`, () => act.arrange("corner", app.id)),
      app.mode !== "paused" && round("reduce", `${text.reduce} : ${app.name}`, () => act.arrange("reduce", app.id)),
      round("close", `${text.stop} : ${app.name}`, () => act.arrange("close", app.id))),
    ...several(app, act)])),
    tv.open.some(({ mode }) => mode === "corner") && cornerChoice(tv, act),
    tv.undo && button("link", { onclick: () => act.undo() }, icon("back"), text.control.undo)),

  title(sheet, state, act) {
    const { title, detail, quality, qualities } = sheet;
    const parts = [
      el("span", { class: "frame" }, picture(detail?.backdrop || title.backdrop || title.poster), closing(act)),
      el("div", {}, el("h1", {}, title.title), el("p", { class: "summary" }, [titleDetails(title), detail?.minutes > 0 && duration(detail.minutes), ...(detail?.genres ?? []).slice(0, 2)].filter(Boolean).join(" · "))),
    ];
    if (sheet.failed) parts.push(button("message", { onclick: () => act.title(title) }, text.failed));
    else if (!detail) parts.push(message(text.loading));
    else {
      parts.push(
        ratingsOf(sheet),
        detail.about.tagline && el("p", { class: "tagline" }, detail.about.tagline),
        detail.overview && el("p", {}, detail.overview),
        ...asks(sheet, detail, quality, qualities, act),
        factsOf(detail),
        row(text.about.cast, detail.about.cast.map(({ name, role, photo }) => el("div", { class: "person" }, picture(photo, "avatar"), el("b", {}, name), el("small", {}, role)))),
      );
    }
    return el("div", { class: "page" }, parts.filter(Boolean));
  },
};

/** What people thought of it, each out of its own total. */
function ratingsOf({ detail, ratings }) {
  const { about } = text;
  const all = [
    ratings?.critics > 0 && [percent(ratings.critics / 100), about.critics, "Rotten Tomatoes"],
    ratings?.audience > 0 && [percent(ratings.audience / 100), about.audience, "Rotten Tomatoes"],
    ratings?.imdb > 0 && [score(ratings.imdb), "IMDb", "/ 10"],
    detail.rating > 0 && [score(detail.rating), "TMDB", detail.about.votes > 0 ? about.votes(many(detail.about.votes)) : "/ 10"],
  ].filter(Boolean);
  return all.length > 0 && el("ul", { class: "ratings", "aria-label": about.ratings }, all.map(([value, from, more]) => el("li", {}, el("strong", {}, value), el("b", {}, from), el("small", {}, more))));
}

function factsOf({ kind, about, genres, minutes }) {
  const { about: names } = text;
  const film = kind === "movie";
  const facts = [
    [film ? names.released : names.first, date(about.released)], [names.digital, date(about.digital)], [names.next, date(about.next)],
    [names.state, names.states[about.state]], [film ? names.by : names.created, about.by.join(", ")],
    [names.minutes, minutes > 0 && duration(minutes)], [names.genres, (genres ?? []).join(", ")],
  ].filter(([, value]) => value);
  return facts.length > 0 && el("dl", {}, facts.map(([name, value]) => el("div", {}, el("dt", {}, name), el("dd", {}, value))));
}

const stateOf = (of, fourK) => (fourK ? of.availability4k : of.availability);
const openSeasons = (detail, fourK) => (detail.availability === "blocked" ? [] : detail.seasons.filter((season) => stateOf(season, fourK) === "none").map(({ number }) => number));
const canAsk = (detail, fourK) =>
  detail.kind === "tv" ? openSeasons(detail, fourK).length > 0 : detail.availability !== "blocked" && stateOf(detail, fourK) === "none";

/** What can be asked for, and how. */
function asks(sheet, detail, quality, qualities, act) {
  if (sheet.sent) return [el("p", { class: "message", role: "status" }, icon("check"), text.sent), button("cap wide", { onclick: () => { act.hide(); act.go("ask"); act.list("requests"); } }, text.follow)];
  // HD may be there already, and 4K not.
  const [hd, uhd] = [canAsk(detail, false), qualities.some(({ fourK }) => fourK) && canAsk(detail, true)];
  if (!hd && !uhd) return [message(mark(detail) || text.marks.processing)];
  const offered = [...(hd ? [null] : []), ...qualities.filter(({ fourK }) => (fourK ? uhd : hd))];
  const chosen = offered.includes(quality) ? quality : offered[0];
  sheet.quality = chosen;
  const fourK = Boolean(chosen?.fourK);
  const parts = [];
  if (offered.length > 1) {
    parts.push(el("label", { class: "choice" }, text.quality, el("select", { onchange: ({ target }) => act.change(sheet, { quality: offered[target.selectedIndex], seasons: null }) },
      offered.map((one) => el("option", { selected: one === chosen }, one ? `${one.fourK && !/4k|2160|uhd|ultra/i.test(one.name) ? `${text.in4k} · ` : ""}${one.name}` : text.byDefault)))));
  }
  let seasons = [];
  if (detail.kind === "tv") {
    const open = openSeasons(detail, fourK);
    seasons = (sheet.seasons ?? open).filter((number) => open.includes(number));
    parts.push(el("fieldset", {}, el("legend", {}, text.seasons), detail.seasons.map((season) => {
      const free = open.includes(season.number);
      const on = seasons.includes(season.number);
      return button("season", { "aria-pressed": String(on), disabled: !free, onclick: () => act.change(sheet, { seasons: on ? seasons.filter((number) => number !== season.number) : [...seasons, season.number].sort((a, b) => a - b) }) },
        el("span", { class: "box" }, on && icon("check")), el("b", {}, text.season(season.number)), el("small", {}, free ? text.episodes(season.episodes) : text.marks[stateOf(season, fourK)]));
    })));
  }
  const none = detail.kind === "tv" && seasons.length === 0;
  if (sheet.refusal) parts.push(el("p", { class: "message wrong", role: "alert" }, sheet.refusal));
  parts.push(button("cap wide", { disabled: sheet.sending || none, onclick: () => act.request(sheet, seasons) },
    sheet.sending ? text.sending : [icon("plus"), detail.kind === "tv" ? text.requestSeasons(seasons.length) : text.request]));
  return parts;
}
