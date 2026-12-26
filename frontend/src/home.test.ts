import { describe, expect, test, vi } from "vitest";
import { languages, messagesFor } from "./i18n";
import fr from "./i18n/fr";
import { buildJellyfin, buildSettings, buildTwitch, settingsOf, step } from "./screens/build";
import { moveInGrid } from "./layouts/grid";
import { keyAt, keyRows, moveKey } from "./screens/keyboard";
import { edges, nameSizes } from "./layouts/columns/geometry";
import { pick } from "./registry";
import type { Item, Snapshot, TwitchSnapshot } from "./types";
import { buildConfirmation, buildMenu, buildView } from "./view";

const snapshot = (status = "idle", reason = ""): Snapshot => ({
  ui: { language: "fr", theme: "velvet", layout: "columns" },
  apps: [{ id: "a", name: "Kodi", icon: "", hue: 0, view: "", source: "", status, reason } as Snapshot["apps"][number]],
  online: true,
  bridge: true,
  configError: false,
  menu: { open: false, failed: false },
  revision: 0,
  screen: "",
  jellyfin: { status: "unconfigured", code: "", url: "", items: { resume: null, latest: null } },
  settings: { chat: false, unsaved: false, server: "", apps: [{ id: "a", name: "Kodi", hidden: false, installed: true }] },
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
  const stream = { login: "a", name: "A", title: "T", game: "", viewers: 1200, thumbnail: "" };

  test.each(Object.entries(languages))("%s words every state", (_, t) => {
    for (const status of ["unconfigured", "signed-out", "loading", "code", "ready", "offline", "refused"] as const) {
      const { panel } = buildTwitch({ ...snapshot(), twitch: { ...idle, status } }, 0, t);
      expect(panel?.title).toBeTruthy();
      expect(panel?.action!.button).toBe(t.back);
      expect(Boolean(panel?.code)).toBe(status === "code");
    }
  });

  test("keeps old channels when offline, and says so", () => {
    const view = buildTwitch({ ...snapshot(), twitch: { ...idle, status: "offline", items: [stream] } }, 0, fr);
    expect(view.panel).toBeUndefined();
    expect(view.note).toBe(fr.twitch.stale);
    expect(view.tiles[0]?.details).toMatch(/^1,2\sk spectateurs$/);
  });

  test("a player that failed is reported over the list", () => {
    const twitch: TwitchSnapshot = { ...idle, status: "ready", items: [stream], player: { channel: "a", status: "error", reason: "timeout" } };
    expect(buildTwitch({ ...snapshot(), twitch }, 0, fr).note).toContain("Twitch");
    const starting = buildTwitch(
      { ...snapshot(), twitch: { ...twitch, player: { channel: "a", status: "starting", reason: "" } } },
      0,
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

describe("settings", () => {
  const choices = { language: { fr: "Français", en: "English" }, theme: ["velvet"], layout: ["columns"] };

  test.each(Object.entries(languages))("%s words them all", (_, t) => {
    const { items } = buildSettings(snapshot(), choices, 0, false, t);
    expect(items).toHaveLength(9);
    expect(items.every(({ label, value }) => label && value)).toBe(true);
  });

  test("accounts", () => {
    const signedIn = snapshot();
    signedIn.twitch = { ...signedIn.twitch, status: "offline" };
    expect(settingsOf(signedIn, choices).filter((setting) => "account" in setting)).toEqual([
      { id: "twitch", account: "in" },
      { id: "jellyfin", account: "unconfigured" },
    ]);
    expect(buildSettings(signedIn, choices, 4, true, fr).items[4]!.action?.label).toBe(fr.settings.confirm);
  });

  test.each(Object.entries(languages))("%s words every step of an update", (_, t) => {
    const actions = { current: t.settings.check, offline: t.settings.check, ready: t.settings.install("1.3.0"), failed: t.settings.install("1.3.0") };
    for (const status of ["off", "current", "checking", "downloading", "ready", "installing", "offline", "failed"] as const) {
      const home = { ...snapshot(), update: { status, current: "1.2.0", available: "1.3.0" } };
      const row = buildSettings(home, choices, 8, false, t).items[8]!;
      expect(row.value).toBeTruthy();
      expect(row.action?.label).toBe((actions as Record<string, string>)[status]);
    }
  });

  test("every key can be reached and has one use", () => {
    const seen = new Set<string>();
    const visit = (place: { row: number; column: number }, left: number): void => {
      seen.add(keyAt(place));
      if (left > 0) for (const way of ["right", "down"] as const) visit(moveKey(place, way), left - 1);
    };
    visit({ row: 0, column: 0 }, 13);
    expect(seen.size).toBe(keyRows.flat().length + 2);
    expect(moveKey({ row: 4, column: 2 }, "right")).toEqual({ row: 4, column: 7 });
    expect(moveKey({ row: 0, column: 0 }, "left")).toEqual({ row: 0, column: 0 });
  });

  test("values go round", () => {
    expect(step(["a", "b"], "b", 1)).toBe("a");
    expect(step(["a", "b"], "a", -1)).toBe("b");
    expect(step(["a", "b"], "unknown", 1)).toBe("a");
  });
});
