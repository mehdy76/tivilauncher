import type { AssistantSnapshot } from "./screens/assistant";
import type { LiveStream } from "./screens/twitch/api";
import type { Board, KeyAction, KeyPlace } from "./screens/keyboard";

/** Mirrors the Go type Snapshot in cmd/tivilauncher. */
export interface Snapshot {
  /** saver, saverDelay, in minutes, and motion are left out until chosen. */
  ui: { language: string; theme: string; layout: string; keyboard: string; saver?: string; saverDelay?: number; motion?: string; evening?: boolean; eveningFrom?: string; eveningUntil?: string; eveningTheme?: string };
  /** An answer is being read aloud. */
  reading?: boolean;
  /** Mirrors sleeptimer.State. */
  sleep: { /** Left, rounded up; 0 without a timer. */ minutes: number; /** The last minute. */ warning: boolean };
  apps: AppSnapshot[];
  online: boolean;
  bridge: boolean;
  configError: boolean;
  menu: { open: boolean; failed: boolean };
  /** Grows with every snapshot. */
  revision: number;
  stage: Stage;
  news: NewsSnapshot;
  photos: PhotosSnapshot;
  radio: RadioSnapshot;
  browser: BrowserSnapshot;
  screen: "" | Screen;
  twitch: TwitchSnapshot;
  jellyfin: SourceSnapshot<{ resume: Item[] | null; latest: Item[] | null; /** What the server advises. */ suggested: Item[] | null }>;
  youtube: SourceSnapshot<{ recent: Video[] | null; earlier: Video[] | null; /** Chosen here, among what is popular and what was watched. */ suggested: Video[] | null; channels: Channel[] | null }>;
  weather: WeatherSnapshot;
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
  mode: "main" | "corner" | "paused";
  heard: boolean;
}

export type Corner = "top-left" | "top-right" | "bottom-left" | "bottom-right";

/** Live picture that Windows draws above the page, in shares of the window. */
export interface LivePicture {
  id: string;
  x: number;
  y: number;
  width: number;
  height: number;
}

export type Screen = "twitch" | Shelf | "settings" | "apps" | "server" | "weather" | "city" | "assistant" | "phone" | "news" | "feeds" | "browser" | "stats" | "photos" | "radio";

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

/** What a spoken command asks for; mirrors voice.Intent. */
export interface Intent {
  kind: "" | "open" | "volume_up" | "volume_down" | "mute" | "home" | "back" | "weather" | "twitch_search" | "corner" | "close" | "ask"
    | "volume_set" | "pause" | "play" | "next" | "previous" | "news" | "stats" | "discover" | "site" | "browse" | "sleep_timer" | "sleep_cancel" | "radio" | "radio_stop";
  app: string;
  text: string;
  /** The volume in percent, or how many days from today the weather is asked for. */
  number: number;
}

/** Mirrors assistant.Facts: what a model cannot know by itself. */
export interface Facts {
  date: string;
  time: string;
  city: string;
  weather: string;
}

/** Mirrors weather.State. */
export interface WeatherSnapshot {
  place: Place | null;
  forecast: Forecast | null;
  failed: boolean;
}

export interface Place {
  name: string;
  region: string;
  district: string;
  country: string;
  latitude: number;
  longitude: number;
  timezone: string;
}

export type Condition =
  | "unknown" | "clear" | "partly-cloudy" | "cloudy" | "fog" | "drizzle" | "rain"
  | "freezing-rain" | "snow" | "showers" | "snow-showers" | "thunderstorm";

/** Times are those of the clocks there: they are cut, never converted. */
export interface Forecast {
  updated: string;
  /** Seconds. */
  utcOffset: number;
  current: {
    condition: Condition;
    day: boolean;
    temperature: number;
    apparent: number | null;
    humidity: number | null;
    windSpeed: number | null;
    /** Where it comes from, in degrees. */
    windDirection: number | null;
    gusts: number | null;
    precipitation: number | null;
    pressure: number | null;
    clouds: number | null;
    dewPoint: number | null;
    /** Metres. */
    visibility: number | null;
    uv: number | null;
  };
  /** From the current hour to the end of the last day. */
  hourly: HourForecast[];
  daily: DayForecast[];
  /** What the air holds now. Null when unknown. */
  air: {
    /** European index, 0 for the best. */
    aqi: number | null;
    /** µg/m³, like the next ones. */
    pm25: number | null;
    pm10: number | null;
    no2: number | null;
    ozone: number | null;
    /** In grains per m³, the highest first. */
    pollens: { kind: Pollen; level: number }[];
  } | null;
}

export type Pollen = "alder" | "birch" | "grass" | "mugwort" | "olive" | "ragweed";

export interface HourForecast {
  time: string;
  condition: Condition;
  day: boolean;
  temperature: number | null;
  apparent: number | null;
  precipitation: number | null;
  probability: number | null;
  windSpeed: number | null;
  windDirection: number | null;
  gusts: number | null;
  uv: number | null;
  aqi: number | null;
}

export interface DayForecast {
  date: string;
  condition: Condition;
  min: number | null;
  max: number | null;
  apparentMin: number | null;
  apparentMax: number | null;
  probability: number | null;
  /** Millimetres. */
  precipitation: number | null;
  /** Centimetres. */
  snowfall: number | null;
  windSpeed: number | null;
  windDirection: number | null;
  gusts: number | null;
  uv: number | null;
  aqi: number | null;
  humidity: number | null;
  pressure: number | null;
  visibility: number | null;
  clouds: number | null;
  sunrise: string;
  sunset: string;
  /** Seconds. */
  sunshine: number | null;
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
  weather?: Glance;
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

/** The weather in a glance. */
export interface Sky {
  condition: Condition;
  day: boolean;
  temperature: string;
}

/** What the home screen tells without opening anything. */
export interface Glance extends Sky {
  words: string;
  facts: Fact[];
}

/** How bad, from 0 to 5. Always next to its number, never alone. */
export type Level = 0 | 1 | 2 | 3 | 4 | 5;

export interface Fact {
  label: string;
  value: string;
  note?: string;
  level?: Level;
}

export interface HourView extends Sky {
  time: string;
  /** Height on the curve, 0 to 1. */
  height: number;
  rain: string;
  /** 0 to 1. */
  chance: number;
  wind: string;
  /** Where the wind goes, in degrees. */
  heading?: number;
  uv: string;
  uvLevel?: Level;
  air: string;
  airLevel?: Level;
}

export interface WeatherView extends ScreenView {
  days: { name: string; condition: Condition; min: string; max: string; rain: string }[];
  focused: number;
  /** Of the focused day: now, for today. */
  detail?: { condition: Condition; day: boolean; temperature: string; low: string; words: string; facts: Fact[]; more: Fact[] };
  hours: HourView[];
  /** Names of the rows of the hours, empty for one that has nothing to show. */
  rows: { temperature: string; rain: string; wind: string; uv: string; air: string; pollutants: string };
  /** What the air holds now. */
  air: string;
  change: Hint;
  credit: string;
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

/** Mirrors photos.State. */
export interface PhotosSnapshot {
  status: "unconfigured" | "scanning" | "ready" | "empty" | "unreachable";
  /** Grows when the lists have changed. */
  revision: number;
  count: number;
  /** HEIC photos, which cannot be shown. */
  skipped: number;
  busy: boolean;
  /** Ids of photos taken at random, for the screensaver. */
  sample: string[] | null;
}

/** Mirrors photos.Album. */
export interface Album {
  id: string;
  name: string;
  count: number;
  cover: string;
}

/** Mirrors photos.Photo. */
export interface Photo {
  id: string;
  /** "2026-12-27T21:30:00", in the time of the place. */
  taken: string;
}

/** What every built-in screen has in common. */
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

/** "settings", "phone" and "cancel" are handled by the page. */
export type MenuAction = PowerAction | "settings" | "phone" | "timer" | "after" | "cancel";

/** What holding OK on an application offers. */
export type TileAction = "corner" | "close" | "move" | "hide" | "unpin";

/** What holding OK on a site offers. */
export type SiteAction = "keep" | "pin" | "unpin" | "rename" | "remove";

/** Mirrors the actions of Launcher.Power in cmd/tivilauncher. */
export type PowerAction = "sleep" | "restart" | "shutdown" | "desktop";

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
