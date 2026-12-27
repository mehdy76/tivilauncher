import type { Messages } from "../../i18n";
import { pageWidth } from "../../scale.svelte";
import { buildEntry, confirmation, join } from "../../screens/build";
import type { Entry } from "../../screens/entry.svelte";
import type { Card, Hint, KeyboardView, ListView, Panel, ScreenView, Snapshot } from "../../types";
import type { SettingWords } from "../module";
import type { SeerrTexts } from "./fr";
import { seerrTextsFor } from "./texts";
import type { Availability, ConnectResult, Detail, Quality, Ratings, Refusal, Request, Season, SeerrList, Title } from "./types";

/** When its tile is hidden. */
export const hue = 275;

const hueOf = ({ apps }: Snapshot): number => apps.find(({ view }) => view === "seerr")?.hue ?? hue;

export type Source = "search" | SeerrList | "requests";
/** In the order of the line above the posters. */
export const sources: Source[] = ["search", "trending", "movies", "series", "upcoming", "requests"];

/** Of the posters; the requests are lines. */
const posterGap = 36;
const posterRoom = (): number => pageWidth() - 192;
/** As many as fit: 6 at the usual size. */
export const posterColumns = (): number => Math.floor((posterRoom() + posterGap) / (258 + posterGap));
/** From one row to the next: a picture of 2 by 3, and 161 for its words and the space below. */
export const posterPitch = (): number => ((posterRoom() + posterGap) / posterColumns() - posterGap) * 1.5 + 161;
export const columnsOf = (source: Source): number => (source === "requests" ? 1 : posterColumns());

/** Stroked on a 24 x 24 grid. */
const signs = {
  wait: "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18Z M12 7.500V12l3 2",
  fetch: "M12 4v11 M7 10.500l5 5 5-5 M5 20h14",
  half: "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18Z M12 3v18 M12 8h5.500 M12 12h7 M12 16h5.500",
  done: "M5 12.500l4.500 4.500L19 7.500",
  barred: "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18Z M5.800 5.800l12.400 12.400",
  cross: "M6 6l12 12 M18 6L6 18",
};

/** Where a title is: never a colour alone. */
export interface Mark {
  sign: string;
  word: string;
}

export function markOf(availability: Availability, text: SeerrTexts): Mark | undefined {
  if (availability === "none") return undefined;
  const sign = { pending: signs.wait, processing: signs.fetch, partial: signs.half, available: signs.done, blocked: signs.barred }[availability];
  return { sign, word: text.marks[availability] };
}

function requestMark({ state, progress }: Request, text: SeerrTexts): Mark {
  if (progress >= 0) return { sign: signs.fetch, word: text.downloading };
  const sign = { pending: signs.wait, approved: signs.fetch, declined: signs.barred, failed: signs.cross, completed: signs.done }[state];
  return { sign, word: text.states[state] };
}

interface Progress {
  done: number;
  words: string;
}

const progressOf = (progress: number, text: SeerrTexts): Progress | undefined => {
  if (progress < 0) return undefined;
  const done = Math.min(1, progress);
  return { done, words: text.percent(Math.floor(done * 100)) };
};

/** "Saisons 1, 2 et 3" */
function seasonsOf(numbers: number[] | null, text: SeerrTexts, t: Messages): string {
  if (!numbers?.length) return "";
  return text.seasons(numbers, new Intl.ListFormat(t.locale).format(numbers.toSorted((a, b) => a - b).map(String)));
}

/** Its version, its seasons and who asked. */
const wordsOf = ({ fourK, seasons, by }: Request, text: SeerrTexts, t: Messages): string =>
  join(fourK ? text.fourK : "", seasonsOf(seasons, text, t), by && text.by(by));

export const nameOf = ({ title }: Title, text: SeerrTexts): string => title || text.unnamed;

export interface CellView {
  key: string;
  index: number;
  focused: boolean;
  title: string;
  year: string;
  poster: string;
  mark?: Mark | undefined;
  /** Of a request. */
  details?: string;
  progress?: Progress | undefined;
}

export interface BrowseView extends ScreenView {
  chips: { id: Source; label: string; current: boolean; focused: boolean }[];
  /** Posters, or the lines of the requests. */
  kind: "posters" | "lines";
  /** Only those near the focus, for hundreds of posters to stay light. */
  rows: { at: number; cells: CellView[] }[];
  /** The one with the focus. */
  row: number;
  /** Instead of the rows. */
  message?: Panel | undefined;
  /** After the last row, which is the one before this place. */
  end?: { at: number; text: string; alert: boolean } | undefined;
}

export interface BrowseState {
  source: Source;
  /** The chip that has the focus, if it is not a title. */
  chip: Source | "";
  /** What was searched, "" without results. */
  searched: string;
  items: Title[] | Request[];
  focused: number;
  loading: boolean;
  failed: boolean;
  /** What became of a title that was left before the answer. */
  notice: string;
}

const isRequest = (item: Title | Request): item is Request => "state" in item;

const ok = (label: string, t: Messages): Hint => ({ button: t.ok, label });

/** Nothing can be done before the server is connected. */
export const isBarred = ({ seerr: { status } }: Snapshot): boolean => status === "unconfigured" || status === "refused";

/** What prevents from using the server. Nothing hides what is already shown, except a key to change. */
export function panelOf({ seerr }: Snapshot, shown: boolean, trying: boolean, t: Messages): Panel | undefined {
  const { panels, actions } = seerrTextsFor(t);
  const { status } = seerr;
  if (status === "unconfigured" || status === "refused") {
    const { title, text, action } = panels[status];
    return { title, text, action: ok(action, t) };
  }
  if (shown) return undefined;
  if (status === "connecting" || (status === "offline" && trying)) return { ...panels.connecting, busy: true, action: { button: t.back, label: t.home } };
  return status === "offline" ? { ...panels.offline, action: ok(actions.retry, t) } : undefined;
}

export function buildBrowse(snapshot: Snapshot, state: BrowseState, t: Messages): BrowseView {
  const text = seerrTextsFor(t);
  const { source, chip, searched, items, focused, loading, failed, notice } = state;
  const panel = panelOf(snapshot, items.length > 0, loading, t);
  const barred = isBarred(snapshot);
  const columns = columnsOf(source);
  const row = Math.floor(focused / columns);
  const count = Math.ceil(items.length / columns);
  const shown = items.length > 0;
  const rows = Array.from({ length: count }, (_, at) => at).filter((at) => at >= row - 3 && at <= row + (columns === 1 ? 6 : 2));
  return {
    title: snapshot.apps.find(({ view }) => view === "seerr")?.name ?? "Seerr",
    hue: hueOf(snapshot),
    note: notice || noteOf(snapshot, shown, t),
    panel: barred ? panel : undefined,
    chips: sources.map((id) => ({
      id,
      label: id === "search" && searched ? text.found(searched) : text.chips[id],
      current: id === source,
      // Without a title to choose, the focus cannot be anywhere else.
      focused: id === (chip || (shown ? "" : source)),
    })),
    kind: columns === 1 ? "lines" : "posters",
    rows: rows.map((at) => ({
      at,
      cells: items.slice(at * columns, (at + 1) * columns).map((item, i) => {
        const index = at * columns + i;
        const cell = isRequest(item) ? requestCell(item, text, t) : titleCell(item, text);
        return { ...cell, index, focused: !chip && index === focused };
      }),
    })),
    row,
    // Under the chips, which may lead to a list that is there.
    message: shown ? undefined : ((barred ? undefined : panel) ?? messageOf(state, text, t)),
    end: shown && (loading || failed) ? { at: count, text: failed ? text.moreFailed(t.down) : text.more, alert: failed } : undefined,
  };
}

const noteOf = ({ seerr, settings }: Snapshot, shown: boolean, t: Messages): string =>
  shown && seerr.status === "offline" ? seerrTextsFor(t).stale : settings.unsaved ? t.settings.unsaved : "";

export const titleKey = ({ kind, id }: Pick<Title, "kind" | "id">): string => kind + id;
export const requestKey = ({ id }: Request): string => String(id);

type Cell = Omit<CellView, "index" | "focused">;

const titleCell = (title: Title, text: SeerrTexts): Cell => ({
  key: titleKey(title), title: nameOf(title, text), year: yearOf(title), poster: title.poster, mark: markOf(title.availability, text),
});

const yearOf = ({ year }: Title): string => (year ? String(year) : "");

const requestCell = (request: Request, text: SeerrTexts, t: Messages): Cell => ({
  key: requestKey(request), title: nameOf(request.title, text), year: yearOf(request.title), poster: request.title.poster,
  mark: requestMark(request, text),
  details: wordsOf(request, text, t),
  progress: progressOf(request.progress, text),
});

function messageOf({ source, searched, loading, failed }: BrowseState, text: SeerrTexts, t: Messages): Panel {
  if (failed) return { title: text.failedTitle, text: text.failedText, action: ok(text.actions.retry, t) };
  if (loading) return { title: text.loading, text: "", busy: true };
  if (source === "search") return { title: text.noneFound(searched), text: text.noneFoundText, action: ok(text.again, t) };
  if (source === "requests") return { title: text.noRequests, text: text.noRequestsText };
  return { title: text.emptyTitle, text: text.emptyText };
}

export type SearchState = "" | "short";

export function buildSearch(entry: Entry | undefined, state: SearchState, snapshot: Snapshot, t: Messages): KeyboardView {
  const { title, placeholder, hint, short } = seerrTextsFor(t).search;
  return { ...buildEntry(entry, t), title, hue: hueOf(snapshot), placeholder, message: state ? short : hint, alert: state !== "" };
}

export type Action = "retry" | "request" | "all" | "rest" | "seasons" | "quality" | "cancel" | "4k";

/** Of the ordinary version, or of the 4K one: the server follows each on its own. */
export const stateOf = (of: Detail | Season, fourK: boolean): Availability => (fourK ? of.availability4k : of.availability);

/** Seasons that can still be asked for. */
export const openSeasons = (detail: Detail, fourK: boolean): number[] =>
  detail.availability === "blocked" ? [] : detail.seasons.filter((season) => stateOf(season, fourK) === "none").map(({ number }) => number);

const canAsk = (detail: Detail, fourK: boolean): boolean =>
  detail.kind === "tv" ? openSeasons(detail, fourK).length > 0 : detail.availability !== "blocked" && stateOf(detail, fourK) === "none";

/** What a quality is chosen from; undefined leaves it to the server. The 4K ones are alone once the ordinary version is taken. */
export function choicesOf(detail: Detail, qualities: Quality[]): (Quality | undefined)[] {
  const fourK = qualities.filter((quality) => quality.fourK);
  if (canAsk(detail, false)) return [undefined, ...qualities.filter((quality) => !quality.fourK), ...fourK];
  return canAsk(detail, true) ? fourK : [];
}

export const qualityKey = (quality: Quality | undefined): string => (quality ? `${quality.server}/${quality.profile}/${quality.fourK}` : "");

/** The one that is described, and that can be cancelled: the one that was opened, or the one that tells the most. */
export const requestOf = ({ requests }: Detail, wanted: number | undefined): Request | undefined =>
  requests.find(({ id }) => id === wanted) ?? requests.find(({ progress }) => progress >= 0) ?? requests.find(({ cancellable }) => cancellable) ?? requests[0];

/** What can be done with a title, the most useful first. */
export function actionsOf({ detail, failed, wanted, qualities, quality }: Known): Action[] {
  if (!detail) return failed ? ["retry"] : [];
  const fourK = Boolean(quality?.fourK);
  const choices = choicesOf(detail, qualities);
  const actions: Action[] = [];
  if (detail.kind === "movie") {
    if (canAsk(detail, fourK)) actions.push("request");
  } else {
    const open = openSeasons(detail, fourK).length;
    if (open) actions.push(open === detail.seasons.length ? "all" : "rest");
    if (open && detail.seasons.length > 1) actions.push("seasons");
  }
  const choosable = fourK || canAsk(detail, false);
  // One profile alone is not a choice.
  if (choosable && choices.filter(Boolean).length > 1) actions.push("quality");
  if (requestOf(detail, wanted)?.cancellable) actions.push("cancel");
  if (!choosable && choices.length) actions.push("4k");
  return actions;
}

/** These ask the server at once, the others open something first. */
const direct: Action[] = ["request", "all", "rest"];

/** The action with the focus. When it is gone, one that asks for nothing by itself, if there is one. */
export function focusedOf(state: Known): Action | undefined {
  const actions = actionsOf(state);
  if (!state.action || actions.includes(state.action)) return state.action ?? actions[0];
  return actions.find((action) => !direct.includes(action)) ?? actions[0];
}

/** Said after an answer of the server, until something else is done. */
export interface Said {
  text: string;
  alert: boolean;
}

export const refusalOf = (refusal: Exclude<Refusal, ""> | "offline", t: Messages): Said => {
  const { refusals } = seerrTextsFor(t);
  // One that this version does not know is still a refusal.
  return { text: refusals[refusal] ?? refusals.denied, alert: true };
};

export interface DetailState {
  /** What the list knew of it, until the server tells the rest. */
  title: Title;
  detail?: Detail | undefined;
  ratings?: Ratings | undefined;
  failed: boolean;
  /** The request it was opened from. */
  wanted?: number | undefined;
  /** Empty until the server tells them. */
  qualities: Quality[];
  /** Undefined leaves it to the server. */
  quality?: Quality | undefined;
  /** The one with the focus, or the first. By name: a new answer may bring others. */
  action?: Action | undefined;
  sending: boolean;
  cancelling: boolean;
  said?: Said | undefined;
  /** What would be cancelled, and the answer that has the focus. */
  asking?: { request: Request; focused: number } | undefined;
}

type Known = Pick<DetailState, "detail" | "failed" | "wanted" | "qualities" | "quality" | "action">;

export interface DetailView extends ScreenView {
  name: string;
  facts: string;
  /** The ratings of other sites and the next dates, then who made it. */
  more: string[];
  mark?: Mark | undefined;
  progress?: Progress | undefined;
  /** What was asked for, and by whom. */
  request: string;
  overview: string;
  backdrop: string;
  poster: string;
  actions: { id: Action; label: string; focused: boolean }[];
  said: Said;
  /** The server has not told the rest yet. */
  busy: boolean;
  /** Named when there is nothing else to do. */
  back?: Hint | undefined;
}

export function buildDetail(snapshot: Snapshot, state: DetailState | undefined, t: Messages): DetailView {
  const text = seerrTextsFor(t);
  const view: DetailView = {
    title: "", hue: hueOf(snapshot), note: noteOf(snapshot, Boolean(state?.detail), t),
    name: "", facts: "", more: [], request: "", overview: "", backdrop: "", poster: "", actions: [], said: { text: "", alert: false }, busy: false,
  };
  if (!state) return view;
  const { detail, failed, quality, asking } = state;
  const title = detail ?? state.title;
  const name = nameOf(title, text);
  const actions = actionsOf(state);
  const focused = focusedOf(state);
  const request = detail && requestOf(detail, state.wanted);
  const downloading = request && request.progress >= 0 ? request : undefined;
  return {
    ...view,
    name,
    facts: detail ? factsOf(detail, text, t) : yearOf(title),
    more: detail ? moreOf(detail, state.ratings, text, t) : [],
    mark: downloading ? requestMark(downloading, text) : markOf(title.availability, text),
    progress: downloading && progressOf(downloading.progress, text),
    request: request ? wordsOf(request, text, t) : "",
    overview: detail ? detail.overview || text.detail.noOverview : "",
    backdrop: detail?.backdrop ?? "",
    poster: title.poster,
    actions: actions.map((id) => ({ id, label: labelOf(id, quality, text), focused: id === focused })),
    said: sayOf(state, actions, text),
    busy: !detail && !failed,
    back: actions.length === 0 ? { button: t.back, label: text.back } : undefined,
    asks: asking && { title: text.cancel.title(name), text: text.cancel.text(wordsOf(asking.request, text, t)), answers: [text.cancel.no, text.cancel.yes], focused: asking.focused },
  };
}

function labelOf(id: Action, quality: Quality | undefined, text: SeerrTexts): string {
  if (id === "quality") return text.quality.chosen(quality?.name ?? "");
  return quality?.fourK && direct.includes(id) ? text.in4k(text.actions[id]) : text.actions[id];
}

function sayOf({ detail, failed, quality, sending, cancelling, said }: DetailState, actions: Action[], text: SeerrTexts): Said {
  if (sending || cancelling) return { text: sending ? text.sending : text.cancel.busy, alert: false };
  if (said) return said;
  if (!detail) return { text: failed ? text.detail.failed : text.loading, alert: failed };
  // Asking for more, or asking again, speaks for itself.
  if (actions.some((action) => direct.includes(action))) return { text: "", alert: false };
  return { text: text.nothing[stateOf(detail, Boolean(quality?.fourK))], alert: false };
}

function factsOf(detail: Detail, text: SeerrTexts, t: Messages): string {
  const { minutes, seasons, rating } = text.detail;
  const number = new Intl.NumberFormat(t.locale, { maximumFractionDigits: 1 });
  return join(
    dateText(detail.about.released, t) || yearOf(detail),
    detail.minutes ? minutes(Math.floor(detail.minutes / 60), String(detail.minutes % 60).padStart(2, "0")) : "",
    detail.seasons.length ? seasons(detail.seasons.length) : "",
    detail.genres.slice(0, 3).join(", "),
    detail.rating ? rating(number.format(detail.rating)) : "",
  );
}

/** Of 2026-12-27, which is a day and not a moment. */
function dateText(day: string, t: Messages): string {
  return day && new Date(`${day}T12:00:00`).toLocaleDateString(t.locale, { day: "numeric", month: "long", year: "numeric" });
}

function moreOf({ about }: Detail, ratings: Ratings | undefined, { detail: text }: SeerrTexts, t: Messages): string[] {
  const { critics = 0, audience = 0, imdb = 0 } = ratings ?? {};
  const score = new Intl.NumberFormat(t.locale, { minimumFractionDigits: 1, maximumFractionDigits: 1 });
  return [
    join(
      critics ? text.critics(critics) : "", audience ? text.audience(audience) : "", imdb ? text.imdb(score.format(imdb)) : "",
      about.digital && text.digital(dateText(about.digital, t)), about.next && text.next(dateText(about.next, t)),
    ),
    join(about.by.length ? text.by(about.by.join(", ")) : "", about.cast.length ? text.cast(about.cast.slice(0, 3).map(({ name }) => name).join(", ")) : ""),
  ].filter(Boolean);
}

/** The line that sends comes first: the end of a long series is far. */
export function buildSeasons(state: DetailState | undefined, chosen: number[], focused: number, snapshot: Snapshot, t: Messages): ListView {
  const { season: text, in4k } = seerrTextsFor(t);
  const fourK = Boolean(state?.quality?.fourK);
  const seasons = (state?.detail?.seasons ?? []).map((season) => ({ ...season, state: stateOf(season, fourK) }));
  const current = seasons[focused - 1];
  const taken = current && current.state !== "none" ? text.taken[current.state] : "";
  const send = chosen.length ? text.send(chosen.length) : text.choose;
  const alert = Boolean(state?.said?.alert);
  const help = state?.sending ? seerrTextsFor(t).sending : state?.said?.text || taken || (current ? text.help : chosen.length ? text.sendHelp : text.chooseHelp);
  return {
    title: text.title,
    hue: hueOf(snapshot),
    note: "",
    rows: [
      { id: "send", label: fourK ? in4k(send) : send, value: chosen.length ? "" : text.noneChosen, action: chosen.length ? t.ok : "", disabled: chosen.length === 0 },
      ...seasons.map((season) => {
        const row = { id: String(season.number), label: seasonName(season, text), value: "", note: text.episodes(season.episodes) };
        if (season.state !== "none") return { ...row, value: text.marks[season.state], disabled: true };
        return { ...row, on: chosen.includes(season.number) };
      }),
    ],
    focused,
    help,
    alert,
  };
}

/** The 4K ones show even when that version is taken, for it to be told. */
export function buildQualities(state: DetailState | undefined, focused: string, snapshot: Snapshot, t: Messages): ListView {
  const { quality: text, marks, fourK } = seerrTextsFor(t);
  const { detail, qualities = [], quality } = state ?? {};
  const choices = detail ? choicesOf(detail, qualities) : [];
  const state4k = detail && !canAsk(detail, true) ? stateOf(detail, true) : "none";
  const taken = state4k === "none" ? "" : marks[state4k];
  const at = Math.max(0, choices.findIndex((choice) => qualityKey(choice) === focused));
  const first4k = choices.findIndex((choice) => choice?.fourK);
  return {
    title: text.title,
    hue: hueOf(snapshot),
    note: "",
    rows: choices.map((choice, i) => {
      const barred = choice?.fourK ? taken : "";
      return {
        id: qualityKey(choice),
        label: choice ? choice.name : text.byDefault,
        value: barred || (choice?.usual ? text.usual : ""),
        note: choice ? "" : text.byDefaultNote,
        heading: i === first4k ? fourK : "",
        used: qualityKey(choice) === qualityKey(quality),
        disabled: Boolean(barred),
      };
    }),
    focused: at,
    help: choices[at]?.fourK && taken ? text.taken : text.help,
    alert: false,
  };
}

/** With its number, when its name does not have it. */
function seasonName({ number, name }: Season, text: SeerrTexts["season"]): string {
  const numbered = text.name(number);
  return !name || name.toLowerCase() === numbered.toLowerCase() ? numbered : `${numbered} : ${name}`;
}

export type ServerAction = "address" | "key" | "forget";
export const serverActions: ServerAction[] = ["address", "key", "forget"];

export function buildServerMenu(snapshot: Snapshot, focused: number, asking: number | undefined, failed: boolean, t: Messages): ListView {
  const { server: text } = seerrTextsFor(t);
  const { address, status } = snapshot.seerr;
  const values = { address, key: status === "refused" ? text.keyAbsent : text.keyHidden, forget: "" };
  return {
    title: text.title,
    hue: hueOf(snapshot),
    note: snapshot.settings.unsaved ? t.settings.unsaved : "",
    rows: serverActions.map((id) => ({ id, label: text[id], value: values[id], opens: id !== "forget", problem: id === "key" && status === "refused" })),
    focused,
    help: failed ? text.forgetFailed : text.help[serverActions[focused]!],
    alert: failed,
    asks: asking === undefined ? undefined : confirmation(text.asks, asking, t),
  };
}

export type ConnectState = "" | "missing" | "checking" | "failed" | Exclude<ConnectResult, "">;

/** kept: an empty key keeps the present one. */
export function buildConnect(entry: Entry | undefined, step: "address" | "key", state: ConnectState, kept: boolean, snapshot: Snapshot, t: Messages): KeyboardView {
  const { server: text } = seerrTextsFor(t);
  const { results } = text;
  const address = step === "address";
  const message =
    state === "" ? (address ? text.addressHint : kept ? text.keyKept : text.keyHint)
    : state === "missing" ? (address ? text.addressMissing : text.keyMissing)
    : state === "checking" ? text.checking
    : (results[state] ?? results.failed);
  return {
    ...buildEntry(entry, t),
    title: address ? text.addressTitle : text.keyTitle,
    hue: hueOf(snapshot),
    placeholder: address ? text.addressPlaceholder : text.keyPlaceholder,
    message,
    alert: state !== "" && state !== "checking",
  };
}

/** The same server, however it was typed: Go adds what is missing. */
export function sameServer(typed: string, known: string): boolean {
  const bare = (address: string) => address.trim().toLowerCase().replace(/\/+$/, "");
  const [wanted, whole] = [bare(typed), bare(known)];
  const short = whole.replace(/^https?:\/\//, "");
  return wanted !== "" && [whole, short, short.replace(/:5055$/, "")].includes(wanted);
}

export function cardOf(card: Card, { seerr: { status } }: Snapshot, t: Messages): Card {
  const text = seerrTextsFor(t).card;
  if (status === "unconfigured") return { ...card, action: { button: t.ok, label: text.connect } };
  return { ...card, message: text[status] };
}

export function settingOf({ seerr: { address, status } }: Snapshot, t: Messages): SettingWords {
  const { setting, card } = seerrTextsFor(t);
  const value = !address ? setting.none : status === "refused" || status === "offline" ? join(address, card[status]) : address;
  return { label: setting.title, value, help: setting.help, summary: address ? setting.summary : "" };
}
