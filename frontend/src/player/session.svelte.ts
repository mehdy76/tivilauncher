import { arrange, chatColumn, overlap, ringPlace, type Rect } from "./geometry";
import type { Quality, QualityOffer } from "./quality";
import { adSounds, corners, fitChat, layouts, type PlayerSettings } from "./settings";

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
}

export type Command = { do: "play" | "pause" | "retry" } | { do: "seek"; to: number } | { do: "sound"; muted: boolean; low: boolean } | { do: "quality"; quality: Quality };

export type BarAction = "pause" | "add" | "lives" | "next" | "layout" | "corner" | "chat" | "tune" | "ads" | "quality" | "phone" | "close";
export type LiveAction = "watch" | "beside" | "front" | "close";
export type Arrow = "lives" | "next" | "chat" | "hide" | "options";
/** What a break for advertisements offers. */
export type BreakAction = "switch" | "next" | "ads" | "stay";
export const tuneSteps = ["place", "size", "text", "ground"] as const;
export type TuneStep = (typeof tuneSteps)[number];
export type Notice = { what: "coming" | "offline" | "blocked" | "ended" | "full"; name: string };

/** One of the pictures of the list: what plays, then who else is live. */
export interface Choice {
  login: string;
  live?: Live;
  stream?: Stream;
}

/** Also in cmd/tivilauncher-twitch/server.go. */
export const maxStreams = 4;
const barTime = 8_000;
const breakTime = 15_000;
const noticeTime = 6_000;
const welcomeTime = 6_000;
const seekStep = 30; // seconds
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
  panel = $state<"" | "bar" | "lives" | "choice" | "tune" | "phone" | "break">("");
  /** Of the buttons, of the pictures, and of what one of these offers. */
  focus = $state({ bar: 0, lives: 0, choice: 0, break: 0 });
  tuning = $state<TuneStep>("place");
  notice = $state.raw<Notice>();
  /** The name of what has just started, and what the buttons do. */
  welcome = $state(false);
  screen = $state.raw({ width: 1920, height: 1080 });
  seeking = $state(false);
  /** A stream that takes the place of another once its advertisement is over. */
  private coming = $state.raw<{ id: number; replaces: number }>();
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

  get places(): Map<number, Rect> {
    const { layout, corner } = this.settings;
    const clear = !this.current || busy(this.current);
    return arrange(this.streams.map(({ id }) => id), this.main, { layout, corner, clear, beside: this.beside, screen: this.screen });
  }

  /** Where the chat shows, if it does. It never covers an advertisement. */
  get chat(): Rect | undefined {
    if (!this.chatShown || this.current?.kind !== "channel") return undefined;
    const { mode, x, y, width, height } = this.settings.chat;
    if (mode === "beside") return { x: 1 - chatColumn, y: 0, width: chatColumn, height: 1 };
    const rect = { x, y, width, height };
    const places = this.places;
    const covers = this.streams.some((stream) => busy(stream) && overlap(rect, places.get(stream.id)!));
    return covers ? undefined : rect;
  }

  /** Where the ring shows, which tells what the keys do. */
  get ring(): Rect | undefined {
    const places = this.places;
    const main = places.get(this.main);
    if (!main) return undefined;
    const others = [...places].filter(([id]) => id !== this.main).map(([, place]) => place);
    return ringPlace(main, this.chat ? [...others, this.chat] : others);
  }

  /** What each arrow does. Left does the same as Up when there is one stream: it is not told. */
  get arrows(): Record<"up" | "right" | "down" | "left", Arrow | undefined> {
    return { up: "lives", right: this.chatShown ? "hide" : "chat", down: "options", left: this.streams.length > 1 ? "next" : undefined };
  }

  get bar(): BarAction[] {
    const several = this.streams.length > 1;
    const live = this.current?.kind === "channel";
    const actions: BarAction[] = [];
    if (this.current?.kind !== "clip") actions.push("pause");
    actions.push(live ? "add" : "lives");
    if (several) actions.push("next", "layout");
    if (several && this.settings.layout === "corner") actions.push("corner");
    if (live) actions.push("chat");
    if (live && this.chatShown && this.settings.chat.mode === "over") actions.push("tune");
    if (live) actions.push("ads");
    if (this.qualities.length > 2) actions.push("quality");
    if (live) actions.push("phone");
    if (several) actions.push("close");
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
    return this.streams.length > 1 ? ["switch", "next", "ads", "stay"] : ["switch", "ads", "stay"];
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
  obey({ kind, value, beside }: Order): void {
    this.panel = "";
    const open = this.streams.find((stream) => stream.kind === kind && stream.value === value);
    if (open) return this.front(open.id);
    const { current } = this;
    if (beside && kind === "channel" && current?.kind === "channel") {
      if (this.streams.length >= maxStreams) return this.say("full", "");
      this.start(kind, value);
    } else if (kind === "channel" && current?.kind === "channel") {
      this.zap(value);
    } else {
      const id = this.start(kind, value);
      this.streams = this.streams.filter((stream) => stream.id === id);
      this.main = id;
      this.coming = undefined;
    }
  }

  /** News of a stream, from its own page. */
  report(id: number, news: Partial<Pick<Stream, "status" | "position" | "duration" | "qualities">>): void {
    const before = this.streams.find((stream) => stream.id === id);
    if (!before) return;
    // The page moves the place of the video before the player does.
    const now = { ...before, ...news, ...(this.seeking && { position: before.position }) };
    now.started = before.started || now.status === "playing";
    this.streams = this.streams.map((stream) => (stream.id === id ? now : stream));
    if (now.status === before.status) return;
    if (this.coming?.id === id) this.arrived(now);
    else if (now.status === "ended" && this.streams.length > 1) {
      this.say("ended", this.nameOf(now));
      this.remove(id);
    } else if (id === this.main) {
      if (now.status === "ad" && before.started) this.offerBreak();
      else if (this.panel === "break") this.panel = "";
      if (now.status === "playing" && busy(before) && !before.started) this.greet();
    }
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
    this.main = id;
    if (this.panel === "break") this.panel = "";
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
    const index = this.streams.findIndex((stream) => stream.id === id);
    this.streams = this.streams.filter((stream) => stream.id !== id);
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
    if (panel === "bar" || panel === "break") this.later("bar", panel === "bar" ? barTime : breakTime, () => (this.panel = ""));
    if (panel === "lives") this.options.refresh();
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
    else if (this.panel === "break") this.pressBreak(name, repeat);
    // There is nothing to choose: a phone reads the code, and it stays until then.
    else if (this.panel === "phone") this.panel = name === "Enter" || name === "Escape" ? "" : "phone";
    else this.pressVideo(name, repeat);
    return true;
  }

  /** The mouse: puts the focus somewhere, for OK to act there. */
  point(index: number): void {
    if (this.panel === "bar") this.focus.bar = index;
    else if (this.panel === "lives") this.focus.lives = index;
    else if (this.panel === "choice") this.focus.choice = index;
    else if (this.panel === "break") this.focus.break = index;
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
    this.open("break"); // for longer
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
    }
  }

  private act(action: BarAction): void {
    const { layout, corner, chat, ads } = this.settings;
    switch (action) {
      case "pause":
        return this.toggle();
      case "add":
        return this.add();
      case "lives":
        return this.browse();
      case "next":
        this.next();
        this.welcome = false; // the bar says it
        return;
      case "layout":
        return this.change({ layout: after(layouts, layout) });
      case "corner":
        return this.change({ corner: after(corners, corner) });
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
      case "close":
        this.remove(this.main);
        if (this.streams.length < 2) this.panel = "";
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
