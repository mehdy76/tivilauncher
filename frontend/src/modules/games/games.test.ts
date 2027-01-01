// @ts-expect-error: there are no types of Node here
import { readFileSync } from "node:fs";
import { expect, test, vi } from "vitest";
// @ts-expect-error: the page of the phone has no types, nor any build
import { games as onPhone } from "../../../../internal/phone/page/games.js";
import { messagesFor } from "../../i18n";
import type { PhonePlay, Snapshot } from "../../types";
import type { ModuleContext } from "../module";
import en from "./en";
import fr from "./fr";
import { buildPlay, kinds, still } from "./games";
import { calm, GamesPage } from "./page.svelte";
import { BlocksGame, columns } from "./play/blocks";
import { BricksGame } from "./play/bricks";
import { Stick, type Game } from "./play/game";
import { NumbersGame, slide } from "./play/numbers";
import { PongGame } from "./play/pong";
import { SnakeGame } from "./play/snake";
import type { ShownGame } from "./types";

const half = () => 0.5;
const run = (game: Game, ms: number, by = 16) => {
  for (let t = 0; t < ms && !game.over; t += by) game.step(by);
};

test("the same games, in the same order, in Go, on the TV and on the phone", () => {
  const go = readFileSync(new URL("../../../../internal/games/games.go", import.meta.url), "utf8") as string;
  const ids = kinds.map(({ id }) => id);
  expect(/IDs = \[\]string\{(.*)\}/.exec(go)![1]).toBe(ids.map((id) => `"${id}"`).join(", "));
  expect(onPhone.map(({ id }: { id: string }) => id)).toEqual(ids);
});

test("every game can be drawn for its card", () => {
  for (const kind of kinds) {
    const game = still(kind);
    expect(game.over, kind.id).toBe(false);
    let drawn = 0;
    const count = () => void drawn++;
    game.draw({ box: count, disc: count, text: count });
    expect(drawn, kind.id).toBeGreaterThan(3);
  }
});

test("a tap shorter than a picture still moves", () => {
  const stick = new Stick("up", "down");
  stick.press("down");
  stick.release("down");
  expect(stick.step(16)).toBe(1);
  expect(stick.step(100)).toBe(1);
  expect(stick.step(16)).toBe(0);
  stick.press("up");
  stick.press("down");
  expect(stick.step(200)).toBe(0);
  stick.release("down");
  expect(stick.step(16)).toBe(-1);
  stick.drop();
  expect(stick.step(16)).toBe(0);
});

test("the snake eats, grows, goes through the edges and never turns back", () => {
  const game = new SnakeGame(1, half);
  game.apples = [{ x: 8, y: 5 }];
  game.press(0, "left");
  run(game, 320);
  expect(game.scores).toEqual([{ seats: [0], value: 1 }]);
  expect(game.snakes[0]!.body).toHaveLength(5);
  game.apples = [{ x: 0, y: 0 }];
  game.press(0, "up");
  run(game, 150 * 9);
  expect(game.over).toBe(false);
  expect(game.snakes[0]!.body[0]!.y).toBeGreaterThan(5);
});

test("a snake that bites itself ends the game", () => {
  const game = new SnakeGame(1, half);
  game.snakes[0]!.body = [5, 4, 3, 2, 1, 0].map((x) => ({ x, y: 5 }));
  for (const button of ["down", "left"] as const) game.press(0, button);
  run(game, 320);
  game.press(0, "up");
  run(game, 320);
  expect(game.over).toBe(true);
  expect(game.winners).toEqual([]);
});

test("the last snake alive wins, and two that meet head on both lose", () => {
  const game = new SnakeGame(2, half);
  game.snakes[1]!.body = [{ x: 8, y: 5 }, { x: 8, y: 6 }, { x: 8, y: 7 }, { x: 8, y: 8 }, { x: 8, y: 9 }];
  game.snakes[1]!.way = { x: 0, y: -1 };
  run(game, 320);
  expect([game.over, game.winners]).toEqual([true, [1]]);
  const both = new SnakeGame(2, half);
  both.snakes[1]!.body = [8, 9, 10, 11].map((x) => ({ x, y: 5 }));
  run(both, 320);
  expect([both.over, both.winners]).toEqual([true, []]);
});

test("the TV plays pong against a player alone, up to 7 points", () => {
  const game = new PongGame(1, Math.random);
  expect(game.scores.map(({ seats }) => seats)).toEqual([[0], []]);
  game.press(0, "up"); // stays in a corner
  run(game, 300_000);
  expect(game.over).toBe(true);
  expect(Math.max(...game.points)).toBe(7);
  expect(game.winners).toEqual(game.points[0] === 7 ? [0] : []);
});

test("four players share two rackets, and the TV takes the side that everybody left", () => {
  const game = new PongGame(4, half);
  expect(game.scores.map(({ seats }) => seats)).toEqual([[0, 2], [1, 3]]);
  game.press(0, "up");
  game.press(2, "up");
  run(game, 160);
  const alone = new PongGame(2, half);
  alone.press(0, "up");
  run(alone, 160);
  expect(game.rackets[0]).toBeCloseTo(alone.rackets[0]); // not twice as fast
  game.leave(1);
  game.leave(3);
  game.ball = { x: 16, y: 2, vx: 12, vy: 0 };
  game.rackets[1] = 14;
  run(game, 1200);
  expect(game.rackets[1]).toBeLessThan(13);
});

test("the ball breaks bricks, and three misses end the game", () => {
  const game = new BricksGame(1, half);
  const bricks = game.bricks.length;
  for (let i = 0; i < 600; i++) {
    game.racket = game.ball.x;
    game.step(16);
  }
  expect(game.bricks.length).toBeLessThan(bricks);
  expect(game.lives).toBe(3);
  expect(game.scores[0]!.value).toBeGreaterThan(0);
  game.press(0, "left");
  for (let i = 0; i < 20_000 && !game.over; i++) {
    if (game.ball.x < 16) { game.release(0, "left"); game.press(0, "right"); } else { game.release(0, "right"); game.press(0, "left"); }
    game.step(16);
  }
  expect([game.over, game.lives]).toEqual([true, 0]);
});

test("the next level of bricks comes once the wall is gone", () => {
  const game = new BricksGame(1, half);
  game.bricks = [{ x: 15, y: 5, row: 4 }];
  run(game, 3000);
  expect(game.level).toBe(2);
  expect(game.bricks.length).toBeGreaterThan(1);
});

test("a full line of blocks goes away, and the pile ends the game", () => {
  const game = new BlocksGame(1, half);
  game.field[19]!.fill(1);
  const { cells, x } = game.piece;
  const lowest = Math.max(...cells.map(([, y]) => y));
  for (const [cx, cy] of cells) if (cy === lowest) game.field[19]![x + cx] = -1;
  game.press(0, "ok");
  expect(game.field[19]!.includes(-1)).toBe(true); // what was above came down
  expect(game.scores[0]!.value).toBeGreaterThanOrEqual(100);
  for (let i = 0; i < 40; i++) game.press(0, "ok");
  expect(game.over).toBe(true);
});

test("blocks stay between the walls, and a held arrow goes on", () => {
  const game = new BlocksGame(1, half);
  game.press(0, "left");
  for (let i = 0; i < 40; i++) game.step(16);
  expect(Math.min(...game.piece.cells.map(([x]) => x + game.piece.x))).toBe(0);
  game.release(0, "left");
  game.press(0, "right");
  for (let i = 0; i < 40; i++) game.step(16);
  expect(Math.max(...game.piece.cells.map(([x]) => x + game.piece.x))).toBe(columns - 1);
  for (let i = 0; i < 4; i++) game.press(0, "up");
  for (const [x] of game.piece.cells) expect(x + game.piece.x).toBeLessThan(columns);
});

test("equal numbers add up once", () => {
  expect(slide([2, 2, 2, 2]).line).toEqual([4, 4, 0, 0]);
  expect(slide([0, 4, 0, 4])).toEqual({ line: [8, 0, 0, 0], gained: 8, made: [0] });
  expect(slide([2, 4, 2, 0]).line).toEqual([2, 4, 2, 0]);
  const game = new NumbersGame(1, half);
  game.cells = [2, 0, 0, 2, 4, 0, 0, 4, 0, 0, 0, 0, 0, 0, 0, 0];
  game.press(0, "right");
  expect([game.cells[3], game.cells[7], game.scores[0]!.value]).toEqual([4, 8, 12]);
  game.cells = [2, 4, 2, 4, 4, 2, 4, 2, 2, 4, 2, 4, 0, 2, 4, 8];
  game.press(0, "left"); // full, and nothing is the same as its neighbour but by luck
  expect(game.cells.every((n) => n > 0)).toBe(true);
});

/** The page, on a TV that shows the games. */
function tv(best: Snapshot["games"]["best"] = {}) {
  const snapshot = { screen: "games", stage: { layer: "" }, menu: { open: false }, voice: { status: "" }, games: { best } } as unknown as Snapshot;
  const backend = { closeScreen: vi.fn(async () => {}), show: vi.fn(async () => {}), callModule: vi.fn(async () => {}), shownGame: vi.fn(async (_: ShownGame | null) => {}) };
  const page = new GamesPage({ backend, snapshot: () => snapshot, t: () => messagesFor("fr") } as unknown as ModuleContext);
  const key = (name: string) => page.press({ key: name, repeat: false }, ({ ArrowRight: "right", ArrowDown: "down" } as const)[name]);
  const phone = (player: number, what: PhonePlay["do"], name = "", players = [1, 2]) => page.phonePlay({ player, do: what, what: name, players });
  return { snapshot, backend, page, key, phone };
}

test("the remote chooses, pauses, and comes back", () => {
  const { page, key, backend } = tv();
  key("ArrowRight");
  key("ArrowRight");
  key("Enter");
  expect(page.shown).toMatchObject({ id: "bricks", phase: "playing", max: 1 });
  expect(page.playing).toBe(true);
  key("Escape");
  expect([page.phase, page.playing]).toEqual(["paused", false]);
  key("Enter");
  expect(page.phase).toBe("playing");
  key("Escape");
  key("Escape");
  expect(page.shown).toMatchObject({ id: "", phase: "menu" });
  key("ArrowDown");
  key("Enter");
  expect(backend.show).toHaveBeenCalledWith("phone");
  key("Escape");
  expect(backend.closeScreen).toHaveBeenCalled();
});

test("phones wait for each other, then each one has a snake", () => {
  const { page, phone } = tv();
  phone(1, "join", "", [1]);
  phone(1, "choose", "snake", [1]);
  phone(2, "join");
  expect(page.shown).toMatchObject({ id: "snake", phase: "lobby", seats: [1, 2] });
  phone(2, "down", "ok");
  expect(page.shown).toMatchObject({ phase: "playing", seats: [1, 2] });
  phone(2, "down", "down");
  page.step(50);
  const { snakes } = page.game as SnakeGame;
  expect(snakes.map(({ next }) => next.length)).toEqual([0, 1]);
  phone(3, "join", "", [1, 2, 3]); // the next time
  phone(3, "down", "up", [1, 2, 3]);
  expect(snakes).toHaveLength(2);
  phone(2, "down", "back");
  expect(page.phase).toBe("paused");
});

test("the game pauses when its phones leave, or under something else", () => {
  const { page, phone, snapshot, key } = tv();
  phone(1, "join", "", [1]);
  phone(1, "choose", "blocks", [1]);
  expect(page.phase).toBe("playing");
  phone(1, "leave", "", []);
  expect(page.phase).toBe("paused");
  key("Enter");
  snapshot.menu.open = true;
  page.step(16);
  expect(page.phase).toBe("paused");
  phone(1, "down", "ok", [1]); // the menu is over it
  expect(page.phase).toBe("paused");
});

test("a game asked for before the screen opens starts with it", () => {
  const { page, phone, snapshot } = tv();
  snapshot.screen = "";
  expect(page.shown).toBeNull();
  phone(1, "choose", "numbers", [1]);
  expect(page.phase).toBe("menu");
  snapshot.screen = "games";
  page.opened(snapshot);
  expect(page.shown).toMatchObject({ id: "numbers", phase: "playing" });
  page.asked(4);
  expect(page.shown).toMatchObject({ id: "blocks" });
  page.opened(snapshot);
  expect(page.phase).toBe("paused"); // it is found again as it was left
});

test("only a better score is kept, and OK waits before another game", () => {
  vi.useFakeTimers();
  const play = (best: number) => {
    const { page, key, backend } = tv({ blocks: best });
    page.asked(4);
    for (let i = 0; i < 60 && page.phase === "playing"; i++) {
      key("Enter");
      page.step(1);
    }
    expect(page.phase).toBe("over");
    key("Enter");
    expect(page.phase).toBe("over");
    const { shown } = page;
    vi.advanceTimersByTime(calm);
    key("Enter");
    expect(page.phase).toBe("playing");
    return { shown, calls: backend.callModule.mock.calls as unknown[][] };
  };
  const better = play(1);
  const score = better.shown!.scores[0]!.value;
  expect(better.shown).toMatchObject({ record: true, best: score });
  expect(better.calls).toEqual([["games", "score", { game: "blocks", score }]]);
  const worse = play(1_000_000);
  expect(worse.shown).toMatchObject({ record: false, best: 1_000_000 });
  expect(worse.calls).toEqual([]);
  vi.useRealTimers();
});

test("who won, in words", () => {
  const t = messagesFor("fr");
  const told = (winners: number[], values: number[]) => ({ scores: values.map((value, i) => ({ seats: [i], value })), winners, lives: undefined, level: undefined });
  const title = (seats: number, winners: number[], id: "snake" | "pong" = "snake", record = false) =>
    buildPlay({ id, phase: "over", seats, told: told(winners, seats > 1 ? [3, 5] : [3]), best: 0, record }, t).notice!.title;
  expect(title(2, [1])).toBe("Joueur 2 gagne !");
  expect(title(2, [])).toBe("Égalité");
  expect(title(4, [0, 2], "pong")).toBe("L’équipe 1 et 3 gagne !");
  expect(title(1, [], "pong")).toBe("La TV a gagné");
  expect(title(1, [], "snake", true)).toBe("Nouveau record !");
});

test("both languages have the same words", () => {
  const shape = (value: unknown): unknown =>
    typeof value === "function" ? "function" : value && typeof value === "object" ? Object.fromEntries(Object.entries(value).map(([key, inside]) => [key, shape(inside)])) : typeof value;
  expect(shape(en)).toEqual(shape(fr));
});
