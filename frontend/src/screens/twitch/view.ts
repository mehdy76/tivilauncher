import { pageHeight, pageWidth } from "../../scale.svelte";
import type { Messages } from "../../i18n";
import type { Hint, KeyboardView, Panel, ScreenView, Tile } from "../../types";
import { buildEntry, streamTile } from "../build";
import type { Category, Clip, FollowedChannel, FoundChannel, LiveStream, Video } from "./api";
import type { Feed } from "./feed.svelte";
import { maxMessage, smallColumns, streamColumns, tabs, type ChannelPage, type ChatPage, type ResultsPage, type Tab, type TwitchPages } from "./pages.svelte";
import type { TwitchTexts } from "./texts";

/** The shape of the pictures: videos, box arts and avatars. */
export type Shape = "wide" | "tall" | "round";

export interface GridView {
  shape: Shape;
  columns: number;
  /** The first row shown. */
  row: number;
  /** Only those near what is shown, with their place in the list. */
  tiles: { tile: Tile; index: number }[];
  /** -1 when the focus is elsewhere. */
  focused: number;
  /** On the picture that has the focus: what else it does. */
  hint?: string;
}

export interface RowView {
  id: number;
  title: string;
  /** Said instead of the tiles. */
  text: string;
  shape: Shape;
  /** The first tile shown. */
  shift: number;
  tiles: { tile: Tile; index: number }[];
  focused: number;
}

export interface ChannelView {
  avatar: string;
  name: string;
  live: boolean;
  state: string;
  title: string;
  game: string;
  followed: string;
  warning: string;
  description: string;
  actions: { id: string; label: string }[];
  /** -1 when the focus is in the rows. */
  focused: number;
  rows: RowView[];
}

export interface TwitchPagesView extends ScreenView {
  /** Changes with what is shown, for it to slide in. */
  key: string;
  tabs?: { items: { id: Tab; label: string }[]; selected: Tab; focused: boolean };
  /** Shown instead of the content, under the tabs. */
  message?: Panel;
  grid?: GridView;
  rows?: RowView[];
  channel?: ChannelView;
  /** What is chosen goes next to what plays, or replaces it. */
  adding?: { title: string; hints: Hint[] };
}

const gridRows = (): number => Math.max(1, Math.floor((pageHeight() - 156) / 446));
/** Drawn before and after what is shown: it takes time to slide. */
const spareRows = 2;
const spareTiles = 3;
const wideFit = (): number => Math.floor(pageWidth() / 480);
const smallFit = (): number => Math.floor(pageWidth() / 320);
/** What fits next to the clock. */
const titleLength = 42;

const join = (...parts: string[]): string => parts.filter(Boolean).join(" · ");
const cut = (text: string): string => ([...text].length > titleLength ? `${[...text].slice(0, titleLength - 1).join("").trimEnd()}…` : text);
const clamp = (value: number, last: number): number => Math.max(0, Math.min(value, last));

const compact = (n: number, t: Messages): string =>
  new Intl.NumberFormat(t.locale, { notation: "compact", maximumFractionDigits: 1 }).format(n);

export function duration(seconds: number): string {
  const whole = Math.round(seconds);
  const two = (n: number) => String(n).padStart(2, "0");
  const minutes = Math.floor(whole / 60);
  return minutes < 60 ? `${minutes}:${two(whole % 60)}` : `${Math.floor(minutes / 60)}:${two(minutes % 60)}:${two(whole % 60)}`;
}

const day = (time: number, t: Messages): string =>
  time ? new Date(time).toLocaleDateString(t.locale, { day: "numeric", month: "short", year: "numeric" }) : "";

const plain = { title: "", details: "", progress: 0 };

function categoryTile({ id, name, boxArt }: Category): Tile {
  return { ...plain, id, name, image: boxArt };
}

function channelTile({ login, name, avatar, live }: FollowedChannel | FoundChannel, game: string, t: Messages, text: TwitchTexts): Tile {
  return { ...plain, id: login, name, title: live ? t.twitch.live : text.channel.offline, details: live ? game : "", image: avatar };
}

function recordTile(item: Video | Clip, t: Messages, text: TwitchTexts["channel"]): Tile {
  const { id, title, thumbnail, seconds, views } = item;
  const at = "creator" in item ? item.created : item.published;
  const by = "creator" in item && item.creator ? text.by(item.creator) : "";
  return {
    ...plain, id, name: title, image: thumbnail,
    title: join(duration(seconds), day(at, t)),
    details: join(text.views(views, compact(views, t)), by),
  };
}

export function buildGrid<T>(feed: Pick<Feed<T>, "items" | "index">, shape: Shape, active: boolean, tile: (item: T) => Tile): GridView {
  const columns = shape === "wide" ? streamColumns() : smallColumns();
  const { items, index } = feed;
  const rows = gridRows();
  // The focused row comes first, unless it is the last of all.
  const row = clamp(Math.floor(index / columns), Math.ceil(items.length / columns) - rows);
  const first = Math.max(0, row - spareRows) * columns;
  const tiles = items.slice(first, (row + rows + spareRows) * columns).map((item, i) => ({ tile: tile(item), index: first + i }));
  return { shape, columns, row, tiles, focused: active ? index : -1 };
}

function buildRow<T>(id: number, title: string, feed: Feed<T>, shape: Shape, active: boolean, text: string, tile: (item: T) => Tile): RowView {
  const fit = shape === "wide" ? wideFit() : smallFit();
  const { items, index } = feed;
  const shift = clamp(index, items.length - fit);
  const first = Math.max(0, shift - spareTiles);
  const tiles = items.slice(first, shift + fit + spareTiles).map((item, i) => ({ tile: tile(item), index: first + i }));
  return { id, title, text: items.length > 0 ? "" : text, shape, shift, tiles, focused: active ? index : -1 };
}

/** What to say about a list with nothing in it, if that is the case. */
function emptyMessage({ items, status }: Pick<Feed<unknown>, "items" | "status">, nothing: { title: string; text: string }, t: Messages, text: TwitchTexts): Panel | undefined {
  if (items.length > 0) return undefined;
  if (status === "failed") return { title: t.twitch.offlineTitle, text: text.failedText, action: { button: t.ok, label: t.retry } };
  return status === "done" ? nothing : { title: text.loading, text: "", busy: true };
}

/** Everything but the keyboard, which lies over it. */
export function buildPages(pages: TwitchPages, hue: number, note: string, t: Messages, text: TwitchTexts): TwitchPagesView {
  const view = buildPage(pages, hue, note, t, text);
  if (!pages.adding) return view;
  const { title, ok, back } = pages.leaving ? text.leaving : pages.replacing ? text.replacing : text.adding;
  const hints = [
    ...(pages.stream ? [{ button: t.ok, label: pages.onPlaying ? t.multitask.swap : ok }] : []),
    { button: t.back, label: pages.page ? text.goBack : back },
  ];
  return { ...view, adding: { title, hints } };
}

/** The side that the focus needs, for a small picture above the page not to hide it. */
export function neededSide({ grid }: TwitchPagesView): "" | "left" | "right" {
  if (!grid || grid.focused < 0 || Math.floor(grid.focused / grid.columns) === grid.row) return "";
  const column = grid.focused % grid.columns;
  if (column / grid.columns < 0.33) return "left";
  return (column + 1) / grid.columns > 0.67 ? "right" : "";
}

function buildPage(pages: TwitchPages, hue: number, note: string, t: Messages, text: TwitchTexts): TwitchPagesView {
  const page = pages.stack.findLast((page) => page.kind !== "search" && page.kind !== "chat");
  const top = pages.page;
  const said = (feed?: Pick<Feed<unknown>, "items" | "status">, failed = false) =>
    (pages.playFailed ? text.playFailed : "") || note || (failed ? text.channel.failed : "") ||
    (feed?.status === "failed" && feed.items.length > 0 ? text.moreFailed : "");
  if (top?.kind === "chat" && top.state === "sign-in") {
    const { signInTitle: title, signInText, signIn } = text.chat;
    const message = { title, text: signInText, action: { button: t.ok, label: signIn } };
    return { key: `sign-in${top.id}`, title: cut(text.chat.title(top.name)), hue, note: said(), message };
  }
  if (!page) {
    const { feed, tab } = pages;
    return {
      key: tab, title: "Twitch", hue, note: said(feed),
      tabs: { items: tabs.map((id) => ({ id, label: text.tabs[id] })), selected: tab, focused: pages.onTabs },
      message: tabMessage(pages, t, text),
      grid: tabGrid(pages, t, text),
    };
  }
  const key = `${page.kind}${page.id}`;
  if (page.kind === "category") {
    const { streams, category } = page;
    const nothing = { ...text.empty.category, action: { button: t.back, label: text.goBack } };
    const message = emptyMessage(streams, nothing, t, text);
    const grid = message ? undefined : { ...buildGrid(streams, "wide", true, (stream) => streamTile(stream, t)), hint: text.hold };
    return { key, title: cut(category.name), hue, note: said(streams), message, grid };
  }
  if (page.kind === "results") {
    const message = resultsMessage(page, t, text);
    return { key, title: cut(text.search.results(page.text)), hue, note: said(), message, rows: message ? undefined : resultRows(page, t, text) };
  }
  return { key, title: cut(page.known.name), hue, note: said(undefined, page.incomplete), channel: buildChannel(page, t, text) };
}

function tabMessage({ tab, feed }: TwitchPages, t: Messages, text: TwitchTexts): Panel | undefined {
  if (tab === "search" || !feed) {
    return { title: text.search.title, text: text.search.text, action: { button: t.ok, label: text.search.open } };
  }
  const nothing = tab === "following" ? { title: t.twitch.nobody, text: t.twitch.nobodyText } : text.empty[tab];
  return emptyMessage(feed, nothing, t, text);
}

function tabGrid(pages: TwitchPages, t: Messages, text: TwitchTexts): GridView | undefined {
  const active = !pages.onTabs;
  if (!pages.feed?.items.length) return undefined;
  const stream = (item: LiveStream) => streamTile(item, t);
  switch (pages.tab) {
    case "categories":
      return buildGrid(pages.categories, "tall", active, categoryTile);
    case "channels":
      return buildGrid(pages.channels, "round", active, (channel) => channelTile(channel, channel.live?.game ?? "", t, text));
    case "live":
      return { ...buildGrid(pages.live, "wide", active, stream), hint: text.hold };
    default:
      return { ...buildGrid(pages.following, "wide", active, stream), hint: text.hold };
  }
}

function resultsMessage(page: ResultsPage, t: Messages, text: TwitchTexts): Panel | undefined {
  const { none, noneText, searching, edit } = text.search;
  if (page.status === "loading") return { title: searching, text: "", busy: true };
  if (page.status === "failed") return { title: t.twitch.offlineTitle, text: text.failedText, action: { button: t.ok, label: t.retry } };
  return page.empty ? { title: none, text: noneText, action: { button: t.ok, label: edit } } : undefined;
}

function resultRows(page: ResultsPage, t: Messages, text: TwitchTexts): RowView[] {
  return [
    buildRow(0, text.search.channels, page.channels, "round", page.row === 0, "", (channel) => channelTile(channel, channel.game, t, text)),
    buildRow(1, text.search.categories, page.categories, "tall", page.row === 1, "", categoryTile),
  ].filter(({ tiles }) => tiles.length > 0);
}

function buildChannel(page: ChannelPage, t: Messages, { channel: text, loading }: TwitchTexts): ChannelView {
  const { known, details, live, row } = page;
  const viewers = details?.live?.viewers ?? known.viewers;
  const started = details?.live?.started || known.started;
  const since = started ? text.since(new Date(started).toLocaleTimeString(t.locale, { hour: "2-digit", minute: "2-digit" })) : "";
  const audience = viewers === undefined ? "" : t.twitch.viewers(viewers, compact(viewers, t));
  const followed = details?.followed ?? known.followed;
  const said = (feed: Feed<Video> | Feed<Clip>, nothing: string) =>
    feed.status === "done" ? nothing : feed.status === "failed" || page.failed ? text.rowFailed : loading;
  return {
    avatar: details?.avatar || known.avatar,
    name: known.name,
    live,
    state: live ? join(t.twitch.live, audience, since) : text.offline,
    title: details?.live?.title || details?.title || known.title,
    game: details?.live?.game || details?.game || known.game,
    followed: followed === undefined ? "" : followed ? text.followed : text.notFollowed,
    warning: details?.mature || known.mature ? text.mature : "",
    description: details?.description ?? "",
    actions: page.actions.map((id) => ({ id, label: text.actions[id] })),
    focused: row === 0 ? page.actionIndex : -1,
    rows: [
      buildRow<Video>(1, text.videos, page.videos, "wide", row === 1, said(page.videos, text.noVideos), (video) => recordTile(video, t, text)),
      buildRow<Clip>(2, text.clips, page.clips, "wide", row === 2, said(page.clips, text.noClips), (clip) => recordTile(clip, t, text)),
    ],
  };
}

/** The keyboard, for a search or a message. */
export function buildTyping(pages: TwitchPages, hue: number, t: Messages, text: TwitchTexts): KeyboardView {
  const page = pages.page;
  const line = { ...buildEntry(pages.entry, t), hue };
  if (page?.kind === "chat") {
    return { ...line, title: cut(text.chat.title(page.name)), placeholder: text.chat.placeholder, ...chatMessage(page, text) };
  }
  const { title, placeholder, hint, short } = text.search;
  const alert = page?.kind === "search" && page.short;
  return { ...line, title, placeholder, message: alert ? short : hint, alert };
}

function chatMessage({ state, entry }: ChatPage, { chat }: TwitchTexts): { message: string; alert: boolean } {
  switch (state) {
    case "":
      return { message: [...entry.value].length >= maxMessage ? chat.full : chat.hint, alert: false };
    case "sending":
    case "sent":
      return { message: chat[state as "sending" | "sent"], alert: false };
    case "empty":
    case "failed":
      return { message: chat[state as "empty" | "failed"], alert: true };
    default: {
      const known = Object.hasOwn(chat.refusals, state) ? (state as keyof typeof chat.refusals) : "unknown";
      return { message: chat.refusals[known], alert: true };
    }
  }
}
