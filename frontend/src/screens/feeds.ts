import type { Messages } from "../i18n";
import type { Direction } from "../layouts";
import type { Feed, ScreenView, Snapshot } from "../types";
import { confirmation } from "./build";
import { topicHue, topics } from "./news";
import type { NewsTexts } from "./news.fr";

/** The row of the left side that adds a source. */
export const addRow = "add";

export interface FeedsView extends ScreenView {
  topics: { id: string; label: string; count: string; hue: number; current: boolean; focused: boolean }[];
  add: { label: string; focused: boolean };
  feeds: { id: string; name: string; note: string; on: boolean; state: string; remove: string; focused: boolean; removing: boolean }[];
  /** Said instead of an empty list. */
  empty: string;
  /** How many are shown, over all topics. */
  total: string;
}

export interface FeedsChoice {
  /** A topic, or addRow. */
  row: string;
  /** The sources have the focus, not the topics. */
  inside: boolean;
  feed: number;
  /** The button that removes has it. */
  removing: boolean;
  /** Answer that has the focus, while removing waits for one. */
  asking?: number | undefined;
}

/** "Mes sources" is always there: it is where those added go. */
export const topicsWithFeeds = (feeds: Feed[]): string[] =>
  topics.filter((topic) => topic === "custom" || feeds.some((f) => f.topic === topic));

export const feedsOf = ({ news }: Snapshot, topic: string): Feed[] => (news.feeds ?? []).filter((f) => f.topic === topic);

/** The topic listed on the right: the last one while the button to add has the focus. */
export const shownTopic = (snapshot: Snapshot, row: string): string =>
  row === addRow ? "custom" : (topicsWithFeeds(snapshot.news.feeds ?? []).includes(row) ? row : "general");

/** Up and down the left side, whose last row adds a source. */
export function moveTopic(feeds: Feed[], row: string, direction: Direction): string {
  const rows = [...topicsWithFeeds(feeds), addRow];
  const at = Math.max(0, rows.indexOf(row));
  return rows[Math.max(0, Math.min(rows.length - 1, at + (direction === "up" ? -1 : direction === "down" ? 1 : 0)))]!;
}

export function buildFeeds(snapshot: Snapshot, choice: FeedsChoice, t: Messages, text: NewsTexts): FeedsView {
  const all = snapshot.news.feeds ?? [];
  const topic = shownTopic(snapshot, choice.row);
  const shown = feedsOf(snapshot, topic);
  const focused = Math.max(0, Math.min(choice.feed, shown.length - 1));
  const removed = choice.removing && choice.asking !== undefined ? shown[focused] : undefined;
  const { removeFeed } = t.settings.menu;
  const enabled = all.filter((f) => f.enabled).length;
  return {
    title: text.feeds,
    hue: snapshot.apps.find((app) => app.view === "news")?.hue ?? 100,
    note: snapshot.settings.unsaved ? t.settings.unsaved : "",
    topics: topicsWithFeeds(all).map((id) => {
      const list = all.filter((f) => f.topic === id);
      const on = list.filter((f) => f.enabled).length;
      return {
        id, label: text.topics[id] ?? id, count: `${on} / ${list.length}`, hue: topicHue(id),
        current: id === topic, focused: !choice.inside && choice.row === id,
      };
    }),
    add: { label: text.add, focused: choice.row === addRow },
    feeds: shown.map((f, i) => {
      const here = choice.inside && i === focused;
      return {
        id: f.id, name: f.name, note: text.languages[f.language] ?? "", on: f.enabled,
        state: f.enabled ? text.on : text.off,
        remove: f.custom ? text.remove : "",
        focused: here && !choice.removing, removing: here && choice.removing,
      };
    }),
    empty: shown.length === 0 ? text.noCustom : "",
    asks: removed && confirmation({ ...removeFeed, title: removeFeed.title(removed.name) }, choice.asking!, t),
    total: enabled ? text.count(enabled) : text.noneChosen,
  };
}
