import type { Messages } from "../../i18n";
import { confirmation, buildEntry, join } from "../../screens/build";
import type { Entry } from "../../screens/entry.svelte";
import type { Card, FactForAssistant, KeyboardView, ListView, Panel, Row, Snapshot } from "../../types";
import { bare, sameServer } from "./address";
import { signOf } from "./icons";
import { clockText, durationText, momentText, percentText, sizeText, speedText } from "./measures";
import { qbittorrentTextsFor } from "./texts";
import { titleOf } from "./titles";
import type { ConnectResult, DetailsView, FilterId, FilterView, QBittorrentSnapshot, Torrent, TorrentAction, TorrentRow, TorrentState, TorrentsView } from "./types";

/** When its tile is hidden. */
export const hue = 260;

const hueOf = ({ apps }: Snapshot): number => apps.find(({ view }) => view === "qbittorrent")?.hue ?? hue;

/** Someone has to do something. */
const isBroken = ({ state }: Torrent): boolean => state === "error" || state === "missing";
const isPaused = ({ state }: Torrent): boolean => state === "paused";
export const isFinished = ({ state, progress }: Torrent): boolean => state === "seeding" || state === "done" || (state === "unknown" && progress >= 1);
const isUnfinished = (torrent: Torrent): boolean => !isFinished(torrent) && !isBroken(torrent);

/** In the order of the screen. A paused one stays in progress, for its row not to leave under the finger that paused it. */
const filters: Record<FilterId, (torrent: Torrent) => boolean> = {
  all: () => true,
  active: isUnfinished,
  finished: isFinished,
  attention: (torrent) => isBroken(torrent) || torrent.state === "stalled",
};
export const filterIds = Object.keys(filters) as FilterId[];

/** Empty ones are left out, except the first one and the one that shows. */
export function filtersOf(torrents: Torrent[], current: FilterId): { id: FilterId; count: number }[] {
  return filterIds
    .map((id) => ({ id, count: torrents.filter(filters[id]).length }))
    .filter(({ id, count }) => count > 0 || id === "all" || id === current);
}

/** Neither speed nor progress counts, nor what changes with them: a row must stay where the eye left it. */
const ranks: Record<TorrentState, number> = {
  error: 0, missing: 0, downloading: 1, metadata: 1, stalled: 1, checking: 1, moving: 1, unknown: 1, queued: 2, paused: 2, seeding: 3, done: 3,
};
const rankOf = (torrent: Torrent): number => (isFinished(torrent) ? 3 : ranks[torrent.state] ?? 1);
const timeOf = (torrent: Torrent): number => Date.parse((isFinished(torrent) && torrent.finished) || torrent.added || "") || 0;

/** Problems, then what comes in, what waits and what is finished; the latest first in each. */
export const arranged = (torrents: Torrent[], filter: FilterId = "all"): Torrent[] =>
  torrents.filter(filters[filter]).sort((a, b) => rankOf(a) - rankOf(b) || timeOf(b) - timeOf(a) || (a.id < b.id ? -1 : 1));

/** "tv-sonarr" is a name for programs. */
export function originOf(category: string): string {
  const program = /sonarr|radarr|lidarr|readarr|whisparr|prowlarr/i.exec(category)?.[0].toLowerCase();
  return program ? program.charAt(0).toUpperCase() + program.slice(1) : category;
}

export function rowOf(torrent: Torrent, now: Date, t: Messages): TorrentRow {
  const text = qbittorrentTextsFor(t);
  const { state, progress, eta, down, up, size, category, id, name } = torrent;
  const finished = isFinished(torrent);
  const left = state === "downloading" ? durationText(eta, t) : "";
  return {
    id,
    ...titleOf(name, text.nameless, now),
    sign: finished ? "check" : (signOf[state] ?? "unknown"),
    state: state === "unknown" && finished ? text.states.done : (text.states[state] ?? text.states.unknown),
    alert: filters.attention(torrent),
    finished,
    still: !["downloading", "checking", "moving"].includes(state),
    time: finished ? momentText(torrent.finished, now, t) : left && text.left(left),
    speed: state === "downloading" ? speedText(down, t) : state === "seeding" && up > 0 ? speedText(up, t) : "",
    origin: originOf(category),
    progress: Math.max(0, Math.min(1, progress || 0)),
    percent: finished || state === "missing" ? "" : percentText(progress, t),
    size: size > 0 ? sizeText(size, t) : "",
  };
}

/** How many are in progress. The same number everywhere: that of the filter. */
function progressOf(torrents: Torrent[], t: Messages): { active: string; paused: string } {
  const text = qbittorrentTextsFor(t);
  const unfinished = torrents.filter(isUnfinished);
  const paused = unfinished.filter(isPaused).length;
  if (paused && paused === unfinished.length) return { active: text.paused(paused), paused: "" };
  return { active: text.active(unfinished.length), paused: paused ? text.including(text.paused(paused)) : "" };
}

export interface TorrentsState {
  filter: FilterId;
  focused: number;
}

export function buildTorrents(snapshot: Snapshot, { filter, focused }: TorrentsState, now: Date, t: Messages): TorrentsView {
  const text = qbittorrentTextsFor(t);
  const { torrents, status, down, up, total, updated } = snapshot.qbittorrent;
  const shown = filtersOf(torrents, filter);
  const at = shown.findIndex(({ id }) => id === filter);
  const old = clockText(updated, t);
  const panel = panelOf(snapshot.qbittorrent, t);
  const list = arranged(torrents, filter);
  const back = { button: t.back, label: t.home };
  return {
    title: snapshot.apps.find(({ view }) => view === "qbittorrent")?.name ?? "qBittorrent",
    hue: hueOf(snapshot),
    note: status === "offline" && !panel ? (old ? text.stale(old) : text.staleUnknown) : snapshot.settings.unsaved ? t.settings.unsaved : "",
    ...(panel ? { panel } : {}),
    summary: {
      ...progressOf(torrents, t),
      // Nothing moves that is known of.
      down: status === "offline" ? "" : speedText(down, t),
      up: status === "offline" ? "" : speedText(up, t),
    },
    filters: shown.map(({ id, count }): FilterView => ({ id, count, label: text.filters[id], current: id === filter })),
    before: at > 0,
    after: at < shown.length - 1,
    rows: list.map((torrent) => {
      const row = rowOf(torrent, now, t);
      // How fast it went is not known any more, nor when it ends.
      return status === "offline" ? { ...row, speed: "", time: row.finished ? row.time : "" } : row;
    }),
    focused,
    nothing: list.length ? "" : text.nothingIn[filter],
    hints: list.length ? [{ button: t.ok, label: text.details }, back] : [back],
    filtering: shown.length > 1 ? text.filter : "",
    cut: total > torrents.length ? text.cut(torrents.length, new Intl.NumberFormat(t.locale).format(total)) : "",
  };
}

/** Instead of the list, when there is none to show. */
function panelOf({ status, torrents }: QBittorrentSnapshot, t: Messages): Panel | undefined {
  const text = qbittorrentTextsFor(t);
  const ok = ({ title, text, action }: Record<"title" | "text" | "action", string>): Panel => ({ title, text, action: { button: t.ok, label: action } });
  const back = { button: t.back, label: t.home };
  if (status === "") return ok(text.setup);
  if (status === "refused") return ok(text.refused);
  // It ends by itself, and trying again would make it last.
  if (status === "banned") return { ...text.banned, action: back };
  if (torrents.length > 0) return undefined;
  if (status === "offline") return { ...ok(text.offline), busy: true };
  if (status === "connecting") return { title: text.connecting, text: "", busy: true, action: back };
  return { ...text.empty, action: back };
}

/** A panel hides the list, even if there is one. */
export const isBlocked = (state: QBittorrentSnapshot): boolean => state.status === "banned" || correctionOf(state) !== undefined;

/** Which row of the form a panel leads to, if any. */
export function correctionOf({ status, torrents }: QBittorrentSnapshot): FormRow | undefined {
  if (status === "") return "connect";
  if (status === "refused") return "password";
  return status === "offline" && torrents.length === 0 ? "address" : undefined;
}

/** What can be done with one: it has a single button, that does the opposite once it has worked. */
export function changeOf(torrent: Torrent): { action: "pause" | "resume"; name: "pause" | "resume" | "stop" | "share" | "retry" } {
  if (isBroken(torrent)) return { action: "resume", name: "retry" };
  if (torrent.state === "paused") return { action: "resume", name: "resume" };
  if (torrent.state === "done") return { action: "resume", name: "share" };
  return { action: "pause", name: isFinished(torrent) ? "stop" : "pause" };
}

export interface DetailsState {
  focused: number;
  /** It left qBittorrent meanwhile. */
  gone: boolean;
  busy: boolean;
  problem: "" | "actionFailed" | "actionIgnored";
}

export function buildDetails(torrent: Torrent, { focused, gone, busy, problem }: DetailsState, now: Date, t: Messages): DetailsView {
  const text = qbittorrentTextsFor(t);
  const { state, down, up, eta, size, done, seeds, peers, ratio, added, finished, folder, name } = torrent;
  const row = rowOf(torrent, now, t);
  const { action, name: change } = changeOf(torrent);
  const number = new Intl.NumberFormat(t.locale, { maximumFractionDigits: 2 });
  const tries = ["downloading", "metadata", "stalled"].includes(state);
  const facts = [
    { label: row.finished ? text.facts.sending : text.facts.speed, value: state === "downloading" ? speedText(down, t) : row.finished && up > 0 ? speedText(up, t) : "" },
    { label: text.facts.left, value: state === "downloading" ? durationText(eta, t) : "" },
    { label: text.facts.size, value: row.percent === "" || size <= 0 ? row.size : text.sizes(sizeText(done, t), row.size) },
    { label: text.facts.sharers, value: tries ? text.sharers(seeds, peers) : "" },
    { label: text.facts.ratio, value: row.finished && ratio > 0 ? number.format(ratio) : "" },
    { label: text.facts.origin, value: row.origin },
    { label: text.facts.added, value: momentText(added, now, t) },
    { label: text.facts.finished, value: row.finished ? momentText(finished, now, t) : "" },
  ].filter(({ value }) => value !== "");
  const actions: DetailsView["actions"] = [{ id: "close", label: text.actions.close, busy: false }];
  if (!gone) actions.unshift({ id: action, label: busy ? text.working[change] : text.actions[change], busy });
  return {
    title: row.title,
    name: name.trim() === row.title ? "" : name.trim(),
    row,
    meaning: gone ? text.gone : (text.meanings[state] ?? ""),
    facts,
    folder: folder ? { label: text.facts.folder, value: folder } : undefined,
    actions,
    focused: Math.min(focused, actions.length - 1),
    button: t.ok,
    message: problem && text[problem],
  };
}

/** In the order of the form. */
export type FormRow = "address" | "user" | "password" | "connect" | "forget";

/** What the user has written, which no snapshot changes. */
export interface Draft {
  address: string;
  user: string;
  /** Undefined until one is written. */
  password: string | undefined;
}

/** Of a qBittorrent on this PC, with its own settings. */
export const usualAddress = "localhost:8080";
const usualUser = "admin";

export const draftOf = ({ url, user }: QBittorrentSnapshot): Draft => ({ address: bare(url) || usualAddress, user, password: url ? undefined : "" });

/** Whether the password that is kept still serves. */
export const keeps = ({ address, password }: Draft, { url }: QBittorrentSnapshot): boolean => password === undefined && url !== "" && sameServer(address, url);

/** Whether there was one, which this address cannot have. */
export const lacks = (draft: Draft, state: QBittorrentSnapshot): boolean => draft.password === undefined && draft.user !== "" && !keeps(draft, state);

/** With a password and no name, the one that qBittorrent gives by itself. */
export const userOf = ({ user, password }: Draft): string => user.trim() || (password ? usualUser : "");

export type Outcome = ConnectResult | "checking" | "lost" | "kept";

export interface FormState {
  draft: Draft;
  focused: number;
  outcome: Outcome;
  /** Answer that has the focus, while forgetting waits for one. */
  asking: number | undefined;
}

export const formRows = ({ url }: QBittorrentSnapshot): FormRow[] => ["address", "user", "password", "connect", ...(url ? (["forget"] as const) : [])];

const dots = "••••••••";

export function buildForm(snapshot: Snapshot, { draft, focused, outcome, asking }: FormState, t: Messages): ListView & { tip: string } {
  const { form } = qbittorrentTextsFor(t);
  const rows = formRows(snapshot.qbittorrent);
  const saved = snapshot.qbittorrent.url !== "";
  const password = keeps(draft, snapshot.qbittorrent) ? form.kept : draft.password ? dots : outcome === "refused" || lacks(draft, snapshot.qbittorrent) ? form.again : form.optional;
  const values: Record<FormRow, Omit<Row, "id">> = {
    address: { label: form.address, value: draft.address },
    user: { label: form.user, value: userOf(draft) || form.optional },
    password: { label: form.password, value: password },
    connect: { label: saved ? form.check : form.connect, value: outcome === "checking" ? form.checking : "" },
    forget: { label: form.forget, value: "" },
  };
  const chosen = rows[focused] ?? "address";
  const problem = outcome !== "" && outcome !== "checking";
  return {
    title: form.title,
    hue: hueOf(snapshot),
    note: "",
    rows: rows.map((id) => ({ id, ...values[id], ...(id === chosen && outcome !== "checking" ? { action: id === "connect" || id === "forget" ? t.ok : form.edit } : {}) })),
    focused,
    help: problem ? form.results[outcome] : outcome === "checking" ? form.checking : chosen === "password" && lacks(draft, snapshot.qbittorrent) ? form.elsewhere : form.help[chosen],
    alert: problem,
    tip: form.tip,
    asks: asking === undefined ? undefined : confirmation(form.confirm, asking, t),
  };
}

export type Line = "address" | "user" | "password";

/** The line being typed. Only the last character of a password can be read, for the remote to be of use. */
export function buildLine(entry: Entry | undefined, line: Line, snapshot: Snapshot, t: Messages): KeyboardView {
  const { form } = qbittorrentTextsFor(t);
  const typed = buildEntry(entry, t);
  const characters = [...typed.value];
  return {
    ...typed,
    title: form[line],
    hue: hueOf(snapshot),
    value: line === "password" ? characters.map((character, i) => (i === characters.length - 1 ? character : "•")).join("") : typed.value,
    placeholder: { address: usualAddress, user: usualUser, password: "" }[line],
    message: { address: form.addressHint, user: form.userHint, password: form.passwordHint }[line],
    alert: false,
  };
}

/** What its tile says besides its name. */
export function cardOf(card: Card, snapshot: Snapshot, t: Messages): Card {
  const text = qbittorrentTextsFor(t);
  const { status, torrents, down } = snapshot.qbittorrent;
  if (status === "") return { ...card, action: { button: t.ok, label: text.setup.action } };
  if (status === "refused") return { ...card, message: text.card.refused, badge: t.unavailable, action: { button: t.ok, label: text.refused.action } };
  if (status === "offline" || status === "banned") return { ...card, message: text.card[status], badge: t.unavailable };
  if (status === "connecting" && torrents.length === 0) return card;
  const active = torrents.some(isUnfinished);
  const broken = torrents.filter(isBroken).length;
  const parts = [broken ? text.card.broken(broken) : "", active ? progressOf(torrents, t).active : "", active && down > 0 ? speedText(down, t) : ""].filter(Boolean);
  return { ...card, message: parts.join(", ") || text.card.idle, badge: parts[0] ?? "" };
}

/** How many of them the assistant hears about. */
const told = 5;

/** For the assistant. Titles stay on this PC: a service on the Internet only gets the numbers. */
export function factsOf(snapshot: Snapshot, t: Messages): FactForAssistant[] {
  const text = qbittorrentTextsFor(t);
  const { status, torrents, down } = snapshot.qbittorrent;
  if (status === "") return [];
  if (status !== "ready") return [{ label: text.fact, value: status === "connecting" ? "" : text.card[status] }];
  const active = arranged(torrents, "active");
  const progress = progressOf(torrents, t);
  const numbers = join([progress.active, progress.paused].filter(Boolean).join(", "), active.length ? speedText(down, t) : "", `${torrents.filter(isFinished).length} ${text.filters.finished.toLowerCase()}`);
  const names = snapshot.settings.engine === "ollama"
    ? active.slice(0, told).map((torrent) => {
        const { title, state, percent, time } = rowOf(torrent, new Date(), t);
        return `${title} (${[state.toLowerCase(), percent, time].filter(Boolean).join(", ")})`;
      })
    : [];
  return [{ label: text.fact, value: [numbers, ...names].join("; ") }];
}
