import { untrack } from "svelte";
import type { Backend } from "../backend";
import type { Direction } from "../layouts";
import type { Press } from "./entry.svelte";
import { buildStats, deviceList, freshStats, programList, record, sorts, tabs, type StatsState } from "./stats";

const interval = 1000;
/** How long what happened to a program stays on screen. */
const told = 6000;

interface Context {
  backend: Backend;
  snapshot(): { ui: { language: string } };
}

/** The panel "Stats for nerds": what it shows, and what the remote does in it. */
export class StatsPage {
  private state = $state.raw<StatsState>(freshStats());
  private reading = false;
  /** Of the looks: an answer of an earlier one is dropped. */
  private look = 0;
  private forget: ReturnType<typeof setTimeout> | undefined;

  readonly view = $derived.by(() => buildStats(this.state, this.context.snapshot().ui.language));

  constructor(private readonly context: Context) {}

  /** Looks at the PC every second for as long as the panel is open. */
  watch(): () => void {
    // The chosen disk and card stay chosen from one look to the next.
    // Untracked: the effect that opens the panel must not depend on what it writes.
    untrack(() => (this.state = { ...freshStats(), disk: this.state.disk, card: this.state.card }));
    this.look++;
    this.reading = false;
    void this.read();
    const timer = setInterval(() => void this.read(), interval);
    return () => {
      clearInterval(timer);
      clearTimeout(this.forget);
      this.look++;
    };
  }

  private async read(): Promise<void> {
    if (this.reading) return;
    this.reading = true;
    const look = this.look;
    try {
      const sample = await this.context.backend.stats();
      if (look === this.look && sample) {
        this.change({ sample, history: record(this.state.history, sample) });
        // Every card may be gone while the focus is on their list.
        const device = tabs[this.state.tab] === "disk" || tabs[this.state.tab] === "network";
        if (this.state.inList && device && deviceList(this.state).ids.length === 0) this.change({ inList: false });
      }
    } finally {
      if (look === this.look) this.reading = false;
    }
  }

  private change(change: Partial<StatsState>): void {
    this.state = { ...this.state, ...change };
  }

  press({ key, repeat }: Press, direction?: Direction): void {
    const { asking, inList, tab, sort, answer } = this.state;
    if (asking) {
      if (direction === "left" || direction === "right") this.change({ answer: direction === "left" ? 0 : 1 });
      else if (!direction && !repeat) void this.decide(key === "Enter" && answer === 1);
    } else if (key === "Escape") {
      if (repeat) return;
      if (inList) this.change({ inList: false });
      else void this.context.backend.show("settings");
    } else if (inList && tabs[tab] !== "processes") {
      // Moving in the list shows the graph of that one, as with the pages.
      if (direction === "up" || direction === "down") this.choose(deviceList(this.state).index + (direction === "up" ? -1 : 1));
      else if (direction === "left") this.change({ inList: false });
    } else if (inList) {
      const locale = this.context.snapshot().ui.language;
      const { programs, index } = programList(this.state, locale);
      if (direction === "up" || direction === "down") {
        const next = Math.max(0, Math.min(programs.length - 1, index + (direction === "up" ? -1 : 1)));
        this.focusOn(next);
      } else if (direction) {
        const by = direction === "left" ? -1 : 1;
        if (!repeat) this.change({ sort: sorts[(sorts.indexOf(sort) + by + sorts.length) % sorts.length]!, focus: { id: "", index: 0 } });
      } else if (!repeat) {
        const program = programs[index];
        if (program && !program.refused) this.change({ asking: program, answer: 0, result: null });
      }
    } else if (direction === "up" || direction === "down") {
      this.change({ tab: Math.max(0, Math.min(tabs.length - 1, tab + (direction === "up" ? -1 : 1))) });
    } else if (tabs[tab] === "processes" && (direction === "right" || (key === "Enter" && !repeat))) {
      this.change({ inList: true });
      this.focusOn(programList(this.state, this.context.snapshot().ui.language).index);
    } else if (deviceList(this.state).ids.length > 1 && (direction === "right" || (key === "Enter" && !repeat))) {
      this.change({ inList: true });
      this.choose(deviceList(this.state).index);
    }
  }

  /** LB and RB. */
  turn(by: -1 | 1): void {
    if (this.state.asking) return;
    this.change({ tab: Math.max(0, Math.min(tabs.length - 1, this.state.tab + by)), inList: false });
  }

  private choose(index: number): void {
    const { key, ids } = deviceList(this.state);
    const id = ids[Math.max(0, Math.min(ids.length - 1, index))];
    if (id !== undefined) this.change(key === "disk" ? { disk: id } : { card: id });
  }

  private focusOn(index: number): void {
    const program = programList(this.state, this.context.snapshot().ui.language).programs[index];
    this.change({ focus: { id: program?.id ?? "", index } });
  }

  private async decide(end: boolean): Promise<void> {
    const program = this.state.asking;
    this.change({ asking: null });
    if (!end || !program) return;
    const look = this.look;
    const code = await this.context.backend.endProgram(program.processes);
    if (look !== this.look) return;
    this.change({ result: { code, name: program.name } });
    clearTimeout(this.forget);
    this.forget = setTimeout(() => this.change({ result: null }), told);
  }

  /** What the mouse points at: a tab, a row of a list or an answer. */
  point(index: number, row: number): void {
    if (row === 2) this.change({ answer: index });
    else if (this.state.asking) return;
    else if (row === 1) {
      this.change({ inList: true });
      if (tabs[this.state.tab] === "processes") this.focusOn(index);
      else this.choose(index);
    } else this.change({ tab: index, inList: false });
  }
}
