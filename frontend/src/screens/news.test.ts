import { describe, expect, test } from "vitest";
import { languages } from "../i18n";
import fr from "../i18n/fr";
import type { Article, Feed, Snapshot } from "../types";
import type { Backend } from "../backend";
import type { Direction } from "../layouts";
import { FeedsPage } from "./feedsPage.svelte";
import { addRow, buildFeeds, moveTopic, type FeedsChoice } from "./feeds";
import { ageOf, buildNews, moveStory, topicsOf, type NewsChoice } from "./news";
import english from "./news.en";
import text from "./news.fr";

const now = new Date("2026-12-27T12:00:00Z");
const article = (id: string, topic: string, more: Partial<Article> = {}): Article =>
  ({ id, title: `Titre ${id}`, summary: "", source: "s", name: "Source", topic, image: "", url: `https://example.com/${id}`, published: "", ...more });
const feed = (id: string, topic: string, enabled = true, custom = false): Feed => ({ id, name: id, topic, language: "fr", enabled, custom });
const snapshot = (news: Partial<Snapshot["news"]> = {}) =>
  ({
    ui: { language: "fr" },
    apps: [{ view: "news", hue: 100 }],
    settings: { unsaved: false },
    news: { status: "ready", updated: "", articles: [article("a", "tech"), article("b", "general"), article("c", "tech")], feeds: [], ...news },
  }) as unknown as Snapshot;
const choice = (more: Partial<NewsChoice> = {}): NewsChoice => ({ topic: "all", chip: "", focused: 0, failed: false, ...more });

describe("news", () => {
  test("tells how old an article is", () => {
    const age = (published: string) => ageOf(published, now, text, "fr-FR");
    expect(age("2026-12-27T11:59:30Z")).toBe("à l’instant");
    expect(age("2026-12-27T11:48:00Z")).toBe("il y a 12 min");
    expect(age("2026-12-27T09:00:00Z")).toBe("il y a 3 h");
    expect(age("2026-12-26T10:00:00Z")).toBe("hier");
    expect(age("2026-12-20T10:00:00Z")).toBe("20 décembre");
    expect(age("")).toBe("");
  });

  test("offers the topics that have articles, then the sources", () => {
    expect(topicsOf(snapshot().news.articles!)).toEqual(["all", "general", "tech"]);
    const view = buildNews(snapshot(), choice({ topic: "tech", chip: "tech" }), now, fr, text);
    expect(view.chips.map(({ id }) => id)).toEqual(["all", "general", "tech", "sources"]);
    expect(view.chips[2]).toMatchObject({ label: "Tech", current: true, focused: true });
    expect(view.stories.map(({ id }) => id)).toEqual(["a", "c"]);
    expect(view.focused).toBe(-1);
    // A topic that empties gives everything back.
    expect(buildNews(snapshot(), choice({ topic: "sport" }), now, fr, text).stories).toHaveLength(3);
  });

  test("moves between the stories", () => {
    // One large story, two next to it, then rows of three.
    expect(moveStory(0, 9, "right")).toBe(1);
    expect(moveStory(1, 9, "down")).toBe(2);
    expect(moveStory(2, 9, "down")).toBe(5);
    expect(moveStory(0, 9, "down")).toBe(3);
    expect(moveStory(0, 9, "up")).toBe(-1);
    expect(moveStory(2, 9, "up")).toBe(1);
    expect(moveStory(5, 9, "up")).toBe(2);
    expect(moveStory(7, 9, "up")).toBe(4);
    expect(moveStory(5, 8, "down")).toBe(7);
    expect(moveStory(7, 8, "down")).toBe(7);
    expect(moveStory(7, 8, "right")).toBe(7);
    expect(moveStory(0, 1, "right")).toBe(0);
    expect(moveStory(0, 1, "down")).toBe(0);
  });

  test("shows a story to read", () => {
    const view = buildNews(snapshot(), choice({ reading: { article: article("b", "general"), index: 1 } }), now, fr, text);
    expect(view.reading).toMatchObject({ position: "2 / 3", previous: true, next: true, summary: text.noSummary, open: { button: "OK" } });
  });

  test.each([
    ["empty", text.emptyTitle],
    ["loading", text.loadingTitle],
    ["offline", text.offlineTitle],
    ["ready", text.nothingTitle],
  ] as const)("says why nothing shows: %s", (status, title) => {
    expect(buildNews(snapshot({ status, articles: [] }), choice(), now, fr, text).panel?.title).toBe(title);
  });

  test("keeps the old news offline", () => {
    const view = buildNews(snapshot({ status: "offline" }), choice(), now, fr, text);
    expect(view.panel).toBeUndefined();
    expect(view.note).toBe(text.stale);
  });

  test("has the same texts in every language", () => {
    expect(Object.keys(english.topics)).toEqual(Object.keys(text.topics));
    expect(Object.keys(languages)).toEqual(["fr", "en"]);
  });
});

describe("sources", () => {
  const feeds = [feed("lemonde", "general"), feed("figaro", "general", false), feed("numerama", "tech"), feed("mine", "custom", true, true)];
  const at = (more: Partial<FeedsChoice> = {}) =>
    buildFeeds(snapshot({ feeds }), { row: "general", inside: false, feed: 0, removing: false, ...more }, fr, text);

  test("are listed by topic", () => {
    const view = at();
    expect(view.topics.map(({ id, count }) => [id, count])).toEqual([["general", "1 / 2"], ["tech", "1 / 1"], ["custom", "1 / 1"]]);
    expect(view.feeds.map(({ name, on, remove }) => [name, on, remove])).toEqual([["lemonde", true, ""], ["figaro", false, ""]]);
    expect(view.total).toBe("3 sources affichées");
  });

  test("of the user can be removed, once confirmed", () => {
    expect(at({ row: "custom", inside: true }).feeds[0]).toMatchObject({ remove: text.remove, focused: true, removing: false });
    expect(at({ row: "custom", inside: true, removing: true }).asks).toBeUndefined();
    expect(at({ row: "custom", inside: true, removing: true, asking: 0 }).asks).toMatchObject({ focused: 0, answers: [fr.cancel, fr.settings.menu.removeFeed.yes] });
  });

  test("are removed with an answer, Cancel first", () => {
    const calls: string[] = [];
    const news = snapshot({ feeds: [feed("mine", "custom", true, true)] });
    const backend = { removeFeed: async (id: string) => void calls.push(id) } as unknown as Backend;
    const page = new FeedsPage({ backend, snapshot: () => news, entry: () => undefined, setEntry: () => {}, dictate: () => {} });
    const press = (key: string, direction?: Direction) => page.press({ key, repeat: false }, direction);
    page.point(0, 0);
    page.point(0, 2);
    press("Enter");
    expect(page.view(fr).asks).toMatchObject({ focused: 0 });
    press("Enter");
    expect(page.view(fr).asks).toBeUndefined();
    press("Enter");
    press("ArrowRight", "right");
    press("Escape");
    expect(calls).toEqual([]);
    press("Enter");
    press("ArrowRight", "right");
    press("Enter");
    expect(calls).toEqual(["mine"]);
  });

  test("end with the button that adds one", () => {
    expect(moveTopic(feeds, "custom", "down")).toBe(addRow);
    expect(moveTopic(feeds, addRow, "down")).toBe(addRow);
    expect(moveTopic(feeds, "general", "up")).toBe("general");
    expect(at({ row: addRow }).add.focused).toBe(true);
    expect(buildFeeds(snapshot(), { row: addRow, inside: false, feed: 0, removing: false }, fr, text).empty).toBe(text.noCustom);
  });
});
