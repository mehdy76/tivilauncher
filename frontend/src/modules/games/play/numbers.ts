import type { Button, Colour, Game, Pen, Random, Score } from "./game";

const size = 4;
const gap = 0.06;
const popTime = 140;

/** Slides one line towards its start. Two equal numbers make one, once. */
export function slide(line: number[]): { line: number[]; gained: number; made: number[] } {
  const full = line.filter((n) => n > 0);
  const out: number[] = [];
  const made: number[] = [];
  let gained = 0;
  for (let i = 0; i < full.length; i++) {
    if (full[i] === full[i + 1]) {
      gained += full[i]! * 2;
      made.push(out.length);
      out.push(full[i++]! * 2);
    } else out.push(full[i]!);
  }
  return { line: [...out, ...Array<number>(line.length - out.length).fill(0)], gained, made };
}

/** The cells of a line, from where it slides to. */
function line(button: Button, i: number): number[] {
  const along = [0, 1, 2, 3];
  if (button === "left") return along.map((n) => i * size + n);
  if (button === "right") return along.map((n) => i * size + 3 - n);
  if (button === "up") return along.map((n) => n * size + i);
  return along.map((n) => (3 - n) * size + i);
}

const colours: Colour[] = ["soft", 0, 2, 3, 1, 4, 5];

/** 2048: the same numbers add up. */
export class NumbersGame implements Game {
  readonly width = size;
  readonly height = size;
  readonly winners: number[] = [];
  over = false;
  cells: number[] = Array<number>(size * size).fill(0);
  private points = 0;
  /** What has just come or added up, and since when. */
  private fresh = new Map<number, number>();

  constructor(_seats = 1, private readonly random: Random = Math.random) {
    this.add();
    this.add();
  }

  get scores(): Score[] {
    return [{ seats: [0], value: this.points }];
  }

  private add(): void {
    const free = this.cells.flatMap((n, i) => (n ? [] : [i]));
    const at = free[Math.floor(this.random() * free.length)];
    if (at === undefined) return;
    this.cells[at] = this.random() < 0.9 ? 2 : 4;
    this.fresh.set(at, 0);
  }

  private get stuck(): boolean {
    return this.cells.every((n, i) => n > 0 && (i % size === size - 1 || this.cells[i + 1] !== n) && this.cells[i + size] !== n);
  }

  press(_seat: number, button: Button): void {
    if (this.over || button === "ok") return;
    const next = [...this.cells];
    const made: number[] = [];
    let gained = 0;
    for (let i = 0; i < size; i++) {
      const places = line(button, i);
      const slid = slide(places.map((at) => this.cells[at]!));
      places.forEach((at, n) => (next[at] = slid.line[n]!));
      made.push(...slid.made.map((n) => places[n]!));
      gained += slid.gained;
    }
    if (next.every((n, i) => n === this.cells[i])) return;
    this.cells = next;
    this.points += gained;
    this.fresh = new Map(made.map((at) => [at, 0]));
    this.add();
    this.over = this.stuck;
  }

  release(): void {}
  leave(): void {}

  step(ms: number): void {
    for (const [at, time] of this.fresh) {
      if (time + ms >= popTime) this.fresh.delete(at);
      else this.fresh.set(at, time + ms);
    }
  }

  draw(pen: Pen): void {
    this.cells.forEach((n, i) => {
      const [x, y] = [i % size, Math.floor(i / size)];
      pen.box(x + gap, y + gap, 1 - 2 * gap, 1 - 2 * gap, "ink", { alpha: 0.07, round: 0.08 });
      if (!n) return;
      const shrunk = gap + 0.12 * (1 - Math.min(1, (this.fresh.get(i) ?? popTime) / popTime));
      pen.box(x + shrunk, y + shrunk, 1 - 2 * shrunk, 1 - 2 * shrunk, colours[(Math.log2(n) - 1) % colours.length]!, { round: 0.08 });
      const digits = String(n);
      pen.text(digits, x + 0.5, y + 0.52, digits.length < 3 ? 0.44 : digits.length < 4 ? 0.34 : digits.length < 5 ? 0.27 : 0.21, "ground");
    });
  }
}
