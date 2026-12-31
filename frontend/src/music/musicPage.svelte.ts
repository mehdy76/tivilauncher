import type { Backend } from "../backend";
import type { Messages } from "../i18n";
import type { Direction } from "../layouts";
import type { Press } from "../screens/entry.svelte";
import type { Snapshot } from "../types";
import { buildMusic, musicButtons, musicLine, type MusicView } from "./music";

/** The music that a device sends with AirPlay, and the buttons that control it there. */
export class MusicPage {
  private button = $state(musicButtons.indexOf("play"));
  /** The device did not obey the last time. */
  private deaf = $state(false);
  private asking = false;

  constructor(private readonly context: { backend: Backend; snapshot: () => Snapshot; t: () => Messages }) {}

  get focused(): number {
    return this.button;
  }

  opened(): void {
    this.button = musicButtons.indexOf("play");
    this.deaf = false;
  }

  view(now: number): MusicView | undefined {
    const { music } = this.context.snapshot().cast;
    return music ? buildMusic(music, now, this.deaf, this.context.t()) : undefined;
  }

  line(): string {
    return musicLine(this.context.snapshot().cast.music);
  }

  press({ key, repeat }: Press, direction: Direction | undefined): void {
    const { backend, snapshot } = this.context;
    if (direction) {
      const by = direction === "left" ? -1 : direction === "right" ? 1 : 0;
      this.point(this.button + by);
    } else if (repeat) {
      return;
    } else if (key === "Escape") {
      void backend.closeScreen();
    } else if (key === "Enter" && snapshot().cast.music?.remote) {
      void this.ask();
    }
  }

  point(index: number): void {
    this.button = Math.max(0, Math.min(musicButtons.length - 1, index));
  }

  /** One order at a time: the device may take seconds to be found. */
  private async ask(): Promise<void> {
    if (this.asking) return;
    this.asking = true;
    try {
      this.deaf = !(await this.context.backend.controlMusic(musicButtons[this.button]!));
    } catch {
      this.deaf = true;
    } finally {
      this.asking = false;
    }
  }
}
