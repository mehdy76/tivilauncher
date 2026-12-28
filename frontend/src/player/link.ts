import type { Command, Kind, Live, Order, Stream } from "./session.svelte";
import type { PlayerSettings } from "./settings";

// The pages of the player speak to the program that shows them, and to each other.

const query = new URLSearchParams(location.search);
const token = query.get("token") ?? "";
/** To load the page again. */
const address = location.href;
if (token) {
  // The script of Twitch sends the address of the page: not with the token.
  query.delete("token");
  history.replaceState(null, "", `?${query}`);
}
export const reload = (): void => location.replace(address);

export interface Part {
  id: number;
  kind: Kind;
  value: string;
  x: number;
  y: number;
  width: number;
  height: number;
  /** Below the main stream, rather than above it. */
  behind?: true;
}

/** From one page to another. */
export type Word =
  | { from: "host"; key: string; repeat: boolean; /** Of a controller: see gamepad.ts. */ pad?: boolean }
  | { from: "keys"; device: string }
  | ({ from: "stream"; id: number } & Partial<Pick<Stream, "status" | "position" | "duration" | "qualities" | "asking">>)
  | { from: "overlay"; id: number; command: Command };

export function post(path: string, body?: unknown): Promise<Response> {
  return fetch(path, { method: "POST", headers: { "X-Token": token }, ...(body !== undefined && { body: JSON.stringify(body) }) });
}

/** Without an answer: what fails shows by itself. */
export const ask = (path: string, body?: unknown): void => void post(path, body).catch(() => {});

const channel = new BroadcastChannel("player");
export const tell = (word: Word): void => channel.postMessage(word);
export const onWord = (listener: (word: Word) => void): void => channel.addEventListener("message", ({ data }) => listener(data as Word));

/** What the page above the streams needs. The development page has its own. */
export interface Link {
  arrange(parts: Part[]): void;
  tell(id: number, command: Command): void;
  /** Presses a place of a stream, from 0 to 1: its page is out of reach of the mouse. */
  click(id: number, x: number, y: number): void;
  save(settings: PlayerSettings): void;
  close(): void;
  /** Shows the Twitch screens of the launcher, to choose a channel. False without a launcher. */
  add(): Promise<boolean>;
  /** The same for Back: the user need not return. */
  leave(): Promise<boolean>;
  /** Lives are the followed channels; others, those on the screen that are not. */
  state(): Promise<{ settings: unknown; lives: Live[]; others: Live[] }>;
  onWord(listener: (word: Word) => void): void;
  onOrder(listener: (order: Order) => void): void;
}

/** Calls send for the last value only, once the one before is done. */
export function latest<T>(send: (value: T) => Promise<unknown>): (value: T) => void {
  let next: { value: T } | undefined;
  let sending = false;
  const go = async () => {
    sending = true;
    while (next) {
      const { value } = next;
      next = undefined;
      await send(value).catch(() => {});
    }
    sending = false;
  };
  return (value) => {
    next = { value };
    if (!sending) void go();
  };
}

export const link: Link = {
  arrange: latest((parts) => post("/arrange", parts)),
  tell: (id, command) => tell({ from: "overlay", id, command }),
  click: (id, x, y) => ask(`/click?id=${id}&x=${x}&y=${y}`),
  save: latest((settings) => post("/settings", settings)),
  close: () => ask("/close"),
  add: () => post("/add").then(({ ok }) => ok, () => false),
  leave: () => post("/leave").then(({ ok }) => ok, () => false),
  state: async () => {
    const { settings, lives, others } = await post("/state").then((answer) => answer.json());
    const list = (value: unknown): Live[] => (Array.isArray(value) ? value : []);
    return { settings, lives: list(lives), others: list(others) };
  },
  onWord,
  onOrder: (listener) => {
    const wait = async (): Promise<never> => {
      for (;;) {
        const answer = await post("/order").catch(() => undefined);
        if (answer?.status === 200) listener(await answer.json());
        else if (answer?.status !== 204) await new Promise((done) => setTimeout(done, 1000));
      }
    };
    void wait();
  },
};
