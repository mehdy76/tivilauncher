import type { Models } from "./backend";

/** What the settings mean by an empty name; the same as in Go. */
export const defaults = { ollama: "ministral-3:3b", claude: "claude-haiku-5-5", groq: "openai/gpt-oss-120b" };

/** For Ollama, a name without a tag means the one tagged "latest". */
const full = (name: string): string => (/:[^/]*$/.test(name) ? name : `${name}:latest`).toLowerCase();

const same = (a: string, b: string): boolean => full(a) === full(b);

export interface ModelChoice {
  id: string;
  /** To download, 0 when it is there or when that is unknown. */
  gb: number;
}

/** The models to propose: the advised ones, then the others that are there. */
export function ollamaChoices({ ollama, downloaded }: Models): ModelChoice[] {
  const has = (id: string) => !downloaded || downloaded.some((name) => same(name, id));
  const others = (downloaded ?? []).filter((name) => !ollama.some(({ id }) => same(id, name)));
  return [...ollama.map(({ id, gb }) => ({ id, gb: has(id) ? 0 : gb })), ...others.map((id) => ({ id, gb: 0 }))];
}

/** The one of the list that a name means, "" if none. */
export const chosen = (choices: ModelChoice[], name: string): string => choices.find(({ id }) => same(id, name))?.id ?? "";

/** Whether a model is known not to be there. */
export const absent = ({ downloaded }: Models, name: string): boolean =>
  downloaded !== null && !downloaded.some((other) => same(other, name));
