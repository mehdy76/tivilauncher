/** Mirrors the Go type Snapshot in cmd/tivilauncher. */
export interface Snapshot {
  ui: { language: string; theme: string; layout: string };
  apps: AppSnapshot[];
  online: boolean;
  bridge: boolean;
  configError: boolean;
  menu: { open: boolean; failed: boolean };
  /** Grows with every snapshot. */
  revision: number;
  screen: "" | Screen;
  twitch: TwitchSnapshot;
  jellyfin: SourceSnapshot<{ resume: Item[] | null; latest: Item[] | null }>;
  settings: {
    chat: boolean;
    unsaved: boolean;
    /** Address of the Jellyfin server. */
    server: string;
    apps: { id: string; name: string; hidden: boolean; installed: boolean }[];
  };
  /** Mirrors update.State. */
  update: {
    status: "off" | "current" | "checking" | "downloading" | "ready" | "installing" | "offline" | "failed";
    current: string;
    available: string;
  };
}

export type Screen = "twitch" | "jellyfin" | "settings" | "apps" | "server";

/** Mirrors source.State. */
export interface SourceSnapshot<T> {
  status: "unconfigured" | "signed-out" | "loading" | "code" | "ready" | "offline" | "refused";
  code: string;
  url: string;
  items: T;
}

export interface Item {
  id: string;
  title: string;
  subtitle: string;
  season: number;
  episode: number;
  year: number;
  minutes: number;
  progress: number;
  image: string;
}

export interface TwitchSnapshot extends SourceSnapshot<Stream[] | null> {
  player: { channel: string; status: Status; reason: Reason };
}

export interface Stream {
  login: string;
  name: string;
  title: string;
  game: string;
  viewers: number;
  thumbnail: string;
}

export type Status = "idle" | "starting" | "running" | "error";
export type Reason = "" | "not-installed" | "launch-failed" | "exited" | "timeout";

export interface AppSnapshot {
  id: string;
  name: string;
  icon: string;
  hue: number;
  /** Set for a built-in screen. */
  view: string;
  /** Set when the home screen shows content of a service. */
  source: string;
  status: Status;
  reason: Reason;
}

/**
 * Everything a layout needs, already worded and decided. A layout only draws:
 * it holds no state, calls no backend and contains no text of its own.
 */
export interface HomeView {
  cards: Card[];
  focused: number;
  clock: string;
  alerts: string[];
}

/** A picture with up to three lines. */
export interface Tile {
  id: string;
  name: string;
  title: string;
  details: string;
  image: string;
  /** 0 to 1; 0 shows nothing. */
  progress: number;
}

/** What every built-in screen has in common. */
export interface ScreenView {
  title: string;
  hue: number;
  /** Something to know that does not prevent from using the screen. */
  note: string;
  /** Shown instead of the content. */
  panel?: Panel;
}

export interface Panel {
  title: string;
  text: string;
  /** A code to confirm, and the address that a QR code holds. */
  code?: { value: string; url: string; site: string };
  busy?: boolean;
  /** Absent when there is nothing to do but wait. */
  action?: Hint;
}

export interface Hint {
  button: string;
  label: string;
}

export interface TwitchView extends ScreenView {
  tiles: Tile[];
  focused: number;
}

export interface JellyfinView extends ScreenView {
  rows: { title: string; empty: string; tiles: Tile[]; focused: number }[];
  row: number;
}

export interface SettingsView extends ScreenView {
  items: { id: string; label: string; value: string; choice: boolean; /** Replaces the value while focused. */ action?: Hint }[];
  focused: number;
}

/** Types an address with the remote. */
export interface KeyboardView extends ScreenView {
  value: string;
  placeholder: string;
  place: { row: number; column: number };
  message: string;
  alert: boolean;
  erase: string;
  done: string;
}

/** The Power menu, shown over any layout. */
export interface MenuView {
  title: string;
  items: { action: MenuAction; label: string }[];
  focused: number;
  /** Name of the button that confirms. */
  button: string;
  /** What the action will do, possibly empty. */
  text: string;
  /** What went wrong, possibly empty. */
  message: string;
}

/** "settings" and "cancel" are handled by the page. */
export type MenuAction = PowerAction | "settings" | "cancel";

/** Mirrors the actions of Launcher.Power in cmd/tivilauncher. */
export type PowerAction = "sleep" | "restart" | "shutdown" | "desktop";

export interface Card {
  id: string;
  name: string;
  icon: string;
  hue: number;
  status: Status;
  /** What the application is doing or what went wrong, possibly empty. */
  message: string;
  /** The message in one or two words, for when space is short. */
  badge: string;
  /** What can be done now, and with which button. */
  action: Hint;
  /** What Down leads to, if anything. */
  more?: Hint;
  /** A glimpse of the content, if there is some and nothing more urgent. */
  preview?: { title: string; tiles: Tile[] };
}
