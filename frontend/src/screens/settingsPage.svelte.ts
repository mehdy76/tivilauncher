import { note } from "../newVersion.svelte";
import type { Backend } from "../backend";
import type { Messages } from "../i18n";
import type { Direction } from "../layouts";
import { locate, moveInGrid, type Place } from "../layouts/grid";
import { trial } from "../saver/trial.svelte";
import type { Snapshot } from "../types";
import type { Choices, MenuId, Setting } from "./build";
import { turned } from "./discover";
import type { Press } from "./entry.svelte";
import { buildSettings, isSwitch, linesOf, menus, columnsOf } from "./settings";

interface Context {
  backend: Backend;
  snapshot(): Snapshot;
  t(): Messages;
  /** The user chose a theme, which the evening one must not hide. */
  themeChosen?(): void;
}

/** The place of the mouse for the answers of a question. */
const answers = 2;

/**
 * The settings: the menus, then the options of one, then the values of an option.
 * OK and right go down, Back and left go up. What has the focus is kept while a
 * screen that an option opens is shown.
 */
export class SettingsPage {
  /** Index of the focused menu, whether it is open or not. */
  private menuIndex = $state(0);
  private menu = $state<MenuId>();
  /** The focused option of each menu. */
  private places = $state<Partial<Record<MenuId, Place>>>({});
  /** The option whose values are listed, and the focused one. */
  private choosing = $state<{ option: Setting["id"]; value: Place }>();
  /** Answer that has the focus, when signing out waits for one. */
  private asking = $state<number>();
  private saves = $state(0);
  /** What the switches of a list were turned to, which the snapshot tells later. */
  private off = $state<string>();
  private turning = false;
  private failed = $state("");

  readonly view = $derived.by(() =>
    buildSettings(
      this.context.snapshot(),
      this.choices,
      {
        menu: this.menu,
        option: this.values && this.current?.id,
        focused: !this.menu ? this.menuIndex : this.values ? this.valueIndex : this.line,
        asking: this.asking,
        saving: this.saves > 0,
        failed: this.failed,
        off: this.off,
      },
      this.context.t(),
    ),
  );

  constructor(
    private readonly context: Context,
    private readonly choices: Choices,
  ) {}

  private get lines(): Setting[] {
    return this.menu ? linesOf(this.context.snapshot(), this.choices, this.menu) : [];
  }

  private get line(): number {
    return locate(this.lines.map(({ id }) => id), (this.menu && this.places[this.menu]) ?? { id: "", index: 0 });
  }

  private get current(): Setting | undefined {
    return this.lines[this.line];
  }

  /** Those that are listed, if any. */
  private get values(): string[] | undefined {
    const { current } = this;
    if (!current || current.id !== this.choosing?.option) return undefined;
    return "values" in current ? current.values : "switches" in current ? current.switches : undefined;
  }

  private get valueIndex(): number {
    return locate(this.values ?? [], this.choosing?.value ?? { id: "", index: 0 });
  }

  /** From the Power menu, the settings open at their beginning. */
  reset(): void {
    this.menuIndex = 0;
    this.menu = undefined;
    this.places = {};
    this.stay();
  }

  /** With the mouse. */
  point(index: number, row: number): void {
    if (this.asking !== undefined) {
      if (row === answers) this.asking = index;
    } else this.focus(index);
  }

  press(event: Press, direction?: Direction): void {
    const vertical = direction === "up" || direction === "down";
    if (this.asking !== undefined) this.answer(event, direction, this.asking);
    else if (event.key === "Escape") {
      if (!event.repeat) this.leave();
    } else if (this.values && this.columns > 1) {
      if (direction) this.focus(moveInGrid(this.valueIndex, this.values.length, this.columns, direction));
      else if (!event.repeat) this.choose();
    } else if (vertical) {
      this.focus(this.view.focused + (direction === "up" ? -1 : 1));
    } else if (event.repeat) {
      return;
    } else if (direction === "left") {
      // Not out of the settings, which would surprise.
      if (this.menu) this.leave();
    } else if (!this.menu) {
      this.menu = menus[this.menuIndex]!.id;
      this.failed = "";
    } else if (this.values) {
      if (!direction) this.choose();
    } else if (this.current) {
      this.enter(this.current, direction === "right");
    }
  }

  /** LB and RB: the menu before or after, open if this one is. */
  turnMenu(by: -1 | 1): void {
    const next = menus[this.menuIndex + by];
    if (!next || this.values || this.asking !== undefined) return;
    this.menuIndex += by;
    this.failed = "";
    if (this.menu) this.menu = next.id;
  }

  private get columns(): number {
    return (this.current && columnsOf(this.current.id, this.values?.length ?? 0)) ?? 1;
  }

  /** In the list that shows, and never out of it. */
  private focus(index: number): void {
    const list = this.values ?? (this.menu ? this.lines.map(({ id }) => id) : menus.map(({ id }) => id));
    const place = { index: Math.max(0, Math.min(list.length - 1, index)), id: "" };
    place.id = list[place.index] ?? "";
    if (this.values) {
      this.choosing = { ...this.choosing!, value: place };
      if (this.current && "switches" in this.current) this.failed = "";
    }
    else if (this.menu) {
      if (place.id !== this.current?.id) this.failed = "";
      this.places[this.menu] = place;
    } else this.menuIndex = place.index;
  }

  /** One level up. */
  private leave(): void {
    if (this.values) {
      this.choosing = undefined;
      if (!this.turning) this.off = undefined;
    } else if (this.menu) this.menu = undefined;
    else void this.context.backend.closeScreen();
  }

  private stay(): void {
    this.choosing = this.asking = undefined;
    this.failed = "";
    if (!this.turning) this.off = undefined;
  }

  /** OK on an option. Right only opens: it changes nothing. */
  private enter(setting: Setting, opening: boolean): void {
    const { backend } = this.context;
    if ("values" in setting) {
      if (isSwitch(setting)) {
        if (!opening) void this.save(setting.id, setting.value === "true" ? "false" : "true");
      } else if (setting.values.length > 1) this.choosing = { option: setting.id, value: { id: setting.value, index: 0 } };
    } else if ("switches" in setting) this.choosing = { option: setting.id, value: { id: "", index: 0 } };
    else if ("screen" in setting) void backend.show(setting.screen);
    else if (opening) return;
    else if ("trial" in setting) trial.on = true;
    else if ("next" in setting) {
      if (setting.next === "install") note.open = true;
      else if (setting.next) void backend.continueUpdate();
    } else if (setting.account === "out") void backend.show(setting.id);
    else if (setting.account === "in") this.asking = 0;
  }

  /** Applies the value, whose name then shows next to its option. */
  private choose(): void {
    const { current, values } = this;
    const value = values?.[this.valueIndex];
    // The list stays: there may be others to turn.
    if (current && "switches" in current) return void this.turn(current.id, current.off, value!);
    this.choosing = undefined;
    // The one already in use as well: in the evening, another one may show.
    if (current?.id === "theme" && value !== undefined) this.context.themeChosen?.();
    if (current && "values" in current && value !== undefined && value !== current.value) void this.save(current.id, value);
  }

  /** One change at a time, each with what the ones before it did. */
  private async turn(option: Setting["id"], saved: string, row: string): Promise<void> {
    this.off = turned(this.off ?? saved, row);
    if (this.turning) return;
    this.turning = true;
    let sent: string | undefined;
    while (this.off !== sent && !(sent !== undefined && this.failed)) {
      sent = this.off;
      await this.save(option, sent!);
    }
    this.turning = false;
    // It was not kept, or nobody looks any more.
    if (this.failed || !this.values) this.off = undefined;
  }

  private async save(option: Setting["id"], value: string): Promise<void> {
    this.saves++;
    this.failed = "";
    try {
      await this.context.backend.setOption(option, value);
    } catch {
      this.failed = option;
    } finally {
      this.saves--;
    }
  }

  private answer(event: Press, direction: Direction | undefined, focused: number): void {
    if (direction) this.asking = direction === "left" ? 0 : direction === "right" ? 1 : focused;
    else if (!event.repeat) {
      this.asking = undefined;
      const { current } = this;
      if (event.key === "Enter" && focused === 1 && current && "account" in current) void this.context.backend.signOut(current.id);
    }
  }
}
