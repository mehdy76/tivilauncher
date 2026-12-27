import type { Backend } from "./backend";
import type { Messages } from "./i18n";
import type { Direction } from "./layouts";
import type { Place } from "./layouts/grid";
import {
  buildMessage, buildRows, choiceAt, discoverTextsFor, failureOf, focusOn, moveFocus, rowAt, startFocus,
  type Act, type Choice, type DiscoverView, type Focus,
} from "./screens/discover";
import type { Press } from "./screens/entry.svelte";
import type { HomeTab, ModuleId, Snapshot, TabsView } from "./types";

interface Context {
  backend: Backend;
  snapshot(): Snapshot;
  t(): Messages;
  now(): Date;
  /** Opens an entry of a module in its own screen. */
  openEntry(id: ModuleId, entry: string): Promise<void>;
  /** The focus on the leftmost application. */
  firstApplication(): void;
}

const tabs = ["discover", "apps"] as const satisfies HomeTab[];

/** Longer than the home screen takes to come back once its button is pressed. */
const arrival = 1000;

/**
 * The two tabs of the home screen, and the focus of the first one. The layouts keep
 * their own focus, in App.svelte. Both stay where they were while something else shows.
 */
export class HomePage {
  tab = $state<HomeTab>("discover");
  /** The last change of tab is one to see: the pages slide. */
  slides = $state(false);
  /** The tabs have the focus. */
  private above = $state(false);
  private focus = $state.raw<Focus>(startFocus());
  /** Where each place has gone since: it stays on its choice, that new data moves. */
  private readonly followed = new WeakMap<Place, Place>();
  /** When the home screen came back in front. */
  private since = 0;

  /** The page only tells the age of the news: once a minute is enough. */
  private readonly minute = $derived.by(() => Math.floor(this.context.now().getTime() / 60_000));
  private readonly rows = $derived.by(() => buildRows(this.context.snapshot(), new Date(this.minute * 60_000), this.context.t()));
  /** Something always has the focus. */
  readonly onTabs = $derived.by(() => this.above || (this.tab === "discover" && this.rows.length === 0));

  readonly tabs = $derived.by((): TabsView => {
    const { tabs: names } = discoverTextsFor(this.context.snapshot().ui.language);
    return { items: tabs.map((id) => ({ id, label: names[id] })), selected: this.tab, focused: this.onTabs };
  });

  readonly view = $derived.by((): DiscoverView => {
    const { snapshot, t } = this.context;
    const { at, choice } = this;
    const row = rowAt(this.rows, at);
    const hold = choice?.hold ? [{ button: "", label: choice.hold }] : [];
    return {
      rows: this.rows.map((one) => ({ ...one, focused: choiceAt(one, at) })),
      row: this.onTabs ? -1 : row,
      message: buildMessage(snapshot(), this.rows),
      note: failureOf(snapshot(), t()),
      ok: t().ok,
      hints: choice ? [{ button: t().ok, label: choice.ok }, ...hold] : [],
    };
  });

  constructor(private readonly context: Context) {}

  /** The focus as it is now. */
  private get at(): Focus {
    const places: Focus["places"] = { ...this.focus.places };
    for (const row of this.rows) {
      const place = places[row.id];
      if (!place) continue;
      const index = choiceAt(row, { ...this.focus, places: { [row.id]: this.followed.get(place) ?? place } });
      const now = { id: row.choices[index]?.id ?? "", index };
      this.followed.set(place, now);
      places[row.id] = now;
    }
    return { ...this.focus, places };
  }

  private get choice(): Choice | undefined {
    const row = this.rows[rowAt(this.rows, this.at)];
    return row?.choices[choiceAt(row, this.at)];
  }

  /** From the first row. Holding the arrow stops there first. */
  toTabs(event: Press): void {
    if (!event.repeat) this.above = true;
  }

  /** Left of the first application. Holding the arrow stops there first. */
  toDiscover(event: Press): void {
    if (!event.repeat) this.show("discover");
  }

  private show(tab: HomeTab, slides = true): void {
    this.tab = tab;
    this.slides = slides;
  }

  /** LB and RB. The focus goes into the page. */
  turn(by: -1 | 1): void {
    this.show(tabs[by < 0 ? 0 : 1]);
    this.above = false;
  }

  /** The focus goes back into the page. */
  enter(): void {
    this.above = false;
  }

  /** The home screen just showed, or what covered it left. */
  arrive(): void {
    this.since = Date.now();
    this.above = false;
  }

  /** The Home button. On the home screen already, it goes from one tab to the other. */
  home(shows: boolean): void {
    if (!shows || Date.now() - this.since < arrival) return;
    if (this.tab === "apps") return this.discover(true);
    this.context.firstApplication();
    this.show("apps");
    this.above = false;
  }

  /** Asked for by voice, from anywhere. */
  discover(slides = false): void {
    this.show("discover", slides);
    this.above = false;
    this.focus = startFocus();
  }

  /** Back to the applications, from the screen of one of them. */
  applications(): void {
    // The screen already leaves by the bottom.
    this.show("apps", false);
    this.above = false;
  }

  /** Back does nothing at the top: there is nowhere to go. */
  back(event: Press): void {
    if (event.repeat) return;
    if (this.above) this.above = false;
    else if (this.tab === "discover") this.focus = { ...this.focus, row: "" };
  }

  /** Whether the press was for the tabs or for Discover, rather than for the applications. */
  press(event: Press, direction: Direction | undefined, hold: (tap: () => void, long: () => void) => void): boolean {
    if (this.onTabs) {
      if (direction === "left" || direction === "right") this.show(tabs[direction === "left" ? 0 : 1]);
      else if (direction !== "up" && !event.repeat) this.above = false;
      return true;
    }
    if (this.tab !== "discover") return false;
    if (direction) {
      const next = moveFocus(this.rows, this.at, direction);
      if (next === "tabs") this.toTabs(event);
      else if (next !== "apps") this.focus = next;
      else if (!event.repeat) {
        this.context.firstApplication();
        this.show("apps");
      }
    } else if (!event.repeat) {
      const { choice } = this;
      if (!choice) return true;
      // The page may change before the button is released.
      const row = rowAt(this.rows, this.at);
      this.focus = focusOn(this.rows, this.at, row, choiceAt(this.rows[row]!, this.at));
      hold(() => this.act(choice.act), () => this.options(choice));
    }
    return true;
  }

  /** Holding OK opens the screen of the service. */
  options(choice = this.choice): void {
    if (choice && !this.onTabs) void this.context.backend.show(choice.screen);
  }

  /** With the mouse. */
  point(index: number, row: number): void {
    this.above = row < 0;
    if (row < 0) this.show(tabs[index] ?? this.tab);
    else if (this.tab === "discover" && this.rows[row]) this.focus = focusOn(this.rows, this.at, row, index);
  }

  private act(act: Act): void {
    const { backend } = this.context;
    if (act.kind === "screen") void backend.show(act.screen);
    else if (act.kind === "entry") void this.context.openEntry(act.module, act.id);
    else if (act.kind === "item") void backend.playItem(act.id);
    else if (act.kind === "video") void backend.playVideo(act.id);
    else if (act.kind === "stream") void backend.twitch.play("channel", act.id);
    // Without the browser, the news still have their own screen.
    else void backend.openSite(act.id).catch(() => backend.show("news"));
  }
}
