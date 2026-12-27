// Plays one live stream, and comes back to it when it breaks. A live stream cannot
// be resumed: every start is a new element, on what is broadcast now.
import { feed, type Feed } from "./feed";

/** "" when no station is wanted. */
export type Status = "" | "loading" | "playing" | "retrying" | "offline" | "held";

export interface Wanted {
  id: string;
  url: string;
}

/** Seconds before the next attempt, longer each time. */
export const delays = [2, 4, 8, 16, 30, 60];
/** A stream whose time does not move for this long is dead, in seconds. */
export const patience = 14;
/** The same for one that the element reads by itself, which starts late: see feed. */
export const slowPatience = 90;

export class Player {
  private audio: HTMLAudioElement | undefined;
  private wanted: Wanted | undefined;
  private held = false;
  private online = true;
  private attempt = 0;
  private release: (() => void) | undefined;
  private retry: ReturnType<typeof setTimeout> | undefined;
  private watch: ReturnType<typeof setInterval> | undefined;

  constructor(
    private readonly report: (status: Status) => void,
    /** Something else paused the stream: a media key, or Windows. */
    private readonly paused: () => void,
    private readonly create: () => HTMLAudioElement = () => new Audio(),
    private readonly from: Feed = feed,
  ) {}

  /** held: the user is speaking, or an answer is being read. */
  follow(wanted: Wanted | undefined, held: boolean, online: boolean): void {
    if (wanted?.url === this.wanted?.url && held === this.held && online === this.online) return;
    [this.wanted, this.held, this.online] = [wanted, held, online];
    this.attempt = 0;
    this.drop();
    if (!wanted) this.report("");
    else if (held) this.report("held");
    else if (!online) this.report("offline");
    else {
      this.report("loading");
      this.connect();
    }
  }

  stop(): void {
    this.follow(undefined, false, true);
  }

  private connect(): void {
    const audio = this.create();
    this.audio = audio;
    audio.onplaying = () => this.report("playing");
    audio.onerror = audio.onended = () => this.fail();
    audio.onpause = () => {
      if (!audio.ended && !audio.error) this.paused();
    };
    let limit = patience;
    this.release = this.from(audio, this.wanted!.url, {
      start: (address, slow) => {
        if (this.audio !== audio) return;
        if (slow) limit = slowPatience;
        audio.src = address;
        // A refusal that is not about the stream, such as a stop meanwhile, is not heard.
        void audio.play()?.catch(() => this.audio === audio && this.fail());
      },
      broke: () => this.audio === audio && this.fail(),
    });
    let seen = 0;
    let still = 0;
    this.watch = setInterval(() => {
      still = audio.currentTime > seen ? 0 : still + 1;
      seen = audio.currentTime;
      // Not at once: a stream may give a second of sound, then break, again and again.
      if (seen > 10) this.attempt = 0;
      if (still >= limit) this.fail();
    }, 1000);
  }

  private fail(): void {
    this.drop();
    this.report("retrying");
    const delay = delays[Math.min(this.attempt++, delays.length - 1)]!;
    this.retry = setTimeout(() => this.connect(), delay * 1000);
  }

  /** Forgets the stream, without hearing about it again. */
  private drop(): void {
    clearTimeout(this.retry);
    clearInterval(this.watch);
    this.release?.();
    this.release = undefined;
    const { audio } = this;
    this.audio = undefined;
    if (!audio) return;
    audio.onplaying = audio.onerror = audio.onended = audio.onpause = null;
    audio.pause();
    audio.removeAttribute("src");
    audio.load();
  }
}
