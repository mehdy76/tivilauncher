import { expect, test } from "vitest";
import { messagesFor } from "./i18n";
import { buildNoise, buildNoiseNotice, levelAt } from "./noise";
import { silence } from "./noise.dev";
import type { NoiseSnapshot, Snapshot } from "./types";

const t = messagesFor("fr");
const snapshot = (noise: Partial<NoiseSnapshot>) => ({ ui: { language: "fr" }, menu: { open: false }, noise: { ...silence(), ...noise } }) as unknown as Snapshot;

test("the picture only shows with the sound", () => {
  expect(buildNoise(snapshot({}))).toBeUndefined();
  expect(buildNoise(snapshot({ status: "making" }))).toBeUndefined();
  expect(buildNoise(snapshot({ status: "playing", word: "MEUH" }))).toMatchObject({ word: "MEUH", levels: [] });
});

test("the wait and the failures are told", () => {
  expect(buildNoiseNotice(snapshot({}), t)).toBeUndefined();
  expect(buildNoiseNotice(snapshot({ status: "playing" }), t)).toBeUndefined();
  expect(buildNoiseNotice(snapshot({ status: "making", asked: "bruit de vache" }), t)).toMatchObject({ title: t.noise.making, text: "bruit de vache", busy: true });
  expect(buildNoiseNotice(snapshot({ status: "failed", code: "key_missing" }), t)!.title).toContain("Groq");
  expect(buildNoiseNotice(snapshot({ status: "failed", code: "none" }), t)!.title).toBe(t.noise.none);
  expect(buildNoiseNotice(snapshot({ status: "failed", code: "?" }), t)!.title).toBeTruthy();
});

test("the level glides between two steps, and ends in silence", () => {
  expect(levelAt([0, 1, 0.5], 25)).toBeCloseTo(0.5);
  expect(levelAt([0, 1, 0.5], 50)).toBe(1);
  expect(levelAt([0, 1, 0.5], 5000)).toBe(0);
});
