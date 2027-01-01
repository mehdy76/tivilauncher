import type { Messages } from "../i18n";
import type { Entry } from "./entry.svelte";
import { motionNames, motionOf } from "../motion.svelte";
import { scaleOf, scales } from "../scale.svelte";
import { highlightNames, highlightOf } from "../themes";
import { delayOf, hasPhotos, saverDelays, saverNames, saverOf } from "../saver/options";
import { endOf, eveningEnds, eveningStarts, eveningThemeOf, startOf } from "../evening";
import { pick } from "../registry";
import { assistantLanguages } from "./assistant";
import { shownNames, type ShownName } from "../modules/weather/shown";
import { rowOrder, type RowId } from "./discover";
import { boardFor, firstKey } from "./keyboard";
import { modules } from "../modules";
import type { Module } from "../modules/module";
import type { Facts, Hint, Channel, Item, KeyboardView, ModuleId, ModuleScreen, Panel, Question, ScreenView, Shelf, ShelfRow, ShelfView, Snapshot, Tile, Video } from "../types";
import type { ConnectionScreen } from "./connections";
import type { PcId, PcState } from "./settingsPc";
import type { LiveStream } from "./twitch/api";

export function streamTile({ login, name, title, game, viewers, thumbnail }: LiveStream, t: Messages): Tile {
  const compact = new Intl.NumberFormat(t.locale, { notation: "compact", maximumFractionDigits: 1 });
  const audience = t.twitch.viewers(viewers, compact.format(viewers));
  return { id: login, name, title, details: join(audience, game), image: thumbnail, progress: 0 };
}

export function itemTile({ id, title, subtitle, season, episode, year, minutes, progress, image }: Item, t: Messages): Tile {
  const number = subtitle && episode ? t.jellyfin.episode(season, episode) : "";
  const left = minutes > 0 ? t.jellyfin.left(minutes) : "";
  return {
    id,
    name: title,
    title: "",
    // Time left matters more than the name of the episode, and both rarely fit.
    details: join(number, left || subtitle || (year ? String(year) : "")),
    image,
    progress,
  };
}

export function videoTile({ id, title, channel, image, seconds, live }: Video, t: Messages): Tile {
  // Two lines: a third one would touch the next row, whose title tells the age.
  return { id, name: title, title: "", details: join(live ? t.twitch.live : seconds ? clock(seconds) : "", channel), image, progress: 0 };
}

const channelTile = ({ id, name, image }: Channel): Tile => ({ id, name, title: "", details: "", image, progress: 0 });

/** The way every player writes it: 4:05 or 1:02:03. */
function clock(seconds: number): string {
  const two = (n: number) => String(n).padStart(2, "0");
  const [hours, minutes] = [Math.floor(seconds / 3600), Math.floor(seconds / 60) % 60];
  return `${hours ? `${hours}:${two(minutes)}` : minutes}:${two(seconds % 60)}`;
}

export const capital = (text: string): string => text.charAt(0).toUpperCase() + text.slice(1);

export const join = (...parts: string[]): string => parts.filter(Boolean).join(" · ");

/** Words that every service has for the same situations. */
type ServiceText = Record<
  | `${"signIn" | "setup" | "refused" | "offline"}${"Title" | "Text"}`
  | "loading",
  string
>;

/** What to show when a service has no content to show, if it is not its fault. */
function statusPanel(source: { status: string; code: string; url: string }, site: string, text: ServiceText, back: Hint): Panel | undefined {
  switch (source.status) {
    case "code": {
      const code = { value: source.code, url: source.url, site };
      return { title: text.signInTitle, text: text.signInText, code, action: back };
    }
    case "ready":
      return undefined;
    case "unconfigured":
      return { title: text.setupTitle, text: text.setupText, action: back };
    case "refused":
      return { title: text.refusedTitle, text: text.refusedText, action: back };
    case "offline":
      return { title: text.offlineTitle, text: text.offlineText, busy: true, action: back };
    default:
      return { title: text.loading, text: "", busy: true, action: back };
  }
}

/** Asked before what cannot be taken back. The first answer changes nothing. */
export function confirmation({ title, text, yes }: { title: string; text: string; yes: string }, focused: number, t: Messages): Question {
  return { title, text, answers: [t.cancel, yes], focused };
}

const toHome = (t: Messages): Hint => ({ button: t.back, label: t.home });

export function startingPanel(name: string, t: Messages): Panel {
  return { title: name, text: t.starting(name), busy: true, action: { button: t.back, label: t.cancel } };
}

/** What surrounds the pages of Twitch, which build themselves. */
export function buildTwitch({ twitch, apps, settings }: Snapshot, t: Messages): { hue: number; note: string; panel?: Panel } {
  const text = t.twitch;
  const hue = apps.find(({ view }) => view === "twitch")?.hue ?? 325;
  const { player, items } = twitch;
  if (player.status === "starting") {
    const name = items?.find((stream) => stream.login === player.channel)?.name ?? player.channel;
    return { hue, note: "", panel: startingPanel(name || "Twitch", t) };
  }
  const failed = player.status === "error" ? t.errors[player.reason || "launch-failed"]("Twitch") : "";
  const stale = twitch.status === "offline" ? text.stale : "";
  const unsaved = settings.unsaved ? t.settings.unsaved : "";
  // What is already known stays usable while Twitch is out of reach.
  const panel = items ? undefined : statusPanel(twitch, "twitch.tv/activate", text, toHome(t));
  return { hue, note: failed || stale || unsaved, panel };
}

export function buildJellyfin(snapshot: Snapshot, row: number, focused: number[], t: Messages): ShelfView {
  const text = t.jellyfin;
  const { url, items } = snapshot.jellyfin;
  const site = url.replace(/^https?:\/\//, "").replace(/\/web\/.*$/, "");
  const tiles = (list: Item[] | null) => (list ?? []).map((item) => itemTile(item, t));
  return buildShelf(snapshot, "jellyfin", "Jellyfin", site, text, row, focused, t, [
    { title: text.resume, empty: text.noResume, tiles: tiles(items.resume) },
    { title: text.latest, empty: text.noLatest, tiles: tiles(items.latest) },
  ]);
}

export function buildYouTube(snapshot: Snapshot, row: number, focused: number[], t: Messages): ShelfView {
  const text = t.youtube;
  const { url, items } = snapshot.youtube;
  const site = url.replace(/^https?:\/\/(www\.)?/, "");
  const tiles = (list: Video[] | null) => (list ?? []).map((video) => videoTile(video, t));
  return buildShelf(snapshot, "youtube", "YouTube", site, text, row, focused, t, [
    { title: text.recent, empty: text.noRecent, tiles: tiles(items.recent) },
    { title: text.channels, empty: text.noChannels, tiles: (items.channels ?? []).map(channelTile), round: true },
    { title: text.earlier, empty: text.noEarlier, tiles: tiles(items.earlier) },
  ]);
}

function buildShelf(
  snapshot: Snapshot,
  id: Shelf,
  fallback: string,
  site: string,
  text: ServiceText & Record<"nothing" | "nothingText" | "stale", string>,
  row: number,
  focused: number[],
  t: Messages,
  content: Omit<ShelfRow, "id" | "focused">[],
): ShelfView {
  const source = snapshot[id];
  const app = snapshot.apps.find((app) => app.source === id);
  const name = app?.name ?? fallback;
  const all = content.map((line, i) => ({ ...line, id: i, focused: focused[i] ?? 0 }));
  // An empty row must not push the others down.
  const rows = [...all].sort((a, b) => Number(b.tiles.length > 0) - Number(a.tiles.length > 0));
  const view = { title: name, hue: app?.hue ?? 0, note: "", rows, row: Math.max(0, rows.indexOf(all[row]!)) };
  if (app?.status === "starting") return { ...view, panel: startingPanel(name, t) };
  if (rows.every(({ tiles }) => tiles.length === 0)) {
    const nothing = { title: text.nothing, text: text.nothingText, action: toHome(t) };
    return { ...view, panel: statusPanel(source, site, text, toHome(t)) ?? nothing };
  }
  const failed = app?.status === "error" ? t.errors[app.reason || "launch-failed"](name) : "";
  const old = { offline: text.stale, refused: text.refusedTitle }[source.status as string] ?? "";
  return { ...view, note: failed || old };
}

export type ServerState = keyof Messages["keyboard"]["states"];

/** What every line to type has in common. Without an entry, the screen is closed. */
export function buildEntry(entry: Entry | undefined, t: Messages) {
  return {
    note: "",
    value: entry?.value ?? "",
    board: entry?.board ?? boardFor("", "text"),
    place: entry?.place ?? firstKey(),
    labels: t.keyboard.labels,
    upper: entry?.upper ?? false,
  };
}

export function buildServer(entry: Entry | undefined, state: ServerState, t: Messages): KeyboardView {
  const { placeholder, states } = t.keyboard;
  const alert = state !== "" && state !== "checking";
  return { ...buildEntry(entry, t), title: t.settings.server, hue: 250, placeholder, message: states[state], alert };
}

export function buildQuestion(entry: Entry | undefined, { apps, ui }: Snapshot, t: Messages): KeyboardView {
  const { ask, examples } = pick("language", assistantLanguages, ui.language, "fr");
  const hue = apps.find(({ view }) => view === "assistant")?.hue ?? 165;
  return { ...buildEntry(entry, t), title: ask, hue, placeholder: examples[0]!, message: "", alert: false };
}

/** What the assistant cannot know by itself. */
export function factsOf(snapshot: Snapshot, now: Date, t: Messages): Facts {
  return {
    date: now.toLocaleDateString(t.locale, { dateStyle: "full" }),
    time: now.toLocaleTimeString(t.locale, { hour: "2-digit", minute: "2-digit" }),
    more: modules.flatMap((module) => module.facts(snapshot, t)),
  };
}

/** Those to choose from, empty when the only one is used already. */
export function phoneAddresses({ phone }: Snapshot) {
  const all = phone.addresses ?? [];
  return phone.enabled && all.some((address) => !address.used) ? all : [];
}

/** The address that OK would change to, if any. */
export function otherAddress(snapshot: Snapshot, card: string) {
  return phoneAddresses(snapshot).find((address) => address.card === card && !address.used);
}

const shownAddresses = 5;

/**
 * How to add a phone. OK disconnects them all, once answered, or changes to the
 * address of the focused network card. Back needs no reminder.
 */
export function buildPhone(snapshot: Snapshot, answer: number | undefined, t: Messages, card = ""): ScreenView {
  const { phone, settings } = snapshot;
  const text = t.phone;
  const all = phoneAddresses(snapshot);
  const other = otherAddress(snapshot, card);
  const focused = all.findIndex((address) => (other ? address === other : address.used));
  const first = Math.max(0, Math.min(focused - 2, all.length - shownAddresses));
  const items = all.slice(first, first + shownAddresses).map((address, i) => ({
    label: address.card,
    value: address.ip,
    used: address.used,
    focused: first + i === focused,
  }));
  const list = items.length > 0 ? { title: text.addresses, items } : undefined;
  const view = { title: t.settings.phone, hue: 250, note: settings.unsaved ? t.settings.unsaved : "" };
  const change = other && { button: t.ok, label: text.use };
  if (phone.status === "failed") return { ...view, panel: { title: text.failedTitle, text: text.failedText, action: change, list } };
  if (phone.status !== "ready") return { ...view, panel: { title: text.starting, text: text.startingText, busy: true, action: change, list } };
  return {
    ...view,
    panel: {
      title: phone.paired ? text.paired : text.scan,
      text: phone.paired ? text.pairedText : text.scanText,
      code: { value: phone.code, url: phone.url, site: phone.site },
      action: change ?? { button: t.ok, label: text.forget },
      list,
    },
    asks: answer === undefined ? undefined : confirmation(t.settings.menu.forgetPhones, answer, t),
  };
}

/** Shown over everything while the programs are replaced. */
export function buildUpdating({ update }: Snapshot, t: Messages): ScreenView {
  const panel = { title: t.updating.title(update.available), text: t.updating.text, busy: true };
  return { title: "TiviLauncher", hue: 250, note: "", panel };
}

/** Over the screen where a video was chosen, while mpv is not there to read it. */
export interface EngineView {
  title: string;
  text: string;
  /** What is downloaded, and the same in words. */
  percent?: number;
  share?: string;
  /** The first one gives up. */
  answers: string[];
  focused: number;
}

export function buildEngine({ videoEngine: { status, percent, problem } }: Snapshot, focused: number, t: Messages): EngineView {
  const text = t.videoEngine;
  if (status === "downloading") {
    const share = (percent / 100).toLocaleString(t.locale, { style: "percent" });
    return { title: text.downloading, text: text.then, percent, share, answers: [t.cancel], focused: 0 };
  }
  if (status === "failed") return { title: text.failed, text: text.problems[problem ?? "failed"], answers: [t.cancel, t.retry], focused };
  return { title: text.ask, text: text.about, answers: [t.cancel, text.download], focused };
}

/** A new version can be installed, maybe after a first try that failed. */
export const isInstallable = ({ update }: Snapshot): boolean => update.status === "ready" || update.status === "failed";

/** What is new, before it is installed. */
export interface NoteView {
  title: string;
  /** Instead of the lines, or above them. */
  text: string;
  lines: string[];
  answers: string[];
  focused: number;
}

export function buildNote({ update, ui }: Snapshot, focused: number, t: Messages): NoteView {
  const lines = update.notes?.[ui.language] ?? update.notes?.["en"] ?? [];
  return {
    title: t.updating.new(update.available),
    text: update.status === "failed" ? t.updating.failed : lines.length ? "" : t.updating.noNotes,
    lines,
    answers: [t.updating.later, t.updating.install],
    focused,
  };
}

/** What can be chosen, from the registries of the interface. */
export interface Choices {
  language: Record<string, string>;
  theme: string[];
  layout: string[];
  keyboard: string[];
}

/** Of the Twitch channels to discover. */
const streamLanguages = ["fr", "en", "es", "de", "it", "pt", "all"];

/** A page of the settings. */
export type MenuId = keyof Messages["settings"]["menu"]["names"];
export type GroupId = keyof Messages["settings"]["menu"]["groups"];

/**
 * Where it shows, and what it is. An "account" setting signs in or out, a "screen"
 * one opens it, one with "switches" lists them, one with "opens" leads to another page,
 * one with "pc" is that of settingsPc.ts, the others have values; "false" and "true"
 * make a switch.
 */
export type Setting = {
  /** The page, or the list that shows first. */
  menu: MenuId | "root";
  /** Those of a group are together, with its heading if it has one. */
  group?: GroupId;
} & (
  | { id: "language" | "theme" | "layout" | "motion" | "highlight" | "scale" | "transparency" | "keyboard" | "chat" | "streams" | "streamCards" | "engine" | "model" | "voice" | "recognition" | "saver" | "saverDelay" | "ads" | "cookies" | "search" | "evening" | "eveningFrom" | "eveningUntil" | "eveningTheme" | "autoUpdate" | "airplay" | "miracast" | "shortcuts" | "remoteNoise" | "gibbon" | "scream" | "airplayCode" | "airplayNetwork" | "miracastCode"; values: string[]; value: string }
  | { id: "twitch" | Shelf; account: "unconfigured" | "in" | "out" }
  /** A switch for each of them; off has the names of those that are turned off, between commas. */
  | { id: "discoverOff"; switches: RowId[]; off: string }
  | { id: "weatherOff"; switches: ShownName[]; off: string }
  | { id: "update"; next: "" | "check" | "install" }
  | { id: "saverTry"; trial: true }
  /** Of the devices that show their screen. */
  | { id: "forgetCast"; forgets: true }
  | { id: PageLink; opens: MenuId }
  /** Its models are on this PC, and may be downloaded. */
  | { id: "localModel"; model: string }
  | { id: PcId; pc: true }
  | { id: "server" | "phone" | "feeds" | "stats"; screen: "server" | "phone" | "feeds" | "stats" }
  | { id: ConnectionScreen; screen: ConnectionScreen }
  | { id: ModuleScreen; screen: ModuleScreen; hue: number; app: ModuleId; words: NonNullable<Module["setting"]>["words"] }
);

/** The line that leads to a page. The card at the top leads to the same one as "about". */
export type PageLink = `page-${MenuId}` | "card";

/** Of the small pictures, in percent. Go accepts up to 80. */
const transparencies = [0, 10, 20, 30, 40, 50, 60];

/** The search engines that Go knows, the default one first. */
const engines = ["duckduckgo", "qwant", "startpage", "brave"];

/**
 * Every option, in the order of the TV. pc is what only the PC knows, once it has
 * answered. To add one: a line here, its name in settings of i18n, and what it does in
 * help of screens/settings.*.ts.
 */
export function settingsOf({ ui, stage, settings, assistant, twitch, jellyfin, youtube, update, browser, photos, cast, configError }: Snapshot, choices: Choices, pc?: PcState): Setting[] {
  const account = (status: string) =>
    status === "unconfigured" ? status : ["ready", "offline", "loading"].includes(status) ? "in" : "out";
  const models = settings.models ?? [];
  const installable = isInstallable({ update } as Snapshot);
  const checkable = update.status === "current" || update.status === "offline";
  const yesNo = ["false", "true"];
  const link = (group: GroupId, ...pages: MenuId[]): Setting[] => pages.map((opens) => ({ menu: "root", group, id: `page-${opens}`, opens }));
  const some = (condition: unknown, ...list: Setting[]): Setting[] => (condition ? list : []);
  const ofModules = (menu: Setting["menu"]) =>
    modules.flatMap(({ id: app, setting, hue }): Setting[] => (setting?.menu === menu ? [{ menu, ...(setting.group ? { group: setting.group } : {}), id: setting.id, screen: setting.id, hue, app, words: setting.words }] : []));
  return [
    { menu: "root", group: "card", id: "card", opens: "about" },
    ...some(configError, { menu: "root", group: "attention", id: "repair", pc: true }),
    ...some(pc?.pending, { menu: "root", group: "attention", id: "restart", pc: true }),
    { menu: "root", group: "links", id: "wifi", screen: "wifi" },
    { menu: "root", group: "links", id: "bluetooth", screen: "bluetooth" },
    { menu: "root", group: "links", id: "ethernet", screen: "ethernet" },
    { menu: "root", group: "links", id: "phone", screen: "phone" },
    ...link("tv", "general", "display", "home", "saver", "cast", "assistant"),
    ...link("apps", "youtube", "twitch", "jellyfin"),
    ...ofModules("root"),
    ...link("apps", "weather"),
    { menu: "root", group: "apps", id: "feeds", screen: "feeds" },
    ...link("apps", "browser"),
    { menu: "root", group: "apps", id: "photos", pc: true },
    ...link("apps", "files"),

    { menu: "about", group: "version", id: "update", next: installable ? "install" : checkable ? "check" : "" },
    { menu: "about", group: "version", id: "autoUpdate", values: yesNo, value: String(settings.autoUpdate) },

    { menu: "general", group: "version", id: "page-about", opens: "about" },
    { menu: "general", group: "version", id: "stats", screen: "stats" },
    { menu: "general", group: "language", id: "language", values: Object.keys(choices.language), value: ui.language },
    { menu: "general", group: "language", id: "keyboard", values: choices.keyboard, value: ui.keyboard },
    { menu: "general", group: "language", id: "shortcuts", values: yesNo, value: String(settings.shortcuts) },
    { menu: "general", group: "language", id: "remoteNoise", values: ["off", "quiet", "normal", "loud"], value: settings.remoteNoise },
    { menu: "general", group: "language", id: "gibbon", values: ["off", "rare", "sometimes", "often"], value: settings.gibbon },
    { menu: "general", group: "language", id: "scream", values: ["off", "rare", "often"], value: settings.scream },
    { menu: "general", group: "start", id: "start", pc: true },
    { menu: "general", group: "leave", id: "reset", pc: true },
    ...some(pc?.installed, { menu: "general", group: "leave", id: "uninstall", pc: true }),

    { menu: "display", group: "look", id: "theme", values: choices.theme, value: ui.theme },
    { menu: "display", group: "look", id: "scale", values: scales.map(String), value: String(scaleOf(ui.scale)) },
    { menu: "display", group: "look", id: "motion", values: motionNames, value: motionOf(ui.motion) },
    { menu: "display", group: "look", id: "highlight", values: highlightNames, value: highlightOf(ui.highlight) },
    { menu: "display", group: "look", id: "transparency", values: transparencies.map(String), value: String(ui.transparency ?? 0) },
    { menu: "display", group: "evening", id: "evening", values: yesNo, value: String(Boolean(ui.evening)) },
    // The rest only matters once it is on.
    ...some(
      ui.evening,
      { menu: "display", group: "evening", id: "eveningFrom", values: eveningStarts, value: startOf(ui) },
      { menu: "display", group: "evening", id: "eveningUntil", values: eveningEnds, value: endOf(ui) },
      { menu: "display", group: "evening", id: "eveningTheme", values: choices.theme, value: eveningThemeOf(ui) },
    ),

    { menu: "home", group: "tiles", id: "apps", pc: true },
    { menu: "home", group: "look", id: "layout", values: choices.layout, value: ui.layout },
    { menu: "home", group: "look", id: "discoverOff", switches: rowOrder(), off: ui.discoverOff ?? "" },

    { menu: "saver", id: "saver", values: hasPhotos(photos) ? saverNames : saverNames.filter((name) => name !== "photos"), value: saverOf(ui, photos) },
    { menu: "saver", id: "saverDelay", values: saverDelays.map(String), value: String(delayOf(ui)) },
    // Never over an application, which has a picture of its own.
    ...some(saverOf(ui, photos) !== "off" && !stage?.layer, { menu: "saver", id: "saverTry", trial: true }),

    { menu: "cast", group: "cast", id: "airplay", values: yesNo, value: String(cast.airplay.on) },
    { menu: "cast", group: "cast", id: "airplayCode", values: yesNo, value: String(cast.airplay.asks) },
    // The one chosen may be gone, a Wi-Fi turned off for one.
    { menu: "cast", group: "cast", id: "airplayNetwork", values: ["all", ...new Set([...(cast.networks ?? []).map(({ card }) => card), ...(cast.card ? [cast.card] : [])])], value: cast.card || "all" },
    { menu: "cast", group: "cast", id: "miracast", values: yesNo, value: String(cast.miracast.on) },
    { menu: "cast", group: "cast", id: "miracastCode", values: yesNo, value: String(cast.miracast.asks) },
    { menu: "cast", group: "leave", id: "forgetCast", forgets: true },

    { menu: "assistant", group: "assistant", id: "engine", values: ["ollama", "groq", "claude"], value: settings.engine },
    settings.engine === "ollama"
      ? { menu: "assistant", group: "assistant", id: "localModel", model: assistant.model }
      : // The one in use may be one that is no longer advised.
        { menu: "assistant", group: "assistant", id: "model", values: models.includes(assistant.model) ? models : [assistant.model, ...models], value: assistant.model },
    { menu: "assistant", group: "keys", id: "groqKey", pc: true },
    { menu: "assistant", group: "keys", id: "claudeKey", pc: true },
    // Speaking and listening. The voices only speak French.
    { menu: "assistant", group: "voice", id: "voice", values: ui.language === "fr" ? [...(settings.voices ?? []), "off"] : ["off"], value: settings.voice },
    ...some(settings.recognitions, { menu: "assistant", group: "voice", id: "recognition", values: settings.recognitions ?? [], value: settings.recognition }),

    { menu: "youtube", group: "account", id: "youtube", account: account(youtube.status) },
    { menu: "youtube", group: "own", id: "ownYouTube", pc: true },
    ...some(pc?.youtube, { menu: "youtube", group: "own", id: "forgetYouTube", pc: true }),

    { menu: "twitch", group: "account", id: "twitch", account: account(twitch.status) },
    { menu: "twitch", group: "streams", id: "chat", values: yesNo, value: String(settings.chat) },
    { menu: "twitch", group: "streams", id: "streams", values: streamLanguages, value: settings.streams },
    { menu: "twitch", group: "streams", id: "streamCards", values: ["each", "one"], value: settings.streamCards },
    { menu: "twitch", group: "own", id: "ownTwitch", pc: true },

    { menu: "jellyfin", id: "server", screen: "server" },
    { menu: "jellyfin", id: "jellyfin", account: account(jellyfin.status) },

    ...ofModules("weather"),
    { menu: "weather", id: "weatherOff", switches: [...shownNames], off: ui.weatherOff ?? "" },

    { menu: "browser", group: "sites", id: "ads", values: yesNo, value: String(browser.blocker) },
    ...some(browser.cookies, { menu: "browser", group: "sites", id: "cookies", values: ["hidden", "shown"], value: browser.cookies }),
    { menu: "browser", group: "search", id: "search", values: engines, value: browser.search },

    { menu: "files", id: "phoneFiles", pc: true },
  ];
}
