import { describe, expect, test } from "vitest";
import { languages } from "./i18n";
import fr from "./i18n/fr";
import {
  actionsOf, buildAnswerCard, buildSwitcher, cardStep, firstFocus, freshCard, iconOf, paginate, readingTime, towards,
} from "./multitask";
import type { Exchange } from "./screens/assistant";
import type { OpenApp, Snapshot, Stage } from "./types";
import { buildTileMenu, buildView } from "./view";

const app = (id: string, mode: OpenApp["mode"], heard = false): OpenApp => ({ id, app: id, name: id.toUpperCase(), icon: "", image: "", hue: 0, mode, heard });
const stage = (more: Partial<Stage> = {}): Stage => ({
  layer: "switcher", open: [app("a", "main", true), app("b", "corner"), app("c", "paused")], place: "bottom-right", pending: null, undo: null, ...more,
});
const focus = { card: 1, action: undefined, moving: undefined };

describe("open applications", () => {
  test("the focus starts on the previous one", () => {
    expect(firstFocus(stage())).toBe(1);
    expect(firstFocus(stage({ open: [app("a", "main")] }))).toBe(1); // the home screen
    expect(firstFocus(stage({ open: [app("a", "corner"), app("b", "paused")] }))).toBe(0);
  });

  test.each(Object.entries(languages))("%s words every card", (_, t) => {
    const view = buildSwitcher(stage(), focus, t);
    expect(view.cards.map(({ sign }) => sign)).toEqual(["sound", "corner", "paused", ""]);
    expect(view.cards[0]!.state).toBe(t.multitask.withSound(t.multitask.main));
    expect(view.cards.at(-1)).toMatchObject({ id: "", state: t.multitask.other });
    expect(view.ok.label).toBe(t.multitask.swap);
    expect(view.actions.every(({ label }) => label)).toBe(true);
  });

  test("offers what each one can do", () => {
    const all = stage();
    expect(actionsOf(all.open[0], all)).toEqual(["corner", "close"]);
    expect(actionsOf(all.open[1], all)).toEqual(["full", "move", "close"]);
    expect(actionsOf(undefined, all)).toEqual([]);
    const alone = stage({ open: [app("b", "corner", true)] });
    expect(actionsOf(alone.open[0], alone)).toEqual(["move", "close"]);
    expect(buildSwitcher(alone, { ...focus, card: 0 }, fr).ok.label).toBe(fr.multitask.full);
  });

  test("keeps the focus on the screen", () => {
    const many = stage({ open: ["a", "b", "c", "d", "e"].map((id) => app(id, "paused")) });
    expect([0, 3, 4, 5, 9].map((card) => buildSwitcher(many, { ...focus, card }, fr).first)).toEqual([0, 0, 1, 2, 2]);
  });

  test("moves between corners", () => {
    expect(towards("bottom-right", "up")).toBe("top-right");
    expect(towards("top-right", "left")).toBe("top-left");
    expect(towards("top-left", "left")).toBe("top-left");
    expect(towards("top-left", "down")).toBe("bottom-left");
  });
});

const turn = (answer: string): Exchange => ({ question: "q", answer, truncated: false });
const snapshot = (more: { stage?: Partial<Stage>; assistant?: Partial<Snapshot["assistant"]>; apps?: unknown[] } = {}): Snapshot =>
  ({
    ui: { language: "fr" }, online: true, bridge: true, weather: { place: null, forecast: null },
    apps: more.apps ?? [],
    twitch: { status: "ready", items: null, player: { channel: "", status: "idle", reason: "" } },
    stage: stage({ layer: "card", ...more.stage }),
    assistant: { turns: [turn("Canberra.")], busy: false, code: "", engine: "ollama", model: "m", choices: [], launched: "", standIn: "", ...more.assistant },
  }) as unknown as Snapshot;

describe("home screen", () => {
  const tile = { id: "b", name: "B", icon: "", image: "", hue: 0, view: "", source: "", status: "running", reason: "" };
  const view = (more: Partial<Stage>) => buildView(snapshot({ stage: more, apps: [tile] }), 0, new Date(), fr);

  test("the icon replaces the words", () => {
    expect(view({ layer: "home" }).cards[0]).toMatchObject({ message: "", badge: "", open: { state: "corner", label: fr.multitask.corner } });
    expect(view({ layer: "", open: [] }).cards[0]).toMatchObject({ message: fr.paused, badge: fr.paused });
    expect(iconOf(app("a", "main"), "home", fr).state).toBe("playing");
    expect(iconOf(app("a", "main"), "", fr).state).toBe("paused");
  });

  test("the names leave room for what plays", () => {
    const place = (more: Partial<Stage>) => { const { over, place, aside } = view(more); return [over, place, aside]; };
    expect(place({ layer: "", open: [] })).toEqual([false, "", ""]);
    expect(place({ layer: "home", open: [] })).toEqual([true, "low", ""]);
    expect(place({ layer: "home" })).toEqual([true, "raised", ""]);
    expect(place({ layer: "", place: "top-right" })).toEqual([false, "low", "right"]);
  });

  test("an open application has more options, even alone", () => {
    const actions = (count: number, open?: OpenApp) => buildTileMenu("B", count, 0, fr, open).items.map(({ action }) => action);
    expect(actions(2, app("b", "paused"))).toEqual(["corner", "close", "move", "hide"]);
    expect(actions(1, app("b", "corner"))).toEqual(["close"]);
    expect(actions(1)).toEqual([]);
  });
});

describe("card of the assistant", () => {
  const asked = { ...freshCard(), question: "q", fresh: true };
  const step = (more: Parameters<typeof snapshot>[0], memory = asked) => cardStep(snapshot(more), memory, fr);

  test("shows one thing at a time", () => {
    expect(step({}, freshCard())).toBe("");
    expect(step({}, { ...asked, fresh: false })).toBe("thinking");
    expect(step({ assistant: { busy: true, turns: [turn("")] } })).toBe("thinking");
    expect(step({})).toBe("answer");
    expect(step({ assistant: { code: "offline" } })).toBe("problem");
    expect(step({ assistant: { choices: [{}] as Snapshot["assistant"]["choices"] } })).toBe("choices");
    expect(step({}, { ...asked, chosen: "youtube" })).toBe("starting");
    expect(step({ stage: { undo: { name: "B", id: 4 } } })).toBe("undo");
    expect(step({ stage: { undo: { name: "B", id: 4 } } }, { ...asked, seen: 4 })).toBe("answer");
    expect(step({ stage: { undo: { name: "B", id: 4 }, pending: { action: "open", name: "C", ms: 3000, id: 1 } } })).toBe("pending");
  });

  test("says what comes next", () => {
    const pending = { action: "open", name: "Jellyfin", ms: 3000, id: 1 } as const;
    expect(buildAnswerCard(snapshot({ stage: { pending } }), freshCard(), fr)).toMatchObject({ title: "Ouverture de Jellyfin dans 3 s", bar: 3000 });
    expect(buildAnswerCard(snapshot(), asked, fr)).toMatchObject({ answer: "Canberra.", leaves: 6000 });
    expect(buildAnswerCard(snapshot(), { ...asked, kept: true }, fr)?.leaves).toBeUndefined();
  });

  test("a long answer is read in pages, without losing a word", () => {
    const text = "Une phrase assez courte. ".repeat(30).trim();
    const pages = paginate(text);
    expect(pages.length).toBeGreaterThan(2);
    expect(pages.every((page) => page.length <= 200 && page.endsWith("."))).toBe(true);
    expect(pages.join(" ")).toBe(text);
    expect(paginate("x".repeat(450)).map(({ length }) => length)).toEqual([200, 200, 50]);
    expect(paginate("")).toEqual([""]);
    expect([readingTime("court"), readingTime("x".repeat(150)), readingTime(text)]).toEqual([6000, 11000, 20000]);
  });
});
