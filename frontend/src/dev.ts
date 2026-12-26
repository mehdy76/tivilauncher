import type { Backend } from "./backend";
import type { AppSnapshot, Item, Snapshot, TwitchSnapshot } from "./types";

// Development only. The query string selects a state to look at, for example
// ?theme=graphite&layout=shelf&language=en&youtube=error:timeout&alerts&apps=4&menu=failed
// ?screen=twitch&twitch=code (or any status, "empty", or a number of channels)
// ?screen=jellyfin&jellyfin=code (or any status, or "resume,latest" as two numbers)
// ?screen=apps, ?screen=server
// ?screen=settings&unsaved&update=ready (or current, checking, downloading, offline, failed, off, installing)
// F10 stands for the Power button.
const query = new URLSearchParams(location.search);

const all: AppSnapshot[] = [
  { id: "youtube", name: "YouTube", icon: "youtube", hue: 25, status: "idle", view: "", source: "", reason: "" },
  { id: "jellyfin", name: "Jellyfin", icon: "jellyfin", hue: 295, status: "idle", view: "", source: "jellyfin", reason: "" },
  { id: "twitch", name: "Twitch", icon: "twitch", hue: 325, status: "idle", view: "twitch", source: "", reason: "" },
  { id: "other", name: "Médiathèque", icon: "", hue: 160, status: "idle", view: "", source: "", reason: "" },
];

const wanted = query.get("twitch") ?? "8";
const channels = [
  ["Domingo", "On regarde vos jeux, venez discuter avant la grosse soirée de ce soir", "Just Chatting", 12400],
  ["Kamet0", "LEC : la finale", "League of Legends", 38211],
  ["Etoiles", "Culture générale", "Minecraft", 5120],
  ["ZeratoR", "Mini-jeux du vendredi", "Trackmania", 9034],
  ["Un_nom_de_chaine_tres_long", "Speedrun", "", 1],
] as const;

const twitch: TwitchSnapshot = {
  status: (wanted === "empty" || Number(wanted) ? "ready" : wanted) as TwitchSnapshot["status"],
  code: "ABCDEFGH",
  url: "https://www.twitch.tv/activate?public=true&device-code=ABCDEFGH",
  items: Array.from({ length: Number(wanted) || 0 }, (_, i) => {
    const [name, title, game, viewers] = channels[i % channels.length]!;
    return { login: `${name.toLowerCase()}${i}`, name, title, game, viewers, thumbnail: "" };
  }),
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
      id: name + i, title, subtitle, season, episode, year, image: "",
      minutes: started ? minutes || 20 : 0, progress: started ? progress || 0.1 : 0,
    };
  });

const state: Snapshot = {
  ui: {
    language: query.get("language") ?? "fr",
    theme: query.get("theme") ?? "velvet",
    layout: query.get("layout") ?? "columns",
  },
  apps: all.slice(0, Number(query.get("apps") ?? 3)).map((app) => {
    const [status, reason] = (query.get(app.id) ?? "idle:").split(":");
    return { ...app, status, reason: reason ?? "" } as AppSnapshot;
  }),
  online: !query.has("alerts"),
  bridge: !query.has("alerts"),
  configError: query.has("alerts"),
  revision: 0,
  screen: (query.get("screen") ?? "") as Snapshot["screen"],
  jellyfin: {
    status: (/\d/.test(library) ? "ready" : library) as Snapshot["jellyfin"]["status"],
    code: "482913",
    url: "https://tv.example.com/web/#/quickconnect",
    items: { resume: row("resume", lengths[0]!), latest: row("latest", lengths[1] ?? 0) },
  },
  settings: {
    chat: false,
    unsaved: query.has("unsaved"),
    server: "https://tv.example.com",
    apps: all.map(({ id, name }) => ({ id, name, hidden: false, installed: id !== "youtube" })),
  },
  update: { status: (query.get("update") ?? "current") as Snapshot["update"]["status"], current: "1.2.0", available: "1.3.0" },
  twitch,
  menu: { open: query.has("menu"), failed: query.get("menu") === "failed" },
};

let notify: (snapshot: Snapshot) => void = () => {};

function setMenu(open: boolean, failed = false): void {
  state.menu = { open, failed };
  notify(structuredClone(state));
}

addEventListener("keydown", (event) => event.key === "F10" && setMenu(!state.menu.open));

function set(id: string, status: AppSnapshot["status"]): void {
  for (const app of state.apps) if (app.id === id) app.status = status;
  notify(structuredClone(state));
}

export const simulated: Backend = {
  snapshot: async () => structuredClone(state),
  watch: async (channel) => {
    twitch.player = { channel, status: "starting", reason: "" };
    notify(structuredClone(state));
    setTimeout(() => {
      twitch.player.status = "idle";
      notify(structuredClone(state));
    }, 2500);
  },
  playItem: async () => simulated.open("jellyfin"),
  show: async (screen) => {
    state.screen = screen;
    setMenu(false);
  },
  setOption: async (name, value) => {
    if (name === "chat") state.settings.chat = value === "true";
    else state.ui = { ...state.ui, [name]: value };
    notify(structuredClone(state));
  },
  signOut: async (service) => {
    state[service].status = "signed-out";
    if (service === "twitch") twitch.items = null;
    else state.jellyfin.items = { resume: null, latest: null };
    notify(structuredClone(state));
  },
  setAppHidden: async (id, hidden) => {
    for (const app of state.settings.apps) if (app.id === id) app.hidden = hidden;
    state.apps = all.filter((app) => !state.settings.apps.find(({ id }) => id === app.id)?.hidden) as AppSnapshot[];
    notify(structuredClone(state));
  },
  setServer: async (address, force) => {
    await new Promise((done) => setTimeout(done, 1200));
    if (address.startsWith("http://")) return "invalid";
    if (!force) return "unreachable";
    location.search = "";
    return "";
  },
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
    notify(structuredClone(state));
  },
  open: async (id) => {
    if (id === "twitch") {
      state.screen = "twitch";
      return notify(structuredClone(state));
    }
    set(id, "starting");
    setTimeout(() => state.apps.some((a) => a.id === id && a.status === "starting") && set(id, "running"), 2500);
  },
  cancel: async () => state.apps.filter((a) => a.status === "starting").forEach((a) => set(a.id, "idle")),
  closeMenu: async () => setMenu(false),
  power: async () => setMenu(true, true),
  onHome: () => {},
  onChange: (listener) => (notify = listener),
};
