import type { Messages } from "../../i18n";
import type { Direction } from "../../layouts";
import type { Card, Fact, Hint, KeyboardView, Question, ScreenView } from "../../types";
import type { Entry } from "../../screens/entry.svelte";
import { buildEntry } from "../../screens/build";
import { explorers, type Explorer, type GroupName } from "./explorers";
import { driveIcons, kindIcons, phoneIcon, placeIcons } from "./icons";
import { photoURL } from "./pictures";
import fr, { type FilesTexts } from "./fr";
import { filesTextsFor } from "./texts";
import { type DriveType, type FileEntry, type Listing, type Outcome, type Sort, type SortName, type Start, type Volume } from "./types";

/** The launcher keeps the French names of its tiles: only those that were never changed are translated. */
export function cardOf(card: Card, t: Messages): Card {
  const id = (Object.keys(fr.title) as Explorer["id"][]).find((id) => fr.title[id] === card.name);
  return id ? { ...card, name: filesTextsFor(t).title[id] } : card;
}

/** What OK does on an entry: the only place that decides it. */
export type Action = "enter" | "play" | "view" | "details";
export const actionOf = ({ kind, picture }: Pick<FileEntry, "kind" | "picture">): Action =>
  kind === "folder" ? "enter" : kind === "video" ? "play" : picture ? "view" : "details";

/** What an application shows of a folder. The rest is only counted. */
export interface Kept {
  entries: FileEntry[];
  /** Files of other kinds. */
  others: number;
  /** Pictures that the page cannot show. */
  unshown: number;
}

export function keep(entries: FileEntry[], { only }: Explorer): Kept {
  if (!only) return { entries, others: 0, unshown: 0 };
  const kept: Kept = { entries: [], others: 0, unshown: 0 };
  for (const entry of entries) {
    if (entry.kind === "folder" || (entry.kind === only && (only !== "picture" || entry.picture))) kept.entries.push(entry);
    else if (entry.kind === only) kept.unshown++;
    else kept.others++;
  }
  return kept;
}

/** Folders first, whatever the order. Those of the photos keep their names in order: their dates tell nothing. */
export function sorted(entries: FileEntry[], { by, reversed }: Sort, t: Messages, photos = false): FileEntry[] {
  // "Episode 2" comes before "Episode 10".
  const { compare } = new Intl.Collator(t.locale, { numeric: true });
  const { kind } = filesTextsFor(t);
  const way = reversed ? -1 : 1;
  const names = (a: FileEntry, b: FileEntry) => compare(a.name, b.name);
  const dateOf = ({ taken, modified }: FileEntry) => (photos && taken) || modified;
  const orders: Record<SortName | "folder", (a: FileEntry, b: FileEntry) => number> = {
    folder: names,
    name: (a, b) => way * names(a, b),
    date: (a, b) => way * (dateOf(b) - dateOf(a)) || names(a, b),
    size: (a, b) => way * (b.size - a.size) || names(a, b),
    kind: (a, b) => way * compare(kind[a.kind], kind[b.kind]) || names(a, b),
  };
  return entries.toSorted((a, b) => Number(b.kind === "folder") - Number(a.kind === "folder") || orders[photos && by !== "name" && a.kind === "folder" ? "folder" : by](a, b));
}

/** As Windows writes it, with three digits at most. */
export function sizeText(bytes: number, t: Messages): string {
  const { units } = filesTextsFor(t);
  let [value, unit] = [bytes, 0];
  while (value >= 999.5 && unit < units.length - 1) [value, unit] = [value / 1024, unit + 1];
  const digits = unit > 0 && value < 99.95 ? 1 : 0;
  return `${value.toLocaleString(t.locale, { maximumFractionDigits: digits })}\u00a0${units[unit]}`;
}

const dateText = (at: number, t: Messages): string => (at ? new Date(at).toLocaleDateString(t.locale, { day: "numeric", month: "short", year: "numeric" }) : "");
const momentText = (at: number, t: Messages): string => (at ? new Date(at).toLocaleString(t.locale, { dateStyle: "long", timeStyle: "short" }) : "–");
const counted = (n: number, words: (n: string, one: boolean) => string, t: Messages): string => words(n.toLocaleString(t.locale), n === 1);

/** Both ends matter in a name: the number of an episode is often the last word. */
export function shorten(text: string, most: number): string {
  const letters = [...text];
  if (letters.length <= most) return text;
  const end = Math.floor((most - 1) / 3);
  return `${letters.slice(0, most - 1 - end).join("").trimEnd()}…${letters.slice(-end).join("").trimStart()}`;
}

/** The first folder and the last ones, as many as fit. */
export function crumbs(names: string[], most: number): string {
  const short = names.map((name) => shorten(name, 32));
  const join = (parts: string[]) => parts.join(" › ");
  if (join(short).length <= most) return join(short);
  const [first = "", second = "", ...rest] = short;
  while (rest.length > 1 && join([first, second, "…", ...rest]).length > most) rest.shift();
  return join([first, second, "…", ...rest]);
}

/** "film" and ".mkv": the end stays when the name is cut. */
export function parts({ name, kind }: Pick<FileEntry, "name" | "kind">): { stem: string; ending: string } {
  const dot = name.lastIndexOf(".");
  if (kind === "folder" || dot <= 0 || name.length - dot > 7) return { stem: name, ending: "" };
  return { stem: name.slice(0, dot), ending: name.slice(dot) };
}

export const joined = (folder: string, name: string): string => (folder.endsWith("\\") ? folder + name : `${folder}\\${name}`);

/** Windows makes no difference between capitals and small letters. */
export const samePath = (a: string, b: string): boolean => a.toLowerCase() === b.toLowerCase();
export const isRoot = (path: string): boolean => path.endsWith("\\");

/** The folder of a path, and what is above it. */
export function split(path: string): { name: string; above: string[] } {
  const names = path.replace(/^\\\\/, "").split("\\").filter(Boolean);
  return { name: names.at(-1) ?? path, above: names.slice(0, -1) };
}

/** C: of a path, or "" for one on a share. */
export const letterOf = (path: string): string => (path[1] === ":" ? path.slice(0, 2) : "");

/** How far an arrow goes when it is held, for a folder of thousands to be crossed in a few seconds. */
export function stride(held: number, count: number): number {
  if (held < 1200 || count < 60) return 1;
  return held < 3000 ? 4 : Math.max(8, Math.ceil(count / 60));
}

/** One card of the first screen. */
export interface StartCard {
  /** Of its group and its path: a usual folder can be a favourite too. */
  id: string;
  path: string;
  icon: string;
  name: string;
  /** Of a drive, after its name: it always shows whole. */
  letter: string;
  /** Under the name of a drive. */
  note: string;
  /** What is used, from 0 to 1, when it is known. */
  used?: number;
  problem: boolean;
}

export interface StartView extends ScreenView {
  groups: { title: string; tall: boolean; cards: StartCard[] }[];
  focused: number;
  hints: Hint[];
}

/** Of the card that lets the phones in, or not. */
export const phonesId = "phones";

export const driveName = (type: DriveType, volume: Volume | undefined, text: FilesTexts): string => volume?.label || text.drive[type];

export function buildStart(explorer: Explorer, start: Start | "failed" | undefined, volumes: Record<string, Volume>, focused: number, phones: boolean, t: Messages): StartView {
  const text = filesTextsFor(t);
  const view = { title: text.title[explorer.id], hue: explorer.hue, note: "", groups: [], focused, hints: [{ button: t.ok, label: t.open }] };
  if (start === "failed") return { ...view, panel: { title: text.startFailed, text: "", action: { button: t.ok, label: t.retry } } };
  if (!start) return view;
  const drives = start.drives.map(({ path, type }): StartCard => {
    const volume = volumes[path];
    const ready = volume?.status === "ready";
    return {
      id: `drive ${path}`,
      path,
      icon: driveIcons[type],
      name: driveName(type, volume, text),
      letter: ` (${letterOf(path)})`,
      note: !volume ? text.asking : ready ? text.free(sizeText(volume.free, t), sizeText(volume.total, t)) : text.state[volume.status],
      problem: Boolean(volume) && !ready,
      ...(ready && volume.total > 0 ? { used: 1 - volume.free / volume.total } : {}),
    };
  });
  const usual = explorer.places.flatMap((id) => start.places.find((place) => place.id === id) ?? []);
  const places = usual.map(({ id, path }): StartCard => ({ id: `place ${path}`, path, icon: placeIcons[id], name: text.place[id], letter: "", note: "", problem: false }));
  const folder = (group: string) => (path: string): StartCard => {
    const { name, above } = split(path);
    const letter = letterOf(path);
    const away = Boolean(letter) && !start.drives.some((drive) => samePath(letterOf(drive.path), letter));
    return { id: `${group} ${path}`, path, icon: kindIcons.folder, name, letter: "", note: away ? text.away : crumbs(above, 30), problem: away };
  };
  const access: StartCard = { id: phonesId, path: "", icon: phoneIcon, name: text.phonesCard, letter: "", note: phones ? text.allowed.yes : text.allowed.no, problem: false };
  const all: Record<GroupName, StartView["groups"][number]> = {
    photos: { title: text.chosen, tall: false, cards: (start.photos ?? []).map(folder("chosen")) },
    favourites: { title: text.favourites, tall: false, cards: start.favourites.map(folder("favourite")) },
    drives: { title: text.drives, tall: true, cards: drives },
    places: { title: text.places, tall: false, cards: places },
    phones: { title: text.phones, tall: false, cards: [access] },
  };
  const groups = explorer.groups.map((name) => all[name]).filter(({ cards }) => cards.length > 0);
  const onAccess = groups.flatMap(({ cards }) => cards)[focused] === access;
  return { ...view, hints: onAccess ? [{ button: t.ok, label: phones ? text.forbid : text.allow }] : view.hints, groups };
}

/** Through the groups, each with rows of that many cards. */
export function moveInGroups(focused: number, groups: number[], columns: number, direction: Direction): number {
  const rows: number[][] = [];
  let next = 0;
  for (const count of groups) {
    for (let done = 0; done < count; done += columns) {
      const row = Array.from({ length: Math.min(columns, count - done) }, () => next++);
      rows.push(row);
    }
  }
  const line = rows.findIndex((row) => row.includes(focused));
  const row = rows[line];
  if (!row) return 0;
  const column = row.indexOf(focused);
  if (direction === "left") return row[column - 1] ?? focused;
  if (direction === "right") return row[column + 1] ?? focused;
  const other = rows[direction === "up" ? line - 1 : line + 1];
  return other ? other[Math.min(column, other.length - 1)]! : focused;
}

export interface FileRow {
  id: string;
  index: number;
  icon: string;
  stem: string;
  ending: string;
  size: string;
  date: string;
  folder: boolean;
  hidden: boolean;
  favourite: boolean;
}

/** Of a grid. */
export interface FileTile {
  id: string;
  index: number;
  /** Of a folder, "" for a photo. */
  name: string;
  /** Under the picture, for want of one. */
  icon: string;
  src: string;
  favourite: boolean;
}

/** A photo alone. */
export interface OnePhoto {
  id: string;
  src: string;
  next: string;
  date: string;
  position: string;
  playing: boolean;
  /** What the slideshow and the place are told with: only for a moment, not to mark the screen. */
  info: boolean;
  labels: { hint: string; back: string; previous: string; next: string };
}

export interface FolderView extends ScreenView {
  /** Changes with the folder. */
  id: string;
  summary: string[];
  /** Only those around the focus. */
  rows: FileRow[];
  /** Instead of the rows, with that many in each line. */
  tiles?: FileTile[];
  columns: number;
  /** Of the focused one, which a tile may have cut. */
  name: string;
  /** Right opens the options from here. */
  atEnd: boolean;
  count: number;
  focused: number;
  /** Of what OK does. */
  hint?: Hint;
  options: string;
  position: string;
}

export interface FolderState extends Kept {
  explorer: Explorer;
  /** In a line of the grid. */
  columns: number;
  /** Ids of pictures, by the path of their folder. */
  covers: Record<string, string>;
  path: string;
  /** From the first screen to this folder. */
  names: string[];
  listing: Listing | undefined;
  focused: number;
  sort: Sort;
  /** Paths. */
  favourites: string[];
  /** It has taken long enough to be told. */
  late: boolean;
}

export const isFavourite = (path: string, favourites: string[]): boolean => favourites.some((other) => samePath(other, path));

/** A favourite that was moved or deleted is of no use any more. */
export const canForget = (path: string, listing: Listing, favourites: string[]): boolean => listing.status === "gone" && isFavourite(path, favourites);

/** Rows drawn on each side of the focus, and lines of a grid. */
export const near = 16;
export const nearLines = 6;

/** Right leads nowhere else from there. */
export const atEndOf = (focused: number, count: number, columns: number): boolean => focused % columns === columns - 1 || focused >= count - 1;

export function buildFolder({ explorer, columns, covers, path, names, listing, entries, others, unshown, focused, sort, favourites, late }: FolderState, t: Messages): FolderView {
  const text = filesTextsFor(t);
  const grid = explorer.only === "picture";
  const name = names.at(-1) ?? "";
  const folders = entries.reduce((count, { kind }) => count + Number(kind === "folder"), 0);
  const files = entries.length - folders;
  const number = (n: number) => n.toLocaleString(t.locale);
  const view: FolderView = {
    id: path,
    title: shorten(name, 38),
    path: crumbs([text.title[explorer.id], ...names.slice(0, -1)], 88),
    hue: explorer.hue,
    note: listing?.cut ? text.cut(number(listing.entries.length)) : unshown > 0 ? counted(unshown, text.unshown, t) : "",
    summary: [
      ...(folders ? [counted(folders, text.folders, t)] : []),
      ...(files ? [counted(files, text.files[explorer.id], t)] : []),
      text.order(text.sorts[sort.by], text.ways[sort.by][Number(sort.reversed)]!),
    ],
    rows: [],
    columns: grid ? columns : 1,
    name: grid ? (entries[focused]?.name ?? "") : "",
    atEnd: !grid || atEndOf(focused, entries.length, columns),
    count: entries.length,
    focused,
    options: text.options,
    position: text.position(number(focused + 1), number(entries.length)),
  };
  if (!listing) return { ...view, panel: { title: text.opening(shorten(name, 38)), text: late ? text.waiting : "", busy: true } };
  if (listing.status !== "ready") {
    const label = canForget(path, listing, favourites) ? text.remove : listing.status === "unplugged" ? text.toStart : t.retry;
    const action = { button: t.ok, label };
    return { ...view, note: "", panel: { ...text.problems[listing.status], action } };
  }
  if (entries.length === 0) {
    if (others + unshown > 0) {
      const what = others > 0 ? counted(others, text.others, t) : counted(unshown, text.unshown, t);
      return { ...view, note: others > 0 ? view.note : "", panel: { title: text.none[explorer.id], text: what } };
    }
    const only = onlyHidden(listing);
    const panel = { title: text.empty, text: only ? counted(listing.hidden, text.onlyHidden, t) : text.emptyText };
    return { ...view, panel: only ? { ...panel, action: { button: t.ok, label: text.show } } : panel };
  }
  const hint = { button: t.ok, label: { enter: t.open, play: text.play, view: text.view, details: text.details }[actionOf(entries[focused]!)] };
  const favourite = (entry: FileEntry) => entry.kind === "folder" && isFavourite(joined(path, entry.name), favourites);
  if (grid) {
    const line = Math.floor(focused / columns);
    const from = Math.max(0, line - nearLines) * columns;
    const tiles = entries.slice(from, (line + nearLines + 1) * columns).map((entry, i): FileTile => {
      const picture = entry.picture ?? covers[joined(path, entry.name)];
      return {
        id: entry.name,
        index: from + i,
        name: entry.kind === "folder" ? entry.name : "",
        icon: kindIcons[entry.kind],
        src: picture ? photoURL(picture, "small") : "",
        favourite: favourite(entry),
      };
    });
    return { ...view, tiles, hint, options: view.atEnd ? text.options : text.optionsAtEnd };
  }
  const first = Math.max(0, focused - near);
  const rows = entries.slice(first, focused + near + 1).map((entry, i): FileRow => ({
    id: entry.name,
    index: first + i,
    icon: kindIcons[entry.kind],
    ...parts(entry),
    size: entry.kind === "folder" ? "" : sizeText(entry.size, t),
    date: dateText(entry.modified, t),
    folder: entry.kind === "folder",
    hidden: entry.hidden,
    favourite: favourite(entry),
  }));
  return { ...view, rows, hint };
}

/** There is nothing to show but what is hidden, which OK then shows. */
export const onlyHidden = ({ entries, hidden }: Listing): boolean => entries.length === 0 && hidden > 0;

export interface PhotoState {
  photos: FileEntry[];
  focused: number;
  /** In milliseconds since 1970, or 0. */
  taken: number;
  playing: boolean;
  info: boolean;
}

export function buildPhoto({ photos, focused, taken, playing, info }: PhotoState, t: Messages): OnePhoto {
  const text = filesTextsFor(t);
  const number = (n: number) => n.toLocaleString(t.locale);
  const id = photos[focused]!.picture!;
  return {
    id,
    src: photoURL(id, "full"),
    next: photoURL(photos[(focused + 1) % photos.length]!.picture!, "full"),
    date: taken ? new Date(taken).toLocaleDateString(t.locale, { day: "numeric", month: "long", year: "numeric" }) : "",
    position: `${number(focused + 1)} / ${number(photos.length)}`,
    playing,
    info,
    labels: { hint: playing ? text.pause : text.slideshow, back: text.back, previous: text.previous, next: text.next },
  };
}

/** The panel on the right: what the focused entry is, and what can be done. */
export interface OptionsView {
  title: string;
  icon: string;
  kind: string;
  facts: Fact[];
  where: { label: string; value: string };
  items: { id: OptionId; label: string; value: string; used: boolean; heading: string }[];
  focused: number;
}

/** After OK on a file, the panel is about it: a second press must not change the order of the list. */
export const detailIds: OptionId[] = ["close", "rename", "delete"];
/** "favourite" is the focused folder, "here" the one that shows. A drive always shows on the first screen. */
export type OptionId = "close" | "favourite" | "here" | "rename" | "delete" | SortName | "hidden";
export const optionsFor = (path: string, entry: FileEntry | undefined, sorts: readonly SortName[] = explorers.files.sorts): OptionId[] => [
  ...(entry?.kind === "folder" ? ["favourite" as const] : []),
  ...(isRoot(path) ? [] : ["here" as const]),
  ...(entry ? ["rename" as const, "delete" as const] : []),
  ...sorts,
  "hidden",
];

export interface OptionsState {
  ids: readonly OptionId[];
  focused: number;
  folder: { path: string; name: string };
  entry: FileEntry | undefined;
  sort: Sort;
  hidden: boolean;
  /** Paths. */
  favourites: string[];
}

export function buildOptions({ ids, focused, folder, entry, sort, hidden, favourites }: OptionsState, t: Messages): OptionsView {
  const text = filesTextsFor(t);
  const kind = entry?.kind ?? "folder";
  return {
    title: entry?.name ?? folder.name,
    icon: kindIcons[kind],
    kind: text.kind[kind],
    facts: entry
      ? [...(kind === "folder" ? [] : [{ label: text.size, value: sizeText(entry.size, t) }]), { label: text.modified, value: momentText(entry.modified, t) }]
      : [],
    where: { label: text.where, value: folder.path },
    items: ids.map((id) => {
      const plain = { id, value: "", used: false, heading: "" };
      if (id === "close" || id === "rename" || id === "delete") return { ...plain, label: text[id] };
      if (id === "favourite" || id === "here") {
        const path = id === "here" ? folder.path : joined(folder.path, entry!.name);
        return { ...plain, label: isFavourite(path, favourites) ? text.remove : text.add, value: shorten(id === "here" ? folder.name : entry!.name, 18) };
      }
      if (id === "hidden") return { ...plain, label: text.hidden, value: hidden ? text.shown.yes : text.shown.no };
      const used = sort.by === id;
      return { ...plain, label: text.sorts[id], value: text.ways[id][Number(used && sort.reversed)]!, used, heading: id === "name" ? text.sort : "" };
    }),
    focused,
  };
}

/** What is about to be deleted. */
export interface Deletion {
  path: string;
  entry: FileEntry;
  /** Windows has no recycle bin for it. */
  forever: boolean;
  /** 0 cancels, and comes first: a press too many deletes nothing. */
  focused: number;
}

export function buildDeletion({ entry, forever, focused }: Deletion, t: Messages): Question {
  const { ask, cancel, delete: erase } = filesTextsFor(t);
  return {
    title: ask.title(shorten(entry.name, 48)),
    text: forever ? ask.forever : entry.kind === "folder" ? ask.folder : ask.file,
    answers: [cancel, forever ? ask.foreverButton : erase],
    focused,
  };
}

export const refusalOf = (outcome: Exclude<Outcome, "ready">, t: Messages): string => filesTextsFor(t).refused[outcome];

/** A new name is being typed. Its end, such as ".mkv", is what tells programs what the file is. */
export function buildRename(line: Entry | undefined, entry: FileEntry | undefined, problem: string, hue: number, t: Messages): KeyboardView {
  const text = filesTextsFor(t);
  const { ending } = parts(entry ?? { name: "", kind: "other" });
  return { ...buildEntry(line, t), title: text.rename, path: shorten(entry?.name ?? "", 60), hue, placeholder: text.newName, message: problem || (ending && text.ending(ending)), alert: problem !== "" };
}
