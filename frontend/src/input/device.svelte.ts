import type { Press } from "../screens/entry.svelte";

/** How close the same key from both devices is one press: Steam turns buttons into keys. */
export const echoTime = 150;
/** Between two repeats of a key that is held, the first one being slow to come. */
const heldEcho = 500;
/** How far the mouse goes before it counts, in pixels: a table shakes. */
const farEnough = 24;

/** Keys that are pressed whatever the device in hand is. */
const others = /^(Audio|Media|Shift$|Control$|Alt|Meta$|Dead$|Process$|Unidentified$|NumLock$|CapsLock$)/;

const kinds = ["remote", "keyboard", "mouse", "pad"] as const;
export type Kind = (typeof kinds)[number];
export const kindOf = (name: unknown): Kind => kinds.find((kind) => kind === name) ?? "remote";

/**
 * What the user holds: the hints name its buttons. A device that is only plugged in
 * changes nothing. The remote and a keyboard send the same keys, so Go tells which of
 * them it is. A key takes the hints back from a controller a moment later, in case it
 * is the echo of a button, for them not to blink.
 */
export class Device {
  kind = $state<Kind>("remote");
  /** Of the page: the names of the keys depend on it. */
  language = $state("fr");
  /** What sends the keys. */
  private keys: "remote" | "keyboard" = "remote";
  private last: { key: string; at: number; pad: boolean } | undefined;
  /** Buttons whose release is told. */
  private readonly held = new Set<string>();
  private waiting: ReturnType<typeof setTimeout> | undefined;
  private motion = { far: 0, at: 0 };

  /** A controller was used last. */
  get pad(): boolean {
    return this.kind === "pad";
  }

  private become(kind: Kind): void {
    clearTimeout(this.waiting);
    this.kind = kind;
  }

  /** What is known from elsewhere, another window for one. Only pages see the mouse. */
  follow(name: unknown): void {
    const kind = kindOf(name);
    if (kind === "remote" || kind === "keyboard") {
      this.keys = kind;
      if (this.kind === "mouse") return;
    }
    this.become(kind);
  }

  /** What the keys come from now, told at the time of the first one or just after it. */
  source(name: unknown): void {
    this.keys = name === "keyboard" ? "keyboard" : "remote";
    if (this.kind === "remote" || this.kind === "keyboard") this.become(this.keys);
  }

  /** The mouse is pressed, or its wheel turns. */
  mouse(): void {
    this.become("mouse");
  }

  /** The mouse goes that far. Steam can also move it with a stick. */
  moved(x: number, y: number): void {
    const now = Date.now();
    if (this.last?.pad && now - this.last.at < heldEcho) return;
    const far = now - this.motion.at < heldEcho ? this.motion.far : 0;
    this.motion = { far: far + Math.abs(x) + Math.abs(y), at: now };
    if (this.motion.far >= farEnough && this.kind !== "mouse") this.mouse();
  }

  /** A button. False when its key has come already, and has done its work. With
      releases, release() will tell when it goes up. */
  controller({ key, repeat }: Press, releases = false): boolean {
    this.become("pad");
    if (releases && key === "Enter" && !repeat) this.held.add(key);
    const { last } = this;
    if (last && !last.pad && last.key === key && Date.now() - last.at < echoTime) return false;
    this.last = { key, at: Date.now(), pad: true };
    return true;
  }

  /** A key of the remote or of a keyboard. False when it is the echo of a button. */
  key({ key, repeat }: Press): boolean {
    if (others.test(key)) return true;
    const { last } = this;
    if (this.held.has(key)) return false;
    if (last?.pad && last.key === key && Date.now() - last.at < (repeat ? heldEcho : echoTime)) return false;
    this.last = { key, at: Date.now(), pad: false };
    this.motion.far = 0;
    if (this.kind !== this.keys) {
      clearTimeout(this.waiting);
      this.waiting = setTimeout(() => (this.kind = this.keys), echoTime);
    }
    return true;
  }

  /** A button or a key goes up. False for the echo of a button that is still down. */
  release(key: string, pad: boolean): boolean {
    if (!pad) return !this.held.has(key);
    this.held.delete(key);
    return true;
  }
}

/** Each window has its own page, and this is what it knows. */
export const device = new Device();
