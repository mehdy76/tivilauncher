import type { Backend } from "../backend";
import type { Messages } from "../i18n";
import type { Direction } from "../layouts";
import type { KeyboardView, MenuView, SiteAction, Snapshot } from "../types";
import {
  buildBrowser, buildSiteMenu, focusIn, moveBrowser, sections, siteAt, startOfBrowser,
  type BrowserFocus, type BrowserView,
} from "./browser";
import { browserTextsFor } from "./browser.texts";
import { buildEntry } from "./build";
import { Entry, type Press } from "./entry.svelte";

interface Context {
  backend: Backend;
  snapshot: () => Snapshot;
  /** The line being typed, which the page owns. */
  entry: () => Entry | undefined;
  setEntry: (entry: Entry | undefined) => void;
  dictate: () => void;
  /** Up, from the address: what is above the screen. */
  above: (event: Press) => void;
}

/** Where the user is among the sites, on the home screen. The pages show in another program. */
export class BrowserPage {
  private focus = $state.raw<BrowserFocus>(startOfBrowser);
  /** Of the options of a site, which show while it is set. */
  private option = $state<number>();
  private naming = $state(false);
  private problem = $state<"" | "nothing" | "failed" | "unchanged">("");

  constructor(private readonly context: Context) {}

  private get text() {
    return browserTextsFor(this.context.snapshot().ui.language);
  }

  get menuOpen(): boolean {
    return this.option !== undefined;
  }

  /** The screen was opened, or left. */
  reset(): void {
    this.option = undefined;
    this.naming = false;
    this.problem = "";
  }

  view(t: Messages): BrowserView {
    return buildBrowser(this.context.snapshot(), this.focus, this.problem && this.text[this.problem], t, this.text);
  }

  menu(t: Messages): MenuView<SiteAction> {
    const snapshot = this.context.snapshot();
    return buildSiteMenu(siteAt(snapshot, this.focus), this.focus.section, this.option ?? 0, t, this.text);
  }

  keyboard(t: Messages): KeyboardView {
    const { text, naming, problem } = this;
    return {
      ...buildEntry(this.context.entry(), t),
      title: naming ? text.rename : text.address,
      hue: this.view(t).hue,
      placeholder: naming ? "" : text.address,
      message: problem ? text[problem] : naming ? text.renameHint : text.hint,
      alert: problem !== "",
    };
  }

  press(event: Press, direction: Direction | undefined, hold: (tap: () => void, long: () => void) => void): void {
    const { backend, snapshot } = this.context;
    const starting = snapshot().apps.some(({ status }) => status === "starting");
    if (this.option !== undefined) {
      this.onmenu(event, direction);
    } else if (event.key === "Escape") {
      if (!event.repeat) void (starting ? backend.cancel() : backend.closeScreen());
    } else if (starting) {
      // Only Back does something here.
    } else if (direction) {
      this.problem = "";
      if (direction === "up" && focusIn(snapshot(), this.focus).section === "address") return this.context.above(event);
      this.focus = moveBrowser(snapshot(), this.focus, direction);
    } else if (!event.repeat) {
      const site = siteAt(snapshot(), this.focus);
      if (site) hold(() => this.open(site.url), () => this.options());
      else this.type();
    }
  }

  /** Holding OK, or the right button of the mouse. */
  options(): void {
    if (!siteAt(this.context.snapshot(), this.focus)) return;
    this.focus = focusIn(this.context.snapshot(), this.focus);
    this.option = 0;
  }

  private onmenu(event: Press, direction?: Direction): void {
    const { snapshot } = this.context;
    const { items } = buildSiteMenu(siteAt(snapshot(), this.focus), this.focus.section, 0, { ok: "" } as Messages, this.text);
    if (direction) {
      const by = direction === "up" ? -1 : direction === "down" ? 1 : 0;
      this.option = Math.max(0, Math.min(items.length - 1, this.option! + by));
    } else if (!event.repeat) {
      const action = event.key === "Enter" ? items[this.option!]?.action : undefined;
      this.option = undefined;
      if (action) this.act(action);
    }
  }

  private act(action: SiteAction): void {
    const { backend, snapshot } = this.context;
    const site = siteAt(snapshot(), this.focus);
    if (!site) return;
    const change = {
      keep: () => backend.keepSite(site.url, site.name),
      pin: () => backend.pinSite(site.url, true),
      unpin: () => backend.pinSite(site.url, false),
      remove: () => backend.forgetSite(site.url),
      rename: async () => this.name(site.url, site.name),
    }[action];
    change().catch(() => (this.problem = "unchanged"));
  }

  private open(url: string): void {
    this.problem = "";
    this.context.backend.openSite(url).catch(() => (this.problem = "failed"));
  }

  private type(): void {
    this.line("", (text) => {
      if (!text.trim()) return void (this.problem = "nothing");
      this.context.backend.browse(text).then(() => this.written(), () => (this.problem = "failed"));
    });
  }

  private name(url: string, name: string): void {
    this.naming = true;
    this.line(name, (text) => {
      if (!text.trim()) return this.written();
      this.context.backend.keepSite(url, text).then(() => this.written(), () => (this.problem = "unchanged"));
    });
  }

  private written(): void {
    this.context.setEntry(undefined);
    this.naming = false;
    this.problem = "";
  }

  private line(value: string, submit: (text: string) => void): void {
    this.problem = "";
    this.context.setEntry(
      new Entry({
        use: "web",
        keyboard: this.context.snapshot().ui.keyboard,
        value,
        dictate: this.context.dictate,
        cancel: () => this.written(),
        changing: () => {
          this.problem = "";
          return true;
        },
        submit,
      }),
    );
  }

  /** The mouse: the address is on the first line, then come the lists. */
  point(index: number, line: number): void {
    if (this.option !== undefined) this.option = index;
    else if (sections[line]) this.focus = focusIn(this.context.snapshot(), { section: sections[line], url: "", index });
  }
}
