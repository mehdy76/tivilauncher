import { Call, Events } from "@wailsio/runtime";
import type { PowerAction, Screen, Snapshot } from "./types";

export interface Backend {
  snapshot(): Promise<Snapshot>;
  open(id: string): Promise<void>;
  cancel(): Promise<void>;
  /** Plays a channel of the list. */
  watch(login: string): Promise<void>;
  /** Plays something from the Jellyfin rows. */
  playItem(id: string): Promise<void>;
  show(screen: Screen): Promise<void>;
  setOption(name: string, value: string): Promise<void>;
  signOut(service: "twitch" | "jellyfin"): Promise<void>;
  setAppHidden(id: string, hidden: boolean): Promise<void>;
  /** Starts the launcher again if it works. force keeps a server that does not answer. */
  setServer(address: string, force: boolean): Promise<"" | "invalid" | "unreachable" | "unsaved">;
  /** Checks for an update, or installs the one that is ready. */
  continueUpdate(): Promise<void>;
  /** Tells that the page works. Go asks with onPing, and reloads it otherwise. */
  alive(): Promise<void>;
  onPing(listener: () => void): void;
  closeScreen(): Promise<void>;
  closeMenu(): Promise<void>;
  power(action: PowerAction): Promise<void>;
  /** Calls listener whenever the home screen is shown again. */
  onHome(listener: () => unknown): void;
  onChange(listener: (snapshot: Snapshot) => void): void;
}

const wails: Backend = {
  snapshot: () => Call.ByName("main.Launcher.Snapshot"),
  open: (id) => Call.ByName("main.Launcher.Open", id),
  cancel: () => Call.ByName("main.Launcher.Cancel"),
  watch: (login) => Call.ByName("main.Launcher.Watch", login),
  playItem: (id) => Call.ByName("main.Launcher.PlayItem", id),
  show: (screen) => Call.ByName("main.Launcher.Show", screen),
  setOption: (name, value) => Call.ByName("main.Launcher.SetOption", name, value),
  signOut: (service) => Call.ByName("main.Launcher.SignOut", service),
  setAppHidden: (id, hidden) => Call.ByName("main.Launcher.SetAppHidden", id, hidden),
  setServer: (address, force) => Call.ByName("main.Launcher.SetServer", address, force),
  continueUpdate: () => Call.ByName("main.Launcher.ContinueUpdate"),
  alive: () => Call.ByName("main.Launcher.Alive"),
  closeScreen: () => Call.ByName("main.Launcher.CloseScreen"),
  closeMenu: () => Call.ByName("main.Launcher.CloseMenu"),
  power: (action) => Call.ByName("main.Launcher.Power", action),
  onPing: (listener) => void Events.On("ping", listener),
  onHome: (listener) => void Events.On("home", listener),
  onChange: (listener) => void Events.On("snapshot", (event) => listener(event.data as Snapshot)),
};

/** In "npm run dev", a simulated backend stands in for the Go program. */
export async function connect(): Promise<Backend> {
  return import.meta.env.DEV ? (await import("./dev")).simulated : wails;
}
