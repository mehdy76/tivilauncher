import type { Messages } from "../i18n";
import type { Direction } from "../layouts";
import { arrowsOf } from "../input/pad";
import { Entry } from "../screens/entry.svelte";
import type { Failure, Key, PageState, Scene, Send } from "./link";
import type { Words } from "./words";

export type MenuAction =
  | "back" | "forward" | "reload" | "address" | "keep" | "forget" | "pin" | "unpin" | "sites" | "article" | "zoom" | "pointer" | "ads" | "leave";

export interface MenuItem {
  action: MenuAction;
  label: string;
  value?: string;
  /** Shown but of no use now. */
  off?: boolean;
}

const directions: Record<string, Direction> = { ArrowUp: "up", ArrowDown: "down", ArrowLeft: "left", ArrowRight: "right" };

/** The triggers and the right stick, in an article. An arrow is 1. */
const articleSteps: Record<string, number> = { PageUp: -1.3, PageDown: 1.3, ScrollUp: -0.2, ScrollDown: 0.2 };

export function menuItems(page: PageState, w: Words): MenuItem[] {
  const item = (action: MenuAction, value?: string, off?: boolean): MenuItem => ({ action, label: w.menu[action], ...(value && { value }), ...(off && { off }) });
  return [
    ...(page.back ? [item("back")] : []),
    ...(page.forward ? [item("forward")] : []),
    item("address"),
    item("sites"),
    item(page.kept ? "forget" : "keep"),
    item(page.pinned ? "unpin" : "pin"),
    item("article"),
    item("pointer", page.pointer ? w.on : w.off),
    item("zoom", `${page.zoom} %`),
    item("ads", page.blocker ? (page.blocking ? w.on : w.off) : w.allOff, !page.blocker),
    item("reload"),
    item("leave"),
  ];
}

/** Seconds as one says the time of a video. */
export function clock(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  const two = (n: number) => String(n).padStart(2, "0");
  return s >= 3600 ? `${Math.floor(s / 3600)}:${two(Math.floor(s / 60) % 60)}:${two(s % 60)}` : `${Math.floor(s / 60)}:${two(s % 60)}`;
}

/** What the window over the site shows, and what the remote does in it. */
export class Session {
  scene = $state.raw<Scene>({ show: "", bar: { number: 0, host: "", secure: false, loading: false } });
  focused = $state(0);
  entry = $state.raw<Entry | undefined>();
  /** Scrolls the article. */
  scroll: ((by: number) => void) | undefined;

  constructor(
    readonly w: Words,
    readonly t: Messages,
    private readonly keyboard: string,
    private readonly send: Send,
  ) {}

  readonly items = $derived.by(() => (this.scene.page ? menuItems(this.scene.page, this.w) : []));
  /** The buttons of a dialog or of an error, the first one being the usual one. */
  readonly buttons = $derived.by((): { label: string; order: string }[] => {
    const { show, kind } = this.scene;
    if (show === "dialog") {
      return [{ label: this.w.accept, order: "accept" }, ...(kind === "alert" ? [] : [{ label: this.w.cancel, order: "close" }])];
    }
    if (show !== "error") return [];
    const back = { label: this.w.goBack, order: "close" };
    return kind === "certificate" ? [back] : [{ label: this.w.retry, order: "retry" }, back];
  });
  readonly failure = $derived.by(() => {
    const [title, text] = this.w.failures[(this.scene.kind as Failure) ?? "unreachable"] ?? this.w.failures.unreachable;
    return { title, text: text(this.scene.label ?? "") };
  });

  change(scene: Scene): void {
    const same = scene.show === this.scene.show && scene.show === "menu";
    const action = same ? this.items[this.focused]?.action : undefined;
    const only = scene.show === this.scene.show && scene.label === this.scene.label && scene.purpose === this.scene.purpose;
    this.scene = scene;
    if (same) {
      this.focused = Math.max(0, this.items.findIndex((item) => item.action === action));
      return;
    }
    if (only) return; // the bar has changed
    this.focused = scene.show === "list" ? Math.max(0, scene.selected ?? 0) : 0;
    this.entry = this.typing(scene);
  }

  private typing(scene: Scene): Entry | undefined {
    if (scene.show !== "keyboard" && !(scene.show === "dialog" && scene.kind === "prompt")) return undefined;
    return new Entry({
      use: "web",
      keyboard: this.keyboard,
      value: scene.value ?? "",
      maxLength: 2000,
      submit: (value) => this.send({ do: scene.show === "dialog" ? "accept" : scene.purpose === "address" ? "go" : "fill", value }),
      cancel: () => this.send({ do: "close" }),
    });
  }

  press({ key, repeat }: Pick<Key, "key" | "repeat">): void {
    const direction = directions[key];
    if (this.entry && /^(Erase|(Previous|Next)Tab|Page(Up|Down))$/.test(key)) return this.entry.shortcut(key);
    if (this.scene.show === "article" && articleSteps[key]) return this.scroll?.(articleSteps[key]);
    const arrows = arrowsOf(key, false);
    if (arrows.length > 0) return arrows.forEach((arrow) => this.press(arrow));
    if (this.entry) {
      if (key.startsWith("+")) this.entry.type(key.slice(1));
      else if (key === "Backspace") this.entry.erase();
      else this.entry.press({ key, repeat }, direction);
      return;
    }
    if (key === "Escape" || key === "Backspace") {
      if (!repeat) this.send({ do: "close" });
      return;
    }
    switch (this.scene.show) {
      case "menu":
        return this.pressMenu(key, repeat, direction);
      case "list": {
        const { length } = this.scene.options ?? [];
        if (direction === "up") this.focused = Math.max(0, this.focused - 1);
        else if (direction === "down") this.focused = Math.min(length - 1, this.focused + 1);
        else if (key === "Enter" && !repeat) this.send({ do: "choose", index: this.focused });
        return;
      }
      case "dialog":
      case "error":
        if (direction === "left") this.focused = Math.max(0, this.focused - 1);
        else if (direction === "right") this.focused = Math.min(this.buttons.length - 1, this.focused + 1);
        else if (key === "Enter" && !repeat) this.send({ do: this.buttons[this.focused]!.order });
        return;
      case "article":
        if (direction === "up" || direction === "down") this.scroll?.(direction === "down" ? 1 : -1);
        else if (key === "Enter" && !repeat) this.send({ do: "close" });
    }
  }

  private pressMenu(key: string, repeat: boolean, direction?: Direction): void {
    const item = this.items[this.focused];
    if (!item) return;
    if (direction === "up" || direction === "down") {
      this.focused = Math.max(0, Math.min(this.items.length - 1, this.focused + (direction === "down" ? 1 : -1)));
    } else if (item.action === "zoom") {
      if (direction) this.send({ do: "zoom", index: direction === "right" ? 1 : -1 });
      else if (key === "Enter" && !repeat) this.send({ do: "close" });
    } else if (key === "Enter" && !repeat && !item.off) {
      this.send({ do: item.action === "ads" ? (this.scene.page!.blocking ? "allow" : "block") : item.action });
    }
  }
}
