import type { Messages } from "../i18n";
import { pick } from "../registry";
import type { Hint, ScreenView, Snapshot } from "../types";
import en from "./assistant.en";
import fr, { type AssistantTexts } from "./assistant.fr";

/** Mirrors assistant.Code; "" when nothing went wrong. */
export type AssistantCode =
  | ""
  | "ready"
  | "not_installed"
  | "not_running"
  | "model_missing"
  | "key_missing"
  | "key_refused"
  | "rate_limited"
  | "quota"
  | "offline"
  | "timeout"
  | "refused"
  | "failed";

/** Mirrors assistant.Exchange. */
export interface Exchange {
  question: string;
  answer: string;
  truncated: boolean;
}

/** Mirrors assistant.State. */
export interface AssistantSnapshot {
  /** The oldest first. */
  turns: Exchange[];
  /** The last one is being answered. */
  busy: boolean;
  /** Why the last question got no complete answer. */
  code: AssistantCode;
  engine: string;
  model?: string;
}

export interface AssistantView extends ScreenView {
  /** "" before the first question. */
  question: string;
  answer: string;
  /** Of the answer, in 1080p pixels: the longer, the smaller. */
  size: number;
  /** Said while no word of the answer came. */
  thinking: string;
  problem?: { title: string; text: string };
  /** "2 sur 5", "" with less than two exchanges. */
  position: string;
  older: boolean;
  newer: boolean;
  empty?: { title: string; text: string; examples: string[] };
  notice: string;
  hints: Hint[];
}

export const assistantLanguages: Record<string, AssistantTexts> = { fr, en };

/** The room of an answer, and the sizes it may take. */
const width = 1728;
const height = 620;
const sizes = [64, 48, 36, 30];

/** The largest size at which a text fits, from the usual width of a letter. */
export function answerSize(text: string, room = height): number {
  const fits = (size: number) => {
    const perLine = Math.floor(width / (size * 0.5));
    const lines = text.split("\n").reduce((sum, line) => sum + Math.max(1, Math.ceil(line.length / perLine)), 0);
    return lines * size * 1.3 <= room;
  };
  return sizes.find(fits) ?? sizes.at(-1)!;
}

/** Up goes to older exchanges, down to newer ones. 0 is the latest. */
export function moveAssistant(back: number, direction: "up" | "down", count: number): number {
  return Math.min(Math.max(0, back + (direction === "up" ? 1 : -1)), Math.max(0, count - 1));
}

/** focused is how many exchanges before the latest one the screen shows. */
export function buildAssistant({ assistant, apps, ui }: Snapshot, focused: number, t: Messages): AssistantView {
  const text = pick("language", assistantLanguages, ui.language, "fr");
  const app = apps.find(({ view }) => view === "assistant");
  const { turns, busy, code, engine } = assistant;
  const claude = engine === "claude";
  const model = assistant.model || (claude ? "claude-haiku-5-5" : "ministral-3:3b");
  const back = Math.min(Math.max(0, focused), Math.max(0, turns.length - 1));
  const index = turns.length - 1 - back;
  const turn = turns[index];
  const latest = back === 0;
  const hints = [{ button: t.back, label: t.home }];
  const view: AssistantView = {
    title: app?.name ?? text.title,
    hue: app?.hue ?? 165,
    note: "",
    question: turn?.question ?? "",
    answer: turn?.answer ?? "",
    size: 0,
    thinking: turn && latest && busy && !turn.answer ? text.thinking : "",
    position: turns.length > 1 ? text.position(index + 1, turns.length) : "",
    older: index > 0,
    newer: back > 0,
    notice: `${text.notice} ${claude ? text.claude : text.local(model)}`,
    hints: busy ? hints : [{ button: t.ok, label: text.ask }, ...hints],
  };
  if (!turn) view.empty = { title: text.empty, text: text.emptyText, examples: text.examples };
  if (turn && latest && !busy && code && code !== "ready") {
    const problem = text.problems[code] ?? text.problems.failed;
    view.problem = problem(model, claude);
  }
  // A problem takes room under what came of the answer.
  view.size = answerSize(view.answer, view.problem ? height - 180 : height);
  return view;
}
