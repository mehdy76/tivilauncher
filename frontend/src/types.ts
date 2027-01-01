import type { AssistantSnapshot } from "./screens/assistant";
import type { ConnectionScreen, ConnectionsSnapshot } from "./screens/connections";
import type { LiveStream } from "./screens/twitch/api";
import type { Board, KeyAction, KeyPlace } from "./screens/keyboard";

/**
 * What the modules publish, and their screens besides the one that has their name.
 * Each one adds itself in its own types.ts, for the core not to know them.
 */
export interface Modules {}
export type ModuleId = keyof Modules;
type ModuleStates = { [Id in ModuleId]: Modules[Id]["state"] };
export type ModuleScreen = ModuleId | Modules[ModuleId]["screens"];

/** Mirrors the Go type Snapshot in cmd/tivilauncher, with the modules next to the rest. */
export interface Snapshot extends ModuleStates {
  /** saver, saverDelay, in minutes, motion, highlight, scale, in percent, and the evening are left out until chosen. */
  ui: { language: string; theme: string; layout: string; keyboard: string; saver?: string; saverDelay?: number; motion?: string; highlight?: string; scale?: number; /** Of the small pictures, in percent. */ transparency?: number; evening?: boolean; eveningFrom?: string; eveningUntil?: string; eveningTheme?: string; /** Rows of Discover that are turned off, between commas. */ discoverOff?: string; /** The same for the weather of the home screen. */ weatherOff?: string };
  /** An answer is being read aloud. */
  reading?: boolean;
  /** Mirrors sleeptimer.State. */
  sleep: { /** Left, rounded up; 0 without a timer. */ minutes: number; /** The last minute. */ warning: boolean };
  apps: AppSnapshot[];
  online: boolean;
  bridge: boolean;
  configError: boolean;
  menu: { open: boolean; failed: boolean; /** Nothing shows until the next press. */ black?: boolean };
  /** Grows with every snapshot. */
  revision: number;
  /** A controller was used last, rather than the remote. */
  device?: string;
  stage: Stage;
  /** The file of the PC that plays, or null. */
  video: { title: string; /** In seconds. */ position: number; duration: number; paused: boolean; app: string } | null;
  /** Mirrors EngineState: mpv, which reads the videos, is not there yet. */
  videoEngine: { status: "" | "ask" | "downloading" | "failed"; percent: number; problem?: "offline" | "disk" | "failed" };
  /** Mirrors CastView: the screens of phones and computers, on the TV. */
  cast: CastSnapshot;
  noise: NoiseSnapshot;
  news: NewsSnapshot;
  radio: RadioSnapshot;
  browser: BrowserSnapshot;
  connections: ConnectionsSnapshot;
  screen: "" | Screen;
  twitch: TwitchSnapshot;
  jellyfin: SourceSnapshot<{ resume: Item[] | null; latest: Item[] | null; /** What the server advises. */ suggested: Item[] | null }>;
  youtube: SourceSnapshot<{ recent: Video[] | null; earlier: Video[] | null; /** Chosen here, among what is popular and what was watched. */ suggested: Video[] | null; channels: Channel[] | null }>;
  assistant: AssistantSnapshot;
  voice: VoiceSnapshot;
  /** Mirrors phone.State. */
  phone: {
    status: "" | "starting" | "ready" | "failed";
    enabled: boolean;
    /** Holds the code. */
    url: string;
    site: string;
    code: string;
    /** A phone was added since the screen opened. */
    paired: boolean;
    /** One for each network card of the PC. Null until the server starts. */
    addresses: { card: string; ip: string; used: boolean }[] | null;
  };
  settings: {
    chat: boolean;
    /** Language of the Twitch channels to discover, or "all". */
    streams: string;
    /** In the open applications: a card for each stream that plays, or one for all. */
    streamCards: "each" | "one";
    /** What answers the questions. */
    engine: string;
    /** Its models, null when unknown. The one in use is in assistant. */
    models: string[] | null;
    /** Voices that can read its answers, null when none is installed. */
    voices: string[] | null;
    /** The one in use, "off" for none. */
    voice: string;
    /** Models that hear the user, null when there is no choice. */
    recognitions: string[] | null;
    recognition: string;
    /** Install new versions without asking. */
    autoUpdate: boolean;
    /** Of the keyboard and of the mouse, over any application. */
    shortcuts: boolean;
    /** How loud the presses on a remote are. */
    remoteNoise: "off" | "quiet" | "normal" | "loud";
    /** How often a gibbon sings. */
    gibbon: "off" | "rare" | "sometimes" | "often";
    /** How often a monster jumps at the user. */
    scream: "off" | "rare" | "often";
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
    /** What is new in it, by language. Null when unknown. */
    notes: Record<string, string[]> | null;
  };
}

export interface CastSnapshot {
  /** Of this TV, on the devices. */
  name: string;
  airplay: CastReceiver;
  miracast: CastReceiver;
  /** Where AirPlay can show. */
  networks: { card: string; ip: string }[] | null;
  /** The only one where it does, "" for all of them. */
  card: string;
  /** What a device plays with AirPlay without a picture. */
  music?: Music | null;
}

/** Mirrors cast.Music. */
export interface Music {
  title: string;
  artist: string;
  album: string;
  /** The address of the picture, "" without one. */
  cover: string;
  playing: boolean;
  /** In milliseconds, at the time "at". It goes on while playing. */
  position: number;
  at: number;
  /** 0 when unknown, as for a radio. */
  length: number;
  /** The device can be controlled. */
  remote: boolean;
}

/** "play" also pauses. */
export type MusicButton = "previous" | "play" | "next";

export type CastId = "airplay" | "miracast";

export interface CastReceiver {
  on: boolean;
  /** Each new device for a code. */
  asks: boolean;
  /** Before it runs, AirPlay is downloaded. */
  status: "" | "downloading" | "missing" | "starting" | "waiting" | "asking" | "showing" | "failed";
  /** To type on the device. */
  code?: string;
  reason?: "offline" | "disk" | "failed" | "wifi" | "unsupported" | "busy" | "policy" | "blocked" | "public";
  percent?: number;
}

/** What is on the screen: this page, applications, or both. */
export interface Stage {
  /** "" is the page alone, "app" an application alone. The others are the page over an application. */
  layer: "" | "app" | "home" | "switcher" | "card" | "menu";
  /** The main one first, then the most recent. */
  open: OpenApp[];
  /** Of the application in a corner, or where one would go. */
  place: Corner;
  /** Done after ms unless cancelled. A new id is a new countdown. */
  pending: { action: "open" | "close" | "play"; name: string; ms: number; id: number } | null;
  /** Just put in a corner. */
  undo: { name: string; id: number } | null;
}

export interface OpenApp {
  id: string;
  /** Its place on the home screen, that the player of Twitch shares with Twitch. */
  app: string;
  name: string;
  icon: string;
  /** Of a site, as a data: address. */
  image: string;
  hue: number;
  /** "behind" is hidden like a paused one, but heard. */
  mode: "main" | "corner" | "paused" | "behind";
  heard: boolean;
  /** Channels that the player of Twitch shows, the main one first. */
  streams?: OpenStream[];
  /** Of the video already seen, from 0 to 1. */
  progress?: number;
  /** AirPlay without a picture: a screen of the page instead of a window. */
  music?: { title: string; cover: string };
}

export interface OpenStream {
  login: string;
  name: string;
}

/** What the launcher does with one of them: the whole screen, the screen shared with the others, the panel of the player, a corner, or closing only that one. */
export type StreamAction = "full" | "together" | "manage" | "corner" | "close";

export type Corner = "top-left" | "top-right" | "bottom-left" | "bottom-right";

/** Live picture that Windows draws above the page, in shares of the window. */
export interface LivePicture {
  /** Of an application, or of one of its streams: "id:login". */
  id: string;
  x: number;
  y: number;
  width: number;
  height: number;
}

export type Screen = "twitch" | Shelf | "settings" | "server" | "assistant" | "phone" | "news" | "feeds" | "browser" | "stats" | "radio" | CastId | ConnectionScreen | ModuleScreen;

/** Services shown as rows of videos, that another application plays. */
export type Shelf = "jellyfin" | "youtube";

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

/** Mirrors youtube.Video. */
export interface Video {
  id: string;
  title: string;
  channel: string;
  image: string;
  published: string;
  /** 0 for a live stream. */
  seconds: number;
  live: boolean;
}

/** Mirrors youtube.Channel. */
export interface Channel {
  id: string;
  name: string;
  image: string;
}

export interface TwitchSnapshot extends SourceSnapshot<LiveStream[] | null> {
  player: { channel: string; status: Status; reason: Reason };
  /** A channel is being chosen for the player, in the corner meanwhile. */
  adding: boolean;
  /** While adding: it takes the place of what plays, that nothing can go next to. */
  replacing: boolean;
  /** Back was pressed in the player: it goes on, and Back again closes it. */
  leaving: boolean;
}

/** Mirrors radio.State: favourites first. */
export interface RadioSnapshot {
  stations: Station[];
  /** The ID of the station to hear, or "". */
  playing: string;
  last: string;
}

/** Mirrors radio.Station. */
export interface Station {
  id: string;
  name: string;
  url: string;
  hue: number;
  favourite: boolean;
}

/** Mirrors news.State. */
export interface NewsSnapshot {
  status: "loading" | "ready" | "offline" | "empty";
  /** The latest first. */
  articles: Article[] | null;
  feeds: Feed[] | null;
  updated: string;
}

/** Mirrors news.Article. */
export interface Article {
  id: string;
  title: string;
  summary: string;
  source: string;
  /** Of the source. */
  name: string;
  topic: string;
  image: string;
  url: string;
  published: string;
}

/** Mirrors news.Feed. */
export interface Feed {
  id: string;
  name: string;
  topic: string;
  language: string;
  enabled: boolean;
  custom: boolean;
}

/** Mirrors browser.State. */
export interface BrowserSnapshot {
  sites: Site[] | null;
  recent: Site[] | null;
  blocker: boolean;
  /** Name of the engine. */
  search: string;
  /** "hidden" or "shown": the banners about cookies. Empty when nothing can hide them. */
  cookies: string;
}

/** Mirrors browser.Site. */
export interface Site {
  url: string;
  name: string;
  image: string;
  pinned: boolean;
}

/** Mirrors VoiceView in cmd/tivilauncher. */
export interface VoiceSnapshot {
  /** Speech recognition is installed. */
  available: boolean;
  /** "opening" until a microphone gives sound. */
  status: "" | "opening" | "listening" | "transcribing";
  source: "remote" | "pc" | "phone" | "";
  /** 0 to 1. */
  level: number;
  /** Why nothing was understood, until it is closed. */
  code: VoiceCode;
}

export type VoiceCode = "" | "not_installed" | "no_microphone" | "microphone_blocked" | "nothing_heard" | "busy" | "failed";

/** The noise that the user asked for; mirrors NoiseView. */
export interface NoiseSnapshot {
  status: "" | "making" | "playing" | "failed";
  /** Why it failed: a code of the assistant, or "none" when there is no last one. */
  code: string;
  asked: string;
  title: string;
  /** As in a comic. */
  word: string;
  emoji: string;
  /** The animated emoji, or "". */
  image: string;
  move: string;
  hue: number;
  /** How loud it is, 20 times a second, from 0 to 1. */
  levels: number[] | null;
}

/** What a spoken command asks for; mirrors voice.Intent. */
export interface Intent {
  kind: "" | "open" | "volume_up" | "volume_down" | "mute" | "home" | "back" | "twitch_search" | "corner" | "close" | "ask"
    | "volume_set" | "pause" | "play" | "next" | "previous" | "news" | "stats" | "discover" | "site" | "browse" | "sleep_timer" | "sleep_cancel" | "radio" | "radio_stop" | "noise" | ModuleId;
  app: string;
  text: string;
  /** The volume in percent, or what a module makes of the sentence. */
  number: number;
}

/** Mirrors assistant.Facts: what a model cannot know by itself. */
export interface Facts {
  date: string;
  time: string;
  /** Of the modules. */
  more: FactForAssistant[];
}

export interface FactForAssistant {
  label: string;
  /** Left out when empty. */
  value: string;
}

export type Status = "idle" | "starting" | "running" | "error";
export type Reason = "" | "not-installed" | "launch-failed" | "exited" | "timeout";

export interface AppSnapshot {
  id: string;
  name: string;
  icon: string;
  /** Of a site, as a data: address. */
  image: string;
  hue: number;
  /** Set for a built-in screen. */
  view: string;
  /** Set for a pinned site. */
  url: string;
  /** Set when the home screen shows content of a service. */
  source: string;
  status: Status;
  reason: Reason;
}

export type HomeTab = "discover" | "apps";

/** At the top of the home screen, over any layout. */
export interface TabsView {
  items: { id: HomeTab; label: string }[];
  selected: HomeTab;
  focused: boolean;
}

/**
 * Everything a layout needs, already worded and decided. A layout only draws:
 * it holds no state, calls no backend and contains no text of its own.
 */
export interface HomeView {
  cards: Card[];
  focused: number;
  /** The focused card follows the arrows. */
  moving: boolean;
  clock: string;
  alerts: string[];
  glance?: Glance;
  /** Of another module, on the other side. */
  other?: Glance;
  date: string;
  /** The tabs above have the focus: no card looks as if it had it. */
  away?: boolean;
  /** Something plays behind: the page lets it show. */
  over: boolean;
  /** Where the names go, away from the application in a corner. */
  place: "" | "low" | "raised";
  /** The side of the top that an application in a corner covers. */
  aside: "" | "left" | "right";
}

/** What the top of the home screen tells without opening anything. */
export interface Glance {
  /** Stroked on a 24 x 24 grid. */
  icon: string;
  /** Large, with its words under it. */
  value: string;
  words: string;
  /** Next to the value: where it is, empty for nothing. */
  place?: string;
  facts: Fact[];
  /** The value is understood next to a clock, without its words. */
  plain?: boolean;
}

/** How bad, from 0 to 5. Always next to its number, never alone. */
export type Level = 0 | 1 | 2 | 3 | 4 | 5;

export interface Fact {
  label: string;
  value: string;
  note?: string;
  level?: Level;
  /** Of an arrow after the value, in degrees clockwise from the top. */
  heading?: number;
}

/** A picture with up to three lines. */
export interface Tile {
  id: string;
  name: string;
  title: string;
  details: string;
  image: string;
  /** A tall picture, for want of a wide one. */
  poster?: string;
  /** 0 to 1; 0 shows nothing. */
  progress: number;
}

/** What every built-in screen has in common. */
/** Mirrors phone.Play: what a phone does in the games. */
export interface PhonePlay {
  /** From 1. */
  player: number;
  do: "join" | "leave" | "down" | "up" | "choose";
  /** A button, or the game to start. */
  what: string;
  /** All those there now. */
  players: number[];
}

export interface ScreenView {
  title: string;
  hue: number;
  /** Something to know that does not prevent from using the screen. */
  note: string;
  /** Where the screen is in the settings, above its title. */
  path?: string;
  /** Shown instead of the content. */
  panel?: Panel;
  /** Over the rest, until it is answered. */
  asks?: Question | undefined;
}

/** Asked before what cannot be taken back. */
export interface Question {
  title: string;
  /** What will happen. */
  text: string;
  answers: string[];
  focused: number;
}

export interface Panel {
  title: string;
  text: string;
  /** A code to confirm, and the address that a QR code holds. */
  code?: { value: string; url: string; site: string };
  busy?: boolean;
  /** Absent when there is nothing to do but wait. */
  action?: Hint;
  /** What to choose from, with up and down. */
  list?: { title: string; items: { label: string; value: string; used: boolean; focused: boolean }[] };
}

export interface Hint {
  /** As the remote names it: input/buttons.ts knows what a controller has instead. */
  button: string;
  label: string;
}

export interface ShelfRow {
  /** Its place before the empty rows went last. */
  id: number;
  title: string;
  empty: string;
  tiles: Tile[];
  focused: number;
  /** Avatars rather than pictures. */
  round?: boolean;
}

export interface ShelfView extends ScreenView {
  rows: ShelfRow[];
  row: number;
}

/** A list to go through with up and down. */
export interface ListView extends ScreenView {
  rows: Row[];
  focused: number;
  /** About the focused row, or why it cannot be used. */
  help: string;
  /** The help tells of a problem. */
  alert: boolean;
}

export interface Row {
  id: string;
  label: string;
  value: string;
  /** Title of the group that starts here. */
  heading?: string;
  /** One starts here without a title. */
  starts?: boolean;
  /** In grey under the line, which is the last one of its group. One line. */
  footer?: string;
  /** In a coloured square: that of an application, or a drawing on a 24 x 24 grid. */
  icon?: { hue: number; name?: string; image?: string; path?: string };
  /** The first line of the settings: the PC itself, larger. */
  card?: boolean;
  /** Something waits behind it. */
  badge?: string;
  /** What OK does cannot be taken back. */
  danger?: boolean;
  /** OK adds one. */
  adds?: boolean;
  /** The arrows carry it. */
  moves?: boolean;
  /** The hue that it sets. */
  swatch?: number;
  /** What it means, below its name. */
  note?: string;
  /** Set for a switch. */
  on?: boolean;
  /** Set for the value in use. */
  used?: boolean;
  /** OK shows something more. */
  opens?: boolean;
  /** What OK does, when it opens nothing. */
  action?: string;
  /** OK does nothing. */
  disabled?: boolean;
  /** Its value tells of a problem. */
  problem?: boolean;
}

/** Types a line of text with the remote. */
export interface KeyboardView extends ScreenView {
  value: string;
  placeholder: string;
  board: Board;
  place: KeyPlace;
  message: string;
  alert: boolean;
  labels: Record<KeyAction, string>;
  /** The next letter is a capital. */
  upper?: boolean;
}

/** The Power menu, or the options of an application, shown over any layout. */
export interface MenuView<Action = MenuAction> {
  title: string;
  /** detail is said under the label; minutes is the delay of a sleep timer. */
  items: { action: Action; label: string; detail?: string; minutes?: number }[];
  focused: number;
  /** Name of the button that confirms. */
  button: string;
  /** What the action will do, possibly empty. */
  text: string;
  /** What went wrong, possibly empty. */
  message: string;
}

/** "power" (the list of what turns things off), "settings", "phone" and "cancel" are handled by the page. */
export type MenuAction = PowerAction | "power" | "settings" | "phone" | "update" | "timer" | "after" | "cancel";

/** What holding OK on an application offers. */
export type TileAction = "browse" | "corner" | "reduce" | "close" | "move" | "hide" | "unpin";

/** What holding OK on a site offers. */
export type SiteAction = "keep" | "pin" | "unpin" | "rename" | "remove";

/** Mirrors the actions of Launcher.Power in cmd/tivilauncher. */
export type PowerAction = "sleep" | "screenoff" | "black" | "closeapps" | "restart" | "shutdown" | "desktop";

export interface Card {
  id: string;
  name: string;
  icon: string;
  image: string;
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
  /** Absent when the application is closed. */
  open?: { state: "playing" | "paused" | "corner"; label: string };
}
