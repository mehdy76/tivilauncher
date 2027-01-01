import type { Button, Colour, Game, Pen, Random, Score } from "./game";

export const columns = 10;
export const rows = 20;
const left = 8;

/** Squares of each piece, in a box of this size. */
const shapes: { size: number; cells: [number, number][] }[] = [
  { size: 4, cells: [[0, 1], [1, 1], [2, 1], [3, 1]] },
  { size: 2, cells: [[0, 0], [1, 0], [0, 1], [1, 1]] },
  { size: 3, cells: [[1, 0], [0, 1], [1, 1], [2, 1]] },
  { size: 3, cells: [[1, 0], [2, 0], [0, 1], [1, 1]] },
  { size: 3, cells: [[0, 0], [1, 0], [1, 1], [2, 1]] },
  { size: 3, cells: [[0, 0], [0, 1], [1, 1], [2, 1]] },
  { size: 3, cells: [[2, 0], [0, 1], [1, 1], [2, 1]] },
];
const colours: Colour[] = [0, 1, 2, 3, 4, 5, "ink"];
const worth = [0, 100, 300, 500, 800];
/** A direction that is held goes on, after a moment. */
const repeatAfter = 190;
const repeatEvery = 50;

export interface Piece {
  kind: number;
  x: number;
  y: number;
  cells: [number, number][];
}

/** Pieces fall: a full line goes away. Up turns, OK drops. */
export class BlocksGame implements Game {
  readonly width = 26;
  readonly height = rows;
  readonly winners: number[] = [];
  over = false;
  level = 1;
  /** The kinds of the squares that lie there, or -1. */
  readonly field: number[][] = Array.from({ length: rows }, () => Array<number>(columns).fill(-1));
  piece: Piece;
  private next: number;
  private bag: number[] = [];
  private points = 0;
  private lines = 0;
  private waited = 0;
  private held: Button | undefined;
  private holding = 0;
  private fast = false;

  constructor(_seats = 1, private readonly random: Random = Math.random) {
    this.piece = this.make(this.pick());
    this.next = this.pick();
  }

  get scores(): Score[] {
    return [{ seats: [0], value: this.points }];
  }

  /** Each kind comes once before any comes again. */
  private pick(): number {
    if (this.bag.length === 0) this.bag = shapes.map((_, i) => i);
    return this.bag.splice(Math.floor(this.random() * this.bag.length), 1)[0]!;
  }

  private make(kind: number): Piece {
    const { size, cells } = shapes[kind]!;
    return { kind, x: Math.floor((columns - size) / 2), y: kind === 0 ? -1 : 0, cells };
  }

  private fits({ x, y, cells }: Piece): boolean {
    return cells.every(([cx, cy]) => {
      const [at, line] = [x + cx, y + cy];
      return at >= 0 && at < columns && line < rows && (line < 0 || this.field[line]![at] === -1);
    });
  }

  private attempt(change: Partial<Piece>): boolean {
    const next = { ...this.piece, ...change };
    if (!this.fits(next)) return false;
    this.piece = next;
    return true;
  }

  private turn(): void {
    const { size } = shapes[this.piece.kind]!;
    const cells = this.piece.cells.map(([x, y]): [number, number] => [size - 1 - y, x]);
    // Next to a wall or to the ground, it makes room for itself.
    for (const [dx, dy] of [[0, 0], [-1, 0], [1, 0], [0, -1], [-2, 0], [2, 0]] as const) {
      if (this.attempt({ cells, x: this.piece.x + dx, y: this.piece.y + dy })) return;
    }
  }

  private shift(button: Button): void {
    this.attempt({ x: this.piece.x + (button === "left" ? -1 : 1) });
  }

  press(_seat: number, button: Button): void {
    if (this.over) return;
    if (button === "up") this.turn();
    else if (button === "down") this.fast = true;
    else if (button === "ok") {
      while (this.attempt({ y: this.piece.y + 1 })) this.points += 2;
      this.land();
    } else {
      this.shift(button);
      this.held = button;
      this.holding = -repeatAfter;
    }
  }

  release(_seat: number, button: Button): void {
    if (button === "down") this.fast = false;
    if (button === this.held) this.held = undefined;
  }

  leave(): void {
    this.fast = false;
    this.held = undefined;
  }

  private get pace(): number {
    const usual = Math.max(90, 800 - 70 * (this.level - 1));
    return this.fast ? Math.min(45, usual) : usual;
  }

  step(ms: number): void {
    if (this.over) return;
    if (this.held) {
      this.holding += ms;
      for (; this.holding >= repeatEvery; this.holding -= repeatEvery) this.shift(this.held);
    }
    this.waited += ms;
    while (!this.over && this.waited >= this.pace) {
      if (this.fits({ ...this.piece, y: this.piece.y + 1 })) {
        this.waited -= this.pace;
        this.piece = { ...this.piece, y: this.piece.y + 1 };
        if (this.fast) this.points++;
      } else if (this.waited >= Math.max(this.pace, 400)) this.land(); // time to slide it
      else break;
    }
  }

  private land(): void {
    const { kind, x, y, cells } = this.piece;
    for (const [cx, cy] of cells) {
      // Over the top: there is no room left.
      if (y + cy < 0) this.over = true;
      else this.field[y + cy]![x + cx] = kind;
    }
    const left = this.field.filter((line) => line.includes(-1));
    const full = rows - left.length;
    this.field.splice(0, rows, ...Array.from({ length: full }, () => Array<number>(columns).fill(-1)), ...left);
    this.points += worth[full]! * this.level;
    this.lines += full;
    this.level = 1 + Math.floor(this.lines / 10);
    this.waited = 0;
    // The next one does not fall with the button of this one.
    this.fast = false;
    this.piece = this.make(this.next);
    this.next = this.pick();
    if (!this.fits(this.piece)) this.over = true;
  }

  draw(pen: Pen): void {
    pen.box(left, 0, columns, rows, "ink", { alpha: 0.06, round: 0.2 });
    const square = (x: number, y: number, kind: number, alpha = 1) => pen.box(left + x + 0.04, y + 0.04, 0.92, 0.92, colours[kind]!, { round: 0.16, alpha });
    this.field.forEach((line, y) => line.forEach((kind, x) => kind >= 0 && square(x, y, kind)));
    if (!this.over) {
      const { kind, cells } = this.piece;
      let shade = this.piece;
      for (let down = shade; this.fits(down); down = { ...down, y: down.y + 1 }) shade = down;
      for (const [x, y] of cells) if (shade.y + y >= 0) square(shade.x + x, shade.y + y, kind, 0.25);
      for (const [x, y] of cells) if (this.piece.y + y >= 0) square(this.piece.x + x, this.piece.y + y, kind);
    }
    for (const [x, y] of shapes[this.next]!.cells) square(columns + 2 + x, 1 + y, this.next);
  }
}
