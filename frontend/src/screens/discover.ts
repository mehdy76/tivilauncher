import { pageHeight } from "../scale.svelte";
import type { Messages } from "../i18n";
import type { Direction } from "../layouts";
import { locate, moveInGrid, type Place } from "../layouts/grid";
import type { Room } from "../layouts/mosaic/geometry";
import { modules } from "../modules";
import type { Module, ModuleRow } from "../modules/module";
import { pick } from "../registry";
import type { Article, Hint, Item, ModuleId, Panel, Screen, Snapshot, Tile, Video } from "../types";
import { itemTile, join, startingPanel, streamTile, videoTile } from "./build";
import en from "./discover.en";
import fr, { type DiscoverTexts } from "./discover.fr";
import type { LiveStream } from "./twitch/api";

export const discoverLanguages: Record<string, DiscoverTexts> = { fr, en };

export const discoverTextsFor = (language: string): DiscoverTexts => pick("language", discoverLanguages, language, "fr");

const coreRows = ["hero", "resume", "live", "videos", "video-ideas", "news", "item-ideas", "latest", "connect"] as const;
export type CoreRowId = (typeof coreRows)[number];
export type RowId = CoreRowId | ModuleRow["id"];

const moduleRows = (): { module: Module; row: ModuleRow }[] => modules.flatMap((module) => (module.discover ?? []).map((row) => ({ module, row })));

/** In the order of the page. The rows that have nothing are left out. */
export const rowOrder = (): RowId[] =>
  coreRows.flatMap((id) => [...moduleRows().filter(({ row }) => row.before === id).map(({ row }) => row.id), id]);

const namesOf = (off = ""): string[] => off.split(",").filter(Boolean);

/** Whether the user wants it. */
export const isOn = (off: string | undefined, id: string): boolean => !namesOf(off).includes(id);

/** What to keep once a row is turned on or off. Names that are not known here stay: they may be of another version. */
export const turned = (off: string | undefined, id: string): string =>
  (isOn(off, id) ? [...namesOf(off), id] : namesOf(off).filter((name) => name !== id)).join();

/** Every row for the settings, with why it has nothing to show, if its service is not set up. */
export function rowWords(id: RowId, snapshot: Snapshot, t: Messages): { title: string; missing: string } {
  const own = moduleRows().find(({ row }) => row.id === id)?.row;
  if (own) return { title: own.title(t), missing: own.missing(snapshot, t) };
  const text = discoverTextsFor(snapshot.ui.language);
  const service = serviceOf(id as CoreRowId);
  const absent = service && ["unconfigured", "signed-out", "code"].includes(snapshot[service].status);
  const noNews = id === "news" && !snapshot.news.feeds?.some(({ enabled }) => enabled);
  return { title: text.rows[id as CoreRowId], missing: absent ? text.missing(services[service]) : noNews ? text.noFeeds : "" };
}

const services = { youtube: "YouTube", twitch: "Twitch", jellyfin: "Jellyfin" };
/** What each service has in the page. */
const rowsOfService: Record<keyof typeof services, CoreRowId[]> = { youtube: ["videos", "video-ideas"], twitch: ["live"], jellyfin: ["resume", "item-ideas", "latest"] };
const serviceOf = (id: CoreRowId) => (Object.keys(services) as (keyof typeof services)[]).find((service) => rowsOfService[service].includes(id));

/** What OK does. */
export type Act = { kind: "item" | "video" | "stream" | "site"; id: string } | { kind: "screen"; screen: Screen } | { kind: "entry"; module: ModuleId; id: string };

/** What a line tells besides its words. */
export interface Mark {
  /** Stroked on a 24 x 24 grid. Its meaning is in the words as well. */
  sign: string;
  alert: boolean;
  /** At the end of the line. */
  value: string;
  /** 0 to 1, a bar under the value. */
  progress?: number;
}

/** Something that can have the focus. */
export interface Choice {
  /** Of its own in the row. */
  id: string;
  tile: Tile;
  act: Act;
  /** What holding OK opens. */
  screen: Screen;
  hue: number;
  ok: string;
  hold: string;
  /** At the top of the page: why this one. */
  kicker?: string;
  mark?: Mark;
}

export interface Row {
  id: RowId;
  title: string;
  /** For a list of the rows, next to the icon of the service. */
  short: string;
  /** One large picture, pictures, headlines or names. */
  shape: "hero" | "wide" | "lines" | "links";
  choices: Choice[];
}

/** Where the focus is. A row that the user never entered has no place. */
export interface Focus {
  /** "" for the first one. */
  row: RowId | "";
  places: Partial<Record<RowId, Place>>;
  /** In the choices of the row rather than on its name, for a layout that lists the names. */
  inside?: boolean;
}

/** Where the focus is on the page as it is drawn. */
export interface Spot {
  row: number;
  index: number;
  inside: boolean;
}

/** How a layout of the home screen shows Discover, when it has its own way. */
export interface DiscoverLayout {
  /** The rows as it draws them. */
  arrange(rows: Row[]): Row[];
  /** Where an arrow leads: the same spot at an end, unless it is one of the tabs. */
  move(rows: Row[], at: Spot, direction: Direction, room: Room): Spot | "tabs" | "apps";
  /** The names of the rows can have the focus: OK goes from one to its choices. */
  lists?: boolean;
  /** Its page goes sideways: the wheel of the mouse as well. */
  sideways?: boolean;
}

export const startFocus = (): Focus => ({ row: "", places: {} });

const rowLength = 20;
const newsLength = 6;
const lineColumns = 2;

/** Everything the page can offer now. Without any choice, see buildMessage. */
export function buildRows(snapshot: Snapshot, now: Date, t: Messages): Row[] {
  const text = discoverTextsFor(snapshot.ui.language);
  const { jellyfin, youtube, twitch, news } = snapshot;
  const hue = (id: string, fallback: number) => snapshot.apps.find((app) => app.source === id || app.view === id)?.hue ?? fallback;
  const hues = { jellyfin: hue("jellyfin", 295), youtube: hue("youtube", 25), twitch: hue("twitch", 325), news: hue("news", 100) };

  const film = (item: Item): Choice => ({
    id: item.id, tile: itemTile(item, t), act: { kind: "item", id: item.id }, screen: "jellyfin", hue: hues.jellyfin,
    ok: item.progress > 0 ? text.resume : text.watch, hold: text.hold("Jellyfin"),
  });
  const video = (one: Video): Choice => ({
    id: one.id, tile: videoTile(one, t), act: { kind: "video", id: one.id }, screen: "youtube", hue: hues.youtube,
    ok: text.watch, hold: text.hold("YouTube"),
  });
  const stream = (one: LiveStream): Choice => ({
    id: one.login, tile: streamTile(one, t), act: { kind: "stream", id: one.login }, screen: "twitch", hue: hues.twitch,
    ok: text.watch, hold: text.hold("Twitch"),
  });
  const headline = (one: Article): Choice => ({
    id: one.id, tile: { id: one.id, name: one.title, title: "", details: join(one.name, age(one.published, now, text)), image: one.image, progress: 0 },
    act: { kind: "site", id: one.url }, screen: "news", hue: hues.news, ok: text.read, hold: text.hold(text.allNews),
  });

  const on = (id: RowId) => isOn(snapshot.ui.discoverOff, id);
  /** A row that is turned off gives nothing to the top of the page either. */
  const kept = (id: RowId, choices: Choice[]) => (on(id) ? choices : []);
  const resume = kept("resume", first(jellyfin.items.resume).map(film));
  // A picture with a name below has no room for the title of the stream.
  const live = kept("live", first(twitch.items).map(stream));
  const videos = kept("videos", first([...(youtube.items.recent ?? []), ...(youtube.items.earlier ?? [])]).map(video));
  const videoIdeas = kept("video-ideas", first(youtube.items.suggested).map(video));
  const itemIdeas = kept("item-ideas", first(jellyfin.items.suggested).map(film));
  const latest = kept("latest", first(jellyfin.items.latest).map(film));
  const headlines = kept("news", (news.articles ?? []).slice(0, newsLength).map(headline));
  const article = headlines.length ? news.articles?.[0] : undefined;
  const top = heroes({ resume, live, videos, itemIdeas, videoIdeas, latest }, snapshot, text);
  // Better than an empty half of a screen, when no service is connected.
  if (top.length === 0 && article) {
    const { tile, ...rest } = headline(article);
    top.push({ ...rest, id: `news:${article.id}`, tile: { ...tile, title: article.summary, image: article.image }, kicker: text.rows.news });
  }

  const lines: Omit<Row, "short">[] = [
    { id: "hero", title: "", shape: "hero", choices: kept("hero", top) },
    { id: "resume", title: text.rows.resume, shape: "wide", choices: resume },
    { id: "live", title: text.rows.live, shape: "wide", choices: live.map((one) => ({ ...one, tile: { ...one.tile, title: "" } })) },
    { id: "videos", title: text.rows.videos, shape: "wide", choices: videos },
    { id: "video-ideas", title: text.rows["video-ideas"], shape: "wide", choices: videoIdeas },
    { id: "news", title: text.rows.news, shape: "lines", choices: headlines },
    { id: "item-ideas", title: text.rows["item-ideas"], shape: "wide", choices: itemIdeas },
    { id: "latest", title: text.rows.latest, shape: "wide", choices: latest },
    { id: "connect", title: text.rows.connect, shape: "links", choices: kept("connect", links(snapshot, hues, text)) },
  ];
  for (const { module, row } of moduleRows()) {
    if (on(row.id)) lines.push({ id: row.id, title: row.title(t), shape: row.shape, choices: entriesOf(module, row, snapshot, now, t) });
  }
  const order = rowOrder();
  const names: Partial<Record<RowId, string>> = { ...text.rows, ...text.short };
  for (const { row } of moduleRows()) names[row.id] = row.short?.(t);
  return lines
    .filter(({ choices }) => choices.length > 0)
    .sort((a, b) => order.indexOf(a.id) - order.indexOf(b.id))
    .map((row) => ({ ...row, short: names[row.id] ?? row.title }));
}

function entriesOf({ id: module, hue }: Module, row: ModuleRow, snapshot: Snapshot, now: Date, t: Messages): Choice[] {
  const app = snapshot.apps.find(({ view }) => view === module);
  const hold = discoverTextsFor(snapshot.ui.language).hold(app?.name ?? row.name);
  return row.entries(snapshot, now, t).slice(0, rowLength).map((entry) => ({
    ...entry, id: entry.tile.id, act: { kind: "entry", module, id: entry.tile.id }, screen: module, hue: app?.hue ?? hue, hold,
  }));
}

/** Without what a server may give twice: the entries of a row are known by their id. */
function first<T extends { id: string } | { login: string }>(list: T[] | null): T[] {
  const key = (one: T) => ("login" in one ? one.login : one.id);
  const seen = new Set<string>();
  return (list ?? []).filter((one) => !seen.has(key(one)) && seen.add(key(one))).slice(0, rowLength);
}

/**
 * The best thing to do right now, then one of each other kind: what was started,
 * who is live, what is new. An idea only fills an evening without any of these.
 */
function heroes(from: Record<"resume" | "live" | "videos" | "itemIdeas" | "videoIdeas" | "latest", Choice[]>, { youtube }: Snapshot, text: DiscoverTexts): Choice[] {
  const { kickers } = text;
  const of = (kind: string, choice: Choice | undefined, kicker: string): Choice[] =>
    choice ? [{ ...choice, tile: { ...choice.tile, image: larger(choice.tile.image) }, id: `${kind}:${choice.id}`, kicker }] : [];
  const recent = youtube.items.recent?.length ? from.videos[0] : undefined;
  const now = [
    ...of("resume", from.resume[0], kickers.resume),
    ...of("live", from.live[0], kickers.live),
    ...of("video", recent, kickers.video),
  ];
  if (now.length > 0) return now;
  return of("idea", from.itemIdeas[0] ?? from.latest[0] ?? from.videoIdeas[0] ?? from.videos[0], kickers.idea);
}

/** The same picture for half a screen, from those who draw it at any size. */
const larger = (image: string): string =>
  image.replace("fillHeight=360&fillWidth=640", "fillHeight=720&fillWidth=1280").replace(/-440x248(?=\.jpg)/, "-1280x720");

/** One discreet entry for each service that has nothing to show, and whose application was not hidden. */
function links(snapshot: Snapshot, hues: Record<"jellyfin" | "youtube" | "twitch", number>, text: DiscoverTexts): Choice[] {
  const services = [
    { id: "youtube", items: snapshot.youtube.items.recent ?? snapshot.youtube.items.earlier },
    { id: "twitch", items: snapshot.twitch.items },
    { id: "jellyfin", items: snapshot.jellyfin.items.resume ?? snapshot.jellyfin.items.latest },
  ] as const;
  return services.flatMap(({ id, items }) => {
    const app = snapshot.apps.find(({ source, view }) => source === id || view === id);
    const words = { unconfigured: text.setup, "signed-out": text.connect, code: text.connect, offline: text.silent, refused: text.refused } as Record<string, (name: string) => string>;
    const word = words[snapshot[id].status];
    // Nor for a service whose rows are all turned off.
    if (!app || !word || items?.length || !rowsOfService[id].some((row) => isOn(snapshot.ui.discoverOff, row))) return [];
    const tile = { id, name: word(app.name), title: "", details: "", image: "", progress: 0 };
    return [{ id, tile, act: { kind: "screen", screen: id }, screen: id, hue: hues[id], ok: text.open, hold: "" } satisfies Choice];
  });
}

/** What replaces the large picture when no service has anything. */
export function buildMessage(snapshot: Snapshot, rows: Row[]): Panel | undefined {
  if (rows.some(({ id }) => id !== "connect")) return undefined;
  const text = discoverTextsFor(snapshot.ui.language);
  const { discoverOff } = snapshot.ui;
  // The large picture only shows what others have, and the services to connect are not content.
  if (!rowOrder().some((id) => id !== "hero" && id !== "connect" && isOn(discoverOff, id))) return { title: text.allOff, text: text.allOffText };
  const { jellyfin, youtube, twitch, news } = snapshot;
  if ([jellyfin, youtube, twitch, news].some(({ status }) => status === "loading")) return { title: text.loading, text: "", busy: true };
  return { title: text.nothing, text: rows.length > 0 ? text.connectText : text.nothingText };
}

/** Something was chosen and is on its way. */
export function buildOpening({ apps, twitch }: Snapshot, t: Messages): { hue: number; panel: Panel } | undefined {
  const app = apps.find(({ status }) => status === "starting");
  if (app) return { hue: app.hue, panel: startingPanel(app.name, t) };
  const { status, channel } = twitch.player;
  if (status !== "starting") return undefined;
  const name = twitch.items?.find(({ login }) => login === channel)?.name ?? channel;
  return { hue: apps.find(({ view }) => view === "twitch")?.hue ?? 325, panel: startingPanel(name || "Twitch", t) };
}

/** Why the last choice did not start, or "". */
export function failureOf({ apps, twitch }: Snapshot, t: Messages): string {
  const app = apps.find(({ status, source }) => status === "error" && source);
  if (app) return t.errors[app.reason || "launch-failed"](app.name);
  const { status, reason } = twitch.player;
  return status === "error" ? t.errors[reason || "launch-failed"]("Twitch") : "";
}

/** How long ago, or "" for a date that says nothing. */
export function age(published: string, now: Date, text: DiscoverTexts): string {
  const minutes = Math.floor((now.getTime() - Date.parse(published)) / 60_000);
  if (Number.isNaN(minutes)) return "";
  if (minutes < 60) return text.minutes(Math.max(0, minutes));
  return minutes < 24 * 60 ? text.hours(Math.floor(minutes / 60)) : text.days(Math.floor(minutes / 1440));
}

/** The row that has the focus. When its own is gone, the next one, or else the last. */
export function rowAt(rows: Row[], focus: Focus): number {
  if (!focus.row) return 0;
  const order = rowOrder();
  const rank = order.indexOf(focus.row);
  const index = rows.findIndex(({ id }) => order.indexOf(id) >= rank);
  return Math.max(0, index < 0 ? rows.length - 1 : index);
}

export function choiceAt({ id, choices }: Row, { places }: Focus): number {
  return locate(choices.map((choice) => choice.id), places[id] ?? { id: "", index: 0 });
}

/** The focus on a choice, which it will follow. */
export function focusOn(rows: Row[], focus: Focus, row: number, index: number): Focus {
  const { id, choices } = rows[row]!;
  return { row: id, places: { ...focus.places, [id]: { id: choices[index]?.id ?? "", index } } };
}

/** Where an arrow leads: "tabs" above the first row, "apps" past the right end of one. */
export function moveFocus(rows: Row[], focus: Focus, direction: Direction): Focus | "tabs" | "apps" {
  const at = rowAt(rows, focus);
  const row = rows[at];
  if (!row) return "tabs";
  const index = choiceAt(row, focus);
  const columns = row.shape === "lines" ? lineColumns : row.choices.length;
  const next = moveInGrid(index, row.choices.length, columns, direction);
  if (next === index && direction === "right") return "apps";
  if (next !== index || direction === "left" || direction === "right") return focusOn(rows, focus, at, next);
  const to = at + (direction === "up" ? -1 : 1);
  if (to < 0) return "tabs";
  // What the focus leaves is remembered, to come back to it.
  const left = focusOn(rows, focus, at, index);
  return to < rows.length ? focusOn(rows, left, to, choiceAt(rows[to]!, left)) : left;
}

/** In pixels of the 1080p page. The first row ends the screen when the large picture has the focus. */
const heights = { hero: 690, wide: 416, lines: 424, links: 230 };
const bottom = (): number => pageHeight() - 30;
const lineRows = 3;
const lineStep = 112;

/** Less when there are few lines. */
const heightOf = ({ shape, choices }: Pick<Row, "shape"> & { choices?: Choice[] }): number =>
  heights[shape] - (shape === "lines" && choices ? Math.max(0, lineRows - Math.ceil(choices.length / lineColumns)) * lineStep : 0);

/**
 * Top of each row for the focused one to be under the clock and the tabs, or
 * under an application in a corner. The last rows stop at the bottom of the screen.
 */
export function placeRows(rows: (Pick<Row, "shape"> & { choices?: Choice[] })[], focused: number, anchor: number, message = false): number[] {
  // A message takes the place of the large picture. Without any of them, the rows start under the tabs.
  let top = rows[0]?.shape === "hero" ? 0 : message ? heights.hero : anchor;
  const tops = rows.map((row) => {
    const at = top;
    top += heightOf(row);
    return at;
  });
  if (focused === 0) return tops;
  const scroll = Math.max(0, Math.min(tops[focused]! - anchor, top - bottom()));
  return tops.map((at) => at - scroll);
}

export interface DiscoverView {
  rows: (Row & { focused: number })[];
  /** -1 when the tabs have the focus. */
  row: number;
  /** The one that shows, also then. */
  chosen: number;
  /** See Focus. */
  inside: boolean;
  /** Up leads to the tabs. */
  atTop: boolean;
  message?: Panel;
  note: string;
  /** Name of the button. */
  ok: string;
  /** What OK does, and holding it. */
  hints: Hint[];
}
