import { arrange, chatColumn, overlap, ringPlace, type Place, type Rect } from "./geometry";
import type { Quality, QualityOffer } from "./quality";
import { adSounds, corners, fitChat, layouts, type Layout, type PlayerSettings } from "./settings";

export type Kind = "channel" | "video" | "clip";
/** "ad" is an advertisement of Twitch, before a live stream or in the middle of it. */
export type Status = "opening" | "loading" | "ad" | "playing" | "paused" | "ended" | "blocked";

export interface Stream {
  id: number;
  kind: Kind;
  value: string;
  status: Status;
  /** It played already: an advertisement is then a break. */
  started?: boolean;
  /** Of a video, in seconds. */
  position: number;
  duration: number;
  /** What Twitch has for it, once it plays. */
  qualities?: QualityOffer[];
  /** Its page waits for a button of Twitch, that only a click can press. */
  asking?: boolean;
}

/** A live channel, as the launcher tells. */
export interface Live {
  login: string;
  name: string;
  title: string;
  game: string;
  viewers: number;
  thumbnail: string;
}

export interface Order {
  kind: Kind;
  value: string;
  beside: boolean;
  /** For a channel that plays: fills the screen, closes, or shows the panel of the streams.
      Without one, "rest" pauses all the streams until "wake". */
  do?: "full" | "together" | "close" | "manage" | "rest" | "wake";
}

export type Command = { do: "play" | "pause" | "retry" } | { do: "rest"; resting: boolean } | { do: "seek"; to: number } | { do: "sound"; muted: boolean; low: boolean } | { do: "quality"; quality: Quality };

export type BarAction = "pause" | "multi" | "lives" | "chat" | "tune" | "ads" | "quality" | "phone";
export type LiveAction = "watch" | "beside" | "front" | "close";
export type Arrow = "lives" | "next" | "chat" | "hide" | "options" | "before" | "after" | "close";
/** What a break for advertisements offers, and its end when the user went elsewhere. */
export type BreakAction = "switch" | "next" | "ads" | "stay" | "return";
/** The lines of the panel of the streams. */
export type MultiRow = "layouts" | "streams" | "close";
export const tuneSteps = ["place", "size", "text", "ground"] as const;
export type TuneStep = (typeof tuneSteps)[number];
export type Notice = { what: "coming" | "offline" | "blocked" | "ended" | "full" | "adOver"; name: string };

/** One of the pictures of the list: what plays, then who else is live. */
export interface Choice {
  login: string;
  live?: Live;
  stream?: Stream;
}

/** Also in cmd/tivilauncher-twitch/server.go. */
export const maxStreams = 4;
/** In the list of who is live: a trigger goes over as many. */
export const shownPictures = 4;
const barTime = 8_000;
const breakTime = 15_000;
const noticeTime = 6_000;
const welcomeTime = 6_000;
/** The buttons, at the bottom of the screen, as a part of its height. */
const barHeight = 0.22;
const seekStep = 30; // seconds
const seekPage = 120; // with a trigger
const seekRest = 700; // longer than a keyboard waits before repeating a key

export interface SessionOptions {
  settings: PlayerSettings;
  chat: boolean;
  tell: (id: number, command: Command) => void;
  save: (settings: PlayerSettings) => void;
  /** Reads again who is live. */
  refresh: () => void;
  /** Lets the user choose a channel among all of them, while what plays goes on in a corner. */
  add: () => void;
  /** Goes to the list of channels, while what plays goes on in a corner. */
  leave: () => void;
  close: () => void;
}

const busy = ({ status }: Stream): boolean => status === "opening" || status === "loading" || status === "ad";
const after = <T>(list: readonly T[], item: T): T => list[(list.indexOf(item) + 1) % list.length]!;
const within = (index: number, length: number): number => Math.max(0, Math.min(index, length - 1));

/** What plays and what the remote does. The page only draws it. */
export class Session {
  streams = $state.raw<Stream[]>([]);
  /** The one that is heard, and the largest. */
  main = $state(0);
  settings = $state.raw<PlayerSettings>()!;
  chatShown = $state(false);
  lives = $state.raw<Live[]>([]);
  /** Channels on the screen that are not followed: not offered once closed. */
  others = $state.raw<Live[]>([]);
  panel = $state<"" | "bar" | "lives" | "choice" | "tune" | "phone" | "break" | "over" | "multi">("");
  /** Of the buttons, of the pictures, and of what one of these offers. */
  focus = $state({ bar: 0, lives: 0, choice: 0, break: 0 });
  /** In the panel of the streams. The one after the last stream adds one. */
  multi = $state<{ row: MultiRow; layout: number; stream: number }>({ row: "streams", layout: 0, stream: 0 });
  tuning = $state<TuneStep>("place");
  notice = $state.raw<Notice>();
  /** The name of what has just started, and what the buttons do. */
  welcome = $state(false);
  screen = $state.raw({ width: 1920, height: 1080 });
  seeking = $state(false);
  /** A stream that takes the place of another once its advertisement is over. */
  private coming = $state.raw<{ id: number; replaces: number }>();
  /** Streams interrupted by an advertisement, and whether the user left them for another one meanwhile. */
  private breaks = new Map<number, boolean>();
  /** The launcher asked for one stream in full screen, or for all of them. What the user chose
      in the player comes back with another choice, or another stream: it is never saved as theirs. */
  private forced = $state<Layout>();
  /** The launcher shows something else: nothing plays meanwhile. */
  resting = false;
  /** The one that is back, while the panel offers to return to it. */
  private back = $state(0);
  private created = 0;
  private timers: Partial<Record<"bar" | "notice" | "welcome" | "seek", ReturnType<typeof setTimeout>>> = {};

  constructor(private readonly options: SessionOptions) {
    this.settings = options.settings;
    this.chatShown = options.chat;
  }

  get current(): Stream | undefined {
    return this.streams.find(({ id }) => id === this.main);
  }

  /** The chat takes a part of the screen, even while it connects. */
  private get beside(): boolean {
    return this.chatShown && this.settings.chat.mode === "beside" && this.current?.kind === "channel";
  }

  /** How the streams share the screen now. */
  get layout(): Layout {
    return this.forced ?? this.settings.layout;
  }

  get places(): Map<number, Place> {
    const { layout, settings: { corner } } = this;
    const clear = !this.current || busy(this.current);
    const starting = this.streams.filter(({ started }) => !started).map(({ id }) => id);
    return arrange(this.streams.map(({ id }) => id), this.main, { layout, corner, clear, beside: this.beside, screen: this.screen, starting });
  }

  /** Those that play behind the main one. */
  get behind(): Stream[] {
    const { places } = this;
    return this.streams.filter(({ id }) => places.get(id)?.behind);
  }

  /** Where the chat shows, if it does. It never covers an advertisement. */
  get chat(): Rect | undefined {
    if (!this.chatShown || this.current?.kind !== "channel") return undefined;
    const { mode, x, y, width, height } = this.settings.chat;
    if (mode === "beside") return { x: 1 - chatColumn, y: 0, width: chatColumn, height: 1 };
    const rect = { x, y, width, height };
    const places = this.places;
    const covers = this.streams.some((stream) => busy(stream) && !places.get(stream.id)!.behind && overlap(rect, places.get(stream.id)!));
    return covers ? undefined : rect;
  }

  /** Where the ring shows, which tells what the keys do. Above the buttons, when they show. */
  get ring(): Rect | undefined {
    const places = this.places;
    const main = places.get(this.main);
    if (!main) return undefined;
    const others = [...places].filter(([id, { behind }]) => id !== this.main && !behind).map(([, place]) => place);
    const height = this.panel === "bar" ? Math.min(main.height, 1 - barHeight - main.y) : main.height;
    return ringPlace({ ...main, height }, this.chat ? [...others, this.chat] : others);
  }

  /** What each arrow does. Left does the same as Up when there is one stream: it is not told. */
  get arrows(): Record<"up" | "right" | "down" | "left", Arrow | undefined> {
    if (this.panel === "bar") return { up: "lives", right: "after", down: "close", left: "before" };
    return { up: "lives", right: this.chatShown ? "hide" : "chat", down: "options", left: this.streams.length > 1 ? "next" : undefined };
  }

  get bar(): BarAction[] {
    const live = this.current?.kind === "channel";
    const actions: BarAction[] = [];
    if (this.current?.kind !== "clip") actions.push("pause");
    actions.push(live ? "multi" : "lives");
    if (live) actions.push("chat");
    if (live && this.chatShown && this.settings.chat.mode === "over") actions.push("tune");
    if (live) actions.push("ads");
    if (this.qualities.length > 2) actions.push("quality");
    if (live) actions.push("phone");
    return actions;
  }

  get qualities(): QualityOffer[] {
    return this.current?.qualities ?? [];
  }

  /** The one chosen, or what stands for it on this channel. */
  get quality(): QualityOffer | undefined {
    const { quality } = this.settings;
    const { qualities } = this;
    const lower = typeof quality === "number" ? qualities.find((offer) => parseInt(offer.name) <= quality) ?? qualities.at(-1) : undefined;
    return qualities.find((offer) => offer.quality === quality) ?? lower ?? qualities[0];
  }

  get breakActions(): BreakAction[] {
    if (this.panel === "over") return ["return", "stay"];
    // The one that plays already first: it shows at once.
    return this.streams.length > 1 ? ["next", "switch", "ads", "stay"] : ["switch", "ads", "stay"];
  }

  /** The one that Left goes to. */
  get following(): Stream | undefined {
    return this.streams.length > 1 ? after(this.streams, this.current!) : undefined;
  }

  /** The one whose advertisement is over. */
  get returned(): Stream | undefined {
    return this.streams.find(({ id }) => id === this.back);
  }

  /** The one that the panel of the streams is on, or nothing to add one. */
  get picked(): Stream | undefined {
    return this.streams[this.multi.stream];
  }

  get hasRoom(): boolean {
    return this.streams.length < maxStreams;
  }

  /** What is known of a live channel, followed or not. */
  infoOf(login: string): Live | undefined {
    const known = (live: Live) => live.login === login;
    return this.lives.find(known) ?? this.others.find(known);
  }

  get choices(): Choice[] {
    const playing = this.streams.filter(({ kind }) => kind === "channel");
    return [
      ...playing.map((stream) => ({ login: stream.value, live: this.infoOf(stream.value), stream })),
      ...this.lives.filter(({ login }) => !playing.some(({ value }) => value === login)).map((live) => ({ login: live.login, live })),
    ];
  }

  get chosen(): Choice | undefined {
    return this.choices[within(this.focus.lives, this.choices.length)];
  }

  get offers(): LiveAction[] {
    const choice = this.chosen;
    if (!choice) return [];
    if (!choice.stream) return this.streams.length < maxStreams && this.current?.kind === "channel" ? ["watch", "beside"] : ["watch"];
    const offers: LiveAction[] = [];
    if (choice.stream.id !== this.main) offers.push("front");
    if (this.streams.length > 1) offers.push("close");
    return offers;
  }

  nameOf(stream?: Pick<Stream, "kind" | "value">): string {
    if (stream?.kind !== "channel") return "Twitch";
    return this.infoOf(stream.value)?.name ?? stream.value;
  }

  /** What the launcher asks for, or the first thing to play. */
  obey({ kind, value, beside, do: what }: Order): void {
    if (what === "rest" || what === "wake") return this.rest(what === "rest");
    this.panel = "";
    const open = this.streams.find((stream) => stream.kind === kind && stream.value === value);
    if (open && what === "close") return this.remove(open.id);
    if (open && what === "manage") return this.manage(open.id);
    if (open && what === "full") this.forced = "full";
    // The layout of the user, unless it hides the others.
    if (open && what === "together") this.forced = this.settings.layout === "full" ? "grid" : undefined;
    if (open) {
      // One that is over would only show its last message.
      if (open.status === "ended" || open.status === "blocked") this.options.tell(open.id, { do: "retry" });
      return this.front(open.id);
    }
    if (what && what !== "full") return;
    const { current } = this;
    if (beside && kind === "channel" && current?.kind === "channel") {
      if (this.streams.length >= maxStreams) return this.say("full", "");
      this.forced = undefined; // it was asked for next to the others, not behind
      this.start(kind, value);
    } else if (kind === "channel" && current?.kind === "channel") {
      this.zap(value);
    } else {
      const id = this.start(kind, value);
      this.streams = this.streams.filter((stream) => stream.id === id);
      this.breaks.clear();
      this.main = id;
      this.coming = undefined;
    }
  }

  private rest(resting: boolean): void {
    this.resting = resting;
    for (const { id } of this.streams) this.options.tell(id, { do: "rest", resting });
  }

  /** News of a stream, from its own page. */
  report(id: number, news: Partial<Pick<Stream, "status" | "position" | "duration" | "qualities" | "asking">>): void {
    const before = this.streams.find((stream) => stream.id === id);
    if (!before) return;
    // The page moves the place of the video before the player does.
    const now = { ...before, ...news, ...(this.seeking && { position: before.position }) };
    now.started = before.started || now.status === "playing";
    this.streams = this.streams.map((stream) => (stream.id === id ? now : stream));
    if (now.status === before.status) return;
    if (now.status === "ad" && before.started) this.breaks.set(id, false);
    if (this.coming?.id === id) this.arrived(now);
    else if (now.status === "ended" && this.streams.length > 1) {
      this.say("ended", this.nameOf(now));
      this.remove(id);
    } else if (id === this.main) {
      if (now.status === "ad" && before.started) this.offerBreak();
      else if (this.panel === "break") this.panel = "";
      if (now.status === "playing" && busy(before) && !before.started) this.greet();
    }
    if (now.status === "playing") this.endBreak(now);
  }

  /** Says that the advertisement is over, and offers to go back to a stream that the user left for it. */
  private endBreak(stream: Stream): void {
    const left = this.breaks.get(stream.id);
    if (!this.breaks.delete(stream.id) || (stream.id !== this.main && !left)) return;
    if (stream.id === this.main || this.panel) return this.say("adOver", this.nameOf(stream));
    this.back = stream.id;
    this.focus.break = 0;
    this.open("over");
  }

  /** Never over what the user is doing. */
  private offerBreak(): void {
    if (this.panel) return;
    this.focus.break = 0;
    this.open("break");
  }

  private arrived(stream: Stream): void {
    if (busy(stream)) return;
    if (stream.status === "ended" || stream.status === "blocked") {
      this.say(stream.status === "ended" ? "offline" : "blocked", this.nameOf(stream));
      this.remove(stream.id);
    } else {
      this.front(stream.id);
    }
  }

  private start(kind: Kind, value: string): number {
    const id = ++this.created;
    this.streams = [...this.streams, { id, kind, value, status: "opening", position: 0, duration: 0 }];
    return id;
  }

  /**
   * Goes to another channel. What plays stays on the screen while the other one shows
   * its advertisement, in small and without a sound.
   */
  private zap(value: string): void {
    if (this.coming) this.remove(this.coming.id);
    const replaced = this.current!;
    const id = this.start("channel", value);
    // One more than the usual ones would leave them less room than Twitch asks for.
    if (replaced.status !== "playing" || this.streams.length > maxStreams) {
      this.main = id;
      return this.replace(replaced.id, id);
    }
    this.coming = { id, replaces: replaced.id };
    this.say("coming", this.nameOf({ kind: "channel", value }));
  }

  /** Gives the screen and the sound to a stream. */
  front(id: number): void {
    if (this.main !== id && this.breaks.has(this.main)) this.breaks.set(this.main, true);
    this.main = id;
    if (this.panel === "break" || this.panel === "over") this.panel = "";
    const { coming } = this;
    if (coming?.id === id) {
      this.coming = undefined;
      this.notice = undefined;
      this.replace(coming.replaces, id);
    }
    this.greet();
  }

  /** At the same place in the mosaic. */
  private replace(old: number, id: number): void {
    const stream = this.streams.find((stream) => stream.id === id)!;
    this.streams = this.streams.filter((one) => one !== stream).map((one) => (one.id === old ? stream : one));
  }

  private remove(id: number): void {
    // What was to take its place does so at once.
    if (this.coming?.replaces === id) this.main = this.coming.id;
    if (this.coming?.id === id || this.coming?.replaces === id) this.coming = undefined;
    this.breaks.delete(id);
    if (this.panel === "over" && this.back === id) this.panel = "";
    const index = this.streams.findIndex((stream) => stream.id === id);
    this.streams = this.streams.filter((stream) => stream.id !== id);
    this.multi.stream = within(this.multi.stream, Math.max(1, this.streams.length));
    if (this.streams.length < 2) {
      this.multi.row = "streams";
      this.forced = undefined;
    }
    if (this.main === id) this.main = this.streams[index % Math.max(1, this.streams.length)]?.id ?? 0;
    if (this.streams.length === 0) this.options.close();
  }

  private next(): void {
    this.front(after(this.streams.map(({ id }) => id), this.main));
  }

  private greet(): void {
    if (!this.current || this.current.kind === "clip" || busy(this.current)) return;
    this.welcome = true;
    this.later("welcome", welcomeTime, () => (this.welcome = false));
  }

  private say(what: Notice["what"], name: string): void {
    this.notice = { what, name };
    this.later("notice", noticeTime, () => (this.notice = undefined));
  }

  private later(timer: keyof typeof this.timers, time: number, then: () => void): void {
    clearTimeout(this.timers[timer]);
    this.timers[timer] = setTimeout(then, time);
  }

  private open(panel: typeof this.panel): void {
    this.panel = panel;
    this.welcome = false;
    clearTimeout(this.timers.bar);
    // With other streams to go to, a break is offered for as long as it lasts.
    const time = { bar: barTime, over: breakTime, break: this.streams.length > 1 ? 0 : breakTime }[panel as string];
    if (time) this.later("bar", time, () => (this.panel = ""));
    if (panel === "lives" || panel === "multi") this.options.refresh();
  }

  private change(settings: Partial<PlayerSettings>): void {
    this.settings = { ...this.settings, ...settings };
    this.options.save(this.settings);
  }

  /** The keys of the remote, of a keyboard and of a controller. False for the others. */
  press(key: string, repeat: boolean): boolean {
    const name = { Backspace: "Escape", " ": "Enter" }[key] ?? key;
    if (!["Escape", "Enter", "ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown"].includes(name)) return false;
    if (repeat && (name === "Escape" || name === "Enter")) return true;
    if (this.panel === "bar") this.pressBar(name, repeat);
    else if (this.panel === "lives") this.pressLives(name, repeat);
    else if (this.panel === "choice") this.pressChoice(name);
    else if (this.panel === "tune") this.pressTune(name);
    else if (this.panel === "break" || this.panel === "over") this.pressBreak(name, repeat);
    else if (this.panel === "multi") this.pressMulti(name, repeat);
    // There is nothing to choose: a phone reads the code, and it stays until then.
    else if (this.panel === "phone") this.panel = name === "Enter" || name === "Escape" ? "" : "phone";
    else this.pressVideo(name, repeat);
    return true;
  }

  /** The buttons of a controller: those of the remote, and the others. */
  button(key: string, repeat: boolean): boolean {
    const { panel, current } = this;
    const turn = { PreviousTab: -1, NextTab: 1 }[key];
    const page = { PageUp: -1, PageDown: 1 }[key];
    const sideways = (by: number) => (by < 0 ? "ArrowLeft" : "ArrowRight");
    if (key.startsWith("Scroll")) return this.press(key.replace("Scroll", "Arrow"), true);
    if (turn) {
      if (panel && panel !== "tune") return this.press(sideways(turn), repeat);
      const { length } = this.streams;
      if (!panel && !repeat && length > 1) this.front(this.streams[(this.streams.indexOf(current!) + turn + length) % length]!.id);
    } else if (page) {
      if (!panel && current?.kind === "video") this.seek(page * seekPage);
      else if (panel === "lives") for (let i = 0; i < shownPictures; i++) this.press(sideways(page), true);
    } else if (repeat) return true;
    else if (key === "Erase") {
      if ((!panel || panel === "bar") && current?.kind !== "clip") this.toggle();
    } else if (key === "Menu") {
      if (panel) this.panel = "";
      else if (current) {
        this.focus.bar = 0;
        this.open("bar");
      }
    } else return this.press(key, repeat);
    return true;
  }

  /** The mouse: puts the focus somewhere, for OK to act there. */
  point(index: number, row?: MultiRow): void {
    if (this.panel === "multi" && row) {
      this.multi.row = row;
      if (row === "layouts") this.multi.layout = index;
      if (row === "streams") this.multi.stream = index;
    } else if (this.panel === "bar") this.focus.bar = index;
    else if (this.panel === "lives") this.focus.lives = index;
    else if (this.panel === "choice") this.focus.choice = index;
    else if (this.panel === "break" || this.panel === "over") this.focus.break = index;
  }

  /**
   * The stream that a click is for, and where in it, all as parts from 0 to 1. Only when
   * its page asks for something: a click otherwise shows the buttons.
   */
  asked(x: number, y: number): { id: number; x: number; y: number } | undefined {
    if (this.panel) return undefined;
    const { places } = this;
    // From the top: the last one, and the main one below the others.
    const shown = this.streams.toSorted((a, b) => Number(a.id === this.main) - Number(b.id === this.main) || b.id - a.id);
    for (const { id, asking } of shown) {
      const place = places.get(id);
      if (!place || place.behind) continue;
      const inside = { id, x: (x - place.x) / place.width, y: (y - place.y) / place.height };
      if (Math.min(inside.x, inside.y) < 0 || Math.max(inside.x, inside.y) > 1) continue;
      return asking ? inside : undefined;
    }
    return undefined;
  }

  private pressVideo(key: string, repeat: boolean): void {
    const { current } = this;
    if (!current) return;
    const seeks = current.kind === "video" && (key === "ArrowLeft" || key === "ArrowRight");
    if (seeks) return this.seek(key === "ArrowLeft" ? -seekStep : seekStep);
    if (repeat) return;
    if (key === "Escape") {
      // Nothing goes on with a stream that is over.
      const goesOn = current.kind === "channel" && current.status !== "ended" && current.status !== "blocked";
      return goesOn ? this.options.leave() : this.options.close();
    }
    if (key === "Enter" && current.status === "blocked") return this.options.tell(current.id, { do: "retry" });
    if (key === "Enter" && current.status === "ended") return this.browse();
    // Pausing a video is common, pausing a live stream is not.
    if (key === "Enter" && (current.kind === "video" || current.status === "paused")) return this.toggle();
    if (key === "Enter" || key === "ArrowDown") {
      this.focus.bar = 0;
      this.open("bar");
    } else if (key === "ArrowUp" || (key === "ArrowLeft" && this.streams.length < 2)) this.browse();
    else if (key === "ArrowLeft") this.next();
    else if (current.kind === "channel") this.chatShown = !this.chatShown;
  }

  private add(): void {
    this.panel = "";
    if (this.streams.length >= maxStreams) this.say("full", "");
    else this.options.add();
  }

  /** The followed channels that are live. */
  browse(): void {
    // On the first one that does not play yet.
    const first = this.choices.findIndex(({ stream }) => !stream);
    this.focus.lives = Math.max(0, first);
    this.open("lives");
  }

  private pressBar(key: string, repeat: boolean): void {
    this.open("bar"); // for longer
    const { bar } = this;
    if (key === "ArrowLeft" || key === "ArrowRight") {
      // From one end to the other, unless the key is held.
      const to = within(this.focus.bar, bar.length) + (key === "ArrowLeft" ? -1 : 1);
      this.focus.bar = repeat ? within(to, bar.length) : (to + bar.length) % bar.length;
    } else if (repeat) return;
    else if (key === "ArrowUp") this.browse();
    else if (key !== "Enter") this.panel = "";
    else {
      const action = bar[within(this.focus.bar, bar.length)]!;
      this.act(action);
      // Buttons come and go: the focus stays on the one just used.
      const at = this.bar.indexOf(action);
      this.focus.bar = at >= 0 ? at : within(this.focus.bar, this.bar.length);
    }
  }

  private pressBreak(key: string, repeat: boolean): void {
    if (this.panel === "break" || this.panel === "over") this.open(this.panel); // for longer
    const { breakActions } = this;
    if (key === "ArrowLeft" || key === "ArrowRight") {
      this.focus.break = within(this.focus.break + (key === "ArrowLeft" ? -1 : 1), breakActions.length);
    } else if (repeat) return;
    else if (key === "ArrowUp") this.browse();
    else if (key !== "Enter") this.panel = "";
    else {
      const action = breakActions[within(this.focus.break, breakActions.length)];
      if (action === "ads") return this.act("ads");
      this.panel = "";
      // The advertisement goes on in the corner, while the launcher shows the channels.
      if (action === "switch") this.options.add();
      else if (action === "next") this.next();
      else if (action === "return") this.front(this.back);
    }
  }

  /** The panel of the streams, on one of them, or else on one to go to. */
  private manage(id?: number): void {
    const others = this.streams.findIndex((stream) => stream.id !== this.main);
    const stream = id === undefined ? others : this.streams.findIndex((one) => one.id === id);
    this.multi = { row: "streams", layout: layouts.indexOf(this.layout), stream: stream < 0 ? this.streams.length : stream };
    this.open("multi");
  }

  private pressMulti(key: string, repeat: boolean): void {
    const { multi, picked } = this;
    const several = this.streams.length > 1;
    if (key === "ArrowLeft" || key === "ArrowRight") {
      const step = key === "ArrowLeft" ? -1 : 1;
      if (multi.row === "layouts") multi.layout = within(multi.layout + step, layouts.length);
      else if (multi.row === "streams") multi.stream = within(multi.stream + step, this.streams.length + (this.hasRoom ? 1 : 0));
    } else if (repeat) return;
    else if (key === "Escape") this.panel = "";
    else if (key === "ArrowUp") {
      if (multi.row === "close") multi.row = "streams";
      else if (several) multi.row = "layouts";
    } else if (key === "ArrowDown") {
      if (multi.row === "layouts") multi.row = "streams";
      else if (picked && several) multi.row = "close";
    } else if (multi.row === "layouts") this.lay(layouts[multi.layout]!);
    else if (multi.row === "close" && picked) {
      multi.row = "streams";
      this.remove(picked.id);
    } else if (picked) {
      this.panel = "";
      if (picked.id !== this.main) this.front(picked.id);
    } else this.add();
  }

  /** OK again on the small pictures moves them to the next corner. */
  private lay(layout: Layout): void {
    const again = this.layout === layout;
    this.forced = undefined;
    if (layout === "corner" && again) this.change({ corner: after(corners, this.settings.corner) });
    else this.change({ layout });
  }

  private act(action: BarAction): void {
    const { chat, ads } = this.settings;
    switch (action) {
      case "pause":
        return this.toggle();
      case "multi":
        return this.manage();
      case "lives":
        return this.browse();
      case "ads":
        return this.change({ ads: after(adSounds, ads) });
      case "quality": {
        const next = this.quality && after(this.qualities, this.quality);
        return next && this.change({ quality: next.quality });
      }
      case "chat":
        // Hidden, over the video, next to it.
        if (this.chatShown && chat.mode === "beside") this.chatShown = false;
        else {
          this.change({ chat: { ...chat, mode: this.chatShown ? "beside" : "over" } });
          this.chatShown = true;
        }
        return;
      case "tune":
        this.tuning = "place";
        return this.open("tune");
      case "phone":
        return this.open("phone");
    }
  }

  private pressLives(key: string, repeat: boolean): void {
    if (key === "ArrowLeft" || key === "ArrowRight") {
      this.focus.lives = within(this.focus.lives + (key === "ArrowLeft" ? -1 : 1), this.choices.length);
    } else if (repeat) return; // holding Up from the video stops here
    else if (key === "ArrowUp") {
      // Whatever plays: the launcher says whether the choice joins it or replaces it.
      this.panel = "";
      this.options.add();
    } else if (key !== "Enter") this.panel = "";
    else if (this.offers.length > 0) {
      this.focus.choice = 0;
      this.open("choice");
    }
  }

  private pressChoice(key: string): void {
    const { offers, chosen } = this;
    if (key === "ArrowLeft" || key === "ArrowRight") this.focus.choice = within(this.focus.choice + (key === "ArrowLeft" ? -1 : 1), offers.length);
    else if (key === "Escape" || key === "ArrowUp") this.open("lives");
    else if (key === "Enter" && chosen) {
      const offer = offers[within(this.focus.choice, offers.length)];
      this.panel = "";
      if (offer === "front") this.front(chosen.stream!.id);
      else if (offer === "close") this.remove(chosen.stream!.id);
      else if (offer) this.obey({ kind: "channel", value: chosen.login, beside: offer === "beside" });
    }
  }

  private pressTune(key: string): void {
    if (key === "Escape") return void (this.panel = "");
    if (key === "Enter") {
      if (this.tuning === tuneSteps.at(-1)) this.panel = "";
      else this.tuning = after(tuneSteps, this.tuning);
      return;
    }
    const { chat } = this.settings;
    const x = key === "ArrowLeft" ? -1 : key === "ArrowRight" ? 1 : 0;
    const y = key === "ArrowUp" ? -1 : key === "ArrowDown" ? 1 : 0;
    const more = x || -y; // up is more
    const next = {
      place: { x: chat.x + x * 0.02, y: chat.y + y * 0.03 },
      size: { width: chat.width + x * 0.02, height: chat.height + y * 0.04 },
      text: { text: chat.text + more * 2 },
      ground: { ground: chat.ground + more * 0.1 },
    }[this.tuning];
    this.change({ chat: fitChat({ ...chat, ...next }) });
  }

  private toggle(): void {
    const { current } = this;
    if (!current) return;
    this.settle();
    if (current.status === "playing") this.options.tell(current.id, { do: "pause" });
    else if (current.status === "paused") this.options.tell(current.id, { do: "play" });
  }

  /** The steps add up, and the video moves once the key rests. */
  private seek(seconds: number): void {
    const { current } = this;
    if (!current || current.duration <= 0 || (current.status !== "playing" && current.status !== "paused")) return;
    const position = Math.min(Math.max(current.position + seconds, 0), current.duration);
    this.streams = this.streams.map((stream) => (stream.id === current.id ? { ...stream, position } : stream));
    this.seeking = true;
    this.later("seek", seekRest, () => this.settle());
  }

  private settle(): void {
    clearTimeout(this.timers.seek);
    if (!this.seeking) return;
    this.seeking = false;
    if (this.current) this.options.tell(this.current.id, { do: "seek", to: this.current.position });
  }
}
