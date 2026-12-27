import type { AdSound, Layout } from "./settings";
import type { BarAction, BreakAction, LiveAction, Notice, TuneStep } from "./session.svelte";

// What the player says and the messages of the launcher do not have.
const fr = {
  videoEnded: "La vidéo est terminée.",
  close: "Fermer",
  controls: "Commandes",
  others: "Autres directs",
  switch: "Direct suivant",
  up: "Haut",
  left: "Gauche",
  bar: {
    pause: "Pause", add: "Ajouter un direct", lives: "Autres directs", next: "Direct suivant", layout: "Disposition", corner: "Déplacer les vignettes",
    chat: "Chat", tune: "Régler le chat", ads: "Son des publicités", close: "Fermer ce direct",
  } satisfies Record<BarAction, string>,
  layouts: { corner: "vignettes", side: "colonne", grid: "mosaïque" } satisfies Record<Layout, string>,
  chat: { off: "masqué", over: "sur la vidéo", beside: "à côté" },
  ads: { full: "normal", low: "réduit", off: "coupé" } satisfies Record<AdSound, string>,
  break: "Pause publicitaire",
  breakActions: { switch: "Changer de stream", next: "Direct suivant", ads: "Son des publicités", stay: "Continuer" } satisfies Record<BreakAction, string>,
  choose: "Choisir",
  lives: "Directs",
  nobody: "Aucune autre chaîne suivie n’est en direct.",
  all: "Toutes les chaînes",
  onScreen: "À l’écran",
  offers: { watch: "Regarder", beside: "Ajouter à côté", front: "Mettre en grand", close: "Fermer" } satisfies Record<LiveAction, string>,
  tune: { place: "Position", size: "Taille", text: "Texte", ground: "Fond" } satisfies Record<TuneStep, string>,
  tuneKeys: { place: "Déplacer", size: "Agrandir ou réduire", text: "Taille du texte", ground: "Opacité du fond" } satisfies Record<TuneStep, string>,
  next: "Suivant",
  done: "Terminer",
  connecting: "Connexion au chat…",
  notices: {
    coming: (name: string) => `${name} arrive dès la fin de la publicité`,
    offline: (name: string) => `${name} n’est pas en direct`,
    blocked: (name: string) => `${name} n’a pas pu démarrer`,
    ended: (name: string) => `${name} a terminé son direct`,
    full: () => "Quatre directs au plus : fermez-en un d’abord",
  } satisfies Record<Notice["what"], (name: string) => string>,
};
const en: typeof fr = {
  videoEnded: "The video has ended.",
  close: "Close",
  controls: "Controls",
  others: "Other streams",
  switch: "Next stream",
  up: "Up",
  left: "Left",
  bar: {
    pause: "Pause", add: "Add a stream", lives: "Other streams", next: "Next stream", layout: "Layout", corner: "Move the small pictures",
    chat: "Chat", tune: "Adjust the chat", ads: "Sound of the ads", close: "Close this stream",
  },
  layouts: { corner: "small pictures", side: "column", grid: "mosaic" },
  chat: { off: "hidden", over: "over the video", beside: "next to it" },
  ads: { full: "normal", low: "low", off: "off" },
  break: "Ad break",
  breakActions: { switch: "Change stream", next: "Next stream", ads: "Sound of the ads", stay: "Keep watching" },
  choose: "Choose",
  lives: "Live channels",
  nobody: "No other followed channel is live.",
  all: "All the channels",
  onScreen: "On screen",
  offers: { watch: "Watch", beside: "Add beside", front: "Make it large", close: "Close" },
  tune: { place: "Position", size: "Size", text: "Text", ground: "Background" },
  tuneKeys: { place: "Move", size: "Larger or smaller", text: "Size of the text", ground: "Opacity of the background" },
  next: "Next",
  done: "Done",
  connecting: "Connecting to the chat…",
  notices: {
    coming: (name) => `${name} comes right after the ad`,
    offline: (name) => `${name} is not live`,
    blocked: (name) => `${name} could not start`,
    ended: (name) => `${name} has ended the stream`,
    full: () => "Four streams at most: close one first",
  },
};

export type Words = typeof fr;
export const wordsFor = (locale: string): Words => (locale.startsWith("fr") ? fr : en);
