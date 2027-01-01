import { Call, Events } from "@wailsio/runtime";
import type { ConnectionsApi } from "./screens/connections";
import type { PcApi } from "./screens/settingsPc";
import type { PhonePage } from "./screens/settingsPhone";
import type { VolumeLook } from "./themes/volume";
import type { EndResult, ProcessID, Sample } from "./screens/stats";
import type { TwitchApi } from "./screens/twitch/api";
import type { Corner, Facts, Intent, LivePicture, ModuleId, MusicButton, PhonePlay, PowerAction, Screen, Shelf, Snapshot, StreamAction, Video } from "./types";

export interface Backend {
  /** The settings that name programs, folders and keys. */
  pc: PcApi;
  snapshot(): Promise<Snapshot>;
  open(id: string): Promise<void>;
  cancel(): Promise<void>;
  /** Browses Twitch, and plays what it finds. */
  twitch: TwitchApi;
  /** Plays something from the Jellyfin rows. */
  playItem(id: string): Promise<void>;
  /** The same for YouTube. */
  playVideo(id: string): Promise<void>;
  /** Plays a file of the PC, from where the user stopped unless restart. */
  playFile(path: string, restart: boolean): Promise<void>;
  /** Downloads what reads the videos, then plays the one that waits for it. */
  installVideoEngine(): Promise<void>;
  /** Devices already known will have to type a code again. */
  forgetCast(): Promise<void>;
  hideCastCode(): Promise<void>;
  /** Asks the device that plays music with AirPlay: false when it did not obey. */
  controlMusic(button: MusicButton): Promise<boolean>;
  /** Closes the panel about it, and gives up on its download. */
  cancelVideoEngine(): Promise<void>;
  /** The latest videos of a channel. */
  youtubeChannel(id: string): Promise<Video[] | null>;
  /** Opens a page in the browser of the TV. */
  openSite(url: string): Promise<void>;
  /** What the user typed: an address, or words to look for. */
  browse(text: string): Promise<void>;
  /** Adds a favourite, or changes its name. */
  keepSite(url: string, name: string): Promise<void>;
  forgetSite(url: string): Promise<void>;
  /** Puts a site among the applications of the home screen, or takes it away. */
  pinSite(url: string, pinned: boolean): Promise<void>;
  refreshNews(): Promise<void>;
  /** "" plays the last station. */
  playRadio(id: string): Promise<void>;
  /** Ends with the noise. Without a text, it is the last one again. */
  makeNoise(text: string): Promise<void>;
  stopNoise(): Promise<void>;
  stopRadio(): Promise<void>;
  setRadioFavourite(id: string, favourite: boolean): Promise<void>;
  setFeed(id: string, enabled: boolean): Promise<void>;
  /** Adds the feed of an address, which may be that of a site. */
  addFeed(address: string): Promise<"" | "invalid" | "unreachable" | "none" | "known">;
  removeFeed(id: string): Promise<void>;
  /** The Wi-Fi and the Bluetooth of the PC. */
  connections: ConnectionsApi;
  show(screen: Screen): Promise<void>;
  /** What the PC is doing, null when the panel is not open. */
  stats(): Promise<Sample | null>;
  /** Stops the processes of a program, if it may be. */
  endProgram(processes: ProcessID[]): Promise<EndResult>;
  setOption(name: string, value: string): Promise<void>;
  signOut(service: "twitch" | Shelf): Promise<void>;
  setAppHidden(id: string, hidden: boolean): Promise<void>;
  /** Sorts the home screen; ids are all the applications that show. */
  setAppOrder(ids: string[]): Promise<void>;
  /** Starts the launcher again if it works. force keeps a server that does not answer. */
  setServer(address: string, force: boolean): Promise<"" | "invalid" | "unreachable" | "unsaved">;
  /** What the screens of a module ask for: it knows its own methods, and so does its half in Go. */
  callModule<T>(id: ModuleId, method: string, argument: unknown): Promise<T>;
  /** The answer comes with the snapshots. */
  ask(question: string, facts: Facts): Promise<void>;
  stopAnswer(): Promise<void>;
  /** What the user says, or "". Go shows why in the snapshot. */
  dictate(): Promise<string>;
  /** What the user orders. */
  command(): Promise<Intent>;
  /** Ends the sentence. */
  voiceButton(): Promise<void>;
  /** resume brings back the application left to listen. */
  closeVoice(resume: boolean): Promise<void>;
  volume(change: "up" | "down" | "mute"): Promise<void>;
  /** In percent. */
  setVolume(percent: number): Promise<void>;
  /** Acts on what the application plays; false when it cannot. */
  control(action: "pause" | "play" | "next" | "previous"): Promise<boolean>;
  /** Tells phones whether there is a line to fill, and what it holds. */
  typing(active: boolean, value: string, address: boolean): Promise<void>;
  /** What a phone writes in that line. */
  onText(listener: (typed: { text: string; done: boolean }) => void): void;
  /** What a phone writes without a line. */
  onOrder(listener: (intent: Intent) => void): void;
  /** Tells phones which theme shows. */
  shownTheme(theme: string): Promise<void>;
  /** Gives the bar of the volume the look of the theme. */
  volumeLook(look: VolumeLook): Promise<void>;
  /** What a phone does in the games. */
  onPlay(listener: (play: PhonePlay) => void): void;
  /** Tells phones which game shows, or null. */
  shownGame(game: object | null): Promise<void>;
  /** The settings as they are, for phones to show and change. */
  shownSettings(pages: PhonePage[]): Promise<void>;
  /** Disconnects them all. */
  forgetPhones(): Promise<void>;
  /** Makes phones connect through this network card. */
  usePhoneCard(card: string): Promise<void>;
  /** The button of the microphone. */
  onVoice(listener: () => void): void;
  /** The buttons of a controller, named like keys. */
  onPad(listener: (press: { key: string; repeat: boolean; up: boolean }) => void): void;
  /** The keys come from a keyboard, or from the remote again. */
  onKeys(listener: (device: string) => void): void;
  /** Checks for an update, or installs the one that is ready. */
  continueUpdate(): Promise<void>;
  /** Tells that the page works. Go asks with onPing, and reloads it otherwise. */
  alive(): Promise<void>;
  onPing(listener: () => void): void;
  closeScreen(): Promise<void>;
  closeMenu(): Promise<void>;
  /** What the Power button does, for those who have none. */
  toggleMenu(): Promise<void>;
  power(action: PowerAction): Promise<void>;
  /** Sleeps in so many minutes. 0 stops the timer. */
  setSleepTimer(minutes: number): Promise<void>;
  /** Closes the notice of the last minute. */
  hideSleepWarning(): Promise<void>;
  /** Like the Home button. */
  goHome(): Promise<void>;
  /** From the home screen, the list or the card, back to the application. From the Twitch screens too, while a stream is being added. */
  returnToApp(): Promise<void>;
  /** Fills the screen. The one in a corner takes the place of the main one, and gives its own. */
  switchTo(id: string): Promise<void>;
  /** The one in a corner fills the screen, and leaves the corner empty. */
  fillScreen(id: string): Promise<void>;
  putInCorner(id: string): Promise<void>;
  /** It waits behind, paused. */
  reduce(id: string): Promise<void>;
  moveCorner(place: Corner): Promise<void>;
  closeApp(id: string): Promise<void>;
  /** Acts on a channel that the player of Twitch shows. */
  stream(login: string, action: StreamAction): Promise<void>;
  /** Shows live pictures of applications, or none. */
  preview(pictures: LivePicture[]): Promise<void>;
  /** The page needs this side: the application in a corner, drawn above it, leaves it meanwhile. */
  makeRoom(side: "" | "left" | "right" | "bottom"): Promise<void>;
  /** Does it in 3 seconds, for the user to change their mind. */
  soon(action: "open" | "close", id: string): Promise<void>;
  cancelPending(): Promise<void>;
  /** Takes back the last corner. */
  undo(): Promise<void>;
  /** This layer is painted: the window can come in front. */
  layerReady(layer: string): Promise<void>;
  /** OK was held on a phone. Keys tell it by themselves. */
  onHold(listener: () => void): void;
  /** Calls listener whenever the home screen is shown again. */
  onHome(listener: () => unknown): void;
  onChange(listener: (snapshot: Snapshot) => void): void;
}

/** Go keeps the states of the modules together. */
const unpack = ({ modules, ...snapshot }: { modules: object }) => ({ ...snapshot, ...modules }) as Snapshot;

const wails: Backend = {
  pc: {
    read: async () => {
      const state = await Call.ByName("main.Launcher.PCSettings");
      return { ...state, apps: state.apps ?? [], startup: state.startup ?? [], photos: state.photos ?? [] };
    },
    changeApp: (id, field, value) => Call.ByName("main.Launcher.ChangeApp", id, field, value),
    addApp: (app) => Call.ByName("main.Launcher.AddApp", app),
    removeApp: (id) => Call.ByName("main.Launcher.RemoveApp", id),
    sortApps: (ids) => Call.ByName("main.Launcher.SortApps", ids),
    changeStartup: (from, to) => Call.ByName("main.Launcher.ChangeStartup", from, to),
    changePhotoFolder: (from, to) => Call.ByName("main.Launcher.ChangePhotoFolder", from, to),
    saveKey: (engine, key) => Call.ByName("main.Launcher.SaveKey", engine, key),
    forgetKey: (engine) => Call.ByName("main.Launcher.ForgetKey", engine),
    saveYouTube: (id, secret) => Call.ByName("main.Launcher.SaveYouTubeClient", id, secret),
    forgetYouTube: () => Call.ByName("main.Launcher.ForgetYouTubeClient"),
    setTwitchClient: (id) => Call.ByName("main.Launcher.SetTwitchClient", id),
    models: () => Call.ByName("main.Launcher.AssistantModels"),
    download: (model) => {
      const done = Call.ByName("main.Launcher.DownloadModel", model);
      return { done, stop: () => void done.cancel() };
    },
    progress: () => Call.ByName("main.Launcher.DownloadProgress"),
    setBoots: (on) => Call.ByName("main.Launcher.SetBoots", on),
    uninstall: () => Call.ByName("main.Launcher.Uninstall"),
    reset: () => Call.ByName("main.Launcher.ResetSettings"),
    restart: () => Call.ByName("main.Launcher.Restart"),
  },
  snapshot: async () => unpack(await Call.ByName("main.Launcher.Snapshot")),
  open: (id) => Call.ByName("main.Launcher.Open", id),
  cancel: () => Call.ByName("main.Launcher.Cancel"),
  twitch: {
    streams: (category, cursor) => Call.ByName("main.Launcher.TwitchStreams", category, cursor),
    categories: (cursor) => Call.ByName("main.Launcher.TwitchCategories", cursor),
    search: (text) => Call.ByName("main.Launcher.TwitchSearch", text),
    followed: (cursor) => Call.ByName("main.Launcher.TwitchFollowed", cursor),
    channel: (login) => Call.ByName("main.Launcher.TwitchChannel", login),
    videos: (channel, cursor) => Call.ByName("main.Launcher.TwitchVideos", channel, cursor),
    clips: (channel, cursor) => Call.ByName("main.Launcher.TwitchClips", channel, cursor),
    say: (channel, text) => Call.ByName("main.Launcher.TwitchSay", channel, text),
    play: (kind, id) => Call.ByName("main.Launcher.Play", kind, id),
    playBeside: (login) => Call.ByName("main.Launcher.PlayBeside", login),
  },
  playItem: (id) => Call.ByName("main.Launcher.PlayItem", id),
  playFile: (path, restart) => Call.ByName("main.Launcher.PlayFile", path, restart),
  installVideoEngine: () => Call.ByName("main.Launcher.InstallVideoEngine"),
  forgetCast: () => Call.ByName("main.Launcher.ForgetCast"),
  hideCastCode: () => Call.ByName("main.Launcher.HideCastCode"),
  controlMusic: (button) => Call.ByName("main.Launcher.ControlMusic", button),
  cancelVideoEngine: () => Call.ByName("main.Launcher.CancelVideoEngine"),
  youtubeChannel: (id) => Call.ByName("main.Launcher.YouTubeChannel", id),
  openSite: (url) => Call.ByName("main.Launcher.OpenSite", url),
  browse: (text) => Call.ByName("main.Launcher.Browse", text),
  keepSite: (url, name) => Call.ByName("main.Launcher.KeepSite", url, name),
  forgetSite: (url) => Call.ByName("main.Launcher.ForgetSite", url),
  pinSite: (url, pinned) => Call.ByName("main.Launcher.PinSite", url, pinned),
  refreshNews: () => Call.ByName("main.Launcher.RefreshNews"),
  makeNoise: (text) => Call.ByName("main.Launcher.MakeNoise", text),
  stopNoise: () => Call.ByName("main.Launcher.StopNoise"),
  playRadio: (id) => Call.ByName("main.Launcher.PlayRadio", id),
  stopRadio: () => Call.ByName("main.Launcher.StopRadio"),
  setRadioFavourite: (id, favourite) => Call.ByName("main.Launcher.SetRadioFavourite", id, favourite),
  setFeed: (id, enabled) => Call.ByName("main.Launcher.SetFeed", id, enabled),
  addFeed: (address) => Call.ByName("main.Launcher.AddFeed", address),
  removeFeed: (id) => Call.ByName("main.Launcher.RemoveFeed", id),
  playVideo: (id) => Call.ByName("main.Launcher.PlayVideo", id),
  connections: {
    switchWiFi: (on) => Call.ByName("main.Launcher.SwitchWiFi", on),
    joinWiFi: (id, password) => Call.ByName("main.Launcher.JoinWiFi", id, password),
    leaveWiFi: () => Call.ByName("main.Launcher.LeaveWiFi"),
    forgetWiFi: (id) => Call.ByName("main.Launcher.ForgetWiFi", id),
    switchBluetooth: (on) => Call.ByName("main.Launcher.SwitchBluetooth", on),
    searchBluetooth: () => Call.ByName("main.Launcher.SearchBluetooth"),
    pairBluetooth: (id) => Call.ByName("main.Launcher.PairBluetooth", id),
    answerPairing: (typed, ok) => Call.ByName("main.Launcher.AnswerPairing", typed, ok),
    forgetBluetooth: (id) => Call.ByName("main.Launcher.ForgetBluetooth", id),
  },
  show: (screen) => Call.ByName("main.Launcher.Show", screen),
  stats: () => Call.ByName("main.Launcher.Stats"),
  endProgram: (processes) => Call.ByName("main.Launcher.EndProgram", processes),
  setOption: (name, value) => Call.ByName("main.Launcher.SetOption", name, value),
  signOut: (service) => Call.ByName("main.Launcher.SignOut", service),
  setAppHidden: (id, hidden) => Call.ByName("main.Launcher.SetAppHidden", id, hidden),
  setAppOrder: (ids) => Call.ByName("main.Launcher.SetAppOrder", ids),
  setServer: (address, force) => Call.ByName("main.Launcher.SetServer", address, force),
  callModule: (id, method, argument) => Call.ByName("main.Launcher.CallModule", id, method, argument),
  ask: (question, facts) => Call.ByName("main.Launcher.Ask", question, facts),
  stopAnswer: () => Call.ByName("main.Launcher.StopAnswer"),
  dictate: () => Call.ByName("main.Launcher.Dictate"),
  command: () => Call.ByName("main.Launcher.Command"),
  voiceButton: () => Call.ByName("main.Launcher.VoiceButton"),
  closeVoice: (resume) => Call.ByName("main.Launcher.CloseVoice", resume),
  volume: (change) => Call.ByName("main.Launcher.Volume", change),
  setVolume: (percent) => Call.ByName("main.Launcher.SetVolume", percent),
  control: (action) => Call.ByName("main.Launcher.Control", action),
  continueUpdate: () => Call.ByName("main.Launcher.ContinueUpdate"),
  alive: () => Call.ByName("main.Launcher.Alive"),
  closeScreen: () => Call.ByName("main.Launcher.CloseScreen"),
  toggleMenu: () => Call.ByName("main.Launcher.ToggleMenu"),
  closeMenu: () => Call.ByName("main.Launcher.CloseMenu"),
  power: (action) => Call.ByName("main.Launcher.Power", action),
  setSleepTimer: (minutes) => Call.ByName("main.Launcher.SetSleepTimer", minutes),
  hideSleepWarning: () => Call.ByName("main.Launcher.HideSleepWarning"),
  typing: (active, value, address) => Call.ByName("main.Launcher.Typing", active, value, address),
  onText: (listener) => void Events.On("text", (event) => listener(event.data)),
  onOrder: (listener) => void Events.On("order", (event) => listener(event.data)),
  onPlay: (listener) => void Events.On("play", (event) => listener(event.data)),
  shownGame: (game) => Call.ByName("main.Launcher.ShownGame", game),
  shownTheme: (theme) => Call.ByName("main.Launcher.ShownTheme", theme),
  volumeLook: (look) => Call.ByName("main.Launcher.VolumeLook", look),
  shownSettings: (pages) => Call.ByName("main.Launcher.ShownSettings", pages),
  forgetPhones: () => Call.ByName("main.Launcher.ForgetPhones"),
  usePhoneCard: (card) => Call.ByName("main.Launcher.UsePhoneCard", card),
  onVoice: (listener) => void Events.On("voice", listener),
  onPad: (listener) => void Events.On("pad", (event) => listener(event.data)),
  onKeys: (listener) => void Events.On("device", (event) => listener(event.data)),
  onPing: (listener) => void Events.On("ping", listener),
  goHome: () => Call.ByName("main.Launcher.GoHome"),
  returnToApp: () => Call.ByName("main.Launcher.ReturnToApp"),
  switchTo: (id) => Call.ByName("main.Launcher.SwitchTo", id),
  fillScreen: (id) => Call.ByName("main.Launcher.FillScreen", id),
  putInCorner: (id) => Call.ByName("main.Launcher.PutInCorner", id),
  reduce: (id) => Call.ByName("main.Launcher.Reduce", id),
  moveCorner: (place) => Call.ByName("main.Launcher.MoveCorner", place),
  closeApp: (id) => Call.ByName("main.Launcher.CloseApp", id),
  stream: (login, action) => Call.ByName("main.Launcher.Stream", login, action),
  preview: (pictures) => Call.ByName("main.Launcher.Preview", pictures),
  makeRoom: (side) => Call.ByName("main.Launcher.MakeRoom", side),
  soon: (action, id) => Call.ByName("main.Launcher.Soon", action, id),
  cancelPending: () => Call.ByName("main.Launcher.CancelPending"),
  undo: () => Call.ByName("main.Launcher.Undo"),
  layerReady: (layer) => Call.ByName("main.Launcher.LayerReady", layer),
  onHold: (listener) => void Events.On("hold", listener),
  onHome: (listener) => void Events.On("home", listener),
  onChange: (listener) => void Events.On("snapshot", (event) => listener(unpack(event.data))),
};

/** In "npm run dev", a simulated backend stands in for the Go program. */
export async function connect(): Promise<Backend> {
  return import.meta.env.DEV ? (await import("./dev")).simulated : wails;
}
