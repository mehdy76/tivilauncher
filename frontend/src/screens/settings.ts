import type { Messages } from "../i18n";
import { windowsReduces } from "../motion.svelte";
import type { ShownName } from "../modules/weather/shown";
import { weatherTextsFor } from "../modules/weather/texts";
import { saverOf } from "../saver/options";
import type { ListView, Question, Row, Screen, Snapshot } from "../types";
import { isInstallable, settingsOf, type Choices, type MenuId, type Setting } from "./build";
import { stateOf as connectionOf } from "./connections";
import { isUnseen, reasonOf as castReason } from "./cast";
import { connectionsTextsFor } from "./connections.texts";
import { isOn, rowWords, type RowId } from "./discover";
import { iconOf } from "./settingsIcons";
import { pcPageId, pcRow, type PcPage, type PcState } from "./settingsPc";
import type { PcSettings } from "./settingsPc.svelte";

export type Values = Extract<Setting, { values: string[] }>;
type Menu = MenuId | "root";

export const linesOf = (snapshot: Snapshot, choices: Choices, menu: Menu, pc?: PcState): Setting[] =>
  settingsOf(snapshot, choices, pc).filter((setting) => setting.menu === menu);

/** Yes or no: a switch rather than a list. */
export const isSwitch = ({ values }: Values): boolean => values.join() === "false,true";

/** Those whose values are shown as pictures, and how many of these in a row. */
export const pictureColumns: Partial<Record<Setting["id"], number>> = { theme: 3, layout: 2, saver: 4, eveningTheme: 3 };

/** One more column for the savers when the photos make a third row of them. */
export const columnsOf = (id: Setting["id"], count: number): number | undefined => (id === "saver" && count > 8 ? 5 : pictureColumns[id]);

/** The pages that lead to a screen, for its title. */
export function pathTo(screen: Screen | "", snapshot: Snapshot, choices: Choices, t: Messages): string {
  const all = settingsOf(snapshot, choices);
  const names: string[] = [];
  let setting = all.find(({ id }) => id === screen);
  if (!setting) return "";
  while (setting && setting.menu !== "root") {
    const { menu }: Setting = setting;
    names.unshift(t.settings.menu.names[menu]);
    setting = all.find((other) => "opens" in other && other.id !== "card" && other.opens === menu);
  }
  return pathOf(t, names);
}

const pathOf = ({ settings }: Messages, names: string[]): string => [settings.title, ...names].join(" › ");

/** One of the lists that open over one another. */
export type Page = { menu: Menu } | { option: Values["id"] | "discoverOff" | "weatherOff" } | { of: PcPage };

export interface SettingsState {
  /** From the first list to the one that shows. */
  pages: Page[];
  focused: number;
  /** Something waits for this answer. */
  asks?: Question | undefined;
  saving: boolean;
  /** Switches of a list turned off, while it is being saved. */
  off?: string | undefined;
  /** The line that could not be changed, and why when it is known. */
  failed: { id: string; reason: string };
  /** Undefined until the PC has answered. */
  pc?: PcSettings | undefined;
}

/** The list that shows. */
export interface SettingsView extends ListView {
  /** Changes with the list. */
  id: string;
  /** How many are under it. */
  depth: number;
  /** Said while a change takes time. */
  saving: string;
  pictures?: { of: string; columns: number; items: { id: string; label: string; used: boolean }[] };
}

export const pageId = (page: Page): string => ("menu" in page ? page.menu : "option" in page ? page.option : pcPageId(page.of));

function titleOf(page: Page, pc: PcSettings | undefined, { settings }: Messages): string {
  if ("menu" in page) return page.menu === "root" ? settings.title : settings.menu.names[page.menu];
  return "option" in page ? settings[page.option] : (pc?.title(page.of) ?? "");
}

export function buildSettings(snapshot: Snapshot, choices: Choices, { pages, focused, asks, saving, off, failed, pc }: SettingsState, t: Messages): SettingsView {
  const text = t.settings;
  const words = text.menu;
  const page = pages.at(-1)!;
  const parents = pages.slice(0, -1).map((parent) => titleOf(parent, pc, t));
  const view: SettingsView = {
    id: pageId(page),
    depth: parents.length,
    title: titleOf(page, pc, t),
    path: pathShort(parents),
    hue: 250, // of no application, and not the red of an error
    note: snapshot.settings.unsaved && !snapshot.configError ? text.unsaved : "",
    saving: saving ? words.saving : pc?.doing ? words.pc.busy : "",
    rows: [],
    focused,
    help: "",
    alert: false,
    asks,
  };
  const reason = (id: string) => (id && failed.id === id ? failed.reason || words.reasons.failed : "");
  if ("of" in page) {
    const rows = pc?.rows(page.of) ?? [];
    const current = rows[focused];
    const problem = current ? reason(current.id) : "";
    if (page.of.page === "hue") {
      const items = rows.map(({ id, label, used }) => ({ id, label, used: Boolean(used) }));
      return { ...view, pictures: { of: "hue", columns: hueColumns, items }, help: problem || words.pc.appsPage.hueHelp, alert: Boolean(problem) };
    }
    // The folder that shows, rather than the names that led to it.
    const path = page.of.page === "pick" && page.of.path ? page.of.path : view.path;
    return { ...view, path, rows, help: problem || (current?.help ?? ""), alert: Boolean(problem) };
  }
  if ("option" in page) {
    const chosen = settingsOf(snapshot, choices, pc?.state).find(({ id }) => id === page.option);
    if (chosen && "values" in chosen) {
      const items = chosen.values.map((value) => ({ id: value, label: wordOf(chosen, value, choices, t), used: value === chosen.value }));
      const note = (value: string) => valueNote(chosen, value, snapshot, t);
      const columns = columnsOf(chosen.id, items.length);
      if (columns) return { ...view, pictures: { of: chosen.id, columns, items }, help: note(items[focused]?.id ?? "") };
      return { ...view, rows: items.map((item) => ({ ...item, value: "", note: note(item.id) })), help: wordsOf(chosen, snapshot, t).help };
    }
    if (!chosen || !("switches" in chosen)) return view;
    const problem = reason(chosen.id);
    const rows = chosen.switches.map((id): Row => {
      const { title, missing } = switchWords(chosen.id, id, snapshot, t);
      const on = isOn(off ?? chosen.off, id);
      return { id, label: title, value: on ? text.shown : text.hidden, on, ...(missing ? { note: missing } : {}) };
    });
    return { ...view, rows, help: problem || words.help[chosen.id], alert: Boolean(problem) };
  }
  const lines = linesOf(snapshot, choices, page.menu, pc?.state);
  const rows = lines.map((setting, i): Row => {
    const row = { ...rowOf(setting, snapshot, choices, t, pc?.state), ...(page.menu === "root" ? iconOf(setting, snapshot) : {}) };
    // Only the line that has the focus says what OK does.
    if (i !== focused) delete row.action;
    if (setting.group && setting.group !== lines[i - 1]?.group) Object.assign(row, words.groups[setting.group] ? { heading: words.groups[setting.group] } : { starts: true });
    if (setting.group && setting.group !== lines[i + 1]?.group && words.footers[setting.group]) row.footer = words.footers[setting.group]!;
    return row;
  });
  const current = lines[focused];
  const problem = current ? reason(current.id) || reasonOf(current, snapshot, t, pc?.state) : "";
  const inside = current && "opens" in current ? linesOf(snapshot, choices, current.opens, pc?.state) : undefined;
  return {
    ...view,
    rows,
    // What is inside, for those who look for an option.
    help: problem || (inside ? inside.map((setting) => wordsOf(setting, snapshot, t).label).join(", ") : current ? wordsOf(current, snapshot, t).help : ""),
    alert: Boolean(problem),
  };
}

/** The way back, without what would not fit in it. */
const pathShort = (names: string[]): string => (names.length > 3 ? [names[0], "…", ...names.slice(-2)] : names).join(" › ");

/** Colours in a row. */
const hueColumns = 6;

/** What a value means, where its name is not enough. */
export function valueNote({ id }: Values, value: string, { cast }: Snapshot, t: Messages): string {
  if (id === "airplayNetwork") return cast.networks?.find(({ card }) => card === value)?.ip ?? "";
  if (id === "remoteNoise" || id === "gibbon" || id === "scream") return ""; // the notes of "normal" and "off" are about others
  const notes = id === "model" ? t.desktop.config.modelNotes : id === "saver" ? t.settings.menu.savers : t.settings.menu.values;
  return notes[value] ?? "";
}

/** The name of a switch in a list of them, and why it has nothing to show. */
export function switchWords(list: "discoverOff" | "weatherOff", id: string, snapshot: Snapshot, t: Messages): { title: string; missing: string } {
  return list === "weatherOff" ? { title: weatherTextsFor(t).shown[id as ShownName], missing: "" } : rowWords(id as RowId, snapshot, t);
}

/** What an option is called, and what it does. */
export function wordsOf(setting: Setting, snapshot: Snapshot, t: Messages): { label: string; help: string } {
  const { menu } = t.settings;
  if ("words" in setting) return setting.words(snapshot, t);
  if ("pc" in setting) return { label: menu.pc.labels[setting.id], help: menu.pc.help[setting.id] };
  if ("opens" in setting) return { label: menu.names[setting.opens], help: "" };
  const help = setting.id === "airplay" || setting.id === "miracast" ? menu.castHelp[setting.id](snapshot.cast.name) : menu.help[setting.id];
  return { label: setting.id === "feeds" ? menu.feeds : t.settings[setting.id], help };
}

/** The name of a value. */
export function wordOf(setting: Values, value: string, choices: Choices, { settings: text }: Messages): string {
  if (setting.id === "language") return choices.language[value] ?? value;
  if (setting.id === "streams") return text.streamLanguages[value] ?? value;
  if (setting.id === "streamCards") return text.streamCardNames[value] ?? value;
  if (setting.id === "remoteNoise") return text.remoteNoiseNames[value] ?? value;
  if (setting.id === "gibbon") return text.gibbonNames[value] ?? value;
  if (setting.id === "scream") return text.screamNames[value] ?? value;
  // "Like Windows" says what that means, when it takes the animations away.
  if (setting.id === "motion") return text.motionNames[value === "system" && windowsReduces() ? "systemOff" : value] ?? value;
  if (setting.id === "scale") return text.percent(Number(value));
  if (setting.id === "transparency") return text.transparencyOf(Number(value));
  if (setting.id === "highlight") return text.highlightNames[value] ?? value;
  if (setting.id === "cookies") return text.cookieNames[value] ?? value;
  if (setting.id === "saver") return text.saverNames[value] ?? value;
  if (setting.id === "saverDelay") return text.minutes(Number(value));
  if (setting.id === "airplayNetwork") return value === "all" ? text.allNetworks : value;
  if (value === "sunset") return text.sunset;
  if (isSwitch(setting)) return value === "true" ? text.yes : text.no;
  return text.names[value] ?? value;
}

/** In a few words, what is chosen behind a line of the first list. */
function pageState(page: MenuId, snapshot: Snapshot, choices: Choices, t: Messages): string {
  const { settings, ui, photos, files } = snapshot;
  const { names, saverNames, menu, signedIn, signedOut } = t.settings;
  switch (page) {
    case "display":
      return names[ui.theme] ?? ui.theme;
    case "home":
      return names[ui.layout] ?? ui.layout;
    case "saver":
      return saverNames[saverOf(ui, photos)] ?? "";
    case "cast":
      return [snapshot.cast.airplay.on ? t.settings.airplay : "", snapshot.cast.miracast.on ? t.settings.miracast : ""].filter(Boolean).join(", ") || t.settings.off;
    case "assistant":
      return names[settings.engine] ?? settings.engine;
    case "youtube":
    case "twitch":
    case "jellyfin": {
      const account = settingsOf(snapshot, choices).find(({ id }) => id === page);
      const state = account && "account" in account ? account.account : "out";
      return state === "in" ? signedIn : state === "out" ? signedOut : t.settings.unconfigured;
    }
    case "weather":
      return snapshot.weather?.place?.name ?? "";
    case "files":
      return files?.phones ? menu.pc.phonesOn : "";
    default:
      return "";
  }
}

export function rowOf(setting: Setting, snapshot: Snapshot, choices: Choices, t: Messages, pc?: PcState): Row {
  const text = t.settings;
  if ("pc" in setting) return pcRow(setting.id, pc, snapshot, t);
  const { states } = text.menu;
  const row: Row = { id: setting.id, label: wordsOf(setting, snapshot, t).label, value: "" };
  if (setting.id === "card") {
    const { status, current, available } = snapshot.update;
    const waits = isInstallable(snapshot);
    return { ...row, label: pc?.name || text.menu.pc.pc, value: waits ? text.updateState[status](current, available) : "", note: `TiviLauncher ${current}`, card: true, opens: true, ...(waits ? { badge: "1" } : {}) };
  }
  if ("opens" in setting) return { ...row, value: pageState(setting.opens, snapshot, choices, t), opens: true };
  if (setting.id === "localModel") return { ...row, value: setting.model, opens: true };
  if ("next" in setting) {
    const { status, current, available } = snapshot.update;
    const action = setting.next === "install" ? text.install(available) : setting.next === "check" ? text.check : "";
    return { ...row, value: text.updateState[status](current, available), action, problem: status === "failed" || status === "offline" };
  }
  if ("trial" in setting) return { ...row, action: text.tryNow };
  if ("forgets" in setting) return { ...row, action: text.menu.forgetCast.yes };
  if ("words" in setting) return { ...row, value: setting.words(snapshot, t).value, opens: true };
  if ("screen" in setting) return { ...row, value: stateOf(setting.id, snapshot, text), opens: true };
  if ("switches" in setting) return { ...row, value: text.menu[setting.id === "weatherOff" ? "shownOf" : "rows"](setting.switches.filter((id) => isOn(setting.off, id)).length, setting.switches.length), opens: true };
  if ("account" in setting) {
    const { status } = snapshot[setting.id];
    if (setting.account === "unconfigured") return { ...row, value: text.unconfigured, disabled: true };
    const value = setting.account === "in" ? text.signedIn : text.signedOut;
    return {
      ...row,
      value: status === "loading" || status === "offline" || status === "refused" ? states[status] : value,
      action: setting.account === "in" ? text.signOut : text.signIn,
      problem: status === "offline" || status === "refused",
    };
  }
  if (setting.id === "airplay" || setting.id === "miracast") {
    const { on, status, percent } = snapshot.cast[setting.id];
    const value = !on || !status ? wordOf(setting, setting.value, choices, t) : status === "downloading" ? text.menu.castDownload(percent ?? 0) : text.menu.castStates[isUnseen(snapshot.cast[setting.id]) ? "failed" : status];
    return { ...row, value, on, problem: on && (status === "failed" || status === "missing" || isUnseen(snapshot.cast[setting.id])) };
  }
  if (isSwitch(setting)) return { ...row, value: wordOf(setting, setting.value, choices, t), on: setting.value === "true" };
  let value = wordOf(setting, setting.value, choices, t);
  if (setting.id === "voice" && snapshot.ui.language !== "fr") value = text.voiceLanguage;
  else if (setting.id === "voice" && !snapshot.settings.voices?.length) value = text.voiceMissing;
  const alone = setting.values.length < 2;
  return { ...row, value, opens: !alone, disabled: alone };
}

/** Of what a screen of its own changes. */
function stateOf(id: Exclude<Extract<Setting, { screen: string }>, { words: unknown }>["id"], snapshot: Snapshot, text: Messages["settings"]): string {
  const { settings, news, phone } = snapshot;
  switch (id) {
    case "feeds":
      return text.appCount((news.feeds ?? []).filter(({ enabled }) => enabled).length, news.feeds?.length ?? 0);
    case "phone":
      return phone.enabled ? text.on : text.off;
    case "server":
      return settings.server.replace(/^https:\/\//, "") || text.noServer;
    case "stats":
      return "";
    default:
      return connectionOf(id, snapshot, connectionsTextsFor(snapshot.ui.language));
  }
}

/** What prevents an option from working, and what to do. */
function reasonOf(setting: Setting, { settings, ui, update, ...snapshot }: Snapshot, { settings: { menu } }: Messages, pc?: PcState): string {
  const { reasons } = menu;
  if (setting.id === "airplay" || setting.id === "miracast") {
    const receiver = snapshot.cast[setting.id];
    if (!receiver.on || (receiver.status !== "failed" && receiver.status !== "missing" && !isUnseen(receiver))) return "";
    return menu.castReasons[castReason(receiver)];
  }
  if (setting.id === "update") return update.status === "failed" ? reasons.updateFailed : update.status === "offline" ? reasons.updateOffline : "";
  if ("account" in setting) {
    const { status } = snapshot[setting.id];
    if (setting.account === "unconfigured") return reasons[setting.id];
    return status === "offline" || status === "refused" ? reasons[status] : "";
  }
  if (setting.id === "engine" && (settings.engine === "groq" || settings.engine === "claude") && pc && !pc.keys[settings.engine]) return reasons.noKey;
  if (setting.id === "voice") return ui.language !== "fr" ? reasons.voiceLanguage : settings.voices?.length ? "" : reasons.voiceMissing;
  if (setting.id === "model" && setting.values.length < 2) return settings.models?.length ? reasons.oneModel : reasons.models;
  return "";
}
