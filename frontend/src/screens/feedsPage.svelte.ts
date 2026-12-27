import type { Backend } from "../backend";
import type { Messages } from "../i18n";
import type { Direction } from "../layouts";
import type { Feed, KeyboardView, Snapshot } from "../types";
import { buildEntry } from "./build";
import { Entry, type Press } from "./entry.svelte";
import { addRow, buildFeeds, feedsOf, moveTopic, shownTopic, topicsWithFeeds } from "./feeds";
import { newsTextsFor } from "./news.texts";

type AddState = "" | "checking" | "invalid" | "unreachable" | "none" | "known" | "failed";

interface Context {
  backend: Backend;
  snapshot: () => Snapshot;
  /** The line being typed, which the page owns. */
  entry: () => Entry | undefined;
  setEntry: (entry: Entry | undefined) => void;
  dictate: () => void;
}

/** The screen that chooses the sources of the news. */
export class FeedsPage {
  private row = $state("general");
  private inside = $state(false);
  private feed = $state(0);
  private removing = $state(false);
  /** Answer that has the focus, while removing waits for one. */
  private asking = $state<number>();
  private state = $state<AddState>("");
  /** Where Back leads: the news, or the settings. */
  private from: "news" | "settings" = "news";

  constructor(private readonly context: Context) {}

  /** The screen was opened. */
  opened(from: string): void {
    this.from = from === "settings" ? "settings" : "news";
    this.row = "general";
    this.inside = false;
    this.leaveRow();
  }

  view(t: Messages) {
    const snapshot = this.context.snapshot();
    const choice = { row: this.row, inside: this.inside, feed: this.feed, removing: this.removing, asking: this.asking };
    return buildFeeds(snapshot, choice, t, newsTextsFor(snapshot.ui.language));
  }

  keyboard(t: Messages): KeyboardView {
    const snapshot = this.context.snapshot();
    const { address, add } = newsTextsFor(snapshot.ui.language);
    return {
      ...buildEntry(this.context.entry(), t),
      title: add,
      hue: snapshot.apps.find((app) => app.view === "news")?.hue ?? 100,
      placeholder: address.placeholder,
      message: this.state ? address[this.state] : address.hint,
      alert: this.state !== "" && this.state !== "checking",
    };
  }

  press(event: Press, direction?: Direction): void {
    const { backend, snapshot } = this.context;
    const list = feedsOf(snapshot(), shownTopic(snapshot(), this.row));
    if (this.asking !== undefined) {
      this.answer(event, direction, list);
    } else if (event.key === "Escape") {
      if (event.repeat) return;
      if (this.inside) {
        this.inside = false;
        this.leaveRow();
      } else void backend.show(this.from);
    } else if (!this.inside) {
      if (direction === "up" || direction === "down") {
        this.row = moveTopic(snapshot().news.feeds ?? [], this.row, direction);
        this.leaveRow();
      } else if (direction !== "left" && !event.repeat) {
        if (this.row === addRow && !direction) this.type();
        else this.inside = list.length > 0;
      }
    } else if (direction === "up" || direction === "down") {
      const next = Math.max(0, Math.min(list.length - 1, this.feed + (direction === "up" ? -1 : 1)));
      if (next !== this.feed) this.removing = false;
      this.feed = next;
    } else if (direction === "left") {
      if (!this.removing) this.inside = false;
      this.removing = false;
    } else if (direction === "right") {
      this.removing = Boolean(list[this.feed]?.custom);
    } else if (!event.repeat) {
      const chosen = list[this.feed];
      if (!chosen) return;
      if (!this.removing) void backend.setFeed(chosen.id, !chosen.enabled);
      else this.asking = 0;
    }
  }

  /** LB and RB. */
  turn(by: -1 | 1): void {
    if (this.asking !== undefined) return;
    this.row = moveTopic(this.context.snapshot().news.feeds ?? [], this.row, by < 0 ? "up" : "down");
    this.inside = false;
    this.leaveRow();
  }

  private answer(event: Press, direction: Direction | undefined, list: Feed[]): void {
    if (direction) {
      if (direction === "left" || direction === "right") this.asking = direction === "left" ? 0 : 1;
      return;
    }
    if (event.repeat) return;
    const chosen = event.key === "Enter" && this.asking === 1 ? list[this.feed] : undefined;
    this.asking = undefined;
    if (!chosen) return;
    void this.context.backend.removeFeed(chosen.id);
    this.removing = false;
    this.feed = Math.max(0, this.feed - 1);
    this.inside = list.length > 1;
  }

  private leaveRow(): void {
    this.feed = 0;
    this.removing = false;
    this.asking = undefined;
  }

  private type(): void {
    this.state = "";
    const typed: Entry = new Entry({
      use: "address",
      keyboard: this.context.snapshot().ui.keyboard,
      dictate: this.context.dictate,
      cancel: () => this.context.setEntry(undefined),
      changing: () => {
        if (this.state === "checking") return false;
        this.state = "";
        return true;
      },
      submit: (address) => {
        if (this.state === "checking" || !address) return;
        this.state = "checking";
        void this.context.backend.addFeed(address).then(
          (problem) => {
            if (this.context.entry() !== typed) return; // the screen was left meanwhile
            this.state = problem;
            if (!problem) void this.added();
          },
          () => (this.state = "failed"),
        );
      },
    });
    this.context.setEntry(typed);
  }

  /** Shows the source that was just added, the last of its list. */
  private async added(): Promise<void> {
    const snapshot = await this.context.backend.snapshot();
    this.row = "custom";
    this.inside = topicsWithFeeds(snapshot.news.feeds ?? []).includes("custom");
    this.leaveRow();
    this.feed = Math.max(0, feedsOf(snapshot, "custom").length - 1);
    this.context.setEntry(undefined);
  }

  /** The mouse: topics and the button are on the first line, sources on the second. */
  point(index: number, line: number): void {
    if (this.asking !== undefined) {
      if (line === 2) this.asking = index;
      return;
    }
    const snapshot = this.context.snapshot();
    const rows = [...topicsWithFeeds(snapshot.news.feeds ?? []), addRow];
    if (line === 0 && rows[index]) {
      this.row = rows[index];
      this.inside = false;
      this.leaveRow();
    } else if (line > 0) {
      this.inside = true;
      this.feed = index;
      this.removing = line === 2;
    }
  }
}
