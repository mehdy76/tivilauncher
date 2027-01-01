import { describe, expect, test } from "vitest";
import fr from "../i18n/fr";
import en from "../i18n/en";
import type { Snapshot } from "../types";
import {
  answerSize, assistantLanguages, buildAssistant, freshPage, isNewExchange, moveAssistant, playChoice,
  type AssistantSnapshot, type Choice,
} from "./assistant";

const snapshot = (assistant: Partial<AssistantSnapshot> = {}, language = "fr", more: Partial<Snapshot> = {}) =>
  ({
    ui: { language },
    apps: [],
    settings: {},
    twitch: { items: null, player: { channel: "", status: "idle", reason: "" } },
    news: { articles: null },
    weather: { place: null },
    games: { best: {} },
    tesla: { domain: "", client: false, secret: false, key: false, signing: false, signedIn: false, problem: "", cars: [], chosen: 0, car: null, asleep: false, busy: "" },
    qbittorrent: { url: "", status: "", torrents: [] },
    youtube: { items: { recent: null } },
    jellyfin: { items: { resume: null } },
    assistant: { turns: [], busy: false, code: "", engine: "ollama", model: "ministral-3:3b", ...assistant },
    ...more,
  }) as unknown as Snapshot;

const turns = [1, 2, 3].map((n) => ({ question: `q${n}`, answer: `a${n}`, truncated: false }));

describe("assistant screen", () => {
  test("proposes questions before the first one", () => {
    const view = buildAssistant(snapshot(), 0, fr);
    expect(view.empty?.examples).toHaveLength(3);
    expect(view.hints.map(({ button }) => button)).toEqual([fr.ok, fr.back]);
    expect(view.notice).toContain("ministral-3:3b");
  });

  test("shows one exchange at a time, the latest first", () => {
    const latest = buildAssistant(snapshot({ turns }), 0, fr);
    expect(latest).toMatchObject({ question: "q3", position: "3 sur 3", older: true, newer: false });
    const oldest = buildAssistant(snapshot({ turns }), 9, fr);
    expect(oldest).toMatchObject({ question: "q1", position: "1 sur 3", older: false, newer: true });
  });

  test("moves between exchanges without leaving them", () => {
    expect(moveAssistant(0, "up", 3)).toBe(1);
    expect(moveAssistant(2, "up", 3)).toBe(2);
    expect(moveAssistant(0, "down", 3)).toBe(0);
    expect(moveAssistant(0, "up", 0)).toBe(0);
  });

  test("waits, then hides OK while answering", () => {
    const view = buildAssistant(snapshot({ turns: [{ question: "q", answer: "", truncated: false }], busy: true }), 0, fr);
    expect(view.thinking).not.toBe("");
    expect(view.hints.map(({ button }) => button)).toEqual([fr.back]);
  });

  test("words every code, with what to do", () => {
    const codes = Object.keys(assistantLanguages.fr!.problems) as AssistantSnapshot["code"][];
    for (const [language, t] of [["fr", fr], ["en", en]] as const) {
      for (const code of codes) {
        for (const engine of ["ollama", "claude", "groq"]) {
          const view = buildAssistant(snapshot({ turns, code, engine }, language), 0, t);
          expect(view.problem?.title).toBeTruthy();
          expect(view.problem?.text).toBeTruthy();
        }
      }
    }
    expect(buildAssistant(snapshot({ turns, code: "model_missing" }), 0, fr).problem?.text).toContain("ministral-3:3b");
  });

  test("says who answers", () => {
    const groq = { turns, engine: "groq", model: "openai/gpt-oss-120b" };
    expect(buildAssistant(snapshot(groq), 0, fr).notice).toContain("Groq, par Internet");
    const helped = snapshot({ ...groq, standIn: "ministral-3:3b" });
    expect(buildAssistant(helped, 0, fr).notice).toContain("ministral-3:3b (Ollama)");
    expect(buildAssistant(helped, 1, fr).notice).not.toContain("ministral");
    expect(buildAssistant(snapshot({ ...groq, code: "key_missing" }), 0, fr).problem?.title).toContain("Groq");
  });

  test("keeps the problem with the question it is about", () => {
    expect(buildAssistant(snapshot({ turns, code: "timeout" }), 1, fr).problem).toBeUndefined();
  });

  test("shrinks a long answer for it to fit", () => {
    expect(answerSize("Canberra.")).toBe(64);
    expect(answerSize("mot ".repeat(300))).toBe(36);
    expect(answerSize("• une ligne\n".repeat(20))).toBeLessThan(36);
  });
});

const choice = (source: Choice["source"], more: Partial<Choice> = {}): Choice =>
  ({ source, id: "x", title: `On ${source}`, by: "", year: 0, seconds: 0, live: false, image: "", ...more });
const choices = [
  choice("jellyfin", { year: 2021, seconds: 9300 }),
  choice("youtube", { by: "Squeezie", seconds: 605 }),
  choice("twitch", { by: "Chess", live: true }),
];
const youtube = (status: string, reason = "") =>
  ({ apps: [{ id: "yt", name: "YouTube", source: "youtube", view: "", status, reason }] }) as unknown as Partial<Snapshot>;
const player = (status: string, reason = "") =>
  ({ twitch: { items: null, player: { channel: "zerator", status, reason } } }) as unknown as Partial<Snapshot>;

describe("choices of the assistant", () => {
  test("shows them with the latest exchange only, once answered, until dismissed", () => {
    const view = buildAssistant(snapshot({ turns, choices }), 0, fr);
    expect(view.grid?.tiles).toHaveLength(3);
    expect(view).toMatchObject({ question: "q3", answer: "a3", position: "" });
    expect(buildAssistant(snapshot({ turns, choices, busy: true }), 0, fr).grid).toBeUndefined();
    expect(buildAssistant(snapshot({ turns, choices }), 1, fr).grid).toBeUndefined();
    const dismissed = buildAssistant(snapshot({ turns, choices }), 0, fr, { ...freshPage(), dismissed: true });
    expect(dismissed.grid).toBeUndefined();
    expect(dismissed.hints.map(({ button }) => button)).toEqual([fr.ok, fr.back]);
    expect(dismissed.position).toBe("3 sur 3");
  });

  test("names the source on every tile, with the usual wording", () => {
    const view = buildAssistant(snapshot({ turns, choices }), 0, fr);
    expect(view.grid?.tiles.map(({ tile }) => tile.details)).toEqual([
      "Jellyfin · 2021 · 2:35:00",
      "YouTube · 10:05 · Squeezie",
      "Twitch · En direct · Chess",
    ]);
    expect(new Set(view.grid?.tiles.map(({ tile }) => tile.id)).size).toBe(3);
    const unknown = buildAssistant(snapshot({ turns, choices: [choice("youtube")] }), 0, fr);
    expect(unknown.grid?.tiles[0]?.tile.details).toBe("YouTube");
  });

  test("says what OK and Back do, and focuses the picked one", () => {
    const view = buildAssistant(snapshot({ turns, choices }), 0, fr, { ...freshPage(), picked: 2 });
    expect(view.grid?.focused).toBe(2);
    expect(view.hints.map(({ label }) => label)).toEqual(["Regarder", "Autre demande"]);
    expect(buildAssistant(snapshot({ turns, choices }, "en"), 0, en).hints.map(({ label }) => label)).toEqual(["Watch", "New request"]);
  });

  test("plays each one with its own service", async () => {
    const played: string[] = [];
    const backend = {
      playItem: async (id: string) => void played.push(`item ${id}`),
      playVideo: async (id: string) => void played.push(`video ${id}`),
      twitch: { play: async (kind: string, id: string) => void played.push(`${kind} ${id}`) },
    } as unknown as Parameters<typeof playChoice>[0];
    for (const one of choices) await playChoice(backend, one);
    expect(played).toEqual(["item x", "video x", "channel x"]);
  });

  test("starts over with a new exchange, even when the oldest one is dropped", () => {
    const state = (more: Partial<AssistantSnapshot>) => snapshot({ turns, ...more }).assistant;
    expect(isNewExchange(state({}), state({ choices }))).toBe(false);
    expect(isNewExchange(state({}), state({ busy: true }))).toBe(true);
    expect(isNewExchange(state({}), state({ turns: [...turns.slice(1), { question: "q4", answer: "", truncated: false }] }))).toBe(true);
  });

  test("waits for what starts", () => {
    const app = buildAssistant(snapshot({ turns, choices }, "fr", youtube("starting")), 0, fr);
    expect(app.panel).toMatchObject({ title: "YouTube", busy: true, action: { button: fr.back, label: fr.cancel } });
    const stream = buildAssistant(snapshot({ turns }, "fr", player("starting")), 0, fr);
    expect(stream.panel).toMatchObject({ title: "zerator", busy: true });
    expect(buildAssistant(snapshot({ turns }), 0, fr).panel).toBeUndefined();
  });

  test("says why what it started did not open", () => {
    const failed = youtube("error", "timeout");
    const launched = buildAssistant(snapshot({ turns, launched: "youtube" }, "fr", failed), 0, fr);
    expect(launched.note).toBe(fr.errors.timeout("YouTube"));
    expect(buildAssistant(snapshot({ turns, launched: "yt" }, "fr", failed), 0, fr).note).toBe(launched.note);
    const picked = buildAssistant(snapshot({ turns, choices }, "fr", failed), 0, fr, { ...freshPage(), chosen: "youtube" });
    expect(picked.note).toBe(launched.note);
    const stream = buildAssistant(snapshot({ turns, launched: "twitch" }, "fr", player("error")), 0, fr);
    expect(stream.note).toBe(fr.errors["launch-failed"]("Twitch"));
    // A failure that has nothing to do with this exchange.
    expect(buildAssistant(snapshot({ turns }, "fr", failed), 0, fr).note).toBe("");
  });

  test("keeps the choices when the answer fails", () => {
    const view = buildAssistant(snapshot({ turns, choices, code: "timeout" }), 0, fr);
    expect(view.grid).toBeDefined();
    expect(view.problem).toBeUndefined();
    expect(view.note).toBe("La réponse a trop tardé");
  });
});
