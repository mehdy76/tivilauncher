import type { SimulatedModule } from "../dev";
import type { GameId, GamesSnapshot } from "./types";

const state: GamesSnapshot = { best: { snake: 18, blocks: 4280 } };
let changed = (): void => {};

export const simulated: SimulatedModule = {
  tile: { id: "games", name: "Jeux", icon: "games", image: "", url: "", hue: 275, status: "idle", view: "games", source: "", reason: "" },
  state,
  follow: (listener) => (changed = listener),
  call: async (_method, argument) => {
    const { game, score } = argument as { game: GameId; score: number };
    state.best[game] = Math.max(state.best[game] ?? 0, score);
    changed();
  },
};
