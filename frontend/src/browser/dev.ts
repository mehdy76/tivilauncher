import { deviceAsked, simulatePad } from "../input/dev";
import { device } from "../input/device.svelte";
import type { Scene } from "./link";
import type { Session } from "./session.svelte";

const bar = { number: 1, host: "fr.wikipedia.org", secure: true, loading: true };
const scenes: Record<string, Omit<Scene, "bar">> = {
  menu: {
    show: "menu",
    page: {
      title: "Lyon — Wikipédia, l’encyclopédie libre", host: "fr.wikipedia.org", address: "https://fr.wikipedia.org/wiki/Lyon",
      back: true, forward: true, kept: true, pinned: false, zoom: 100, pointer: false, blocking: true, blocker: true,
    },
  },
  keyboard: { show: "keyboard", purpose: "search", label: "Rechercher sur Wikipédia", value: "Vieux Lyon" },
  list: { show: "list", purpose: "select", label: "Langue", options: Array.from({ length: 24 }, (_, i) => `Langue numéro ${i + 1}`), selected: 4 },
  dialog: { show: "dialog", kind: "confirm", label: "Voulez-vous vraiment quitter cette page ?" },
  error: { show: "error", kind: "certificate", label: "exemple.fr" },
  article: {
    show: "article",
    article: { title: "Un titre assez long pour tenir sur deux lignes à l’écran", blocks: Array.from({ length: 12 }, (_, i) => ({ kind: i % 5 === 3 ? "title" : "text", text: "Du texte à lire tranquillement. ".repeat(i % 5 === 3 ? 1 : 8) })) },
  },
};

/** One scene over a grey page, moved with a keyboard. */
export function simulate(session: Session, show: string): void {
  document.body.style.background = "#8a8f98";
  session.change({ ...(scenes[show] ?? scenes["menu"]!), bar });
  device.follow(deviceAsked());
  simulatePad((press) => !press.up && device.controller(press) && session.press(press), { F8: "Menu" });
  addEventListener("keydown", ({ key, repeat }) => device.key({ key, repeat }) && session.press({ key: key.length === 1 ? `+${key}` : key, repeat }));
}
