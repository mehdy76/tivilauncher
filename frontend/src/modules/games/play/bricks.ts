import { clamp, Stick, type Button, type Game, type Pen, type Random, type Score } from "./game";

const width = 32;
const height = 16;
const columns = 16;
const rows = 5;
const wide = width / columns;
const tall = 0.9;
const top = 1.4;
const long = 5;
const floor = 14.8;
const radius = 0.32;
const handSpeed = 22;
const rest = 900;
const slice = 4;

/** Whether a brick is there, for each level in turn. */
const walls: ((x: number, y: number) => boolean)[] = [
  () => true,
  (x, y) => (x + y) % 2 === 0,
  (x, y) => x >= y && x < columns - y,
  (x) => x % 4 !== 3,
];

export interface Brick {
  x: number;
  y: number;
  row: number;
}

/** A wall to break with a ball. Three lives; each level is faster. */
export class BricksGame implements Game {
  readonly width = width;
  readonly height = height;
  readonly winners: number[] = [];
  over = false;
  lives = 3;
  level = 1;
  bricks: Brick[] = [];
  racket = width / 2;
  ball = { x: width / 2, y: floor - radius, vx: 0, vy: 0 };
  private points = 0;
  private serving = rest;
  private readonly stick = new Stick("left", "right");

  constructor(_seats = 1, private readonly random: Random = Math.random) {
    this.build();
  }

  get scores(): Score[] {
    return [{ seats: [0], value: this.points }];
  }

  private get speed(): number {
    return Math.min(22, 11.5 + this.level * 1.5);
  }

  private build(): void {
    const wall = walls[(this.level - 1) % walls.length]!;
    this.bricks = [];
    for (let row = 0; row < rows; row++) {
      for (let x = 0; x < columns; x++) if (wall(x, row)) this.bricks.push({ x: x * wide, y: top + row * tall, row });
    }
  }

  press(_seat: number, button: Button): void {
    this.stick.press(button);
  }

  release(_seat: number, button: Button): void {
    this.stick.release(button);
  }

  leave(): void {
    this.stick.drop();
  }

  step(ms: number): void {
    for (let left = ms; left > 0 && !this.over; left -= slice) this.slide(Math.min(slice, left));
  }

  private slide(ms: number): void {
    const s = ms / 1000;
    this.racket = clamp(this.racket + this.stick.step(ms) * handSpeed * s, long / 2, width - long / 2);
    const { ball } = this;
    if (this.serving > 0) {
      this.serving -= ms;
      Object.assign(ball, { x: this.racket, y: floor - radius });
      if (this.serving > 0) return;
      this.launch((this.random() - 0.5) * 0.8);
    }
    ball.x += ball.vx * s;
    ball.y += ball.vy * s;
    if ((ball.x < radius && ball.vx < 0) || (ball.x > width - radius && ball.vx > 0)) ball.vx = -ball.vx;
    if (ball.y < radius && ball.vy < 0) ball.vy = -ball.vy;
    const off = ball.x - this.racket;
    if (ball.vy > 0 && ball.y >= floor - radius && ball.y < floor + 0.4 && Math.abs(off) <= long / 2 + radius) {
      ball.y = floor - radius;
      // Never flat: it would take forever to come back.
      this.launch(clamp(off / (long / 2), -1, 1) * 1.05);
    } else if (ball.y > height + 1) {
      this.lives--;
      if (this.lives === 0) this.over = true;
      else this.serve();
    } else this.hit();
  }

  private launch(angle: number): void {
    this.ball.vx = Math.sin(angle) * this.speed;
    this.ball.vy = -Math.cos(angle) * this.speed;
  }

  private serve(): void {
    this.serving = rest;
    Object.assign(this.ball, { x: this.racket, y: floor - radius, vx: 0, vy: 0 });
  }

  private hit(): void {
    const { ball } = this;
    const i = this.bricks.findIndex(({ x, y }) => ball.x + radius > x && ball.x - radius < x + wide && ball.y + radius > y && ball.y - radius < y + tall);
    if (i < 0) return;
    const { x, y, row } = this.bricks[i]!;
    this.bricks.splice(i, 1);
    this.points += 10 * (rows - row);
    // By the side that it has gone through the least.
    const across = ball.vx > 0 ? ball.x + radius - x : x + wide - ball.x + radius;
    const down = ball.vy > 0 ? ball.y + radius - y : y + tall - ball.y + radius;
    if (across < down) ball.vx = -ball.vx;
    else ball.vy = -ball.vy;
    if (this.bricks.length > 0) return;
    this.level++;
    this.build();
    this.serve();
  }

  draw(pen: Pen): void {
    for (const { x, y, row } of this.bricks) pen.box(x + 0.06, y + 0.06, wide - 0.12, tall - 0.12, row as 0 | 1 | 2 | 3 | 4, { round: 0.14 });
    pen.box(this.racket - long / 2, floor, long, 0.5, "ink", { round: 0.25 });
    if (!this.over) pen.disc(this.ball.x, this.ball.y, radius, "ink");
  }
}
