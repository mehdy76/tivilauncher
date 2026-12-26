import { describe, expect, test, vi } from "vitest";
import { arrange, Hold, holdTime, moveTo } from "./arrange";
import { languages, messagesFor } from "./i18n";
import fr from "./i18n/fr";
import { buildJellyfin, buildSettings, buildTwitch, settingsOf, step, streamTile } from "./screens/build";
import { moveInGrid } from "./layouts/grid";
import { Entry } from "./screens/entry.svelte";
import { actionPlace, boardFor, keyAt, keyboardNames, moveKey, type Board } from "./screens/keyboard";
import { edges, nameSizes } from "./layouts/columns/geometry";
import { pick } from "./registry";
import type { LiveStream } from "./screens/twitch/api";
import type { Item, Snapshot, TwitchSnapshot } from "./types";
import { buildConfirmation, buildMenu, buildTileMenu, buildView, buildVoice } from "./view";

const snapshot = (status = "idle", reason = ""): Snapshot => ({
  ui: { language: "fr", theme: "velvet", layout: "columns", keyboard: "azerty" },
  apps: [{ id: "a", name: "Kodi", icon: "", hue: 0, view: "", source: "", status, reason } as Snapshot["apps"][number]],
  online: true,
  bridge: true,
  configError: false,
  menu: { open: false, failed: false },
  revision: 0,
  weather: { place: null, forecast: null, failed: false },
  screen: "",
  jellyfin: { status: "unconfigured", code: "", url: "", items: { resume: null, latest: null } },
  assistant: { turns: [], busy: false, code: "", engine: "ollama" },
  voice: { available: true, status: "", source: "", level: 0, code: "" },
  settings: { chat: false, streams: "fr", engine: "ollama", unsaved: false, server: "", apps: [{ id: "a", name: "Kodi", hidden: false, installed: true }] },
  update: { status: "current", current: "1.2.0", available: "" },
  twitch: { status: "signed-out", code: "", url: "", items: null, player: { channel: "", status: "idle", reason: "" } },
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
    expect(menu.items.map((item) => item.action)).toEqual(["sleep", "restart", "shutdown", "settings", "desktop"]);
    expect(menu.items.every((item) => item.label)).toBe(true);
    expect(menu.message).toBe("");
    expect(buildMenu(true, 0, t).message).toBe(t.power.failed);
    for (const action of ["restart", "shutdown"] as const) {
      const question = buildConfirmation(action, 0, t);
      expect(question.title).toMatch(/\?$/);
      expect(question.items.map((item) => item.action)).toEqual(["cancel", action]);
    }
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
  test.each([1, 2, 3, 4, 5, 8])("%i columns fit, the focused one being the widest", (count) => {
    for (let focused = 0; focused < count; focused++) {
      const lefts = [...edges(count, focused, false), 1];
      const widths = lefts.slice(1).map((edge, i) => edge - lefts[i]!);
      expect(lefts[0]).toBeCloseTo(0);
      expect(Math.min(...widths)).toBeGreaterThan(0.05);
      if (count > 1) expect(widths[focused]).toBe(Math.max(...widths));
    }
  });

  test("the opened column covers the screen", () => {
    expect(edges(3, 1, true)).toEqual([0, 0, 1.05]);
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
    home.jellyfin = { ...home.jellyfin, status, items: { resume, latest } };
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

describe("settings", () => {
  const choices = { language: { fr: "Français", en: "English" }, theme: ["velvet"], layout: ["columns"], keyboard: keyboardNames };

  test.each(Object.entries(languages))("%s words them all", (_, t) => {
    const { items } = buildSettings(snapshot(), choices, 0, false, t);
    expect(items).toHaveLength(13);
    expect(items.every(({ label, value }) => label && value)).toBe(true);
  });

  test("accounts", () => {
    const signedIn = snapshot();
    signedIn.twitch = { ...signedIn.twitch, status: "offline" };
    expect(settingsOf(signedIn, choices).filter((setting) => "account" in setting)).toEqual([
      { id: "twitch", account: "in" },
      { id: "jellyfin", account: "unconfigured" },
    ]);
    expect(buildSettings(signedIn, choices, 5, true, fr).items[5]!.action?.label).toBe(fr.settings.confirm);
  });

  test.each(Object.entries(languages))("%s words every step of an update", (_, t) => {
    const actions = { current: t.settings.check, offline: t.settings.check, ready: t.settings.install("1.3.0"), failed: t.settings.install("1.3.0") };
    for (const status of ["off", "current", "checking", "downloading", "ready", "installing", "offline", "failed"] as const) {
      const home = { ...snapshot(), update: { status, current: "1.2.0", available: "1.3.0" } };
      const row = buildSettings(home, choices, 12, false, t).items[12]!;
      expect(row.value).toBeTruthy();
      expect(row.action?.label).toBe((actions as Record<string, string>)[status]);
    }
  });

  test("values go round", () => {
    expect(step(["a", "b"], "b", 1)).toBe("a");
    expect(step(["a", "b"], "a", -1)).toBe("b");
    expect(step(["a", "b"], "unknown", 1)).toBe("a");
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
    for (const board of [boardFor(name, "address"), boardFor(name, "text"), boardFor(name, "text", true)]) {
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

  test("an address takes no spaces nor accents", () => {
    const entry = new Entry({ use: "address", keyboard: "azerty", submit: vi.fn(), cancel: vi.fn() });
    entry.write(" https://tv.é.fr ");
    expect(entry.value).toBe("https://tv..fr");
  });
});
