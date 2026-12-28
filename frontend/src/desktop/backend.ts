import { Call } from "@wailsio/runtime";
import type { DesktopMessages } from "./fr";

export interface SetupState {
  version: string;
  installed: boolean;
  oldVersion: boolean;
  tracing: boolean;
  /** The driver serves the remote, or will once it is paired. */
  filter: boolean;
  /** The setup holds a newer version of it. */
  filterOld: boolean;
  administrator: boolean;
  /** What is there already. */
  desktop: boolean;
  vacuumTube: boolean;
  jellyfin: boolean;
  voice: boolean;
  /** The voices of the assistant. */
  speech: boolean;
  ollama: boolean;
  /** Ollama and its model. */
  assistant: boolean;
}

/** What is installed for the current account, once the programs are. */
export type Extra = "vacuumTube" | "voice" | "speech" | "ollama" | "model";

export type SetupResult = "done" | "restart" | keyof DesktopMessages["setup"]["errors"];

export interface SetupChoices {
  desktop: boolean;
  jellyfin: boolean;
  voice: boolean;
  tracing: boolean;
  filter: boolean;
  /** Turn the trace off once the driver works. */
  stopTracing: boolean;
}

export interface SetupBackend {
  state(): Promise<SetupState>;
  /** Jellyfin and the driver may be missing afterwards: see state(). */
  install(choices: SetupChoices): Promise<SetupResult>;
  installExtra(name: Extra): Promise<void>;
  /** The percentage of the current download, 0 when unknown. */
  progress(): Promise<number>;
  configure(): Promise<void>;
  restart(): Promise<void>;
  close(): Promise<void>;
}

export interface AppEntry {
  id: string;
  name: string;
  exe: string;
  args: string;
  view: string;
  /** Of a pinned site. */
  url: string;
  source: string;
  icon: string;
  hue: number;
  hidden: boolean;
}

export interface Settings {
  ui: { language: string; theme: string; layout: string; keyboard: string };
  server: string;
  clientId: string;
  chat: boolean;
  apps: AppEntry[];
  startup: { exe: string; args: string }[];
  /** The folders of the photos of the TV. */
  photos: string[];
  /** The page does not edit the address. */
  assistant: { engine: string; address: string; model: string; claudeModel: string; groqModel?: string };
}

/** The engines over the Internet, which need a key. */
export type Remote = "claude" | "groq";

export interface ConfigState {
  settings: Settings;
  broken: boolean;
  /** Applications whose program is not there. */
  missing: string[];
  version: string;
  builtInTwitch: boolean;
  installed: boolean;
  boots: boolean;
  /** The engines whose key is kept. The page never gets it. */
  keys: Record<Remote, boolean>;
  /** The same for the identifier of YouTube. */
  youtube: boolean;
  /** One is not needed. */
  builtInYouTube: boolean;
  /** Empty when it is not used. The page never gets the password. */
  qbittorrent: { url: string; user: string };
  /** What can be downloaded from here, empty on Windows: its installer does it. */
  parts: { name: Part; mb: number }[];
  /** The one that shows the web and Twitch on Linux is missing. */
  noBrowser: boolean;
}

export type Part = "listen" | "speak";

export interface Models {
  /** Advised, the best first. gb is what there is to download. */
  ollama: { id: string; gb: number }[];
  claude: { id: string }[];
  groq: { id: string }[];
  /** Null when code tells why Ollama did not say. */
  downloaded: string[] | null;
  code: string;
}

export type Refused = "" | keyof DesktopMessages["config"]["refused"];

export interface ConfigBackend {
  state(): Promise<ConfigState>;
  /** Saves everything, or nothing if a field is refused. */
  save(settings: Settings): Promise<{ refused: Refused; missing: string[] }>;
  models(): Promise<Models>;
  /** Whether the model of Ollama is there now. */
  download(model: string): Promise<boolean>;
  /** The percentage of the download, 0 when unknown. */
  progress(): Promise<number>;
  checkServer(address: string): Promise<boolean>;
  /** The path of a program, or "". */
  pickProgram(title: string): Promise<string>;
  /** The path of a folder, or "". */
  pickFolder(title: string): Promise<string>;
  reset(): Promise<ConfigState>;
  setBoots(on: boolean): Promise<"" | keyof DesktopMessages["config"]["bootsErrors"]>;
  uninstall(): Promise<"done" | keyof DesktopMessages["config"]["uninstallErrors"]>;
  saveKey(engine: Remote, key: string): Promise<"" | keyof DesktopMessages["config"]["keyErrors"]>;
  /** Whether the key is gone. */
  forgetKey(engine: Remote): Promise<boolean>;
  saveYouTube(clientId: string, clientSecret: string): Promise<"" | keyof DesktopMessages["config"]["youtubeErrors"]>;
  forgetYouTube(): Promise<boolean>;
  /** Kept only if it works. keep is for the password that is kept, which only serves its own address. */
  connectQBittorrent(url: string, user: string, password: string, keep: boolean): Promise<"" | keyof DesktopMessages["config"]["qbittorrentErrors"]>;
  /** Whether it is forgotten. */
  forgetQBittorrent(): Promise<boolean>;
  /** Whether the part is there now. */
  installPart(name: Part): Promise<boolean>;
  close(): Promise<void>;
}

const setup: SetupBackend = {
  state: () => Call.ByName("main.Setup.State"),
  install: (choices) => Call.ByName("main.Setup.Install", choices),
  installExtra: (name) => Call.ByName("main.Setup.InstallExtra", name),
  progress: () => Call.ByName("main.Setup.Progress"),
  configure: () => Call.ByName("main.Setup.Configure"),
  restart: () => Call.ByName("main.Setup.Restart"),
  close: () => Call.ByName("main.Setup.Close"),
};

const config: ConfigBackend = {
  state: () => Call.ByName("main.Config.State"),
  save: (settings) => Call.ByName("main.Config.Save", settings),
  models: () => Call.ByName("main.Config.Models"),
  download: (model) => Call.ByName("main.Config.Download", model),
  progress: () => Call.ByName("main.Config.Progress"),
  checkServer: (address) => Call.ByName("main.Config.CheckServer", address),
  pickProgram: (title) => Call.ByName("main.Config.PickProgram", title),
  pickFolder: (title) => Call.ByName("main.Config.PickFolder", title),
  reset: () => Call.ByName("main.Config.Reset"),
  setBoots: (on) => Call.ByName("main.Config.SetBoots", on),
  uninstall: () => Call.ByName("main.Config.Uninstall"),
  saveKey: (engine, key) => Call.ByName("main.Config.SaveKey", engine, key),
  forgetKey: (engine) => Call.ByName("main.Config.ForgetKey", engine),
  saveYouTube: (clientId, clientSecret) => Call.ByName("main.Config.SaveYouTube", clientId, clientSecret),
  forgetYouTube: () => Call.ByName("main.Config.ForgetYouTube"),
  connectQBittorrent: (url, user, password, keep) => Call.ByName("main.Config.ConnectQBittorrent", url, user, password, keep),
  forgetQBittorrent: () => Call.ByName("main.Config.ForgetQBittorrent"),
  installPart: (name) => Call.ByName("main.Config.InstallPart", name),
  close: () => Call.ByName("main.Config.Close"),
};

/** As in ../backend.ts, "npm run dev" gets a simulation. */
export const connectSetup = async (): Promise<SetupBackend> =>
  import.meta.env.DEV ? (await import("./dev")).setup : setup;

export const connectConfig = async (): Promise<ConfigBackend> =>
  import.meta.env.DEV ? (await import("./dev")).config : config;
