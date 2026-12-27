import { beforeEach, describe, expect, test } from "vitest";
import type { Backend } from "../backend";
import fr from "../i18n/fr";
import en from "../i18n/en";
import type { Snapshot } from "../types";
import { settingsOf } from "./build";
import { SettingsPage } from "./sections.svelte";
import { linesOf, sectionIds, sectionOf } from "./sections";

const choices = { language: { fr: "Français", en: "English" }, theme: ["velvet", "graphite", "glass", "oled"], layout: ["columns", "shelf"], keyboard: ["azerty"] };

const snapshotOf = () =>
  ({
    ui: { language: "fr", theme: "graphite", layout: "columns", keyboard: "azerty" },
    weather: { place: null },
    news: { feeds: null },
    jellyfin: { status: "unconfigured" },
    youtube: { status: "signed-out" },
    twitch: { status: "ready" },
    assistant: { model: "a" },
    phone: { enabled: false },
    settings: { chat: false, streams: "fr", engine: "ollama", models: null, voices: ["estelle"], voice: "estelle", unsaved: false, server: "", apps: [] },
    update: { status: "current", current: "1.0.0", available: "" },
  }) as unknown as Snapshot;

describe("sections", () => {
  const press = { key: "Enter", repeat: false };
  const back = { key: "Escape", repeat: false };
  let calls: string[] = [];
  let snapshot: Snapshot;
  let page: SettingsPage;
  const line = () => page.view.items[page.view.focused]?.id;

  beforeEach(() => {
    calls = [];
    snapshot = snapshotOf();
    const log = (name: string) => (...args: unknown[]) => (calls.push([name, ...args].join(" ")), Promise.resolve());
    const backend = Object.fromEntries(["closeScreen", "setOption", "show", "signOut", "continueUpdate"].map((name) => [name, log(name)]));
    page = new SettingsPage({ backend: backend as unknown as Backend, snapshot: () => snapshot, t: () => fr }, choices as never);
  });

  test("every line is in one of them, and none is empty", () => {
    const all = settingsOf(snapshot, choices as never).map(({ id }) => id);
    const shown = sectionIds.flatMap((id) => linesOf(snapshot, choices as never, id).map((setting) => setting.id));
    expect(shown.toSorted()).toEqual(all.toSorted());
    expect(sectionIds.every((id) => linesOf(snapshot, choices as never, id).length > 0)).toBe(true);
    // One that nobody placed still shows.
    expect(sectionOf("something new")).toBe("system");
    for (const t of [fr, en]) expect(sectionIds.every((id) => t.settings.sections[id])).toBe(true);
  });

  test("are entered and left", () => {
    expect(page.view).toMatchObject({ section: 0, outside: true, focused: -1 });
    page.press(back);
    expect(calls).toEqual(["closeScreen"]);
    page.press(press, "down");
    page.press(press, "right");
    expect(line()).toBe("youtube");
    page.press(press, "down");
    page.press(back);
    expect(page.view).toMatchObject({ section: 1, outside: true });
    // Where it was.
    page.press(press);
    expect(line()).toBe("twitch");
    page.press(press, "left");
    expect(page.view.outside).toBe(true);
    expect(calls).toHaveLength(1);
  });

  test("a value changes with left, right and OK", () => {
    page.press(press);
    page.press(press, "right");
    page.press(press, "left");
    page.press({ ...press, repeat: true }, "right");
    expect(calls).toEqual(["setOption language en", "setOption language en"]);
  });

  test("the themes are chosen among pictures", () => {
    page.press(press);
    page.press(press, "down");
    expect(page.view.items[1]).toMatchObject({ choice: false, value: "Graphite", action: { label: fr.settings.change } });
    page.press(press);
    expect(page.view.themes).toMatchObject({ focused: 1 });
    expect(page.view.themes!.items.map(({ used }) => used)).toEqual([false, true, false, false]);
    page.press(press, "left");
    page.press(press, "down");
    expect(calls).toEqual([]);
    page.press(press);
    expect(calls).toEqual(["setOption theme oled"]);
    page.press(back);
    expect(page.view.themes).toBeUndefined();
    expect(line()).toBe("theme");
  });

  test("signing out asks twice", () => {
    page.point(1, -1);
    page.point(1, 0);
    page.press(press);
    expect(page.view.items[1]!.action!.label).toBe(fr.settings.confirm);
    page.press(back); // only gives up
    expect(line()).toBe("twitch");
    expect(calls).toEqual([]);
    page.press(press);
    page.press(press, "up");
    page.press(press);
    expect(calls).toEqual(["show youtube"]);
    page.press(press, "down");
    page.press(press);
    page.press(press);
    expect(calls.at(-1)).toBe("signOut twitch");
  });

  test("open other screens, and come back to the same line", () => {
    page.point(3, -1);
    page.press(press);
    page.press(press);
    expect(calls).toEqual(["show apps"]);
    expect(line()).toBe("apps");
    page.reset();
    expect(page.view).toMatchObject({ section: 0, outside: true });
  });
});
