import type { SimulatedModule } from "../dev";

// ?screen=videos. Its files are those of ../files/dev.ts.
export const simulated: SimulatedModule = {
  tile: { id: "videos", name: "Vidéos", icon: "videos", image: "", url: "", hue: 5, status: "idle", view: "videos", source: "", reason: "" },
  state: {},
  call: async (method) => Promise.reject(new Error(method)),
};
