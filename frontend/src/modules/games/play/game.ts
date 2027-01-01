// What every game is made of. They know neither the page nor the phones: time goes by
// step, and what the hands do comes by press and release.

export type Button = "up" | "down" | "left" | "right" | "ok";

/** From the theme: the players and the pieces have those of the measures, told apart by everyone. */
export type Colour = "ink" | "soft" | "ground" | 0 | 1 | 2 | 3 | 4 | 5;

/** Draws in the units of the game. */
export interface Pen {
  box(x: number, y: number, width: number, height: number, colour: Colour, more?: { round?: number; alpha?: number }): void;
  disc(x: number, y: number, radius: number, colour: Colour, alpha?: number): void;
  /** In the middle of x and y. size is the height of the letters. */
  text(words: string, x: number, y: number, size: number, colour: Colour): void;
}

export interface Score {
  /** From 0, in the order of the players. None for the computer. */
  seats: number[];
  value: number;
}

export interface Game {
  readonly width: number;
  readonly height: number;
  readonly over: boolean;
  readonly scores: Score[];
  /** Once over: the seats that won. Without any, nobody did. */
  readonly winners: number[];
  /** Lives or level, when there are some. */
  readonly lives?: number;
  readonly level?: number;
  /** In milliseconds, a few at a time. */
  step(ms: number): void;
  press(seat: number, button: Button): void;
  release(seat: number, button: Button): void;
  /** The phone of a player went away. */
  leave(seat: number): void;
  draw(pen: Pen): void;
}

export type Random = () => number;

/** A tap moves a little, even when it is shorter than a picture. */
const shortest = 90;

/** Two opposite buttons that are held, such as left and right. */
export class Stick {
  private readonly since = new Map<Button, number>();
  private readonly until = new Map<Button, number>();
  private time = 0;

  constructor(private readonly less: Button, private readonly more: Button) {}

  press(button: Button): void {
    if (button !== this.less && button !== this.more) return;
    this.since.set(button, this.time);
    this.until.set(button, Infinity);
  }

  release(button: Button): void {
    const since = this.since.get(button);
    if (since !== undefined && this.until.get(button) === Infinity) this.until.set(button, Math.max(this.time, since + shortest));
  }

  drop(): void {
    this.until.clear();
  }

  /** -1, 0 or 1, for the time that goes by. */
  step(ms: number): number {
    const held = (button: Button) => ((this.until.get(button) ?? -1) > this.time ? 1 : 0);
    const way = held(this.more) - held(this.less);
    this.time += ms;
    return way;
  }
}

export const clamp = (value: number, least: number, most: number): number => Math.max(least, Math.min(most, value));
