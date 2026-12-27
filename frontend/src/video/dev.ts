import { simulatePad } from "../input/dev";
import type { Word } from "../player/link";
import type { Link } from "./link";
import { defaults } from "./session.svelte";
import type { Chapter, Order, Settings, Track, View } from "./types";

// Development only: /video.html shows the menus over a picture that stands for the video,
// with a line that stands for the subtitles. In the address:
// &state=loading, slow, missing, unreadable, engine, ended (&next=no for the last one of
// the folder) or paused; &tracks=none or many; &chapters=40; &title=long; &resumed=2530;
// &duration=0 for a file that does not say it; &picture=white, black or scene; &small.
// &pad for a controller: see ../input/dev.ts.
// &press=doo presses keys at once: d for down, o for OK, b for Back and so on.
const query = new URLSearchParams(location.search);
const state = query.get("state") ?? "";
const duration = Number(query.get("duration") ?? 7512);
const resumed = Number(query.get("resumed") ?? 0);

const grounds: Record<string, string> = {
  white: "white",
  black: "black",
  scene: "radial-gradient(circle at 72% 30%, #ffe3ae 0 5%, #f0a35e 12%, transparent 45%), linear-gradient(#27466e, #b4705a 58%, #33272f 58%, #15151d)",
};

const ground = document.createElement("div");
ground.style.cssText = `position:absolute;inset:0;background:${grounds[query.get("picture") ?? "scene"]}`;
const line = document.createElement("p");
line.textContent = "Ici passent les sous-titres.";
line.style.cssText = "position:absolute;inset:auto 0 4%;margin:0;text-align:center;color:white;font:600 4.500vh sans-serif;-webkit-text-stroke:.6vh black;paint-order:stroke fill";
ground.append(line);
document.body.prepend(ground);

const audios: Track[] = [
  { id: 1, language: "fre", title: "VFF", codec: "eac3", channels: 6, default: true },
  { id: 2, language: "eng", title: "English", codec: "truehd", channels: 8 },
  { id: 3, language: "eng", title: "Commentaire du réalisateur et du chef opérateur, enregistré pour les vingt ans du film", codec: "aac", channels: 2 },
];
const subtitles: Track[] = [
  { id: 1, language: "fre", codec: "subrip", forced: true },
  { id: 2, language: "fre", title: "SDH", codec: "hdmv_pgs_subtitle" },
  { id: 3, language: "fr-CA", codec: "subrip" },
  { id: 4, language: "eng", codec: "ass", external: true },
];
const many = ["ger", "spa", "ita", "por", "pt-BR", "dut", "pol", "rus", "jpn", "chi", "kor", "ara", "tur", "swe", "dan", "fin", "nor", "und"]
  .map((language, i): Track => ({ id: i + 5, language, codec: "hdmv_pgs_subtitle" }));

const count = Number(query.get("chapters") ?? 6);
const names = ["Prologue", "", "La traversée du désert, sous une chaleur de plomb et sans une goutte d’eau", "Le marché", "", "Retrouvailles"];
const chapters = Array.from({ length: count }, (_, i): Chapter => ({ title: names[i % names.length]!, time: (i * duration) / count }));

const none = query.get("tracks") === "none";
const next = query.get("next") !== "no";
const long = query.get("title") === "long";

let view: View = {
  serial: 1,
  video: 1,
  title: long ? "Le fabuleux et très long voyage de la famille Marmotte à travers les montagnes, les plaines et les mers, version longue restaurée en 4K avec les scènes coupées et les commentaires (1998)" : "Les Marmottes, S2 É4 : Le grand départ",
  position: state === "ended" ? duration : resumed || 1290,
  duration,
  paused: state === "paused",
  loading: state === "loading" || state === "slow",
  speed: 1,
  audio: none ? 0 : 1,
  subtitle: 0,
  audios: none ? [] : audios,
  subtitles: none ? [] : query.get("tracks") === "many" ? [...subtitles, ...many] : subtitles,
  previous: true,
  next,
  ...(next && { nextTitle: "Les Marmottes, S2 É5 : L’hiver arrive" }),
  error: state === "missing" || state === "unreadable" || state === "engine" ? state : "",
  ended: state === "ended",
  resumed,
  chapters,
  picture: { width: 3840, height: 1608, hdr: true, codec: "hevc", hardware: !query.has("processor") },
};
let settings: Settings = { ...defaults };
let since = performance.now();
let hear: (view: View) => void = () => {};

/** What the player would tell once it has done it. */
function become(news: Partial<View>): void {
  const now = performance.now();
  const runs = !view.paused && !view.loading && !view.ended && !view.error;
  const position = Math.min(duration || Infinity, view.position + (runs ? ((now - since) / 1000) * view.speed : 0));
  since = now;
  view = { ...view, position, ...news, serial: view.serial + 1 };
  hear(view);
}

function obey({ do: action, value = 0 }: Order): void {
  if (action === "play") become({ paused: false, error: "" });
  else if (action === "pause") become({ paused: true });
  else if (action === "seek") become({ position: value, ended: false });
  else if (action === "audio") become({ audio: value });
  else if (action === "subtitle") become({ subtitle: value });
  else if (action === "speed") become({ speed: value });
  else if (action === "next") {
    const title = view.nextTitle ?? "";
    become({ video: view.video + 1, title, position: 0, resumed: 0, ended: false, error: "", loading: true, paused: false, nextTitle: `${title} bis` });
    setTimeout(() => become({ loading: false }), 1500);
  }
}

const keys: Record<string, string> = { l: "ArrowLeft", r: "ArrowRight", u: "ArrowUp", d: "ArrowDown", o: "Enter", b: "Escape" };

export const simulated: Link = {
  state: async () => ({ view, settings }),
  onView: (_, listener) => {
    hear = listener;
    // The end comes by itself.
    setInterval(() => {
      const position = view.position + ((performance.now() - since) / 1000) * view.speed;
      if (duration && position >= duration && !view.paused && !view.loading && !view.ended && !view.error) become({ ended: true });
    }, 500);
  },
  onWord: (listener: (word: Word) => void) => {
    simulatePad(({ up, key, repeat }) => !up && listener({ from: "host", key, repeat, pad: true }), { F10: "Menu" });
    setTimeout(() => [...(query.get("press") ?? "")].forEach((key) => listener({ from: "host", key: keys[key]!, repeat: false, pad: query.has("pad") })), 300);
  },
  send: (order) => {
    console.info("send", JSON.stringify(order));
    setTimeout(() => obey(order), 150);
  },
  save: (changed) => {
    settings = changed;
    console.info("save", JSON.stringify(changed));
  },
  cover: (bottom, left) => {
    line.style.bottom = `${Math.max(4, bottom * 100 + 1)}%`;
    line.style.textAlign = left ? "left" : "center";
    line.style.paddingLeft = left ? "2%" : "0";
  },
  leave: async () => {
    console.info("leave");
    return true;
  },
  close: () => console.info("close"),
  small: () => query.has("small"),
};
