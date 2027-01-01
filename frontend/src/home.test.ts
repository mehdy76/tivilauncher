import { buildCast, buildCastCard } from "./screens/cast";
import { describe, expect, test, vi } from "vitest";
import { arrange, Hold, holdTime, moveTo } from "./arrange";
import { languages, messagesFor } from "./i18n";
import en from "./i18n/en";
import fr from "./i18n/fr";
import { buildEngine, buildJellyfin, buildPhone, buildTwitch, buildYouTube, streamTile } from "./screens/build";
import { buildYouTubeChannel } from "./screens/youtube";
import { moveInGrid } from "./layouts/grid";
import { phaseAt } from "./saver/idle";
import { Entry } from "./screens/entry.svelte";
import { actionPlace, boardFor, keyAt, keyboardNames, moveKey, type Board } from "./screens/keyboard";
import { edges, nameSizes, range } from "./layouts/columns/geometry";
import { rowShift } from "./layouts/shelf/geometry";
import { pick } from "./registry";
import type { LiveStream } from "./screens/twitch/api";
import type { Item, Snapshot, TwitchSnapshot, Video } from "./types";
import { buildCastNotice, buildConfirmation, buildMenu, buildPowerMenu, buildSleepNotice, buildTileMenu, buildTimerMenu, buildView, buildVoice, moveInRows } from "./view";

const snapshot = (status = "idle", reason = ""): Snapshot => ({
  ui: { language: "fr", theme: "velvet", layout: "columns", keyboard: "azerty" },
  apps: [{ id: "a", name: "Kodi", icon: "", hue: 0, view: "", source: "", status, reason } as Snapshot["apps"][number]],
  online: true,
  bridge: true,
  configError: false,
  menu: { open: false, failed: false },
  sleep: { minutes: 0, warning: false },
  revision: 0,
  noise: { status: "", code: "", asked: "", title: "", word: "", emoji: "", image: "", move: "", hue: 0, levels: null },
  stage: { layer: "", open: [], place: "bottom-right", pending: null, undo: null },
  video: null,
  videoEngine: { status: "", percent: 0 },
  cast: { name: "TiviLauncher (SALON)", networks: null, card: "", airplay: { on: false, asks: true, status: "" }, miracast: { on: false, asks: true, status: "" } },
  photos: { status: "unconfigured", sample: null },
  radio: { stations: [], playing: "", last: "" },
  news: { status: "empty", articles: null, feeds: null, updated: "" },
  connections: { wifi: { status: "", hidden: false, connected: false, address: "", networks: null, joining: "" }, ethernet: null, bluetooth: { status: "", devices: null, found: null, searching: false, pairing: { id: "", name: "", ask: "", code: "" } } },
  browser: { sites: null, recent: null, blocker: true, search: "duckduckgo", cookies: "" },
  weather: { place: null, forecast: null, failed: false },
  games: { best: {} },
  tesla: { domain: "", client: false, secret: false, key: false, signing: false, signedIn: false, problem: "", cars: [], chosen: 0, car: null, asleep: false, busy: "" },
  qbittorrent: { url: "", user: "", status: "", updated: null, down: 0, up: 0, total: 0, torrents: [] },
  seerr: { address: "", status: "unconfigured", ideas: { movies: null, series: null } },
  files: { phones: false, changes: 0 },
  videos: {},
  screen: "",
  jellyfin: { status: "unconfigured", code: "", url: "", items: { resume: null, latest: null, suggested: null } },
  youtube: { status: "unconfigured", code: "", url: "", items: { recent: null, earlier: null, suggested: null, channels: null } },
  assistant: { turns: [], busy: false, code: "", engine: "ollama", model: "ministral-3:3b", choices: [], launched: "", standIn: "" },
  voice: { available: true, status: "", source: "", level: 0, code: "" },
  phone: { status: "ready", enabled: false, url: "https://192.168.1.2:8443/#123456", site: "https://192.168.1.2:8443", code: "123456", paired: false, addresses: null },
  settings: { chat: false, streams: "fr", streamCards: "each", engine: "ollama", models: null, voices: ["estelle"], voice: "estelle", recognitions: null, recognition: "auto", autoUpdate: false, shortcuts: true, remoteNoise: "normal", gibbon: "sometimes", scream: "off", unsaved: false, server: "", apps: [{ id: "a", name: "Kodi", hidden: false, installed: true }] },
  update: { status: "current", current: "1.2.0", available: "", notes: null },
  twitch: { status: "signed-out", code: "", url: "", items: null, player: { channel: "", status: "idle", reason: "" }, adding: false, replacing: false, leaving: false },
});

describe("what reads the videos", () => {
  test.each(Object.entries(languages))("%s asks, follows the download and says what went wrong", (_, t) => {
    const panel = (videoEngine: Snapshot["videoEngine"]) => buildEngine({ ...snapshot(), videoEngine }, 1, t);
    expect(panel({ status: "ask", percent: 0 })).toMatchObject({ title: t.videoEngine.ask, answers: [t.cancel, t.videoEngine.download], focused: 1 });
    // OK only gives up then.
    expect(panel({ status: "downloading", percent: 42 })).toMatchObject({ percent: 42, answers: [t.cancel], focused: 0 });
    const problems = (["offline", "disk", "failed"] as const).map((problem) => panel({ status: "failed", percent: 0, problem }));
    expect(new Set(problems.map(({ text }) => text)).size).toBe(3);
    expect(problems.every(({ answers }) => answers[1] === t.retry)).toBe(true);
  });
});

describe("registry", () => {
  test("falls back on an unknown name, prototype keys included", () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    expect(pick("x", { a: 1, b: 2 }, "b", "a")).toBe(2);
    expect(pick("x", { a: 1 }, "nope", "a")).toBe(1);
    expect(pick("x", { a: 1 }, "constructor", "a")).toBe(1);
    expect(messagesFor("tlh")).toBe(fr);
  });
});

describe("view", () => {
  const at = new Date(2026, 0, 1, 21, 5);

  test.each(Object.entries(languages))("%s words every state", (_, t) => {
    for (const reason of ["not-installed", "launch-failed", "exited", "timeout"]) {
      const card = buildView(snapshot("error", reason), 0, at, t).cards[0]!;
      expect(card.message).toContain("Kodi");
      expect(card.action).toEqual({ button: t.ok, label: t.retry });
    }
    expect(buildView(snapshot("starting"), 0, at, t).cards[0]).toMatchObject({ action: { button: t.back } });
    expect(buildView(snapshot("running"), 0, at, t).cards[0]).toMatchObject({ action: { label: t.resume } });
    expect(buildView(snapshot(), 0, at, t)).toMatchObject({ clock: "21:05", alerts: [] });
  });

  test.each(Object.entries(languages))("%s words the Power menu", (_, t) => {
    const menu = buildMenu(false, 0, t);
    expect(menu.items.map((item) => item.action)).toEqual(["power", "settings", "phone", "desktop"]);
    const power = buildPowerMenu(false, 3, t);
    expect(power.items.map((item) => item.action)).toEqual(["sleep", "timer", "screenoff", "black", "closeapps", "restart", "shutdown"]);
    expect(power.items.every((item) => item.label)).toBe(true);
    expect(power.text).toBe(t.power.about.black);
    expect(buildPowerMenu(true, 0, t).message).toBe(t.power.failed);
    expect(menu.items.every((item) => item.label)).toBe(true);
    expect(menu.message).toBe("");
    expect(buildMenu(true, 0, t).message).toBe(t.power.failed);
    expect(buildMenu(false, 0, t, true).items.map(({ action }) => action)).toEqual([...menu.items.map(({ action }) => action), "update"]);
    for (const action of ["restart", "shutdown"] as const) {
      const question = buildConfirmation(action, 0, t);
      expect(question.title).toMatch(/\?$/);
      expect(question.items.map((item) => item.action)).toEqual(["cancel", action]);
    }
  });

  test.each(Object.entries(languages))("%s words the sleep timer", (_, t) => {
    expect(buildPowerMenu(false, 0, t).items[1]!.detail).toBe("");
    expect(buildPowerMenu(false, 0, t, 28).items[1]!.detail).toContain("28");
    const delays = buildTimerMenu(0, 0, t);
    expect(delays.items.map((item) => item.minutes)).toEqual([15, 30, 45, 60, 90, 0]);
    expect(delays.items.every((item) => item.label)).toBe(true);
    expect(buildTimerMenu(12, 0, t).text).toContain("12");
    expect(buildSleepNotice(t).actions.map((action) => action.button)).toEqual([t.ok, t.back]);
  });

  test.each(Object.entries(languages))("%s shows the code of a device over everything", (_, t) => {
    const shown = snapshot();
    const page = () => buildCast(shown, "airplay", t);
    expect(page()).toMatchObject({ note: "", panel: { action: { label: t.cast.start }, text: t.cast.off.airplay } });
    shown.cast.airplay = { on: true, asks: false, status: "waiting" };
    expect(page().panel?.text).toContain(shown.cast.name);
    expect(page().panel?.text).toContain(t.cast.open);
    shown.cast.airplay = { on: true, asks: true, status: "missing", reason: "offline" };
    expect(page()).toMatchObject({ panel: { text: t.settings.menu.castReasons.offline, action: { label: t.cast.stop } } });
    expect(buildCastCard({ message: "" } as never, "airplay", shown, t).message).toBe(t.settings.menu.castStates.failed);
    shown.cast.airplay = { on: true, asks: true, status: "waiting", reason: "blocked" }; // it runs, but nobody sees it
    expect(page()).toMatchObject({ panel: { text: t.settings.menu.castReasons.blocked, title: t.settings.menu.castStates.failed } });
    shown.cast.airplay = { on: false, asks: true, status: "" };
    expect(buildCastNotice(shown.cast, t)).toBeUndefined();
    shown.cast.airplay = { on: true, asks: true, status: "asking", code: "0427" };
    expect(buildCastNotice(shown.cast, t)?.title).toContain("0427");
    expect(phaseAt(shown, 3_600_000)).toBe("");
    shown.cast.airplay = { on: true, asks: true, status: "waiting" };
    shown.cast.miracast = { on: true, asks: true, status: "asking", code: "48291305" };
    expect(buildCastNotice(shown.cast, t)?.title).toContain("4829 1305");
  });

  test("says the last minute over everything", () => {
    const last = { ...snapshot(), sleep: { minutes: 1, warning: true } };
    expect(phaseAt(last, 3_600_000)).toBe("");
    expect(phaseAt(snapshot(), 3_600_000)).toBe("black");
  });

  test("moves in the rows of the Power menu", () => {
    expect(moveInRows(0, 6, 3, "right")).toBe(1);
    expect(moveInRows(2, 6, 3, "right")).toBe(2);
    expect(moveInRows(3, 6, 3, "left")).toBe(3);
    expect(moveInRows(1, 6, 3, "down")).toBe(4);
    expect(moveInRows(4, 6, 3, "up")).toBe(1);
    expect(moveInRows(4, 6, 3, "down")).toBe(4);
    expect(moveInRows(0, 2, 2, "down")).toBe(0);
    expect(moveInRows(0, 2, 2, "right")).toBe(1);
  });

  test("lists every alert", () => {
    const broken = { ...snapshot(), online: false, bridge: false, configError: true };
    expect(buildView(broken, 0, at, fr).alerts).toHaveLength(3);
  });
});

describe("options of an application", () => {
  const home = snapshot();
  home.apps = ["a", "b", "c"].map((id) => ({ ...home.apps[0]!, id }));

  test.each(Object.entries(languages))("%s words them", (_, t) => {
    const menu = buildTileMenu("Kodi", 3, 0, t);
    expect(menu.items.map(({ action }) => action)).toEqual(["move", "hide"]);
    expect(menu.items.every(({ label }) => label)).toBe(true);
    const { cards } = buildView(home, 1, new Date(), t, true);
    expect(cards[1]).toMatchObject({ message: t.tile.moving, action: { button: t.ok }, more: { button: t.back } });
    expect(cards[0]!.message).toBe("");
  });

  test("moves one among the others", () => {
    expect(moveTo(["a", "b", "c"], 0, 2)).toEqual(["b", "c", "a"]);
    expect(moveTo(["a", "b", "c"], 2, 1)).toEqual(["a", "c", "b"]);
    const ids = (order?: string[]) => arrange(home.apps, order).map(({ id }) => id);
    expect(ids()).toEqual(["a", "b", "c"]);
    expect(ids(["c", "gone", "a"])).toEqual(["c", "a", "b"]);
  });

  test("a long press is not a press", () => {
    vi.useFakeTimers();
    const [tap, long] = [vi.fn(), vi.fn()];
    const hold = new Hold();
    hold.start(tap, long);
    vi.advanceTimersByTime(holdTime - 1);
    hold.release();
    vi.advanceTimersByTime(holdTime);
    expect([tap.mock.calls.length, long.mock.calls.length]).toEqual([1, 0]);
    hold.start(tap, long);
    vi.advanceTimersByTime(holdTime);
    hold.release();
    expect([tap.mock.calls.length, long.mock.calls.length]).toEqual([1, 1]);
    hold.start(tap, long);
    hold.cancel();
    hold.release();
    vi.advanceTimersByTime(holdTime);
    expect([tap.mock.calls.length, long.mock.calls.length]).toEqual([1, 1]);
    vi.useRealTimers();
  });
});

describe("columns", () => {
  test.each(Array.from({ length: 20 }, (_, i) => i + 1))("%i columns fit, the focused one being the widest", (count) => {
    for (let focused = 0; focused < count; focused++) {
      const { start, end } = range(count, focused);
      const lefts = [...edges(count, focused, false), 1];
      const widths = lefts.slice(1).map((edge, i) => edge - lefts[i]!);
      expect(end - start).toBe(Math.min(count, 5));
      expect(focused).toBeGreaterThanOrEqual(start);
      expect(focused).toBeLessThan(end);
      expect(lefts[0]).toBeCloseTo(0);
      expect(Math.min(...widths.slice(start, end))).toBeGreaterThan(0.13);
      expect(widths[focused]).toBe(Math.max(...widths));
      // An edge of the next one on each side, and nothing of those after.
      if (start > 0) expect(widths[start - 1]).toBeCloseTo(0.025);
      if (end < count) expect(1 - lefts[end]!).toBeCloseTo(0.025);
      expect(lefts.slice(0, Math.max(0, start)).every((left) => left === 0)).toBe(true);
      expect(lefts.slice(end + 1, count).every((left) => left > 1)).toBe(true);
    }
  });

  test("one more application is always next to the focused one", () => {
    expect([0, 2, 3, 10, 18, 19].map((focused) => range(20, focused).start)).toEqual([0, 0, 1, 8, 15, 15]);
  });

  // Measured in synthwave, the widest: YouTube, Jellyfin, Assistant, Actualités, Navigateur.
  test.each([5, 7, 20])("no name of a built-in application is cut among %i", (count) => {
    const widths = Array.from({ length: count }, (_, i) => [629, 649, 764, 849, 881][i % 5]!);
    for (let focused = 0; focused < count; focused++) {
      for (const [i, { room }] of nameSizes(widths, focused).entries()) expect(room).toBeGreaterThanOrEqual(widths[i]! - 0.001);
    }
  });

  test("the opened column covers the screen", () => {
    expect(edges(3, 1, true)).toEqual([0, 0, 1.05]);
  });

  test("a long name is cut rather than tiny once it has the focus", () => {
    expect(nameSizes([600, 600, 2400, 600, 600, 600], 2)[2]!.scale).toBe(0.4);
  });

  test("names at rest share one size and every name fits", () => {
    const widths = [560, 300, 900, 1800];
    widths.forEach((_, focused) => {
      const sizes = nameSizes(widths, focused);
      const rest = sizes.filter((_, i) => i !== focused).map((s) => s.scale);
      expect(new Set(rest).size).toBe(1);
      expect(sizes[focused]!.scale).toBeGreaterThan(rest[0]!);
      expect(widths[focused]! * sizes[focused]!.scale).toBeLessThanOrEqual(1920 * 0.46);
    });
  });
});

describe("shelf", () => {
  test("the row follows the focus, and stops at both ends", () => {
    expect(rowShift(0, 300, 5000, 1728)).toBe(0);
    expect(rowShift(2000, 300, 5000, 1728)).toBe(1286);
    expect(rowShift(4700, 300, 5000, 1728)).toBe(3272);
    expect(rowShift(900, 300, 1200, 1728)).toBe(0);
  });
});

describe("grid", () => {
  // 0 1 2
  // 3 4 5
  // 6
  test.each([
    [0, "left", 0],
    [2, "right", 2],
    [3, "left", 3],
    [6, "right", 6],
    [1, "up", 1],
    [4, "up", 1],
    [3, "down", 6],
    [5, "down", 6],
    [6, "down", 6],
  ] as const)("from %i, %s leads to %i", (from, direction, to) => {
    expect(moveInGrid(from, 7, 3, direction)).toBe(to);
  });
});

describe("Twitch", () => {
  const idle = snapshot().twitch;
  const stream: LiveStream = {
    channelId: "1", login: "a", name: "A", title: "T", game: "", gameId: "", viewers: 1200, thumbnail: "",
    language: "fr", started: 0, tags: [], labels: [], mature: false,
  };

  test.each(Object.entries(languages))("%s words every state", (_, t) => {
    for (const status of ["unconfigured", "signed-out", "loading", "code", "offline", "refused"] as const) {
      const { panel } = buildTwitch({ ...snapshot(), twitch: { ...idle, status } }, t);
      expect(panel?.title).toBeTruthy();
      expect(panel?.action!.button).toBe(t.back);
      expect(Boolean(panel?.code)).toBe(status === "code");
    }
  });

  test("nobody live leaves the other pages reachable", () => {
    for (const items of [null, []]) {
      expect(buildTwitch({ ...snapshot(), twitch: { ...idle, status: "ready", items } }, fr).panel).toBeUndefined();
    }
  });

  test("keeps old channels when offline, and says so", () => {
    const view = buildTwitch({ ...snapshot(), twitch: { ...idle, status: "offline", items: [stream] } }, fr);
    expect(view.panel).toBeUndefined();
    expect(view.note).toBe(fr.twitch.stale);
    expect(streamTile(stream, fr).details).toMatch(/^1,2\sk spectateurs$/);
  });

  test("a player that failed is reported over the list", () => {
    const twitch: TwitchSnapshot = { ...idle, status: "ready", items: [stream], player: { channel: "a", status: "error", reason: "timeout" } };
    expect(buildTwitch({ ...snapshot(), twitch }, fr).note).toContain("Twitch");
    const starting = buildTwitch(
      { ...snapshot(), twitch: { ...twitch, player: { channel: "a", status: "starting", reason: "" } } },
      fr,
    );
    expect(starting.panel?.action!.label).toBe(fr.cancel);
  });

  test("the home screen names who is live", () => {
    const home = snapshot();
    home.apps[0]!.view = "twitch";
    home.twitch = { ...idle, status: "ready", items: [stream] };
    expect(buildView(home, 0, new Date(), fr).cards[0]!.preview?.title).toBe("1 chaîne en direct");
  });
});

describe("Jellyfin", () => {
  const item: Item = { id: "i", title: "Show", subtitle: "Pilot", season: 2, episode: 1, year: 0, minutes: 30, progress: 0.5, image: "" };
  const withItems = (status: Snapshot["jellyfin"]["status"], resume: Item[], latest: Item[], app = "idle") => {
    const home = snapshot(app);
    home.apps[0]!.source = "jellyfin";
    home.jellyfin = { ...home.jellyfin, status, items: { resume, latest, suggested: [] } };
    return home;
  };

  test.each(Object.entries(languages))("%s words every state", (_, t) => {
    for (const status of ["unconfigured", "signed-out", "loading", "code", "offline", "refused"] as const) {
      expect(buildJellyfin(withItems(status, [], []), 0, [0, 0], t).panel?.title).toBeTruthy();
    }
    expect(buildJellyfin(withItems("ready", [], []), 0, [0, 0], t).panel?.title).toBe(t.jellyfin.nothing);
    const half = buildJellyfin(withItems("ready", [], [item]), 1, [0, 0], t);
    expect([half.row, half.rows[0]?.title, half.rows[1]?.empty]).toEqual([0, t.jellyfin.latest, t.jellyfin.noResume]);
    expect(buildJellyfin(withItems("offline", [item], []), 0, [0, 0], t).note).toBe(t.jellyfin.stale);
  });

  test("home shows what to resume, or else what is new", () => {
    const card = (home: Snapshot) => buildView(home, 0, new Date(), fr).cards[0]!;
    expect(card(withItems("ready", [item], [item])).preview?.title).toBe(fr.jellyfin.resume);
    expect(card(withItems("ready", [], [item])).preview?.title).toBe(fr.jellyfin.latest);
    expect(card(withItems("ready", [item], [])).preview?.tiles[0]?.details).toBe("S2 É1 · reste 30 min");
    // A failure of the application comes first.
    expect(card(withItems("ready", [item], [], "error")).preview).toBeUndefined();
    expect(card(withItems("signed-out", [], [])).more?.label).toBe(fr.jellyfin.connect);
    expect(card(withItems("unconfigured", [], [])).more).toBeUndefined();
  });
});

describe("YouTube", () => {
  const video: Video = { id: "v", title: "Bridges", channel: "Science", image: "", published: "2026-01-02T09:30:00Z", seconds: 3723, live: false };
  const withVideos = (status: Snapshot["youtube"]["status"], recent: Video[], earlier: Video[], app = "idle") => {
    const home = snapshot(app);
    home.apps[0]!.source = "youtube";
    home.youtube = { status, code: "ABC", url: "https://www.google.com/device", items: { recent, earlier, suggested: [], channels: [] } };
    return home;
  };

  test.each(Object.entries(languages))("%s words every state", (_, t) => {
    for (const status of ["unconfigured", "signed-out", "loading", "code", "offline", "refused"] as const) {
      expect(buildYouTube(withVideos(status, [], []), 0, [0, 0], t).panel?.title).toBeTruthy();
    }
    expect(buildYouTube(withVideos("code", [], []), 0, [0, 0], t).panel?.code?.site).toBe("google.com/device");
    expect(buildYouTube(withVideos("ready", [], []), 0, [0, 0], t).panel?.title).toBe(t.youtube.nothing);
    expect(buildYouTube(withVideos("offline", [video], []), 0, [0, 0], t).note).toBe(t.youtube.stale);
    expect(buildYouTube(withVideos("refused", [video], []), 0, [0, 0], t).note).toBe(t.youtube.refusedTitle);
  });

  test("lists the channels, and the videos of one", () => {
    const home = withVideos("ready", [], [video]);
    const channel = { id: "c", name: "Science", image: "" };
    home.youtube.items.channels = [channel];
    const shelf = buildYouTube(home, 1, [0, 0, 0], fr);
    // The empty row goes last, and the others keep their number.
    expect(shelf.rows.map(({ id }) => id)).toEqual([1, 2, 0]);
    expect([shelf.row, shelf.rows[0]!.round, shelf.rows[0]!.tiles[0]!.name]).toEqual([0, true, "Science"]);
    const page = (status: "loading" | "done" | "failed", videos: Video[]) => buildYouTubeChannel({ channel, status, videos }, 0, home, fr);
    expect(page("done", [video])).toMatchObject({ title: "Science", grid: { focused: 0, tiles: [{ index: 0 }] } });
    expect(page("done", []).panel?.title).toBe(fr.youtube.noVideos);
    expect(page("failed", []).panel?.action?.label).toBe(fr.retry);
    expect(page("loading", []).panel?.busy).toBe(true);
  });

  test("tells how long a video is, and from whom", () => {
    const details = (change: Partial<Video>) =>
      buildYouTube(withVideos("ready", [{ ...video, ...change }], []), 0, [0, 0], en).rows[0]!.tiles[0]!.details;
    expect(details({})).toBe("1:02:03 · Science");
    expect(details({ seconds: 245 })).toBe("4:05 · Science");
    expect(details({ seconds: 0, live: true })).toBe(`${en.twitch.live} · Science`);
  });

  test("home shows the latest videos first", () => {
    const card = (home: Snapshot) => buildView(home, 0, new Date(), fr).cards[0]!;
    const both = card(withVideos("ready", [video], [{ ...video, id: "old" }]));
    expect(both.preview?.tiles.map(({ id }) => id)).toEqual(["v", "old"]);
    expect(both.preview?.tiles[0]).toMatchObject({ name: "Bridges", details: "1:02:03 · Science" });
    expect(both.more?.label).toBe(fr.youtube.all);
    expect(card(withVideos("ready", [video], [], "error")).preview).toBeUndefined();
    expect(card(withVideos("signed-out", [], [])).more?.label).toBe(fr.youtube.connect);
    expect(card(withVideos("unconfigured", [], [])).more).toBeUndefined();
  });
});

describe("phone", () => {
  test.each(Object.entries(languages))("%s tells how to add one", (_, t) => {
    const at = (phone: Partial<Snapshot["phone"]>) => ({ ...snapshot(), phone: { ...snapshot().phone, ...phone } });
    expect(buildPhone(at({}), undefined, t).panel).toMatchObject({ title: t.phone.scan, code: { value: "123456" }, action: { button: t.ok, label: t.phone.forget } });
    expect(buildPhone(at({}), 0, t).asks).toMatchObject({ focused: 0, answers: [t.cancel, t.settings.menu.forgetPhones.yes] });
    expect(buildPhone(at({ paired: true }), undefined, t).panel!.title).toBe(t.phone.paired);
    for (const status of ["", "starting", "failed"] as const) {
      const { panel } = buildPhone(at({ status }), undefined, t);
      expect(panel!.code).toBeUndefined();
      expect(panel!.action).toBeUndefined();
    }
  });

  test("offers the other addresses of the PC", () => {
    const t = messagesFor("fr");
    const addresses = Array.from({ length: 7 }, (_, i) => ({ card: `card ${i}`, ip: `10.0.0.${i}`, used: i === 1 }));
    const at = (phone: Partial<Snapshot["phone"]>) => ({ ...snapshot(), phone: { ...snapshot().phone, enabled: true, addresses, ...phone } });
    const resting = buildPhone(at({}), undefined, t).panel!;
    expect(resting.list!.items.map((item) => item.focused)).toEqual([false, true, false, false, false]);
    expect(resting.action!.label).toBe(t.phone.forget);
    const last = buildPhone(at({}), undefined, t, "card 6").panel!;
    expect(last.list!.items.at(-1)).toEqual({ label: "card 6", value: "10.0.0.6", used: false, focused: true });
    expect(last.action).toEqual({ button: t.ok, label: t.phone.use });
    expect(buildPhone(at({ status: "failed" }), undefined, t, "card 6").panel!.action!.label).toBe(t.phone.use);
    expect(buildPhone(at({ addresses: [addresses[1]!] }), undefined, t).panel!.list).toBeUndefined();
  });

  test("replaces the whole line, as its keyboard corrects words", () => {
    const submit = vi.fn();
    const entry = new Entry({ use: "text", keyboard: "azerty", maxLength: 8, submit, cancel: vi.fn() });
    entry.replace("bonjoru");
    entry.replace("bonjour à tous");
    expect(entry.value).toBe("bonjour ");
    entry.submit();
    expect(submit).toHaveBeenCalledWith("bonjour");
    const address = new Entry({ use: "address", keyboard: "azerty", submit, cancel: vi.fn(), changing: () => false });
    address.replace("tv.example.com");
    expect(address.value).toBe("");
  });
});

describe("voice", () => {
  const hearing = (voice: Partial<Snapshot["voice"]>) => ({ ...snapshot(), voice: { ...snapshot().voice, ...voice } });

  test.each(Object.entries(languages))("%s words every state", (_, t) => {
    expect(buildVoice(snapshot(), false, t)).toBeUndefined();
    const orders = buildVoice(hearing({ status: "listening", source: "remote", level: 0.5 }), false, t)!;
    expect(orders.text).toBe(`${t.voice.remote}. ${t.voice.examples}`);
    expect(orders.actions.map(({ button }) => button)).toEqual([t.ok, t.back]);
    expect(buildVoice(hearing({ status: "listening" }), true, t)!.text).toBe(t.voice.dictating);
    expect(buildVoice(hearing({ status: "transcribing", level: 1 }), true, t)).toMatchObject({ busy: true, level: 0 });
    expect(buildVoice(hearing({ status: "opening" }), false, t)).toMatchObject({ busy: true, title: t.voice.transcribing });
    for (const code of ["not_installed", "no_microphone", "microphone_blocked", "nothing_heard", "busy", "failed"] as const) {
      expect(buildVoice(hearing({ code }), false, t)!.title).toBeTruthy();
    }
  });
});

describe("keyboard", () => {
  const reachable = (board: Board): Set<string> => {
    const seen = new Set<string>();
    for (let row = 0; row <= board.rows.length; row++) {
      let place = { row, column: 0 };
      for (let i = 0; i < 10; i++) {
        seen.add(JSON.stringify(keyAt(board, place)));
        place = moveKey(board, place, "right");
      }
    }
    return seen;
  };

  test.each(keyboardNames)("%s: every key can be reached and has one use", (name) => {
    for (const board of [boardFor(name, "address"), boardFor(name, "text"), boardFor(name, "text", true), boardFor(name, "secret")]) {
      expect(board.rows.every((row) => row.length === 10)).toBe(true);
      expect(board.actions.reduce((sum, { span }) => sum + span, 0)).toBe(10);
      expect(reachable(board).size).toBe(board.rows.flat().length + board.actions.length);
      for (const letter of "abcdefghijklmnopqrstuvwxyz") expect(board.rows.flat()).toContain(letter);
    }
  });

  test("is AZERTY unless asked otherwise", () => {
    expect(boardFor("unknown", "text").rows[1]!.join("")).toBe("azertyuiop");
    expect(boardFor("constructor", "address").rows[3]!.join("")).toBe("wxcvbn.-:/");
    expect(boardFor("qwerty", "address").rows[2]!.join("")).toBe("asdfghjkl.");
  });

  test("moves from one wide key to the next", () => {
    const board = boardFor("azerty", "address");
    expect(moveKey(board, { row: 4, column: 2 }, "right")).toEqual({ row: 4, column: 5 });
    expect(moveKey(board, { row: 4, column: 7 }, "right")).toEqual({ row: 4, column: 7 });
    expect(moveKey(board, { row: 0, column: 0 }, "left")).toEqual({ row: 0, column: 0 });
  });

  test("types with the remote, a real keyboard and the clipboard", () => {
    const submit = vi.fn();
    const entry = new Entry({ use: "text", keyboard: "azerty", maxLength: 12, submit, cancel: vi.fn() });
    const ok = { key: "Enter", repeat: false };
    entry.press(ok); // the first letter
    expect(entry.value).toBe("a");
    entry.type("É");
    entry.type(" ");
    expect(entry.accepts("Shift")).toBe(false);
    expect(entry.place).toEqual(actionPlace(entry.board, "done"));
    entry.write("b\n c, trop long");
    expect(entry.value).toBe("aÉ b c, trop");
    entry.press(ok);
    expect(submit).toHaveBeenCalledExactlyOnceWith("aÉ b c, trop");
  });

  test.each(keyboardNames)("%s: a password can have any sign", (name) => {
    const board = boardFor(name, "secret");
    for (let code = 33; code < 127; code++) expect(board.rows.flat()).toContain(String.fromCharCode(code).toLowerCase());
    expect(board.actions.map(({ id }) => id)).toEqual(["shift", "space", "delete", "done"]);
  });

  test("a password keeps its spaces, without the end of the line it was copied with", () => {
    const entry = new Entry({ use: "secret", keyboard: "azerty", submit: vi.fn(), cancel: vi.fn() });
    entry.write(" a  bé€\r\n");
    expect(entry.value).toBe(" a  bé€");
    expect([entry.secret, entry.address]).toEqual([true, false]);
  });

  test("an address takes no spaces nor accents", () => {
    const entry = new Entry({ use: "address", keyboard: "azerty", submit: vi.fn(), cancel: vi.fn() });
    entry.write(" https://tv.é.fr ");
    expect(entry.value).toBe("https://tv..fr");
  });
});
