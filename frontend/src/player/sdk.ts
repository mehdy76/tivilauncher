/** The part of https://player.twitch.tv/js/embed/v1.js that is used here. */
export interface TwitchPlayer {
  play(): void;
  pause(): void;
  /** In seconds, as the two below: only for a video. */
  seek(position: number): void;
  getCurrentTime(): number;
  /** Of a live stream: 0 during the advertisement before it, then Infinity. */
  getDuration(): number;
  /** "Ready" before it starts, "Idle" when it is stopped. */
  getPlayerState(): { playback: string };
  setMuted(muted: boolean): void;
  /** From 0 to 1. Twitch remembers it for the next times. */
  setVolume(volume: number): void;
  /** Empty until it plays. See quality.ts. */
  getQualities(): unknown;
  getQuality(): string;
  /** By its group. Twitch keeps to it, in a small window too. */
  setQuality(group: string): void;
  addEventListener(event: string, listener: () => void): void;
}

interface TwitchSdk {
  Player: new (elementId: string, options: Record<string, unknown>) => TwitchPlayer;
}

const address = "https://player.twitch.tv/js/embed/v1.js";

export function loadSdk(): Promise<TwitchSdk> {
  return new Promise((resolve, reject) => {
    const script = document.createElement("script");
    script.src = address;
    script.onload = () => resolve((window as unknown as { Twitch: TwitchSdk }).Twitch);
    script.onerror = () => reject(new Error("Twitch script not loaded"));
    document.head.append(script);
  });
}
