import { expect, test } from "vitest";
import type { Models } from "./backend";
import { absent, chosen, ollamaChoices } from "./models";

const models: Models = {
  ollama: [{ id: "qwen3.5:4b", gb: 3.3 }, { id: "ministral-3:3b", gb: 3 }],
  claude: [],
  groq: [],
  downloaded: ["ministral-3:3b", "llama3.2:latest"],
  code: "",
};

test("advised models first, then the others that are there", () => {
  const choices = ollamaChoices(models);
  expect(choices).toEqual([
    { id: "qwen3.5:4b", gb: 3.3 },
    { id: "ministral-3:3b", gb: 0 },
    { id: "llama3.2:latest", gb: 0 },
  ]);
  expect(chosen(choices, "llama3.2")).toBe("llama3.2:latest");
  expect(chosen(choices, "mistral")).toBe("");
});

test("a model is only absent when Ollama says so", () => {
  expect(absent(models, "qwen3.5:4b")).toBe(true);
  expect(absent(models, "llama3.2")).toBe(false);
  expect(absent({ ...models, downloaded: null }, "qwen3.5:4b")).toBe(false);
  expect(ollamaChoices({ ...models, downloaded: null }).map(({ gb }) => gb)).toEqual([0, 0]);
});
