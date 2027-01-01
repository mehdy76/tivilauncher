import type { Messages } from "../../i18n";
import type { Card, Snapshot } from "../../types";
import { BlocksGame } from "./play/blocks";
import { BricksGame } from "./play/bricks";
import type { Button, Game, Random, Score } from "./play/game";
import { NumbersGame } from "./play/numbers";
import { PongGame } from "./play/pong";
import { SnakeGame } from "./play/snake";
import { gamesTextsFor } from "./texts";
import type { GameId, Phase } from "./types";

/** When its tile is hidden. */
export const hue = 275;

interface Kind {
  id: GameId;
  /** Players at once. */
  max: number;
  /** Whether a player alone has a score to beat. */
  scored: boolean;
  make: new (seats: number, random?: Random) => Game;
}

/** In the order of games.IDs: their number, from 1, is what Go tells when one is asked for aloud. */
export const kinds: Kind[] = [
  { id: "snake", max: 4, scored: true, make: SnakeGame },
  { id: "pong", max: 4, scored: false, make: PongGame },
  { id: "bricks", max: 1, scored: true, make: BricksGame },
  { id: "blocks", max: 1, scored: true, make: BlocksGame },
  { id: "numbers", max: 1, scored: true, make: NumbersGame },
];
export const columns = 3;

/** What a game tells next to its board. */
export interface Told {
  scores: Score[];
  lives: number | undefined;
  level: number | undefined;
  winners: number[];
}
export const toldBy = ({ scores, lives, level, winners }: Game): Told => ({ scores, lives, level, winners });

/** A game in the middle of play, for its card. */
export function still({ id }: Kind): Game {
  let n = 7;
  const random = () => (n = (n * 16807) % 2147483647) / 2147483647;
  const tap = (game: Game, buttons: Button[]) => {
    for (const button of buttons) {
      game.press(0, button);
      game.release(0, button);
    }
  };
  if (id === "snake") {
    const game = new SnakeGame(2, random);
    const along = (x: number, y: number, way: string) => [...way].map((step) => ({ x: (x += step === "l" ? -1 : step === "r" ? 1 : 0), y: (y += step === "u" ? -1 : step === "d" ? 1 : 0) }));
    game.snakes[0]!.body = along(12, 4, "llllddddrrrrrrrdd");
    game.snakes[1]!.body = along(20, 11, "rrrruuuuuulll");
    game.apples = [{ x: 15, y: 3 }, { x: 17, y: 12 }];
    return game;
  }
  if (id === "pong") {
    const game = new PongGame(2, random);
    game.step(1700);
    return game;
  }
  if (id === "bricks") {
    const game = new BricksGame(1, random);
    // Played by someone who never misses, for a while.
    for (let i = 0; i < 900; i++) {
      game.racket = game.ball.x + Math.sin(i / 40);
      game.step(16);
    }
    return game;
  }
  if (id === "blocks") {
    const game = new BlocksGame(1, random);
    for (const [way, far] of [["left", 4], ["right", 4], ["left", 1], ["right", 2], ["left", 3], ["right", 1], ["left", 4], ["right", 3]] as const) {
      tap(game, [...Array<Button>(far).fill(way), "ok"]);
    }
    for (let i = 0; i < 60; i++) game.step(50);
    return game;
  }
  const game = new NumbersGame(1, random);
  for (let i = 0; i < 44; i++) tap(game, [(["left", "down", "left", "down", "right"] as const)[i % 5]!]);
  game.step(200);
  return game;
}

export function cardOf(card: Card, _snapshot: Snapshot, t: Messages): Card {
  const text = gamesTextsFor(t);
  // The name that Go gives, unless the user chose another.
  return { ...card, name: card.name === "Jeux" ? text.title : card.name };
}

const number = (n: number, t: Messages): string => new Intl.NumberFormat(t.locale).format(n);

export interface MenuView {
  title: string;
  cards: { name: string; details: string; best: string }[];
  phone: { name: string; details: string; ready: boolean };
  focused: number;
  help: string;
}

export function buildMenu({ games: { best } }: Snapshot, focused: number, phones: number, t: Messages): MenuView {
  const text = gamesTextsFor(t);
  const ready = phones > 0;
  return {
    title: text.title,
    cards: kinds.map(({ id }) => ({ name: text.names[id], details: text.players[id], best: best[id] ? text.best(number(best[id], t)) : "" })),
    phone: { name: text.phone.add, details: ready ? text.phone.ready(phones) : text.phone.none, ready },
    focused,
    help: kinds[focused] ? text.how[kinds[focused].id] : text.phone.help,
  };
}

export interface Chip {
  /** Of the player, or none. */
  colour: number | undefined;
  label: string;
  value: string;
}

export interface PlayView {
  title: string;
  chips: Chip[];
  /** Over the board, unless the game goes on. */
  notice?: { title: string; text: string; players: { colour: number; name: string }[]; ok: string; back: string } | undefined;
}

export interface Play {
  id: GameId;
  phase: Exclude<Phase, "menu">;
  /** How many play, the computer left out. */
  seats: number;
  told: Told | undefined;
  /** Before this game. */
  best: number;
  record: boolean;
}

export function buildPlay({ id, phase, seats, told, best, record }: Play, t: Messages): PlayView {
  const text = gamesTextsFor(t);
  const { max } = kinds.find((kind) => kind.id === id)!;
  const names = (of: number[]) => of.map((seat) => String(seat + 1)).join(text.and);
  const chips: Chip[] = [];
  for (const { seats: of, value } of told?.scores ?? []) {
    const label = seats === 1 && max > 1 && id === "snake" ? text.score : max === 1 ? text.score : of.length > 1 ? text.team(names(of)) : of.length ? text.player(of[0]! + 1) : text.computer;
    chips.push({ colour: max > 1 && of.length ? of[0] : undefined, label, value: number(value, t) });
  }
  if (told?.lives !== undefined) chips.push({ colour: undefined, label: text.lives, value: number(told.lives, t) });
  if (told?.level !== undefined) chips.push({ colour: undefined, label: text.level, value: number(told.level, t) });
  const alone = kinds.find((kind) => kind.id === id)!.scored && seats === 1;
  if (alone && best > 0) chips.push({ colour: undefined, label: text.record, value: number(best, t) });
  const view: PlayView = { title: text.names[id], chips };
  const base = { players: [], text: "", back: text.paused.leave };
  if (phase === "lobby") {
    view.chips = [];
    view.notice = {
      ...base, title: text.lobby.title, text: seats === 1 ? text.lobby.alone : text.lobby.text, ok: text.lobby.start,
      players: Array.from({ length: seats }, (_, i) => ({ colour: i, name: text.player(i + 1) })),
    };
  } else if (phase === "paused") view.notice = { ...base, title: text.paused.title, text: text.how[id], ok: text.paused.resume };
  else if (phase === "over" && told) {
    const { winners } = told;
    const title = alone ? (record ? text.over.record : text.over.title)
      : seats === 1 ? (winners.length ? text.over.won : text.over.lost)
      : winners.length > 1 ? text.over.win(names(winners))
      : winners.length ? text.over.wins(text.player(winners[0]! + 1))
      : text.over.draw;
    view.notice = { ...base, title, text: alone ? text.over.score(number(told.scores[0]!.value, t)) : told.scores.map(({ value }) => number(value, t)).join("  –  "), ok: text.over.again };
  }
  return view;
}
