import type { Backend } from "../backend";
import type { Messages } from "../i18n";
import type { Direction } from "../layouts";
import { locate, moveInGrid, type Place } from "../layouts/grid";
import { trial } from "../saver/trial.svelte";
import type { Snapshot } from "../types";
import { step, type Choices, type Setting } from "./build";
import type { Press } from "./entry.svelte";
import { buildSections, linesOf, sectionIds, type SectionId } from "./sections";

interface Context {
  backend: Backend;
  snapshot(): Snapshot;
  t(): Messages;
}

export const themeColumns = 3;

/**
 * The settings: sections on the left, the lines of one of them on the right. What
 * has the focus is kept while a screen that a line opens is shown.
 */
export class SettingsPage {
  private section = $state(0);
  private outside = $state(true);
  private places = $state<Partial<Record<SectionId, Place>>>({});
  /** Signing out waits for a second OK. */
  private confirming = $state(false);
  private theme = $state<number>();

  readonly view = $derived.by(() =>
    buildSections(
      this.context.snapshot(),
      this.choices,
      { section: this.section, outside: this.outside, line: this.line, confirming: this.confirming, theme: this.theme },
      this.context.t(),
    ),
  );

  constructor(
    private readonly context: Context,
    private readonly choices: Choices,
  ) {}

  private get lines(): Setting[] {
    return linesOf(this.context.snapshot(), this.choices, sectionIds[this.section]!);
  }

  private get line(): number {
    return locate(this.lines.map(({ id }) => id), this.places[sectionIds[this.section]!] ?? { id: "", index: 0 });
  }

  private set line(index: number) {
    this.places[sectionIds[this.section]!] = { id: this.lines[index]?.id ?? "", index };
  }

  /** From the menu, the settings open at their beginning. */
  reset(): void {
    this.section = 0;
    this.outside = true;
    this.places = {};
    this.confirming = false;
    this.theme = undefined;
  }

  /** With the mouse. The sections are in row -1. */
  point(index: number, row: number): void {
    if (this.theme !== undefined) this.theme = index;
    else if (row < 0) {
      this.section = index;
      this.outside = true;
      this.confirming = false;
    } else {
      if (index !== this.line) this.confirming = false;
      this.outside = false;
      this.line = index;
    }
  }

  press(event: Press, direction?: Direction): void {
    if (this.theme !== undefined) this.choose(event, direction, this.theme);
    else if (this.outside) this.browse(event, direction);
    else this.change(event, direction);
  }

  private browse(event: Press, direction?: Direction): void {
    if (event.key === "Escape") void this.context.backend.closeScreen();
    else if (direction === "up" || direction === "down") {
      this.section = Math.max(0, Math.min(sectionIds.length - 1, this.section + (direction === "up" ? -1 : 1)));
    } else if (direction !== "left" && !event.repeat) this.outside = this.lines.length === 0;
  }

  /** Applied at once: the whole screen shows it. */
  private choose(event: Press, direction: Direction | undefined, focused: number): void {
    const { theme } = this.choices;
    if (event.key === "Escape") this.theme = undefined;
    else if (direction) this.theme = moveInGrid(focused, theme.length, themeColumns, direction);
    else if (!event.repeat) void this.context.backend.setOption("theme", theme[focused]!);
  }

  private change(event: Press, direction?: Direction): void {
    const { backend } = this.context;
    const { lines } = this;
    const current = lines[this.line];
    const confirming = this.confirming;
    if (!event.repeat) this.confirming = false;
    if (event.key === "Escape") {
      if (!confirming && !event.repeat) this.outside = true;
      return;
    }
    if (direction === "up" || direction === "down") {
      this.line = Math.max(0, Math.min(lines.length - 1, this.line + (direction === "up" ? -1 : 1)));
      return;
    }
    if (event.repeat || !current) return;
    if ("values" in current && current.id !== "theme") {
      const value = step(current.values, current.value, direction === "left" ? -1 : 1);
      if (current.values.length > 1) void backend.setOption(current.id, value);
    } else if (direction === "left") this.outside = true;
    else if (direction) return;
    else if (current.id === "theme") this.theme = Math.max(0, this.choices.theme.indexOf(this.context.snapshot().ui.theme));
    else if ("screen" in current) void backend.show(current.screen);
    else if ("trial" in current) trial.on = true;
    else if ("next" in current) {
      if (current.next) void backend.continueUpdate();
    } else if ("account" in current) {
      if (current.account === "out") void backend.show(current.id);
      else if (current.account === "in" && confirming) void backend.signOut(current.id);
      else this.confirming = current.account === "in";
    }
  }
}
