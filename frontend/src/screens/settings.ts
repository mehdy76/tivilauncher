import type { Messages } from "../i18n";
import { windowsReduces } from "../motion.svelte";
import { modules } from "../modules";
import type { ShownName } from "../modules/weather/shown";
import { weatherTextsFor } from "../modules/weather/texts";
import type { ListView, Row, Screen, Snapshot } from "../types";
import { confirmation, join, settingsOf, type Choices, type MenuId, type Setting } from "./build";
import { stateOf as connectionOf, summaryOf } from "./connections";
import { connectionsTextsFor } from "./connections.texts";
import { isOn, rowWords, type RowId } from "./discover";

type Account = Extract<Setting, { account: string }>;
export type Values = Extract<Setting, { values: string[] }>;

interface Menu {
  id: MenuId;
  /** Stroked on a 24 x 24 grid. */
  icon: string;
  /** Its present state, in one line. That of the modules follows. */
  summary(snapshot: Snapshot, choices: Choices, t: Messages): string;
}

const services = { youtube: "YouTube", twitch: "Twitch", jellyfin: "Jellyfin" };

/** The first level. What each one holds is said by settingsOf, option by option. */
export const menus: Menu[] = [
  {
    id: "look",
    icon: "M12 3a9 9 0 1 0 0 18c1.500 0 2-1 1.600-2.200-.700-1.800.300-3 2-3H18a3 3 0 0 0 3-3C21 7 17 3 12 3Z M7.500 11v.1 M10.500 7.500v.1 M15 7.800v.1",
    summary: ({ ui }, { language }, { settings: { names } }) => join(names[ui.theme] ?? ui.theme, names[ui.layout] ?? ui.layout, language[ui.language] ?? ""),
  },
  {
    id: "home",
    icon: "M4 4h6.500v6.500H4Z M13.500 4H20v6.500h-6.500Z M4 13.500h6.500V20H4Z M13.500 13.500H20V20h-6.500Z",
    summary: ({ settings }, _, { settings: { menu } }) => menu.summary.apps(settings.apps.filter(({ hidden }) => !hidden).length),
  },
  {
    id: "services",
    icon: "M12 12a4.200 4.200 0 1 0 0-8.400 4.200 4.200 0 0 0 0 8.400Z M4 20.500c.600-4 3.600-6 8-6s7.400 2 8 6",
    summary: (snapshot, choices, t) => {
      const signedIn = settingsOf(snapshot, choices).filter((setting): setting is Account => "account" in setting && setting.account === "in").map(({ id }) => services[id]);
      const { accounts, noAccount } = t.settings.menu.summary;
      return signedIn.length ? accounts(new Intl.ListFormat(t.locale).format(signedIn), signedIn.length) : noAccount;
    },
  },
  {
    id: "voice",
    icon: "M12 14.500a3.500 3.500 0 0 0 3.500-3.500V6.500a3.500 3.500 0 0 0-7 0V11a3.500 3.500 0 0 0 3.500 3.500Z M5 11a7 7 0 0 0 14 0 M12 18v3",
    summary: ({ settings: { engine, voice }, ui }, _, { settings: { names, menu } }) =>
      join(names[engine] ?? engine, ui.language !== "fr" || voice === "off" ? menu.summary.silent : (names[voice] ?? voice)),
  },
  {
    id: "web",
    icon: "M3.500 5h14v14.500h-11a3 3 0 0 1-3-3Z M17.500 9H20.500v8a2.500 2.500 0 0 1-2.500 2.500 M7 9h7 M7 12.500h7 M7 16h4",
    summary: ({ news }, _, { settings: { menu } }) => menu.summary.feeds((news.feeds ?? []).filter(({ enabled }) => enabled).length),
  },
  {
    id: "remote",
    icon: "M8 2.500h8v19H8Z M12 6.500v.1 M12 11.500v.1 M10.500 17h3",
    summary: ({ phone, ui }, _, { settings: { names, menu } }) => join(menu.summary.phone(phone.enabled), menu.summary.keyboard(names[ui.keyboard] ?? ui.keyboard)),
  },
  {
    id: "network",
    icon: "M2.500 9.500a14 14 0 0 1 19 0 M5.700 13a9.200 9.200 0 0 1 12.600 0 M8.900 16.400a4.600 4.600 0 0 1 6.200 0 M12 19.900v.1",
    summary: (snapshot) => summaryOf(snapshot, connectionsTextsFor(snapshot.ui.language)),
  },
  {
    id: "system",
    icon: "M3 4.500h18v12H3Z M8.500 20.500h7 M12 16.500v4",
    summary: ({ update }, _, { settings: { updateState, menu } }) => {
      const state = updateState[update.status](update.current, update.available);
      return ["current", "offline", "ready", "failed"].includes(update.status) ? menu.summary.version(state) : state;
    },
  },
];

export const linesOf = (snapshot: Snapshot, choices: Choices, menu: MenuId): Setting[] =>
  settingsOf(snapshot, choices).filter((setting) => setting.menu === menu);

/** Yes or no: a switch rather than a list. */
export const isSwitch = ({ values }: Values): boolean => values.join() === "false,true";

/** Those whose values are shown as pictures, and how many of these in a row. */
export const pictureColumns: Partial<Record<Setting["id"], number>> = { theme: 3, layout: 2, saver: 4, eveningTheme: 3 };

/** One more column for the savers when the photos make a third row of them. */
export const columnsOf = (id: Setting["id"], count: number): number | undefined => (id === "saver" && count > 8 ? 5 : pictureColumns[id]);

/** The menu that opens a screen, for its title. */
export function pathTo(screen: Screen | "", snapshot: Snapshot, choices: Choices, t: Messages): string {
  const setting = settingsOf(snapshot, choices).find(({ id }) => id === screen);
  return setting ? pathOf(t, setting.menu) : "";
}

const pathOf = ({ settings }: Messages, menu?: MenuId): string => [settings.title, ...(menu ? [settings.menu.names[menu]] : [])].join(" › ");

export interface SettingsState {
  /** None at the first level. */
  menu?: MenuId | undefined;
  /** Whose values are listed. */
  option?: Setting["id"] | undefined;
  /** Among the menus, the options or the values, whichever show. */
  focused: number;
  /** Signing out of the focused service waits for this answer. */
  asking?: number | undefined;
  saving: boolean;
  /** Rows of Discover turned off, while it is being saved. */
  off?: string | undefined;
  /** The option that could not be changed. */
  failed: string;
}

/** One of three levels: the menus, the options of one, the values of an option. */
export interface SettingsView extends ListView {
  /** Changes with the level. */
  id: string;
  /** Said while a change takes time. */
  saving: string;
  menus?: { id: MenuId; icon: string; name: string; summary: string }[];
  pictures?: { of: string; columns: number; items: { id: string; label: string; used: boolean }[] };
}

export function buildSettings(snapshot: Snapshot, choices: Choices, state: SettingsState, t: Messages): SettingsView {
  const text = t.settings;
  const words = text.menu;
  const { menu, option, focused } = state;
  const view = {
    title: text.title,
    hue: 250, // of no application, and not the red of an error
    note: snapshot.settings.unsaved ? text.unsaved : "",
    saving: state.saving ? words.saving : "",
    rows: [] as Row[],
    focused,
    help: "",
    alert: false,
  };
  if (!menu) {
    return {
      ...view,
      id: "menus",
      menus: menus.map(({ id, icon, summary }) => ({ id, icon, name: words.names[id], summary: join(summary(snapshot, choices, t), ...modules.filter(({ setting }) => setting.menu === id).map(({ setting }) => setting.words(snapshot, t).summary)) })),
      // What is inside, for those who look for an option.
      help: linesOf(snapshot, choices, menus[focused]!.id).map((setting) => wordsOf(setting, snapshot, t).label).join(", "),
    };
  }
  const lines = linesOf(snapshot, choices, menu);
  const chosen = lines.find(({ id }) => id === option);
  if (chosen && "values" in chosen) {
    const items = chosen.values.map((value) => ({ id: value, label: wordOf(chosen, value, choices, t), used: value === chosen.value }));
    const notes = chosen.id === "model" ? t.desktop.config.modelNotes : chosen.id === "saver" ? words.savers : words.values;
    const note = (value: string) => notes[value] ?? "";
    const columns = columnsOf(chosen.id, items.length);
    const values = { ...view, id: chosen.id, title: text[chosen.id], path: pathOf(t, menu) };
    if (columns) return { ...values, pictures: { of: chosen.id, columns, items }, help: note(items[focused]?.id ?? "") };
    return { ...values, rows: items.map((item) => ({ ...item, value: "", note: note(item.id) })), help: words.help[chosen.id] };
  }
  if (chosen && "switches" in chosen) {
    const failed = state.failed === chosen.id;
    const rows = chosen.switches.map((id): Row => {
      const { title, missing } = chosen.id === "weatherOff" ? { title: weatherTextsFor(t).shown[id as ShownName], missing: "" } : rowWords(id as RowId, snapshot, t);
      const on = isOn(state.off ?? chosen.off, id);
      return { id, label: title, value: on ? text.shown : text.hidden, on, ...(missing ? { note: missing } : {}) };
    });
    return { ...view, id: chosen.id, title: text[chosen.id], path: pathOf(t, menu), rows, help: failed ? words.reasons.failed : words.help[chosen.id], alert: failed };
  }
  const headed = new Set(lines.map(({ group }) => group)).size > 1;
  const rows = lines.map((setting, i) => {
    const first = headed && setting.group !== lines[i - 1]?.group;
    return { ...rowOf(setting, snapshot, choices, t), heading: first && setting.group ? words.groups[setting.group] : "" };
  });
  const current = lines[focused];
  const reason = current && (state.failed === current.id ? words.reasons.failed : reasonOf(current, snapshot, t));
  const leaves = state.asking !== undefined && current && "account" in current;
  return {
    ...view,
    id: menu,
    title: words.names[menu],
    path: pathOf(t),
    rows: rows.map((row, i) => (i === focused ? row : { ...row, action: "" })),
    help: reason || (current ? wordsOf(current, snapshot, t).help : ""),
    alert: Boolean(reason),
    asks: leaves
      ? confirmation({ title: words.signOut.title(services[current.id]), text: words.signOut.text, yes: text.signOut }, state.asking!, t)
      : undefined,
  };
}

/** What an option is called, and what it does. */
const wordsOf = (setting: Setting, snapshot: Snapshot, t: Messages): { label: string; help: string } =>
  "module" in setting ? setting.module.setting.words(snapshot, t) : { label: t.settings[setting.id], help: t.settings.menu.help[setting.id] };

/** The name of a value. */
function wordOf(setting: Values, value: string, choices: Choices, { settings: text }: Messages): string {
  if (setting.id === "language") return choices.language[value] ?? value;
  if (setting.id === "streams") return text.streamLanguages[value] ?? value;
  if (setting.id === "streamCards") return text.streamCardNames[value] ?? value;
  // "Like Windows" says what that means, when it takes the animations away.
  if (setting.id === "motion") return text.motionNames[value === "system" && windowsReduces() ? "systemOff" : value] ?? value;
  if (setting.id === "scale") return text.percent(Number(value));
  if (setting.id === "transparency") return text.transparencyOf(Number(value));
  if (setting.id === "highlight") return text.highlightNames[value] ?? value;
  if (setting.id === "cookies") return text.cookieNames[value] ?? value;
  if (setting.id === "saver") return text.saverNames[value] ?? value;
  if (setting.id === "saverDelay") return text.minutes(Number(value));
  if (value === "sunset") return text.sunset;
  if (isSwitch(setting)) return value === "true" ? text.yes : text.no;
  return text.names[value] ?? value;
}

function rowOf(setting: Setting, snapshot: Snapshot, choices: Choices, t: Messages): Row {
  const text = t.settings;
  const { states } = text.menu;
  const row: Row = { id: setting.id, label: wordsOf(setting, snapshot, t).label, value: "" };
  if ("next" in setting) {
    const { status, current, available } = snapshot.update;
    const action = setting.next === "install" ? text.install(available) : setting.next === "check" ? text.check : "";
    return { ...row, value: text.updateState[status](current, available), action, problem: status === "failed" || status === "offline" };
  }
  if ("trial" in setting) return { ...row, action: text.tryNow };
  if ("module" in setting) return { ...row, value: setting.module.setting.words(snapshot, t).value, opens: true };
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
  if (isSwitch(setting)) return { ...row, value: wordOf(setting, setting.value, choices, t), on: setting.value === "true" };
  let value = wordOf(setting, setting.value, choices, t);
  if (setting.id === "voice" && snapshot.ui.language !== "fr") value = text.voiceLanguage;
  else if (setting.id === "voice" && !snapshot.settings.voices?.length) value = text.voiceMissing;
  const alone = setting.values.length < 2;
  return { ...row, value, opens: !alone, disabled: alone };
}

/** Of what a screen of its own changes. */
function stateOf(id: Exclude<Extract<Setting, { screen: string }>, { module: unknown }>["id"], snapshot: Snapshot, text: Messages["settings"]): string {
  const { settings, news, phone } = snapshot;
  switch (id) {
    case "apps":
      return text.appCount(settings.apps.filter(({ hidden }) => !hidden).length, settings.apps.length);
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
function reasonOf(setting: Setting, { settings, ui, update, ...snapshot }: Snapshot, { settings: { menu } }: Messages): string {
  const { reasons } = menu;
  if (setting.id === "update") return update.status === "failed" ? reasons.updateFailed : update.status === "offline" ? reasons.updateOffline : "";
  if ("account" in setting) {
    const { status } = snapshot[setting.id];
    if (setting.account === "unconfigured") return reasons[setting.id];
    return status === "offline" || status === "refused" ? reasons[status] : "";
  }
  if (setting.id === "voice") return ui.language !== "fr" ? reasons.voiceLanguage : settings.voices?.length ? "" : reasons.voiceMissing;
  if (setting.id === "model" && setting.values.length < 2) return settings.models?.length ? reasons.oneModel : reasons.models;
  return "";
}

/** Which applications the home screen shows. */
export function buildApps({ settings }: Snapshot, focused: number, t: Messages): ListView {
  const { apps, shown, hidden, missing, unsaved, menu } = t.settings;
  const last = !settings.apps[focused]?.hidden && settings.apps.filter((app) => !app.hidden).length === 1;
  return {
    title: apps,
    hue: 250,
    note: settings.unsaved ? unsaved : "",
    rows: settings.apps.map((app) => {
      const state = app.hidden ? hidden : shown;
      return { id: app.id, label: app.name, value: app.installed ? state : `${state}, ${missing}`, on: !app.hidden };
    }),
    focused,
    help: last ? menu.reasons.lastApp : menu.help.apps,
    alert: last,
  };
}
