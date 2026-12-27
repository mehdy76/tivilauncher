import type { AppEntry, Models, Remote } from "../desktop/backend";
import { absent, chosen, defaults, ollamaChoices } from "../desktop/models";
import { nameOf } from "../desktop/apps";
import type { Messages } from "../i18n";
import type { Drive, FileEntry, Listing, Start } from "../modules/files/types";
import { filesTextsFor } from "../modules/files/texts";
import type { Row, Snapshot } from "../types";

/** The settings that name programs, folders and keys. Mirrors PCSettings, in Go. */
export interface PcState {
  name: string;
  installed: boolean;
  /** This account starts on the launcher. */
  boots: boolean;
  /** Something saved only applies once the launcher has started again. */
  pending: boolean;
  /** The engines whose key is kept. The page never gets it. */
  keys: Record<Remote, boolean>;
  /** An identifier of the user is kept. */
  youtube: boolean;
  builtInYouTube: boolean;
  /** For Twitch, not a secret. */
  clientId: string;
  builtInTwitch: boolean;
  apps: AppEntry[];
  startup: Program[];
  photos: string[];
}

export interface Program {
  exe: string;
  args: string;
}

/** Why a change was refused, or "". */
export type Refusal = "" | "invalid" | "unsaved" | "last";
export type SecretRefusal = "" | "invalid" | "failed";
export type BootsRefusal = "" | keyof Messages["desktop"]["config"]["bootsErrors"];
export type UninstallResult = "done" | keyof Messages["desktop"]["config"]["uninstallErrors"];

/** All of it is in cmd/tivilauncher/settings_windows.go. */
export interface PcApi {
  read(): Promise<PcState>;
  changeApp(id: string, field: "name" | "hue" | "exe" | "args", value: string): Promise<Refusal>;
  addApp(app: AppEntry): Promise<Refusal>;
  removeApp(id: string): Promise<Refusal>;
  /** ids are all of them, hidden ones included. */
  sortApps(ids: string[]): Promise<Refusal>;
  /** An empty program adds or removes the other. */
  changeStartup(from: Program, to: Program): Promise<Refusal>;
  /** The same with "". */
  changePhotoFolder(from: string, to: string): Promise<Refusal>;
  saveKey(engine: Remote, key: string): Promise<SecretRefusal>;
  forgetKey(engine: Remote): Promise<boolean>;
  saveYouTube(id: string, secret: string): Promise<SecretRefusal>;
  forgetYouTube(): Promise<boolean>;
  setTwitchClient(id: string): Promise<Refusal>;
  models(): Promise<Models>;
  /** Tells whether it could. stop gives up: asking again resumes it. */
  download(model: string): { done: Promise<boolean>; stop(): void };
  progress(): Promise<number>;
  setBoots(on: boolean): Promise<BootsRefusal>;
  uninstall(): Promise<UninstallResult>;
  /** Starts again when it could. */
  reset(): Promise<Refusal>;
  restart(): Promise<void>;
}

export const noProgram: Program = { exe: "", args: "" };

/** The options that are neither in the snapshot nor values: see settingsOf. */
export const pcIds = ["repair", "restart", "apps", "start", "reset", "uninstall", "groqKey", "claudeKey", "ownYouTube", "forgetYouTube", "ownTwitch", "photos", "phoneFiles"] as const;
export type PcId = (typeof pcIds)[number];

export type Want = "folder" | "program";

/** A page that only the PC can fill. */
export type PcPage =
  | { page: "apps" | "start" | "photos" | "model" }
  | { page: "key"; engine: Remote }
  | { page: "app" | "hue"; id: string }
  | { page: "program"; of: Program }
  /** path is empty for the disks. */
  | { page: "pick"; want: Want; path: string };

export const pcPageId = (page: PcPage): string => Object.values(page).map((part) => (typeof part === "string" ? part : part.exe + part.args)).join(" ");

/** A line, with what it is for. */
export interface PcRow extends Row {
  help?: string;
}

/** Of what names itself with its path: the last folder, or the disk. */
export const lastOf = (path: string): string => path.replace(/\\+$/, "").split("\\").at(-1) || path;

/** The line of an option, among the others of its page. */
export function pcRow(id: PcId, pc: PcState | undefined, snapshot: Snapshot, t: Messages): PcRow {
  const words = t.settings.menu.pc;
  const row: PcRow = { id, label: words.labels[id], value: "" };
  switch (id) {
    case "repair":
      return { ...row, problem: true };
    case "restart":
      return row;
    case "reset":
    case "uninstall":
    case "forgetYouTube":
      return { ...row, danger: true };
    case "apps":
      return { ...row, value: t.settings.appCount(snapshot.settings.apps.filter(({ hidden }) => !hidden).length, snapshot.settings.apps.length), opens: true };
    case "start":
      return { ...row, value: pc?.boots ? "TiviLauncher" : "", opens: true };
    case "groqKey":
    case "claudeKey":
      return { ...row, value: pc ? (pc.keys[id === "groqKey" ? "groq" : "claude"] ? words.kept : words.toSetUp) : "", opens: true };
    case "ownYouTube":
      return { ...row, value: pc ? (pc.youtube ? words.own : pc.builtInYouTube ? words.builtIn : words.toSetUp) : "", opens: true };
    case "ownTwitch":
      return { ...row, value: pc ? pc.clientId || (pc.builtInTwitch ? words.builtIn : words.toSetUp) : "", opens: true };
    case "photos":
      return { ...row, value: pc ? words.folders(pc.photos.length) : "", opens: true };
    case "phoneFiles":
      return { ...row, value: snapshot.files.phones ? words.allowed : words.refusedAccess, on: snapshot.files.phones };
  }
}

/** The one of ours that is closest to a hue. */
export const hues = Array.from({ length: 12 }, (_, i) => i * 30);
export function nearestHue(hue: number): number {
  const apart = (other: number) => Math.min(Math.abs(hue - other), 360 - Math.abs(hue - other));
  return hues.reduce((best, other) => (apart(other) < apart(best) ? other : best));
}

/** The applications; order is that of a move, not saved yet. */
export function appRows({ apps }: PcState, moving: { id: string; order: string[] } | undefined, { settings, apps: shown }: Snapshot, t: Messages): PcRow[] {
  const words = t.settings.menu.pc.appsPage;
  const list = moving ? moving.order.flatMap((id) => apps.find((app) => app.id === id) ?? []) : apps;
  const rows = list.map((app): PcRow => {
    const known = settings.apps.find(({ id }) => id === app.id);
    const missing = known && !known.installed;
    const hidden = known?.hidden ?? app.hidden;
    return {
      id: app.id, label: app.name, icon: { name: app.icon, hue: app.hue, image: shown.find(({ id }) => id === app.id)?.image ?? "" }, opens: !moving, moves: moving?.id === app.id,
      value: missing ? words.missing : hidden ? words.hidden : "", problem: missing,
      help: moving ? words.moving(app.name) : words.help,
    };
  });
  return moving ? rows : [...rows, { id: "add", label: words.add, value: "", starts: true, adds: true, help: words.addHelp }];
}

/** Everything about one of them. */
export function appPageRows({ apps }: PcState, id: string, { settings }: Snapshot, t: Messages): PcRow[] {
  const words = t.settings.menu.pc.appsPage;
  const index = apps.findIndex((app) => app.id === id);
  const app = apps[index];
  if (!app) return [];
  const known = settings.apps.find((other) => other.id === id);
  const shown = !(known?.hidden ?? app.hidden);
  const rows: PcRow[] = [
    { id: "shown", label: words.shown, value: shown ? t.settings.yes : t.settings.no, on: shown, help: words.shownHelp },
    { id: "move", label: words.move, value: words.place(index + 1, apps.length), opens: true, help: words.moveHelp },
    { id: "name", label: words.name, value: app.name, opens: true, starts: true, help: words.nameHelp },
    { id: "hue", label: words.hue, value: t.settings.menu.pc.hues[nearestHue(app.hue) / 30]!, opens: true, swatch: app.hue, help: words.hueHelp },
  ];
  if (app.exe) {
    const missing = known ? !known.installed : false;
    rows.push(
      { id: "exe", label: words.exe, value: missing ? words.missing : lastOf(app.exe), problem: missing, opens: true, starts: true, help: app.exe.length > 90 ? words.exeHelp : app.exe },
      { id: "args", label: words.args, value: app.args || words.noArgs, opens: true, help: words.argsHelp },
    );
  }
  // Those that come with the launcher can only be hidden.
  if (!app.view && !app.icon) rows.push({ id: "remove", label: words.remove, value: "", danger: true, starts: true, help: words.removeHelp });
  return rows;
}

export function startRows({ boots, startup, installed }: PcState, t: Messages): PcRow[] {
  const words = t.settings.menu.pc.startPage;
  const rows: PcRow[] = [
    { id: "boots", label: words.boots, value: boots ? t.settings.yes : t.settings.no, on: boots, disabled: !installed && !boots, help: installed || boots ? words.bootsHelp : t.desktop.config.bootsErrors["not-installed"] },
  ];
  startup.forEach((program, i) => rows.push({ id: programId(program), label: nameOf(program.exe), value: program.args, opens: true, ...(i ? {} : { heading: words.programs }), help: words.programHelp }));
  rows.push({ id: "add", label: words.add, value: "", adds: true, ...(startup.length ? {} : { heading: words.programs }), footer: startup.length ? "" : words.none, help: words.addHelp });
  return rows;
}

export const programId = ({ exe, args }: Program): string => `program ${exe} ${args}`;

export function programRows({ exe, args }: Program, t: Messages): PcRow[] {
  const { appsPage: words, startPage } = t.settings.menu.pc;
  return [
    { id: "exe", label: words.exe, value: lastOf(exe), opens: true, help: exe.length > 90 ? words.exeHelp : exe },
    { id: "args", label: words.args, value: args || words.noArgs, opens: true, help: words.argsHelp },
    { id: "remove", label: startPage.remove, value: "", danger: true, starts: true, help: startPage.removeHelp },
  ];
}

/** Go refuses more. */
const maxPhotoFolders = 16;

export function photoRows({ photos }: PcState, t: Messages): PcRow[] {
  const words = t.settings.menu.pc.photosPage;
  const rows = photos.map((path, i): PcRow => ({ id: path, label: lastOf(path), value: path, ...(i ? {} : { heading: words.folders }), help: words.folderHelp }));
  if (photos.length < maxPhotoFolders) rows.push({ id: "add", label: words.add, value: "", adds: true, starts: true, help: words.addHelp });
  return rows;
}

export function keyRows(kept: boolean, engine: Remote, t: Messages): PcRow[] {
  const { keyPage: words, help } = t.settings.menu.pc;
  return [
    { id: "enter", label: kept ? words.replace : words.enter, value: "", opens: true, help: help[`${engine}Key`] },
    ...(kept ? [{ id: "forget", label: words.forget, value: "", danger: true, starts: true, help: words.forgetHelp }] : []),
  ];
}

export interface Download {
  model: string;
  percent: number;
}

/** The models of Ollama. Without models, it has not answered yet. */
export function modelRows(models: Models | undefined, inUse: string, download: Download | undefined, t: Messages): PcRow[] {
  const words = t.settings.menu.pc.modelPage;
  const { modelNotes, ollamaErrors } = t.desktop.config;
  const rows: PcRow[] = [];
  if (download) rows.push({ id: "getting", label: words.getting(download.model), value: words.percent(download.percent), help: words.gettingHelp });
  if (!models) return [...rows, { id: "asking", label: words.asking, value: "", disabled: true, help: "" }];
  const name = inUse || defaults.ollama;
  const choices = ollamaChoices(models);
  const used = chosen(choices, name);
  // Named in the settings, and not there.
  if (!used) choices.push({ id: name, gb: 0 });
  const error = models.code && (ollamaErrors[models.code as keyof typeof ollamaErrors] ?? ollamaErrors.other);
  choices.forEach(({ id }, i) => {
    const gone = absent(models, id);
    const gb = models.ollama.find((model) => model.id === id)?.gb ?? 0;
    rows.push({
      id, label: id, note: modelNotes[id] ?? "", used: id === (used || name),
      value: gone ? (gb ? `${words.toGet}, ${words.size(gb)}` : words.toGet) : models.downloaded ? words.here : "",
      ...(i || !download ? {} : { starts: true }),
      help: error || words.use,
    });
  });
  rows.push({ id: "other", label: words.other, value: "", opens: true, starts: true, help: error || words.otherHelp });
  return rows;
}

/** What the picker knows of a folder. */
export type Read = Listing | "loading" | "failed";

/** The disks and the usual folders, where the picker starts. */
export function startPickRows(start: Start | "loading" | "failed", want: Want, t: Messages): PcRow[] {
  const words = t.settings.menu.pc.pick;
  const files = filesTextsFor(t);
  const typed: PcRow = { id: "type", label: words.type, value: "", opens: true, help: words.typeHelp };
  if (typeof start === "string") return [typed, { id: "state", label: start === "loading" ? words.loading : files.startFailed, value: "", disabled: true, starts: true }];
  const drive = ({ path, type }: Drive): PcRow => ({ id: path, label: path.replace(/\\$/, ""), value: files.drive[type], opens: true, help: words.open });
  const rows = [
    ...start.places.map(({ id, path }): PcRow => ({ id: path, label: files.place[id], value: "", opens: true, help: words.open })),
    // Where programs are.
    ...start.drives.map(drive),
  ];
  const first = { [start.places[0]?.path ?? ""]: words.places, [start.drives[0]?.path ?? ""]: words.drives };
  if (want === "program") rows.sort((a, b) => Number(b.id.endsWith(":\\")) - Number(a.id.endsWith(":\\")));
  return [...rows.map((row) => (first[row.id] ? { ...row, heading: first[row.id]! } : row)), { ...typed, starts: true }];
}

export function pickRows(read: Read, want: Want, showsHidden: boolean, t: Messages): PcRow[] {
  const words = t.settings.menu.pc.pick;
  const here: PcRow[] = want === "folder" ? [{ id: "here", label: words.here, value: "", adds: true, help: "" }] : [];
  const only = (label: string, help = ""): PcRow[] => [{ id: "state", label, value: "", disabled: true, help }];
  if (read === "loading") return only(words.loading);
  const { problems } = filesTextsFor(t);
  const problem = read === "failed" ? problems.failed : read.status === "ready" ? undefined : problems[read.status];
  if (problem || typeof read === "string") return only(problem!.title, problem!.text);
  const found = read.entries.filter(({ name, kind }: FileEntry) => kind === "folder" || (want === "program" && /\.exe$/i.test(name)));
  const rows: PcRow[] = found.map(({ name, kind }, i) => ({
    id: `${kind === "folder" ? "in" : "take"} ${name}`,
    label: name, value: "", opens: kind === "folder", ...(i || !here.length ? {} : { starts: true }), help: kind === "folder" ? words.open : words.choose,
  }));
  if (!rows.length) rows.push({ id: "state", label: words.empty[want], value: "", disabled: true, ...(here.length ? { starts: true } : {}) });
  if (read.cut) rows.at(-1)!.footer = words.cut;
  if (read.hidden > 0 && !showsHidden) rows.push({ id: "hidden", label: words.hidden, value: "", starts: true, help: words.hiddenHelp });
  return [...here, ...rows];
}
