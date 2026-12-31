import type { Messages } from "./i18n";
import type { Direction } from "./layouts";
import { assistantLanguages, choiceTile, cloudName, launchFailure, sources, startingOf } from "./screens/assistant";
import type { Card, Corner, Hint, OpenApp, OpenStream, Snapshot, Stage } from "./types";
import type { VoiceView } from "./view";

export const corners: Corner[] = ["top-left", "top-right", "bottom-left", "bottom-right"];

/** The list without a main application under it: the home screen stays behind, and
    the page opaque. */
export const listedOverPage = (stage: Stage): boolean => stage.layer === "switcher" && !hasMain(stage);

/** The open application of a place on the home screen. */
export const openAs = ({ open }: Stage, app: string): OpenApp | undefined => open.find((one) => one.app === app);

/** The icon of an open application on the home screen. */
export function iconOf({ mode }: OpenApp, layer: Stage["layer"], t: Messages): NonNullable<Card["open"]> {
  if (mode === "corner") return { state: "corner", label: t.multitask.corner };
  // Behind the opaque page, only what is still heard plays.
  const playing = mode === "behind" || (mode === "main" && layer !== "");
  return playing ? { state: "playing", label: t.multitask.playing } : { state: "paused", label: t.multitask.paused };
}

export function towards(place: Corner, direction: Direction): Corner {
  const [row, column] = place.split("-");
  if (direction === "up") return `top-${column}` as Corner;
  if (direction === "down") return `bottom-${column}` as Corner;
  return `${row}-${direction}` as Corner;
}

export type OpenAction = "choose" | "together" | "manage" | "corner" | "full" | "move" | "reduce" | "close";

/** A card of the list: an application, or one of the streams of the player. */
export interface OpenCard {
  /** Also names its live picture. */
  id: string;
  app: OpenApp;
  stream?: OpenStream;
  /** It is the main one of its application. */
  first: boolean;
}

const pictureOf = (app: OpenApp, { login }: OpenStream): string => `${app.id}:${login}`;

/** One card for each stream, unless they are grouped. */
export const cardsOf = ({ open }: Stage, grouped: boolean): OpenCard[] =>
  open.flatMap((app): OpenCard[] =>
    app.streams?.length && !grouped
      ? app.streams.map((stream, i) => ({ id: pictureOf(app, stream), app, stream, first: i === 0 }))
      : [{ id: app.id, app, first: true }],
  );

/** What the focus of the list is on. */
export interface SwitcherFocus {
  card: number;
  /** Of its actions, when they have the focus. */
  action: number | undefined;
  /** Where the application in a corner is being moved. */
  moving: Corner | undefined;
  /** In the list of the streams of a card that has them all. */
  stream?: number | undefined;
}

export interface SwitcherView {
  title: string;
  /** Said instead of the cards when nothing is open, else "". */
  empty: string;
  /** The last one, with an empty id, is the home screen. */
  cards: { id: string; name: string; icon: string; image: string; hue: number; state: string; sign: "sound" | "mute" | "corner" | "paused" | ""; focused: boolean; /** The application of a stream. */ badge: string; /** What plays, up to four. */ pictures: string[]; /** Of a video already seen, from 0 to 1. */ progress: number; /** Of the music. */ cover: string }[];
  /** To choose one, above its card. */
  streams: { login: string; name: string; state: string; focused: boolean }[];
  /** The first card on the screen. */
  first: number;
  ok: Hint;
  /** What OK does, in a sentence. */
  help: string;
  down: string;
  actions: { action: OpenAction; label: string; focused: boolean }[];
  moving: Corner | undefined;
  hints: Hint[];
}

/** Cards that fit in the width of the screen. */
export const cardsShown = 4;

export const actionsOf = (card: OpenCard | undefined, stage: Stage): OpenAction[] => {
  if (!card) return [];
  const { app, stream, first } = card;
  // Without a window, nothing can go to a corner.
  if (app.music) return app.mode === "paused" ? ["close"] : ["reduce", "close"];
  /** Already behind, there is nothing left to put away. */
  const reduce: OpenAction[] = app.mode === "paused" ? [] : ["reduce"];
  /** The way back from one stream in full screen. */
  const together: OpenAction[] = (app.streams?.length ?? 0) > 1 ? ["together"] : [];
  if (!first) return [...together, "manage", "corner", "close"];
  if (stream && app.mode !== "corner") return [...together, "manage", "corner", ...reduce, "close"];
  const choose: OpenAction[] = !stream && together.length > 0 ? ["choose", ...together] : together;
  if (app.mode !== "corner") return [...choose, "corner", ...reduce, "close"];
  // Alone, OK already fills the screen with it.
  return [...choose, ...(hasMain(stage) ? (["full"] as const) : []), "move", ...reduce, "close"];
};

export const hasMain = ({ open }: Stage): boolean => open.some(({ mode }) => mode === "main");

/** The next stream or the previous application, for a long press then OK to go from one to the other. */
export const firstFocus = (stage: Stage, grouped: boolean): number => {
  const cards = cardsOf(stage, grouped);
  const previous = cards.findIndex(({ app, first }) => app.mode !== "main" || !first);
  return previous < 0 ? cards.length : previous;
};

/** For a sentence that must hold on one line: a video of the PC may have a very long name. */
const short = (name = ""): string => (name.length > 26 ? `${name.slice(0, 25).trimEnd()}…` : name);

export function buildSwitcher(stage: Stage, focus: SwitcherFocus, t: Messages, grouped = false): SwitcherView {
  const text = t.multitask;
  const all = cardsOf(stage, grouped);
  const card = Math.min(focus.card, all.length);
  const chosen = all[card];
  const app = chosen?.app;
  const states = { main: text.main, corner: text.corner, paused: text.paused, behind: text.background };
  /** Behind the main one, the other streams play without sound. */
  const stateOf = ({ mode, heard }: OpenApp, first: boolean): string =>
    !first && mode !== "paused" ? text.behind : heard ? text.withSound(states[mode]) : states[mode];
  const cards: SwitcherView["cards"] = all.map(({ id, app, stream, first }, i) => {
    const { name, icon, image, hue, mode, heard, streams = [] } = app;
    const several = !stream && streams.length > 1;
    return {
      id, icon, image, hue,
      progress: app.progress ?? 0,
      cover: app.music?.cover ?? "",
      name: stream?.name ?? (app.music?.title || name),
      badge: stream || app.music?.title ? name : "",
      pictures: app.music ? [] : several ? streams.map((one) => pictureOf(app, one)) : [id],
      state: several && mode !== "paused" ? text.streams(streams.length) : stateOf(app, first),
      sign: !first && mode !== "paused" ? "mute" : mode === "corner" || mode === "paused" ? mode : heard ? "sound" : "mute",
      focused: i === card,
    };
  });
  const none = all.length === 0;
  if (!none) cards.push({ id: "", name: t.home, badge: "", pictures: [], icon: "", image: "", hue: 0, progress: 0, cover: "", state: text.other, sign: "", focused: !app });
  const choosing = focus.stream !== undefined && app && !chosen.stream;
  const over = short(stage.open.find(({ mode }) => mode === "main")?.name);
  const actions = actionsOf(chosen, stage);
  const action = focus.action === undefined ? undefined : actions[focus.action];
  const name = short(chosen?.stream?.name ?? (app?.music?.title || app?.name));
  /** The other stream or application that OK moves away. */
  const front = app?.mode === "main" && !chosen?.first ? short(app.streams?.[0]?.name) : over;
  const labelOf = (action: OpenAction): string => (action === "close" && chosen?.stream ? text.closeStream : text.actions[action]);
  const helpOf = (): string => {
    const { help } = text;
    if (none) return "";
    if (!app) return help.home;
    if (choosing) return help.stream(short(app.streams?.[focus.stream!]?.name));
    if (action === "corner") return help.corner(name);
    if (action === "full") return help.alone(name, over);
    if (action === "close") return help.close(name);
    if (action) return help[action](name);
    if (!chosen.first) return app.mode === "main" ? help.behind(name, front) : help.stream(name);
    if (app.mode === "main") return help.return(name);
    if (app.mode === "corner" && over) return help.swap(name, over);
    return over ? help.instead(name, over) : help.full(name);
  };
  const ok = action && !choosing ? labelOf(action) : none ? text.backHome : !app ? text.home : choosing || !chosen.first ? text.full : app.mode === "main" ? text.return : app.mode === "corner" && hasMain(stage) ? text.swap : text.full;
  return {
    title: text.title,
    empty: none ? text.nothing : "",
    cards,
    streams: choosing ? (app.streams ?? []).map(({ login, name }, i) => ({ login, name, state: stateOf(app, i === 0), focused: i === focus.stream })) : [],
    first: Math.max(0, card + 1 - cardsShown),
    ok: { button: t.ok, label: ok },
    help: helpOf(),
    down: t.down,
    actions: actions.map((action, i) => ({ action, label: labelOf(action), focused: i === focus.action && !choosing })),
    moving: focus.moving,
    hints: [{ button: text.arrows, label: text.choose }, { button: t.ok, label: text.place }, { button: t.back, label: t.cancel }],
  };
}

/** What the card of the assistant remembers. */
export interface CardMemory {
  /** What was asked since the card opened, else "". */
  question: string;
  /** The backend started answering it. */
  fresh: boolean;
  /** Of a long answer. */
  page: number;
  /** The user wants to read: it no longer leaves by itself. */
  kept: boolean;
  picked: number;
  /** The source of the choice that was started, else "". */
  chosen: string;
  /** Something that could not be done, else "". */
  notice: string;
  /** The corner that was already announced. */
  seen: number;
}

export const freshCard = (seen = 0): CardMemory =>
  ({ question: "", fresh: false, page: 0, kept: false, picked: 0, chosen: "", notice: "", seen });

export const mostChoices = 3;

/** Milliseconds to read a text from the sofa. */
export const readingTime = (text: string): number => Math.min(20_000, Math.max(6000, 2000 + text.length * 60));

const pageLength = 200;

/** Cuts a long text between sentences, or else between words. */
export function paginate(text: string, length = pageLength): string[] {
  const pages: string[] = [];
  let rest = text.trim();
  while (rest.length > length) {
    const start = rest.slice(0, length + 1);
    const sentence = Math.max(...[...start.matchAll(/[.!?…:;»”]\s|\n/g)].map(({ index }) => index + 1), 0);
    const word = start.lastIndexOf(" ");
    // A page nearly empty would be worse than a cut sentence.
    const end = sentence > length / 3 ? sentence : word > 0 ? word : length;
    pages.push(rest.slice(0, end).trim());
    rest = rest.slice(end).trim();
  }
  return [...pages, rest];
}

export type CardStep =
  | "pending" | "undo" | "starting" | "notice" | "thinking" | "problem" | "choices" | "answer" | "";

/** What the card shows, the most pressing first. */
export function cardStep(snapshot: Snapshot, memory: CardMemory, t: Messages): CardStep {
  const { assistant, stage } = snapshot;
  if (stage.pending) return "pending";
  if (stage.undo && stage.undo.id !== memory.seen) return "undo";
  if (stage.layer === "card" && startingOf(snapshot, t)) return "starting";
  if (memory.notice) return "notice";
  if (!memory.question) return "";
  if (memory.fresh && launchFailure(snapshot, memory.chosen || assistant.launched, t)) return "problem";
  const answer = memory.fresh ? assistant.turns.at(-1)?.answer : "";
  if (!memory.fresh || (assistant.busy && !answer)) return "thinking";
  if (!assistant.busy && assistant.code && assistant.code !== "ready") return "problem";
  if (memory.chosen) return "starting";
  if (!assistant.busy && assistant.choices?.length) return "choices";
  return answer ? "answer" : "";
}

/** The bar tells when. */
const leaving = (text: string) => ({ bar: readingTime(text), leaves: readingTime(text) });

/** undefined when nothing is left to show. */
export function buildAnswerCard(snapshot: Snapshot, memory: CardMemory, t: Messages): VoiceView | undefined {
  const { assistant, stage, ui } = snapshot;
  const text = t.multitask;
  const back = (label: string): Hint => ({ button: t.back, label });
  const card: VoiceView = { title: "", text: "", busy: false, level: 0, asked: memory.question, quiet: stage.layer !== "card", actions: [back(t.voice.close)] };
  const own = assistantLanguages[ui.language] ?? assistantLanguages["fr"]!;
  const step = cardStep(snapshot, memory, t);
  switch (step) {
    case "":
      return undefined;
    case "pending": {
      const { action, name, ms, id } = stage.pending!;
      return { ...card, key: `pending${id}`, asked: "", title: text.pending[action](name, Math.round(ms / 1000)), actions: [back(t.cancel)], bar: ms };
    }
    case "undo": {
      const { name, id } = stage.undo!;
      return { ...card, key: `undo${id}`, asked: "", title: text.cornered(name), actions: [back(t.cancel)], bar: 6000 };
    }
    case "starting": {
      // An application already open gives no sign before it shows.
      const title = t.starting(startingOf(snapshot, t)?.title ?? sources[memory.chosen as keyof typeof sources]);
      return { ...card, key: step, asked: "", title, busy: true, actions: [back(t.cancel)], leaves: 20_000 };
    }
    case "notice":
      return { ...card, key: memory.notice, asked: "", title: memory.notice, ...leaving(memory.notice) };
    case "thinking":
      return { ...card, key: step, title: own.thinking, busy: true, actions: [back(t.cancel)] };
    case "problem": {
      const failure = launchFailure(snapshot, memory.chosen || assistant.launched, t);
      const problem = own.problems[(assistant.code || "failed") as keyof typeof own.problems] ?? own.problems.failed;
      const { title, text: advice } = failure ? { title: failure, text: "" } : problem(assistant.model, cloudName(assistant.engine));
      return { ...card, key: step + title, title, text: advice, ...leaving(title + advice) };
    }
    case "choices": {
      const choices = assistant.choices.slice(0, mostChoices);
      return {
        ...card, key: step, title: text.which(choices.length), actions: [{ button: t.ok, label: own.watch }, back(t.cancel)],
        tiles: choices.map((choice) => choiceTile(choice, t)), picked: memory.picked,
      };
    }
    case "answer": {
      const { answer } = assistant.turns.at(-1)!;
      const pages = paginate(answer);
      const page = Math.min(memory.page, pages.length - 1);
      const last = page === pages.length - 1;
      const reading = assistant.busy || memory.kept;
      const ok = !last ? text.more : reading ? "" : text.keep;
      return {
        ...card, key: step + page, answer: pages[page]!, text: pages.length > 1 ? own.position(page + 1, pages.length) : "",
        actions: [...(ok ? [{ button: t.ok, label: ok }] : []), back(t.voice.close)],
        ...(reading ? {} : leaving(answer)),
      };
    }
  }
}
