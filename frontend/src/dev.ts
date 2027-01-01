import { hueOf } from "./screens/browser";
import { trial } from "./saver/trial.svelte";
import { arrange } from "./arrange";
import { deviceAsked, simulatePad } from "./input/dev";
import type { Backend } from "./backend";
import { photo, played } from "./music/music.dev";
import { simulatedStage, simulateStage } from "./multitask.dev";
import { simulatedNoise, silence } from "./noise.dev";
import type { SimulatedModule } from "./modules/dev";
import type { Choice } from "./screens/assistant";
import { simulatedConnections } from "./screens/connections.dev";
import { robot, simulatedPc } from "./screens/settingsPc.dev";
import { simulatedEnd, simulatedStats } from "./screens/stats.dev";
import { picture, simulatedFollowing, simulatedTwitch } from "./screens/twitch/dev";
import type { AppSnapshot, CastReceiver, Intent, Item, ModuleId, Modules, Site, Snapshot, TwitchSnapshot, Video } from "./types";

// Development only. The query string selects a state to look at, for example
// ?theme=graphite&layout=shelf&language=en&youtube=error:timeout&alerts&apps=4&menu=failed
// ?screen=twitch&twitch=code (or any status, "empty", or a number of channels)
// ?screen=twitch&adding (or adding=replacing, adding=leaving) chooses a channel for the player
// ?screen=jellyfin&jellyfin=code (or any status, or "resume,latest" as two numbers)
// ?screen=youtube&subscriptions=code (or any status, or "recent,earlier" as two numbers)
// ?screen=server
// ?screen=radio, &radio=fip to play one, &radio=dead for a stream that does not answer
// ?screen=stats&stats=novalues: see screens/stats.dev.ts
// ?screen=wifi, ethernet or bluetooth: see screens/connections.dev.ts
// ?screen=phone&phone=starting (or ready, failed)&paired
// ?screen=settings&unsaved&update=ready (or current, checking, downloading, offline, failed, off, installing)
// ?screen=settings&settings=home,apps opens its pages: see screens/settingsPc.dev.ts
// ?voice=listening (or transcribing, or a code), ?say=ask (or any kind of intent) answers the microphone button, F8
// ?engine=ask, downloading, or failed (also failed:offline, failed:disk): what reads the videos is not there
// ?layer=home, switcher, card or app: see multitask.dev.ts
// ?pad for a controller, ?device=keyboard or mouse: see input/dev.ts
// ?keys=ok,right,back presses them by itself, one every 400 ms: to look at what is behind a few of them
// F10 stands for the Power button.
const query = new URLSearchParams(location.search);

/** Each module simulates its half in Go. */
const modules = Object.values(import.meta.glob<SimulatedModule>("./modules/*/dev.ts", { eager: true, import: "simulated" }));

const all: AppSnapshot[] = [
  { id: "youtube", name: "YouTube", icon: "youtube", image: "", url: "", hue: 25, status: "idle", view: "", source: "youtube", reason: "" },
  { id: "jellyfin", name: "Jellyfin", icon: "jellyfin", image: "", url: "", hue: 295, status: "idle", view: "", source: "jellyfin", reason: "" },
  { id: "twitch", name: "Twitch", icon: "twitch", image: "", url: "", hue: 325, status: "idle", view: "twitch", source: "", reason: "" },
  { id: "steam", name: "Steam", icon: "steam", image: "", url: "", hue: 215, status: "idle", view: "", source: "", reason: "" },
  ...modules.map(({ tile }) => tile),
  { id: "assistant", name: "Assistant", icon: "assistant", image: "", url: "", hue: 165, status: "idle", view: "assistant", source: "", reason: "" },
  { id: "news", name: "Actualités", icon: "news", image: "", url: "", hue: 100, status: "idle", view: "news", source: "", reason: "" },
  { id: "browser", name: "Navigateur", icon: "browser", image: "", url: "", hue: 200, status: "idle", view: "browser", source: "", reason: "" },
  { id: "radio", name: "Radio", icon: "radio", image: "", url: "", hue: 50, status: "idle", view: "radio", source: "", reason: "" },
  { id: "airplay", name: "AirPlay", icon: "airplay", image: "", url: "", hue: 250, status: "idle", view: "airplay", source: "", reason: "" },
  { id: "miracast", name: "Miracast", icon: "cast", image: "", url: "", hue: 190, status: "idle", view: "miracast", source: "", reason: "" },
  { id: "tiktok", name: "TikTok", icon: "tiktok", image: "", url: "https://www.tiktok.com/foryou", hue: 350, status: "idle", view: "", source: "", reason: "" },
  { id: "instagram", name: "Instagram", icon: "instagram", image: "", url: "https://www.instagram.com/reels/", hue: 340, status: "idle", view: "", source: "", reason: "" },
  { id: "other", name: "Médiathèque", icon: "", image: "", url: "", hue: 160, status: "idle", view: "", source: "", reason: "" },
  // Sites kept on the home screen: ?apps=20 for all of them.
  ...["Arte", "France Télévisions", "Allociné", "Le site d’une chaîne au nom très long", "Molotov", "Le Monde", "Wikipédia", "Marmiton", "Deezer", "Crunchyroll", "GitHub", "OpenStreetMap"]
    .map((name, i): AppSnapshot => ({ id: `site${i}`, name, icon: "", image: "", url: "https://example.com/", hue: (i * 47 + 20) % 360, status: "idle", view: "", source: "", reason: "" })),
];

const wanted = query.get("twitch") ?? "8";
const twitch: TwitchSnapshot = {
  adding: query.has("adding"),
  replacing: ["replacing", "leaving"].includes(query.get("adding") ?? ""),
  leaving: query.get("adding") === "leaving",
  status: (wanted === "empty" || Number(wanted) ? "ready" : wanted) as TwitchSnapshot["status"],
  code: "ABCDEFGH",
  url: "https://www.twitch.tv/activate?public=true&device-code=ABCDEFGH",
  items: ["ready", "offline"].includes(wanted) || wanted === "empty" || Number(wanted)
    ? simulatedFollowing.slice(0, wanted === "empty" ? 0 : Number(wanted) || undefined)
    : null,
  player: { channel: "", status: "idle", reason: "" },
};

const shows = [
  ["Severance", "Bonjour, Mme Selvig", 2, 1, 2025, 34, 0.35],
  ["Le Comte de Monte-Cristo", "", 0, 0, 2024, 112, 0.6],
  ["Un très long titre de série qui ne tient pas", "Pilote", 1, 12, 2020, 5, 0.9],
  ["Dune", "", 0, 0, 2021, 0, 0],
] as const;

const library = query.get("jellyfin") ?? "5,12";
const lengths = library.split(",").map(Number);
const row = (name: string, length: number): Item[] =>
  Array.from({ length: length || 0 }, (_, i) => {
    const [title, subtitle, season, episode, year, minutes, progress] = shows[i % shows.length]!;
    const started = name === "resume";
    return {
      id: name + i, title, subtitle, season, episode, year, image: i % 6 === 5 ? "" : picture(i + name.length, 640, 360),
      minutes: started ? minutes || 20 : 0, progress: started ? progress || 0.1 : 0,
    };
  });

const uploads = [
  ["Pourquoi les ponts ne tombent pas", "Science étonnante", 1284],
  ["On a traversé l’Islande à vélo en plein hiver, et ce n’était pas prévu", "Carnets de route", 3723],
  ["Le meilleur pain sans pétrissage", "La cuisine de Paul", 605],
  ["Direct : lancement de la mission", "Espace & Cie", 0],
] as const;
const subscriptions = query.get("subscriptions") ?? "6,12";
const videos = (from: number, count: number, step: number): Video[] =>
  Array.from({ length: count || 0 }, (_, i) => {
    const [title, channel, seconds] = uploads[i % uploads.length]!;
    const published = new Date(Date.now() - (from + i * step) * 3_600_000).toISOString();
    return { id: `${from}-${i}`, title, channel, seconds: seconds || 900, live: from === 1 && !seconds, published, image: i % 7 === 6 ? "" : picture(from + i * 3, 640, 360) };
  });

const channels = Array.from({ length: 23 }, (_, i) => ({ id: `c${i}`, name: `${uploads[i % 4]![1]}${i > 3 ? ` ${i}` : ""}`, image: "" }));

const at = (hours: number) => new Date(Date.now() + hours * 3_600_000).toISOString();



// ?news=loading, offline, empty or a number of articles, &nopictures
const wantedNews = query.get("news") ?? "24";
const headlines = [
  ["Le nouveau tramway ouvre avec deux ans d’avance", "Les premiers voyageurs sont montés à bord ce matin, dans une ambiance de fête. La ligne relie la gare au quartier des universités en moins de vingt minutes, et la mairie attend déjà quarante mille passagers par jour.", "franceinfo", "general"],
  ["Une sonde se pose pour la première fois près du pôle sud de Mercure", "Les images montrent des reliefs que personne n’attendait, et de la glace à l’ombre des cratères.", "Futura", "science"],
  ["Ce petit studio français vend un million de jeux en trois jours", "", "Gamekult", "games"],
  ["Les Bleus renversent le match dans les dernières minutes et filent en finale", "Menés de douze points à la pause, ils ont tout changé au retour des vestiaires.", "L’Équipe", "sport"],
  ["Sommet pour le climat : un accord arraché au petit matin après deux semaines de négociations tendues entre les délégations", "Le texte fixe un calendrier, sans dire qui paiera.", "France 24", "world"],
  ["Une batterie qui se recharge en six minutes sort du laboratoire", "Ses auteurs promettent une production en série dans trois ans.", "Numerama", "tech"],
  ["Le musée rouvre ses portes après quatre ans de travaux", "Huit cents œuvres reviennent, dont certaines jamais montrées.", "Télérama", "culture"],
] as const;
const source = (id: string, name: string, topic: string, enabled = true, custom = false, language = "fr") => ({ id, name, topic, language, enabled, custom });
const news: Snapshot["news"] = {
  status: (Number(wantedNews) ? "ready" : wantedNews) as Snapshot["news"]["status"],
  updated: at(0),
  articles: ["loading", "empty"].includes(wantedNews) ? null : Array.from({ length: Number(wantedNews) || 8 }, (_, i) => {
    const [title, summary, name, topic] = headlines[i % headlines.length]!;
    const image = query.has("nopictures") || i % 11 === 10 ? "" : photo(i);
    return { id: `n${i}`, title, summary, name, source: name.toLowerCase(), topic, image, url: `https://example.com/${i}`, published: at(-i * i / 8 - 0.2) };
  }),
  feeds: [
    source("franceinfo", "franceinfo", "general"), source("lemonde", "Le Monde", "general"), source("20minutes", "20 Minutes", "general"),
    source("lefigaro", "Le Figaro", "general", false), source("ouestfrance", "Ouest-France", "general", false), source("liberation", "Libération", "general", false),
    source("france24", "France 24", "world"), source("bbc", "BBC News", "world", false, false, "en"),
    source("numerama", "Numerama", "tech"), source("gamekult", "Gamekult", "games", false),
    source("lequipe", "L’Équipe", "sport", false), source("futura", "Futura", "science"), source("telerama", "Télérama", "culture", false),
    source("custom-1", "Le blog de la mairie", "custom", true, true, ""),
  ],
};

const station = (id: string, name: string, file: string, hue: number, url = `https://icecast.radiofrance.fr/${file}-midfi.mp3`) =>
  ({ id, name, url, hue, favourite: false });
const radio: Snapshot["radio"] = {
  stations: [
    station("franceinter", "France Inter", "franceinter", 20), station("franceinfo", "franceinfo", "franceinfo", 75),
    station("fip", "FIP", "fip", 350), station("francemusique", "France Musique", "francemusique", 310),
    station("franceculture", "France Culture", "franceculture", 290), station("mouv", "Mouv’", "mouv", 130),
    station("ici-paris", "ICI Paris", "fb1071", 250), station("rfi", "RFI Monde", "", 45, "https://rfimonde64k.ice.infomaniak.ch/rfimonde-64.mp3"),
    station("tsfjazz", "TSF Jazz", "", 185, "https://tsfjazz.ice.infomaniak.ch/tsfjazz-high.mp3"),
    station("nova", "Radio Nova", "", 160, "https://novazz.ice.infomaniak.ch/novazz-128.mp3"),
    station("classique", "Radio Classique", "", 100, "https://radioclassique.ice.infomaniak.ch/radioclassique-high.mp3"),
  ],
  playing: query.get("radio") ?? "",
  last: "",
};
if (radio.playing === "dead") radio.stations[0] = { ...radio.stations[0]!, id: "dead", url: "https://icecast.radiofrance.fr/nothing.mp3" };

const site = (name: string, url: string, pinned = false): Site => ({ name, url, image: "", pinned });
const pinnedApp = ({ url, name, image }: Site): AppSnapshot =>
  ({ id: `site-${new URL(url).hostname}`, name, icon: "", image, hue: hueOf(url), status: "idle", view: "", url, source: "", reason: "" });
// ?sites=empty, or many
const browser: Snapshot["browser"] = {
  sites: query.get("sites") === "empty" ? [] : [site("Wikipédia", "https://fr.wikipedia.org/", true), site("Arte", "https://www.arte.tv/fr/"), site("Marmiton", "https://www.marmiton.org/"), ...Array.from({ length: query.get("sites") === "many" ? 14 : 0 }, (_, i) => site(`Un site au nom assez long ${i + 1}`, `https://exemple-${i}.fr/`))],
  recent: query.get("sites") === "empty" ? [] : [site("Horaires des marées", "https://example.com/marees"), site("Programme TV de ce soir", "https://example.com/programme"), ...Array.from({ length: query.get("sites") === "many" ? 10 : 0 }, (_, i) => site(`Une page dont le titre est vraiment très long, comme souvent ${i + 1}`, `https://actualites.example.com/${i}`))],
  blocker: true,
  search: "duckduckgo",
  cookies: "hidden",
};

// ?assistant=ready, choices, or any code of a failure
const assistantCode = query.get("assistant") ?? "";
const choosing = assistantCode === "choices";
const long = " Le reste se lit page par page, avec OK. Le Parlement y siège depuis 1927, dans une ville dessinée pour cela par un couple d’architectes de Chicago. Elle compte environ 450 000 habitants, un lac artificiel au centre et beaucoup de parcs. On y trouve aussi les musées nationaux, les ambassades et plusieurs universités.";
const answer = choosing
  ? "J’ai trouvé plusieurs vidéos qui peuvent correspondre. Laquelle voulez-vous regarder ?"
  : "Canberra. On pense souvent à Sydney ou à Melbourne, qui sont plus grandes." + (query.get("answer") === "long" ? long : "");
const exchange = {
  question: choosing ? "Mets quelque chose sur l’Islande" : "Quelle est la capitale de l’Australie ?",
  answer: choosing || assistantCode === "ready" ? answer : "",
  truncated: false,
};
const found = (source: Choice["source"], id: string, title: string, more: Partial<Choice> = {}): Choice =>
  ({ source, id, title, by: "", year: 0, seconds: 0, live: false, image: "", ...more });
const choices: Choice[] = [
  found("youtube", "1-0", "On a traversé l’Islande à vélo en plein hiver, et ce n’était pas prévu", { by: "Carnets de route", seconds: 3723 }),
  found("jellyfin", "latest0", "Islande, au pays du feu et de la glace", { year: 2021, seconds: 5400 }),
  found("twitch", "zerator", "On visite l’Islande en direct avec vous", { by: "Just Chatting", live: true }),
  found("youtube", "1-1", "Volcans : ce que personne ne vous dit", { by: "Science étonnante", seconds: 1284 }),
  found("jellyfin", "resume1", "Un très long titre de documentaire qui ne tient pas sur deux lignes, même petites", { year: 2019 }),
];

const connections = simulatedConnections(query, () => notify(structuredClone(state)));
const heard = query.get("voice") ?? "";
// ?saver=dvd shows one at once.
if (query.has("saver")) trial.on = true;

const [engineStatus, engineProblem] = (query.get("engine") ?? "").split(":");
let engineTimer: ReturnType<typeof setInterval> | undefined;

function receiver(id: string, code: string): CastReceiver {
  const [status, reason] = (query.get(id) ?? "").split(":") as [CastReceiver["status"], CastReceiver["reason"]?];
  return { on: status !== "", asks: !query.has("nocode"), status: status ?? "", percent: 42, ...(reason ? { reason } : {}), ...(status === "asking" ? { code } : {}) };
}

const state: Snapshot = {
  ...(Object.fromEntries(modules.map(({ tile, state }) => [tile.id, state])) as { [Id in ModuleId]: Modules[Id]["state"] }),
  device: deviceAsked(),
  news,
  radio,
  browser,
  connections: connections.state,
  assistant: {
    turns: assistantCode ? [exchange] : [],
    busy: false,
    code: (assistantCode === "ready" || choosing ? "" : assistantCode) as Snapshot["assistant"]["code"],
    engine: "ollama",
    model: "ministral-3:3b",
    choices: choosing ? choices : [],
    launched: "",
    standIn: "",
  },
  ui: {
    language: query.get("language") ?? "fr",
    theme: query.get("theme") ?? "velvet",
    layout: query.get("layout") ?? "columns",
    keyboard: query.get("keyboard") ?? "azerty",
    saver: query.get("saver") ?? "",
    saverDelay: Number(query.get("delay") ?? 0),
    motion: query.get("motion") ?? "",
    highlight: query.get("highlight") ?? "",
    scale: Number(query.get("scale")),
    // ?evening=1, and from=, until=, night= for the rest
    weatherOff: query.get("noweather") ?? "", // ?noweather=air,uv
    discoverOff: query.get("off") ?? "", // ?off=news,latest
    evening: query.has("evening"),
    eveningFrom: query.get("from") ?? "",
    eveningUntil: query.get("until") ?? "",
    eveningTheme: query.get("night") ?? "",
  },
  apps: all.slice(0, Number(query.get("apps") ?? 10)).map((app) => {
    const [status, reason] = (query.get(app.id) ?? "idle:").split(":");
    return { ...app, status, reason: reason ?? "" } as AppSnapshot;
  }),
  online: !query.has("alerts"),
  bridge: !query.has("alerts"),
  configError: query.has("alerts"),
  revision: 0,
  stage: simulatedStage(query),
  noise: silence(),
  video: null,
  videoEngine: { status: engineStatus as Snapshot["videoEngine"]["status"], percent: 42, problem: (engineProblem || "failed") as "failed" },
  // ?airplay=waiting, asking, downloading, missing:offline… and the same for miracast
  cast: { name: "TiviLauncher (SALON)", networks: [{ card: "Ethernet", ip: "192.168.1.20" }, { card: "Wi-Fi", ip: "192.168.1.31" }], card: "", music: played(query.get("music")), airplay: receiver("airplay", "0427"), miracast: receiver("miracast", "48291305") },
  screen: (query.get("screen") ?? "") as Snapshot["screen"],
  jellyfin: {
    status: (/\d/.test(library) ? "ready" : library) as Snapshot["jellyfin"]["status"],
    code: "482913",
    url: "https://tv.example.com/web/#/quickconnect",
    items: { resume: row("resume", lengths[0]!), latest: row("latest", lengths[1] ?? 0), suggested: row("suggested", lengths[1] ?? 0) },
  },
  youtube: {
    status: (/\d/.test(subscriptions) ? "ready" : subscriptions) as Snapshot["youtube"]["status"],
    code: "ABC-DEF-GHJ",
    url: "https://www.google.com/device",
    items: { recent: videos(1, Number(subscriptions.split(",")[0]), 3), earlier: videos(26, Number(subscriptions.split(",")[1]), 9), suggested: videos(50, Number(subscriptions.split(",")[1]), 17), channels: /\d/.test(subscriptions) ? channels : null },
  },
  settings: {
    chat: false,
    streams: "fr",
    streamCards: query.get("cards") === "one" ? "one" : "each",
    engine: "ollama",
    models: ["ministral-3:3b", "qwen3.5:4b"],
    voices: query.has("novoices") ? null : ["estelle", "fabien", "canadienne-1", "canadienne-2"],
    voice: query.has("novoices") ? "off" : "estelle",
    recognitions: query.has("novoices") ? null : ["auto", "fast", "accurate"],
    recognition: "auto",
    autoUpdate: false,
    shortcuts: true,
    remoteNoise: "normal",
    gibbon: "sometimes",
    scream: "off",
    unsaved: query.has("unsaved"),
    server: "https://tv.example.com",
    apps: all.map(({ id, name }) => ({ id, name, hidden: false, installed: id !== "youtube" })),
  },
  update: { status: (query.get("update") ?? "current") as Snapshot["update"]["status"], current: "1.2.0", available: "1.3.0", notes: query.has("nonotes") ? null : {
    fr: Array.from({ length: Number(query.get("notes") ?? 6) }, (_, i) => ["Un explorateur de fichiers, sur la TV et sur le téléphone : favoris, renommer, supprimer, télécharger et envoyer.", "La progression de la mise à jour passe devant les autres écrans.", "Les réglages du Wi-Fi, du câble et du Bluetooth se font avec la télécommande."][i % 3]!),
    en: ["A file explorer, on the TV and on the phone.", "The progress of the update shows over the other screens."],
  } },
  twitch,
  voice: {
    available: true,
    source: "remote",
    level: 0.4,
    status: heard === "listening" || heard === "transcribing" ? heard : "",
    code: (heard === "listening" || heard === "transcribing" ? "" : heard) as Snapshot["voice"]["code"],
  },
  phone: {
    status: (query.get("phone") ?? "ready") as Snapshot["phone"]["status"],
    enabled: true, url: "https://192.168.1.20:8443/#482913", site: "https://192.168.1.20:8443", code: "482913", paired: query.has("paired"),
    addresses: [
      { card: "Wi-Fi 2", ip: "192.168.1.20", used: true },
      { card: "vEthernet (Default Switch)", ip: "172.27.48.1", used: false },
      { card: "NordLynx", ip: "10.5.0.2", used: false },
    ],
  },
  menu: { open: query.has("menu"), failed: query.get("menu") === "failed" },
  // ?sleep=28, or 1 for the notice of the last minute. Nothing sleeps here.
  sleep: { minutes: Number(query.get("sleep") ?? 0), warning: query.get("sleep") === "1" },
};

let notify: (snapshot: Snapshot) => void = () => {};
for (const module of modules) module.follow?.(() => notify(structuredClone(state)));
let askVoice = (): void => {};
let finish = (): void => {};

const stage = simulateStage(state, () => notify(structuredClone(state)), (id) => {
  state.stage.layer = "";
  void simulated.open(id);
});

const wait = (ms: number) => new Promise((done) => setTimeout(done, ms));

function setVoice(voice: Partial<Snapshot["voice"]>): void {
  state.voice = { ...state.voice, ...voice };
  notify(structuredClone(state));
}

/** Listens until the button is pressed again, or gives up. */
async function hear<T>(result: T, none: T): Promise<T> {
  const wave = setInterval(() => setVoice({ level: Math.random() }), 120);
  setVoice({ status: "listening", code: "" });
  const done = await new Promise<boolean>((resolve) => {
    finish = () => resolve(true);
    giveUp = () => resolve(false);
  });
  clearInterval(wave);
  if (done) {
    setVoice({ status: "transcribing" });
    await wait(700);
  }
  setVoice({ status: "" });
  return done ? result : none;
}
let giveUp = (): void => {};

const keys = { ok: "Enter", back: "Escape", up: "ArrowUp", down: "ArrowDown", left: "ArrowLeft", right: "ArrowRight" };
(query.get("keys") ?? "").split(",").forEach((name, i) => {
  const key = keys[name as keyof typeof keys];
  if (key) setTimeout(() => ["keydown", "keyup"].forEach((type) => dispatchEvent(new KeyboardEvent(type, { key }))), 900 + i * 400);
});

addEventListener("keydown", ({ key }) => key === "F8" && void simulated.voiceButton());

function setMenu(open: boolean, failed = false, black = false): void {
  state.menu = { open, failed, black };
  if (open && state.stage.layer !== "") state.stage.layer = "menu";
  if (!open && state.stage.layer === "menu") state.stage.layer = "app";
  notify(structuredClone(state));
}

function set(id: string, status: AppSnapshot["status"]): void {
  for (const app of state.apps) if (app.id === id) app.status = status;
  notify(structuredClone(state));
}

if (query.has("settings")) setTimeout(() => void robot(query.get("settings")!.split(",")), 900);

export const simulated: Backend = {
  pc: simulatedPc(query, all, (model) => void (state.settings.models = [...(state.settings.models ?? []), model]), (apps) => {
    state.settings.apps = apps.map(({ id, name, hidden }) => ({ id, name, hidden, installed: true }));
    state.apps = apps.filter(({ hidden }) => !hidden).map((app) => ({ ...(all.find(({ id }) => id === app.id) ?? { image: "", status: "idle", reason: "" }), ...app }) as AppSnapshot);
    notify(structuredClone(state));
  }),
  ...stage,
  snapshot: async () => structuredClone(state),
  twitch: {
    ...simulatedTwitch,
    play: async (_, id) => {
      twitch.player = { channel: id, status: "starting", reason: "" };
      notify(structuredClone(state));
      setTimeout(() => {
        twitch.player.status = "idle";
        notify(structuredClone(state));
      }, 2500);
    },
  },
  playItem: async () => simulated.open("jellyfin"),
  // ?noengine asks before the first video
  playFile: async (path) => {
    console.info("play", path);
    if (!query.has("noengine")) return stage.fillScreen("video-player");
    state.videoEngine = { status: "ask", percent: 0 };
    notify(structuredClone(state));
  },
  installVideoEngine: async () => {
    state.videoEngine = { status: "downloading", percent: 0 };
    notify(structuredClone(state));
    engineTimer = setInterval(() => {
      state.videoEngine.percent += 2;
      if (state.videoEngine.percent > 100) {
        void simulated.cancelVideoEngine();
        void stage.fillScreen("video-player");
      }
      notify(structuredClone(state));
    }, 100);
  },
  forgetCast: async () => void (await wait(300)),
  // ?deaf: the phone does not answer
  controlMusic: async (button) => {
    await wait(300);
    const { music } = state.cast;
    if (!music || query.has("deaf")) return false;
    if (button === "play") Object.assign(music, { position: music.position + (music.playing ? Date.now() - music.at : 0), at: Date.now(), playing: !music.playing });
    else Object.assign(music, { position: 0, at: Date.now(), title: button === "next" ? "Le train de minuit" : "Avant la pluie" });
    notify(structuredClone(state));
    return true;
  },
  hideCastCode: async () => {
    for (const one of [state.cast.airplay, state.cast.miracast]) delete one.code;
    notify(structuredClone(state));
  },
  cancelVideoEngine: async () => {
    clearInterval(engineTimer);
    state.videoEngine = { status: "", percent: 0 };
    notify(structuredClone(state));
  },
  // ?channel=failed, or empty
  youtubeChannel: async () => {
    await wait(600);
    if (query.get("channel") === "failed") throw new Error("simulated");
    return query.get("channel") === "empty" ? [] : videos(2, 31, 40);
  },
  playVideo: async () => simulated.open("youtube"),
  openSite: async (url) => {
    console.info("open", url);
    set("browser", "starting");
    setTimeout(() => state.apps.some((a) => a.id === "browser" && a.status === "starting") && set("browser", "idle"), 2500);
  },
  browse: async (text) => simulated.openSite(text),
  keepSite: async (url, name) => {
    browser.sites = [...(browser.sites ?? []).filter((s) => s.url !== url), site(name, url)];
    notify(structuredClone(state));
  },
  forgetSite: async (url) => {
    browser.sites = (browser.sites ?? []).filter((s) => s.url !== url);
    browser.recent = (browser.recent ?? []).filter((s) => s.url !== url);
    notify(structuredClone(state));
  },
  pinSite: async (url, pinned) => {
    const known = [...(browser.sites ?? []), ...(browser.recent ?? [])].find((s) => s.url === url);
    if (known && !browser.sites?.includes(known)) browser.sites = [...(browser.sites ?? []), known];
    if (known) known.pinned = pinned;
    state.apps = state.apps.filter((a) => a.url !== url);
    if (known && pinned) state.apps.push(pinnedApp(known));
    notify(structuredClone(state));
  },
  refreshNews: async () => {},
  // ?noise=laser, or ?noise=key_missing for a failure.
  makeNoise: (text) => simulatedNoise(text, query.get("noise") ?? "", (noise) => {
    state.noise = noise;
    notify(structuredClone(state));
  }),
  stopNoise: async () => {
    state.noise = silence();
    notify(structuredClone(state));
  },
  playRadio: async (id) => {
    radio.playing = radio.last = id || radio.last || radio.stations[0]!.id;
    state.stage.layer = "";
    notify(structuredClone(state));
  },
  stopRadio: async () => {
    radio.playing = "";
    notify(structuredClone(state));
  },
  setRadioFavourite: async (id, favourite) => {
    for (const s of radio.stations) if (s.id === id) s.favourite = favourite;
    radio.stations.sort((a, b) => Number(b.favourite) - Number(a.favourite));
    notify(structuredClone(state));
  },
  setFeed: async (id, enabled) => {
    for (const feed of news.feeds ?? []) if (feed.id === id) feed.enabled = enabled;
    notify(structuredClone(state));
  },
  // ?feed=invalid, unreachable, none or known
  addFeed: async (address) => {
    await wait(900);
    const problem = query.get("feed") as "invalid" | null;
    if (!problem) news.feeds = [...(news.feeds ?? []), { id: address, name: address, topic: "custom", language: "", enabled: true, custom: true }];
    notify(structuredClone(state));
    return problem ?? "";
  },
  removeFeed: async (id) => {
    news.feeds = (news.feeds ?? []).filter((feed) => feed.id !== id);
    notify(structuredClone(state));
  },
  connections: connections.api,
  show: async (screen) => {
    state.screen = screen;
    const floats = ["settings", "phone", "stats"].includes(screen) && state.stage.layer !== "";
    state.stage.layer = floats ? "menu" : "";
    if (floats) return void ((state.menu = { open: false, failed: false }), notify(structuredClone(state)));
    setMenu(false);
  },
  stats: async () => simulatedStats(query.get("stats") === "novalues", query.get("stats") === "plug"),
  endProgram: async (processes) => {
    simulatedEnd(processes.length);
    return "";
  },
  setOption: async (name, value) => {
    if (name === "ads") browser.blocker = value === "true";
    else if (name === "search") browser.search = value;
    else if (name === "cookies") browser.cookies = value;
    else if (name === "airplay" || name === "miracast") state.cast[name] = value === "true" ? { ...state.cast[name], on: true, status: "waiting" } : { on: false, asks: state.cast[name].asks, status: "" };
    else if (name === "airplayNetwork") state.cast.card = value === "all" ? "" : value;
    else if (name === "airplayCode" || name === "miracastCode") state.cast[name === "airplayCode" ? "airplay" : "miracast"].asks = value === "true";
    else if (name === "autoUpdate") state.settings.autoUpdate = value === "true";
    else if (name === "shortcuts") state.settings.shortcuts = value === "true";
    else if (name === "remoteNoise") state.settings.remoteNoise = value as Snapshot["settings"]["remoteNoise"];
    else if (name === "gibbon") state.settings.gibbon = value as Snapshot["settings"]["gibbon"];
    else if (name === "scream") state.settings.scream = value as Snapshot["settings"]["scream"];
    else if (name === "chat") state.settings.chat = value === "true";
    else if (name === "voice") state.settings.voice = value;
    else if (name === "recognition") state.settings.recognition = value;
    else if (name === "streamCards") state.settings.streamCards = value as "each" | "one";
    else if (name === "streams") state.settings.streams = value;
    else if (name === "engine") {
      state.settings.engine = state.assistant.engine = value;
      state.settings.models = value === "claude" ? ["claude-haiku-5-5", "claude-sonnet-5-6", "claude-opus-5-6"] : value === "groq" ? ["openai/gpt-oss-120b", "openai/gpt-oss-20b", "qwen/qwen3.8-27b"] : ["ministral-3:3b", "qwen3.5:4b"];
      state.assistant.model = state.settings.models[0]!;
    } else if (name === "model") state.assistant.model = value;
    else if (name === "transparency") state.ui.transparency = Number(value);
    else if (name === "saverDelay") state.ui.saverDelay = Number(value);
    else state.ui = { ...state.ui, [name]: value };
    notify(structuredClone(state));
  },
  signOut: async (service) => {
    state[service].status = "signed-out";
    if (service === "twitch") twitch.items = null;
    else if (service === "youtube") state.youtube.items = { recent: null, earlier: null, suggested: null, channels: null };
    else state.jellyfin.items = { resume: null, latest: null, suggested: null };
    notify(structuredClone(state));
  },
  setAppHidden: async (id, hidden) => {
    for (const app of state.settings.apps) if (app.id === id) app.hidden = hidden;
    state.apps = all.filter((app) => !state.settings.apps.find(({ id }) => id === app.id)?.hidden) as AppSnapshot[];
    notify(structuredClone(state));
  },
  setAppOrder: async (ids) => {
    await wait(50);
    state.apps = arrange(state.apps, ids);
    notify(structuredClone(state));
  },
  setServer: async (address, force) => {
    await new Promise((done) => setTimeout(done, 1200));
    if (address.startsWith("http://")) return "invalid";
    if (!force) return "unreachable";
    location.search = "";
    return "";
  },
  callModule: async (id, method, argument) => {
    const answer = await modules.find(({ tile }) => tile.id === id)!.call(method, argument);
    notify(structuredClone(state));
    return answer as never;
  },
  ask: async (question) => {
    const turn = { ...exchange, question, answer: "" };
    state.assistant = { ...state.assistant, turns: [...state.assistant.turns, turn], busy: true, code: "", choices: [], launched: "", standIn: "" };
    notify(structuredClone(state));
    await wait(1200);
    for (const word of answer.split(" ")) {
      turn.answer += `${word} `;
      notify(structuredClone(state));
      await wait(80);
    }
    state.assistant.busy = false;
    if (choosing) state.assistant.choices = choices;
    notify(structuredClone(state));
  },
  stopAnswer: async () => {},
  dictate: () => hear("Bourg-en-Bresse", ""),
  command: () => {
    const kind = (query.get("say") ?? "ask") as Intent["kind"];
    const said: Partial<Record<Intent["kind"], string>> = { twitch_search: "ZeratoR", site: "arte.tv", browse: "recette de la tarte Tatin", noise: "bruit de vache" };
    const text = said[kind] ?? "Quelle est la capitale de l’Australie ?";
    return hear<Intent>({ kind, app: query.get("app") ?? "youtube", text, number: Number(query.get("number") ?? 2) }, { kind: "", app: "", text: "", number: 0 });
  },
  voiceButton: async () => {
    if (state.voice.status === "listening") return finish();
    if (state.stage.layer === "app") state.stage.layer = "card";
    notify(structuredClone(state));
    askVoice();
  },
  closeVoice: async () => {
    giveUp();
    setVoice({ code: "" });
  },
  volume: async (change) => console.info("volume", change),
  setVolume: async (percent) => console.info("volume", percent),
  control: async (action) => (console.info("control", action), !query.has("deaf")),
  onVoice: (listener) => (askVoice = listener),
  typing: async (...line) => console.info("typing", ...line),
  onText: (listener) => addEventListener("phone-text", (event) => listener((event as CustomEvent).detail)),
  onOrder: (listener) => addEventListener("phone-order", (event) => listener((event as CustomEvent).detail)),
  usePhoneCard: async (card) => {
    for (const address of state.phone.addresses ?? []) {
      address.used = address.card === card;
      if (address.used) state.phone.site = `https://${address.ip}:8443`;
    }
    state.phone.url = `${state.phone.site}/#${state.phone.code}`;
    notify(structuredClone(state));
  },
  onPlay: (listener) => addEventListener("phone-play", (event) => listener((event as CustomEvent).detail)),
  shownGame: async (game) => void dispatchEvent(new CustomEvent("shown-game", { detail: game })),
  shownTheme: async () => {},
  volumeLook: async (look) => console.info("volume look", JSON.stringify(look)),
  shownSettings: async () => {},
  forgetPhones: async () => {
    state.phone.enabled = false;
    await simulated.show("settings");
  },
  onKeys: () => {},
  onPad: (listener) =>
    simulatePad((press) => {
      if (press.key === "Pad") void simulated.toggleMenu();
      listener(press);
    }, { F10: "Pad" }),
  continueUpdate: async () => {
    const go = (status: Snapshot["update"]["status"]) => {
      state.update = { ...state.update, status };
      notify(structuredClone(state));
    };
    if (state.update.status === "ready" || state.update.status === "failed") {
      go("installing");
      return void setTimeout(go, 5000, "failed");
    }
    go("checking");
    setTimeout(go, 1500, "downloading");
    setTimeout(go, 4000, "ready");
  },
  alive: async () => {},
  onPing: () => {},
  closeScreen: async () => {
    state.screen = "";
    if (state.stage.layer === "menu") state.stage.layer = "app";
    notify(structuredClone(state));
  },
  open: async (id) => {
    if (["twitch", "assistant", "news", "browser", "radio", "airplay", "miracast"].includes(id) || modules.some(({ tile }) => tile.id === id)) {
      state.screen = id as Snapshot["screen"];
      return notify(structuredClone(state));
    }
    set(id, "starting");
    setTimeout(() => state.apps.some((a) => a.id === id && a.status === "starting") && (set(id, "running"), void stage.switchTo(id)), 2500);
  },
  cancel: async () => state.apps.filter((a) => a.status === "starting").forEach((a) => set(a.id, "idle")),
  toggleMenu: async () => setMenu(!state.menu.open),
  closeMenu: async () => setMenu(false),
  power: async (action) => {
    if (action === "closeapps") {
      setMenu(false);
      state.screen = "";
      for (const { id } of [...state.stage.open]) if (id !== "steam") await stage.closeApp(id);
      return stage.goHome();
    }
    const black = action === "black" || action === "screenoff";
    setMenu(true, !black, black);
  },
  setSleepTimer: async (minutes) => {
    state.sleep = { minutes, warning: minutes === 1 };
    notify(structuredClone(state));
  },
  hideSleepWarning: async () => {
    state.sleep.warning = false;
    notify(structuredClone(state));
  },
  onHome: (listener) => addEventListener("keydown", ({ key }) => key === "F7" && listener()),
  onChange: (listener) => (notify = listener),
};
