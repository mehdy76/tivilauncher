import type { Messages } from "../i18n";
import type { Snapshot } from "../types";
import { settingsOf, type Choices, type MenuId, type Setting } from "./build";
import { rowOf, switchWords, valueNote, wordOf, wordsOf } from "./settings";

/** The settings as phones show them. Go and the page of the phone read these names. */
export interface PhonePage {
  id: string;
  name: string;
  options: PhoneOption[];
}

export interface PhoneOption {
  id: string;
  name: string;
  help: string;
  /** The heading it is under, if its group has one. */
  group: string;
  value: string;
  /** What shows for a line that the phone cannot change. */
  state: string;
  /** None when the phone cannot change it. */
  values: { id: string; name: string; note: string }[];
  /** Each value is a switch, and value names those that are off. */
  many: boolean;
  /** The screen of the TV where it is changed instead. */
  screen: string;
}

/** Those of the TV, in its order, with the pages of the services last. */
const pageIds: MenuId[] = ["general", "display", "home", "saver", "cast", "assistant", "twitch", "weather", "browser", "about", "youtube", "jellyfin"];

/** Lines that are only changed on the TV. The others have their own way on a phone, or none. */
const onTv: Partial<Record<Setting["id"], string>> = {
  youtube: "settings",
  twitch: "settings",
  jellyfin: "settings",
  server: "server",
  groqKey: "settings",
  claudeKey: "settings",
  localModel: "settings",
};

/** The list of the TV, for phones: told rather than written a second time. */
export function settingsForPhone(snapshot: Snapshot, choices: Choices, t: Messages): PhonePage[] {
  const all = settingsOf(snapshot, choices);
  const pages = pageIds.map((id): PhonePage => {
    const options = all.filter(({ menu }) => menu === id).flatMap((setting) => optionOf(setting, snapshot, choices, t));
    return { id, name: t.settings.menu.names[id], options };
  });
  return pages.filter(({ options }) => options.length > 0);
}

function optionOf(setting: Setting, snapshot: Snapshot, choices: Choices, t: Messages): PhoneOption[] {
  const screen = onTv[setting.id];
  if (!("values" in setting || "switches" in setting || screen)) return [];
  const { label, help } = wordsOf(setting, snapshot, t);
  const group = setting.group ? t.settings.menu.groups[setting.group] : "";
  const option: PhoneOption = { id: setting.id, name: label, help, group, value: "", state: "", values: [], many: false, screen: "" };
  if ("values" in setting) {
    // A voice that cannot speak, in another language or not installed, is none.
    const value = setting.id === "voice" && !setting.values.includes(setting.value) ? "off" : setting.value;
    const values = setting.values.map((id) => ({ id, name: wordOf(setting, id, choices, t), note: valueNote(setting, id, snapshot, t) }));
    return [{ ...option, value, values }];
  }
  if ("switches" in setting) {
    const values = setting.switches.map((id) => {
      const { title, missing } = switchWords(setting.id, id, snapshot, t);
      return { id, name: title, note: missing };
    });
    return [{ ...option, value: setting.off, values, many: true }];
  }
  // Nothing of the server's address nor of a key leaves the TV.
  const told = "account" in setting || setting.id === "localModel";
  return [{ ...option, state: told ? rowOf(setting, snapshot, choices, t).value : "", screen: screen! }];
}
