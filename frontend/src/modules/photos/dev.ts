import type { SimulatedModule } from "../dev";
import { drawn } from "../files/dev";
import type { PhotosSnapshot } from "./types";

// ?screen=photos, &photos=unconfigured (or scanning, unreachable, empty) for the folders chosen
// on the PC. Its files are those of ../files/dev.ts.
const status = (new URLSearchParams(location.search).get("photos") ?? "ready") as PhotosSnapshot["status"];

export const simulated: SimulatedModule = {
  tile: { id: "photos", name: "Photos", icon: "photos", image: "", url: "", hue: 60, status: "idle", view: "photos", source: "", reason: "" },
  state: { status, sample: status === "ready" ? Array.from({ length: 12 }, (_, n) => drawn(n * 3)) : [] } satisfies PhotosSnapshot,
  call: async (method) => Promise.reject(new Error(method)),
};
