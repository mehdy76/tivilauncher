import { describe, expect, test } from "vitest";
import fr from "../i18n/fr";
import { languages } from "../i18n";
import type { Snapshot } from "../types";
import { savers } from "./index";
import { blackAfter, blocked, phaseAt, saverData } from "./idle";
import { defaultSaver, delayOf, drawnNames, saverDelays, saverNames, saverOf } from "./options";
import { badge, bodies, clockAt, clockBox, cornerEvery, dvdAt, emblem, height, iconSize, logoAt, picture, starsAt, step, televisionAt, width, type Point } from "./paths";

const minute = 60 * 1000;
const alone = (change: Record<string, unknown> = {}) =>
  ({
    ui: { language: "fr" },
    screen: "",
    stage: { layer: "", open: [], pending: null },
    voice: { status: "" },
    assistant: { busy: false },
    update: { status: "current" },
    apps: [{ id: "youtube", name: "YouTube", icon: "youtube", hue: 25, status: "idle" }],
    twitch: { status: "ready", player: { status: "idle" } },
    jellyfin: { status: "code" },
    youtube: { status: "signed-out" },
    phone: { status: "ready" },
    tesla: { signedIn: false, car: null }, weather: { place: null, forecast: null },
    sleep: { minutes: 0, warning: false },
    menu: { open: false, failed: false },
    ...change,
  }) as unknown as Snapshot;

describe("when the screen protects itself", () => {
  test("after the delay of the settings, then all black", () => {
    expect(phaseAt(alone(), 5 * minute - 1)).toBe("");
    expect(phaseAt(alone(), 5 * minute)).toBe("saver");
    expect(phaseAt(alone(), 5 * minute + blackAfter)).toBe("black");
    const soon = alone({ ui: { saverDelay: 1, saver: "dim" } });
    expect(phaseAt(soon, minute)).toBe("dim");
    expect(phaseAt(soon, minute + blackAfter)).toBe("black");
    expect(phaseAt(alone({ ui: { saver: "off" } }), 1000 * minute)).toBe("");
  });

  test("try it now does not wait", () => {
    expect(phaseAt(alone(), 0, true)).toBe("saver");
    expect(phaseAt(alone({ ui: { saver: "off" } }), 0, true)).toBe("");
  });

  test("a small picture in a corner only lets the page dim", () => {
    const corner = alone({ stage: { layer: "", open: [{ mode: "corner" }], pending: null } });
    expect(phaseAt(corner, 6 * minute)).toBe("dim");
  });

  test.each([
    ["a video", { stage: { layer: "app", open: [] } }],
    ["a screen over a video", { stage: { layer: "home", open: [] } }],
    ["a countdown", { stage: { layer: "", open: [], pending: { id: 1 } } }],
    ["a dictation", { voice: { status: "listening" } }],
    ["an answer being written", { assistant: { busy: true } }],
    ["an answer read aloud", { reading: true }],
    ["the black screen", { menu: { open: true, failed: false, black: true } }],
    ["an update", { update: { status: "installing" } }],
    ["a stream starting", { twitch: { status: "ready", player: { status: "starting" } } }],
    ["an application starting", { apps: [{ status: "starting" }] }],
    ["a code to sign in", { screen: "jellyfin" }],
    ["the code of the phones", { screen: "phone" }],
  ])("never during %s", (_, change) => {
    expect(blocked(alone(change))).toBe(true);
    expect(phaseAt(alone(change), 1000 * minute, true)).toBe("");
  });

  test("a screen of the launcher does not stop it, nor a code that does not show", () => {
    for (const screen of ["", "news", "settings", "weather", "youtube"]) expect(blocked(alone({ screen }))).toBe(false);
    expect(blocked(alone({ update: { status: "downloading" } }))).toBe(false);
  });
});

describe("the list", () => {
  test("every saver has a drawing, and words in every language", () => {
    expect(Object.keys(savers)).toEqual([...drawnNames]);
    for (const t of Object.values(languages)) {
      expect(saverNames.every((name) => t.settings.saverNames[name])).toBe(true);
      expect(saverDelays.every((n) => t.settings.minutes(n).startsWith(`${n} `))).toBe(true);
    }
  });

  test("falls back to the defaults", () => {
    const ui = alone().ui;
    expect(saverOf(ui)).toBe(defaultSaver);
    expect(saverOf({ ...ui, saver: "../x" })).toBe(defaultSaver);
    expect(delayOf(ui)).toBe(5);
    expect(delayOf({ ...ui, saverDelay: 30 })).toBe(30);
  });

  test("the savers get what the home screen knows", () => {
    const data = saverData(alone(), new Date(2026, 11, 27, 21, 30), fr);
    expect(data).toMatchObject({ time: "21:30", temperature: "", apps: [{ id: "youtube" }] });
  });
});

/**
 * Follows boxes of light for an hour, a second at a time. Returns how much light
 * each part of a grid of 6 by 4 got, as a share of the mean.
 */
function spread(boxes: (second: number) => (Point & { w: number; h: number })[]): number[] {
  const lit = new Array<number>(24).fill(0);
  for (let second = 0; second < 3600; second++) {
    for (const { x, y, w, h } of boxes(second)) {
      expect(x >= -0.01 && y >= -0.01 && x + w <= width + 0.01 && y + h <= height + 0.01).toBe(true);
      for (let cell = 0; cell < lit.length; cell++) {
        const [left, top] = [(cell % 6) * 320, Math.floor(cell / 6) * 270];
        const across = Math.min(x + w, left + 320) - Math.max(x, left);
        const down = Math.min(y + h, top + 270) - Math.max(y, top);
        if (across > 0 && down > 0) lit[cell]! += across * down;
      }
    }
  }
  const mean = lit.reduce((a, b) => a + b) / lit.length;
  return lit.map((n) => n / mean);
}

/** No part is left out, and none gets much more than the others. */
function even(shares: number[], most = 2.5): void {
  expect(Math.min(...shares)).toBeGreaterThan(0);
  expect(Math.max(...shares)).toBeLessThan(most);
}

describe("over an hour, the light is spread over the screen", () => {
  test("logo", () => {
    even(spread((t) => [{ ...logoAt(t), w: emblem.size, h: emblem.size }]));
    expect(logoAt(0).opacity).toBe(0);
    expect(logoAt(emblem.stay - 0.001).opacity).toBeLessThan(0.01);
  });

  test("clock, which never stays more than a minute", () => {
    even(spread((t) => [{ ...clockAt(t), w: clockBox.width, h: clockBox.height }]));
    for (let minutes = 0; minutes < 59; minutes++) {
      const [a, b] = [clockAt(minutes * 60 + 30), clockAt(minutes * 60 + 90)];
      expect(Math.hypot(a.x - b.x, a.y - b.y)).toBeGreaterThan(150);
    }
  });

  test("badge, with a perfect corner now and then", () => {
    even(spread((t) => [{ ...dvdAt(t), w: badge.width, h: badge.height }]));
    const corners = new Set<number>();
    for (let t = 0; t < 3600; t += 0.5) {
      const { corner, x, y } = dvdAt(t);
      if (!corner) continue;
      expect([0, width - badge.width]).toContain(Math.round(corner.x));
      expect([0, height - badge.height]).toContain(Math.round(corner.y));
      if (corner.since === 0) expect([Math.round(x), Math.round(y)]).toEqual([Math.round(corner.x), Math.round(corner.y)]);
      corners.add(Math.floor((t + 40) / cornerEvery));
    }
    expect(corners.size).toBeGreaterThanOrEqual(29);
    expect(corners.size).toBeLessThanOrEqual(32);
  });

  test("picture of the television, which stays whole", () => {
    even(spread((t) => [{ ...televisionAt(t), w: picture.width, h: picture.height }]));
  });

  test("icons, which keep moving without leaving the screen", () => {
    const all = bodies(8);
    let steps = 0;
    even(
      spread(() => {
        for (let i = 0; i < 20; i++, steps++) step(all, 0.05);
        return all.map(({ x, y }) => ({ x, y, w: iconSize, h: iconSize }));
      }),
    );
    expect(steps).toBe(72000);
    for (const { vx, vy } of all) expect(Math.hypot(vx, vy)).toBeCloseTo(70);
  });

  test("stars, far less than a hundredth of the screen at a time", () => {
    for (let t = 0; t < 3600; t += 7) {
      const area = starsAt(t).reduce((sum, { size, light }) => sum + size * size * light, 0);
      expect(area / (width * height)).toBeLessThan(0.001);
    }
  });
});
