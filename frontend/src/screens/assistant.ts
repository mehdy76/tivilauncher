import type { Backend } from "../backend";
import type { Messages } from "../i18n";
import { pick } from "../registry";
import type { Hint, Panel, ScreenView, Snapshot, Tile } from "../types";
import en from "./assistant.en";
import fr, { type AssistantTexts } from "./assistant.fr";
import { buildTwitch, join, startingPanel, videoTile } from "./build";
import { suggestions } from "./suggestions";
import { buildGrid, type GridView } from "./twitch/view";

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

/** Mirrors assistant.Choice. */
export interface Choice {
  source: "jellyfin" | "youtube" | "twitch";
  id: string;
  title: string;
  /** Channel of the video or game of the stream, possibly empty. */
  by: string;
  /** 0 when unknown. */
  year: number;
  /** 0 when unknown or live. */
  seconds: number;
  live: boolean;
  image: string;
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
  model: string;
  /** What the latest exchange hesitates between, up to 6. */
  choices: Choice[];
  /** What the assistant itself started for the latest exchange: a source or an application, else "". */
  launched: string;
  /** The model of Ollama that answered the latest question because Groq could not, else "". */
  standIn: string;
}

/** What to call an engine over the Internet, "" for the one of the PC. */
export const cloudName = (engine: string): string => ({ claude: "Claude", groq: "Groq" })[engine] ?? "";

const defaultModels: Record<string, string> = { claude: "claude-haiku-5-5", groq: "openai/gpt-oss-120b" };

/** What the page remembers about the latest exchange. */
export interface AssistantPage {
  /** The choice that has the focus. */
  picked: number;
  /** The choices were put aside, to ask something else. */
  dismissed: boolean;
  /** The source of the choice that was started, else "". */
  chosen: string;
}

export const freshPage = (): AssistantPage => ({ picked: 0, dismissed: false, chosen: "" });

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
  /** The choices, under a shortened answer. */
  grid?: GridView;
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

/** The list of exchanges is bounded, so its length alone does not tell. */
export function isNewExchange(before: AssistantSnapshot, after: AssistantSnapshot): boolean {
  if (after.busy && !before.busy) return true;
  return after.turns.length > before.turns.length || after.turns.at(-1)?.question !== before.turns.at(-1)?.question;
}

export function playChoice(backend: Pick<Backend, "playItem" | "playVideo" | "twitch">, { source, id }: Choice): Promise<void> {
  if (source === "jellyfin") return backend.playItem(id);
  if (source === "youtube") return backend.playVideo(id);
  return backend.twitch.play("channel", id);
}

export const sources: Record<Choice["source"], string> = { jellyfin: "Jellyfin", youtube: "YouTube", twitch: "Twitch" };

export function choiceTile({ source, id, title, by, year, seconds, live, image }: Choice, t: Messages): Tile {
  const video = videoTile({ id, title, channel: by, image, seconds, live, published: "" }, t);
  // Results of every service are mixed: the source comes first, to survive a cut.
  const details = join(sources[source], year ? String(year) : "", video.details);
  // Two services may use the same id.
  return { ...video, id: `${source}:${id}`, details };
}

export function startingOf(snapshot: Snapshot, t: Messages): Panel | undefined {
  if (snapshot.twitch.player.status === "starting") return buildTwitch(snapshot, t).panel;
  const app = snapshot.apps.find(({ status }) => status === "starting");
  return app && startingPanel(app.name, t);
}

/** Why what was started for this exchange did not open, if it did not. */
export function launchFailure({ apps, twitch }: Snapshot, started: string, t: Messages): string {
  if (started === "twitch") {
    const { status, reason } = twitch.player;
    return status === "error" ? t.errors[reason || "launch-failed"]("Twitch") : "";
  }
  const app = started ? apps.find(({ id, source }) => id === started || source === started) : undefined;
  return app?.status === "error" ? t.errors[app.reason || "launch-failed"](app.name) : "";
}

/** focused is how many exchanges before the latest one the screen shows. */
export function buildAssistant(snapshot: Snapshot, focused: number, t: Messages, page = freshPage()): AssistantView {
  const { assistant, apps, ui } = snapshot;
  const text = pick("language", assistantLanguages, ui.language, "fr");
  const app = apps.find(({ view }) => view === "assistant");
  const { turns, busy, code, engine } = assistant;
  const cloud = cloudName(engine);
  const model = assistant.model || (defaultModels[engine] ?? "ministral-3:3b");
  const back = Math.min(Math.max(0, focused), Math.max(0, turns.length - 1));
  const index = turns.length - 1 - back;
  const turn = turns[index];
  const latest = back === 0;
  const hints = [{ button: t.back, label: t.home }];
  const choices = assistant.choices ?? [];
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
    notice: `${text.notice} ${assistant.standIn && latest ? text.standIn(cloud, assistant.standIn) : cloud ? text.cloud(cloud) : text.local(model)}`,
    hints: busy ? hints : [{ button: t.ok, label: text.ask }, ...hints],
  };
  if (!turn) view.empty = { title: text.empty, text: text.emptyText, examples: suggestions(snapshot, text, t) };
  if (turn && latest && !busy && code && code !== "ready") {
    const problem = text.problems[code] ?? text.problems.failed;
    view.problem = problem(model, cloud);
  }
  // A problem takes room under what came of the answer.
  view.size = answerSize(view.answer, view.problem ? height - 180 : height);
  view.note = launchFailure(snapshot, page.chosen || assistant.launched, t);
  view.panel = startingOf(snapshot, t);
  if (turn && latest && !busy && !page.dismissed && choices.length > 0) {
    view.grid = buildGrid({ items: choices, index: page.picked }, "wide", true, (choice) => choiceTile(choice, t));
    // Two lines above the tiles.
    view.size = 32;
    // The arrows move among the choices, not between exchanges.
    view.position = "";
    view.hints = [{ button: t.ok, label: text.watch }, { button: t.back, label: text.other }];
    // No room for the whole problem: what was found can still be watched.
    view.note ||= view.problem?.title ?? "";
    view.problem = undefined;
  }
  return view;
}
