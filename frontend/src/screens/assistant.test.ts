import { describe, expect, test } from "vitest";
import fr from "../i18n/fr";
import en from "../i18n/en";
import type { Snapshot } from "../types";
import { answerSize, assistantLanguages, buildAssistant, moveAssistant, type AssistantSnapshot } from "./assistant";

const snapshot = (assistant: Partial<AssistantSnapshot> = {}, language = "fr") =>
  ({
    ui: { language },
    apps: [],
    assistant: { turns: [], busy: false, code: "", engine: "ollama", model: "ministral-3:3b", ...assistant },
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
        for (const engine of ["ollama", "claude"]) {
          const view = buildAssistant(snapshot({ turns, code, engine }, language), 0, t);
          expect(view.problem?.title).toBeTruthy();
          expect(view.problem?.text).toBeTruthy();
        }
      }
    }
    expect(buildAssistant(snapshot({ turns, code: "model_missing" }), 0, fr).problem?.text).toContain("ollama pull ministral-3:3b");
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
