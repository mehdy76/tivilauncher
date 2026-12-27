import { device } from "../input/device.svelte";

// The window over the site speaks to the program that shows it: see overlay.go in
// cmd/tivilauncher-browser. The site has no way to do the same.

export type Show = "" | "menu" | "keyboard" | "list" | "dialog" | "error" | "article";
export type Failure = "certificate" | "offline" | "notFound" | "unreachable" | "crashed";

export interface PageState {
  title: string;
  host: string;
  address: string;
  back: boolean;
  forward: boolean;
  kept: boolean;
  pinned: boolean;
  zoom: number;
  pointer: boolean;
  blocking: boolean;
  /** False when the settings turn it off everywhere. */
  blocker: boolean;
}

export interface Bar {
  /** 0 when there is nothing to show. */
  number: number;
  host: string;
  secure: boolean;
  loading: boolean;
  note?: string;
  video?: { playing: boolean; time: number; length: number };
}

export interface Scene {
  show: Show;
  page?: PageState;
  purpose?: "address" | "field" | "search" | "select" | "sites";
  label?: string;
  value?: string;
  kind?: string;
  options?: string[];
  selected?: number;
  article?: { title: string; blocks: { kind: "title" | "text" | "point"; text: string }[] };
  bar: Bar;
}

export interface Order {
  do: string;
  value?: string;
  index?: number;
}

export interface Key {
  number: number;
  key: string;
  repeat: boolean;
}

export type Send = (order: Order) => void;

export const send: Send = (order) => void fetch("/do", { method: "POST", body: JSON.stringify(order) }).catch(() => {});

/** Tells each change and each key, for as long as the page lives. */
export async function follow(change: (scene: Scene) => void, press: (key: Key) => void): Promise<never> {
  let scene = 0;
  let last = 0;
  let told = "";
  for (;;) {
    try {
      const response = await fetch(`/next?scene=${scene}&key=${last}&device=${told}`);
      const news = (await response.json()) as { number: number; scene: Scene; keys: Key[]; device: string };
      if (news.device !== told) device.follow((told = news.device));
      if (news.number !== scene) {
        scene = news.number;
        change(news.scene);
      }
      for (const key of news.keys) {
        last = key.number;
        press(key);
      }
    } catch {
      await new Promise((resolve) => setTimeout(resolve, 500));
    }
  }
}
