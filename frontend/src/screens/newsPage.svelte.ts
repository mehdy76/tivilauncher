import type { Backend } from "../backend";
import type { Messages } from "../i18n";
import type { Direction } from "../layouts";
import type { Article, Snapshot } from "../types";
import type { Press } from "./entry.svelte";
import { articlesOf, buildNews, moveStory, sourcesChip, topicsOf, type NewsChoice } from "./news";
import { newsTextsFor } from "./news.texts";

/** Where the user is in the news. Lists change by themselves: the focus stays on an article. */
export class NewsPage {
  private topic = $state("all");
  private chip = $state("");
  private place = $state.raw({ id: "", index: 0 });
  private reading = $state.raw<{ article: Article; index: number }>();
  private failed = $state(false);

  constructor(private readonly context: { backend: Backend; snapshot: () => Snapshot }) {}

  private get list(): Article[] {
    return articlesOf(this.context.snapshot(), this.topic);
  }

  private get index(): number {
    const list = this.list;
    const found = list.findIndex(({ id }) => id === this.place.id);
    return found >= 0 ? found : Math.max(0, Math.min(this.place.index, list.length - 1));
  }

  private focus(index: number): void {
    this.place = { id: this.list[index]?.id ?? "", index };
  }

  private read(index: number): void {
    const article = this.list[index];
    if (!article) return;
    this.focus(index);
    this.reading = { article, index };
    this.failed = false;
  }

  view(now: Date, t: Messages) {
    const snapshot = this.context.snapshot();
    let reading = this.reading;
    if (reading) {
      // It may have moved in a list that was refreshed.
      const found = this.list.findIndex(({ id }) => id === reading!.article.id);
      if (found >= 0) reading = { article: this.list[found]!, index: found };
    }
    const choice: NewsChoice = { topic: this.topic, chip: this.chip, focused: this.index, reading, failed: this.failed };
    return buildNews(snapshot, choice, now, t, newsTextsFor(snapshot.ui.language));
  }

  press(event: Press, direction?: Direction): void {
    const { backend, snapshot } = this.context;
    const { status, articles } = snapshot().news;
    const list = this.list;
    if (event.key === "Escape") {
      if (event.repeat) return;
      if (this.reading) this.reading = undefined;
      else this.leave();
    } else if (status === "empty") {
      if (!direction && !event.repeat) void backend.show("feeds");
    } else if (list.length === 0) {
      if (!direction && !event.repeat && status !== "loading") void backend.refreshNews();
    } else if (this.reading) {
      this.onreading(event, direction);
    } else if (this.chip) {
      this.onchip(event, direction, topicsOf(articles ?? []));
    } else if (direction) {
      const to = moveStory(this.index, list.length, direction);
      if (to >= 0) this.focus(to);
      else this.chip = topicsOf(articles ?? []).includes(this.topic) ? this.topic : "all";
    } else if (!event.repeat) {
      this.read(this.index);
    }
  }

  /** LB and RB: the topic before or after, or the article when one shows. */
  turn(by: -1 | 1): void {
    const { articles, status } = this.context.snapshot().news;
    if (this.reading) return this.onreading({ key: "", repeat: false }, by < 0 ? "left" : "right");
    if (status === "empty") return;
    const topics = topicsOf(articles ?? []);
    const next = topics[Math.max(0, topics.indexOf(this.topic)) + by];
    if (next) this.choose(next);
    this.chip = "";
  }

  private onreading(event: Press, direction?: Direction): void {
    const reading = this.reading!;
    if (direction === "left" || direction === "right") {
      const found = this.list.findIndex(({ id }) => id === reading.article.id);
      const from = found >= 0 ? found : reading.index;
      const to = from + (direction === "left" ? -1 : 1);
      if (to >= 0 && to < this.list.length) this.read(to);
    } else if (!direction && !event.repeat) {
      this.failed = false;
      this.context.backend.openSite(reading.article.url).catch(() => (this.failed = true));
    }
  }

  private onchip(event: Press, direction: Direction | undefined, available: string[]): void {
    const chips = [...available, sourcesChip];
    if (direction === "left" || direction === "right") {
      const at = Math.max(0, chips.indexOf(this.chip));
      this.choose(chips[Math.max(0, Math.min(chips.length - 1, at + (direction === "left" ? -1 : 1)))]!);
    } else if (direction === "down") {
      this.chip = "";
    } else if (!direction && !event.repeat) {
      if (this.chip === sourcesChip) void this.context.backend.show("feeds");
      else this.chip = "";
    }
  }

  /** A topic filters as soon as it has the focus. */
  private choose(chip: string): void {
    this.chip = chip;
    if (chip === sourcesChip || chip === this.topic) return;
    this.topic = chip;
    this.place = { id: "", index: 0 };
  }

  /** Back to the home screen: the next visit starts at the top. */
  private leave(): void {
    void this.context.backend.closeScreen();
    this.chip = "";
    this.place = { id: "", index: 0 };
    this.topic = "all";
  }

  /** The mouse: stories are on the first line, chips on the second. */
  point(index: number, line: number): void {
    if (this.reading) return;
    if (line === 0) {
      this.chip = "";
      this.focus(index);
    } else {
      const chips = [...topicsOf(this.context.snapshot().news.articles ?? []), sourcesChip];
      if (chips[index]) this.choose(chips[index]);
    }
  }
}
