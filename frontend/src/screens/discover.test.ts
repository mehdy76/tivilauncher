import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import type { Backend } from "../backend";
import { HomePage } from "../home.svelte";
import fr from "../i18n/fr";
import { layoutFor } from "../layouts";
import type { Torrent } from "../modules/qbittorrent/types";
import type { Idea } from "../modules/seerr/types";
import type { Article, Item, Snapshot, Video } from "../types";
import { age, buildMessage, buildOpening, buildRows, choiceAt, discoverLanguages, failureOf, focusOn, moveFocus, placeRows, rowAt, rowOrder, rowWords, startFocus, turned, type Focus, type Row } from "./discover";
import type { LiveStream } from "./twitch/api";

const now = new Date("2026-01-01T21:00:00Z");
const film = (id: string, progress = 0): Item => ({ id, title: `Film ${id}`, subtitle: "", season: 0, episode: 0, year: 2024, image: "", minutes: 0, progress });
const video = (id: string): Video => ({ id, title: `Video ${id}`, channel: "Une chaîne", seconds: 600, live: false, published: "2026-01-01T20:00:00Z", image: "" });
const stream = (login: string) => ({ login, name: login, title: "Un direct", game: "Chess", viewers: 10, thumbnail: "", labels: [], tags: [] }) as unknown as LiveStream;
const article = (id: string): Article => ({ id, title: `Titre ${id}`, summary: "", source: "a", name: "Le Journal", topic: "general", image: "", url: `https://example.com/${id}`, published: "2026-01-01T20:30:00Z" });

const app = (id: string, more = {}) => ({ id, name: id, icon: id, hue: 10, status: "idle", reason: "", view: id === "twitch" ? id : "", source: id === "twitch" ? "" : id, ...more });

/** Every service answers, with a little of everything. */
const full = (): Snapshot =>
  ({
    ui: { language: "fr" },
    apps: ["jellyfin", "youtube", "twitch"].map((id) => app(id)),
    stage: { layer: "", open: [] },
    menu: { open: false },
    screen: "",
    jellyfin: { status: "ready", items: { resume: [film("r1", 0.5), film("r2", 0.2)], suggested: [film("s1")], latest: [film("l1"), film("l2")] } },
    youtube: { status: "ready", items: { recent: [video("v1")], earlier: [video("v2"), video("v3")], suggested: [video("i1")], channels: [] } },
    twitch: { status: "ready", items: [stream("un"), stream("deux")], player: { channel: "", status: "idle", reason: "" } },
    games: { best: {} },
    tesla: { domain: "", client: false, secret: false, key: false, signing: false, signedIn: false, problem: "", cars: [], chosen: 0, car: null, asleep: false, busy: "" },
    qbittorrent: { url: "", status: "", torrents: [] },
    seerr: { address: "", status: "unconfigured", ideas: { movies: null, series: null } },
    news: { status: "ready", articles: ["a", "b", "c", "d", "e", "f", "g"].map(article) },
  }) as unknown as Snapshot;

const nothing = (status: string): Snapshot => {
  const snapshot = full();
  Object.assign(snapshot.jellyfin, { status, items: { resume: null, suggested: null, latest: null } });
  Object.assign(snapshot.youtube, { status, items: { recent: null, earlier: null, suggested: null, channels: null } });
  Object.assign(snapshot.twitch, { status, items: null });
  Object.assign(snapshot.news, { status: status === "loading" ? status : "empty", articles: null });
  return snapshot;
};

const rowsOf = (snapshot: Snapshot) => buildRows(snapshot, now, fr);
const ids = (rows: Row[]) => rows.map(({ id }) => id);

describe("rows", () => {
  test("come in order, the best thing first", () => {
    const rows = rowsOf(full());
    expect(ids(rows)).toEqual(["hero", "resume", "live", "videos", "video-ideas", "news", "item-ideas", "latest"]);
    expect(rows[0]!.choices.map(({ id }) => id)).toEqual(["resume:r1", "live:un", "video:v1"]);
    expect(rows.find(({ id }) => id === "news")!.choices).toHaveLength(6);
    expect(buildMessage(full(), rows)).toBeUndefined();
  });

  test("the top of the page follows what there is", () => {
    const snapshot = full();
    snapshot.jellyfin.items.resume = [];
    expect(rowsOf(snapshot)[0]!.choices[0]!.id).toBe("live:un");
    snapshot.twitch.items = [];
    expect(rowsOf(snapshot)[0]!.choices[0]!.id).toBe("video:v1");
    // Nothing new: an idea instead.
    snapshot.youtube.items.recent = [];
    expect(rowsOf(snapshot)[0]!.choices.map(({ id }) => id)).toEqual(["idea:s1"]);
    expect(ids(rowsOf(snapshot))).not.toContain("resume");
  });

  test("asks for a larger picture at the top only", () => {
    const snapshot = full();
    snapshot.jellyfin.items.resume![0]!.image = "http://tv:8096/Items/1/Images/Thumb?fillHeight=360&fillWidth=640&quality=85&tag=a";
    const [hero, resume] = rowsOf(snapshot);
    expect(hero!.choices[0]!.tile.image).toContain("fillHeight=720&fillWidth=1280&quality");
    expect(resume!.choices[0]!.tile.image).toContain("fillWidth=640");
  });

  test("the news alone still fill the top", () => {
    const snapshot = nothing("signed-out");
    snapshot.news.articles = [article("a")];
    expect(rowsOf(snapshot)[0]!.choices[0]).toMatchObject({ act: { kind: "site", id: "https://example.com/a" } });
  });

  test("a broken service hides no other and leaves one entry", () => {
    const snapshot = full();
    Object.assign(snapshot.youtube, { status: "signed-out", items: { recent: null, earlier: null, suggested: null, channels: null } });
    const rows = rowsOf(snapshot);
    expect(ids(rows)).toEqual(["hero", "resume", "live", "news", "item-ideas", "latest", "connect"]);
    expect(rows.at(-1)!.choices.map(({ act }) => act)).toEqual([{ kind: "screen", screen: "youtube" }]);
    // An application that the user hid asks for nothing.
    snapshot.apps = snapshot.apps.filter(({ id }) => id !== "youtube");
    expect(ids(rowsOf(snapshot))).not.toContain("connect");
  });

  test("what an offline service gave earlier stays", () => {
    const snapshot = full();
    snapshot.youtube.status = "offline";
    expect(ids(rowsOf(snapshot))).toContain("videos");
    expect(ids(rowsOf(snapshot))).not.toContain("connect");
  });

  test("the same entry given twice is shown once", () => {
    const snapshot = full();
    snapshot.youtube.items.earlier = [video("v1"), video("v2"), video("v2")];
    expect(rowsOf(snapshot).find(({ id }) => id === "videos")!.choices.map(({ id }) => id)).toEqual(["v1", "v2"]);
  });

  test.each(Object.entries(discoverLanguages))("%s words them", (language) => {
    const snapshot = nothing("signed-out");
    snapshot.ui.language = language;
    const rows = rowsOf(snapshot);
    expect(rows[0]!.choices).toHaveLength(3);
    expect(rows[0]!.choices.every(({ tile, ok }) => tile.name && ok)).toBe(true);
    expect(buildMessage(snapshot, rows)!.text).toBeTruthy();
  });

  test("wait for the services", () => {
    const snapshot = nothing("loading");
    expect(buildMessage(snapshot, rowsOf(snapshot))).toMatchObject({ busy: true });
  });

  test("tell the age of the news", () => {
    const text = discoverLanguages.en!;
    expect(age("2026-01-01T20:59:50Z", now, text)).toBe("just now");
    expect(age("2026-01-01T20:30:00Z", now, text)).toBe("30 min ago");
    expect(age("2026-01-01T18:30:00Z", now, text)).toBe("2 h ago");
    expect(age("2025-12-30T18:30:00Z", now, text)).toBe("2 d ago");
    expect(age("2026-01-01T21:10:00Z", now, text)).toBe("just now");
    expect(age("", now, text)).toBe("");
  });

  test("tell what starts and what failed", () => {
    const snapshot = full();
    expect(buildOpening(snapshot, fr)).toBeUndefined();
    expect(failureOf(snapshot, fr)).toBe("");
    snapshot.twitch.player = { channel: "un", status: "starting", reason: "" };
    expect(buildOpening(snapshot, fr)!.panel.title).toContain("un");
    snapshot.twitch.player.status = "error";
    expect(failureOf(snapshot, fr)).toContain("Twitch");
    snapshot.apps[1] = app("youtube", { status: "starting" }) as never;
    expect(buildOpening(snapshot, fr)!.panel.title).toContain("youtube");
  });
});

describe("focus", () => {
  const at = (rows: Row[], focus: Focus) => {
    const row = rows[rowAt(rows, focus)]!;
    return `${row.id}/${row.choices[choiceAt(row, focus)]!.id}`;
  };
  const walk = (rows: Row[], ...directions: ("up" | "down" | "left" | "right")[]) =>
    directions.reduce((focus, direction) => {
      const next = moveFocus(rows, focus, direction);
      return typeof next === "string" ? focus : next;
    }, startFocus());

  test("moves between rows and comes back to the same entry", () => {
    const rows = rowsOf(full());
    expect(moveFocus(rows, startFocus(), "up")).toBe("tabs");
    expect(at(rows, walk(rows, "down", "right"))).toBe("resume/r2");
    expect(at(rows, walk(rows, "down", "right", "down", "up"))).toBe("resume/r2");
    expect(at(rows, walk(rows, "down", "left"))).toBe("resume/r1");
    expect(at(rows, walk(rows, ...Array<"down">(20).fill("down")))).toBe("latest/l1");
  });

  test("Right past the end of any row leads to the applications", () => {
    const rows = rowsOf(full());
    rows.forEach(({ shape, choices }, row) => {
      const last = focusOn(rows, startFocus(), row, choices.length - 1);
      expect(moveFocus(rows, last, "right")).toBe("apps");
      if (shape !== "lines" && choices.length > 1) expect(moveFocus(rows, focusOn(rows, startFocus(), row, 0), "right")).not.toBe("apps");
    });
    // Among the headlines, the end of each line.
    expect(moveFocus(rows, focusOn(rows, startFocus(), 5, 1), "right")).toBe("apps");
  });

  test("walks the headlines as two columns", () => {
    const rows = rowsOf(full());
    const news = focusOn(rows, startFocus(), 5, 0);
    expect(at(rows, moveFocus(rows, news, "right") as Focus)).toBe("news/b");
    expect(at(rows, moveFocus(rows, news, "down") as Focus)).toBe("news/c");
    expect(at(rows, moveFocus(rows, news, "up") as Focus)).toBe("video-ideas/i1");
    expect(at(rows, moveFocus(rows, focusOn(rows, news, 5, 5), "down") as Focus)).toBe("item-ideas/s1");
  });

  test("follows its entry when the lists change", () => {
    const snapshot = full();
    const focus = walk(rowsOf(snapshot), "down", "down", "right");
    expect(at(rowsOf(snapshot), focus)).toBe("live/deux");
    snapshot.twitch.items = [stream("trois"), stream("un"), stream("deux")];
    snapshot.jellyfin.items.resume = [];
    expect(at(rowsOf(snapshot), focus)).toBe("live/deux");
    // Its entry left, then its row.
    snapshot.twitch.items = [stream("trois")];
    expect(at(rowsOf(snapshot), focus)).toBe("live/trois");
    snapshot.twitch.items = [];
    expect(at(rowsOf(snapshot), focus)).toBe("videos/v1");
  });

  test("stays on the best thing until it is moved", () => {
    const snapshot = full();
    snapshot.jellyfin.items.resume = [];
    expect(at(rowsOf(snapshot), startFocus())).toBe("hero/live:un");
    snapshot.jellyfin.items.resume = [film("r9", 0.1)];
    expect(at(rowsOf(snapshot), startFocus())).toBe("hero/resume:r9");
  });

  test("scrolls the page under the clock, and stops at its end", () => {
    const rows = rowsOf(full());
    expect(placeRows(rows, 0, 178)[0]).toBe(0);
    expect(placeRows(rows, 2, 178)[2]).toBe(178);
    const end = placeRows(rows, rows.length - 1, 178);
    expect(end.at(-1)).toBeGreaterThan(178);
    expect(end.at(-1)! + 416).toBeLessThanOrEqual(1080);
    // Without a large picture, its place is left for the message.
    expect(placeRows([{ shape: "links" }], 0, 178, true)).toEqual([690]);
  });
});

describe("home", () => {
  const press = { key: "", repeat: false } as const;
  const held = { key: "", repeat: true } as const;
  const calls: string[] = [];
  let snapshot: Snapshot;
  let page: HomePage;
  let tap = true;
  const hold = (short: () => void, long: () => void) => (tap ? short() : long());
  const focused = () => {
    const { rows, row } = page.view;
    return row < 0 ? "tabs" : `${rows[row]!.id}/${rows[row]!.choices[rows[row]!.focused]!.id}`;
  };

  beforeEach(() => {
    vi.useFakeTimers({ now });
    calls.length = 0;
    tap = true;
    snapshot = full();
    const log = (name: string) => (...args: unknown[]) => (calls.push([name, ...args].join(" ")), Promise.resolve());
    const backend = {
      playItem: log("item"), playVideo: log("video"), show: log("show"), twitch: { play: log("twitch") },
      openSite: (url: string) => (calls.push(`site ${url}`), Promise.reject(new Error("no browser"))),
    } as unknown as Backend;
    page = new HomePage({ backend, snapshot: () => snapshot, t: () => fr, now: () => now, firstApplication: () => void calls.push("first"), openEntry: log("entry") });
  });
  afterEach(() => vi.useRealTimers());

  test("starts on Discover, the tabs one press above", () => {
    expect(page.tab).toBe("discover");
    expect(focused()).toBe("hero/resume:r1");
    page.press(press, "up", hold);
    expect(page.tabs).toMatchObject({ selected: "discover", focused: true });
    page.press(press, "right", hold);
    page.press(press, "right", hold);
    expect(page.tabs).toMatchObject({ selected: "apps", focused: true });
    page.press(press, "down", hold);
    expect(page.onTabs).toBe(false);
    // From there, the layout has the arrows and OK.
    expect(page.press(press, "left", hold)).toBe(false);
    expect(page.press(press, undefined, hold)).toBe(false);
  });

  test("Right at the end of a row goes to the applications, Left comes back", () => {
    page.press(press, "down", hold);
    for (let i = 0; i < 20; i++) page.press(held, "right", hold);
    expect(page.tab).toBe("discover");
    const end = focused();
    page.press(press, "right", hold);
    expect(page.tab).toBe("apps");
    expect(page.onTabs).toBe(false);
    expect(calls).toEqual(["first"]);
    page.toDiscover(held);
    expect(page.tab).toBe("apps");
    page.toDiscover(press);
    expect(page.tab).toBe("discover");
    expect(page.slides).toBe(true);
    expect(focused()).toBe(end);
    // From the screen of an application, the pages are already in place.
    page.applications();
    expect(page.slides).toBe(false);
    page.discover();
    expect(page.slides).toBe(false);
  });

  test("OK enters a tab, and a held arrow stops before them", () => {
    page.press(held, "up", hold);
    expect(page.onTabs).toBe(false);
    page.press(press, "up", hold);
    page.press(press, undefined, hold);
    expect(page.onTabs).toBe(false);
    expect(calls).toEqual([]);
  });

  test("OK plays, holding it opens the screen of the service", () => {
    page.press(press, undefined, hold);
    page.press(press, "right", hold);
    page.press(press, undefined, hold);
    page.press(press, "right", hold);
    page.press(press, undefined, hold);
    page.press(held, undefined, hold);
    expect(calls).toEqual(["item r1", "twitch channel un", "video v1"]);
    tap = false;
    page.press(press, undefined, hold);
    expect(calls.at(-1)).toBe("show youtube");
  });

  test("a headline opens its page, or the news without the browser", async () => {
    page.point(1, 5);
    page.press(press, undefined, hold);
    await vi.runAllTimersAsync();
    expect(calls).toEqual(["site https://example.com/b", "show news"]);
  });

  test("Back goes to the top, never further", () => {
    page.press(press, "down", hold);
    page.press(press, "right", hold);
    page.back(held);
    expect(focused()).toBe("resume/r2");
    page.back(press);
    expect(focused()).toBe("hero/resume:r1");
    page.back(press);
    expect(focused()).toBe("hero/resume:r1");
    page.press(press, "up", hold);
    page.back(press);
    expect(focused()).toBe("hero/resume:r1");
    // What was left below is remembered.
    page.press(press, "down", hold);
    expect(focused()).toBe("resume/r2");
  });

  test("Home goes from one tab to the other, but not when it just brought it back", () => {
    page.press(press, "down", hold);
    page.arrive();
    page.home(true);
    expect(focused()).toBe("resume/r1");
    vi.advanceTimersByTime(1500);
    page.home(false);
    expect(focused()).toBe("resume/r1");
    page.point(1, -1);
    expect(page.tab).toBe("apps");
    page.home(true);
    expect(page.tab).toBe("discover");
    expect(focused()).toBe("hero/resume:r1");
    page.press(press, "up", hold);
    page.home(true);
    expect(page.tab).toBe("apps");
    expect(page.onTabs).toBe(false);
    expect(calls).toEqual(["first"]);
  });

  test("keeps the tab and the entry while something else shows", () => {
    page.press(press, "down", hold);
    page.press(press, "right", hold);
    page.arrive();
    expect(focused()).toBe("resume/r2");
    page.press(press, "up", hold);
    page.press(press, "up", hold);
    page.press(press, "right", hold);
    page.arrive();
    expect(page.tab).toBe("apps");
    expect(page.onTabs).toBe(false);
  });

  test("with nothing to show, the tabs have the focus", () => {
    snapshot = nothing("signed-out");
    snapshot.apps = [];
    page = new HomePage({ backend: {} as Backend, snapshot: () => snapshot, t: () => fr, now: () => now, firstApplication: () => {}, openEntry: async () => {} });
    expect(page.onTabs).toBe(true);
    page.press(press, "down", hold);
    expect(page.onTabs).toBe(true);
    page.press(press, "right", hold);
    page.press(press, "down", hold);
    expect(page.onTabs).toBe(false);
  });

  test("the mouse points at tabs and entries", () => {
    page.point(1, 2);
    expect(focused()).toBe("live/deux");
    page.point(0, -1);
    expect(focused()).toBe("tabs");
    page.point(0, 0);
    expect(focused()).toBe("hero/resume:r1");
    page.options();
    expect(calls).toEqual(["show jellyfin"]);
  });
});

const torrent = (id: string, more: Partial<Torrent> = {}): Torrent => ({
  id, name: id, state: "downloading", progress: 0.5, size: 1e9, done: 5e8, down: 1e6, up: 0, eta: 600, seeds: 0, peers: 0, ratio: 0,
  category: "", added: "2026-01-01T10:00:00Z", finished: null, folder: "", ...more,
});
const idea = (kind: Idea["kind"], id: number, more: Partial<Idea> = {}): Idea => ({ kind, id, title: `Idée ${id}`, year: 2025, poster: "p", backdrop: "b", availability: "none", ...more });
/** With the modules as well. */
const everything = (torrents = [torrent("a"), torrent("b", { state: "error" })]): Snapshot => {
  const snapshot = full();
  Object.assign(snapshot.qbittorrent, { url: "http://nas:8080", status: "ready", torrents });
  Object.assign(snapshot.seerr, { address: "http://nas:5055", status: "ready", ideas: { movies: [idea("movie", 1), idea("movie", 2, { backdrop: "", year: 0 })], series: [idea("tv", 1)] } });
  return snapshot;
};
const rowOfId = (snapshot: Snapshot, id: Row["id"]) => rowsOf(snapshot).find((row) => row.id === id);

describe("rows of the modules", () => {
  test("have their place in the page, and are not at the top", () => {
    const rows = rowsOf(everything());
    expect(ids(rows)).toEqual(["hero", "resume", "live", "videos", "video-ideas", "qbittorrent", "news", "item-ideas", "seerr-movies", "seerr-series", "latest"]);
    expect(rows[0]!.choices.some(({ act }) => act.kind === "entry")).toBe(false);
  });

  test("downloads: what is on its way with problems first, else what finished today, else nothing", () => {
    const done = torrent("d", { state: "done", progress: 1, finished: "2026-01-01T12:00:00Z" });
    const old = { ...done, id: "o", finished: "2025-12-20T12:00:00Z" };
    const row = rowOfId(everything([torrent("a"), torrent("b", { state: "error" }), done, old]), "qbittorrent")!;
    expect(row.choices.map(({ id }) => id)).toEqual(["b", "a"]);
    expect(row.choices.map(({ mark }) => mark?.alert)).toEqual([true, false]);
    expect(row.choices[1]!.mark!.progress).toBe(0.5);
    expect(rowOfId(everything([done, old]), "qbittorrent")!.choices.map(({ id }) => id)).toEqual(["d"]);
    expect(rowOfId(everything([done, old]), "qbittorrent")!.choices[0]!.mark!.progress).toBeUndefined();
    expect(rowOfId(everything([old]), "qbittorrent")).toBeUndefined();
    expect(rowOfId(everything(Array.from({ length: 9 }, (_, i) => torrent(String(i)))), "qbittorrent")!.choices).toHaveLength(6);
  });

  test("ideas open their page, and never say that they play", () => {
    const [first, second] = rowOfId(everything(), "seerr-movies")!.choices;
    expect(first).toMatchObject({ act: { kind: "entry", module: "seerr", id: "movie1" }, ok: "Voir la fiche", tile: { details: "2025", image: "b" } });
    expect(second!.tile).toMatchObject({ image: "", poster: "p", details: "" });
    expect(first!.hold).toContain("Seerr");
  });

  test("a module that is not set up gives nothing, not even an invitation", () => {
    const snapshot = everything();
    Object.assign(snapshot.qbittorrent, { url: "", status: "" });
    snapshot.seerr.status = "unconfigured";
    expect(ids(rowsOf(snapshot))).toEqual(ids(rowsOf(full())));
  });

  test("the focus stays on the same download while they move", () => {
    const focus = focusOn(rowsOf(everything()), startFocus(), 5, 1);
    const later = rowsOf(everything([torrent("z", { state: "error" }), torrent("a"), torrent("b", { state: "error" })]));
    const row = later[rowAt(later, focus)]!;
    expect(row.id).toBe("qbittorrent");
    expect(row.choices[choiceAt(row, focus)]!.id).toBe("a");
  });

  test("it goes to the neighbour when its download leaves after moving", () => {
    let snapshot = everything();
    const page = new HomePage({
      backend: {} as Backend, snapshot: () => snapshot, t: () => fr, now: () => now, firstApplication: () => {}, openEntry: async () => {},
    });
    const focused = (names: string) => {
      snapshot = everything([...names].map((id) => torrent(id)));
      const row = page.view.rows.find(({ id }) => id === "qbittorrent")!;
      return row.choices[row.focused]!.id;
    };
    focused("abcx");
    page.point(2, 5);
    expect(focused("abcx")).toBe("c");
    expect(focused("cxyz")).toBe("c");
    expect(focused("xyz")).toBe("x");
  });
});

describe("the rows that are turned off", () => {
  const without = (...off: string[]) => {
    const snapshot = everything();
    snapshot.ui.discoverOff = off.join();
    return snapshot;
  };

  test("each leaves alone, and gives nothing to the top either", () => {
    for (const id of ids(rowsOf(everything()))) expect(ids(rowsOf(without(id))), id).toEqual(ids(rowsOf(everything())).filter((other) => other !== id));
    const tops = (...off: string[]) => rowsOf(without(...off))[0]!.choices.map(({ id }) => id);
    expect(tops("live")).toEqual(["resume:r1", "video:v1"]);
    expect(tops("resume", "live", "videos", "video-ideas", "item-ideas", "latest", "news")).not.toContain("live:un");
  });

  test("all of them: the page says where to turn some on", () => {
    const snapshot = without(...rowOrder());
    expect(rowsOf(snapshot)).toEqual([]);
    expect(buildMessage(snapshot, [])!.text).toContain("Contenu de Discover");
    // The top and the invitations have nothing of their own.
    const nearly = without(...rowOrder().filter((id) => id !== "hero" && id !== "connect"));
    expect(ids(rowsOf(nearly))).toEqual([]);
    expect(buildMessage(nearly, [])!.title).toBe("Discover est vide");
  });

  test("without the large picture, the rows start under the tabs", () => {
    const rows = rowsOf(without("hero"));
    expect(placeRows(rows, 0, 178)[0]).toBe(178);
    expect(placeRows(rows, 1, 178)[1]).toBe(178);
    expect(placeRows([{ shape: "links" }], 0, 178, true)).toEqual([690]);
  });

  test("the focus goes to the next one", () => {
    const focus = focusOn(rowsOf(everything()), startFocus(), 5, 0);
    const rows = rowsOf(without("qbittorrent"));
    expect(rows[rowAt(rows, focus)]!.id).toBe("news");
  });

  test("names that are not known are kept", () => {
    expect(turned("later,news", "live")).toBe("later,news,live");
    expect(turned("later,news", "news")).toBe("later");
    expect(turned("news", "news")).toBe("");
    expect(turned(undefined, "hero")).toBe("hero");
  });

  test("every row has a name, and a reason when its service is not connected", () => {
    for (const t of [fr]) for (const id of rowOrder()) expect(rowWords(id, full(), t).title, id).toBeTruthy();
    expect(rowWords("seerr-series", full(), fr).missing).toBe("Seerr n’est pas relié");
    expect(rowWords("seerr-series", everything(), fr).missing).toBe("");
    expect(rowWords("live", nothing("signed-out"), fr).missing).toBe("Twitch n’est pas relié");
    expect(rowWords("live", full(), fr).missing).toBe("");
  });

  test("names fit what the settings accept", () => {
    expect(rowOrder().length).toBeLessThanOrEqual(33);
    for (const id of rowOrder()) expect(id).toMatch(/^[a-z0-9-]{1,32}$/);
  });
});

describe("the page of a layout with a list", () => {
  const press = { key: "Enter", repeat: false };
  let calls: string[];
  let snapshot: Snapshot;
  let page: HomePage;
  const hold = (tap: () => void) => tap();

  beforeEach(() => {
    calls = [];
    snapshot = full();
    const log = (name: string) => (...args: unknown[]) => (calls.push([name, ...args].join(" ")), Promise.resolve());
    const backend = { playItem: log("item"), playVideo: log("video"), show: log("show") } as unknown as Backend;
    page = new HomePage({ backend, snapshot: () => snapshot, t: () => fr, now: () => now, firstApplication: log("first"), openEntry: log("entry"), layout: () => layoutFor("summary") });
  });

  test("OK goes from the name to the choices, and Back returns", () => {
    page.press(press, "down", hold);
    expect(page.view).toMatchObject({ row: 1, chosen: 1, inside: false, atTop: false, hints: [{ label: "Choisir" }] });
    page.press(press, undefined, hold);
    expect(page.view).toMatchObject({ row: 1, inside: true, hints: [{ label: "Reprendre" }, {}] });
    page.press(press, "right", hold);
    page.press(press, undefined, hold);
    expect(calls).toEqual(["item r2"]);
    expect(page.view.inside).toBe(true);
    page.back(press);
    expect(page.view).toMatchObject({ row: 1, inside: false });
    page.back(press);
    expect(page.view).toMatchObject({ row: 0, atTop: true });
  });

  test("the mouse points at names and at choices", () => {
    page.point(1, 3);
    expect(page.view).toMatchObject({ row: 3, inside: true });
    page.point(-1, 2);
    expect(page.view).toMatchObject({ row: 2, inside: false });
  });

  test("a message is that of the page of rows", () => {
    snapshot = nothing("signed-out");
    expect(page.own).toBeUndefined();
    expect(page.view.message?.title).toBe(fr && discoverLanguages["fr"]!.nothing);
  });
});
