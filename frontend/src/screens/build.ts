import type { Messages } from "../i18n";
import type { Entry } from "./entry.svelte";
import { delayOf, saverDelays, saverNames, saverOf } from "../saver/options";
import { pick } from "../registry";
import { assistantLanguages } from "./assistant";
import { boardFor, firstKey } from "./keyboard";
import { skyOf } from "./weather";
import type { Facts, Hint, Channel, Item, KeyboardView, Panel, ScreenView, SettingsView, Shelf, ShelfRow, ShelfView, Snapshot, Tile, Video } from "../types";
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

/** Which applications the home screen shows. */
export function buildApps({ settings }: Snapshot, focused: number, t: Messages): SettingsView {
  const text = t.settings;
  return {
    title: text.apps,
    hue: 250,
    note: settings.unsaved ? text.unsaved : "",
    items: settings.apps.map(({ id, name, hidden, installed }) => {
      const state = hidden ? text.hidden : text.shown;
      return { id, label: name, value: installed ? state : `${state}, ${text.missing}`, choice: true };
    }),
    focused,
  };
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
  };
}

export function buildServer(entry: Entry | undefined, state: ServerState, t: Messages): KeyboardView {
  const { placeholder, states } = t.keyboard;
  const alert = state !== "" && state !== "checking";
  return { ...buildEntry(entry, t), title: t.settings.server, hue: 250, placeholder, message: states[state], alert };
}

export type CityState = "" | "searching" | "none" | "failed" | "short";

export function buildCity(entry: Entry | undefined, state: CityState, t: Messages): KeyboardView {
  const { title, placeholder, hint } = t.city;
  const alert = state !== "" && state !== "searching";
  return { ...buildEntry(entry, t), title, hue: 235, placeholder, message: state ? t.city[state] : hint, alert };
}

export function buildQuestion(entry: Entry | undefined, { apps, ui }: Snapshot, t: Messages): KeyboardView {
  const { ask, examples } = pick("language", assistantLanguages, ui.language, "fr");
  const hue = apps.find(({ view }) => view === "assistant")?.hue ?? 165;
  return { ...buildEntry(entry, t), title: ask, hue, placeholder: examples[0]!, message: "", alert: false };
}

/** What the assistant cannot know by itself. */
export function factsOf(snapshot: Snapshot, now: Date, t: Messages): Facts {
  const sky = skyOf(snapshot);
  const words = sky && (t.weather.conditions[sky.condition] ?? t.weather.conditions.unknown);
  return {
    date: now.toLocaleDateString(t.locale, { dateStyle: "full" }),
    time: now.toLocaleTimeString(t.locale, { hour: "2-digit", minute: "2-digit" }),
    city: snapshot.weather.place?.name ?? "",
    weather: sky ? `${sky.temperature}C, ${words}` : "",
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
 * How to add a phone. OK disconnects them all, once confirmed, or changes to the
 * address of the focused network card. Back needs no reminder.
 */
export function buildPhone(snapshot: Snapshot, confirming: boolean, t: Messages, card = ""): ScreenView {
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
      action: change ?? { button: t.ok, label: confirming ? text.confirm : text.forget },
      list,
    },
  };
}

/** Shown over everything while the programs are replaced. */
export function buildUpdating({ update }: Snapshot, t: Messages): ScreenView {
  const panel = { title: t.updating.title(update.available), text: t.updating.text, busy: true };
  return { title: "TiviLauncher", hue: 250, note: "", panel };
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

/** An "account" setting signs in or out; the others go through a list of values. */
export type Setting =
  | { id: "language" | "theme" | "layout" | "keyboard" | "chat" | "streams" | "engine" | "model" | "voice" | "saver" | "saverDelay"; values: string[]; value: string }
  | { id: "twitch" | Shelf; account: "unconfigured" | "in" | "out" }
  | { id: "update"; next: "" | "check" | "install" }
  | { id: "saverTry"; trial: true }
  | { id: "apps" | "server" | "city" | "phone" | "feeds" | "stats"; screen: "apps" | "server" | "city" | "phone" | "feeds" | "stats" };

export function settingsOf({ ui, stage, settings, assistant, twitch, jellyfin, youtube, update }: Snapshot, choices: Choices): Setting[] {
  const account = (status: string) =>
    status === "unconfigured" ? status : ["ready", "offline", "loading"].includes(status) ? "in" : "out";
  const models = settings.models ?? [];
  const installable = update.status === "ready" || update.status === "failed";
  const checkable = update.status === "current" || update.status === "offline";
  return [
    { id: "language", values: Object.keys(choices.language), value: ui.language },
    { id: "theme", values: choices.theme, value: ui.theme },
    { id: "layout", values: choices.layout, value: ui.layout },
    { id: "keyboard", values: choices.keyboard, value: ui.keyboard },
    { id: "apps", screen: "apps" },
    { id: "youtube", account: account(youtube.status) },
    { id: "twitch", account: account(twitch.status) },
    { id: "chat", values: ["false", "true"], value: String(settings.chat) },
    { id: "streams", values: streamLanguages, value: settings.streams },
    { id: "server", screen: "server" },
    { id: "jellyfin", account: account(jellyfin.status) },
    { id: "city", screen: "city" },
    { id: "engine", values: ["ollama", "claude"], value: settings.engine },
    // The one in use may be one that is not downloaded.
    { id: "model", values: models.includes(assistant.model) ? models : [assistant.model, ...models], value: assistant.model },
    // The voices only speak French.
    { id: "voice", values: ui.language === "fr" ? [...(settings.voices ?? []), "off"] : ["off"], value: settings.voice },
    { id: "phone", screen: "phone" },
    { id: "feeds", screen: "feeds" },
    { id: "update", next: installable ? "install" : checkable ? "check" : "" },
    { id: "stats", screen: "stats" },
    { id: "saver", values: saverNames, value: saverOf(ui) },
    { id: "saverDelay", values: saverDelays.map(String), value: String(delayOf(ui)) },
    // Never over an application, which has a picture of its own.
    ...(saverOf(ui) === "off" || stage?.layer ? [] : [{ id: "saverTry", trial: true } as const]),
  ];
}

/** The value after or before the current one. An unknown one gives the first. */
export function step(values: string[], value: string, by: 1 | -1): string {
  const index = values.indexOf(value);
  return values[index < 0 ? 0 : (index + by + values.length) % values.length]!;
}

export function buildSettings(snapshot: Snapshot, choices: Choices, focused: number, confirming: boolean, t: Messages): SettingsView {
  const text = t.settings;
  const { update } = snapshot;
  const { apps, server } = snapshot.settings;
  const word = (setting: Setting): string => {
    if (setting.id === "apps") return text.appCount(apps.filter(({ hidden }) => !hidden).length, apps.length);
    if (setting.id === "city") return snapshot.weather.place?.name ?? text.noCity;
    if (setting.id === "feeds") return text.appCount((snapshot.news.feeds ?? []).filter(({ enabled }) => enabled).length, snapshot.news.feeds?.length ?? 0);
    if (setting.id === "phone") return snapshot.phone.enabled ? text.on : text.off;
    if (setting.id === "stats") return text.statsValue;
    if (setting.id === "saver") return text.saverNames[setting.value] ?? setting.value;
    if (setting.id === "saverDelay") return text.minutes(Number(setting.value));
    if ("trial" in setting) return text.tryNow;
    if (setting.id === "server") return server.replace(/^https:\/\//, "") || text.noServer;
    if ("next" in setting) return text.updateState[update.status](update.current, update.available);
    if ("screen" in setting) return "";
    if ("account" in setting) {
      if (setting.account === "in") return text.signedIn;
      return setting.account === "out" ? text.signedOut : text.unconfigured;
    }
    if (setting.id === "language") return choices.language[setting.value] ?? setting.value;
    if (setting.id === "streams") return text.streamLanguages[setting.value] ?? setting.value;
    if (setting.id === "voice") {
      if (snapshot.ui.language !== "fr") return text.voiceLanguage;
      if (!snapshot.settings.voices?.length) return text.voiceMissing;
    }
    if (setting.id === "chat") return setting.value === "true" ? text.yes : text.no;
    return text.names[setting.value] ?? setting.value;
  };
  const action = (setting: Setting): Hint | undefined => {
    if ("trial" in setting) return { button: t.ok, label: text.tryNow };
    if ("screen" in setting) return { button: t.ok, label: setting.id === "stats" ? t.open : text.change };
    // A failure must be read before it is tried again.
    if ("next" in setting) {
      if (!setting.next) return undefined;
      return { button: t.ok, label: setting.next === "install" ? text.install(update.available) : text.check };
    }
    if (!("account" in setting) || setting.account === "unconfigured") return undefined;
    const label = setting.account === "out" ? text.signIn : confirming ? text.confirm : text.signOut;
    return { button: t.ok, label };
  };
  return {
    title: text.title,
    hue: 250, // of no application, and not the red of an error
    note: snapshot.settings.unsaved ? text.unsaved : "",
    items: settingsOf(snapshot, choices).map((setting, i) => ({
      id: setting.id,
      label: text[setting.id],
      value: word(setting),
      choice: "values" in setting,
      action: i === focused ? action(setting) : undefined,
    })),
    focused,
  };
}
