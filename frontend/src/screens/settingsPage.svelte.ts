import { note } from "../newVersion.svelte";
import type { Backend } from "../backend";
import type { Messages } from "../i18n";
import type { Direction } from "../layouts";
import { locate, moveInGrid, type Place } from "../layouts/grid";
import { trial } from "../saver/trial.svelte";
import type { Snapshot } from "../types";
import type { Choices, Setting } from "./build";
import { turned } from "./discover";
import type { Entry, Press } from "./entry.svelte";
import { buildSettings, columnsOf, isSwitch, linesOf, pageId, type Page, type Values } from "./settings";
import { PcSettings } from "./settingsPc.svelte";

interface Context {
  backend: Backend;
  snapshot(): Snapshot;
  t(): Messages;
  /** The user chose a theme, which the evening one must not hide. */
  themeChosen?(): void;
}

/** The place of the mouse for the answers of a question. */
const answers = 2;
const services = { youtube: "YouTube", twitch: "Twitch", jellyfin: "Jellyfin" };
const root: Page = { menu: "root" };

/**
 * The settings: lists that open over one another, as on a phone. OK and right go down,
 * Back and left go up by one, on the line that was left. Where the user is stays while
 * a screen that a line opens is shown.
 */
export class SettingsPage {
  private opened = $state.raw<Page[]>([root]);
  /** The line that has the focus, in each list. */
  private places = $state<Record<string, Place>>({});
  private saves = $state(0);
  /** What the switches of a list were turned to, which the snapshot tells later. */
  private off = $state<string>();
  private turning = false;
  private failed = $state("");
  readonly pc: PcSettings;

  readonly view = $derived.by(() => {
    const { pc } = this;
    return buildSettings(
      this.context.snapshot(),
      this.choices,
      {
        pages: this.pages,
        focused: this.focused,
        asks: pc.question,
        saving: this.saves > 0,
        off: this.off,
        failed: this.failed ? { id: this.failed, reason: "" } : pc.failed,
        pc,
      },
      this.context.t(),
    );
  });

  constructor(
    private readonly context: Context,
    private readonly choices: Choices,
  ) {
    this.pc = new PcSettings({
      backend: context.backend,
      snapshot: () => context.snapshot(),
      t: () => context.t(),
      open: (page, at) => this.push({ of: page }, at),
      leave: () => this.pop(),
      leavePicker: () => {
        while ("of" in this.page && this.page.of.page === "pick") this.pop();
      },
    });
  }

  /** A list of values goes with its option. */
  private get pages(): Page[] {
    const last = this.opened.at(-1)!;
    return "option" in last && !this.settingOf(last.option) ? this.opened.slice(0, -1) : this.opened;
  }

  private get page(): Page {
    return this.pages.at(-1)!;
  }

  private settingOf(id: Setting["id"]): Setting | undefined {
    const { opened } = this;
    const menu = opened.findLast((page) => "menu" in page);
    return menu && "menu" in menu ? linesOf(this.context.snapshot(), this.choices, menu.menu, this.pc.state).find((setting) => setting.id === id) : undefined;
  }

  /** The options of the page that shows, if it has any. */
  private get lines(): Setting[] {
    return "menu" in this.page ? linesOf(this.context.snapshot(), this.choices, this.page.menu, this.pc.state) : [];
  }

  /** What the focus goes through. */
  private get ids(): string[] {
    const { page } = this;
    if ("menu" in page) return this.lines.map(({ id }) => id);
    if ("of" in page) return this.pc.rows(page.of).map(({ id }) => id);
    const setting = this.settingOf(page.option);
    return setting && "values" in setting ? setting.values : setting && "switches" in setting ? setting.switches : [];
  }

  private get focused(): number {
    return locate(this.ids, this.places[pageId(this.page)] ?? { id: "", index: 0 });
  }

  /** What is being typed, over everything else. */
  get entry(): Entry | undefined {
    return this.pc.entry;
  }

  /** From the Power menu, the settings open at their beginning. */
  reset(): void {
    this.opened = [root];
    this.places = {};
    this.pc.reset();
    this.stay();
  }

  /** The settings show: the window of the PC may have changed something. */
  shown(): void {
    void this.pc.read();
  }

  /** With the mouse. */
  point(index: number, row: number): void {
    const { asking, entry } = this.pc;
    if (entry) entry.place = { row, column: index };
    else if (asking) {
      if (row === answers) this.pc.asking = { ...asking, focused: index };
    } else if (!this.pc.moving) this.focus(index);
  }

  press(event: Press, direction?: Direction): void {
    const { pc, columns } = this;
    const vertical = direction === "up" || direction === "down";
    if (pc.entry) pc.entry.press(event, direction);
    else if (pc.asking) this.answer(event, direction);
    else if (pc.moving) this.carry(event, direction);
    else if (event.key === "Escape") {
      if (!event.repeat) this.leave();
    } else if (columns > 1) {
      if (direction) this.focus(moveInGrid(this.focused, this.ids.length, columns, direction));
      else if (!event.repeat) this.choose();
    } else if (vertical) {
      this.focus(this.focused + (direction === "up" ? -1 : 1));
    } else if (event.repeat) {
      return;
    } else if (direction === "left") {
      // Not out of the settings, which would surprise.
      if (this.pages.length > 1) this.leave();
    } else this.enter(direction === "right");
  }

  /** LB and RB: the group before or after in the first list, or the page next to this one. */
  turnMenu(by: -1 | 1): void {
    const { pc, pages, page } = this;
    if (pc.entry || pc.asking || pc.moving || pages.length > 2 || !("menu" in page)) return;
    const lines = linesOf(this.context.snapshot(), this.choices, "root", pc.state);
    this.failed = "";
    if (pages.length === 1) {
      const starts = lines.flatMap(({ group }, i) => (group !== lines[i - 1]?.group ? [i] : []));
      const next = by > 0 ? starts.find((i) => i > this.focused) : starts.findLast((i) => i < this.focused);
      if (next !== undefined) this.focus(next);
      return;
    }
    const others = lines.flatMap((line) => ("opens" in line && line.id !== "card" ? [line] : []));
    const next = others[others.findIndex(({ opens }) => opens === page.menu) + by];
    if (!next) return;
    this.places["root"] = { id: next.id, index: 0 };
    this.opened = [root, { menu: next.opens }];
  }

  private get columns(): number {
    const { page, view } = this;
    if ("of" in page) return view.pictures?.columns ?? 1;
    return "option" in page ? (columnsOf(page.option, this.ids.length) ?? 1) : 1;
  }

  /** In the list that shows, and never out of it. */
  private focus(index: number): void {
    const { ids } = this;
    const at = Math.max(0, Math.min(ids.length - 1, index));
    if (at !== this.focused) {
      this.failed = "";
      this.pc.failed = { id: "", reason: "" };
    }
    this.places[pageId(this.page)] = { index: at, id: ids[at] ?? "" };
  }

  /** The lists of options keep their line, the others start on what is in use. */
  private push(page: Page, at = ""): void {
    if (!("menu" in page)) this.places[pageId(page)] = { id: at, index: 0 };
    this.failed = "";
    this.opened = [...this.pages, page];
    if ("of" in page) this.pc.opened(page.of);
  }

  private pop(): void {
    if (this.pages.length > 1) this.opened = this.pages.slice(0, -1);
  }

  private leave(): void {
    if (this.pages.length === 1) return void this.context.backend.closeScreen();
    this.pop();
    this.stay();
  }

  private stay(): void {
    this.failed = "";
    this.pc.failed = { id: "", reason: "" };
    if (!this.turning) this.off = undefined;
  }

  /** OK on a line. Right only opens: it changes nothing. */
  private enter(opening: boolean): void {
    const { page, focused, pc } = this;
    if ("of" in page) {
      const row = pc.rows(page.of)[focused];
      if (row && (!opening || row.opens)) pc.press(page.of, row);
      return;
    }
    if ("option" in page) {
      if (!opening) this.choose();
      return;
    }
    const setting = this.lines[focused];
    if (!setting) return;
    const { backend } = this.context;
    if ("pc" in setting) {
      if (!pc.doing && (!opening || this.view.rows[focused]?.opens)) pc.enter(setting.id);
    } else if ("opens" in setting) this.push({ menu: setting.opens });
    else if (setting.id === "localModel") this.push({ of: { page: "model" } }, setting.model);
    else if ("values" in setting) {
      if (isSwitch(setting)) {
        if (!opening) void this.save(setting.id, setting.value === "true" ? "false" : "true");
      } else if (setting.values.length > 1) this.push({ option: setting.id }, setting.value);
    } else if ("switches" in setting) this.push({ option: setting.id });
    else if ("screen" in setting) void backend.show(setting.screen);
    else if (opening) return;
    else if ("trial" in setting) trial.on = true;
    else if ("forgets" in setting) pc.ask(this.context.t().settings.menu.forgetCast, () => backend.forgetCast());
    else if ("next" in setting) {
      if (setting.next === "install") note.open = true;
      else if (setting.next) void backend.continueUpdate();
    } else if (setting.account === "out") void backend.show(setting.id);
    else if (setting.account === "in") {
      const { settings } = this.context.t();
      const { title, text } = settings.menu.signOut;
      const { id } = setting;
      pc.ask({ title: title(services[id]), text, yes: settings.signOut }, () => backend.signOut(id));
    }
  }

  /** Applies the value, whose name then shows next to its option. */
  private choose(): void {
    const { page, focused, pc } = this;
    if ("of" in page) {
      const row = pc.rows(page.of)[focused];
      return row && pc.press(page.of, row);
    }
    if (!("option" in page)) return;
    const setting = this.settingOf(page.option);
    const value = this.ids[focused];
    if (!setting || value === undefined) return;
    // The list stays: there may be others to turn.
    if ("switches" in setting) return void this.turn(setting.id, setting.off, value);
    this.pop();
    // The one already in use as well: in the evening, another one may show.
    if (setting.id === "theme") this.context.themeChosen?.();
    if ("values" in setting && value !== setting.value) void this.save((setting as Values).id, value);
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
    if (this.failed || !("option" in this.page && this.page.option === option)) this.off = undefined;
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

  private answer(event: Press, direction?: Direction): void {
    const { pc } = this;
    const { focused } = pc.asking!;
    if (direction) pc.asking = { ...pc.asking!, focused: direction === "left" ? 0 : direction === "right" ? 1 : focused };
    else if (!event.repeat) pc.answer(event.key === "Enter" && focused === 1);
  }

  /** An application follows the arrows, until OK. */
  private carry(event: Press, direction?: Direction): void {
    const { pc } = this;
    if (direction === "up" || direction === "down") pc.carry(direction === "up" ? -1 : 1);
    else if (direction || event.repeat || pc.doing) return;
    else if (event.key === "Escape") pc.moving = undefined;
    else void pc.drop();
  }
}
