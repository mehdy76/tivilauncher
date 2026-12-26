import { Call } from "@wailsio/runtime";
import type { DesktopMessages } from "./fr";

export interface SetupState {
  version: string;
  installed: boolean;
  oldVersion: boolean;
  tracing: boolean;
  administrator: boolean;
}

export type SetupResult = "done" | "restart" | keyof DesktopMessages["setup"]["errors"];

export interface SetupBackend {
  state(): Promise<SetupState>;
  install(): Promise<SetupResult>;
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
  /** The page only edits the engine and the model of Ollama. */
  assistant: { engine: string; address: string; model: string; claudeModel: string };
}

export interface ConfigState {
  settings: Settings;
  broken: boolean;
  /** Applications whose program is not there. */
  missing: string[];
  version: string;
  builtInTwitch: boolean;
  installed: boolean;
  boots: boolean;
  /** A key of Claude is kept. The page never gets it. */
  claudeKey: boolean;
}

export type Refused = "" | keyof DesktopMessages["config"]["refused"];

export interface ConfigBackend {
  state(): Promise<ConfigState>;
  /** Saves everything, or nothing if a field is refused. */
  save(settings: Settings): Promise<{ refused: Refused; missing: string[] }>;
  checkServer(address: string): Promise<boolean>;
  /** The path of a program, or "". */
  pickProgram(title: string): Promise<string>;
  reset(): Promise<ConfigState>;
  setBoots(on: boolean): Promise<"" | keyof DesktopMessages["config"]["bootsErrors"]>;
  uninstall(): Promise<"done" | keyof DesktopMessages["config"]["uninstallErrors"]>;
  saveClaudeKey(key: string): Promise<"" | keyof DesktopMessages["config"]["keyErrors"]>;
  /** Whether the key is gone. */
  forgetClaudeKey(): Promise<boolean>;
  close(): Promise<void>;
}

const setup: SetupBackend = {
  state: () => Call.ByName("main.Setup.State"),
  install: () => Call.ByName("main.Setup.Install"),
  configure: () => Call.ByName("main.Setup.Configure"),
  restart: () => Call.ByName("main.Setup.Restart"),
  close: () => Call.ByName("main.Setup.Close"),
};

const config: ConfigBackend = {
  state: () => Call.ByName("main.Config.State"),
  save: (settings) => Call.ByName("main.Config.Save", settings),
  checkServer: (address) => Call.ByName("main.Config.CheckServer", address),
  pickProgram: (title) => Call.ByName("main.Config.PickProgram", title),
  reset: () => Call.ByName("main.Config.Reset"),
  setBoots: (on) => Call.ByName("main.Config.SetBoots", on),
  uninstall: () => Call.ByName("main.Config.Uninstall"),
  saveClaudeKey: (key) => Call.ByName("main.Config.SaveClaudeKey", key),
  forgetClaudeKey: () => Call.ByName("main.Config.ForgetClaudeKey"),
  close: () => Call.ByName("main.Config.Close"),
};

/** As in ../backend.ts, "npm run dev" gets a simulation. */
export const connectSetup = async (): Promise<SetupBackend> =>
  import.meta.env.DEV ? (await import("./dev")).setup : setup;

export const connectConfig = async (): Promise<ConfigBackend> =>
  import.meta.env.DEV ? (await import("./dev")).config : config;
