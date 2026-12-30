/**
 * The buttons that the page names. Everywhere, a button is known by the name that the
 * remote has for it: "OK", "Retour", "◀ ▶". This file alone knows what it is for the
 * page, and what a controller, a keyboard or a mouse has instead.
 */
import type { Kind } from "./device.svelte";

/** Keys, as KeyboardEvent.key names them, or as pad.ts does. */
const names: Record<string, string> = {
  OK: "Enter",
  Retour: "Escape", Back: "Escape",
  Haut: "ArrowUp", Up: "ArrowUp",
  Bas: "ArrowDown", Down: "ArrowDown",
  Gauche: "ArrowLeft", Left: "ArrowLeft",
  Droite: "ArrowRight", Right: "ArrowRight",
  "◀ ▶": "Sideways",
  Flèches: "Arrows", Arrows: "Arrows", "◀ ▲ ▼ ▶": "Arrows",
  Accueil: "Home", Home: "Home",
  Menu: "Menu",
  /** Not a button: what phrase() makes of "Hold OK:" for a mouse. */
  "Hold OK": "Options",
  X: "Erase", Y: "Voice", LB: "PreviousTab", RB: "NextTab", LT: "PageUp", RT: "PageDown",
};

export type Arm = "up" | "down" | "left" | "right";
/** How a button is drawn. Those of a controller have the names of Xbox, without any logo. */
export type Face =
  | { kind: "round" | "bumper" | "trigger"; text: string }
  | { kind: "cross"; arms: Arm[] }
  | { kind: "menu" | "home" }
  | { kind: "key"; text: string }
  | { kind: "mouse"; side: "left" | "right" | "wheel" };

const onPad: Record<string, Face> = {
  Enter: { kind: "round", text: "A" },
  Escape: { kind: "round", text: "B" },
  Erase: { kind: "round", text: "X" },
  Voice: { kind: "round", text: "Y" },
  PreviousTab: { kind: "bumper", text: "LB" },
  NextTab: { kind: "bumper", text: "RB" },
  PageUp: { kind: "trigger", text: "LT" },
  PageDown: { kind: "trigger", text: "RT" },
  ArrowUp: { kind: "cross", arms: ["up"] },
  ArrowDown: { kind: "cross", arms: ["down"] },
  ArrowLeft: { kind: "cross", arms: ["left"] },
  ArrowRight: { kind: "cross", arms: ["right"] },
  Sideways: { kind: "cross", arms: ["left", "right"] },
  Arrows: { kind: "cross", arms: ["up", "down", "left", "right"] },
  Menu: { kind: "menu" },
  Home: { kind: "home" },
};

/** The key of a button, "" when the name is not one. */
export const keyNamed = (name: string): string => (Object.hasOwn(names, name) ? names[name]! : "");

const keyFaces = (language: string): Record<string, Face> => {
  const french = language.startsWith("fr");
  const key = (text: string): Face => ({ kind: "key", text });
  return {
    Enter: key(french ? "Entrée" : "Enter"), Escape: key(french ? "Échap" : "Esc"), Menu: key("M"), Home: key("H"), Voice: key("V"),
    ArrowUp: key("↑"), ArrowDown: key("↓"), ArrowLeft: key("←"), ArrowRight: key("→"), Sideways: key("← →"), Arrows: key("← ↑ ↓ →"),
  };
};

/** The right button goes back, but where holding OK does something: see Pointer.svelte. */
const onMouse: Record<string, Face> = {
  Enter: { kind: "mouse", side: "left" },
  Escape: { kind: "mouse", side: "right" },
  Options: { kind: "mouse", side: "right" },
  Home: { kind: "mouse", side: "wheel" },
};

/** The drawing for a device, none when the name on the remote is the right one. A click
    on a hint does what it says: with a mouse, the others keep the look of keys. */
export function faceOf(name: string, kind: Kind, language = "fr"): Face | undefined {
  const key = keyNamed(name);
  if (kind === "remote") return undefined;
  if (kind === "pad") return onPad[key];
  return (kind === "mouse" ? onMouse[key] : undefined) ?? keyFaces(language)[key];
}

// Elsewhere these words mean something else: "Menu > Réglages", "Home screen".
const verbs = "maintenir|maintenez|garder|gardez|appuyez sur|appuyer sur|holding|hold|press";
const button = new RegExp(`(?<![\\p{L}\\p{N}])(?:OK|(?<=(?:${verbs})\\s)(?:Accueil|Home|Retour|Back|Bas|Down|Menu)|(?<=OK (?:ou|or)\\s)(?:Droite|Right))(?![\\p{L}\\p{N}])`, "giu");

// "Hold OK: options" is what the right button of a mouse does at once.
const holding = /(?<![\p{L}\p{N}])(?:maintenir|hold) OK(?=\s?:)/giu;

/** A sentence cut around the buttons that it names. */
export function phrase(text: string, kind: Kind = "pad"): { text: string; button: boolean }[] {
  const parts: { text: string; button: boolean }[] = [];
  let from = 0;
  if (kind === "mouse") text = text.replace(holding, "\0");
  for (const { 0: found, index } of text.matchAll(kind === "mouse" ? new RegExp(`\0|${button.source}`, "giu") : button)) {
    const name = found === "\0" ? "Hold OK" : found;
    if (!keyNamed(name)) continue; // not with its capital: an ordinary word
    if (index > from) parts.push({ text: text.slice(from, index), button: false });
    parts.push({ text: name, button: true });
    from = index + found.length;
  }
  if (from < text.length) parts.push({ text: text.slice(from), button: false });
  return parts;
}
