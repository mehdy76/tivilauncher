import type { Component } from "svelte";
import type { Backend } from "../backend";
import type { Messages } from "../i18n";
import type { Direction } from "../layouts";
import type { MenuId } from "../screens/build";
import type { Entry, Press } from "../screens/entry.svelte";
import type { Card, FactForAssistant, Glance, ModuleId, ModuleScreen, Snapshot } from "../types";

/**
 * What a part of the page gives for the core to show it without knowing its name.
 * index.ts lists them. The other half is internal/module, in Go: both share the id.
 */
export interface Module<Page extends ModulePage = any> {
  id: ModuleId;
  hue: number;
  /** Of its tile, filled on a 24 x 24 grid. */
  icon: string;
  /** Its own and the others that it opens. */
  screens: ModuleScreen[];
  /** Its line in the settings, which opens the screen of the same name. */
  setting: { menu: MenuId; id: ModuleScreen; words(snapshot: Snapshot, t: Messages): SettingWords };
  /** Completes what every tile has. */
  card(card: Card, snapshot: Snapshot, t: Messages): Card;
  /** For the top of the home screen. */
  glance(snapshot: Snapshot, now: Date, t: Messages): Glance | undefined;
  /** What the assistant should know with every question. */
  facts(snapshot: Snapshot, t: Messages): FactForAssistant[];
  /** Something to ask the assistant, or "" when it could not answer. */
  suggestion(snapshot: Snapshot, t: Messages): string;
  page(context: ModuleContext): Page;
  /** All its screens: it draws the one that the snapshot names. */
  Screens: Component<{ page: Page; clock: string; path: string }>;
}

export interface SettingWords {
  label: string;
  value: string;
  help: string;
  /** Under the name of the menu. */
  summary: string;
}

export interface ModuleContext {
  backend: Backend;
  snapshot: () => Snapshot;
  t: () => Messages;
  now: () => Date;
  /** The line being typed, which the core owns. */
  entry: () => Entry | undefined;
  setEntry: (entry: Entry | undefined) => void;
  dictate: () => void;
  /** Back leads there, rather than to the module. */
  fromSettings: () => boolean;
}

/** Where the user is in a module. */
export interface ModulePage {
  /** One of its screens is about to show. */
  opened(next: Snapshot): void;
  /** It was asked for aloud, with the number that its order gives in Go. */
  asked(number: number): void;
  /** Not called while a line is being typed. */
  press(event: Press, direction?: Direction): void;
  /** The mouse. */
  point(index: number): void;
}
