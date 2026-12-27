import { speeds, type Chapter, type Order, type Settings, type Track, type View } from "./types";

/** In the order of the bar. */
export type BarAction = "previous" | "play" | "next" | "audio" | "subtitles" | "options" | "restart";
/** What the panel on the right shows. */
export type Sheet = "audio" | "subtitles" | "options" | "chapters";
export type AdjustName = "speed" | "fit" | "audioDelay" | "subtitleSize" | "subtitleDelay";
export type SwitchName = "passthrough" | "autoNext";
export type EndAction = "next" | "again" | "back";

/** A line of the panel. */
export type Row =
  | { kind: "track"; id: number; track?: Track; on: boolean } // without a track: none
  | { kind: "adjust"; name: AdjustName; less: boolean; more: boolean }
  | { kind: "switch"; name: SwitchName; on: boolean }
  | { kind: "chapters" }
  | { kind: "chapter"; index: number; chapter: Chapter; on: boolean };

export interface SessionOptions {
  settings: Settings;
  send(order: Order): void;
  save(settings: Settings): void;
  /** Asks for the settings again: a phone may have changed them. */
  refresh(): void;
  leave(): void;
  close(): void;
}

export const defaults: Settings = {
  audioLanguage: "", subtitleLanguage: "", subtitleSize: 100, subtitleDelay: 0, audioDelay: 0,
  fit: "whole", passthrough: false, autoNext: true,
};

const barTime = 4000;
/** Without a press: a panel leaves a video that plays, and what stands still loses light. */
const idleTime = 60_000;
const welcomeTime = 7000;
/** A short wait is not worth a word. */
const loadingAfter = 500;
const slowAfter = 8000;
export const countdownFrom = 8;
/** The video moves once the key rests. */
const seekRest = 300;
/** With a trigger of a controller. */
const seekPage = 120;
/** The lines of a panel that a trigger goes over. */
const rowPage = 4;
/** A key that is held repeats after a longer time than seekRest: it is still the same move. */
const seekSeries = 800;
/** A held key repeats 30 times a second or more: too fast to stop where one wants. */
const skipPace = 100;
/** How long older news may still tell the place before the move. */
const seekSettles = 2000;
/** Going further would end the video by mistake. */
const beforeEnd = 2;
/** This far in a chapter, going back means its start. */
const chapterStart = 5;
const sizes = { from: 60, to: 200, step: 10 };
const delays = { from: -30, to: 30, step: 0.1 };

const within = (value: number, from: number, to: number): number => Math.max(from, Math.min(value, to));
/** Steps add up without the noise of floating point. */
const tidy = (value: number): number => Math.round(value * 10) / 10 || 0;

/** How far one press goes, after count others in the same direction. */
export function skipStep(count: number, duration: number): number {
  if (count < 5) return 10;
  if (count < 10) return 30;
  if (count < 20) return 60;
  return Math.max(60, Math.round(duration / 3600) * 60);
}

/** What the video does and what the remote does. The page only draws it. */
export class Session {
  view = $state.raw<View>();
  settings = $state.raw<Settings>()!;
  panel = $state<"" | "bar" | Sheet>("");
  /** Of the bar: the line of the time, or the buttons. */
  row = $state<"line" | "buttons">("line");
  button = $state<BarAction>("play");
  /** The line of the panel. */
  focus = $state(0);
  end = $state(0);
  /** The title and what the keys do, when a video starts. */
  welcome = $state(false);
  waiting = $state<"" | "loading" | "slow">("");
  /** Seconds before the next video, 0 when it does not come by itself. */
  countdown = $state(0);
  /** The next video was asked for, and is not there yet. */
  going = $state(false);
  /** Nobody pressed anything for a while, over a picture that does not move. */
  dim = $state(false);
  /** Where the arrows are going, before the video does. */
  private target = $state<number>();
  private clock = $state(performance.now());
  private base = $state.raw({ position: 0, at: 0 });
  private sent?: { to: number; until: number };
  private skips = { count: 0, direction: 0, at: 0 };
  /** Not greeted yet. */
  private fresh = true;
  private timers: Partial<Record<"idle" | "welcome" | "loading" | "slow" | "seek" | "late" | "count", ReturnType<typeof setTimeout>>> = {};

  constructor(private readonly options: SessionOptions) {
    this.settings = options.settings;
  }

  get seeking(): boolean {
    return this.target !== undefined;
  }

  /** In seconds. It goes on between the news of the player: see tick. */
  get position(): number {
    const { view, base, target } = this;
    if (target !== undefined) return target;
    if (!view) return 0;
    const runs = !this.still && !view.loading;
    const position = base.position + (runs ? (Math.max(0, this.clock - base.at) / 1000) * view.speed : 0);
    return within(position, 0, view.duration || Infinity);
  }

  /** The seconds left on the clock of the room. */
  get left(): number {
    return this.view ? Math.max(0, this.view.duration - this.position) / this.view.speed : 0;
  }

  /** Nothing moves on the screen. */
  private get still(): boolean {
    return !this.view || this.view.paused || this.view.ended || this.view.error !== "";
  }

  get bar(): BarAction[] {
    const { view } = this;
    if (!view) return [];
    const shown: [BarAction, boolean][] = [
      ["previous", view.previous], ["play", true], ["next", view.next],
      ["audio", view.audios.length > 0], ["subtitles", view.subtitles.length > 0],
      ["options", true], ["restart", view.duration > 0],
    ];
    return shown.filter(([, shows]) => shows).map(([action]) => action);
  }

  get sheet(): Sheet | undefined {
    return this.panel === "" || this.panel === "bar" ? undefined : this.panel;
  }

  /** Of the panel: what is chosen among, and what stays in sight under it. */
  get rows(): { list: Row[]; below: Row[] } {
    const { view, settings } = this;
    if (!view) return { list: [], below: [] };
    const track = (track: Track, current: number): Row => ({ kind: "track", id: track.id, track, on: track.id === current });
    switch (this.sheet) {
      case "audio":
        return { list: view.audios.map((one) => track(one, view.audio)), below: [] };
      case "subtitles":
        return {
          list: [{ kind: "track", id: 0, on: view.subtitle === 0 }, ...view.subtitles.map((one) => track(one, view.subtitle))],
          below: [
            { kind: "adjust", name: "subtitleSize", less: settings.subtitleSize > sizes.from, more: settings.subtitleSize < sizes.to },
            this.delayRow("subtitleDelay"),
          ],
        };
      case "options":
        return {
          list: [
            ...(view.chapters.length > 0 ? [{ kind: "chapters" } as const] : []),
            { kind: "adjust", name: "speed", less: view.speed > speeds[0], more: view.speed < speeds.at(-1)! },
            { kind: "adjust", name: "fit", less: settings.fit === "fill", more: settings.fit === "whole" },
            this.delayRow("audioDelay"),
            { kind: "switch", name: "passthrough", on: settings.passthrough },
            { kind: "switch", name: "autoNext", on: settings.autoNext },
          ],
          below: [],
        };
      case "chapters":
        return { list: view.chapters.map((chapter, index) => ({ kind: "chapter", index, chapter, on: index === this.chapter })), below: [] };
      default:
        return { list: [], below: [] };
    }
  }

  private delayRow(name: "audioDelay" | "subtitleDelay"): Row {
    return { kind: "adjust", name, less: this.settings[name] > delays.from, more: this.settings[name] < delays.to };
  }

  get focused(): Row | undefined {
    const { list, below } = this.rows;
    return [...list, ...below][this.focus];
  }

  /** The one that plays, or -1. */
  get chapter(): number {
    // A seek stops at the nearest picture, which may be just before.
    return this.view?.chapters.findLastIndex(({ time }) => time <= this.position + 0.5) ?? -1;
  }

  /** What an ended video offers, once nothing comes by itself. */
  get endActions(): EndAction[] {
    return this.view?.next ? ["next", "again", "back"] : ["again", "back"];
  }

  /** What an error offers next to Back. */
  get remedy(): "retry" | "next" | undefined {
    if (!this.view?.error) return undefined;
    if (this.view.error !== "unreadable") return "retry";
    return this.view.next ? "next" : undefined;
  }

  /** To call from time to time while the position shows. */
  tick(): void {
    this.clock = performance.now();
  }

  /** News of the player. */
  report(view: View): void {
    const before = this.view;
    this.tick();
    const other = before?.video !== view.video;
    if (other) this.change(before !== undefined);
    const at = this.clock;
    // After a move, what was true before it may still arrive.
    const late = this.sent && this.clock < this.sent.until && Math.abs(view.position - this.sent.to) > 3;
    clearTimeout(this.timers.late);
    if (!late) this.sent = undefined;
    // Without newer news by then, it was true: the player went somewhere else.
    else this.later("late", this.sent!.until - this.clock, () => (this.base = { position: view.position, at }));
    this.base = { position: late ? this.position : view.position, at: this.clock };
    const wasStill = this.still;
    this.view = view;
    this.going = false;
    this.watchLoading(view.loading && !view.error);
    if (view.error || view.ended) {
      this.drop();
      this.panel = "";
      this.welcome = false;
    }
    if (view.ended && !(before?.ended && !other)) this.finish();
    if (!view.ended) this.stopCountdown();
    if (this.fresh && !view.loading && !this.still) this.greet();
    if (view.paused && !view.ended && !view.error && !this.panel && !(before?.paused && !other)) this.open("bar", "line");
    if (this.still !== wasStill || other) this.rest();
  }

  /** Another video. */
  private change(replaces: boolean): void {
    this.fresh = true;
    this.welcome = false;
    this.panel = "";
    this.drop();
    // They were for the one before.
    if (replaces) this.settings = { ...this.settings, audioDelay: 0, subtitleDelay: 0 };
  }

  private greet(): void {
    this.fresh = false;
    // The bar says as much.
    this.welcome = !this.panel;
    this.later("welcome", welcomeTime, () => (this.welcome = false));
  }

  private watchLoading(loading: boolean): void {
    if (!loading) {
      clearTimeout(this.timers.loading);
      clearTimeout(this.timers.slow);
      this.timers.loading = undefined;
      this.waiting = "";
    } else if (this.timers.loading === undefined) {
      this.later("loading", loadingAfter, () => (this.waiting = "loading"));
      this.later("slow", slowAfter, () => (this.waiting = "slow"));
    }
  }

  private finish(): void {
    this.end = 0;
    if (!this.view?.next || !this.settings.autoNext) return;
    this.countdown = countdownFrom;
    const count = () => {
      if (this.countdown === 1) return this.goNext();
      this.countdown--;
      this.later("count", 1000, count);
    };
    this.later("count", 1000, count);
  }

  private goNext(): void {
    this.stopCountdown();
    this.going = true;
    this.options.send({ do: "next" });
  }

  private stopCountdown(): void {
    clearTimeout(this.timers.count);
    this.countdown = 0;
  }

  private later(timer: keyof typeof this.timers, time: number, then: () => void): void {
    clearTimeout(this.timers[timer]);
    this.timers[timer] = setTimeout(then, time);
  }

  /** Starts to wait again for what happens without a press. */
  private rest(): void {
    this.dim = false;
    clearTimeout(this.timers.idle);
    if (this.still) this.later("idle", idleTime, () => (this.dim = true));
    else if (this.panel) this.later("idle", this.panel === "bar" ? barTime : idleTime, () => (this.panel = ""));
  }

  private open(panel: "bar" | Sheet, row = this.row): void {
    // Without a duration, there is no line to go on.
    this.row = this.view?.duration ? row : "buttons";
    this.panel = panel;
    this.welcome = false;
    this.tick();
    if (this.sheet) {
      const { list } = this.rows;
      this.focus = Math.max(0, list.findIndex((one) => "on" in one && one.kind !== "switch" && one.on));
      this.options.refresh();
    }
    this.rest();
  }

  /** The menus have no room any more: the launcher made the video small. */
  shrink(): void {
    this.panel = "";
    this.welcome = false;
  }

  /** The keys of the remote, of a keyboard and of a controller. False for the others. */
  press(key: string, repeat: boolean): boolean {
    const name = { Backspace: "Escape", " ": "Enter" }[key] ?? key;
    if (!["Escape", "Enter", "ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown"].includes(name)) return false;
    if (repeat && (name === "Escape" || name === "Enter")) return true;
    if (!this.view) {
      // Nothing to act on yet.
      if (name === "Escape") this.options.leave();
      return true;
    }
    this.tick();
    if (this.view.error) this.pressError(name);
    else if (this.view.ended) this.pressEnd(name);
    else if (this.sheet) this.pressSheet(name, repeat);
    else if (this.panel === "bar") this.pressBar(name, repeat);
    else this.pressVideo(name, repeat);
    this.rest();
    return true;
  }

  /** The buttons of a controller: those of the remote, and the others. */
  padButton(key: string, repeat: boolean): boolean {
    const turn = { PreviousTab: -1, NextTab: 1 }[key];
    const page = { PageUp: -1, PageDown: 1 }[key];
    if (key.startsWith("Scroll")) return this.press(key.replace("Scroll", "Arrow"), true);
    if (!turn && !page && key !== "Erase" && key !== "Menu") return this.press(key, repeat);
    const { view, sheet } = this;
    if (!view || view.error || view.ended) return true;
    this.tick();
    if (page && sheet) for (let i = 0; i < rowPage; i++) this.pressSheet(page < 0 ? "ArrowUp" : "ArrowDown", true);
    else if (page && view.duration) {
      this.open("bar", "line");
      this.move(page * seekPage);
    } else if (repeat) return true;
    else if (turn && sheet) this.turnSheet(turn);
    else if (turn) this.turnChapter(turn);
    else if (key === "Erase") {
      this.toggle();
      if (!sheet) this.open("bar", "line");
    } else if (key === "Menu") {
      if (this.panel) this.panel = "";
      else {
        this.button = "play";
        this.open("bar", "buttons");
      }
    }
    this.rest();
    return true;
  }

  /** LB and RB, in a panel: to the one next to it. */
  private turnSheet(by: number): void {
    const sheets = this.bar.filter((action) => action === "audio" || action === "subtitles" || action === "options");
    const at = sheets.findIndex((sheet) => sheet === (this.panel === "chapters" ? "options" : this.panel));
    this.button = sheets[(at + by + sheets.length) % sheets.length]!;
    this.act(this.button);
  }

  /** LB and RB, over the video. Back goes to the start of a chapter first. */
  private turnChapter(by: number): void {
    const { chapters } = this.view!;
    const at = this.chapter;
    const inside = by < 0 && at >= 0 && this.position - chapters[at]!.time > chapterStart;
    const to = chapters[inside ? at : at + by];
    if (!to) return;
    this.aim(to.time);
    this.settle();
    this.open("bar", "line");
  }

  /** The mouse: puts the focus somewhere, for OK to act there. */
  point(place: "buttons" | "rows" | "end", index: number): void {
    if (place === "rows") this.focus = index;
    else if (place === "end") this.end = index;
    else {
      this.row = "buttons";
      this.button = this.bar[index] ?? "play";
    }
  }

  /** The mouse, on the line of the time: from 0 to 1. */
  pointLine(share: number): void {
    if (!this.view?.duration) return;
    this.row = "line";
    this.aim(share * this.view.duration);
    this.settle();
    this.rest();
  }

  private pressError(key: string): void {
    if (key === "Escape") this.options.close(); // nothing goes on
    else if (key === "Enter" && this.remedy) this.options.send({ do: this.remedy === "next" ? "next" : "play" });
  }

  private pressEnd(key: string): void {
    if (this.countdown > 0) {
      if (key === "Enter") this.goNext();
      else if (key === "Escape") this.stopCountdown();
      return;
    }
    if (this.going && key !== "Escape") return; // the actions do not show any more
    const { endActions } = this;
    if (key === "ArrowLeft") this.end = Math.max(0, this.end - 1);
    else if (key === "ArrowRight") this.end = Math.min(endActions.length - 1, this.end + 1);
    else if (key === "Escape") this.options.close();
    else if (key === "Enter") {
      const action = endActions[this.end];
      if (action === "back") this.options.close();
      else if (action === "next") this.goNext();
      else this.restart();
    }
  }

  private pressVideo(key: string, repeat: boolean): void {
    const { welcome } = this;
    if (key === "ArrowLeft" || key === "ArrowRight") {
      this.open("bar", "line");
      this.skip(key === "ArrowLeft" ? -1 : 1, repeat);
    } else if (repeat) return;
    else if (key === "Escape") {
      this.welcome = false;
      this.options.leave();
    } else if (key === "Enter") {
      this.toggle();
      this.open("bar", "line");
    } else if (key === "ArrowUp" && welcome && this.view!.resumed > 0) {
      this.restart();
      this.open("bar", "line");
    } else {
      this.button = "play";
      this.open("bar", "buttons");
    }
  }

  private pressBar(key: string, repeat: boolean): void {
    if (this.row === "line") {
      if (key === "ArrowLeft" || key === "ArrowRight") return this.skip(key === "ArrowLeft" ? -1 : 1, repeat);
      if (repeat) return;
      if (key === "ArrowDown") {
        this.row = "buttons";
        this.button = "play";
      } else if (key === "Enter") this.toggle();
      else if (key === "Escape") this.panel = "";
      return;
    }
    const { bar } = this;
    const at = Math.max(0, bar.indexOf(this.button));
    if (key === "ArrowLeft" || key === "ArrowRight") {
      // From one end to the other, unless the key is held.
      const to = at + (key === "ArrowLeft" ? -1 : 1);
      this.button = bar[repeat ? within(to, 0, bar.length - 1) : (to + bar.length) % bar.length]!;
    } else if (repeat) return;
    else if (key === "ArrowUp") this.row = this.view?.duration ? "line" : "buttons";
    else if (key === "Enter") this.act(bar[at]!);
    else this.panel = "";
  }

  private act(action: BarAction): void {
    if (action === "play") this.toggle();
    else if (action === "restart") this.restart();
    else if (action === "previous" || action === "next") this.options.send({ do: action });
    else this.open(action);
  }

  private pressSheet(key: string, repeat: boolean): void {
    const { list, below } = this.rows;
    const count = list.length + below.length;
    if (key === "ArrowUp" || key === "ArrowDown") {
      const to = this.focus + (key === "ArrowUp" ? -1 : 1);
      this.focus = repeat ? within(to, 0, count - 1) : (to + count) % count;
    } else if (key === "Escape") {
      if (this.panel === "chapters") {
        this.open("options");
        this.focus = 0; // the line of the chapters
      } else this.open("bar", "buttons");
    } else if (this.focused?.kind === "adjust") {
      this.adjust(this.focused.name, key === "Enter" ? 0 : key === "ArrowLeft" ? -1 : 1);
    } else if (key === "Enter" && this.focused) this.choose(this.focused);
  }

  private choose(row: Exclude<Row, { kind: "adjust" }>): void {
    if (row.kind === "switch") this.set({ [row.name]: !row.on });
    else if (row.kind === "chapters") this.open("chapters");
    else if (row.kind === "track") this.pick(row);
    else {
      this.aim(row.chapter.time);
      this.settle();
      this.open("bar", "line");
    }
  }

  /** The player remembers the language itself, as it does for a phone. */
  private pick({ id }: { id: number }): void {
    if (this.panel === "audio") this.expect({ audio: id });
    else this.expect({ subtitle: id });
    this.options.send({ do: this.panel === "audio" ? "audio" : "subtitle", value: id });
  }

  /** By a step, or back to the usual value with 0. */
  private adjust(name: AdjustName, step: -1 | 0 | 1): void {
    const { settings, view } = this;
    if (name === "speed") {
      const at = speeds.findIndex((speed) => speed === view!.speed);
      const speed = step === 0 || at < 0 ? 1 : speeds[within(at + step, 0, speeds.length - 1)]!;
      if (speed === view!.speed) return;
      this.base = { position: this.position, at: this.clock };
      this.expect({ speed });
      this.options.send({ do: "speed", value: speed });
    } else if (name === "fit") {
      // Two values: OK goes to the other one.
      this.set({ fit: step === 0 ? (settings.fit === "whole" ? "fill" : "whole") : step < 0 ? "whole" : "fill" });
    } else if (name === "subtitleSize") {
      this.set({ subtitleSize: step === 0 ? 100 : within(settings.subtitleSize + step * sizes.step, sizes.from, sizes.to) });
    } else this.set({ [name]: step === 0 ? 0 : tidy(within(settings[name] + step * delays.step, delays.from, delays.to)) });
  }

  private set(changed: Partial<Settings>): void {
    const { settings } = this;
    if (Object.entries(changed).every(([name, value]) => settings[name as keyof Settings] === value)) return;
    this.settings = { ...settings, ...changed };
    this.options.save(this.settings);
  }

  /** Shows at once what the player will tell. */
  private expect(news: Partial<View>): void {
    if (this.view) this.view = { ...this.view, ...news };
  }

  private toggle(): void {
    if (!this.view) return;
    this.settle();
    const paused = !this.view.paused;
    this.base = { position: this.position, at: this.clock };
    this.expect({ paused });
    this.options.send({ do: paused ? "pause" : "play" });
  }

  private restart(): void {
    this.aim(0);
    this.settle();
    if (this.view?.paused || this.view?.ended) this.options.send({ do: "play" });
  }

  /** The steps add up, faster and faster, and the video moves once the key rests. */
  private skip(direction: -1 | 1, repeat: boolean): void {
    const { view, skips, clock } = this;
    if (!view?.duration) return;
    if (repeat && clock - skips.at < skipPace) return;
    const same = skips.direction === direction && clock - skips.at < seekSeries;
    const count = same ? skips.count + 1 : 0;
    this.skips = { count, direction, at: clock };
    this.move(direction * skipStep(count, view.duration));
  }

  /** The video follows once the key rests. */
  private move(by: number): void {
    this.aim(this.position + by);
    this.later("seek", seekRest, () => this.settle());
  }

  private aim(position: number): void {
    this.target = within(position, 0, Math.max(0, (this.view?.duration ?? 0) - beforeEnd));
  }

  /** Sends where the arrows went. */
  private settle(): void {
    clearTimeout(this.timers.seek);
    const { target } = this;
    if (target === undefined) return;
    this.tick();
    this.target = undefined;
    this.base = { position: target, at: this.clock };
    clearTimeout(this.timers.late);
    this.sent = { to: target, until: this.clock + seekSettles };
    this.options.send({ do: "seek", value: target });
  }

  /** Forgets a move that has no sense any more. */
  private drop(): void {
    clearTimeout(this.timers.seek);
    clearTimeout(this.timers.late);
    this.target = undefined;
    this.sent = undefined;
  }
}
