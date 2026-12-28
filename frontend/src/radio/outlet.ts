// The element that the radio plays through.
import { onLinux } from "../system";

/** The web view of Windows lets any element play: each start gets a new one. */
const fresh = () => new Audio();

/**
 * WebKit only lets an element play once a user gesture has started it, and goes on
 * letting that one. A message of the launcher counts as a gesture, but not what the page
 * does later, such as coming back to a stream that broke: one element serves for all.
 */
export class Shared {
  private element: HTMLAudioElement | undefined;
  private allowed = false;

  constructor(private readonly make: () => HTMLAudioElement = fresh) {}

  readonly take = (): HTMLAudioElement => (this.element ??= this.make());

  /** To call while a message of the launcher is handled. */
  readonly allow = (): void => {
    const audio = this.take();
    if (this.allowed || audio.src) return;
    // It has nothing to play and says so, unless it is refused.
    this.allowed = true;
    void audio.play().catch((error: unknown) => {
      if (error instanceof DOMException && error.name === "NotAllowedError") this.allowed = false;
    });
  };
}

const shared = new Shared();

export const outlet = (): HTMLAudioElement => (onLinux() ? shared.take() : fresh());
export const allowSound = (): void => {
  if (onLinux()) shared.allow();
};
