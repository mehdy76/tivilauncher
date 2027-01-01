// When the screen protects itself, and with what it shows.
import type { Messages } from "../i18n";
import { capital } from "../screens/build";
import { modules } from "../modules";
import type { Snapshot } from "../types";
import { delayOf, saverOf } from "./options";

/** After this much of a saver, every pixel is off. */
export const blackAfter = 30 * 60 * 1000;

/** "dim" darkens the page, "saver" covers it, "black" covers it for good. */
export type Phase = "" | "dim" | "saver" | "black";

/** Something is going on that the screen must show, or that plays. */
export function blocked(snapshot: Snapshot): boolean {
  const { stage, voice, assistant, update, apps, twitch, screen } = snapshot;
  if (snapshot.sleep.warning) return true; // the TV is about to sleep: say it
  if (snapshot.menu.black) return true; // darker than any saver
  // Only the page alone: an application has a picture of its own.
  if (stage.layer !== "" || stage.pending) return true;
  if (voice.status !== "" || assistant.busy || snapshot.reading) return true;
  if (update.status === "installing" || snapshot.videoEngine?.status === "downloading") return true;
  if (twitch.player.status === "starting" || apps.some(({ status }) => status === "starting")) return true;
  if (snapshot.cast?.airplay.code || snapshot.cast?.miracast.code) return true;
  // A code to read from the sofa, and to type on a phone.
  if (screen === "phone") return snapshot.phone.status === "ready";
  return (screen === "twitch" || screen === "jellyfin" || screen === "youtube") && snapshot[screen].status === "code";
}

/** idle is how long nothing was pressed; tried is "try it now" of the settings. */
export function phaseAt(snapshot: Snapshot, idle: number, tried = false): Phase {
  const saver = saverOf(snapshot.ui, snapshot.photos);
  if (saver === "off" || blocked(snapshot)) return "";
  const delay = delayOf(snapshot.ui) * 60 * 1000;
  if (!tried) {
    if (idle < delay) return "";
    if (idle >= delay + blackAfter) return "black";
  }
  // A small picture is a window above the page, which would cover a saver.
  return saver === "dim" || snapshot.stage.open.some(({ mode }) => mode === "corner") ? "dim" : "saver";
}

/** What the savers draw. */
export interface SaverData {
  apps: { id: string; name: string; icon: string; image: string; hue: number }[];
  time: string;
  date: string;
  /** Next to the time, empty when no module has any. */
  temperature: string;
  /** Ids of some photos, taken at random. */
  photos: string[];
}

export function saverData(snapshot: Snapshot, now: Date, t: Messages): SaverData {
  return {
    apps: snapshot.apps.map(({ id, name, icon, image, hue }) => ({ id, name, icon, image, hue })),
    time: now.toLocaleTimeString(t.locale, { hour: "2-digit", minute: "2-digit" }),
    date: capital(now.toLocaleDateString(t.locale, { weekday: "long", day: "numeric", month: "long" })),
    temperature: modules.map((module) => module.glance(snapshot, now, t)).find((glance) => glance?.plain)?.value ?? "",
    photos: snapshot.photos?.sample ?? [],
  };
}
