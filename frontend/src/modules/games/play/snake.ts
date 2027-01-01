import type { Button, Game, Pen, Random, Score } from "./game";

interface Cell {
  x: number;
  y: number;
}

interface Snake {
  /** The head first. */
  body: Cell[];
  way: Cell;
  /** What was pressed and is not done yet. */
  next: Cell[];
  alive: boolean;
  eaten: number;
}

const columns = 32;
const rows = 16;
const ways: Partial<Record<Button, Cell>> = { up: { x: 0, y: -1 }, down: { x: 0, y: 1 }, left: { x: -1, y: 0 }, right: { x: 1, y: 0 } };
const starts = [5, 10, 2, 13];
const same = (a: Cell, b: Cell): boolean => a.x === b.x && a.y === b.y;

/** One to four snakes. An edge leads to the other side; only a snake kills. Together, the last one alive wins. */
export class SnakeGame implements Game {
  readonly width = columns;
  readonly height = rows;
  over = false;
  winners: number[] = [];
  readonly snakes: Snake[];
  apples: Cell[] = [];
  private waited = 0;

  constructor(seats: number, private readonly random: Random = Math.random) {
    this.snakes = Array.from({ length: seats }, (_, i) => {
      const way = i % 2 ? -1 : 1;
      const x = way > 0 ? 6 : columns - 7;
      return { body: Array.from({ length: 4 }, (_, n) => ({ x: x - n * way, y: starts[i]! })), way: { x: way, y: 0 }, next: [], alive: true, eaten: 0 };
    });
    for (let i = 0; i < (seats > 1 ? 2 : 1); i++) this.grow();
  }

  get scores(): Score[] {
    return this.snakes.map(({ eaten }, i) => ({ seats: [i], value: eaten }));
  }

  private get pace(): number {
    return Math.max(75, 150 - 3 * Math.max(...this.snakes.map(({ eaten }) => eaten)));
  }

  private grow(): void {
    const free: Cell[] = [];
    for (let y = 0; y < rows; y++) {
      for (let x = 0; x < columns; x++) {
        const cell = { x, y };
        if (!this.apples.some((one) => same(one, cell)) && !this.snakes.some(({ alive, body }) => alive && body.some((one) => same(one, cell)))) free.push(cell);
      }
    }
    const cell = free[Math.floor(this.random() * free.length)];
    if (cell) this.apples.push(cell);
  }

  press(seat: number, button: Button): void {
    const snake = this.snakes[seat];
    const way = ways[button];
    if (!snake || !way || snake.next.length > 1) return;
    const last = snake.next.at(-1) ?? snake.way;
    // Along the same line, it goes on or would bite itself.
    if ((last.x === 0) !== (way.x === 0)) snake.next.push(way);
  }

  release(): void {}

  // It goes straight on until it bites.
  leave(): void {}

  step(ms: number): void {
    this.waited += ms;
    while (!this.over && this.waited >= this.pace) {
      this.waited -= this.pace;
      this.move();
    }
  }

  private move(): void {
    const moving = this.snakes.filter(({ alive }) => alive);
    let eaten = 0;
    for (const snake of moving) {
      snake.way = snake.next.shift() ?? snake.way;
      const [head] = snake.body as [Cell];
      const next = { x: (head.x + snake.way.x + columns) % columns, y: (head.y + snake.way.y + rows) % rows };
      snake.body.unshift(next);
      const apple = this.apples.findIndex((one) => same(one, next));
      if (apple < 0) snake.body.pop();
      else {
        this.apples.splice(apple, 1);
        snake.eaten++;
        eaten++;
      }
    }
    // All at once: two that meet both die.
    const bitten = moving.filter((snake) => moving.some((other) => other.body.some((cell, i) => (other !== snake || i > 0) && same(cell, snake.body[0]!))));
    for (const snake of bitten) snake.alive = false;
    for (let i = 0; i < eaten; i++) this.grow();
    const left = this.snakes.flatMap(({ alive }, i) => (alive ? [i] : []));
    if (left.length > (this.snakes.length > 1 ? 1 : 0) && this.apples.length > 0) return;
    this.over = true;
    if (this.snakes.length > 1) this.winners = left;
  }

  draw(pen: Pen): void {
    for (const { x, y } of this.apples) {
      pen.disc(x + 0.5, y + 0.5, 0.36, "ink");
      pen.disc(x + 0.5, y + 0.5, 0.16, "ground");
    }
    this.snakes.forEach(({ body, alive }, i) => {
      // What killed the last one stays in sight.
      if (!alive && !this.over) return;
      const colour = i as 0 | 1 | 2 | 3;
      const alpha = alive ? 1 : 0.35;
      body.forEach(({ x, y }, n) => n > 0 && pen.box(x + 0.05, y + 0.05, 0.9, 0.9, colour, { round: 0.25, alpha: alpha * (n % 2 ? 0.95 : 0.75) }));
      const { x, y } = body[0]!;
      pen.box(x, y, 1, 1, colour, { round: 0.35, alpha });
      pen.text(String(i + 1), x + 0.5, y + 0.54, 0.72, "ground");
    });
  }
}
