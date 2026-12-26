/**
 * What the Twitch screens ask Go for. The types mirror those of internal/twitch.
 * Every call may fail: Twitch may be out of reach, or ask to wait.
 */
export interface TwitchApi {
  /** Live channels, followed or not, in the language chosen in the settings. */
  streams(categoryId: string, cursor: string): Promise<Page<LiveStream>>;
  categories(cursor: string): Promise<Page<Category>>;
  search(text: string): Promise<{ channels: FoundChannel[]; categories: Category[] }>;
  /** Every channel that the user follows, live or not. */
  followed(cursor: string): Promise<Page<FollowedChannel>>;
  channel(login: string): Promise<Channel>;
  videos(channelId: string, cursor: string): Promise<Page<Video>>;
  clips(channelId: string, cursor: string): Promise<Page<Clip>>;
  /** Writes in the chat. "" when sent, else why not: see ChatRefusal. */
  say(channelId: string, text: string): Promise<string>;
  /** Plays a live channel, a video or a clip, over the launcher. */
  play(kind: "channel" | "video" | "clip", id: string): Promise<void>;
  /** Adds a live channel to those that already show. */
  playBeside(login: string): Promise<void>;
}

/** Twitch may add others, to be worded like "unknown". */
export type ChatRefusal =
  | "" | "sign-in" | "forbidden" | "slow_mode" | "followers_only_mode" | "subs_only_mode"
  | "emote_only_mode" | "msg_duplicate" | "msg_rejected" | "unknown";

/** The same item may be in two pages: the lists move all the time. */
export interface Page<T> {
  items: T[];
  /** Gives the next page. Empty after the last one, which may itself be empty. */
  cursor: string;
  total: number;
}

export interface LiveStream {
  channelId: string;
  login: string;
  name: string;
  title: string;
  game: string;
  gameId: string;
  viewers: number;
  thumbnail: string;
  language: string;
  /** Milliseconds since 1970, or 0. */
  started: number;
  tags: string[];
  labels: string[];
  /** Has a warning about its content. */
  mature: boolean;
}

export interface Category {
  id: string;
  name: string;
  /** 285 x 380, empty when there is none. */
  boxArt: string;
}

export interface FoundChannel {
  id: string;
  login: string;
  name: string;
  avatar: string;
  live: boolean;
  title: string;
  game: string;
}

export interface FollowedChannel {
  id: string;
  login: string;
  name: string;
  avatar: string;
  live: LiveStream | null;
}

export interface Channel {
  id: string;
  login: string;
  name: string;
  description: string;
  avatar: string;
  offlineImage: string;
  title: string;
  game: string;
  gameId: string;
  mature: boolean;
  followed: boolean;
  live: LiveStream | null;
}

export interface Video {
  id: string;
  title: string;
  thumbnail: string;
  published: number;
  seconds: number;
  views: number;
}

export interface Clip {
  id: string;
  title: string;
  creator: string;
  thumbnail: string;
  created: number;
  seconds: number;
  views: number;
}
