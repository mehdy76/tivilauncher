import { clamp, Stick, type Button, type Game, type Pen, type Random, type Score } from "./game";

const width = 32;
const height = 16;
const long = 3.6;
const thick = 0.5;
const radius = 0.38;
const edge = 1;
const winning = 7;
const handSpeed = 15;
const robotSpeed = 8.5;
const rest = 900;
/** Shorter than a ball takes to go through a racket. */
const slice = 4;

/** Two sides, one or two players each. The computer takes a side without anyone. */
export class PongGame implements Game {
  readonly width = width;
  readonly height = height;
  over = false;
  winners: number[] = [];
  readonly points: [number, number] = [0, 0];
  readonly rackets: [number, number] = [height / 2, height / 2];
  ball = { x: width / 2, y: height / 2, vx: 0, vy: 0 };
  private readonly sides: [number[], number[]];
  private readonly sticks: Stick[];
  private readonly gone = new Set<number>();
  private serving = rest;
  private towards: -1 | 1;
  private aim = 0;

  constructor(seats: number, private readonly random: Random = Math.random) {
    const all = Array.from({ length: seats }, (_, i) => i);
    this.sides = [all.filter((i) => i % 2 === 0), all.filter((i) => i % 2 === 1)];
    this.sticks = all.map(() => new Stick("up", "down"));
    this.towards = random() < 0.5 ? -1 : 1;
  }

  get scores(): Score[] {
    return this.points.map((value, side) => ({ seats: this.sides[side]!, value }));
  }

  press(seat: number, button: Button): void {
    this.sticks[seat]?.press(button);
  }

  release(seat: number, button: Button): void {
    this.sticks[seat]?.release(button);
  }

  leave(seat: number): void {
    this.gone.add(seat);
    this.sticks[seat]?.drop();
  }

  step(ms: number): void {
    for (let left = ms; left > 0 && !this.over; left -= slice) this.slide(Math.min(slice, left));
  }

  private slide(ms: number): void {
    const s = ms / 1000;
    const wishes = this.sticks.map((stick) => stick.step(ms));
    this.sides.forEach((seats, side) => {
      const there = seats.filter((seat) => !this.gone.has(seat));
      const move = there.length ? clamp(there.reduce((sum, seat) => sum + wishes[seat]!, 0), -1, 1) * handSpeed * s : this.robot(side, s);
      this.rackets[side] = clamp(this.rackets[side]! + move, long / 2, height - long / 2);
    });
    if (this.serving > 0) {
      this.serving -= ms;
      if (this.serving > 0) return;
      const angle = (this.random() - 0.5) * 0.9;
      this.ball = { x: width / 2, y: height / 2, vx: 12 * this.towards * Math.cos(angle), vy: 12 * Math.sin(angle) };
    }
    const { ball } = this;
    ball.x += ball.vx * s;
    ball.y += ball.vy * s;
    if ((ball.y < radius && ball.vy < 0) || (ball.y > height - radius && ball.vy > 0)) ball.vy = -ball.vy;
    const side = ball.vx < 0 ? 0 : 1;
    const face = side === 0 ? edge + thick + radius : width - edge - thick - radius;
    const past = side === 0 ? face - ball.x : ball.x - face;
    const off = ball.y - this.rackets[side];
    if (past >= 0 && past < thick + radius && Math.abs(off) <= long / 2 + radius) {
      const speed = Math.min(30, Math.hypot(ball.vx, ball.vy) * 1.06);
      const angle = clamp(off / (long / 2), -1, 1) * 0.95;
      ball.x = face;
      ball.vx = Math.cos(angle) * speed * (side === 0 ? 1 : -1);
      ball.vy = Math.sin(angle) * speed;
      this.aim = (this.random() - 0.5) * long * 1.1;
    } else if (ball.x < -1 || ball.x > width + 1) {
      const scored = side === 0 ? 1 : 0;
      this.points[scored]++;
      this.towards = side === 0 ? -1 : 1;
      this.ball = { x: width / 2, y: height / 2, vx: 0, vy: 0 };
      this.serving = rest;
      if (this.points[scored] < winning) return;
      this.over = true;
      this.winners = this.sides[scored];
    }
  }

  /** It looks at the ball when it comes, never quite at the right place. */
  private robot(side: number, s: number): number {
    const comes = side === 0 ? this.ball.vx < 0 : this.ball.vx > 0;
    const goal = comes ? this.ball.y + this.aim : height / 2;
    return clamp(goal - this.rackets[side]!, -robotSpeed * s, robotSpeed * s);
  }

  draw(pen: Pen): void {
    for (let y = 0.5; y < height; y += 1.5) pen.box(width / 2 - 0.06, y, 0.12, 0.75, "ink", { alpha: 0.25 });
    this.rackets.forEach((y, side) => {
      const x = side === 0 ? edge : width - edge - thick;
      pen.box(x, y - long / 2, thick, long, this.sides[side]!.length ? (side as 0 | 1) : "soft", { round: 0.2 });
    });
    if (!this.over) pen.disc(this.ball.x, this.ball.y, radius, "ink");
  }
}
