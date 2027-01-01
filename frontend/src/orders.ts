import type { Backend } from "./backend";
import type { Intent, Screen } from "./types";

/** What an order did: something that shows by itself, nothing, or it is for the caller. */
export type Outcome = "quiet" | "shown" | "nothing" | "other";

const screens: Partial<Record<Intent["kind"], Screen>> = { news: "news", stats: "stats" };

/** Carries out the orders that are the same on the home screen and over an application. */
export async function carryOut(backend: Backend, { kind, text, number }: Intent): Promise<Outcome> {
  const screen = screens[kind];
  if (screen) return await backend.show(screen), "shown";
  switch (kind) {
    case "radio":
      return await backend.playRadio(text), "quiet";
    case "noise":
      return await backend.makeNoise(text), "quiet"; // once it is over
    case "radio_stop":
      return await backend.stopRadio(), "quiet";
    case "volume_up":
      return await backend.volume("up"), "quiet";
    case "volume_down":
      return await backend.volume("down"), "quiet";
    case "mute":
      return await backend.volume("mute"), "quiet";
    case "volume_set":
      return await backend.setVolume(number), "quiet";
    case "pause":
    case "play":
    case "next":
    case "previous":
      return (await backend.control(kind)) ? "quiet" : "nothing";
    case "site":
      return await backend.openSite(text), "shown";
    case "browse":
      return await backend.browse(text), "shown";
  }
  return "other";
}
