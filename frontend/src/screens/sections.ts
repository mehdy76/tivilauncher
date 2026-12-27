import type { Messages } from "../i18n";
import type { SettingsView, Snapshot } from "../types";
import { buildSettings, settingsOf, type Choices, type Setting } from "./build";

export const sectionIds = ["appearance", "accounts", "assistant", "content", "system"] as const;
export type SectionId = (typeof sectionIds)[number];

/**
 * Where each line of settingsOf shows, in its order there. To add one: add it to
 * settingsOf, with its words in i18n, then here. Those that are not here are in the
 * last section, never lost.
 */
const places: Record<string, SectionId> = {
  language: "appearance", theme: "appearance", layout: "appearance", keyboard: "appearance",
  youtube: "accounts", twitch: "accounts", server: "accounts", jellyfin: "accounts",
  engine: "assistant", model: "assistant", voice: "assistant",
  apps: "content", chat: "content", streams: "content", city: "content", feeds: "content",
  phone: "system", update: "system",
  saver: "appearance", saverDelay: "appearance", saverTry: "appearance",
};

export const sectionOf = (id: string): SectionId => places[id] ?? "system";

export const linesOf = (snapshot: Snapshot, choices: Choices, section: SectionId): Setting[] =>
  settingsOf(snapshot, choices).filter(({ id }) => sectionOf(id) === section);

export interface SectionsView extends SettingsView {
  sections: { id: SectionId; label: string }[];
  section: number;
  /** The names of the sections have the focus, rather than the lines. */
  outside: boolean;
  /** Shown instead of the rest: every theme, drawn with itself. */
  themes?: { items: { id: string; label: string; used: boolean }[]; focused: number };
}

export interface SectionsState {
  section: number;
  outside: boolean;
  /** Among the lines of the section. */
  line: number;
  confirming: boolean;
  /** Focused theme while they are shown. */
  theme?: number;
}

export function buildSections(snapshot: Snapshot, choices: Choices, state: SectionsState, t: Messages): SectionsView {
  const text = t.settings;
  const id = sectionIds[state.section]!;
  const line = linesOf(snapshot, choices, id)[state.line];
  const focused = state.outside ? -1 : settingsOf(snapshot, choices).findIndex((setting) => setting.id === line?.id);
  const all = buildSettings(snapshot, choices, focused, state.confirming, t);
  const choosing = state.theme !== undefined;
  return {
    ...all,
    title: choosing ? text.theme : text.title,
    items: all.items
      .filter((item) => sectionOf(item.id) === id)
      // Its values are shown, rather than gone through blindly.
      .map((item) => (item.id === "theme" ? { ...item, choice: false, action: line?.id === "theme" && !state.outside ? { button: t.ok, label: text.change } : undefined } : item)),
    focused: state.outside ? -1 : state.line,
    sections: sectionIds.map((section) => ({ id: section, label: text.sections[section] })),
    section: state.section,
    outside: state.outside,
    themes: choosing
      ? { items: choices.theme.map((theme) => ({ id: theme, label: text.names[theme] ?? theme, used: theme === snapshot.ui.theme })), focused: state.theme! }
      : undefined,
  };
}
