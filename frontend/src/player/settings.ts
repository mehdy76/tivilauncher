import type { Rect } from "./geometry";
import { readQuality, type Quality } from "./quality";

/** With "full", the others play behind the main one. */
export const layouts = ["full", "corner", "side", "grid"] as const;
export type Layout = (typeof layouts)[number];
/** In the order of a clock, for one button to go through them. */
export const corners = ["bottom-right", "bottom-left", "top-left", "top-right"] as const;
export type Corner = (typeof corners)[number];
export const adSounds = ["full", "low", "off"] as const;
export type AdSound = (typeof adSounds)[number];

export interface ChatSettings extends Rect {
  /** Over the video, or next to it. */
  mode: "over" | "beside";
  /** In pixels of the 1080p page. */
  text: number;
  /** Opacity of what is behind the text. */
  ground: number;
}

/** What the user chose in the player. Go keeps it as it is. */
export interface PlayerSettings {
  /** Before 2, the text of the chat was 28 at least, and at first. */
  version: 2;
  layout: Layout;
  corner: Corner;
  chat: ChatSettings;
  ads: AdSound;
  /** Of the main stream. Twitch chooses for the small ones. */
  quality: Quality;
}

export const limits = {
  width: [0.16, 0.5],
  height: [0.2, 0.9],
  // Smaller than anywhere else: the chat is there to glance at, over a video.
  text: [12, 48],
  ground: [0, 1],
} as const;

export const defaults: PlayerSettings = {
  version: 2,
  layout: "corner",
  corner: "bottom-right",
  // Above the small picture, at its usual place.
  chat: { mode: "over", x: 0.7, y: 0.05, width: 0.27, height: 0.58, text: 20, ground: 0.5 },
  ads: "low",
  quality: "auto",
};

const clamp = (value: number, from: number, to: number): number => Math.min(Math.max(value, from), to);
/** Steps add up without the noise of floating point. */
const tidy = (value: number): number => Math.round(value * 1000) / 1000;

/** Keeps the chat on the screen. */
export function fitChat(chat: ChatSettings): ChatSettings {
  const width = clamp(chat.width, ...limits.width);
  const height = clamp(chat.height, ...limits.height);
  return {
    ...chat,
    width: tidy(width),
    height: tidy(height),
    x: tidy(clamp(chat.x, 0, 1 - width)),
    y: tidy(clamp(chat.y, 0, 1 - height)),
    text: Math.round(clamp(chat.text, ...limits.text)),
    ground: tidy(clamp(chat.ground, ...limits.ground)),
  };
}

/** Reads a file that may be missing, old, or edited by hand. */
export function readSettings(value: unknown): PlayerSettings {
  const given = (typeof value === "object" && value !== null ? value : {}) as Record<string, unknown>;
  const chat = (typeof given["chat"] === "object" && given["chat"] !== null ? given["chat"] : {}) as Record<string, unknown>;
  const one = <T extends string>(list: readonly T[], name: unknown, usual: T): T => list.find((item) => item === name) ?? usual;
  const number = (name: "x" | "y" | "width" | "height" | "text" | "ground"): number => {
    const found = chat[name];
    return typeof found === "number" && Number.isFinite(found) ? found : defaults.chat[name];
  };
  const oldText = given["version"] !== defaults.version && chat["text"] === 28;
  return {
    version: defaults.version,
    layout: one(layouts, given["layout"], defaults.layout),
    corner: one(corners, given["corner"], defaults.corner),
    ads: one(adSounds, given["ads"], defaults.ads),
    quality: readQuality(given["quality"]),
    chat: fitChat({
      mode: one(["over", "beside"] as const, chat["mode"], defaults.chat.mode),
      x: number("x"), y: number("y"), width: number("width"), height: number("height"), text: oldText ? defaults.chat.text : number("text"), ground: number("ground"),
    }),
  };
}
