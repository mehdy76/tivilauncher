import type { Messages } from "../i18n";
import type { Direction } from "../layouts";
import type { Article, Hint, ScreenView, Snapshot } from "../types";
import type { NewsTexts } from "./news.fr";

/** Of each topic, for the cards without a picture and the chips. */
const hues: Record<string, number> = { general: 255, world: 220, tech: 290, science: 190, games: 325, sport: 145, culture: 45, custom: 100 };
export const topics = Object.keys(hues);
export const topicHue = (topic: string): number => hues[topic] ?? 255;

/** The chip that opens the sources, next to those of the topics. */
export const sourcesChip = "sources";

export interface Story {
  id: string;
  title: string;
  summary: string;
  source: string;
  age: string;
  image: string;
  hue: number;
}

export interface NewsView extends ScreenView {
  chips: { id: string; label: string; current: boolean; focused: boolean }[];
  stories: Story[];
  /** -1 while a chip has the focus. */
  focused: number;
  /** The story being read, over the list. */
  reading?: Story & { position: string; previous: boolean; next: boolean; open: Hint; note: string };
}

/** What the user chose on the screen. */
export interface NewsChoice {
  topic: string;
  /** The chip that has the focus, "" when a story has it. */
  chip: string;
  focused: number;
  /** Kept while it is read, even if it leaves the list. */
  reading?: { article: Article; index: number };
  failed: boolean;
}

/** "il y a 12 min", or the date of what is older than yesterday. */
export function ageOf(published: string, now: Date, text: NewsTexts, locale: string): string {
  const then = new Date(published);
  if (Number.isNaN(then.getTime())) return "";
  const minutes = Math.floor((now.getTime() - then.getTime()) / 60_000);
  if (minutes < 1) return text.now;
  if (minutes < 60) return text.minutes(minutes);
  if (minutes < 24 * 60) return text.hours(Math.floor(minutes / 60));
  if (minutes < 48 * 60) return text.yesterday;
  return then.toLocaleDateString(locale, { day: "numeric", month: "long" });
}

/** The topics that have articles, after "all". */
export function topicsOf(articles: Article[]): string[] {
  return ["all", ...topics.filter((topic) => articles.some((a) => a.topic === topic))];
}

export function articlesOf({ news }: Snapshot, topic: string): Article[] {
  const all = news.articles ?? [];
  // A topic that empties gives everything back.
  return topic === "all" || !all.some((a) => a.topic === topic) ? all : all.filter((a) => a.topic === topic);
}

/** Three stories on top, the first one large, then rows of three. */
export const columns = 3;

/** Where an arrow leads from a story; -1 is up to the chips. */
export function moveStory(index: number, count: number, direction: Direction): number {
  const last = count - 1;
  const at = (to: number) => Math.min(to, last);
  // The top: the large one on the left, two others above each other on the right.
  if (index < columns) {
    if (direction === "left") return 0;
    if (direction === "right") return index === 0 ? at(1) : index;
    if (direction === "up") return index === 2 ? 1 : -1;
    if (index === 1 && count > 2) return 2;
    return count > columns ? at(index === 0 ? columns : columns + 2) : index;
  }
  const column = index % columns;
  if (direction === "left") return column > 0 ? index - 1 : index;
  if (direction === "right") return column < columns - 1 ? at(index + 1) : index;
  if (direction === "up") {
    if (index >= 2 * columns) return index - columns;
    return column === 2 ? 2 : 0;
  }
  // The row below may be shorter.
  return Math.floor(index / columns) < Math.floor(last / columns) ? at(index + columns) : index;
}

export function buildNews(snapshot: Snapshot, choice: NewsChoice, now: Date, t: Messages, text: NewsTexts): NewsView {
  const { news, apps, settings } = snapshot;
  const all = news.articles ?? [];
  const list = articlesOf(snapshot, choice.topic);
  const story = (a: Article): Story => ({
    id: a.id, title: a.title, summary: a.summary, source: a.name, image: a.image, hue: topicHue(a.topic),
    age: ageOf(a.published, now, text, t.locale),
  });
  const available = topicsOf(all);
  const current = available.includes(choice.topic) ? choice.topic : "all";
  const chips = [...available, sourcesChip].map((id) => ({
    id,
    label: id === "all" ? text.all : id === sourcesChip ? text.sources : (text.topics[id] ?? id),
    current: id === current,
    focused: id === choice.chip,
  }));
  const view: NewsView = {
    title: text.title,
    hue: apps.find((app) => app.view === "news")?.hue ?? 100,
    note: news.status === "offline" && list.length > 0 ? text.stale : settings.unsaved ? t.settings.unsaved : "",
    chips,
    stories: list.map(story),
    focused: choice.chip ? -1 : choice.focused,
  };
  if (choice.reading) {
    const { article, index } = choice.reading;
    view.reading = {
      ...story(article),
      summary: article.summary || text.noSummary,
      position: `${index + 1} / ${list.length}`,
      previous: index > 0,
      next: index < list.length - 1,
      open: { button: t.ok, label: text.read },
      note: choice.failed ? text.openFailed : "",
    };
  }
  const ok = (label: string): Hint => ({ button: t.ok, label });
  if (news.status === "empty") return { ...view, chips: [], panel: { title: text.emptyTitle, text: text.emptyText, action: ok(text.choose) } };
  if (list.length > 0) return view;
  const panel =
    news.status === "loading" ? { title: text.loadingTitle, text: "", busy: true }
    : news.status === "offline" ? { title: text.offlineTitle, text: text.offlineText, action: ok(text.retry) }
    : { title: text.nothingTitle, text: text.nothingText, action: ok(text.retry) };
  return { ...view, chips: [], panel };
}
