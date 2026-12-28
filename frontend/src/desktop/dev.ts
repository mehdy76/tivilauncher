// Simulated programs for "npm run dev":
// /setup.html?tracing&filter&filterold&nofilter&installed&old&user&desktop&vacuumtube&jellyfin&voice&speech&ollama&assistant&offline, ?result=restart|refused|bridge|filter…
// /config.html?noollama&broken&twitch&uninstall&claude&groq&key&google&qbittorrent, ?boots=no-rescue|not-installed…, ?connect=refused|unreachable…
import { onLinux } from "../system";
import type { ConfigBackend, ConfigState, Refused, SetupBackend, SetupResult } from "./backend";

const query = new URLSearchParams(location.search);
const wait = (ms: number) => new Promise((done) => setTimeout(done, ms));

const extras = { desktop: query.has("desktop"), vacuumTube: query.has("vacuumtube"), jellyfin: query.has("jellyfin") };
let filter = query.has("filter") || query.has("filterold");
let filterOld = query.has("filterold");
let percent = 0;

export const setup: SetupBackend = {
  state: async () => ({
    version: "1.0.0",
    installed: query.has("installed"),
    oldVersion: query.has("old"),
    tracing: query.has("tracing"),
    filter,
    filterOld,
    administrator: !query.has("user"),
    ...extras,
    voice: query.has("voice"),
    speech: query.has("speech"),
    ollama: query.has("ollama") || query.has("assistant"),
    assistant: query.has("assistant"),
  }),
  install: async ({ desktop, jellyfin, filter: driver }) => {
    await wait(1500);
    extras.desktop ||= desktop;
    extras.jellyfin ||= jellyfin && !query.has("offline");
    if (driver && !query.has("nofilter")) [filter, filterOld] = [true, false];
    return (query.get("result") ?? (query.has("tracing") || filter ? "done" : "restart")) as SetupResult;
  },
  installExtra: async () => {
    for (percent = 0; percent < 100; percent += 10) await wait(300);
    percent = 0;
    if (query.has("offline")) throw new Error("simulated");
  },
  progress: async () => percent,
  configure: async () => void (location.href = "/config.html"),
  restart: async () => Promise.reject(new Error("simulated")),
  close: async () => {},
};

const downloaded = ["ministral-3:3b", "llama3.2:latest"];
const app = { exe: "", args: "", view: "", url: "", source: "", hidden: false };
const state: ConfigState = {
  settings: {
    ui: { language: "fr", theme: "velvet", layout: "columns", keyboard: "azerty" },
    server: "https://tv.example.com",
    clientId: "",
    chat: false,
    apps: [
      { ...app, id: "youtube", name: "YouTube", icon: "youtube", hue: 25, exe: "%LOCALAPPDATA%\\Programs\\VacuumTube\\VacuumTube.exe", args: "--fullscreen", source: "youtube" },
      { ...app, id: "jellyfin", name: "Jellyfin", icon: "jellyfin", hue: 295, exe: "%ProgramFiles%\\Jellyfin\\Jellyfin Media Player\\JellyfinMediaPlayer.exe", args: "--tv --fullscreen", source: "jellyfin" },
      { ...app, id: "twitch", name: "Twitch", icon: "twitch", hue: 325, view: "twitch" },
      { ...app, id: "steam", name: "Steam", icon: "steam", hue: 215, exe: "%ProgramFiles(x86)%\\Steam\\steam.exe", args: "-bigpicture steam://open/bigpicture" },
      { ...app, id: "site-arte-tv", name: "Arte", icon: "", hue: 91, url: "https://www.arte.tv/fr/" },
    ],
    startup: [],
    photos: onLinux() ? ["/srv/Photos de famille"] : ["D:\\Photos de famille", "\\\\nas\\partage\\Vacances"],
    assistant: { engine: query.has("claude") ? "claude" : query.has("groq") ? "groq" : "ollama", address: "", model: "", claudeModel: "" },
  },
  broken: query.has("broken"),
  missing: ["youtube"],
  version: "1.0.0",
  builtInTwitch: query.has("twitch"),
  installed: true,
  boots: false,
  keys: { claude: query.has("key"), groq: query.has("key") },
  youtube: query.has("google"),
  builtInYouTube: query.has("builtin"),
  qbittorrent: query.has("qbittorrent") ? { url: "http://192.168.1.20:8080", user: "admin" } : { url: "", user: "" },
  parts: onLinux() ? [{ name: "listen", mb: 275 }, { name: "speak", mb: 97 }] : [],
  noBrowser: onLinux() && query.has("nobrowser"),
};

export const config: ConfigBackend = {
  state: async () => structuredClone(state),
  save: async (settings) => {
    await wait(200);
    let refused: Refused = "";
    if (settings.server.startsWith("http://")) refused = "server";
    else if (/[^a-z0-9]/i.test(settings.clientId)) refused = "clientId";
    else if (settings.assistant.model.trim().includes(" ")) refused = "model";
    else if (settings.apps.some(({ name }) => !name.trim()) || settings.apps.every(({ hidden }) => hidden)) refused = "apps";
    if (settings.photos.some((folder) => !(onLinux() ? /^\// : /^([a-z]:\\|\\\\)/i).test(folder.replace(/^"|"$/g, "")))) refused = "photos";
    return { refused, missing: state.missing };
  },
  models: async () => {
    await wait(300);
    return {
      ollama: [{ id: "qwen3.5:4b", gb: 3.3 }, { id: "ministral-3:3b", gb: 3 }],
      claude: [{ id: "claude-haiku-5-5" }, { id: "claude-sonnet-5-6" }, { id: "claude-opus-5-6" }],
      groq: [{ id: "openai/gpt-oss-120b" }, { id: "openai/gpt-oss-20b" }, { id: "qwen/qwen3.8-27b" }],
      downloaded: query.has("noollama") ? null : downloaded,
      code: query.has("noollama") ? "not_installed" : "",
    };
  },
  download: async (model) => {
    for (percent = 0; percent < 100; percent += 10) await wait(300);
    percent = 0;
    if (query.has("offline")) return false;
    downloaded.push(model);
    return true;
  },
  progress: async () => percent,
  checkServer: async (address) => {
    await wait(1000);
    return address.includes("example");
  },
  pickProgram: async () => onLinux() ? "/usr/bin/kodi" : "C:\\Program Files\\Kodi\\kodi.exe",
  pickFolder: async () => onLinux() ? "/home/tv/Images" : "C:\\Exemple\\Images",
  reset: async () => ({ ...structuredClone(state), broken: false }),
  setBoots: async () => (query.get("boots") ?? "") as "",
  uninstall: async () => {
    await wait(1500);
    return "done";
  },
  saveKey: async (engine, key) => {
    await wait(200);
    if (!/^[!-~]{8,512}$/.test(key.trim())) return "invalid";
    state.keys[engine] = true;
    return "";
  },
  forgetKey: async (engine) => {
    state.keys[engine] = false;
    return true;
  },
  saveYouTube: async (id, secret) => {
    await wait(200);
    return id.trim().endsWith(".apps.googleusercontent.com") && secret.trim().length >= 8 ? "" : "invalid";
  },
  forgetYouTube: async () => true,
  connectQBittorrent: async (url, user) => {
    await wait(900);
    const refused = query.get("connect") as "refused" | null;
    if (!refused) state.qbittorrent = { url: url.includes("://") ? url : `http://${url}`, user };
    return refused ?? "";
  },
  forgetQBittorrent: async () => {
    state.qbittorrent = { url: "", user: "" };
    return true;
  },
  installPart: async () => {
    await wait(2000);
    return !query.has("offline");
  },
  close: async () => {},
};
