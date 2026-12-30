import { pageWidth } from "../../scale.svelte";
import { untrack } from "svelte";
import type { Direction } from "../../layouts";
import { moveInGrid, moveInRow } from "../../layouts/grid";
import { Entry, type Press } from "../entry.svelte";
import { firstKey } from "../keyboard";
import type { Category, Channel, Clip, FollowedChannel, FoundChannel, LiveStream, TwitchApi, Video } from "./api";
import { Feed } from "./feed.svelte";

export const tabs = ["following", "live", "categories", "channels", "search"] as const;
export type Tab = (typeof tabs)[number];

/** As many as fit: 3 at the usual size. */
export const streamColumns = (): number => Math.floor((pageWidth() - 172) / 520);
/** Of pictures that are not as wide: categories and channels. */
export const smallColumns = (): number => Math.floor((pageWidth() - 172) / 270);
/** How far before the end the next page is asked for. */
const aheadInGrid = 18;
const aheadInRow = 6;
/** Who is live changes: a tab seen again after that starts over. */
const staleAfter = 5 * 60 * 1000;
export const maxMessage = 500;

/** What a tile already tells of a channel, to open its page at once. */
export interface KnownChannel {
  /** Empty when not known yet. */
  id: string;
  login: string;
  name: string;
  avatar: string;
  title: string;
  game: string;
  gameId: string;
  live: boolean;
  /** Undefined when not known. */
  viewers?: number;
  started: number;
  mature: boolean;
  followed?: boolean;
}

export type ChannelAction = "watch" | "beside" | "chat" | "category" | "retry";

let created = 0;

export class CategoryPage {
  readonly kind = "category";
  readonly id = ++created;
  readonly streams: Feed<LiveStream>;

  constructor(api: TwitchApi, readonly category: { id: string; name: string }) {
    this.streams = new Feed(({ login }) => login, (cursor) => api.streams(category.id, cursor));
  }
}

export class ResultsPage {
  readonly kind = "results";
  readonly id = ++created;
  readonly channels = new Feed<FoundChannel>(({ login }) => login);
  readonly categories = new Feed<Category>(({ id }) => id);
  status = $state<"loading" | "failed" | "done">("loading");
  private wanted = $state(0);

  constructor(private readonly api: TwitchApi, readonly text: string) {
    void this.load();
  }

  /** An empty row cannot have the focus. */
  get row(): number {
    return this.rows[this.wanted]!.items.length > 0 ? this.wanted : 1 - this.wanted;
  }

  set row(row: number) {
    if (this.rows[row]?.items.length) this.wanted = row;
  }

  get rows() {
    return [this.channels, this.categories] as const;
  }

  get empty(): boolean {
    return this.rows.every(({ items }) => items.length === 0);
  }

  async load(): Promise<void> {
    this.status = "loading";
    try {
      const { channels, categories } = await this.api.search(this.text);
      this.channels.replace(channels ?? [], false);
      this.categories.replace(categories ?? [], false);
      this.status = "done";
    } catch {
      this.status = "failed";
    }
  }
}

export class ChannelPage {
  readonly kind = "channel";
  readonly id = ++created;
  readonly videos: Feed<Video>;
  readonly clips: Feed<Clip>;
  details = $state.raw<Channel>();
  failed = $state(false);
  private wanted = $state(0);
  private action = $state<ChannelAction>();

  constructor(private readonly api: TwitchApi, readonly known: KnownChannel, private readonly playing = () => false, private readonly adding = () => false) {
    this.videos = new Feed(({ id }) => id, (cursor) => api.videos(this.channelId, cursor));
    this.clips = new Feed(({ id }) => id, (cursor) => api.clips(this.channelId, cursor));
  }

  get channelId(): string {
    return this.known.id || this.details?.id || "";
  }

  /** The lists of Twitch disagree for a while: "watch" must not leave from under the focus. */
  get live(): boolean {
    return this.known.live || Boolean(this.details?.live);
  }

  get category(): { id: string; name: string } | undefined {
    const { gameId, game } = this.details?.gameId ? this.details : this.known;
    return gameId ? { id: gameId, name: game } : undefined;
  }

  get incomplete(): boolean {
    return this.failed || this.rows.some(({ status }) => status === "failed");
  }

  get actions(): ChannelAction[] {
    const actions: ChannelAction[] = [];
    if (this.live) actions.push("watch");
    if (this.live && this.playing()) actions.push("beside");
    if (this.adding()) actions.reverse();
    if (this.channelId) actions.push("chat");
    if (this.category) actions.push("category");
    if (this.incomplete) actions.push("retry");
    return actions;
  }

  /** Until it is moved, the focus is on the first action, whatever it becomes. */
  get actionIndex(): number {
    return Math.max(0, this.action ? this.actions.indexOf(this.action) : 0);
  }

  get rows() {
    return [this.videos, this.clips] as const;
  }

  /** 0 for the actions, then the rows. */
  get row(): number {
    return this.wanted;
  }

  set row(row: number) {
    if (row === 0 || this.rows[row - 1]?.items.length) this.wanted = row;
  }

  goToAction(index: number): void {
    this.action = this.actions[index] ?? this.action;
  }

  async load(): Promise<void> {
    this.failed = false;
    try {
      this.details = await this.api.channel(this.known.login);
    } catch {
      this.failed = true;
    }
  }
}

export class SearchPage {
  readonly kind = "search";
  readonly id = ++created;
  short = $state(false);
  entry!: Entry;
}

export class ChatPage {
  readonly kind = "chat";
  readonly id = ++created;
  /** Else a ChatRefusal, that this version may not know. */
  state = $state<"" | "empty" | "sending" | "sent" | "failed" | "sign-in" | (string & {})>("");
  entry!: Entry;

  constructor(readonly channelId: string, readonly name: string) {}
}

export type TwitchPage = CategoryPage | ResultsPage | ChannelPage | SearchPage | ChatPage;

export interface TwitchOptions {
  api: TwitchApi;
  /** Whether a live channel shows already, for another one to go beside. */
  playing?: () => boolean;
  /** Whether a channel is being chosen for the player, to go next to what plays. */
  adding?: () => boolean;
  /** While adding: nothing can go next to what plays, so it is replaced. */
  replacing?: () => boolean;
  /** While adding: Back closes what plays, rather than going back to it. */
  leaving?: () => boolean;
  /** The channels that the player shows. */
  shown?: () => string[];
  /** Name of the arrangement of the letters. */
  keyboard: () => string;
  /** Listens to the user, when there is a microphone. */
  dictate?: (write: (text: string) => void) => void;
  /** Leaves the screen. */
  home: () => void;
  /** Up, from the tabs: what is above the screen. */
  above?: (event: Press) => void;
  /** Signs in again, to be allowed to chat. */
  signIn: () => void;
}

/** Everything that the Twitch screens remember, and what each button does there. */
export class TwitchPages {
  tab = $state<Tab>("following");
  /** Over the tabs, the last one being shown. */
  stack = $state.raw<TwitchPage[]>([]);
  /** The last change was a way back. */
  returning = $state(false);
  playFailed = $state(false);
  readonly following = new Feed<LiveStream>(({ login }) => login);
  live = $state.raw(this.liveFeed());
  categories = $state.raw(this.categoryFeed());
  channels = $state.raw(this.channelFeed());
  /** Wants the focus in the list, which it gets as soon as there is something there. */
  private inside = $state(true);

  constructor(private readonly options: TwitchOptions) {}

  get adding(): boolean {
    return this.options.adding?.() ?? false;
  }

  get replacing(): boolean {
    return this.adding && (this.options.replacing?.() ?? false);
  }

  get leaving(): boolean {
    return this.adding && (this.options.leaving?.() ?? false);
  }

  get page(): TwitchPage | undefined {
    return this.stack.at(-1);
  }

  /** The line being typed, for a real keyboard to write in. */
  get entry(): Entry | undefined {
    const page = this.page;
    if (page?.kind === "chat") return page.state === "sign-in" ? undefined : page.entry;
    return page?.kind === "search" ? page.entry : undefined;
  }

  /** The list of the tab. Searching has none. */
  get feed(): Feed<LiveStream> | Feed<Category> | Feed<FollowedChannel> | undefined {
    return this.tab === "search" ? undefined : this[this.tab];
  }

  /** Whether the focus is on the tabs, rather than under them. */
  get onTabs(): boolean {
    return !this.inside || !this.feed?.items.length;
  }

  /** The live channel that has the focus in a list: OK plays it, OK held opens its page. */
  get stream(): KnownChannel | undefined {
    const page = this.page;
    if (page) return page.kind === "category" ? knownStream(page.streams.current) : undefined;
    if (this.onTabs) return undefined;
    if (this.tab === "live") return knownStream(this.live.current);
    return this.tab === "following" ? knownStream(this.following.current, true) : undefined;
  }

  /** The player shows that channel already: OK brings it to the front. */
  get onPlaying(): boolean {
    const { stream } = this;
    return stream !== undefined && (this.options.shown?.() ?? []).includes(stream.login);
  }

  /** OK held. */
  hold(): void {
    this.playFailed = false;
    this.openChannel(this.stream);
  }

  /** The screen opens, or the account changed. The list of follow() stays. */
  reset(): void {
    untrack(() => {
      this.following.go(0);
      this.live = this.liveFeed();
      this.categories = this.categoryFeed();
      this.channels = this.channelFeed();
      this.tab = "following";
      this.inside = true;
      this.stack = [];
      this.returning = false;
      this.playFailed = false;
    });
  }

  /** The followed channels that are live now, as often as they change. */
  follow(items: LiveStream[] | null): void {
    untrack(() => this.following.replace(items ?? [], this.inside));
  }

  /** Opens the results at once, for a search that was spoken. */
  search(text: string): void {
    untrack(() => {
      this.tab = "search";
      this.inside = false;
      this.stack = [];
      this.playFailed = false;
      this.find(text.trim());
    });
  }

  press(event: Press, direction?: Direction): void {
    // Holding Back must not leave everything.
    if (event.key === "Escape" && event.repeat) return;
    this.playFailed = false;
    const entry = this.entry;
    if (entry) return entry.press(event, direction);
    if (event.key === "Escape") return this.back();
    if (!direction && event.repeat) return;
    const page = this.page;
    if (!page) this.pressTabs(event, direction);
    else if (page.kind === "category") this.pressCategory(page, direction);
    else if (page.kind === "results") this.pressResults(page, direction);
    else if (page.kind === "channel") this.pressChannel(page, direction);
    // Only the invitation to sign in again is left.
    else if (!direction) this.options.signIn();
    if (direction === "down" || direction === "right") this.fill(!event.repeat);
    else this.fill();
  }

  /** LB and RB, on the tabs only. The focus goes into the list as soon as there is one. */
  turn(by: -1 | 1): void {
    const tab = tabs[tabs.indexOf(this.tab) + by];
    if (this.page || !tab) return;
    this.playFailed = false;
    this.select(tab);
    this.inside = true;
    this.fill();
  }

  /** Puts the focus on what the mouse points at. The tabs are the row -1. */
  point(index: number, row: number): void {
    const page = this.page;
    if (this.entry) this.entry.place = { row, column: index };
    else if (!page && row < 0) this.select(tabs[index] ?? this.tab);
    else if (!page) {
      this.inside = true;
      this.feed?.go(index);
    } else if (page.kind === "category") page.streams.go(index);
    else if (page.kind === "results") {
      page.row = row;
      page.rows[row]?.go(index);
    } else if (page.kind === "channel") {
      page.row = row;
      if (row === 0) page.goToAction(index);
      else page.rows[row - 1]?.go(index);
    }
    this.fill();
  }

  private back(): void {
    const page = this.page;
    if (page?.kind === "chat" && page.state === "sign-in") page.state = ""; // the message is still there
    else if (page) this.pop();
    else this.options.home();
  }

  private pop(): void {
    this.returning = true;
    this.stack = this.stack.slice(0, -1);
    this.fill();
  }

  private push(page: TwitchPage): void {
    this.returning = false;
    this.stack = [...this.stack, page];
    this.fill();
  }

  private select(tab: Tab): void {
    this.inside = false;
    if (tab === this.tab) return;
    this.returning = tabs.indexOf(tab) < tabs.indexOf(this.tab);
    this.tab = tab;
    const old = (feed: { asked: number }) => feed.asked > 0 && Date.now() - feed.asked > staleAfter;
    if (tab === "live" && old(this.live)) this.live = this.liveFeed();
    if (tab === "categories" && old(this.categories)) this.categories = this.categoryFeed();
    if (tab === "channels" && old(this.channels)) this.channels = this.channelFeed();
  }

  private pressTabs(event: Press, direction?: Direction): void {
    const feed = this.feed;
    if (this.onTabs) {
      if (direction === "left" || direction === "right") {
        this.select(tabs[moveInRow(tabs.indexOf(this.tab), tabs.length, direction)]!);
      } else if (direction === "up") {
        this.inside = false;
        this.options.above?.(event);
      } else if (!feed) {
        this.type("");
      } else {
        this.inside = true;
        if (!direction && feed.status === "failed") this.load(feed);
      }
      return;
    }
    if (!feed) return;
    const columns = this.tab === "following" || this.tab === "live" ? streamColumns() : smallColumns();
    if (direction === "up" && feed.index < columns) this.inside = false;
    else if (direction) feed.go(moveInGrid(feed.index, feed.items.length, columns, direction));
    else if (this.tab === "categories") this.openCategory(this.categories.current);
    else if (this.tab === "channels") this.openChannel(knownFollowed(this.channels.current));
    else this.choose(this.stream);
  }

  private pressCategory({ streams }: CategoryPage, direction?: Direction): void {
    if (streams.items.length === 0) {
      if (!direction && streams.status === "failed") this.load(streams);
    } else if (direction) {
      streams.go(moveInGrid(streams.index, streams.items.length, streamColumns(), direction));
    } else {
      this.choose(this.stream);
    }
  }

  private pressResults(page: ResultsPage, direction?: Direction): void {
    if (page.empty) {
      if (direction || page.status === "loading") return;
      if (page.status === "failed") return void page.load();
      // To correct what was typed, or heard.
      this.stack = this.stack.slice(0, -1);
      if (this.page?.kind !== "search") this.type(page.text);
      else this.returning = true;
    } else if (direction === "up" || direction === "down") {
      page.row = direction === "up" ? 0 : 1;
    } else if (direction) {
      const row = page.rows[page.row]!;
      row.go(moveInRow(row.index, row.items.length, direction));
    } else if (page.row === 1) {
      this.openCategory(page.categories.current);
    } else {
      this.openChannel(knownFound(page.channels.current));
    }
  }

  private pressChannel(page: ChannelPage, direction?: Direction): void {
    if (direction === "up" || direction === "down") {
      const by = direction === "up" ? -1 : 1;
      const from = page.row;
      page.row = from + by;
      if (page.row === from) page.row = from + 2 * by; // over an empty row
      return;
    }
    if (page.row === 0) {
      if (direction) page.goToAction(moveInRow(page.actionIndex, page.actions.length, direction));
      else this.act(page, page.actions[page.actionIndex]);
      return;
    }
    const row = page.rows[page.row - 1]!;
    if (direction) row.go(moveInRow(row.index, row.items.length, direction));
    else if (row.current) this.play(page.row === 1 ? "video" : "clip", row.current.id);
  }

  private act(page: ChannelPage, action?: ChannelAction): void {
    if (action === "watch") this.watch(page.known);
    else if (action === "beside") this.beside(page.known);
    else if (action === "chat") this.write(page);
    else if (action === "category") this.openCategory(page.category);
    else if (action === "retry") {
      if (page.failed) void page.load().then(() => this.fill());
      for (const row of page.rows) if (row.status === "failed") this.load(row);
    }
  }

  private choose(channel?: { login: string }): void {
    if (this.adding && !this.replacing) this.beside(channel);
    else this.watch(channel);
  }

  private beside(channel?: { login: string }): void {
    if (channel) this.options.api.playBeside(channel.login).catch(() => (this.playFailed = true));
  }

  private watch(channel?: { login: string }): void {
    if (channel) this.play("channel", channel.login);
  }

  private play(kind: "channel" | "video" | "clip", id: string): void {
    this.options.api.play(kind, id).catch(() => (this.playFailed = true));
  }

  private openCategory(category?: { id: string; name: string }): void {
    if (category) this.push(new CategoryPage(this.options.api, category));
  }

  private openChannel(known?: KnownChannel): void {
    if (!known) return;
    const { api, playing } = this.options;
    const page = new ChannelPage(api, known, () => (!this.replacing || this.leaving) && (playing?.() ?? false), () => this.adding && !this.leaving);
    // The videos may have to wait for the identifier that this gives.
    void page.load().then(() => this.fill());
    this.push(page);
  }

  private find(text: string): void {
    if ([...text].length < 2) this.type(text);
    else this.push(new ResultsPage(this.options.api, text));
  }

  private type(value: string): void {
    const page = new SearchPage();
    page.entry = this.line(value, 100, {
      changing: () => {
        page.short = false;
        return true;
      },
      submit: (text) => {
        if ([...text].length < 2) page.short = true;
        else this.find(text);
      },
    });
    this.push(page);
  }

  private write({ channelId, known }: ChannelPage): void {
    const page = new ChatPage(channelId, known.name);
    page.entry = this.line("", maxMessage, {
      changing: () => {
        if (page.state === "sending") return false;
        page.state = "";
        return true;
      },
      submit: (text) => {
        if (page.state === "sending") return;
        if (!text) return void (page.state = "empty");
        page.state = "sending";
        this.options.api.say(channelId, text).then(
          (refusal) => {
            page.state = refusal || "sent";
            if (refusal) return;
            page.entry.value = "";
            page.entry.place = firstKey();
          },
          () => (page.state = "failed"),
        );
      },
    });
    this.push(page);
  }

  private line(value: string, maxLength: number, does: { changing: () => boolean; submit: (text: string) => void }): Entry {
    const { dictate, keyboard } = this.options;
    const entry: Entry = new Entry({
      use: "text",
      keyboard: keyboard(),
      value,
      maxLength,
      cancel: () => this.pop(),
      // The screen may be left before the end of the sentence.
      dictate: dictate && (() => dictate((text) => this.entry === entry && entry.write(text))),
      ...does,
    });
    return entry;
  }

  /** Asks for what the focus is about to reach, in what is shown and nowhere else. */
  private fill(again = false): void {
    const page = this.page;
    if (!page) {
      if (this.feed) this.reach(this.feed, aheadInGrid, again);
    } else if (page.kind === "category") {
      this.reach(page.streams, aheadInGrid, again);
    } else if (page.kind === "channel" && page.channelId) {
      page.rows.forEach((row, i) => this.reach(row, aheadInRow, again && page.row === i + 1));
    }
  }

  private reach(feed: Pick<Feed<unknown>, "status" | "index" | "items" | "more">, ahead: number, again: boolean): void {
    if (feed.index + ahead < feed.items.length) return;
    // A failure waits for the user, at the end of the list or with OK.
    if (feed.status === "idle" || (again && feed.status === "failed" && feed.items.length > 0)) this.load(feed);
  }

  private load(feed: { more(): Promise<void> }): void {
    void feed.more().then(() => this.fill());
  }

  private liveFeed() {
    return new Feed<LiveStream>(({ login }) => login, (cursor) => this.options.api.streams("", cursor));
  }

  private categoryFeed() {
    return new Feed<Category>(({ id }) => id, (cursor) => this.options.api.categories(cursor));
  }

  private channelFeed() {
    return new Feed<FollowedChannel>(({ login }) => login, (cursor) => this.options.api.followed(cursor));
  }
}

function knownStream(stream?: LiveStream, followed?: boolean): KnownChannel | undefined {
  if (!stream) return undefined;
  const { channelId, login, name, title, game, gameId, viewers, started, mature } = stream;
  return { id: channelId, login, name, avatar: "", title, game, gameId, live: true, viewers, started, mature, followed };
}

function knownFollowed(channel?: FollowedChannel): KnownChannel | undefined {
  if (!channel) return undefined;
  const { id, login, name, avatar, live } = channel;
  const offline = { title: "", game: "", gameId: "", live: false, started: 0, mature: false };
  return { ...offline, ...(live && knownStream(live)), id, login, name, avatar, followed: true };
}

function knownFound(channel?: FoundChannel): KnownChannel | undefined {
  return channel && { ...channel, gameId: "", started: 0, mature: false };
}
