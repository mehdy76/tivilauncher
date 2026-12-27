import { ask, latest, onWord, post, type Word } from "../player/link";
import type { Order, Settings, View } from "./types";

// The page speaks to cmd/tivilauncher-video: see docs/video.md.

/** What the menus need. The development page has its own. */
export interface Link {
  state(): Promise<{ view: View; settings: Settings }>;
  /** Everything newer than a view, for as long as the page lives. */
  onView(after: number, listener: (view: View) => void): void;
  /** What the window under the video tells: the keys that it gets, and from what. */
  onWord(listener: (word: Word) => void): void;
  send(order: Order): void;
  save(settings: Settings): void;
  /** How much of the bottom the menus cover, from 0 to 1, for the subtitles to go above, and whether they must stay on the left to be seen. */
  cover(bottom: number, left: boolean): void;
  /** False without a launcher. */
  leave(): Promise<boolean>;
  close(): void;
  /** The launcher made the video a small picture: menus would not be readable. */
  small(): boolean;
}

/** One after the other: two orders at once could arrive in the wrong order. */
let sent: Promise<unknown> = Promise.resolve();

const cover = latest((menus: { bottom: number; left: boolean }) => post("/menus", menus));

export const link: Link = {
  state: async () => {
    const answer = await post("/state");
    if (!answer.ok) throw new Error("no state");
    return answer.json();
  },
  onView: (after, listener) => {
    const wait = async (): Promise<never> => {
      for (;;) {
        const answer = await post(`/next?after=${after}`).catch(() => undefined);
        const view: View | undefined = answer?.status === 200 ? await answer.json().catch(() => undefined) : undefined;
        if (view) {
          after = view.serial;
          listener(view);
        } else if (answer?.status !== 204) await new Promise((done) => setTimeout(done, 1000));
      }
    };
    void wait();
  },
  onWord,
  send: (order) => void (sent = sent.then(() => post("/do", order)).catch(() => {})),
  save: latest((settings) => post("/settings", settings)),
  cover: (bottom, left) => cover({ bottom, left }),
  leave: () => post("/leave").then(({ ok }) => ok, () => false),
  close: () => ask("/close"),
  small: () => innerWidth < screen.width * 0.6,
};
