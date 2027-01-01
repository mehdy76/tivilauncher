import { describe, expect, test } from "vitest";
import { languages } from "./i18n";
import fr from "./i18n/fr";
import {
  actionsOf, buildAnswerCard, buildSwitcher, cardsOf, cardStep, firstFocus, freshCard, iconOf, listedOverPage, paginate, readingTime, towards,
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
    expect(firstFocus(stage(), false)).toBe(1);
    expect(firstFocus(stage({ open: [app("a", "main")] }), false)).toBe(1); // the home screen
    expect(firstFocus(stage({ open: [app("a", "corner"), app("b", "paused")] }), false)).toBe(0);
  });

  test.each(Object.entries(languages))("%s words every card", (_, t) => {
    const view = buildSwitcher(stage(), focus, t);
    expect(view.cards.map(({ sign }) => sign)).toEqual(["sound", "corner", "paused", ""]);
    expect(view.cards[0]!.state).toBe(t.multitask.withSound(t.multitask.main));
    expect(view.cards.at(-1)).toMatchObject({ id: "", state: t.multitask.other });
    expect(view.ok.label).toBe(t.multitask.swap);
    expect(view.actions.every(({ label }) => label)).toBe(true);
  });

  test("a video shows how much of it was seen", () => {
    const view = buildSwitcher(stage({ open: [{ ...app("v", "corner"), progress: 0.4 }, app("a", "paused")] }), focus, fr);
    expect(view.cards.map(({ progress }) => progress)).toEqual([0.4, 0, 0]);
  });

  test("music has a card of its own, without a window", () => {
    const music: OpenApp = { ...app("airplay", "behind", true), name: "AirPlay", music: { title: "Song", cover: "/cover" } };
    const all = stage({ open: [app("a", "main", true), music] });
    const view = buildSwitcher(all, focus, fr);
    expect(view.cards[1]).toMatchObject({ name: "Song", badge: "AirPlay", cover: "/cover", pictures: [], sign: "sound", state: fr.multitask.withSound(fr.multitask.background) });
    expect(view.help).toBe(fr.multitask.help.instead("Song", "A"));
    expect(view.actions.map(({ action }) => action)).toEqual(["reduce", "close"]);
    const untitled = { ...music, mode: "paused" as const, heard: false, music: { title: "", cover: "" } };
    expect(buildSwitcher(stage({ open: [untitled] }), { ...focus, card: 0 }, fr)).toMatchObject({ cards: [{ name: "AirPlay", badge: "", sign: "paused" }, {}], actions: [{ action: "close" }] });
    expect(buildTileMenu("AirPlay", 3, 0, fr, music).items.map(({ action }) => action)).not.toContain("corner");
  });

  test("offers what each one can do", () => {
    const all = stage();
    const cards = cardsOf(all, false);
    expect(actionsOf(cards[0], all)).toEqual(["corner", "reduce", "close"]);
    expect(actionsOf(cards[1], all)).toEqual(["full", "move", "reduce", "close"]);
    const waiting = stage({ open: [app("b", "paused")] });
    expect(actionsOf(cardsOf(waiting, false)[0], waiting)).toEqual(["corner", "close"]);
    expect(actionsOf(undefined, all)).toEqual([]);
    const alone = stage({ open: [app("b", "corner", true)] });
    expect(actionsOf(cardsOf(alone, false)[0], alone)).toEqual(["move", "reduce", "close"]);
    expect(buildSwitcher(alone, { ...focus, card: 0 }, fr).ok.label).toBe(fr.multitask.full);
  });

  test.each(Object.entries(languages))("%s says what OK does, on a card and on each action", (_, t) => {
    const { help, actions } = t.multitask;
    const at = (card: number, action?: number) => buildSwitcher(stage(), { ...focus, card, action }, t);
    expect([0, 1, 2, 3].map((card) => at(card).help)).toEqual([help.return("A"), help.swap("B", "A"), help.instead("C", "A"), help.home]);
    const view = at(1, 0);
    expect(view.ok.label).toBe(actions.full); // and not what OK does on the card
    expect(view.help).toBe(help.alone("B", "A"));
    expect(actionsOf(cardsOf(stage(), false)[1], stage()).map((_, i) => at(1, i).help)).toEqual([help.alone("B", "A"), help.move(), help.reduce("B"), help.close("B")]);
  });

  test("a very long name does not hide what OK does", () => {
    const long = { ...app("v", "main", true), name: "Un très long titre de film qui ne tient pas sur la ligne" };
    expect(buildSwitcher(stage({ open: [long, app("b", "corner")] }), focus, fr).help).toBe("B passe en grand, Un très long titre de fil… prend sa place dans le coin.");
  });

  test.each(Object.entries(languages))("%s says that nothing is open", (_, t) => {
    const view = buildSwitcher(stage({ open: [] }), { ...focus, card: 0 }, t);
    expect(view).toMatchObject({ empty: t.multitask.nothing, cards: [], actions: [], ok: { button: t.ok, label: t.multitask.backHome } });
    expect(buildSwitcher(stage(), focus, t).empty).toBe("");
  });

  test("goes over the home screen without a main application", () => {
    expect(listedOverPage(stage({ open: [] }))).toBe(true);
    expect(listedOverPage(stage({ open: [app("b", "corner"), app("c", "paused")] }))).toBe(true);
    expect(listedOverPage(stage())).toBe(false);
    expect(listedOverPage(stage({ layer: "", open: [] }))).toBe(false);
    const behind = (open: OpenApp[]) => buildView(snapshot({ stage: { layer: "switcher", open } }), 0, new Date(), fr).over;
    expect([behind([]), behind([app("a", "main", true)])]).toEqual([false, true]);
  });

  describe("with several streams", () => {
    const streams = ["x", "y", "z"].map((login) => ({ login, name: login.toUpperCase() }));
    const twitch = (mode: OpenApp["mode"]) => ({ ...app("t", mode, mode === "main"), streams });
    const text = fr.multitask;

    test("each one has its card, and OK goes from one to the other", () => {
      const all = stage({ open: [twitch("main"), app("b", "paused")] });
      const view = buildSwitcher(all, { ...focus, card: 1 }, fr);
      expect(view.cards.map(({ id }) => id)).toEqual(["t:x", "t:y", "t:z", "b", ""]);
      expect(view.cards.slice(0, 2)).toMatchObject([
        { name: "X", badge: "T", sign: "sound", state: text.withSound(text.main) },
        { name: "Y", badge: "T", sign: "mute", state: text.behind },
      ]);
      expect(firstFocus(all, false)).toBe(1);
      expect(view.ok.label).toBe(text.full);
      expect(view.help).toBe(text.help.behind("Y", "X"));
      expect(buildSwitcher(all, { ...focus, card: 1, action: 3 }, fr)).toMatchObject({ ok: { label: text.closeStream }, help: text.help.close("Y") });
      expect(view.actions.map(({ label }) => label)).toEqual([text.actions.together, text.actions.manage, text.actions.corner, text.closeStream]);
    });

    test("behind another application, they are paused with it", () => {
      const { cards } = buildSwitcher(stage({ open: [app("a", "main", true), twitch("paused")] }), focus, fr);
      expect(cards.slice(1, 4).map(({ state }) => state)).toEqual([text.paused, text.paused, text.paused]);
    });

    test("all of them come back on the screen from any card, but one alone has nothing to share", () => {
      for (const mode of ["main", "corner", "paused"] as const) {
        const all = stage({ open: [twitch(mode)] });
        for (const grouped of [false, true]) for (const card of cardsOf(all, grouped)) expect(actionsOf(card, all)).toContain("together");
      }
      const alone = stage({ open: [{ ...twitch("main"), streams: [{ login: "x", name: "X" }] }] });
      expect(actionsOf(cardsOf(alone, false)[0], alone)).not.toContain("together");
    });

    test("one card has them all, with a list to choose from", () => {
      const all = stage({ open: [twitch("main"), app("b", "paused")] });
      expect(firstFocus(all, true)).toBe(1);
      const view = buildSwitcher(all, { ...focus, card: 0, action: 0, stream: 2 }, fr, true);
      expect(view.cards[0]).toMatchObject({ id: "t", name: "T", badge: "", state: text.streams(3), pictures: ["t:x", "t:y", "t:z"] });
      expect(view.actions.map(({ action }) => action)).toEqual(["choose", "together", "corner", "reduce", "close"]);
      expect(view.streams.map(({ focused }) => focused)).toEqual([false, false, true]);
      expect(view.ok.label).toBe(text.full);
      expect(buildSwitcher(all, { ...focus, card: 0 }, fr, true).streams).toEqual([]);
    });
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
    ui: { language: "fr" }, online: true, bridge: true, tesla: { signedIn: false, car: null }, weather: { place: null, forecast: null },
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
    expect(iconOf(app("a", "behind", true), "", fr).state).toBe("playing");
    expect(buildSwitcher(stage({ open: [app("a", "behind", true)] }), focus, fr).cards[0]!.state).toBe(fr.multitask.withSound(fr.multitask.background));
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
    expect(actions(1, app("b", "corner"))).toEqual(["reduce", "close"]);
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
