import type { Component } from "svelte";
import type { Backend } from "../backend";
import type { Messages } from "../i18n";
import type { Direction } from "../layouts";
import type { GroupId, MenuId } from "../screens/build";
import type { CoreRowId, Mark } from "../screens/discover";
import type { Entry, Press } from "../screens/entry.svelte";
import type { Card, FactForAssistant, Glance, ModuleId, ModuleScreen, PhonePlay, Snapshot, Tile } from "../types";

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
  /** Its line in the settings, if it has any, which opens the screen of the same name. "root" is the first list. */
  setting?: { menu: MenuId | "root"; group?: GroupId; id: ModuleScreen; words(snapshot: Snapshot, t: Messages): SettingWords };
  /** Completes what every tile has. */
  card(card: Card, snapshot: Snapshot, t: Messages): Card;
  /** For the top of the home screen. */
  glance(snapshot: Snapshot, now: Date, t: Messages): Glance | undefined;
  /** What the assistant should know with every question. */
  facts(snapshot: Snapshot, t: Messages): FactForAssistant[];
  /** Something to ask the assistant, or "" when it could not answer. */
  suggestion(snapshot: Snapshot, t: Messages): string;
  /** Its rows in Discover, if any. */
  discover?: ModuleRow[];
  page(context: ModuleContext): Page;
  /** All its screens: it draws the one that the snapshot names. */
  Screens: Component<{ page: Page; clock: string; path: string }>;
}

/** A row of Discover. OK on an entry opens it in the page of the module, see show. */
export interface ModuleRow {
  /** Kept in the settings when the user turns it off: never changes. */
  id: ModuleId | `${ModuleId}-${string}`;
  /** The row of the core that comes next. */
  before: CoreRowId;
  shape: "wide" | "lines";
  /** Of what holding OK opens, when its tile is hidden. */
  name: string;
  title(t: Messages): string;
  /** Next to the icon of the module, when the title is long. */
  short?(t: Messages): string;
  /** Why it has nothing as long as its service is not set up, or "". */
  missing(snapshot: Snapshot, t: Messages): string;
  /** Known by the id of their tile. Without any, the row is left out. */
  entries(snapshot: Snapshot, now: Date, t: Messages): { tile: Tile; ok: string; mark?: Mark }[];
}

export interface SettingWords {
  label: string;
  value: string;
  help: string;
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
  /** An entry of its rows in Discover was chosen: it shows as soon as the screen opens. */
  show?(id: string): void;
  /** It was asked for aloud, with the number that its order gives in Go. */
  asked(number: number): void;
  /** Not called while a line is being typed. */
  press(event: Press, direction?: Direction): void;
  /** A key went up, for what goes on as long as it is held. */
  release?(key: string): void;
  /** What a phone does in the games, whatever shows. */
  phonePlay?(event: PhonePlay): void;
  /** LB and RB of a controller: the tab, the list or the day before or after. */
  turn?(by: -1 | 1): void;
  /** Something goes on by itself, like a slideshow: the screensaver waits. */
  readonly playing?: boolean;
  /** What shows is a line rather than a page: the triggers of a controller go along it. */
  readonly sideways?: boolean;
  /** The mouse, on a place of a line of the screen. */
  point(index: number, line: number): void;
}
