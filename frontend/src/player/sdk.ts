/** The part of https://player.twitch.tv/js/embed/v1.js that is used here. */
export interface TwitchPlayer {
  play(): void;
  pause(): void;
  isPaused(): boolean;
  /** In seconds, as the two below: only for a video. */
  seek(position: number): void;
  getCurrentTime(): number;
  getDuration(): number;
  /** "Ready" before it starts. */
  getPlayerState(): { playback: string };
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
