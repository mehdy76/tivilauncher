import { pageHeight } from "../scale.svelte";
import type { Messages } from "../i18n";
import type { Direction } from "../layouts";
import { locate, moveInGrid, type Place } from "../layouts/grid";
import { pick } from "../registry";
import type { Article, Hint, Item, Panel, Screen, Snapshot, Tile, Video } from "../types";
import { itemTile, join, startingPanel, streamTile, videoTile } from "./build";
import en from "./discover.en";
import fr, { type DiscoverTexts } from "./discover.fr";
import type { LiveStream } from "./twitch/api";

export const discoverLanguages: Record<string, DiscoverTexts> = { fr, en };

export const discoverTextsFor = (language: string): DiscoverTexts => pick("language", discoverLanguages, language, "fr");

/** In the order of the page. The rows that have nothing are left out. */
export const rowOrder = ["hero", "resume", "live", "videos", "video-ideas", "news", "item-ideas", "latest", "connect"] as const;
export type RowId = (typeof rowOrder)[number];

/** What OK does. */
export type Act = { kind: "item" | "video" | "stream" | "site"; id: string } | { kind: "screen"; screen: Screen };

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
}

export interface Row {
  id: RowId;
  title: string;
  /** One large picture, pictures, headlines or names. */
  shape: "hero" | "wide" | "lines" | "links";
  choices: Choice[];
}

/** Where the focus is. A row that the user never entered has no place. */
export interface Focus {
  /** "" for the first one. */
  row: RowId | "";
  places: Partial<Record<RowId, Place>>;
}

export const startFocus = (): Focus => ({ row: "", places: {} });

const rowLength = 20;
const headlines = 6;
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
    id: one.id, tile: { id: one.id, name: one.title, title: "", details: join(one.name, age(one.published, now, text)), image: "", progress: 0 },
    act: { kind: "site", id: one.url }, screen: "news", hue: hues.news, ok: text.read, hold: text.hold(text.allNews),
  });

  const resume = first(jellyfin.items.resume).map(film);
  // A picture with a name below has no room for the title of the stream.
  const live = first(twitch.items).map(stream);
  const videos = first([...(youtube.items.recent ?? []), ...(youtube.items.earlier ?? [])]).map(video);
  const videoIdeas = first(youtube.items.suggested).map(video);
  const itemIdeas = first(jellyfin.items.suggested).map(film);
  const latest = first(jellyfin.items.latest).map(film);
  const [article] = news.articles ?? [];
  const top = heroes({ resume, live, videos, itemIdeas, videoIdeas, latest }, snapshot, text);
  // Better than an empty half of a screen, when no service is connected.
  if (top.length === 0 && article) {
    const { tile, ...rest } = headline(article);
    top.push({ ...rest, id: `news:${article.id}`, tile: { ...tile, title: article.summary, image: article.image }, kicker: text.rows.news });
  }

  const lines: Row[] = [
    { id: "hero", title: "", shape: "hero", choices: top },
    { id: "resume", title: text.rows.resume, shape: "wide", choices: resume },
    { id: "live", title: text.rows.live, shape: "wide", choices: live.map((one) => ({ ...one, tile: { ...one.tile, title: "" } })) },
    { id: "videos", title: text.rows.videos, shape: "wide", choices: videos },
    { id: "video-ideas", title: text.rows["video-ideas"], shape: "wide", choices: videoIdeas },
    { id: "news", title: text.rows.news, shape: "lines", choices: (news.articles ?? []).slice(0, headlines).map(headline) },
    { id: "item-ideas", title: text.rows["item-ideas"], shape: "wide", choices: itemIdeas },
    { id: "latest", title: text.rows.latest, shape: "wide", choices: latest },
    { id: "connect", title: text.rows.connect, shape: "links", choices: links(snapshot, hues, text) },
  ];
  return lines.filter(({ choices }) => choices.length > 0);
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
    if (!app || !word || items?.length) return [];
    const tile = { id, name: word(app.name), title: "", details: "", image: "", progress: 0 };
    return [{ id, tile, act: { kind: "screen", screen: id }, screen: id, hue: hues[id], ok: text.open, hold: "" } satisfies Choice];
  });
}

/** What replaces the large picture when no service has anything. */
export function buildMessage(snapshot: Snapshot, rows: Row[]): Panel | undefined {
  if (rows.some(({ id }) => id !== "connect")) return undefined;
  const text = discoverTextsFor(snapshot.ui.language);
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
  const rank = rowOrder.indexOf(focus.row);
  const index = rows.findIndex(({ id }) => rowOrder.indexOf(id) >= rank);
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
  return to < rows.length ? { ...left, row: rows[to]!.id } : left;
}

/** In pixels of the 1080p page. The first row ends the screen when the large picture has the focus. */
const heights = { hero: 690, wide: 416, lines: 424, links: 230 };
const bottom = (): number => pageHeight() - 30;

/**
 * Top of each row for the focused one to be under the clock and the tabs, or
 * under an application in a corner. The last rows stop at the bottom of the screen.
 */
export function placeRows(rows: Pick<Row, "shape">[], focused: number, anchor: number): number[] {
  // A message takes the place of the large picture.
  let top = rows[0]?.shape === "hero" ? 0 : heights.hero;
  const tops = rows.map(({ shape }) => {
    const at = top;
    top += heights[shape];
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
  message?: Panel;
  note: string;
  /** Name of the button. */
  ok: string;
  /** What OK does, and holding it. */
  hints: Hint[];
}
