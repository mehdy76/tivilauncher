declare module "../../types" {
  interface Modules {
    games: { state: GamesSnapshot; screens: never };
  }
}

/** Mirrors games.State. */
export interface GamesSnapshot {
  /** The best scores, by game. */
  best: Partial<Record<GameId, number>>;
}

/** Mirrors games.IDs. */
export type GameId = "snake" | "pong" | "bricks" | "blocks" | "numbers";

export type Phase = "menu" | "lobby" | "playing" | "paused" | "over";

/** What phones are told. */
export interface ShownGame {
  /** "" in the menu. */
  id: GameId | "";
  phase: Phase;
  /** The phones that play, in the order of their colours. */
  seats: number[];
  /** How many can play together. */
  max: number;
  scores: { /** The places in seats. */ seats: number[]; value: number }[];
  best: number;
  record: boolean;
  /** The places in seats. */
  winners: number[];
}
